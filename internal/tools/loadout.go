package tools

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/xenoweaver/sc-mcp/internal/scwiki"
)

const loadoutSource = "Star Citizen Wiki API (api.star-citizen.wiki), from game files; prices from UEX"

// componentTypes maps what a caller may type to the API's item type.
var componentTypes = map[string]string{
	"weapon": "WeaponGun", "weapons": "WeaponGun", "gun": "WeaponGun", "guns": "WeaponGun", "weapongun": "WeaponGun",
	"power plant": "PowerPlant", "power plants": "PowerPlant", "powerplant": "PowerPlant", "power": "PowerPlant",
	"cooler": "Cooler", "coolers": "Cooler",
	"shield": "Shield", "shields": "Shield", "shield generator": "Shield",
	"quantum drive": "QuantumDrive", "quantum drives": "QuantumDrive", "quantumdrive": "QuantumDrive", "qd": "QuantumDrive",
	"radar": "Radar", "radars": "Radar",
	"missile": "Missile", "missiles": "Missile",
}

// shipItemTypes are the item types looked up when none is asked for, which
// keeps armor, paints and commodities out of ship item searches.
var shipItemTypes = map[string]bool{"WeaponGun": true, "PowerPlant": true, "Cooler": true, "Shield": true,
	"QuantumDrive": true, "Radar": true, "Missile": true, "MissileLauncher": true, "Turret": true, "WeaponMining": true}

// slotTypes are the swappable component slots reported for a ship, in
// display order.
var slotTypes = []string{"PowerPlant", "Cooler", "Shield", "QuantumDrive", "Radar"}

var slotLabels = map[string]string{"PowerPlant": "power plant", "Cooler": "cooler", "Shield": "shield",
	"QuantumDrive": "quantum drive", "Radar": "radar", "WeaponGun": "weapon"}

// ItemStats is the compact statistics of a ship weapon or component. Fields
// that do not apply to the item's type, or are zero, are omitted.
type ItemStats struct {
	Name            string  `json:"name"`
	Type            string  `json:"type"`
	Size            int     `json:"size"`
	Grade           string  `json:"grade,omitempty"`
	Class           string  `json:"class,omitempty" jsonschema:"Stealth, Military, Civilian, Competition or Industrial"`
	Manufacturer    string  `json:"manufacturer,omitempty"`
	WeaponType      string  `json:"weapon_type,omitempty" jsonschema:"e.g. Ballistic Gatling or Laser Repeater"`
	DPS             float64 `json:"dps,omitempty" jsonschema:"burst damage per second"`
	SustainedDPS    float64 `json:"sustained_dps,omitempty" jsonschema:"average damage per second over 60 seconds of firing, after overheating or capacitor limits"`
	Alpha           float64 `json:"alpha,omitempty" jsonschema:"damage per shot"`
	DamageType      string  `json:"damage_type,omitempty"`
	RPM             float64 `json:"rpm,omitempty"`
	ProjectileSpeed float64 `json:"projectile_speed,omitempty" jsonschema:"metres per second"`
	Range           float64 `json:"range,omitempty" jsonschema:"metres"`
	Ammo            float64 `json:"ammo,omitempty" jsonschema:"rounds carried; omitted for energy weapons, which recharge"`
	ShieldHP        float64 `json:"shield_hp,omitempty"`
	ShieldRegen     float64 `json:"shield_regen,omitempty" jsonschema:"shield points per second"`
	PowerGeneration float64 `json:"power_generation,omitempty" jsonschema:"power segments generated"`
	CoolantGen      float64 `json:"coolant_generation,omitempty" jsonschema:"coolant segments generated"`
	QuantumSpeed    float64 `json:"quantum_speed_mm_s,omitempty" jsonschema:"megametres per second"`
	QuantumSpool    float64 `json:"quantum_spool_s,omitempty"`
	QuantumCooldown float64 `json:"quantum_cooldown_s,omitempty"`
	QuantumFuelRate float64 `json:"quantum_fuel_rate,omitempty" jsonschema:"fuel used per distance; lower is better, compare between drives"`
	RadarSensIR     float64 `json:"radar_sensitivity_ir,omitempty" jsonschema:"radar detection sensitivity to infrared signatures; higher detects further"`
	RadarSensEM     float64 `json:"radar_sensitivity_em,omitempty"`
	RadarSensCS     float64 `json:"radar_sensitivity_cross_section,omitempty"`
	EM              float64 `json:"em,omitempty" jsonschema:"maximum electromagnetic emission; omitted when zero"`
	IR              float64 `json:"ir,omitempty" jsonschema:"infrared emission; omitted when zero"`
	PowerDraw       float64 `json:"power_draw,omitempty" jsonschema:"power segments used at full power"`
	Health          float64 `json:"health,omitempty"`
	ShipSpecific    bool    `json:"ship_specific,omitempty" jsonschema:"a bespoke item that only fits the ships built for it; its listed price may belong to a same-named item of another size"`
	Craftable       bool    `json:"craftable,omitempty" jsonschema:"a crafting blueprint exists; see sc_blueprint_details"`
	Price           float64 `json:"price,omitempty" jsonschema:"cheapest shop price in aUEC reported to UEX; omitted when no shop sells it"`
	PriceAt         string  `json:"price_at,omitempty"`
}

func r1(f scwiki.Num) float64 { return math.Round(float64(f)*10) / 10 }

