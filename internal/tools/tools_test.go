package tools

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/xenoweaver/sc-mcp/internal/refdata"
	"github.com/xenoweaver/sc-mcp/internal/scwiki"
	"github.com/xenoweaver/sc-mcp/internal/uex"
)

// fixtures is a tiny universe: one system, two planets, a city with one
// trade terminal, a station with two, and an item shop that must be ignored.
var fixtures = map[string]string{
	"star_systems":   `[{"id":68,"name":"Stanton","code":"ST","is_available":1},{"id":1,"name":"78 Leonis","code":"78","is_available":0}]`,
	"planets":        `[{"id":4,"id_star_system":68,"name":"ArcCorp","code":"ARC","is_available":1,"star_system_name":"Stanton"},{"id":190,"id_star_system":68,"name":"MicroTech","code":"MIC","is_available":1,"star_system_name":"Stanton"}]`,
	"moons":          `[]`,
	"cities":         `[{"id":1,"id_star_system":68,"id_planet":4,"name":"Area 18","code":"AR18","is_available":1,"star_system_name":"Stanton","planet_name":"ArcCorp"}]`,
	"space_stations": `[{"id":7,"id_star_system":68,"id_planet":190,"name":"Port Tressler","nickname":"Tressler","is_available":1,"has_refinery":1,"pad_types":"S,M,L","star_system_name":"Stanton","planet_name":"MicroTech"}]`,
	"outposts":       `[]`,
	"vehicles": `[{"id":9,"name":"C2 Hercules","name_full":"Crusader C2 Hercules","slug":"crus-c2","scu":696,"company_name":"Crusader Industries","crew":"2","pad_type":"L","is_cargo":1,"is_spaceship":1,"is_concept":0,"ids_vehicles_loaners":"10"},
		{"id":10,"name":"Aurora MR","name_full":"RSI Aurora MR","slug":"rsi-aurora-mr","scu":3}]`,
	"commodities_averages":       `[{"price_buy":8242,"price_buy_min":6040,"price_buy_max":8978,"price_buy_avg_week":8258,"price_buy_avg_month":8242,"price_sell":0}]`,
	"commodities_prices_history": `[{"price_sell":150,"scu_sell":40,"status_sell":2,"date_added":100},{"price_sell":160,"scu_sell":50,"status_sell":1,"date_added":200}]`,
	"commodities_raw_prices_all": `[{"id_commodity":3,"id_terminal":30,"price_sell":2672,"commodity_name":"Gold (Ore)","terminal_name":"Ore Sales"},{"id_commodity":4,"id_terminal":30,"price_sell":99,"commodity_name":"Iron (Ore)","terminal_name":"Ore Sales"}]`,
	"refineries_yields":          `[{"id_commodity":3,"id_terminal":30,"value":-5,"value_month":-4,"commodity_name":"Gold (Ore)","terminal_name":"Ore Sales"},{"id_commodity":4,"id_terminal":30,"value":7,"value_month":7,"commodity_name":"Iron (Ore)","terminal_name":"Ore Sales"}]`,
	"refineries_methods":         `[{"name":"Cormack","code":"COR","rating_yield":1,"rating_cost":2,"rating_speed":3}]`,
	"items_prices_all": `[{"id_item":1,"id_terminal":13,"price_buy":500,"item_name":"Venture Arms","item_uuid":"item-arms","terminal_name":"Cubby Blast"},
		{"id_item":1,"id_terminal":12,"price_buy":450,"item_name":"Venture Arms","item_uuid":"item-arms","terminal_name":"Cheaper Shop"},
		{"id_item":9,"id_terminal":13,"price_buy":30,"item_name":"Hadanite","item_uuid":"item-had","terminal_name":"Gem Shop"},
		{"id_item":2,"id_terminal":13,"price_buy":900,"item_name":"Venture Arms Rust","terminal_name":"Cubby Blast"},
		{"id_item":3,"id_terminal":13,"price_buy":50,"price_sell":20,"item_name":"Venture Helmet","terminal_name":"Cubby Blast"}]`,
	"vehicles_purchases_prices": `[{"id_terminal":13,"price_buy":5000000,"terminal_name":"Astro","star_system_name":"Stanton","planet_name":"ArcCorp","city_name":"Area 18"}]`,
	"vehicles_rentals_prices":   `[]`,
	"vehicles_prices":           `[{"id_vehicle":9,"price":400,"currency":"USD","on_sale":1,"date_modified":5},{"id_vehicle":9,"price":360,"currency":"USD","date_modified":1}]`,
	"fuel_prices_all":           `[{"id_commodity":87,"id_terminal":31,"price_buy":1800,"commodity_name":"Quantum Fuel","terminal_name":"Landing Services"},{"id_commodity":88,"id_terminal":31,"price_buy":300,"commodity_name":"Hydrogen Fuel","terminal_name":"Landing Services"}]`,
	"terminals_distances":       `{"orbit_name_origin":"ArcCorp","orbit_name_destination":"MicroTech","distance":"59"}`,
	"game_versions":             `{"live":"4.10.3","ptu":"5.0.0"}`,
	"commodities":               `[{"id":1,"name":"Agricium","code":"AGRI","slug":"agricium","kind":"Metal","is_available":1,"price_buy":8000},{"id":2,"name":"Agricultural Supplies","code":"AGRS","slug":"agricultural-supplies","kind":"Agricultural","is_available":1},{"id":33,"name":"Gold","code":"GOLD","kind":"Metal","is_available":1},{"id":3,"name":"Gold (Ore)","code":"GOLD","kind":"Metal","is_raw":1,"is_available":1},{"id":4,"name":"Iron (Ore)","code":"IRON","kind":"Metal","is_raw":1,"is_available":1}]`,
	"terminals": `[
		{"id":12,"id_star_system":68,"id_planet":4,"id_city":1,"name":"TDD - Area 18","nickname":"Area 18","code":"TDA18","type":"commodity","is_available":1,"star_system_name":"Stanton","planet_name":"ArcCorp","city_name":"Area 18"},
		{"id":13,"id_star_system":68,"id_planet":4,"id_city":1,"name":"Cubby Blast - Area 18","code":"CUBBY","type":"item","is_available":1,"star_system_name":"Stanton","planet_name":"ArcCorp","city_name":"Area 18"},
		{"id":20,"id_star_system":68,"id_planet":190,"id_space_station":7,"name":"Admin - Port Tressler","code":"PTADM","type":"commodity","is_available":1,"star_system_name":"Stanton","planet_name":"MicroTech","space_station_name":"Port Tressler"},
		{"id":21,"id_star_system":68,"id_planet":190,"id_space_station":7,"name":"TDD - Port Tressler","code":"PTTDD","type":"commodity","is_available":1,"star_system_name":"Stanton","planet_name":"MicroTech","space_station_name":"Port Tressler"},
		{"id":30,"id_star_system":68,"id_planet":190,"id_space_station":7,"name":"Ore Sales - Port Tressler","code":"PTORE","type":"commodity_raw","is_available":1,"is_refinery":1,"has_freight_elevator":1,"star_system_name":"Stanton","planet_name":"MicroTech","space_station_name":"Port Tressler"},
		{"id":31,"id_star_system":68,"id_planet":4,"id_city":1,"name":"Landing Services - Area 18","code":"LSA18","type":"fuel","is_available":1,"star_system_name":"Stanton","planet_name":"ArcCorp","city_name":"Area 18"}
	]`,
}

