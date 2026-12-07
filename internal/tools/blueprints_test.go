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
			"blueprint_name":[{"value":"Mantis GT-220 Gatling"},{"value":"Scorpion GT-215 Gatling"},{"value":"CF-117 Bulldog Repeater"},{"value":"V880"},{"value":"V880 Deluxe"}]}}`))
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
	case "/vehicles/Test Fighter":
		w.Write([]byte(`{"data":` + wikiShip + `}`))
	case "/vehicles/Hauler":
		// A stub record: the real ship is "ACME Hauler".
		w.Write([]byte(`{"data":{"name":"Hauler","speed":{"scm":145}}}`))
	case "/vehicles/ACME Hauler":
		w.Write([]byte(`{"data":` + wikiHauler + `}`))
	case "/vehicles/filters":
		w.Write([]byte(`{"filters":{"role":[{"value":"Stealth Fighter"},{"value":"Medium Freight"},{"value":null}]}}`))
	case "/vehicles":
		switch r.URL.Query().Get("filter[role]") {
		case "Stealth Fighter":
			w.Write([]byte(`{"data":[{"name":"Test Fighter"}],"meta":{"last_page":1}}`))
			return
		case "Medium Freight":
			w.Write([]byte(`{"data":[{"name":"ACME Hauler"},{"name":"Hauler"}],"meta":{"last_page":1}}`))
			return
		}
		if strings.Contains(strings.ToLower(r.URL.Query().Get("filter[query]")), "hauler") {
			w.Write([]byte(`{"data":[{"name":"Hauler"},{"name":"ACME Hauler"},{"name":"Hauler Max"}]}`))
			return
		}
		w.Write([]byte(`{"data":[{"name":"Test Fighter"}]}`))
	case "/items/uuid-cannon":
		w.Write([]byte(`{"data":` + itemCannon + `}`))
	case "/items":
		q := r.URL.Query()
		var rows []string
		for _, it := range wikiItems {
			if t := q.Get("filter[type]"); t != "" && !strings.Contains(it, `"type":"`+t+`"`) {
				continue
			}
			if c := q.Get("filter[class]"); c != "" && !strings.Contains(it, `"class":"`+c+`"`) {
				continue
			}
			if s := q.Get("filter[size]"); s != "" && !strings.Contains(it, `"size":`+s+`,`) {
				continue
			}
			if x := strings.ToLower(q.Get("filter[query]")); x != "" && !strings.Contains(strings.ToLower(it), strings.Fields(x)[0]) {
				continue
			}
			rows = append(rows, it)
		}
		w.Write([]byte(`{"data":[` + strings.Join(rows, ",") + `],"meta":{"last_page":1}}`))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

const itemCannon = `{"name":"Stock Cannon","type":"WeaponGun","type_label":"Weapon Gun","size":3,"grade":"A","class":null,
	"vehicle_weapon":{"type":"Laser Cannon","rpm":150,"capacity":0,"range":2400,"damage":{"sustained_60s":290,"burst":500,"alpha_total":200,"max":"Infinite","dps":{"physical":0,"energy":500}}},
	"ammunition":{"speed":1200},"emission":{"ir":0,"em_max":700},"resource_network":{"usage":{"power":{"min":0,"max":1.5}}},"uex_prices":[]}`

const itemGatling = `{"name":"Mantis GT-220 Gatling","type":"WeaponGun","type_label":"Weapon Gun","size":3,"grade":"A","class":null,"is_craftable":true,
	"vehicle_weapon":{"type":"Ballistic Gatling","rpm":1600,"capacity":4000,"range":2398,"damage":{"sustained_60s":629.1,"burst":853.3,"alpha_total":32,"max":138048,"dps":{"physical":853.3,"energy":0}}},
	"ammunition":{"speed":1332},"emission":{"ir":0,"em_max":36},"resource_network":{"usage":{"power":{"min":0.1,"max":0.1}}},
	"uex_prices":{"purchase":[{"price_buy":28116,"terminal_name":"CenterMass"},{"price_buy":24045,"terminal_name":"Orison Showroom"},{"price_buy":0,"terminal_name":"Nowhere"}]}}`

const itemGatlingSkin = `{"name":"Mantis GT-220 \"Camo\" Gatling","type":"WeaponGun","type_label":"Weapon Gun","size":3,"vehicle_weapon":{"type":"Ballistic Gatling"}}`

const itemBigGun = `{"name":"Big Gatling","type":"WeaponGun","type_label":"Weapon Gun","size":4,"grade":"A",
	"vehicle_weapon":{"type":"Ballistic Gatling","rpm":900,"damage":{"burst":1200,"dps":{"physical":1200}}},"ammunition":{"speed":1400}}`

const itemCoolerStock = `{"name":"Bracer","type":"Cooler","type_label":"Cooler","size":1,"grade":"C","class":"Military",
	"cooler":{"coolant_segment_generation":34},"emission":{"ir":7000,"em_max":1500},"resource_network":{"usage":{"power":{"min":1,"max":3}}}}`

const itemCoolerStealth = `{"name":"VaporBlock","type":"Cooler","type_label":"Cooler","size":1,"grade":"B","class":"Stealth",
	"cooler":{"coolant_segment_generation":28},"emission":{"ir":3000,"em_max":900},"resource_network":{"usage":{"power":{"min":1,"max":3}}},
	"uex_prices":{"purchase":[{"price_buy":61600,"terminal_name":"Platinum Tressler"}]}}`

const itemPower = `{"name":"SonicLite","type":"PowerPlant","type_label":"Power Plant","size":1,"grade":"C","class":"Stealth",
	"power_plant":{"power_segment_generation":13},"emission":{"ir":0,"em_max":3250},"resource_network":{"usage":{"power":{"min":13,"max":13}}}}`

const itemShield = `{"name":"Mirage","type":"Shield","type_label":"Shield","size":1,"grade":"A","class":"Stealth",
	"shield":{"max_health":2244,"regen_rate":494},"emission":{"ir":0,"em_max":250},"resource_network":{"usage":{"power":{"min":1,"max":1}}}}`

// itemGatlingS6 shares its name with the size 3 gatling.
const itemGatlingS6 = `{"name":"Mantis GT-220 Gatling","type":"WeaponGun","type_label":"Weapon Gun","size":6,"vehicle_weapon":{"type":"Ballistic Gatling","damage":{"burst":2800,"dps":{"physical":2800}}}}`

const itemRadarStock = `{"name":"Ecouter","type":"Radar","type_label":"Radar","size":1,"grade":"C","class":"Military",
	"radar":{"sensitivity":{"infrared":0.8,"electromagnetic":0.8,"cross_section":0.8}},"emission":{"ir":0,"em_max":1800}}`

const itemRadarStealth = `{"name":"Prophet","type":"Radar","type_label":"Radar","size":1,"grade":"A","class":"Stealth",
	"radar":{"sensitivity":{"infrared":0.7,"electromagnetic":0.75,"cross_section":0.7}},"emission":{"ir":0,"em_max":1040},
	"uex_prices":{"purchase":[{"price_buy":112000,"terminal_name":"Omega"}]}}`

// itemBespoke is a ship-specific size 3 gun sharing its name with the size 4
// "Big Gatling" sold in shops.
const itemBespoke = `{"name":"Big Gatling","type":"WeaponGun","type_label":"Weapon Gun","size":3,"required_tags":["OTHER_Ship_Bespoke"],
	"vehicle_weapon":{"type":"Ballistic Gatling","damage":{"burst":1000,"dps":{"physical":1000}}}}`

var wikiItems = []string{itemBespoke, itemRadarStock, itemRadarStealth, itemCannon, itemGatlingS6, itemGatling, itemGatlingSkin, itemBigGun, itemCoolerStock, itemCoolerStealth, itemPower, itemShield}

// wikiShip has two size 3 gun hardpoints, a missile rack, two coolers and a
// power plant. Its hull halves EM and IR emissions.
const wikiShip = `{"name":"Test Fighter","role":"Stealth Fighter","version":"4.10.3","health":25000,
	"emission":{"ir":3844,"em_idle":9864,"em_max":14064},"shield":{"hp":4488,"regeneration":852},"speed":{"scm":223,"max":1235},
	"armor":{"signal_infrared":0.5,"signal_electromagnetic":0.5,"signal_cross_section":0.6},
	"weaponry":{"pilot_dps":1000,"pilot_alpha":400,"pilot_sustained_dps":580,"total_missile_damage":6400},
	"signature":{"em_groups_shields":{"Cooler":1500}},
	"mounting_positions":[
		{"hardpoint_name":"gun_left","min_size":3,"max_size":3,"mount_type":"Gimbal","payload":[{"uuid":"uuid-cannon","name":"Stock Cannon","type":"WeaponGun.Gun","size":3}],"combat_stats":{"dps":500}},
		{"hardpoint_name":"gun_right","min_size":3,"max_size":3,"mount_type":"Gimbal","payload":[{"name":"Stock Cannon","type":"WeaponGun.Gun","size":3}],"combat_stats":{"dps":500}},
		{"hardpoint_name":"rack","min_size":4,"max_size":4,"mount_type":"Rack","payload":[{"name":"Arrester III Missile"},{"name":"Arrester III Missile"}],"combat_stats":{"missile_damage":6400}}],
	"ports":[
		{"name":"seat","type":"Seat","editable":false,"sizes":{"min":1,"max":1},"equipped_item":null},
		{"name":"cooler_left","type":"Cooler","editable":true,"sizes":{"min":1,"max":1},"equipped_item":` + itemCoolerStock + `},
		{"name":"cooler_right","type":"Cooler","editable":true,"sizes":{"min":1,"max":1},"equipped_item":` + itemCoolerStock + `},
		{"name":"power","type":"PowerPlant","editable":true,"sizes":{"min":1,"max":1},"equipped_item":` + itemPower + `},
		{"name":"radar","type":"Radar","editable":true,"sizes":{"min":1,"max":1},"equipped_item":` + itemRadarStock + `}]}`

// wikiHauler's guns sit on a gimbal and a two-gun remote turret in the port
// tree, beside a tractor turret; its mounting positions list only the turrets.
const wikiHauler = `{"name":"ACME Hauler","role":"Medium Freight","production_status":{"en_EN":"flight-ready"},"armor":{"signal_infrared":1,"signal_electromagnetic":1},
	"mounting_positions":[
		{"port_id":"p.2","hardpoint_name":"turret_top","min_size":4,"max_size":4,"mount_type":"Turret","payload":[{"port_id":"p.2.0","name":"Stock Cannon","type":"WeaponGun.Gun"}]},
		{"port_id":"p.3","hardpoint_name":"tractor_beam_left","min_size":2,"max_size":2,"mount_type":"Turret","payload":[{"port_id":"p.3.0","name":"Tractor","type":"TractorBeam"}]}],
	"ports":[
		{"port_id":"p.1","name":"gun_nose","type":"Turret","mount_type":"Gimbal","editable":true,"sizes":{"min":3,"max":3},"equipped_item":{"name":"Gimbal Mount"},
			"ports":[{"port_id":"p.1.0","name":"slot","type":"WeaponGun","editable":true,"sizes":{"min":3,"max":3},"equipped_item":` + itemCannon + `}]},
		{"port_id":"p.2","name":"turret_top","type":"Turret","editable":false,"sizes":{"min":4,"max":4},"equipped_item":{"name":"Remote Turret"},
			"ports":[{"port_id":"p.2.0","name":"left","type":"WeaponGun","editable":true,"sizes":{"min":3,"max":3},"equipped_item":` + itemCannon + `},
				{"port_id":"p.2.1","name":"right","type":"WeaponGun","required_tags":["Own_Gun"],"editable":true,"sizes":{"min":3,"max":3},"equipped_item":` + itemCannon + `}]},
		{"port_id":"p.3","name":"tractor_beam_left","type":"Turret","editable":false,"sizes":{"min":2,"max":2},"equipped_item":{"name":"Remote Turret"},
			"ports":[{"port_id":"p.3.0","name":"slot","type":"WeaponGun","editable":true,"sizes":{"min":2,"max":2},"equipped_item":{"name":"Tractor","type":"TractorBeam"}}]},
		{"port_id":"p.4","name":"rack","type":"MissileLauncher","editable":true,"sizes":{"min":6,"max":6},"equipped_item":{"name":"Hauler Rack"},
			"ports":[{"port_id":"p.4.0","name":"m1","type":"Missile","equipped_item":{"name":"Arrester III Missile"}}]},
		{"port_id":"p.5","name":"cooler","type":"Cooler","editable":true,"sizes":{"min":1,"max":1},"equipped_item":` + itemCoolerStock + `}]}`

func TestTurretShip(t *testing.T) {
	cs, _ := newSession(t)
	var out ShipLoadoutOutput
	// "Hauler" is a stub; the search finds the full "ACME Hauler" record.
	if msg := call(t, cs, "sc_ship_loadout", map[string]any{"ship": "Hauler"}, &out); msg != "" {
		t.Fatal(msg)
	}
	if out.Name != "ACME Hauler" || out.Status != "flight-ready" || out.Note != "" {
		t.Errorf("ship: %+v", out)
	}
	w := out.Weapons
	if len(w) != 4 || w[0].Hardpoint != "gun_nose" || w[0].MountType != "Gimbal" || w[0].DPS != 500 || w[1].Hardpoint != "turret_top left" ||
		w[1].MountType != "Remote Turret" || w[2].Fitted[0] != "Stock Cannon" || w[3].Kind != "missile rack" || w[3].Size != "6" || len(w[3].Fitted) != 1 {
		t.Errorf("weapons: %+v", w)
	}
	var lo LoadoutOutput
	if msg := call(t, cs, "sc_loadout", map[string]any{"ship": "Hauler", "weapons": []string{"Mantis GT-220"}}, &lo); msg != "" {
		t.Fatal(msg)
	}
	if lo.Parts[0].Count != 3 || lo.Totals.DPS != 2559.9 || lo.Stock.DPS != 1500 ||
		len(lo.Problems) != 1 || !strings.Contains(lo.Problems[0], "only accepts guns made for it") || !w[2].Restricted || w[1].Restricted {
		t.Errorf("loadout: %+v / %+v / %v", lo.Parts, lo.Totals, lo.Problems)
	}
}

func TestShipSearch(t *testing.T) {
	cs, _ := newSession(t)
	var out ShipLoadoutOutput
	// "freight" matches one role with a full record and a stub.
	if msg := call(t, cs, "sc_ship_loadout", map[string]any{"gun_size": 3, "role": "Freight"}, &out); msg != "" {
		t.Fatal(msg)
	}
	if len(out.Ships) != 1 || len(out.Roles) != 1 || len(out.NoData) != 1 || out.NoData[0] != "Hauler" || out.Name != "" || out.Signature != nil {
		t.Fatalf("search: %+v", out)
	}
	s := out.Ships[0]
	if s.Name != "ACME Hauler" || s.Guns != 3 || s.Usable != 2 || len(s.Matching) != 3 || !s.Matching[2].Restricted ||
		s.Matching[0].MountType != "Gimbal" || s.Matching[0].Fitted != "Stock Cannon" {
		t.Errorf("match: %+v", s)
	}
	// Every role word must match; plurals are accepted.
	out = ShipLoadoutOutput{}
	if msg := call(t, cs, "sc_ship_loadout", map[string]any{"gun_size": 3, "role": "fighters"}, &out); msg != "" ||
		len(out.Ships) != 1 || out.Ships[0].Usable != 2 || out.Ships[0].Matching[0].Count != 2 {
		t.Errorf("fighters: %q %+v", msg, out.Ships)
	}
	out = ShipLoadoutOutput{}
	if msg := call(t, cs, "sc_ship_loadout", map[string]any{"gun_size": 4, "role": "fighter"}, &out); msg != "" || len(out.Ships) != 0 {
		t.Errorf("size 4: %q %+v", msg, out.Ships)
	}
	if msg := call(t, cs, "sc_ship_loadout", map[string]any{"gun_size": 3, "role": "tank"}, &out); !strings.Contains(msg, "Stealth Fighter") {
		t.Errorf("unknown role: %q", msg)
	}
	if msg := call(t, cs, "sc_ship_loadout", map[string]any{"gun_size": 3}, &out); !strings.Contains(msg, "role") {
		t.Errorf("no role: %q", msg)
	}
}

func TestShipLoadout(t *testing.T) {
	cs, _ := newSession(t)
	var out ShipLoadoutOutput
	if msg := call(t, cs, "sc_ship_loadout", map[string]any{"ship": "Test Fighter"}, &out); msg != "" {
		t.Fatal(msg)
	}
	if len(out.Weapons) != 3 || out.Weapons[0].Kind != "gun" || out.Weapons[0].Size != "3" || out.Weapons[2].Kind != "missile rack" ||
		len(out.Weapons[2].Fitted) != 2 {
		t.Errorf("weapons: %+v", out.Weapons)
	}
	if len(out.Components) != 3 || out.Components[2].Fitted != "Ecouter" || out.Components[0].Type != "power plant" || out.Components[1].Slots != 2 ||
		out.Components[1].Fitted != "Bracer" || out.Components[1].Class != "Military" {
		t.Errorf("components: %+v", out.Components)
	}
	if out.StockDPS != 1000 || out.Signature.EMMax != 14064 || out.Signature.ArmorEMFactor != 0.5 || out.Signature.EMByGroup["Cooler"] != 1500 {
		t.Errorf("stats: %+v", out)
	}
	// An unknown name falls back to a search, which finds the one ship.
	if msg := call(t, cs, "sc_ship_loadout", map[string]any{"ship": "fighter"}, &out); msg != "" || out.Name != "Test Fighter" {
		t.Errorf("fallback: %q %+v", msg, out.Name)
	}
}

func TestComponents(t *testing.T) {
	cs, _ := newSession(t)
	var out ComponentsOutput
	// A query alone looks an item up by name, across types and sizes.
	if msg := call(t, cs, "sc_components", map[string]any{"query": "mantis gt-220", "size": 3}, &out); msg != "" {
		t.Fatal(msg)
	}
	// Sorted by name: the "Camo" edition comes first.
	if it := out.Items[1]; out.Total != 2 || it.Name != "Mantis GT-220 Gatling" || it.Size != 3 || it.WeaponType != "Ballistic Gatling" ||
		it.DPS != 853.3 || it.DamageType != "physical" || it.ProjectileSpeed != 1332 || it.Ammo != 4000 || it.Price != 24045 ||
		it.PriceAt != "Orison Showroom" || !it.Craftable || it.EM != 36 {
		t.Errorf("item: %+v", out.Items)
	}
	if msg := call(t, cs, "sc_components", map[string]any{"query": "nothing"}, &out); msg != "" || out.Total != 0 {
		t.Errorf("no match: %q %+v", msg, out)
	}
	if msg := call(t, cs, "sc_components", map[string]any{}, &out); !strings.Contains(msg, "give a type") {
		t.Errorf("want missing-input error, got %q", msg)
	}

	if msg := call(t, cs, "sc_components", map[string]any{"type": "weapon", "query": "gatling"}, &out); msg != "" {
		t.Fatal(msg)
	}
	// Sorted by size, then DPS. The bespoke gun is listed, and flagged.
	if b := out.Items[0]; b.Name != "Big Gatling" || b.Size != 3 || !b.ShipSpecific {
		t.Errorf("bespoke: %+v", b)
	}
	out.Items, out.Total = out.Items[1:], out.Total-1
	if out.Total != 4 || out.Items[0].Name != "Mantis GT-220 Gatling" || out.Items[0].Size != 3 || out.Items[2].Name != "Big Gatling" || out.Items[3].Size != 6 {
		t.Errorf("gatlings: %+v", out.Items)
	}
	if msg := call(t, cs, "sc_components", map[string]any{"type": "Cooler", "size": 1, "class": "stealth"}, &out); msg != "" {
		t.Fatal(msg)
	}
	if out.Total != 1 || out.Items[0].Name != "VaporBlock" || out.Items[0].CoolantGen != 28 || out.Items[0].IR != 3000 {
		t.Errorf("coolers: %+v", out.Items)
	}
	if msg := call(t, cs, "sc_components", map[string]any{"type": "engine"}, &out); !strings.Contains(msg, "unknown type") {
		t.Errorf("want unknown type error, got %q", msg)
	}
}

func TestLoadout(t *testing.T) {
	cs, _ := newSession(t)
	var out LoadoutOutput
	args := map[string]any{"ship": "Test Fighter", "weapons": []string{"Mantis GT-220"}, "cooler": "VaporBlock", "radar": "prophet"}
	if msg := call(t, cs, "sc_loadout", args, &out); msg != "" {
		t.Fatal(msg)
	}
	if len(out.Problems) != 0 {
		t.Errorf("problems: %v", out.Problems)
	}
	// Gatling on both guns, two stealth coolers, stock power plant, and the
	// stealth radar with its sensitivity figures.
	if r := out.Parts[3]; r.Name != "Prophet" || !r.Changed || r.RadarSensIR != 0.7 || r.RadarSensEM != 0.75 || r.EM != 1040 {
		t.Errorf("radar: %+v", r)
	}
	if len(out.Parts) != 4 || out.Parts[0].Count != 2 || !out.Parts[0].Changed || out.Parts[1].Slot != "power plant" || out.Parts[1].Changed ||
		out.Parts[2].Name != "VaporBlock" || out.Parts[2].Count != 2 {
		t.Errorf("parts: %+v", out.Parts)
	}
	tt, st := out.Totals, out.Stock
	if tt.DPS != 1706.6 || tt.DPSByDamageType["physical"] != 1706.6 || st.DPS != 1000 || st.DPSByDamageType["energy"] != 1000 {
		t.Errorf("dps: %+v / %+v", tt, st)
	}
	if out.ArmorEM != 0.5 || out.ArmorIR != 0.5 || tt.PowerGeneration != 13 || tt.CoolantGen != 56 || st.CoolantGen != 68 {
		t.Errorf("totals: %+v / %+v", tt, st)
	}
	if out.Cost != 2*24045+2*61600+112000 || len(out.NotForSale) != 0 {
		t.Errorf("cost %v, not for sale %v", out.Cost, out.NotForSale)
	}

	// An oversized gun and a wrong-type part are reported.
	args = map[string]any{"ship": "Test Fighter", "weapons": []string{"1x Mantis GT-220", "Big Gatling"}, "cooler": "Mirage"}
	if msg := call(t, cs, "sc_loadout", args, &out); !strings.Contains(msg, "no cooler matches") {
		t.Errorf("want wrong-type error, got %q", msg)
	}
	delete(args, "cooler")
	if msg := call(t, cs, "sc_loadout", args, &out); msg != "" {
		t.Fatal(msg)
	}
	if len(out.Problems) != 1 || !strings.Contains(out.Problems[0], "Big Gatling is size 4") {
		t.Errorf("problems: %v", out.Problems)
	}
	if len(out.NotForSale) != 1 || out.NotForSale[0] != "Big Gatling" {
		t.Errorf("not for sale: %v", out.NotForSale)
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

	// An exact blueprint name is queried alone, not with longer names
	// that contain it.
	wikiMissionQueries = nil
	if msg := call(t, cs, "sc_missions", map[string]any{"blueprint": "v880"}, &out); msg != "" {
		t.Fatal(msg)
	}
	if strings.Join(wikiMissionQueries, ";") != "|V880|" || out.Total != 1 || strings.Join(out.BlueprintsMatched, ",") != "V880" ||
		strings.Join(out.Missions[0].Blueprints, ",") != "V880" {
		t.Errorf("exact blueprint: queries %v, %+v", wikiMissionQueries, out)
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