func statsOf(it *scwiki.Item) ItemStats {
	s := ItemStats{
		Name: it.Name, Type: it.Type, Size: int(it.Size), Grade: string(it.Grade), Class: string(it.Class),
		Manufacturer: it.Manufacturer.V.Name, Craftable: it.IsCraftable, ShipSpecific: len(it.RequiredTags) > 0,
		EM: r1(it.Emission.V.EMMax), IR: r1(it.Emission.V.IR),
		Health: r1(it.Durability.V.Health),
	}
	if it.Type != "PowerPlant" { // a power plant's "usage" mirrors what it generates
		s.PowerDraw = r1(it.ResourceNetwork.V.Usage.V.Power.V.Max)
	}
	if w := it.VehicleWeapon; w.Set {
		d := w.V.Damage.V
		s.WeaponType, s.RPM, s.Range, s.Ammo = w.V.Type, r1(w.V.RPM), r1(w.V.Range), r1(w.V.Capacity)
		s.DPS, s.SustainedDPS, s.Alpha = r1(d.Burst), r1(d.Sustained), r1(d.Alpha)
		var kinds []string
		for k, v := range d.DPS {
			if v > 0 {
				kinds = append(kinds, k)
			}
		}
		sort.Strings(kinds)
		s.DamageType = strings.Join(kinds, "+")
		s.ProjectileSpeed = r1(it.Ammunition.V.Speed)
	}
	if it.Shield.Set {
		s.ShieldHP, s.ShieldRegen = r1(it.Shield.V.MaxHealth), r1(it.Shield.V.RegenRate)
	}
	s.PowerGeneration = r1(it.PowerPlant.V.Segments)
	s.CoolantGen = r1(it.Cooler.V.Segments)
	if q := it.QuantumDrive; q.Set {
		j := q.V.StandardJump.V
		s.QuantumSpeed, s.QuantumSpool, s.QuantumCooldown = r1(j.DriveSpeed/1e6), r1(j.SpoolUp), r1(j.Cooldown)
		s.QuantumFuelRate = math.Round(float64(q.V.FuelRequirement)*1e5) / 1e5
	}
	if rs := it.Radar.V.Sensitivity; rs.Set {
		s.RadarSensIR, s.RadarSensEM, s.RadarSensCS = float64(rs.V.IR), float64(rs.V.EM), float64(rs.V.CrossSection)
	}
	for _, p := range it.UEXPrices.V.Purchase {
		if p.PriceBuy > 0 && (s.Price == 0 || float64(p.PriceBuy) < s.Price) {
			s.Price, s.PriceAt = float64(p.PriceBuy), p.TerminalName
		}
	}
	return s
}

// resolveItem finds one ship item by name. types, if given, restricts the
// item types considered. Several items can share a name across sizes; a
// non-zero size range picks the one that fits.
func (d *Deps) resolveItem(ctx context.Context, name string, min, max scwiki.Num, types ...string) (*scwiki.Item, error) {
	inRange := func(it *scwiki.Item) bool { return max > 0 && it.Size <= max && it.Size >= min }
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("item name is empty")
	}
	rows, err := d.Wiki.Items(ctx, url.Values{"filter[query]": {name}})
	if err != nil {
		return nil, err
	}
	words := strings.Fields(strings.ToLower(name))
	var cands, exact []*scwiki.Item
	seen := map[string]bool{}
	for i := range rows {
		it := &rows[i]
		if len(types) > 0 && !contains(types, it.Type) {
			continue
		}
		if len(types) == 0 && !shipItemTypes[it.Type] {
			continue
		}
		if !containsAll(strings.ToLower(it.Name), words) {
			continue
		}
		key := it.Name + "|" + strconv.Itoa(int(it.Size))
		if seen[key] {
			continue
		}
		seen[key] = true
		if strings.EqualFold(it.Name, name) {
			exact = append(exact, it)
		}
		cands = append(cands, it)
	}
	if len(exact) > 0 {
		cands = exact
	}
	// Ship-specific items lose to general ones of the same name.
	var general []*scwiki.Item
	for _, c := range cands {
		if len(c.RequiredTags) == 0 {
			general = append(general, c)
		}
	}
	if len(general) > 0 {
		cands = general
	}
	// Narrow to what fits, when anything does.
	var fit []*scwiki.Item
	for _, c := range cands {
		if inRange(c) {
			fit = append(fit, c)
		}
	}
	if len(fit) > 0 {
		cands = fit
	} else {
		// Nothing fits: report the smallest, the nearest miss for a slot.
		sort.SliceStable(cands, func(i, j int) bool { return cands[i].Size < cands[j].Size })
	}
	if len(exact) > 0 {
		if len(cands) > 1 && max == 0 {
			sizes := make([]string, 0, len(cands))
			for _, c := range cands {
				sizes = append(sizes, strconv.Itoa(int(c.Size)))
			}
			sort.Strings(sizes)
			return nil, fmt.Errorf("%s exists in sizes %s; say which size", cands[0].Name, strings.Join(sizes, ", "))
		}
		return cands[0], nil
	}
	switch len(cands) {
	case 0:
		what := "item"
		if len(types) == 1 {
			what = slotLabels[types[0]]
		}
		return nil, fmt.Errorf("no %s matches %q (use sc_components to list what exists)", what, name)
	case 1:
		return cands[0], nil
	}
	// Prefer the plainest name: "CF-337 Panther Repeater" over its
	// special-edition variants.
	sort.SliceStable(cands, func(i, j int) bool {
		return len(strings.Fields(cands[i].Name)) < len(strings.Fields(cands[j].Name))
	})
	if len(strings.Fields(cands[0].Name)) < len(strings.Fields(cands[1].Name)) {
		return cands[0], nil
	}
	names := make([]string, 0, len(cands))
	for _, c := range cands {
		names = append(names, fmt.Sprintf("%s (size %d)", c.Name, int(c.Size)))
	}
	if len(names) > 12 {
		names = append(names[:12], "...")
	}
	return nil, fmt.Errorf("%q matches several items: %s", name, strings.Join(names, "; "))
}

