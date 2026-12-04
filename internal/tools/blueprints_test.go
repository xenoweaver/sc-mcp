package tools

import (
	"net/http"
	"strings"
	"testing"
)

const bpArms = `{"uuid":"bp-arms","output_item_uuid":"item-arms","output_name":"Venture Arms","craft_time_seconds":540,"craft_time_label":"9 minutes",
	"is_available_by_default":false,"game_version":"4.10.3","unlocking_missions_count":1,
	"ingredients":[{"name":"Agricium","kind":"resource","quantity_scu":0.5},{"name":"Hadanite","kind":"item","item_uuid":"item-had","quantity":7},{"name":"Unobtainium","kind":"item","item_uuid":"item-x","quantity":1}],
	"output":{"uuid":"item-arms","name":"Venture Arms","type_label":"Armor","sub_type":"Arms","grade":"1"},"web_url":"https://example.test/bp-arms"}`

const bpGun = `{"uuid":"bp-gun","output_name":"Omnisky III Cannon","craft_time_label":"3 minutes","is_available_by_default":true,
	"ingredients":[{"name":"Agricium","kind":"resource","quantity_scu":0.36}],"output":{"type_label":"Weapon Gun","sub_type":"Gun","grade":2}}`

const bpGun2 = `{"uuid":"bp-gun2","output_name":"Omnisky VI Cannon","is_available_by_default":false,
	"ingredients":[{"name":"Iron","kind":"resource","quantity_scu":1}],"output":{"type_label":"Weapon Gun"}}`

// wikiMissionQueries records the giver|blueprint|system filters of each
// mission list request the fake receives.
var wikiMissionQueries []string

