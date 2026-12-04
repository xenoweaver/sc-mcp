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

// ---- uex_commodity_market ----

type CommodityMarketInput struct {
	Commodity    string `json:"commodity" jsonschema:"commodity name, code or commodity:id"`
	Terminal     string `json:"terminal,omitempty" jsonschema:"a trade terminal (or a place with exactly one) whose price history to include, by name or kind:id"`
	HistoryLimit int    `json:"history_limit,omitempty" jsonschema:"maximum history entries, newest first (default 10, max 100)"`
}

type PriceSummary struct {
	Last     float64 `json:"last" jsonschema:"latest average across terminals, aUEC per SCU"`
	Min      float64 `json:"min"`
	Max      float64 `json:"max"`
	AvgWeek  float64 `json:"avg_week"`
	AvgMonth float64 `json:"avg_month"`
}

type HistoryPoint struct {
	Date         string  `json:"date" jsonschema:"report time (UTC)"`
	BuyPrice     float64 `json:"buy_price,omitempty"`
	SCUAvailable float64 `json:"scu_available,omitempty"`
	BuyStock     string  `json:"buy_stock,omitempty"`
	SellPrice    float64 `json:"sell_price,omitempty"`
	SCUDemand    float64 `json:"scu_demand,omitempty"`
	SellStock    string  `json:"sell_stock,omitempty"`
}

type CommodityMarketOutput struct {
	Commodity       string         `json:"commodity"`
	Buy             *PriceSummary  `json:"buy,omitempty" jsonschema:"what players pay; absent if the commodity cannot be bought"`
	Sell            *PriceSummary  `json:"sell,omitempty" jsonschema:"what players receive; absent if the commodity cannot be sold"`
	HistoryTerminal string         `json:"history_terminal,omitempty"`
	History         []HistoryPoint `json:"history,omitempty"`
}

func (d *Deps) commodityMarket(ctx context.Context, _ *mcp.CallToolRequest, in CommodityMarketInput) (*mcp.CallToolResult, CommodityMarketOutput, error) {
	var out CommodityMarketOutput
	c, err := d.resolveCommodity(ctx, in.Commodity)
	if err != nil {
		return nil, out, err
	}
	out.Commodity = c.Name
	q := url.Values{"id_commodity": {strconv.Itoa(c.ID)}}

	// Resolve the terminal before any request so bad input fails fast.
	var terminalID int
	if in.Terminal != "" {
		loc, err := d.resolveLocation(ctx, in.Terminal, "commodity")
		if err != nil {
			return nil, out, fmt.Errorf("terminal: %w", err)
		}
		if len(loc.terminals) != 1 {
			ts, _ := d.Ref.TerminalsAt(ctx, loc.entity, "commodity")
			var b strings.Builder
			fmt.Fprintf(&b, "%q has %d trade terminals; pick one:", loc.entity.Name, len(ts))
			for _, t := range ts {
				fmt.Fprintf(&b, "\n  terminal:%d  %s", t.ID, t.Name)
			}
			return nil, out, fmt.Errorf("%s", b.String())
		}
		for id := range loc.terminals {
			terminalID = id
		}
	}

	avgs, err := uex.List[uex.CommodityAverage](ctx, d.Client, "commodities_averages", q, uex.TTLPrices)
	if err != nil {
		return nil, out, err
	}
	if len(avgs) > 0 {
		a := avgs[0]
		if a.PriceBuy > 0 || a.PriceBuyAvgMonth > 0 {
			out.Buy = &PriceSummary{Last: a.PriceBuy, Min: a.PriceBuyMin, Max: a.PriceBuyMax,
				AvgWeek: a.PriceBuyAvgWeek, AvgMonth: a.PriceBuyAvgMonth}
		}
		if a.PriceSell > 0 || a.PriceSellAvgMonth > 0 {
			out.Sell = &PriceSummary{Last: a.PriceSell, Min: a.PriceSellMin, Max: a.PriceSellMax,
				AvgWeek: a.PriceSellAvgWeek, AvgMonth: a.PriceSellAvgMonth}
		}
	}

	if terminalID != 0 {
		q.Set("id_terminal", strconv.Itoa(terminalID))
		hist, err := uex.List[uex.PriceHistory](ctx, d.Client, "commodities_prices_history", q, uex.TTLReference)
		if err != nil {
			return nil, out, err
		}
		sort.SliceStable(hist, func(i, j int) bool { return hist[i].DateAdded > hist[j].DateAdded })
		if limit := clampLimit(in.HistoryLimit, 10, 100); len(hist) > limit {
			hist = hist[:limit]
		}
		if t, ok, _ := d.Ref.Terminal(ctx, terminalID); ok {
			out.HistoryTerminal = t.Name
		}
		out.History = []HistoryPoint{}
		for _, h := range hist {
			p := HistoryPoint{Date: isoTime(h.DateAdded)}
			if h.PriceBuy > 0 {
				p.BuyPrice, p.SCUAvailable, p.BuyStock = h.PriceBuy, h.SCUBuy, stockLevels[h.StatusBuy]
			}
			if h.PriceSell > 0 {
				p.SellPrice, p.SCUDemand, p.SellStock = h.PriceSell, h.SCUSell, stockLevels[h.StatusSell]
			}
			out.History = append(out.History, p)
		}
	}
	return nil, out, nil
}

