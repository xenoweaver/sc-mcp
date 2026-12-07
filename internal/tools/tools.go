// Package tools defines the MCP tools exposed by the server.
package tools

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/xenoweaver/sc-mcp/internal/refdata"
	"github.com/xenoweaver/sc-mcp/internal/scwiki"
	"github.com/xenoweaver/sc-mcp/internal/uex"
)

// Instructions is sent to clients as the server's usage guidance.
const Instructions = `Star Citizen trade data from UEX (uexcorp.space). Prices are community-reported estimates, not live game values.
Tools accept names (e.g. "Area 18", "Laranite", "CRU-L1") wherever a commodity or location is expected. If a name is ambiguous the error lists candidates as kind:id (e.g. "terminal:12"); pass that form back. Use uex_search to explore names.
Prices are in aUEC per SCU. "Buy" always means the player buying from a terminal, "sell" the player selling to it.
Crafting blueprints, missions, ship loadouts and item statistics (the sc_ tools) come from the Star Citizen Wiki API (api.star-citizen.wiki), taken from game files; credit it when presenting that data. Their costs are estimates from UEX prices.

For ship upgrade questions, start with sc_ship_loadout to see what fits, find candidates with sc_components, then compare whole builds with sc_loadout.`

// Deps are the services tools depend on.
type Deps struct {
	Client *uex.Client
	Ref    *refdata.Index
	Wiki   *scwiki.Client

	gunsMu sync.Mutex
	guns   map[string]*shipGuns // hardpoint search cache, by ship name
}

// Register adds all tools to s.
func Register(s *mcp.Server, d *Deps) {
	mcp.AddTool(s, &mcp.Tool{
		Name:  "uex_search",
		Title: "Search UEX names",
		Description: "Find Star Citizen commodities, terminals, locations (star systems, planets, moons, space stations, cities, outposts) " +
			"and vehicles by name or code. Returns each match's kind and id, usable as kind:id in other tools.",
		Annotations: readOnly(),
	}, d.search)

	mcp.AddTool(s, &mcp.Tool{
		Name:  "uex_trade_routes",
		Title: "Find trade routes",
		Description: "Find profitable commodity trade routes. Give an origin (where to buy), a commodity, or both; optionally a destination. " +
			"Set cargo_scu to your ship's cargo capacity and investment to your budget so profit is computed for your situation.",
		Annotations: readOnly(),
	}, d.tradeRoutes)

	mcp.AddTool(s, &mcp.Tool{
		Name:  "uex_commodity_prices",
		Title: "Commodity prices",
		Description: "Buy and sell prices of commodities at trade terminals. Give a commodity to compare terminals, a location to list " +
			"what it trades, or both.",
		Annotations: readOnly(),
	}, d.commodityPrices)

	mcp.AddTool(s, &mcp.Tool{
		Name:  "uex_commodity_market",
		Title: "Commodity market overview",
		Description: "Universe-wide average, minimum and maximum buy and sell prices for one commodity. " +
			"Also give a terminal to get that terminal's recent price history.",
		Annotations: readOnly(),
	}, d.commodityMarket)

	mcp.AddTool(s, &mcp.Tool{
		Name:  "uex_mining_prices",
		Title: "Raw ore prices",
		Description: "Prices refineries and ore buyers pay for unrefined (raw) mined commodities such as \"Gold (Ore)\". " +
			"Filter by raw commodity, by location, or both.",
		Annotations: readOnly(),
	}, d.miningPrices)

	mcp.AddTool(s, &mcp.Tool{
		Name:  "uex_refineries",
		Title: "Refinery yields and methods",
		Description: "Refinery yield bonuses (percent, can be negative) per raw commodity and refinery, to choose where to refine. " +
			"Optionally lists the refining methods with their yield, cost and speed ratings.",
		Annotations: readOnly(),
	}, d.refineries)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "uex_item_prices",
		Title:       "Item prices",
		Description: "Where to buy or sell items: armor, weapons, ship components, clothing and other gear. Matches items by name.",
		Annotations: readOnly(),
	}, d.itemPrices)

	mcp.AddTool(s, &mcp.Tool{
		Name:  "uex_vehicles",
		Title: "Ship and vehicle details",
		Description: "Specifications of one ship or ground vehicle, with in-game purchase and rental locations and prices, " +
			"its pledge-store price and its loaners.",
		Annotations: readOnly(),
	}, d.vehicle)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "uex_fuel_prices",
		Title:       "Fuel prices",
		Description: "Hydrogen and quantum fuel prices at refuelling terminals, cheapest first. Optionally filter by location or fuel type.",
		Annotations: readOnly(),
	}, d.fuelPrices)

	mcp.AddTool(s, &mcp.Tool{
		Name:  "uex_terminals",
		Title: "List terminals",
		Description: "List terminals (trade, item shops, ship sales and rentals, fuel, ore sales) at a location and/or of a type, " +
			"with their facilities such as freight elevators and docking ports.",
		Annotations: readOnly(),
	}, d.listTerminals)

	mcp.AddTool(s, &mcp.Tool{
		Name:  "uex_locations",
		Title: "Browse locations",
		Description: "Browse the location hierarchy: star systems, or the planets, moons, space stations, cities and outposts " +
			"inside a star system, planet or moon, with their facilities.",
		Annotations: readOnly(),
	}, d.locations)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "uex_distances",
		Title:       "Distance between locations",
		Description: "Travel distance in gigametres between two locations that have terminals.",
		Annotations: readOnly(),
	}, d.distance)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "uex_status",
		Title:       "UEX data status",
		Description: "Current live and PTU game versions known to UEX, whether the server is authenticated, and how much reference data is loaded.",
		Annotations: readOnly(),
	}, d.status)

	mcp.AddTool(s, &mcp.Tool{
		Name:  "sc_blueprints",
		Title: "Search crafting blueprints",
		Description: "Search Star Citizen crafting blueprints by crafted item name, by ingredient (what can I craft with X?) " +
			"or by item type. Returns ingredients, craft time and how many missions unlock each blueprint.",
		Annotations: readOnly(),
	}, d.blueprints)

	mcp.AddTool(s, &mcp.Tool{
		Name:  "sc_blueprint_details",
		Title: "Crafting blueprint details",
		Description: "Full details of one crafting blueprint: ingredients by slot with estimated material cost from UEX prices, " +
			"the finished item's shop price for comparison, how material quality affects stats, the missions that unlock it, " +
			"and what dismantling returns.",
		Annotations: readOnly(),
	}, d.blueprintDetails)

	mcp.AddTool(s, &mcp.Tool{
		Name:  "sc_missions",
		Title: "Search missions",
		Description: "Search Star Citizen missions by who gives them, star system, title text, legality, or the crafting blueprints " +
			"they award (e.g. which missions give a gatling blueprint, or what blueprints a given contractor's missions award). " +
			"Returns requirements, enemy counts and blueprint rewards.",
		Annotations: readOnly(),
	}, d.missions)

	mcp.AddTool(s, &mcp.Tool{
		Name:  "sc_ship_loadout",
		Title: "Ship hardpoints and stock loadout",
		Description: "A ship's weapon hardpoints and component slots with the sizes they accept and what is fitted as stock, " +
			"plus stock damage, shields, speed and emission signature. Use it to check what fits before recommending upgrades. " +
			"Without a ship, it searches instead: give gun_size and role to list the ships of that role with a gun hardpoint of that size " +
			"(e.g. which fighters can mount a size 4 gun).",
		Annotations: readOnly(),
	}, d.shipLoadout)

	mcp.AddTool(s, &mcp.Tool{
		Name:  "sc_components",
		Title: "Ship weapon and component statistics",
		Description: "Statistics and prices of ship weapons and components: size, grade, class, damage, projectile speed, ammo, " +
			"shield, power, quantum and emission figures as they apply. List a type filtered by size, class (e.g. Stealth), " +
			"grade or words (e.g. size 3 gatlings, size 1 stealth coolers), or give just a query naming one item.",
		Annotations: readOnly(),
	}, d.components)

	mcp.AddTool(s, &mcp.Tool{
		Name:  "sc_loadout",
		Title: "Fit a ship loadout",
		Description: "Fit chosen guns and components to a ship: reports parts that do not fit, each part's statistics, and totals " +
			"for damage, shields, power and cooling beside the stock loadout, plus purchase cost. Unspecified slots keep stock parts.",
		Annotations: readOnly(),
	}, d.loadout)
}