func containsAny(list, any []string) bool {
	for _, a := range any {
		if contains(list, a) {
			return true
		}
	}
	return false
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// resolveVehicle finds a ship in the wiki data by name.
func (d *Deps) resolveVehicle(ctx context.Context, name string) (*scwiki.Vehicle, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("ship name is empty")
	}
	v, err := d.Wiki.Vehicle(ctx, name)
	if err != nil && !errors.Is(err, scwiki.ErrNotFound) {
		return nil, err
	}
	if err == nil && len(v.Ports) > 0 {
		return v, nil
	}
	// Not found, or a stub: some ships have an empty record under their
	// short name ("Hull B") and the real one under another ("MISC Hull B").
	names, serr := d.Wiki.VehicleNames(ctx, name)
	if serr != nil {
		if v != nil {
			return v, nil
		}
		return nil, serr
	}
	var cands []string
	for _, n := range names {
		ln, lq := strings.ToLower(n), strings.ToLower(name)
		if v != nil && (ln == lq || !strings.HasSuffix(ln, " "+lq)) {
			continue // for a stub, only "<maker> <name>" is the same ship
		}
		cands = append(cands, n)
	}
	switch {
	case len(cands) == 1:
		if full, ferr := d.Wiki.Vehicle(ctx, cands[0]); ferr == nil && (v == nil || len(full.Ports) > 0) {
			return full, nil
		} else if v == nil {
			return nil, ferr
		}
	case v == nil && len(cands) == 0:
		return nil, fmt.Errorf("no ship matches %q", name)
	case v == nil:
		return nil, fmt.Errorf("%q matches several ships: %s", name, strings.Join(cands, "; "))
	}
	return v, nil
}

// gunSlot is one place a gun can be fitted.
type gunSlot struct {
	name      string
	min, max  scwiki.Num
	mountType string
	stockName string
	stockUUID string
	stock     *scwiki.Item // set when the vehicle record embeds the item
	dps       float64
	// restricted slots carry required tags: they take only guns made for
	// them, such as the ship's own.
	restricted bool
}

// gunSlots lists a ship's gun hardpoints. Most come from the vehicle's
// mounting positions; guns on turrets and gimbals that the API leaves out of
// that list are found by walking the port tree.
func gunSlots(v *scwiki.Vehicle) []gunSlot {
	var out []gunSlot
	covered := map[string]bool{}
	byID := map[string]*scwiki.Port{}
	var index func(ports []scwiki.Port, depth int)
	index = func(ports []scwiki.Port, depth int) {
		for i := range ports {
			if ports[i].PortID != "" {
				byID[ports[i].PortID] = &ports[i]
			}
			if depth < 4 {
				index(ports[i].Ports, depth+1)
			}
		}
	}
	index(v.Ports, 0)
	for _, m := range v.Mounts {
		// A turret is listed as one mount of the turret's own size; its
		// guns, with their real sizes, are found in the port tree below.
		if !isGunMount(m) || m.MountType == "Turret" ||
			(len(m.Payload) > 0 && !strings.HasPrefix(m.Payload[0].Type, "WeaponGun")) {
			continue
		}
		for _, p := range m.Payload {
			covered[p.PortID] = true
		}
		covered[m.PortID] = true
		g := gunSlot{name: m.HardpointName, min: m.MinSize, max: m.MaxSize, mountType: m.MountType, dps: r1(m.CombatStats.V.DPS)}
		if len(m.Payload) > 0 {
			g.stockName, g.stockUUID = m.Payload[0].Name, m.Payload[0].UUID
			if p := byID[m.Payload[0].PortID]; p != nil {
				g.restricted = len(p.RequiredTags) > 0
			}
		} else if p := byID[m.PortID]; p != nil {
			g.restricted = len(p.RequiredTags) > 0
		}
		out = append(out, g)
	}
	var walk func(parent *scwiki.Port, ports []scwiki.Port, depth int)
	walk = func(parent *scwiki.Port, ports []scwiki.Port, depth int) {
		guns := 0
		for i := range ports {
			if ports[i].Type == "WeaponGun" {
				guns++
			}
		}
		for i := range ports {
			p := &ports[i]
			if p.Type == "WeaponGun" && parent != nil && !covered[p.PortID] && !covered[parent.PortID] &&
				!strings.Contains(parent.Name, "tractor") && (!p.EquippedItem.Set || p.EquippedItem.V.Type == "WeaponGun") {
				g := gunSlot{name: parent.Name, min: p.Sizes.V.Min, max: p.Sizes.V.Max, mountType: parent.MountType,
					restricted: len(p.RequiredTags) > 0}
				if guns > 1 {
					g.name += " " + p.Name
				}
				if g.mountType == "" {
					g.mountType = parent.EquippedItem.V.Name
				}
				if it := p.EquippedItem; it.Set {
					g.stockName, g.stockUUID = it.V.Name, it.V.UUID
					if it.V.VehicleWeapon.Set {
						g.stock, g.dps = &p.EquippedItem.V, r1(it.V.VehicleWeapon.V.Damage.V.Burst)
					}
				}
				out = append(out, g)
			}
			if depth < 3 {
				walk(p, p.Ports, depth+1)
			}
		}
	}
	walk(nil, v.Ports, 0)
	return out
}

func sizeRange(min, max scwiki.Num) string {
	if min == max || min == 0 {
		return strconv.Itoa(int(max))
	}
	return fmt.Sprintf("%d-%d", int(min), int(max))
}

func isGunMount(m scwiki.Mount) bool { return m.MountType != "Rack" }

// Turrets appear among the mounting positions as "Turret" mounts; see gunSlots.

// ---- sc_ship_loadout ----

