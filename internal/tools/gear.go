package tools

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/xenoweaver/sc-mcp/internal/refdata"
	"github.com/xenoweaver/sc-mcp/internal/uex"
)

// ---- uex_item_prices ----

type ItemPricesInput struct {
	Item     string `json:"item" jsonschema:"item name or part of it, e.g. 'FS-9' or 'Venture Arms'; every word must appear in the item name"`
	Location string `json:"location,omitempty" jsonschema:"restrict to a terminal, city, station, outpost, moon, planet or star system, by name or kind:id"`
	Side     string `json:"side,omitempty" jsonschema:"buy (default) = where the player can buy, cheapest first; sell = where the player can sell, highest first"`
	Limit    int    `json:"limit,omitempty" jsonschema:"maximum rows (default 20, max 100)"`
}

type ItemPrice struct {
	Item       string  `json:"item"`
	ItemID     int     `json:"item_id"`
	Terminal   string  `json:"terminal"`
	TerminalID int     `json:"terminal_id"`
	Location   string  `json:"location,omitempty"`
	BuyPrice   float64 `json:"buy_price,omitempty" jsonschema:"aUEC per unit the player pays"`
	SellPrice  float64 `json:"sell_price,omitempty" jsonschema:"aUEC per unit the player receives"`
	Updated    string  `json:"updated,omitempty"`
}

type ItemPricesOutput struct {
	Prices       []ItemPrice `json:"prices"`
	Total        int         `json:"total" jsonschema:"rows found before applying limit"`
	ItemsMatched []string    `json:"items_matched" jsonschema:"distinct item names matched (up to 25); narrow the query if this is not what you meant"`
}

