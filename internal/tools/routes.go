package tools

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strconv"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/xenoweaver/sc-mcp/internal/refdata"
	"github.com/xenoweaver/sc-mcp/internal/uex"
)

// maxOriginQueries bounds how many per-terminal route requests one call makes.
const maxOriginQueries = 8

type TradeRoutesInput struct {
	Origin      string  `json:"origin,omitempty" jsonschema:"where to buy: a terminal, city, space station, outpost, moon or planet, by name or kind:id. Required unless commodity is given"`
	Destination string  `json:"destination,omitempty" jsonschema:"where to sell: same forms as origin, or a star system"`
	Commodity   string  `json:"commodity,omitempty" jsonschema:"commodity name, code or commodity:id. Required unless origin is given"`
	CargoSCU    float64 `json:"cargo_scu,omitempty" jsonschema:"ship cargo capacity in SCU; caps the quantity traded"`
	Investment  float64 `json:"investment,omitempty" jsonschema:"budget in aUEC; caps the quantity bought"`
	SortBy      string  `json:"sort_by,omitempty" jsonschema:"profit (default), roi, margin, distance or score (UEX's own route ranking)"`
	Limit       int     `json:"limit,omitempty" jsonschema:"maximum routes (default 15, max 100)"`
}

type RouteOut struct {
	Commodity             string  `json:"commodity"`
	Origin                string  `json:"origin" jsonschema:"terminal to buy at"`
	OriginLocation        string  `json:"origin_location"`
	OriginTerminalID      int     `json:"origin_terminal_id"`
	Destination           string  `json:"destination" jsonschema:"terminal to sell at"`
	DestinationLocation   string  `json:"destination_location"`
	DestinationTerminalID int     `json:"destination_terminal_id"`
	BuyPrice              float64 `json:"buy_price" jsonschema:"aUEC per SCU at origin"`
	SellPrice             float64 `json:"sell_price" jsonschema:"aUEC per SCU at destination"`
	MarginPerSCU          float64 `json:"margin_per_scu"`
	ROIPercent            float64 `json:"roi_percent"`
	SCU                   float64 `json:"scu" jsonschema:"quantity traded: limited by origin stock, destination demand, cargo_scu and investment"`
	Investment            float64 `json:"investment" jsonschema:"aUEC spent buying scu at origin"`
	Profit                float64 `json:"profit" jsonschema:"aUEC profit for this quantity"`
	DistanceGM            float64 `json:"distance_gm,omitempty" jsonschema:"distance in gigametres, when known"`
	OriginContainers      string  `json:"origin_container_sizes,omitempty" jsonschema:"SCU container sizes handled at origin"`
	DestinationContainers string  `json:"destination_container_sizes,omitempty"`
	PlayerOwned           bool    `json:"player_owned,omitempty" jsonschema:"true if either terminal is player-owned"`
	Updated               string  `json:"updated,omitempty" jsonschema:"when UEX last computed this route (UTC)"`
}

type TradeRoutesOutput struct {
	Routes []RouteOut `json:"routes"`
	Total  int        `json:"total" jsonschema:"profitable routes found before applying limit"`
	Note   string     `json:"note,omitempty"`
}