type ShipLoadoutInput struct {
	Ship    string `json:"ship,omitempty" jsonschema:"ship name, e.g. 'Sabre Comet' or 'Cutlass Black'. Leave empty to search ships by gun_size and role instead"`
	GunSize int    `json:"gun_size,omitempty" jsonschema:"search mode: find ships with a gun hardpoint that accepts this size, e.g. 4"`
	Role    string `json:"role,omitempty" jsonschema:"search mode, required: words from the ship role to search within, e.g. 'fighter', 'light fighter', 'gunship' or 'freight'. The first search of a role is slow (one request per ship)"`
}

type MountOut struct {
	Hardpoint  string   `json:"hardpoint"`
	Kind       string   `json:"kind" jsonschema:"gun or missile rack"`
	Size       string   `json:"size" jsonschema:"size, or min-max range, of what the hardpoint accepts"`
	MountType  string   `json:"mount_type,omitempty" jsonschema:"e.g. Gimbal, Fixed, Turret, Rack"`
	Fitted     []string `json:"fitted,omitempty" jsonschema:"stock weapons or missiles"`
	DPS        float64  `json:"dps,omitempty"`
	Restricted bool     `json:"restricted,omitempty" jsonschema:"the hardpoint only accepts guns made for it (typically the ship's own), not general guns of this size"`
}

// ShipMatch is one ship found by a hardpoint search.
type ShipMatch struct {
	Name     string      `json:"name"`
	Role     string      `json:"role,omitempty"`
	Status   string      `json:"production_status,omitempty"`
	Guns     int         `json:"gun_hardpoints" jsonschema:"all gun hardpoints on the ship"`
	Usable   int         `json:"usable" jsonschema:"hardpoints that accept the size and are not restricted"`
	Matching []MatchSlot `json:"matching" jsonschema:"the hardpoints that accept the size"`
}

type MatchSlot struct {
	Count      int    `json:"count"`
	Size       string `json:"size"`
	MountType  string `json:"mount_type,omitempty"`
	Fitted     string `json:"fitted,omitempty" jsonschema:"stock gun"`
	Restricted bool   `json:"restricted,omitempty" jsonschema:"only accepts guns made for it, not general guns of this size"`
}

type SlotOut struct {
	Type   string `json:"type"`
	Slots  int    `json:"slots"`
	Size   string `json:"size"`
	Fitted string `json:"fitted,omitempty" jsonschema:"stock component"`
	Grade  string `json:"grade,omitempty"`
	Class  string `json:"class,omitempty"`
}

type SignatureOut struct {
	IR             float64            `json:"ir"`
	EMIdle         float64            `json:"em_idle"`
	EMMax          float64            `json:"em_max"`
	ArmorEMFactor  float64            `json:"armor_em_factor,omitempty" jsonschema:"hull multiplier applied to component EM emissions; below 1 is a stealth hull"`
	ArmorIRFactor  float64            `json:"armor_ir_factor,omitempty"`
	ArmorCrossSect float64            `json:"armor_cross_section_factor,omitempty"`
	EMByGroup      map[string]float64 `json:"em_by_group,omitempty" jsonschema:"stock EM emission by component group, after the armor factor"`
}

type ShipLoadoutOutput struct {
	Name          string        `json:"name,omitempty"`
	Role          string        `json:"role,omitempty"`
	Status        string        `json:"production_status,omitempty" jsonschema:"e.g. flight-ready"`
	Note          string        `json:"note,omitempty"`
	Ships         []ShipMatch   `json:"ships,omitempty" jsonschema:"search mode: ships with a matching gun hardpoint, most usable hardpoints first"`
	Roles         []string      `json:"roles_searched,omitempty" jsonschema:"search mode: the ship roles the role words matched"`
	NoData        []string      `json:"no_loadout_data,omitempty" jsonschema:"search mode: ships in those roles that could not be checked"`
	Weapons       []MountOut    `json:"weapons,omitempty"`
	Components    []SlotOut     `json:"components,omitempty"`
	StockDPS      float64       `json:"stock_dps,omitempty" jsonschema:"pilot guns, burst"`
	StockSustDPS  float64       `json:"stock_sustained_dps,omitempty"`
	StockAlpha    float64       `json:"stock_alpha,omitempty"`
	MissileDamage float64       `json:"missile_damage,omitempty" jsonschema:"total damage of the stock missiles"`
	ShieldHP      float64       `json:"shield_hp,omitempty"`
	ShieldRegen   float64       `json:"shield_regen,omitempty"`
	HullHealth    float64       `json:"hull_health,omitempty"`
	SCMSpeed      float64       `json:"scm_speed,omitempty"`
	MaxSpeed      float64       `json:"max_speed,omitempty"`
	Signature     *SignatureOut `json:"signature,omitempty" jsonschema:"stock emissions"`
	GameVersion   string        `json:"game_version,omitempty"`
	URL           string        `json:"url,omitempty"`
	Source        string        `json:"source"`
}