func (d *Deps) itemPrices(ctx context.Context, _ *mcp.CallToolRequest, in ItemPricesInput) (*mcp.CallToolResult, ItemPricesOutput, error) {
	out := ItemPricesOutput{Prices: []ItemPrice{}, ItemsMatched: []string{}}
	words := strings.Fields(strings.ToLower(in.Item))
	if len(words) == 0 {
		return nil, out, fmt.Errorf("item is required")
	}
	side := strings.ToLower(in.Side)
	if side == "" {
		side = "buy"
	}
	if side != "buy" && side != "sell" {
		return nil, out, fmt.Errorf("unknown side %q (use buy or sell)", in.Side)
	}
	var loc *location
	if in.Location != "" {
		var err error
		if loc, err = d.resolveLocation(ctx, in.Location); err != nil {
			return nil, out, fmt.Errorf("location: %w", err)
		}
	}

	// One large response covers every item; it is cached for a day.
	rows, err := uex.List[uex.TerminalPrice](ctx, d.Client, "items_prices_all", nil, uex.TTLItems)
	if err != nil {
		return nil, out, err
	}
	query := strings.Join(words, " ")
	var matched []uex.TerminalPrice
	exact := false
	for _, r := range rows {
		name := strings.ToLower(r.ItemName)
		ok := true
		for _, w := range words {
			if !strings.Contains(name, w) {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		if name == query {
			exact = true
		}
		matched = append(matched, r)
	}

	names := map[string]bool{}
	for _, r := range matched {
		// An exact name match hides longer names that merely contain it.
		if exact && strings.ToLower(r.ItemName) != query {
			continue
		}
		if !names[r.ItemName] {
			names[r.ItemName] = true
			if len(out.ItemsMatched) < 25 {
				out.ItemsMatched = append(out.ItemsMatched, r.ItemName)
			}
		}
		price := r.PriceBuy
		if side == "sell" {
			price = r.PriceSell
		}
		if price <= 0 || (loc != nil && !loc.terminals[r.IDTerminal]) {
			continue
		}
		p := ItemPrice{Item: r.ItemName, ItemID: r.IDItem, Terminal: r.TerminalName, TerminalID: r.IDTerminal,
			Location: d.terminalPlace(ctx, r.IDTerminal), Updated: isoTime(r.DateModified)}
		if side == "sell" {
			p.SellPrice = price
		} else {
			p.BuyPrice = price
		}
		out.Prices = append(out.Prices, p)
	}
	sort.Strings(out.ItemsMatched)
	sort.SliceStable(out.Prices, func(i, j int) bool {
		a, b := out.Prices[i], out.Prices[j]
		if a.Item != b.Item {
			return a.Item < b.Item
		}
		if side == "sell" {
			return a.SellPrice > b.SellPrice
		}
		return a.BuyPrice < b.BuyPrice
	})
	out.Total = len(out.Prices)
	if limit := clampLimit(in.Limit, 20, 100); len(out.Prices) > limit {
		out.Prices = out.Prices[:limit]
	}
	return nil, out, nil
}

// ---- uex_vehicles ----

type VehicleInput struct {
	Vehicle string `json:"vehicle" jsonschema:"ship or ground vehicle name, e.g. 'C2 Hercules' or 'Cutlass Black', or vehicle:id"`
}

type VehicleOffer struct {
	Terminal   string  `json:"terminal"`
	TerminalID int     `json:"terminal_id"`
	Location   string  `json:"location,omitempty"`
	Price      float64 `json:"price" jsonschema:"aUEC"`
	Updated    string  `json:"updated,omitempty"`
}

type VehicleOutput struct {
	ID             int            `json:"id"`
	Name           string         `json:"name"`
	Manufacturer   string         `json:"manufacturer,omitempty"`
	Roles          []string       `json:"roles" jsonschema:"role and capability tags from UEX"`
	CargoSCU       float64        `json:"cargo_scu"`
	ContainerSizes string         `json:"container_sizes,omitempty" jsonschema:"SCU container sizes the cargo grid accepts"`
	Crew           string         `json:"crew,omitempty"`
	LengthM        float64        `json:"length_m,omitempty"`
	WidthM         float64        `json:"width_m,omitempty"`
	HeightM        float64        `json:"height_m,omitempty"`
	MassKg         float64        `json:"mass_kg,omitempty"`
	PadType        string         `json:"pad_type,omitempty" jsonschema:"landing pad size: XS, S, M, L or XL"`
	QuantumFuelSCU float64        `json:"quantum_fuel_scu,omitempty"`
	HydrogenSCU    float64        `json:"hydrogen_fuel_scu,omitempty"`
	BuyAt          []VehicleOffer `json:"buy_at" jsonschema:"in-game purchase locations, cheapest first"`
	RentAt         []VehicleOffer `json:"rent_at" jsonschema:"in-game rental locations, cheapest first; price as reported by UEX (price_rent)"`
	PledgePrice    float64        `json:"pledge_price,omitempty" jsonschema:"real-money store price"`
	PledgeCurrency string         `json:"pledge_currency,omitempty"`
	PledgeOnSale   bool           `json:"pledge_on_sale,omitempty"`
	Loaners        []string       `json:"loaners,omitempty" jsonschema:"vehicles loaned to owners while this one is unavailable"`
	StoreURL       string         `json:"store_url,omitempty"`
}

func (d *Deps) vehicle(ctx context.Context, _ *mcp.CallToolRequest, in VehicleInput) (*mcp.CallToolResult, VehicleOutput, error) {
	out := VehicleOutput{Roles: []string{}, BuyAt: []VehicleOffer{}, RentAt: []VehicleOffer{}}
	e, err := d.Ref.Resolve(ctx, in.Vehicle, nil, refdata.KindVehicle)
	if err != nil {
		return nil, out, err
	}
	// Decode generically so every is_* flag becomes a role tag.
	all, err := uex.List[map[string]any](ctx, d.Client, "vehicles", nil, uex.TTLReference)
	if err != nil {
		return nil, out, err
	}
	var v map[string]any
	for _, row := range all {
		if num(row["id"]) == float64(e.ID) {
			v = row
			break
		}
	}
	if v == nil {
		return nil, out, fmt.Errorf("vehicle %d not found", e.ID)
	}
	str := func(k string) string { s, _ := v[k].(string); return s }
	out.ID, out.Name, out.Manufacturer = e.ID, str("name_full"), str("company_name")
	out.CargoSCU, out.ContainerSizes, out.Crew = num(v["scu"]), str("container_sizes"), str("crew")
	out.LengthM, out.WidthM, out.HeightM, out.MassKg = num(v["length"]), num(v["width"]), num(v["height"]), num(v["mass"])
	out.PadType, out.StoreURL = str("pad_type"), str("url_store")
	out.QuantumFuelSCU, out.HydrogenSCU = num(v["fuel_quantum"]), num(v["fuel_hydrogen"])
	for k, val := range v {
		if strings.HasPrefix(k, "is_") && num(val) == 1 {
			out.Roles = append(out.Roles, strings.ReplaceAll(strings.TrimPrefix(k, "is_"), "_", " "))
		}
	}
	sort.Strings(out.Roles)
	for _, idStr := range strings.Split(str("ids_vehicles_loaners"), ",") {
		if id, err := strconv.Atoi(strings.TrimSpace(idStr)); err == nil {
			if l, err := d.Ref.ByID(ctx, refdata.KindVehicle, id); err == nil {
				out.Loaners = append(out.Loaners, l.Name)
			}
		}
	}

	q := url.Values{"id_vehicle": {strconv.Itoa(e.ID)}}
	offers := func(resource string, price func(uex.VehiclePrice) float64) ([]VehicleOffer, error) {
		rows, err := uex.List[uex.VehiclePrice](ctx, d.Client, resource, q, uex.TTLReference)
		if err != nil {
			return nil, err
		}
		res := []VehicleOffer{}
		for _, r := range rows {
			if p := price(r); p > 0 {
				res = append(res, VehicleOffer{Terminal: r.TerminalName, TerminalID: r.IDTerminal, Price: p,
					Location: joinPlace(r.StarSystemName, r.PlanetName, r.MoonName,
						firstNonEmpty(r.SpaceStationName, r.CityName, r.OutpostName)),
					Updated: isoTime(r.DateModified)})
			}
		}
		sort.SliceStable(res, func(i, j int) bool { return res[i].Price < res[j].Price })
		return res, nil
	}
	if out.BuyAt, err = offers("vehicles_purchases_prices", func(r uex.VehiclePrice) float64 { return r.PriceBuy }); err != nil {
		return nil, out, err
	}
	if out.RentAt, err = offers("vehicles_rentals_prices", func(r uex.VehiclePrice) float64 { return r.PriceRent }); err != nil {
		return nil, out, err
	}

	pledges, err := uex.List[uex.VehiclePledge](ctx, d.Client, "vehicles_prices", q, uex.TTLReference)
	if err != nil {
		return nil, out, err
	}
	var latest int64 = -1
	for _, p := range pledges {
		if p.IDVehicle == e.ID && p.Price > 0 && p.DateModified > latest {
			latest = p.DateModified
			out.PledgePrice, out.PledgeCurrency, out.PledgeOnSale = p.Price, p.Currency, p.OnSale == 1
		}
	}
	return nil, out, nil
}

func num(v any) float64 {
	f, _ := v.(float64)
	return f
}

// ---- uex_fuel_prices ----

type FuelPricesInput struct {
	Location string `json:"location,omitempty" jsonschema:"a terminal, city, station, outpost, moon, planet or star system, by name or kind:id"`
	Fuel     string `json:"fuel,omitempty" jsonschema:"hydrogen or quantum; both if omitted"`
	Limit    int    `json:"limit,omitempty" jsonschema:"maximum rows (default 20, max 200)"`
}

type FuelPrice struct {
	Fuel       string  `json:"fuel"`
	Terminal   string  `json:"terminal"`
	TerminalID int     `json:"terminal_id"`
	Location   string  `json:"location,omitempty"`
	Price      float64 `json:"price" jsonschema:"aUEC per unit of fuel, as reported by UEX"`
	Updated    string  `json:"updated,omitempty"`
}

type FuelPricesOutput struct {
	Prices []FuelPrice `json:"prices" jsonschema:"cheapest first"`
	Total  int         `json:"total" jsonschema:"rows found before applying limit"`
}

func (d *Deps) fuelPrices(ctx context.Context, _ *mcp.CallToolRequest, in FuelPricesInput) (*mcp.CallToolResult, FuelPricesOutput, error) {
	out := FuelPricesOutput{Prices: []FuelPrice{}}
	fuel := strings.ToLower(strings.TrimSpace(in.Fuel))
	switch fuel {
	case "", "hydrogen", "quantum":
	default:
		return nil, out, fmt.Errorf("unknown fuel %q (use hydrogen or quantum)", in.Fuel)
	}
	var loc *location
	if in.Location != "" {
		var err error
		if loc, err = d.resolveLocation(ctx, in.Location); err != nil {
			return nil, out, fmt.Errorf("location: %w", err)
		}
	}
	rows, err := uex.List[uex.TerminalPrice](ctx, d.Client, "fuel_prices_all", nil, uex.TTLPrices)
	if err != nil {
		return nil, out, err
	}
	for _, r := range rows {
		if r.PriceBuy <= 0 || (loc != nil && !loc.terminals[r.IDTerminal]) ||
			(fuel != "" && !strings.Contains(strings.ToLower(r.CommodityName), fuel)) {
			continue
		}
		out.Prices = append(out.Prices, FuelPrice{
			Fuel: r.CommodityName, Terminal: r.TerminalName, TerminalID: r.IDTerminal,
			Location: d.terminalPlace(ctx, r.IDTerminal), Price: r.PriceBuy, Updated: isoTime(r.DateModified),
		})
	}
	sort.SliceStable(out.Prices, func(i, j int) bool {
		a, b := out.Prices[i], out.Prices[j]
		if a.Fuel != b.Fuel {
			return a.Fuel < b.Fuel
		}
		return a.Price < b.Price
	})
	out.Total = len(out.Prices)
	if limit := clampLimit(in.Limit, 20, 200); len(out.Prices) > limit {
		out.Prices = out.Prices[:limit]
	}
	return nil, out, nil
}
