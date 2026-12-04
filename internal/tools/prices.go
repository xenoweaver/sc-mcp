package tools

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/xenoweaver/sc-mcp/internal/uex"
)

const (
	terminalsPerRequest = 10 // API limit on comma-separated id_terminal
	maxPriceTerminals   = 60
)

type CommodityPricesInput struct {
	Commodity string `json:"commodity,omitempty" jsonschema:"commodity name, code or commodity:id. Required unless location is given"`
	Location  string `json:"location,omitempty" jsonschema:"a terminal, city, space station, outpost, moon, planet or star system, by name or kind:id. Required unless commodity is given"`
	Side      string `json:"side,omitempty" jsonschema:"buy = only where the player can buy (cheapest first); sell = only where the player can sell (highest first); any (default)"`
	Limit     int    `json:"limit,omitempty" jsonschema:"maximum rows (default 20, max 100)"`
}

type PriceOut struct {
	Commodity      string  `json:"commodity"`
	Terminal       string  `json:"terminal"`
	TerminalID     int     `json:"terminal_id"`
	Location       string  `json:"location"`
	BuyPrice       float64 `json:"buy_price,omitempty" jsonschema:"aUEC per SCU the player pays; absent if not sold here"`
	BuyAvgMonth    float64 `json:"buy_price_avg_month,omitempty"`
	SCUAvailable   float64 `json:"scu_available,omitempty" jsonschema:"SCU last reported available to buy"`
	BuyStock       string  `json:"buy_stock,omitempty" jsonschema:"terminal inventory level when buying"`
	SellPrice      float64 `json:"sell_price,omitempty" jsonschema:"aUEC per SCU the player receives; absent if not bought here"`
	SellAvgMonth   float64 `json:"sell_price_avg_month,omitempty"`
	SCUDemand      float64 `json:"scu_demand,omitempty" jsonschema:"SCU last reported the terminal will accept"`
	SellStock      string  `json:"sell_stock,omitempty" jsonschema:"terminal inventory level when selling; lower means more demand"`
	ContainerSizes string  `json:"container_sizes,omitempty" jsonschema:"SCU container sizes handled"`
	PlayerOwned    bool    `json:"player_owned,omitempty"`
	Updated        string  `json:"updated,omitempty" jsonschema:"when this price was last reported (UTC)"`
}

type CommodityPricesOutput struct {
	Prices []PriceOut `json:"prices"`
	Total  int        `json:"total" jsonschema:"rows found before applying limit"`
}

var stockLevels = map[int]string{
	1: "out of stock", 2: "very low", 3: "low", 4: "medium", 5: "high", 6: "very high", 7: "full",
}

func (d *Deps) commodityPrices(ctx context.Context, _ *mcp.CallToolRequest, in CommodityPricesInput) (*mcp.CallToolResult, CommodityPricesOutput, error) {
	out := CommodityPricesOutput{Prices: []PriceOut{}}
	fail := func(err error) (*mcp.CallToolResult, CommodityPricesOutput, error) { return nil, out, err }

	if in.Commodity == "" && in.Location == "" {
		return fail(fmt.Errorf("give a commodity, a location, or both"))
	}
	side := strings.ToLower(in.Side)
	switch side {
	case "", "any", "buy", "sell":
	default:
		return fail(fmt.Errorf("unknown side %q (use buy, sell or any)", in.Side))
	}

	var loc *location
	if in.Location != "" {
		var err error
		if loc, err = d.resolveLocation(ctx, in.Location, "commodity"); err != nil {
			return fail(fmt.Errorf("location: %w", err))
		}
	}

	var queries []url.Values
	if in.Commodity != "" {
		c, err := d.resolveCommodity(ctx, in.Commodity)
		if err != nil {
			return fail(err)
		}
		queries = []url.Values{{"id_commodity": {strconv.Itoa(c.ID)}}}
	} else {
		if len(loc.terminals) > maxPriceTerminals {
			return fail(fmt.Errorf("%q covers %d trade terminals; name a commodity too, or pick a smaller location",
				loc.entity.Name, len(loc.terminals)))
		}
		ids := make([]int, 0, len(loc.terminals))
		for id := range loc.terminals {
			ids = append(ids, id)
		}
		sort.Ints(ids) // stable cache keys
		for i := 0; i < len(ids); i += terminalsPerRequest {
			chunk := ids[i:min(i+terminalsPerRequest, len(ids))]
			strs := make([]string, len(chunk))
			for j, id := range chunk {
				strs[j] = strconv.Itoa(id)
			}
			queries = append(queries, url.Values{"id_terminal": {strings.Join(strs, ",")}})
		}
	}

	for _, q := range queries {
		rows, err := uex.List[uex.CommodityPrice](ctx, d.Client, "commodities_prices", q, uex.TTLPrices)
		if err != nil {
			return fail(err)
		}
		for _, r := range rows {
			if loc != nil && !loc.terminals[r.IDTerminal] {
				continue
			}
			if (side == "buy" && r.PriceBuy <= 0) || (side == "sell" && r.PriceSell <= 0) {
				continue
			}
			if r.PriceBuy <= 0 && r.PriceSell <= 0 {
				continue
			}
			p := PriceOut{
				Commodity:  r.CommodityName,
				Terminal:   r.TerminalName,
				TerminalID: r.IDTerminal,
				Location: joinPlace(r.StarSystemName, r.PlanetName, r.MoonName,
					firstNonEmpty(r.SpaceStationName, r.CityName, r.OutpostName)),
				ContainerSizes: r.ContainerSizes,
				PlayerOwned:    r.PlayerOwned == 1,
				Updated:        isoTime(r.DateModified),
			}
			if r.PriceBuy > 0 {
				p.BuyPrice, p.BuyAvgMonth, p.SCUAvailable = r.PriceBuy, r.PriceBuyAvgMonth, r.SCUBuy
				p.BuyStock = stockLevels[r.StatusBuy]
			}
			if r.PriceSell > 0 {
				p.SellPrice, p.SellAvgMonth, p.SCUDemand = r.PriceSell, r.PriceSellAvgMonth, r.SCUSell
				p.SellStock = stockLevels[r.StatusSell]
			}
			out.Prices = append(out.Prices, p)
		}
	}

	sort.SliceStable(out.Prices, func(i, j int) bool {
		a, b := out.Prices[i], out.Prices[j]
		switch side {
		case "buy":
			return a.BuyPrice < b.BuyPrice
		case "sell":
			return a.SellPrice > b.SellPrice
		}
		if a.Commodity != b.Commodity {
			return a.Commodity < b.Commodity
		}
		return a.Terminal < b.Terminal
	})
	out.Total = len(out.Prices)
	if limit := clampLimit(in.Limit, 20, 100); len(out.Prices) > limit {
		out.Prices = out.Prices[:limit]
	}
	return nil, out, nil
}

func firstNonEmpty(parts ...string) string {
	for _, p := range parts {
		if p != "" {
			return p
		}
	}
	return ""
}