// ---- uex_mining_prices ----

type MiningPricesInput struct {
	Commodity string `json:"commodity,omitempty" jsonschema:"raw commodity name such as Quantainium (Raw) or Gold (Ore), or commodity:id"`
	Location  string `json:"location,omitempty" jsonschema:"a terminal, station, city, outpost, moon, planet or star system, by name or kind:id"`
	Limit     int    `json:"limit,omitempty" jsonschema:"maximum rows (default 20, max 100)"`
}

type MiningPrice struct {
	Commodity  string  `json:"commodity"`
	Terminal   string  `json:"terminal"`
	TerminalID int     `json:"terminal_id"`
	Location   string  `json:"location,omitempty"`
	SellPrice  float64 `json:"sell_price" jsonschema:"aUEC per SCU the player receives for the raw commodity"`
	Updated    string  `json:"updated,omitempty" jsonschema:"when this price was last reported (UTC)"`
}

type MiningPricesOutput struct {
	Prices []MiningPrice `json:"prices" jsonschema:"highest price first within each commodity"`
	Total  int           `json:"total" jsonschema:"rows found before applying limit"`
}

func (d *Deps) miningPrices(ctx context.Context, _ *mcp.CallToolRequest, in MiningPricesInput) (*mcp.CallToolResult, MiningPricesOutput, error) {
	out := MiningPricesOutput{Prices: []MiningPrice{}}
	var commodityID int
	if in.Commodity != "" {
		c, err := d.resolveRawCommodity(ctx, in.Commodity)
		if err != nil {
			return nil, out, err
		}
		commodityID = c.ID
	}
	var loc *location
	if in.Location != "" {
		var err error
		if loc, err = d.resolveLocation(ctx, in.Location); err != nil {
			return nil, out, fmt.Errorf("location: %w", err)
		}
	}
	rows, err := uex.List[uex.TerminalPrice](ctx, d.Client, "commodities_raw_prices_all", nil, uex.TTLPrices)
	if err != nil {
		return nil, out, err
	}
	for _, r := range rows {
		if r.PriceSell <= 0 || (commodityID != 0 && r.IDCommodity != commodityID) ||
			(loc != nil && !loc.terminals[r.IDTerminal]) {
			continue
		}
		out.Prices = append(out.Prices, MiningPrice{
			Commodity: r.CommodityName, Terminal: r.TerminalName, TerminalID: r.IDTerminal,
			Location: d.terminalPlace(ctx, r.IDTerminal), SellPrice: r.PriceSell, Updated: isoTime(r.DateModified),
		})
	}
	sort.SliceStable(out.Prices, func(i, j int) bool {
		a, b := out.Prices[i], out.Prices[j]
		if a.Commodity != b.Commodity {
			return a.Commodity < b.Commodity
		}
		return a.SellPrice > b.SellPrice
	})
	out.Total = len(out.Prices)
	if limit := clampLimit(in.Limit, 20, 100); len(out.Prices) > limit {
		out.Prices = out.Prices[:limit]
	}
	return nil, out, nil
}