func (d *Deps) tradeRoutes(ctx context.Context, _ *mcp.CallToolRequest, in TradeRoutesInput) (*mcp.CallToolResult, TradeRoutesOutput, error) {
	out := TradeRoutesOutput{Routes: []RouteOut{}}
	fail := func(err error) (*mcp.CallToolResult, TradeRoutesOutput, error) { return nil, out, err }

	if in.Origin == "" && in.Commodity == "" {
		return fail(fmt.Errorf("give an origin, a commodity, or both"))
	}
	less, err := routeSorter(in.SortBy)
	if err != nil {
		return fail(err)
	}

	base := url.Values{}
	if in.Commodity != "" {
		c, err := d.resolveCommodity(ctx, in.Commodity)
		if err != nil {
			return fail(err)
		}
		base.Set("id_commodity", strconv.Itoa(c.ID))
	}

	var origin, dest *location
	if in.Origin != "" {
		if origin, err = d.resolveLocation(ctx, in.Origin, "commodity"); err != nil {
			return fail(fmt.Errorf("origin: %w", err))
		}
	}
	if in.Destination != "" {
		if dest, err = d.resolveLocation(ctx, in.Destination, "commodity"); err != nil {
			return fail(fmt.Errorf("destination: %w", err))
		}
		// Narrow server-side where the API can; the rest is filtered below.
		switch {
		case dest.entity.Kind == refdata.KindPlanet:
			base.Set("id_planet_destination", strconv.Itoa(dest.entity.ID))
		case len(dest.terminals) == 1:
			for id := range dest.terminals {
				base.Set("id_terminal_destination", strconv.Itoa(id))
			}
		}
	}

	// Work out which requests cover the origin.
	var queries []url.Values
	with := func(k string, id int) url.Values {
		q := url.Values{}
		for key, v := range base {
			q[key] = v
		}
		q.Set(k, strconv.Itoa(id))
		return q
	}
	switch {
	case origin == nil:
		queries = []url.Values{base}
	case origin.entity.Kind == refdata.KindPlanet:
		queries = []url.Values{with("id_planet_origin", origin.entity.ID)}
	case origin.entity.Kind != refdata.KindStarSystem && len(origin.terminals) <= maxOriginQueries:
		for id := range origin.terminals {
			queries = append(queries, with("id_terminal_origin", id))
		}
	case base.Has("id_commodity"):
		queries = []url.Values{base} // filtered to the origin below
	default:
		return fail(fmt.Errorf("origin %q covers %d trade terminals; name a commodity too, or pick a planet, station, city or terminal",
			origin.entity.Name, len(origin.terminals)))
	}

	var rows []uex.Route
	for _, q := range queries {
		rs, err := uex.List[uex.Route](ctx, d.Client, "commodities_routes", q, uex.TTLPrices)
		if err != nil {
			return fail(err)
		}
		rows = append(rows, rs...)
	}

	seen := map[[3]int]bool{}
	for _, r := range rows {
		key := [3]int{r.IDCommodity, r.IDTerminalOrigin, r.IDTerminalDestination}
		if seen[key] {
			continue
		}
		seen[key] = true
		if origin != nil && !origin.terminals[r.IDTerminalOrigin] {
			continue
		}
		if dest != nil && !dest.terminals[r.IDTerminalDestination] {
			continue
		}
		if ro, ok := buildRoute(r, in.CargoSCU, in.Investment); ok {
			out.Routes = append(out.Routes, ro)
		}
	}

	sort.SliceStable(out.Routes, func(i, j int) bool { return less(out.Routes[i], out.Routes[j]) })
	out.Total = len(out.Routes)
	if limit := clampLimit(in.Limit, 15, 100); len(out.Routes) > limit {
		out.Routes = out.Routes[:limit]
	}
	if out.Total == 0 {
		out.Note = "No profitable routes found for these filters."
	}
	return nil, out, nil
}

// buildRoute sizes a route for the given cargo and budget limits (0 = no
// limit). It reports false for routes with nothing to trade or no profit.
func buildRoute(r uex.Route, cargoSCU, investment float64) (RouteOut, bool) {
	scu := r.SCUReachable
	if scu <= 0 {
		scu = math.Min(r.SCUOrigin, r.SCUDestination)
	}
	if cargoSCU > 0 {
		scu = math.Min(scu, cargoSCU)
	}
	if investment > 0 && r.PriceOrigin > 0 {
		scu = math.Min(scu, math.Floor(investment/r.PriceOrigin))
	}
	margin := r.PriceDestination - r.PriceOrigin
	if scu <= 0 || margin <= 0 || r.PriceOrigin <= 0 {
		return RouteOut{}, false
	}
	return RouteOut{
		Commodity:             r.CommodityName,
		Origin:                r.OriginTerminalName,
		OriginLocation:        joinPlace(r.OriginStarSystemName, r.OriginPlanetName),
		OriginTerminalID:      r.IDTerminalOrigin,
		Destination:           r.DestTerminalName,
		DestinationLocation:   joinPlace(r.DestStarSystemName, r.DestPlanetName),
		DestinationTerminalID: r.IDTerminalDestination,
		BuyPrice:              r.PriceOrigin,
		SellPrice:             r.PriceDestination,
		MarginPerSCU:          round2(margin),
		ROIPercent:            round2(margin / r.PriceOrigin * 100),
		SCU:                   scu,
		Investment:            math.Round(scu * r.PriceOrigin),
		Profit:                math.Round(scu * margin),
		DistanceGM:            r.Distance,
		OriginContainers:      r.ContainerSizesOrigin,
		DestinationContainers: r.ContainerSizesDest,
		PlayerOwned:           r.OriginPlayerOwned == 1 || r.DestPlayerOwned == 1,
		Updated:               isoTime(r.DateAdded),
	}, true
}

func routeSorter(by string) (func(a, b RouteOut) bool, error) {
	switch by {
	case "", "profit", "score":
		// UEX's score is not exposed in the output; profit is the closest
		// ordering once quantities are resized for cargo and budget.
		return func(a, b RouteOut) bool { return a.Profit > b.Profit }, nil
	case "roi":
		return func(a, b RouteOut) bool { return a.ROIPercent > b.ROIPercent }, nil
	case "margin":
		return func(a, b RouteOut) bool { return a.MarginPerSCU > b.MarginPerSCU }, nil
	case "distance":
		return func(a, b RouteOut) bool {
			// Unknown distances (0) sort last.
			if (a.DistanceGM == 0) != (b.DistanceGM == 0) {
				return b.DistanceGM == 0
			}
			return a.DistanceGM < b.DistanceGM
		}, nil
	}
	return nil, fmt.Errorf("unknown sort_by %q (use profit, roi, margin or distance)", by)
}

func round2(f float64) float64 { return math.Round(f*100) / 100 }