func route(origin, dest int, buy, sell, scu float64) string {
	b, _ := json.Marshal(map[string]any{
		"id_commodity": 1, "id_terminal_origin": origin, "id_terminal_destination": dest,
		"price_origin": buy, "price_destination": sell, "scu_origin": scu, "scu_destination": scu, "scu_reachable": scu,
		"distance": 59, "date_added": 1796401940, "commodity_name": "Agricium",
		"origin_terminal_name": "origin", "destination_terminal_name": "dest",
		"origin_star_system_name": "Stanton", "destination_star_system_name": "Stanton",
	})
	return string(b)
}

func newSession(t *testing.T) (*mcp.ClientSession, *[]string) {
	t.Helper()
	var requests []string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		res := strings.Trim(r.URL.Path, "/")
		requests = append(requests, res+"?"+r.URL.RawQuery)
		data, ok := fixtures[res]
		switch res {
		case "commodities_routes":
			q := r.URL.Query()
			switch q.Get("id_terminal_origin") {
			case "20":
				data, ok = "["+route(20, 12, 100, 150, 60)+","+route(20, 21, 100, 90, 60)+"]", true
			case "21":
				data, ok = "["+route(21, 12, 10, 40, 500)+"]", true
			}
		case "commodities_prices":
			data, ok = `[
				{"id_commodity":1,"id_terminal":12,"price_sell":150,"scu_sell":49,"status_sell":1,"commodity_name":"Agricium","terminal_name":"TDD - Area 18","star_system_name":"Stanton","planet_name":"ArcCorp","city_name":"Area 18","date_modified":1795945586},
				{"id_commodity":1,"id_terminal":20,"price_buy":100,"scu_buy":60,"status_buy":5,"commodity_name":"Agricium","terminal_name":"Admin - Port Tressler","star_system_name":"Stanton","planet_name":"MicroTech","space_station_name":"Port Tressler"},
				{"id_commodity":1,"id_terminal":21,"price_buy":10,"scu_buy":500,"status_buy":7,"commodity_name":"Agricium","terminal_name":"TDD - Port Tressler","star_system_name":"Stanton","planet_name":"MicroTech","space_station_name":"Port Tressler"}
			]`, true
		}
		if !ok {
			w.WriteHeader(400)
			w.Write([]byte(`{"status":"missing_required_input","http_code":400}`))
			return
		}
		w.Write([]byte(`{"status":"ok","http_code":200,"data":` + data + `}`))
	}))
	t.Cleanup(api.Close)

	client := uex.New(uex.Options{BaseURL: api.URL})
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	wikiAPI := httptest.NewServer(http.HandlerFunc(wikiHandler))
	t.Cleanup(wikiAPI.Close)
	Register(server, &Deps{Client: client, Ref: refdata.New(client), Wiki: scwiki.New(wikiAPI.URL, "", nil)})

	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	ss, err := server.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ss.Close() })
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs, &requests
}