// ---- uex_refineries ----

type RefineriesInput struct {
	Commodity      string `json:"commodity,omitempty" jsonschema:"raw commodity name such as Quantainium (Raw), or commodity:id"`
	Location       string `json:"location,omitempty" jsonschema:"a refinery station or a planet, moon or star system, by name or kind:id"`
	IncludeMethods bool   `json:"include_methods,omitempty" jsonschema:"also list the refining methods and their ratings"`
	Limit          int    `json:"limit,omitempty" jsonschema:"maximum yield rows (default 25, max 250)"`
}

type RefineryYieldOut struct {
	Commodity         string  `json:"commodity"`
	Refinery          string  `json:"refinery"`
	TerminalID        int     `json:"terminal_id"`
	Location          string  `json:"location,omitempty"`
	YieldBonusPercent float64 `json:"yield_bonus_percent" jsonschema:"latest reported bonus; negative is a penalty"`
	YieldBonusMonth   float64 `json:"yield_bonus_month_percent" jsonschema:"30-day average bonus"`
	Updated           string  `json:"updated,omitempty"`
}

type RefineryMethodOut struct {
	Name  string `json:"name"`
	Yield string `json:"yield"`
	Cost  string `json:"cost"`
	Speed string `json:"speed"`
}

type RefineriesOutput struct {
	Yields  []RefineryYieldOut  `json:"yields" jsonschema:"best bonus first"`
	Total   int                 `json:"total" jsonschema:"yield rows found before applying limit"`
	Methods []RefineryMethodOut `json:"methods,omitempty"`
}

func (d *Deps) refineries(ctx context.Context, _ *mcp.CallToolRequest, in RefineriesInput) (*mcp.CallToolResult, RefineriesOutput, error) {
	out := RefineriesOutput{Yields: []RefineryYieldOut{}}
	var commodityID int
	if in.Commodity != "" {
		c, err := d.resolveRawCommodity(ctx, in.Commodity)
		if err != nil {
			return nil, out, err
		}
		commodityID = c.ID
	}
	var loc *location
	if in.Location != "" {
		var err error
		if loc, err = d.resolveLocation(ctx, in.Location); err != nil {
			return nil, out, fmt.Errorf("location: %w", err)
		}
	}
	// The endpoint takes no filters; everything is filtered here.
	rows, err := uex.List[uex.RefineryYield](ctx, d.Client, "refineries_yields", nil, uex.TTLItems)
	if err != nil {
		return nil, out, err
	}
	for _, r := range rows {
		if (commodityID != 0 && r.IDCommodity != commodityID) || (loc != nil && !loc.terminals[r.IDTerminal]) {
			continue
		}
		out.Yields = append(out.Yields, RefineryYieldOut{
			Commodity: r.CommodityName, Refinery: r.TerminalName, TerminalID: r.IDTerminal,
			Location: d.terminalPlace(ctx, r.IDTerminal), YieldBonusPercent: r.Value,
			YieldBonusMonth: r.ValueMonth, Updated: isoTime(r.DateModified),
		})
	}
	sort.SliceStable(out.Yields, func(i, j int) bool {
		return out.Yields[i].YieldBonusPercent > out.Yields[j].YieldBonusPercent
	})
	out.Total = len(out.Yields)
	if limit := clampLimit(in.Limit, 25, 250); len(out.Yields) > limit {
		out.Yields = out.Yields[:limit]
	}

	if in.IncludeMethods {
		ms, err := uex.List[uex.RefineryMethod](ctx, d.Client, "refineries_methods", nil, uex.TTLItems)
		if err != nil {
			return nil, out, err
		}
		level := map[int]string{1: "low", 2: "medium", 3: "high"}
		speed := map[int]string{1: "slow", 2: "medium", 3: "fast"}
		for _, m := range ms {
			out.Methods = append(out.Methods, RefineryMethodOut{
				Name: m.Name, Yield: level[m.RatingYield], Cost: level[m.RatingCost], Speed: speed[m.RatingSpeed],
			})
		}
	}
	return nil, out, nil
}