func (d *Deps) shipLoadout(ctx context.Context, _ *mcp.CallToolRequest, in ShipLoadoutInput) (*mcp.CallToolResult, ShipLoadoutOutput, error) {
	out := ShipLoadoutOutput{Source: loadoutSource}
	if strings.TrimSpace(in.Ship) == "" {
		err := d.shipSearch(ctx, in, &out)
		return nil, out, err
	}
	v, err := d.resolveVehicle(ctx, in.Ship)
	if err != nil {
		return nil, out, err
	}
	out.Name, out.Role, out.GameVersion, out.URL = v.Name, v.Role, v.Version, v.WebURL
	if out.Role == "" {
		out.Role = v.Career
	}
	out.Status = v.Status.V.EN
	for _, g := range gunSlots(v) {
		mo := MountOut{Hardpoint: g.name, Kind: "gun", Size: sizeRange(g.min, g.max), MountType: g.mountType, DPS: g.dps, Restricted: g.restricted}
		if g.stockName != "" {
			mo.Fitted = []string{g.stockName}
		}
		out.Weapons = append(out.Weapons, mo)
	}
	racks := 0
	for _, m := range v.Mounts {
		if isGunMount(m) {
			continue
		}
		if m.MountType != "Rack" {
			continue
		}
		racks++
		mo := MountOut{Hardpoint: m.HardpointName, Kind: "missile rack", Size: sizeRange(m.MinSize, m.MaxSize), MountType: m.MountType}
		for _, p := range m.Payload {
			mo.Fitted = append(mo.Fitted, p.Name)
		}
		out.Weapons = append(out.Weapons, mo)
	}
	if racks == 0 {
		for _, p := range v.Ports {
			if p.Type != "MissileLauncher" {
				continue
			}
			mo := MountOut{Hardpoint: p.Name, Kind: "missile rack", Size: sizeRange(p.Sizes.V.Min, p.Sizes.V.Max), MountType: "Rack"}
			for _, c := range p.Ports {
				if c.EquippedItem.Set {
					mo.Fitted = append(mo.Fitted, c.EquippedItem.V.Name)
				}
			}
			out.Weapons = append(out.Weapons, mo)
		}
	}
	if len(v.Ports) == 0 {
		out.Note = "The data source has no loadout for this ship, so the lists are empty."
	}
	for _, t := range slotTypes {
		idx := map[string]int{}
		for _, p := range v.Ports {
			if p.Type != t || !p.Editable {
				continue
			}
			it := p.EquippedItem.V
			size := sizeRange(p.Sizes.V.Min, p.Sizes.V.Max)
			key := size + "|" + it.Name
			if i, ok := idx[key]; ok {
				out.Components[i].Slots++
				continue
			}
			idx[key] = len(out.Components)
			out.Components = append(out.Components, SlotOut{Type: slotLabels[t], Slots: 1, Size: size,
				Fitted: it.Name, Grade: string(it.Grade), Class: string(it.Class)})
		}
	}
	w := v.Weaponry.V
	out.StockDPS, out.StockSustDPS, out.StockAlpha, out.MissileDamage = r1(w.PilotDPS), r1(w.PilotSustained), r1(w.PilotAlpha), r1(w.MissileDamage)
	out.ShieldHP, out.ShieldRegen, out.HullHealth = r1(v.Shield.V.HP), r1(v.Shield.V.Regen), r1(v.Health)
	out.SCMSpeed, out.MaxSpeed = r1(v.Speed.V.SCM), r1(v.Speed.V.Max)
	out.Signature = &SignatureOut{IR: r1(v.Emission.V.IR), EMIdle: r1(v.Emission.V.EMIdle), EMMax: r1(v.Emission.V.EMMax),
		ArmorEMFactor: float64(v.Armor.V.EM), ArmorIRFactor: float64(v.Armor.V.IR), ArmorCrossSect: float64(v.Armor.V.CrossSection)}
	if g := v.Signature.V.EMGroups; len(g) > 0 {
		out.Signature.EMByGroup = map[string]float64{}
		for k, n := range g {
			out.Signature.EMByGroup[k] = r1(n)
		}
	}
	return nil, out, nil
}

// maxSearchShips bounds a hardpoint search, which costs one request per ship.
const maxSearchShips = 120

// shipGuns is what a hardpoint search keeps of a ship.
type shipGuns struct {
	name, role, status string
	guns               []gunSlot
	fetched            time.Time
}

// shipSearch finds the ships of a role with a gun hardpoint of a given size.
// The vehicle list has no hardpoints, so each ship's record is fetched; the
// little that is needed of each is cached.
func (d *Deps) shipSearch(ctx context.Context, in ShipLoadoutInput, out *ShipLoadoutOutput) error {
	words := strings.Fields(strings.ToLower(in.Role))
	if in.GunSize <= 0 || len(words) == 0 {
		return fmt.Errorf("give a ship, or both gun_size and role to search for ships")
	}
	for i, w := range words { // "fighters" also means "fighter"
		if len(w) > 4 {
			words[i] = strings.TrimSuffix(w, "s")
		}
	}
	roles, err := d.Wiki.VehicleRoles(ctx)
	if err != nil {
		return err
	}
	sort.Strings(roles)
	for _, r := range roles {
		if containsAll(strings.ToLower(r), words) {
			out.Roles = append(out.Roles, r)
		}
	}
	if len(out.Roles) == 0 {
		return fmt.Errorf("no ship role matches %q; roles are: %s", in.Role, strings.Join(roles, ", "))
	}
	var names []string
	seen := map[string]bool{}
	for _, r := range out.Roles {
		ns, err := d.Wiki.VehicleNamesByRole(ctx, r)
		if err != nil {
			return err
		}
		for _, n := range ns {
			if !seen[n] {
				seen[n] = true
				names = append(names, n)
			}
		}
	}
	if len(names) > maxSearchShips {
		return fmt.Errorf("%q covers %d ships in roles %s; narrow the role", in.Role, len(names), strings.Join(out.Roles, ", "))
	}
	size := scwiki.Num(in.GunSize)
	out.Ships = []ShipMatch{}
	for _, n := range names {
		sg, err := d.shipGunsOf(ctx, n)
		if err != nil {
			return err
		}
		if sg == nil {
			out.NoData = append(out.NoData, n)
			continue
		}
		m := ShipMatch{Name: sg.name, Role: sg.role, Status: sg.status, Guns: len(sg.guns), Matching: []MatchSlot{}}
		idx := map[MatchSlot]int{}
		for _, g := range sg.guns {
			if g.max < size || g.min > size {
				continue
			}
			if !g.restricted {
				m.Usable++
			}
			key := MatchSlot{Size: sizeRange(g.min, g.max), MountType: g.mountType, Fitted: g.stockName, Restricted: g.restricted}
			if i, ok := idx[key]; ok {
				m.Matching[i].Count++
				continue
			}
			idx[key] = len(m.Matching)
			key.Count = 1
			m.Matching = append(m.Matching, key)
		}
		if len(m.Matching) > 0 {
			out.Ships = append(out.Ships, m)
		}
	}
	sort.SliceStable(out.Ships, func(i, j int) bool {
		a, b := out.Ships[i], out.Ships[j]
		if a.Usable != b.Usable {
			return a.Usable > b.Usable
		}
		return a.Name < b.Name
	})
	return nil
}