// call invokes a tool and decodes its structured output into out. It returns
// the error text if the tool reported an error.
func call(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any, out any) string {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: protocol error: %v", name, err)
	}
	if res.IsError {
		return res.Content[0].(*mcp.TextContent).Text
	}
	b, _ := json.Marshal(res.StructuredContent)
	if err := json.Unmarshal(b, out); err != nil {
		t.Fatalf("%s: decoding output: %v", name, err)
	}
	return ""
}

func TestToolsListed(t *testing.T) {
	cs, _ := newSession(t)
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Tools) != 19 {
		t.Fatalf("want 19 tools, got %d", len(res.Tools))
	}
	for _, tool := range res.Tools {
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			t.Errorf("%s is not marked read-only", tool.Name)
		}
		if tool.OutputSchema == nil {
			t.Errorf("%s has no output schema", tool.Name)
		}
	}
}

func TestSearch(t *testing.T) {
	cs, _ := newSession(t)
	var out SearchOutput
	if msg := call(t, cs, "uex_search", map[string]any{"query": "area 18"}, &out); msg != "" {
		t.Fatal(msg)
	}
	if len(out.Results) == 0 || out.Results[0].Ref != "city:1" {
		t.Errorf("best match for 'area 18' should be city:1, got %+v", out.Results)
	}
	if msg := call(t, cs, "uex_search", map[string]any{"query": "78 Leonis"}, &out); msg != "" || len(out.Results) != 0 {
		t.Errorf("unavailable systems must not be indexed: %q %+v", msg, out.Results)
	}
	if msg := call(t, cs, "uex_search", map[string]any{"query": "x", "kinds": []string{"spaceship"}}, &out); !strings.Contains(msg, "unknown kind") {
		t.Errorf("want unknown kind error, got %q", msg)
	}
}