// wikiHandler fakes the Star Citizen Wiki API with three blueprints over two
// pages.
func wikiHandler(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/blueprints":
		if r.URL.Query().Get("page[number]") == "2" {
			w.Write([]byte(`{"data":[` + bpGun2 + `],"meta":{"last_page":2}}`))
			return
		}
		w.Write([]byte(`{"data":[` + bpArms + `,` + bpGun + `],"meta":{"last_page":2}}`))
	case "/blueprints/bp-arms":
		detail := strings.TrimSuffix(bpArms, "}") + `,
			"dismantle_returns":[{"name":"Agricium","quantity_scu":0.25}],
			"requirement_groups":[{"name":"Frame","kind":"group","modifiers":[{"label":"Integrity","modifier_range":{"at_min_quality":0.9,"at_max_quality":1.1}}],
				"children":[{"kind":"resource","name":"Agricium"}]}],
			"unlocking_missions":[{"title":"Tactical Strike","reward_scope":"Assassination","chance":1,"web_url":"https://example.test/missions/m-1"},
				{"title":"Lost Mission","reward_scope":"Assassination","chance":0.5,"web_url":"https://example.test/missions/m-gone"}]}`
		w.Write([]byte(`{"data":` + detail + `}`))
	case "/missions/m-1":
		// merged_locations is an object; mission_tokens is the empty array the
		// real API sends for an empty object.
		w.Write([]byte(`{"data":{"title":"Tactical Strike","mission_type":"Mercenary","mission_giver":"Headhunters","legality_label":"Illegal",
			"star_systems":["Nyx"],"min_standing":{"name":"Veteran Contractor","min_reputation":15000},"reputation_prerequisite":{"faction":"Headhunters"},
			"enemy_count_min":17,"enemy_count_max":22,"time_to_complete_minutes":84,"reward_items":[{"name":"Council Scrip","amount":6}],
			"merged_locations":{"Availability":[{"name":"Nyx I","type":"Planet"},{"name":"Nyx I","type":"Planet"},{"name":"Levski","type":"Station"}]},
			"mission_tokens":[],
			"blueprints":[{"drop_chance":1,"items":[{"name":"Other Thing","uuid":"x"}]},{"drop_chance":0.25,"items":[{"name":"Venture Arms","uuid":"item-arms"},{"name":"B","uuid":"b"},{"name":"C","uuid":"c"}]}],
			"web_url":"https://example.test/missions/tactical-strike"}}`))
	case "/missions/filters":
		w.Write([]byte(`{"filters":{"mission_giver":[{"value":"Foxwell Enforcement"},{"value":null},{"value":"Headhunters"}],
			"star_system":[{"value":"Nyx"},{"value":"Stanton"}],
			"blueprint_name":[{"value":"Mantis GT-220 Gatling"},{"value":"Scorpion GT-215 Gatling"},{"value":"CF-117 Bulldog Repeater"}]}}`))
	case "/missions":
		q := r.URL.Query()
		wikiMissionQueries = append(wikiMissionQueries, q.Get("filter[mission_giver]")+"|"+q.Get("filter[blueprint_name]")+"|"+q.Get("filter[star_system]"))
		hh := `{"uuid":"m-hh","title":"Defend Base","mission_giver":"Headhunters","legality_label":"Illegal","reward_scope":"Assassination","star_systems":["Nyx"],
			"min_standing":{"name":"Veteran Contractor","min_reputation":15000},"enemy_count_min":17,"enemy_count_max":22,"reward_min":0,"reward_max":50000,"reward_currency":"aUEC",
			"blueprints":[{"name":"Mantis GT-220 Gatling"},{"name":"Scorpion GT-215 Gatling"},{"name":"V880"}],"web_url":"https://example.test/missions/defend-base"}`
		fox := `{"uuid":"m-fox","title":"Protect Fuel Tanks","mission_giver":"Foxwell Enforcement","legality_label":"Legal","star_systems":["Stanton"],
			"blueprints":[{"name":"CF-117 Bulldog Repeater"}]}`
		var rows []string
		giver, bp := q.Get("filter[mission_giver]"), q.Get("filter[blueprint_name]")
		if (giver == "" || giver == "Headhunters") && (bp == "" || strings.Contains(hh, `"`+bp+`"`)) {
			rows = append(rows, hh)
		}
		if (giver == "" || giver == "Foxwell Enforcement") && (bp == "" || strings.Contains(fox, `"`+bp+`"`)) {
			rows = append(rows, fox)
		}
		w.Write([]byte(`{"data":[` + strings.Join(rows, ",") + `],"meta":{"last_page":1}}`))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func TestBlueprintSearch(t *testing.T) {
	cs, _ := newSession(t)
	var out BlueprintsOutput
	if msg := call(t, cs, "sc_blueprints", map[string]any{"ingredient": "agricium"}, &out); msg != "" {
		t.Fatal(msg)
	}
	if out.Total != 2 || out.Blueprints[0].Name != "Omnisky III Cannon" || out.Blueprints[0].Ingredients != "0.36 SCU Agricium" {
		t.Errorf("by ingredient: %+v", out.Blueprints)
	}
	if out.Blueprints[1].Ingredients != "0.5 SCU Agricium, 7 Hadanite, 1 Unobtainium" {
		t.Errorf("ingredient summary: %q", out.Blueprints[1].Ingredients)
	}
	// Both pages are loaded, and filters combine.
	args := map[string]any{"query": "omnisky cannon", "type": "weapon"}
	if msg := call(t, cs, "sc_blueprints", args, &out); msg != "" || out.Total != 2 {
		t.Errorf("by name and type: %q %+v", msg, out)
	}
	args["default_only"] = true
	if msg := call(t, cs, "sc_blueprints", args, &out); msg != "" || out.Total != 1 || out.Blueprints[0].ID != "bp-gun" {
		t.Errorf("default only: %q %+v", msg, out)
	}
	if msg := call(t, cs, "sc_blueprints", map[string]any{}, &out); !strings.Contains(msg, "give a query") {
		t.Errorf("want missing-input error, got %q", msg)
	}
}

func TestBlueprintDetails(t *testing.T) {
	cs, _ := newSession(t)
	var out BlueprintDetailsOutput
	if msg := call(t, cs, "sc_blueprint_details", map[string]any{"blueprint": "venture arms"}, &out); msg != "" {
		t.Fatal(msg)
	}
	if out.ID != "bp-arms" || out.Grade != "1" || out.CraftTime != "9 minutes" || len(out.Ingredients) != 3 {
		t.Fatalf("details: %+v", out)
	}
	// 0.5 SCU Agricium at 8000 = 4000; 7 Hadanite at 30 = 210; Unobtainium has no price.
	agri, had := out.Ingredients[0], out.Ingredients[1]
	if agri.Cost != 4000 || agri.Unit != "SCU" || agri.Slot != "Frame" || had.Cost != 210 || had.Unit != "" {
		t.Errorf("ingredient costs: %+v %+v", agri, had)
	}
	if out.MaterialCost != 4210 || len(out.Unpriced) != 1 || out.Unpriced[0] != "Unobtainium" {
		t.Errorf("material cost %v, unpriced %v", out.MaterialCost, out.Unpriced)
	}
	if out.ShopPrice != 450 || out.ShopTerminal != "Cheaper Shop" {
		t.Errorf("shop price should be the cheapest offer: %v at %q", out.ShopPrice, out.ShopTerminal)
	}
	if len(out.QualityEffects) != 1 || out.QualityEffects[0].AtMaxQuality != 1.1 ||
		len(out.UnlockingMissions) != 2 ||
		len(out.DismantleReturns) != 1 || out.DismantleReturns[0] != "0.25 SCU Agricium" {
		t.Errorf("effects/missions/dismantle: %+v", out)
	}

	m := out.UnlockingMissions[0]
	if m.Giver != "Headhunters" || m.Type != "Mercenary" || m.Legality != "Illegal" ||
		m.RequiredStanding != "Veteran Contractor with Headhunters (15000 reputation)" ||
		strings.Join(m.Systems, ",") != "Nyx" || strings.Join(m.Locations, ",") != "Nyx I (Planet),Levski (Station)" ||
		m.Enemies != "17-22" || strings.Join(m.Rewards, ",") != "6 Council Scrip" {
		t.Errorf("mission details: %+v", m)
	}
	// The chance and size come from the pool that holds this blueprint.
	if m.PoolSize != 3 || m.Chance != 0.25 || m.URL != "https://example.test/missions/tactical-strike" {
		t.Errorf("mission pool: %+v", m)
	}
	// A mission whose record cannot be fetched keeps its basic listing.
	if lost := out.UnlockingMissions[1]; lost.Title != "Lost Mission" || lost.Giver != "" || lost.Chance != 0.5 {
		t.Errorf("missing mission should degrade gracefully: %+v", lost)
	}

	if msg := call(t, cs, "sc_blueprint_details", map[string]any{"blueprint": "omnisky"}, &out); !strings.Contains(msg, "matches 2 blueprints") || !strings.Contains(msg, "bp-gun2") {
		t.Errorf("want ambiguity listing, got %q", msg)
	}
	if msg := call(t, cs, "sc_blueprint_details", map[string]any{"blueprint": "nonesuch"}, &out); !strings.Contains(msg, "no blueprint found") {
		t.Errorf("want not-found error, got %q", msg)
	}
}

func TestMissions(t *testing.T) {
	cs, _ := newSession(t)
	var out MissionsOutput

	// A giver is matched by substring; with no blueprint filter the mission
	// lists its first blueprints.
	if msg := call(t, cs, "sc_missions", map[string]any{"giver": "foxwell"}, &out); msg != "" {
		t.Fatal(msg)
	}
	if out.Total != 1 || out.Missions[0].ID != "m-fox" || strings.Join(out.Givers, ",") != "Foxwell Enforcement" ||
		strings.Join(out.Missions[0].Blueprints, ",") != "CF-117 Bulldog Repeater" {
		t.Errorf("by giver: %+v", out)
	}

	// A blueprint keyword expands to exact names, queried one by one, and
	// the mission found twice is reported once.
	wikiMissionQueries = nil
	if msg := call(t, cs, "sc_missions", map[string]any{"blueprint": "gatling"}, &out); msg != "" {
		t.Fatal(msg)
	}
	if strings.Join(wikiMissionQueries, ";") != "|Mantis GT-220 Gatling|;|Scorpion GT-215 Gatling|" {
		t.Errorf("blueprint queries: %v", wikiMissionQueries)
	}
	m := out.Missions[0]
	if out.Total != 1 || m.ID != "m-hh" || strings.Join(m.Blueprints, ",") != "Mantis GT-220 Gatling,Scorpion GT-215 Gatling" || m.BlueprintCount != 3 {
		t.Errorf("by blueprint: %+v", out)
	}
	if m.RequiredStanding != "Veteran Contractor (15000 reputation)" || m.Enemies != "17-22" || m.Reward != "50000 aUEC" || m.Legality != "Illegal" {
		t.Errorf("mission summary: %+v", m)
	}
	if strings.Join(out.BlueprintsMatched, ",") != "Mantis GT-220 Gatling,Scorpion GT-215 Gatling" {
		t.Errorf("blueprints matched: %v", out.BlueprintsMatched)
	}

	// The question that prompted this tool: Foxwell awards no gatling.
	args := map[string]any{"giver": "foxwell", "blueprint": "gatling"}
	if msg := call(t, cs, "sc_missions", args, &out); msg != "" || out.Total != 0 || out.Note == "" {
		t.Errorf("foxwell gatlings: %q %+v", msg, out)
	}

	for name, tc := range map[string]struct {
		args map[string]any
		want string
	}{
		"nothing given":     {map[string]any{}, "give a giver"},
		"unknown giver":     {map[string]any{"giver": "nobody"}, "no mission giver"},
		"unknown blueprint": {map[string]any{"blueprint": "railgun"}, "no mission awards"},
		"unknown system":    {map[string]any{"system": "Terra"}, "unknown system"},
		"bad legality":      {map[string]any{"giver": "fox", "legality": "grey"}, "unknown legality"},
	} {
		if msg := call(t, cs, "sc_missions", tc.args, &out); !strings.Contains(msg, tc.want) {
			t.Errorf("%s: want error containing %q, got %q", name, tc.want, msg)
		}
	}
}