// shipGunsOf returns a ship's gun hardpoints, or nil when the data source has
// no loadout for it.
func (d *Deps) shipGunsOf(ctx context.Context, name string) (*shipGuns, error) {
	d.gunsMu.Lock()
	sg, ok := d.guns[name]
	d.gunsMu.Unlock()
	if !ok || time.Since(sg.fetched) > 12*time.Hour {
		v, err := d.Wiki.Vehicle(ctx, name)
		if errors.Is(err, scwiki.ErrNotFound) {
			return nil, nil
		} else if err != nil {
			return nil, err
		}
		sg = &shipGuns{name: v.Name, role: v.Role, status: v.Status.V.EN, fetched: time.Now()}
		if len(v.Ports) > 0 {
			sg.guns = gunSlots(v)
			for i := range sg.guns {
				sg.guns[i].stock = nil // do not pin the full record in memory
			}
		} else {
			sg.name = ""
		}
		d.gunsMu.Lock()
		if d.guns == nil {
			d.guns = map[string]*shipGuns{}
		}
		d.guns[name] = sg
		d.gunsMu.Unlock()
	}
	if sg.name == "" {
		return nil, nil
	}
	return sg, nil
}

// ---- sc_components ----

type ComponentsInput struct {
	Type  string `json:"type,omitempty" jsonschema:"weapon, power plant, cooler, shield, quantum drive, radar or missile. Required unless query names an item"`
	Size  int    `json:"size,omitempty" jsonschema:"only this size, e.g. 3; strongly recommended"`
	Class string `json:"class,omitempty" jsonschema:"Stealth, Military, Civilian, Competition or Industrial (components, not weapons)"`
	Grade string `json:"grade,omitempty" jsonschema:"A, B, C or D"`
	Query string `json:"query,omitempty" jsonschema:"words that must appear in the name or weapon type, e.g. 'gatling', 'laser repeater', 'ballistic', or an item name such as 'VaporBlock' to get that item's statistics"`
	Limit int    `json:"limit,omitempty" jsonschema:"maximum items (default 25, max 100)"`
}

type ComponentsOutput struct {
	Items  []ItemStats `json:"items"`
	Total  int         `json:"total" jsonschema:"items matched before applying limit"`
	Sorted string      `json:"sorted_by,omitempty"`
	Source string      `json:"source"`
}

func (d *Deps) components(ctx context.Context, _ *mcp.CallToolRequest, in ComponentsInput) (*mcp.CallToolResult, ComponentsOutput, error) {
	out := ComponentsOutput{Items: []ItemStats{}, Source: loadoutSource}
	typ := ""
	q := url.Values{}
	if t := strings.ToLower(strings.TrimSpace(in.Type)); t != "" {
		var ok bool
		if typ, ok = componentTypes[t]; !ok {
			return nil, out, fmt.Errorf("unknown type %q (use weapon, power plant, cooler, shield, quantum drive, radar or missile)", in.Type)
		}
		q.Set("filter[type]", typ)
	} else if strings.TrimSpace(in.Query) == "" {
		return nil, out, fmt.Errorf("give a type, or a query naming an item")
	} else {
		// No type: look the words up by name across all ship items.
		q.Set("filter[query]", strings.TrimSpace(in.Query))
	}
	if in.Size > 0 {
		q.Set("filter[size]", strconv.Itoa(in.Size))
	}
	class := strings.TrimSpace(in.Class)
	if class != "" {
		class = strings.ToUpper(class[:1]) + strings.ToLower(class[1:])
		q.Set("filter[class]", class)
	}
	rows, err := d.Wiki.Items(ctx, q)
	if err != nil {
		return nil, out, err
	}
	words := strings.Fields(strings.ToLower(in.Query))
	grade := strings.ToUpper(strings.TrimSpace(in.Grade))
	seen := map[string]bool{}
	for i := range rows {
		it := &rows[i]
		key := it.Name + "|" + strconv.Itoa(int(it.Size))
		if seen[key] || (typ == "" && !shipItemTypes[it.Type]) || (grade != "" && !strings.EqualFold(string(it.Grade), grade)) ||
			(class != "" && !strings.EqualFold(string(it.Class), class)) || (in.Size > 0 && int(it.Size) != in.Size) {
			continue
		}
		if !containsAll(strings.ToLower(it.Name+" "+it.VehicleWeapon.V.Type), words) {
			continue
		}
		seen[key] = true
		out.Items = append(out.Items, statsOf(it))
	}
	key := func(s ItemStats) float64 { return 0 }
	switch typ {
	case "WeaponGun":
		out.Sorted, key = "dps, highest first", func(s ItemStats) float64 { return s.DPS }
	case "Shield":
		out.Sorted, key = "shield_hp, highest first", func(s ItemStats) float64 { return s.ShieldHP }
	case "PowerPlant":
		out.Sorted, key = "power_generation, highest first", func(s ItemStats) float64 { return s.PowerGeneration }
	case "Cooler":
		out.Sorted, key = "coolant_generation, highest first", func(s ItemStats) float64 { return s.CoolantGen }
	case "QuantumDrive":
		out.Sorted, key = "quantum_speed_mm_s, highest first", func(s ItemStats) float64 { return s.QuantumSpeed }
	default:
		out.Sorted = "name"
	}
	sort.SliceStable(out.Items, func(i, j int) bool {
		a, b := out.Items[i], out.Items[j]
		if a.Size != b.Size {
			return a.Size < b.Size
		}
		if key(a) != key(b) {
			return key(a) > key(b)
		}
		return a.Name < b.Name
	})
	out.Total = len(out.Items)
	if limit := clampLimit(in.Limit, 25, 100); len(out.Items) > limit {
		out.Items = out.Items[:limit]
	}
	return nil, out, nil
}