func TestTradeRoutes(t *testing.T) {
	cs, reqs := newSession(t)
	var out TradeRoutesOutput

	// A station with two trade terminals fans out to one request each; the
	// loss-making route is dropped and the rest are sorted by profit.
	if msg := call(t, cs, "uex_trade_routes", map[string]any{"origin": "Port Tressler"}, &out); msg != "" {
		t.Fatal(msg)
	}
	if out.Total != 2 {
		t.Fatalf("want 2 profitable routes, got %+v", out)
	}
	if r := out.Routes[0]; r.OriginTerminalID != 21 || r.Profit != 15000 || r.Investment != 5000 || r.ROIPercent != 300 {
		t.Errorf("top route = %+v", r)
	}
	var routeReqs int
	for _, r := range *reqs {
		if strings.HasPrefix(r, "commodities_routes?") {
			routeReqs++
		}
	}
	if routeReqs != 2 {
		t.Errorf("want 2 route requests, got %d: %v", routeReqs, *reqs)
	}

	// Cargo and budget both cap the quantity: 20 SCU of cargo, but only
	// 1500 aUEC buys 15 SCU at 100 from terminal 20.
	args := map[string]any{"origin": "terminal:20", "cargo_scu": 20, "investment": 1500}
	if msg := call(t, cs, "uex_trade_routes", args, &out); msg != "" {
		t.Fatal(msg)
	}
	if len(out.Routes) != 1 || out.Routes[0].SCU != 15 || out.Routes[0].Profit != 750 {
		t.Errorf("sized route = %+v", out.Routes)
	}

	// Destination filter.
	args = map[string]any{"origin": "Port Tressler", "destination": "MicroTech"}
	if msg := call(t, cs, "uex_trade_routes", args, &out); msg != "" || out.Total != 0 || out.Note == "" {
		t.Errorf("no profitable route stays on MicroTech: %q %+v", msg, out)
	}

	for name, tc := range map[string]struct {
		args map[string]any
		want string
	}{
		"nothing given":  {map[string]any{}, "give an origin"},
		"ambiguous":      {map[string]any{"commodity": "agric"}, "ambiguous"},
		"unknown origin": {map[string]any{"origin": "Narnia"}, "nothing found"},
		"bad sort":       {map[string]any{"origin": "Area 18", "sort_by": "vibes"}, "unknown sort_by"},
		"system origin":  {map[string]any{"origin": "Stanton"}, "name a commodity"},
	} {
		if msg := call(t, cs, "uex_trade_routes", tc.args, &out); !strings.Contains(msg, tc.want) {
			t.Errorf("%s: want error containing %q, got %q", name, tc.want, msg)
		}
	}
}

func TestCommodityPrices(t *testing.T) {
	cs, _ := newSession(t)
	var out CommodityPricesOutput

	if msg := call(t, cs, "uex_commodity_prices", map[string]any{"commodity": "AGRI", "side": "buy"}, &out); msg != "" {
		t.Fatal(msg)
	}
	if out.Total != 2 || out.Prices[0].BuyPrice != 10 || out.Prices[0].BuyStock != "full" || out.Prices[0].SellPrice != 0 {
		t.Errorf("buy side should list cheapest first: %+v", out.Prices)
	}

	args := map[string]any{"commodity": "Agricium", "location": "ArcCorp"}
	if msg := call(t, cs, "uex_commodity_prices", args, &out); msg != "" {
		t.Fatal(msg)
	}
	if out.Total != 1 || out.Prices[0].TerminalID != 12 || out.Prices[0].Location != "Stanton > ArcCorp > Area 18" {
		t.Errorf("location filter: %+v", out.Prices)
	}

	if msg := call(t, cs, "uex_commodity_prices", map[string]any{"location": "Area 18", "side": "up"}, &out); !strings.Contains(msg, "unknown side") {
		t.Errorf("want unknown side error, got %q", msg)
	}
}

