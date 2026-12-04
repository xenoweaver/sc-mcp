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
			"unlocking_missions":[{"title":"Tactical Strike","reward_scope":"Assassination","chance":1}]}`
		w.Write([]byte(`{"data":` + detail + `}`))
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
		len(out.UnlockingMissions) != 1 || out.UnlockingMissions[0].Chance != 1 ||
		len(out.DismantleReturns) != 1 || out.DismantleReturns[0] != "0.25 SCU Agricium" {
		t.Errorf("effects/missions/dismantle: %+v", out)
	}

	if msg := call(t, cs, "sc_blueprint_details", map[string]any{"blueprint": "omnisky"}, &out); !strings.Contains(msg, "matches 2 blueprints") || !strings.Contains(msg, "bp-gun2") {
		t.Errorf("want ambiguity listing, got %q", msg)
	}
	if msg := call(t, cs, "sc_blueprint_details", map[string]any{"blueprint": "nonesuch"}, &out); !strings.Contains(msg, "no blueprint found") {
		t.Errorf("want not-found error, got %q", msg)
	}
}