// ---- sc_loadout ----

type LoadoutInput struct {
	Ship         string   `json:"ship" jsonschema:"ship name, e.g. 'Sabre Comet'"`
	Weapons      []string `json:"weapons,omitempty" jsonschema:"guns to fit, in hardpoint order; a count prefix is allowed, e.g. ['2x Mantis GT-220', '2x CF-337 Panther']. One entry without a count fits every gun hardpoint; hardpoints left over keep their stock gun"`
	PowerPlant   string   `json:"power_plant,omitempty" jsonschema:"fit this power plant in every power plant slot"`
	Cooler       string   `json:"cooler,omitempty" jsonschema:"fit this cooler in every cooler slot"`
	Shield       string   `json:"shield,omitempty" jsonschema:"fit this shield generator in every shield slot"`
	QuantumDrive string   `json:"quantum_drive,omitempty" jsonschema:"fit this quantum drive"`
	Radar        string   `json:"radar,omitempty" jsonschema:"fit this radar"`
}

type LoadoutPart struct {
	Slot    string `json:"slot"`
	Count   int    `json:"count"`
	Changed bool   `json:"changed,omitempty" jsonschema:"differs from the stock loadout"`
	ItemStats
}

type LoadoutTotals struct {
	DPS             float64            `json:"dps" jsonschema:"all guns, burst"`
	SustainedDPS    float64            `json:"sustained_dps"`
	Alpha           float64            `json:"alpha"`
	DPSByDamageType map[string]float64 `json:"dps_by_damage_type,omitempty"`
	ShieldHP        float64            `json:"shield_hp"`
	ShieldRegen     float64            `json:"shield_regen"`
	PowerGeneration float64            `json:"power_generation" jsonschema:"power segments from all power plants"`
	PowerDraw       float64            `json:"power_draw" jsonschema:"power segments wanted by the listed parts at full power; the ship's other systems draw more"`
	CoolantGen      float64            `json:"coolant_generation"`
}

type LoadoutOutput struct {
	Ship       string        `json:"ship"`
	Parts      []LoadoutPart `json:"parts"`
	Problems   []string      `json:"problems,omitempty" jsonschema:"parts that do not fit; totals still include them"`
	Totals     LoadoutTotals `json:"totals"`
	Stock      LoadoutTotals `json:"stock_totals" jsonschema:"the same totals for the ship's stock loadout, for comparison"`
	ArmorEM    float64       `json:"armor_em_factor,omitempty" jsonschema:"hull multiplier applied to each part's EM emission"`
	ArmorIR    float64       `json:"armor_ir_factor,omitempty" jsonschema:"hull multiplier applied to each part's IR emission"`
	Cost       float64       `json:"cost,omitempty" jsonschema:"aUEC to buy the changed parts at their cheapest reported shop price"`
	NotForSale []string      `json:"not_for_sale,omitempty" jsonschema:"changed parts no shop sells; check sc_blueprint_details"`
	Source     string        `json:"source"`
}

type fitted struct {
	slot    string
	item    *scwiki.Item
	changed bool
}

func totalsOf(parts []fitted) LoadoutTotals {
	var t LoadoutTotals
	t.DPSByDamageType = map[string]float64{}
	for _, p := range parts {
		it := p.item
		if it == nil {
			continue
		}
		s := statsOf(it)
		t.DPS += s.DPS
		t.SustainedDPS += s.SustainedDPS
		t.Alpha += s.Alpha
		for k, v := range it.VehicleWeapon.V.Damage.V.DPS {
			if v > 0 {
				t.DPSByDamageType[k] += float64(v)
			}
		}
		t.ShieldHP += s.ShieldHP
		t.ShieldRegen += s.ShieldRegen
		t.PowerGeneration += s.PowerGeneration
		t.PowerDraw += s.PowerDraw
		t.CoolantGen += s.CoolantGen
	}
	for k, v := range t.DPSByDamageType {
		t.DPSByDamageType[k] = math.Round(v*10) / 10
	}
	for _, f := range []*float64{&t.DPS, &t.SustainedDPS, &t.Alpha, &t.ShieldHP, &t.ShieldRegen, &t.PowerGeneration,
		&t.PowerDraw, &t.CoolantGen} {
		*f = math.Round(*f*10) / 10
	}
	return t
}

// expandWeapons turns ["2x A", "B"] into ["A", "A", "B"].
func expandWeapons(in []string) []string {
	var out []string
	for _, w := range in {
		w = strings.TrimSpace(w)
		if w == "" {
			continue
		}
		n := 1
		if i := strings.IndexAny(w, "xX"); i > 0 && i < 3 && i+1 < len(w) && w[i+1] == ' ' {
			if c, err := strconv.Atoi(strings.TrimSpace(w[:i])); err == nil && c > 0 && c <= 16 {
				n, w = c, strings.TrimSpace(w[i+1:])
			}
		}
		for ; n > 0; n-- {
			out = append(out, w)
		}
	}
	return out
}