func TestCommodityMarket(t *testing.T) {
	cs, _ := newSession(t)
	var out CommodityMarketOutput
	args := map[string]any{"commodity": "Agricium", "terminal": "Area 18"}
	if msg := call(t, cs, "uex_commodity_market", args, &out); msg != "" {
		t.Fatal(msg)
	}
	if out.Buy == nil || out.Buy.Min != 6040 || out.Sell != nil {
		t.Errorf("averages: buy=%+v sell=%+v", out.Buy, out.Sell)
	}
	if len(out.History) != 2 || out.History[0].SellPrice != 160 || out.History[0].SellStock != "out of stock" {
		t.Errorf("history should be newest first: %+v", out.History)
	}
	args["terminal"] = "Port Tressler"
	if msg := call(t, cs, "uex_commodity_market", args, &out); !strings.Contains(msg, "pick one") || !strings.Contains(msg, "terminal:21") {
		t.Errorf("a place with two trade terminals should list them, got %q", msg)
	}
}

func TestMiningAndRefineries(t *testing.T) {
	cs, _ := newSession(t)
	var mp MiningPricesOutput
	// "gold" must resolve to the raw commodity here, not refined Gold.
	if msg := call(t, cs, "uex_mining_prices", map[string]any{"commodity": "gold"}, &mp); msg != "" {
		t.Fatal(msg)
	}
	if mp.Total != 1 || mp.Prices[0].SellPrice != 2672 || mp.Prices[0].Location != "Stanton > MicroTech > Port Tressler" {
		t.Errorf("mining prices: %+v", mp.Prices)
	}
	if msg := call(t, cs, "uex_mining_prices", map[string]any{"location": "Area 18"}, &mp); msg != "" || mp.Total != 0 {
		t.Errorf("no ore buyers in Area 18: %q %+v", msg, mp)
	}

	var ro RefineriesOutput
	if msg := call(t, cs, "uex_refineries", map[string]any{"include_methods": true}, &ro); msg != "" {
		t.Fatal(msg)
	}
	if ro.Total != 2 || ro.Yields[0].YieldBonusPercent != 7 || len(ro.Methods) != 1 || ro.Methods[0].Speed != "fast" {
		t.Errorf("refineries: %+v", ro)
	}
}

func TestItemPrices(t *testing.T) {
	cs, _ := newSession(t)
	var out ItemPricesOutput
	// An exact name hides the longer "Venture Arms Rust".
	if msg := call(t, cs, "uex_item_prices", map[string]any{"item": "venture arms"}, &out); msg != "" {
		t.Fatal(msg)
	}
	if out.Total != 2 || out.Prices[0].BuyPrice != 450 || len(out.ItemsMatched) != 1 {
		t.Errorf("exact item: %+v", out)
	}
	if msg := call(t, cs, "uex_item_prices", map[string]any{"item": "venture"}, &out); msg != "" || out.Total != 4 || len(out.ItemsMatched) != 3 {
		t.Errorf("partial item: %q %+v", msg, out)
	}
	args := map[string]any{"item": "venture", "side": "sell", "location": "ArcCorp"}
	if msg := call(t, cs, "uex_item_prices", args, &out); msg != "" || out.Total != 1 || out.Prices[0].SellPrice != 20 {
		t.Errorf("sell side: %q %+v", msg, out)
	}
}