func readOnly() *mcp.ToolAnnotations {
	open := true
	return &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &open}
}

func clampLimit(n, def, max int) int {
	switch {
	case n <= 0:
		return def
	case n > max:
		return max
	}
	return n
}

func isoTime(unix int64) string {
	if unix <= 0 {
		return ""
	}
	return time.Unix(unix, 0).UTC().Format("2006-01-02T15:04Z")
}

func joinPlace(parts ...string) string {
	var out []string
	for _, p := range parts {
		if p != "" && (len(out) == 0 || out[len(out)-1] != p) {
			out = append(out, p)
		}
	}
	return strings.Join(out, " > ")
}

// location is a resolved place together with the terminals found there.
type location struct {
	entity    refdata.Entity
	terminals map[int]bool
}

// resolveLocation resolves ref to a place and collects its terminals,
// restricted to the given terminal types if any.
func (d *Deps) resolveLocation(ctx context.Context, ref string, types ...string) (*location, error) {
	filter := func(e refdata.Entity) bool {
		return e.Kind != refdata.KindTerminal || len(types) == 0 || slices.Contains(types, e.TerminalType)
	}
	e, err := d.Ref.Resolve(ctx, ref, filter, refdata.LocationKinds...)
	if err != nil {
		return nil, err
	}
	ts, err := d.Ref.TerminalsAt(ctx, e, types...)
	if err != nil {
		return nil, err
	}
	if len(ts) == 0 {
		return nil, fmt.Errorf("%s %q has no %sterminals", e.Kind, e.Name, typeLabel(types))
	}
	loc := &location{entity: e, terminals: make(map[int]bool, len(ts))}
	for _, t := range ts {
		loc.terminals[t.ID] = true
	}
	return loc, nil
}

func typeLabel(types []string) string {
	if len(types) == 0 {
		return ""
	}
	return strings.Join(types, "/") + " "
}

// terminalPlace describes where terminal id is, or "" if it is not indexed.
func (d *Deps) terminalPlace(ctx context.Context, id int) string {
	t, ok, err := d.Ref.Terminal(ctx, id)
	if err != nil || !ok {
		return ""
	}
	return refdata.TerminalPlace(t)
}

func (d *Deps) resolveRawCommodity(ctx context.Context, ref string) (refdata.Entity, error) {
	return d.Ref.Resolve(ctx, ref, func(e refdata.Entity) bool { return e.Raw }, refdata.KindCommodity)
}

func (d *Deps) resolveCommodity(ctx context.Context, ref string) (refdata.Entity, error) {
	return d.Ref.Resolve(ctx, ref, nil, refdata.KindCommodity)
}