func (d *Deps) loadout(ctx context.Context, _ *mcp.CallToolRequest, in LoadoutInput) (*mcp.CallToolResult, LoadoutOutput, error) {
	out := LoadoutOutput{Parts: []LoadoutPart{}, Source: loadoutSource}
	fail := func(err error) (*mcp.CallToolResult, LoadoutOutput, error) { return nil, out, err }
	v, err := d.resolveVehicle(ctx, in.Ship)
	if err != nil {
		return fail(err)
	}
	out.Ship = v.Name

	var stock, custom []fitted
	fits := func(it *scwiki.Item, typ string, min, max scwiki.Num, slot string) {
		if len(it.RequiredTags) > 0 && !containsAny(v.PortTags, it.RequiredTags) {
			out.Problems = append(out.Problems, fmt.Sprintf("%s is a ship-specific item and does not fit the %s (%s)", it.Name, v.Name, slot))
		} else if it.Type != typ {
			out.Problems = append(out.Problems, fmt.Sprintf("%s is a %s, not a %s (%s)", it.Name, it.TypeLabel, slotLabels[typ], slot))
		} else if max > 0 && (it.Size > max || (min > 0 && it.Size < min)) {
			out.Problems = append(out.Problems, fmt.Sprintf("%s is size %d; %s takes size %s", it.Name, int(it.Size), slot, sizeRange(min, max)))
		}
	}

	// Guns.
	want := expandWeapons(in.Weapons)
	guns := gunSlots(v)
	if len(v.Ports) == 0 {
		return fail(fmt.Errorf("the data source has no loadout for %s", v.Name))
	}
	if len(want) == 1 && len(in.Weapons) == 1 && len(guns) > 1 {
		for len(want) < len(guns) {
			want = append(want, want[0])
		}
	}
	if len(want) > len(guns) {
		out.Problems = append(out.Problems, fmt.Sprintf("%d guns given but %s has %d gun hardpoints; the extra are ignored", len(want), v.Name, len(guns)))
		want = want[:len(guns)]
	}
	for i, g := range guns {
		// A stock weapon missing from the item data only costs the
		// comparison, so its error is not fatal.
		st := g.stock
		switch {
		case st != nil:
		case g.stockUUID != "":
			st, _ = d.Wiki.Item(ctx, g.stockUUID)
		case g.stockName != "":
			st, _ = d.resolveItem(ctx, g.stockName, g.min, g.max, "WeaponGun")
		}
		stock = append(stock, fitted{slot: g.name, item: st})
		if i >= len(want) {
			custom = append(custom, fitted{slot: g.name, item: st})
			continue
		}
		it, err := d.resolveItem(ctx, want[i], g.min, g.max, "WeaponGun")
		if err != nil {
			return fail(err)
		}
		fits(it, "WeaponGun", g.min, g.max, g.name)
		if g.restricted && (st == nil || st.Name != it.Name) {
			out.Problems = append(out.Problems, fmt.Sprintf("%s only accepts guns made for it, not %s", g.name, it.Name))
		}
		custom = append(custom, fitted{slot: g.name, item: it, changed: st == nil || st.Name != it.Name})
	}

	// Components.
	override := map[string]string{"PowerPlant": in.PowerPlant, "Cooler": in.Cooler, "Shield": in.Shield, "QuantumDrive": in.QuantumDrive, "Radar": in.Radar}
	for _, t := range slotTypes {
		var repl *scwiki.Item
		if name := strings.TrimSpace(override[t]); name != "" {
			var min, max scwiki.Num
			for _, p := range v.Ports {
				if p.Type == t && p.Editable {
					min, max = p.Sizes.V.Min, p.Sizes.V.Max
					break
				}
			}
			if repl, err = d.resolveItem(ctx, name, min, max, t); err != nil {
				return fail(err)
			}
		}
		n := 0
		for i := range v.Ports {
			p := &v.Ports[i]
			if p.Type != t || !p.Editable {
				continue
			}
			n++
			var st *scwiki.Item
			if p.EquippedItem.Set {
				st = &p.EquippedItem.V
			}
			stock = append(stock, fitted{slot: slotLabels[t], item: st})
			if repl == nil {
				custom = append(custom, fitted{slot: slotLabels[t], item: st})
				continue
			}
			if n == 1 {
				fits(repl, t, p.Sizes.V.Min, p.Sizes.V.Max, slotLabels[t]+" slot")
			}
			custom = append(custom, fitted{slot: slotLabels[t], item: repl, changed: st == nil || st.Name != repl.Name})
		}
		if repl != nil && n == 0 {
			out.Problems = append(out.Problems, fmt.Sprintf("%s has no swappable %s slot", v.Name, slotLabels[t]))
		}
	}

	// Group identical parts for output.
	idx := map[string]int{}
	for _, f := range custom {
		if f.item == nil {
			continue
		}
		kind := f.slot
		if f.item.Type == "WeaponGun" {
			kind = "gun"
		}
		key := kind + "|" + f.item.Name
		if i, ok := idx[key]; ok {
			out.Parts[i].Count++
		} else {
			idx[key] = len(out.Parts)
			out.Parts = append(out.Parts, LoadoutPart{Slot: kind, Count: 1, Changed: f.changed, ItemStats: statsOf(f.item)})
		}
		if f.changed {
			if s := statsOf(f.item); s.Price > 0 {
				out.Cost += s.Price
			} else if !contains(out.NotForSale, f.item.Name) {
				out.NotForSale = append(out.NotForSale, f.item.Name)
			}
		}
	}

	out.ArmorEM, out.ArmorIR = float64(v.Armor.V.EM), float64(v.Armor.V.IR)
	out.Totals, out.Stock = totalsOf(custom), totalsOf(stock)
	return nil, out, nil
}