func TestVehicle(t *testing.T) {
	cs, _ := newSession(t)
	var out VehicleOutput
	if msg := call(t, cs, "uex_vehicles", map[string]any{"vehicle": "c2 hercules"}, &out); msg != "" {
		t.Fatal(msg)
	}
	if out.Name != "Crusader C2 Hercules" || out.CargoSCU != 696 || strings.Join(out.Roles, ",") != "cargo,spaceship" {
		t.Errorf("vehicle: %+v", out)
	}
	if len(out.BuyAt) != 1 || out.BuyAt[0].Location != "Stanton > ArcCorp > Area 18" || len(out.RentAt) != 0 {
		t.Errorf("offers: buy=%+v rent=%+v", out.BuyAt, out.RentAt)
	}
	if out.PledgePrice != 400 || !out.PledgeOnSale || len(out.Loaners) != 1 || out.Loaners[0] != "RSI Aurora MR" {
		t.Errorf("pledge/loaners: %+v", out)
	}
}

func TestFuelTerminalsLocations(t *testing.T) {
	cs, _ := newSession(t)
	var fp FuelPricesOutput
	if msg := call(t, cs, "uex_fuel_prices", map[string]any{"fuel": "quantum", "location": "Area 18"}, &fp); msg != "" {
		t.Fatal(msg)
	}
	if fp.Total != 1 || fp.Prices[0].Price != 1800 {
		t.Errorf("fuel: %+v", fp)
	}

	var to TerminalsOutput
	if msg := call(t, cs, "uex_terminals", map[string]any{"location": "Port Tressler"}, &to); msg != "" || to.Total != 3 {
		t.Fatalf("terminals at station: %q %+v", msg, to)
	}
	if msg := call(t, cs, "uex_terminals", map[string]any{"type": "commodity_raw"}, &to); msg != "" {
		t.Fatal(msg)
	}
	if to.Total != 1 || to.Terminals[0].Ref != "terminal:30" || strings.Join(to.Terminals[0].Features, ",") != "refinery,freight elevator" {
		t.Errorf("terminals by type: %+v", to)
	}
	if msg := call(t, cs, "uex_terminals", map[string]any{}, &to); !strings.Contains(msg, "give a location") {
		t.Errorf("want missing-input error, got %q", msg)
	}

	var lo LocationsOutput
	if msg := call(t, cs, "uex_locations", map[string]any{}, &lo); msg != "" || lo.Total != 1 || lo.Locations[0].Ref != "star_system:68" {
		t.Errorf("top level: %q %+v", msg, lo)
	}
	if msg := call(t, cs, "uex_locations", map[string]any{"within": "MicroTech"}, &lo); msg != "" {
		t.Fatal(msg)
	}
	if lo.Total != 1 || lo.Locations[0].Name != "Port Tressler" || strings.Join(lo.Locations[0].Features, ",") != "refinery,pads S,M,L" {
		t.Errorf("children of planet: %+v", lo)
	}
	if msg := call(t, cs, "uex_locations", map[string]any{"within": "Stanton", "kinds": []string{"planet"}}, &lo); msg != "" || lo.Total != 2 {
		t.Errorf("planets in system: %q %+v", msg, lo)
	}
}

func TestDistanceAndStatus(t *testing.T) {
	cs, _ := newSession(t)
	var d DistanceOutput
	args := map[string]any{"origin": "Area 18", "destination": "Port Tressler"}
	if msg := call(t, cs, "uex_distances", args, &d); msg != "" {
		t.Fatal(msg)
	}
	if d.DistanceGM != 59 || d.OriginOrbit != "ArcCorp" || d.Origin != "Area 18" {
		t.Errorf("distance: %+v", d)
	}
	args["destination"] = "MicroTech"
	if msg := call(t, cs, "uex_distances", args, &d); !strings.Contains(msg, "is a planet") {
		t.Errorf("want planet rejection, got %q", msg)
	}

	var st StatusOutput
	if msg := call(t, cs, "uex_status", map[string]any{}, &st); msg != "" {
		t.Fatal(msg)
	}
	if st.LiveVersion != "4.10.3" || st.Authenticated || st.Reference["terminal"] != 6 || st.Reference["commodity"] != 5 {
		t.Errorf("status: %+v", st)
	}
}
