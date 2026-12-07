package scwiki

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// ErrNotFound is wrapped by errors for resources the API does not have.
var ErrNotFound = errors.New("not found")

// maxItemPages bounds one item query (200 items per page).
const maxItemPages = 6

// Num decodes a JSON number, and tolerates null, numeric strings and
// non-numeric strings such as "Infinite" (which become zero).
type Num float64

func (n *Num) UnmarshalJSON(b []byte) error {
	*n = 0
	var f float64
	if json.Unmarshal(b, &f) == nil {
		*n = Num(f)
		return nil
	}
	var s string
	if json.Unmarshal(b, &s) == nil {
		if v, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil {
			*n = Num(v)
		}
	}
	return nil
}

// Text decodes a JSON string, and tolerates null and numbers.
type Text string

func (t *Text) UnmarshalJSON(b []byte) error {
	*t = ""
	var s string
	if json.Unmarshal(b, &s) == nil {
		*t = Text(s)
		return nil
	}
	var f float64
	if json.Unmarshal(b, &f) == nil {
		*t = Text(strconv.FormatFloat(f, 'f', -1, 64))
	}
	return nil
}

// Strings decodes a JSON array of strings, and treats anything else (null, an
// object) as empty.
type Strings []string

func (l *Strings) UnmarshalJSON(b []byte) error {
	*l = nil
	var v []string
	if json.Unmarshal(b, &v) == nil {
		*l = v
	}
	return nil
}

// Obj decodes a JSON object into V. Anything else (null, or the empty array
// the API sends for an empty object) leaves V zero and Set false.
type Obj[T any] struct {
	V   T
	Set bool
}

func (o *Obj[T]) UnmarshalJSON(b []byte) error {
	var zero T
	o.V, o.Set = zero, false
	if len(b) == 0 || b[0] != '{' {
		return nil
	}
	if err := json.Unmarshal(b, &o.V); err != nil {
		return err
	}
	o.Set = true
	return nil
}

type minMax struct {
	Min Num `json:"min"`
	Max Num `json:"max"`
}

// Item is a ship weapon or component with its statistics. Only the blocks
// that apply to the item's type are set.
type Item struct {
	UUID          string `json:"uuid"`
	Name          string `json:"name"`
	Type          string `json:"type"`
	TypeLabel     string `json:"type_label"`
	Size          Num    `json:"size"`
	Grade         Text   `json:"grade"`
	Class         Text   `json:"class"`
	IsBaseVariant bool   `json:"is_base_variant"`
	IsCraftable   bool   `json:"is_craftable"`
	// RequiredTags is set on ship-specific ("bespoke") items: they fit only
	// a port carrying one of these tags.
	RequiredTags Strings `json:"required_tags"`
	WebURL       string  `json:"web_url"`
	Manufacturer Obj[struct {
		Name string `json:"name"`
	}] `json:"manufacturer"`
	VehicleWeapon Obj[struct {
		Type     string `json:"type"`
		Range    Num    `json:"range"`
		RPM      Num    `json:"rpm"`
		Capacity Num    `json:"capacity"`
		Damage   Obj[struct {
			Sustained Num           `json:"sustained_60s"`
			Burst     Num           `json:"burst"`
			Alpha     Num           `json:"alpha_total"`
			DPS       objectOf[Num] `json:"dps"`
		}] `json:"damage"`
	}] `json:"vehicle_weapon"`
	Ammunition Obj[struct {
		Speed Num `json:"speed"`
		Range Num `json:"range"`
	}] `json:"ammunition"`
	Shield Obj[struct {
		MaxHealth Num `json:"max_health"`
		RegenRate Num `json:"regen_rate"`
	}] `json:"shield"`
	PowerPlant Obj[struct {
		Segments Num `json:"power_segment_generation"`
	}] `json:"power_plant"`
	Cooler Obj[struct {
		Segments Num `json:"coolant_segment_generation"`
	}] `json:"cooler"`
	QuantumDrive Obj[struct {
		FuelRequirement Num `json:"quantum_fuel_requirement"`
		StandardJump    Obj[struct {
			DriveSpeed Num `json:"drive_speed"`
			Cooldown   Num `json:"cooldown_time"`
			SpoolUp    Num `json:"spool_up_time"`
		}] `json:"standard_jump"`
	}] `json:"quantum_drive"`
	Radar Obj[struct {
		Sensitivity Obj[struct {
			IR           Num `json:"infrared"`
			EM           Num `json:"electromagnetic"`
			CrossSection Num `json:"cross_section"`
		}] `json:"sensitivity"`
	}] `json:"radar"`
	Emission Obj[struct {
		IR    Num `json:"ir"`
		EMMax Num `json:"em_max"`
	}] `json:"emission"`
	ResourceNetwork Obj[struct {
		Usage Obj[struct {
			Power   Obj[minMax] `json:"power"`
			Coolant Obj[minMax] `json:"coolant"`
		}] `json:"usage"`
	}] `json:"resource_network"`
	Durability Obj[struct {
		Health Num `json:"health"`
	}] `json:"durability"`
	UEXPrices Obj[struct {
		Purchase []struct {
			PriceBuy     Num    `json:"price_buy"`
			TerminalName string `json:"terminal_name"`
		} `json:"purchase"`
	}] `json:"uex_prices"`
}

// Mount is a weapon or missile hardpoint of a vehicle.
type Mount struct {
	PortID        string `json:"port_id"`
	HardpointName string `json:"hardpoint_name"`
	MinSize       Num    `json:"min_size"`
	MaxSize       Num    `json:"max_size"`
	MountType     string `json:"mount_type"`
	Payload       []struct {
		PortID string `json:"port_id"`
		UUID   string `json:"uuid"`
		Name   string `json:"name"`
		Type   string `json:"type"`
		Size   Num    `json:"size"`
	} `json:"payload"`
	CombatStats Obj[struct {
		DPS Num `json:"dps"`
	}] `json:"combat_stats"`
}

// Port is an item slot of a vehicle.
type Port struct {
	PortID    string  `json:"port_id"`
	Name      string  `json:"name"`
	Type      string  `json:"type"`
	MountType string  `json:"mount_type"`
	Editable  bool    `json:"editable"`
	PortTags  Strings `json:"port_tags"`
	// RequiredTags restricts the port to items carrying one of these tags,
	// e.g. a ship's own guns.
	RequiredTags Strings     `json:"required_tags"`
	Sizes        Obj[minMax] `json:"sizes"`
	EquippedItem Obj[Item]   `json:"equipped_item"`
	Ports        []Port      `json:"ports"` // slots on the equipped item, e.g. a turret's guns
}

// Vehicle is a ship or ground vehicle with its stock loadout.
type Vehicle struct {
	Name      string  `json:"name"`
	GameName  string  `json:"game_name"`
	Role      string  `json:"role"`
	Career    string  `json:"career"`
	SizeClass Num     `json:"size_class"`
	Health    Num     `json:"health"`
	WebURL    string  `json:"web_url"`
	Version   string  `json:"version"`
	ClassName string  `json:"class_name"`
	PortTags  Strings `json:"port_tags"`
	Status    Obj[struct {
		EN string `json:"en_EN"`
	}] `json:"production_status"`
	Emission Obj[struct {
		IR     Num `json:"ir"`
		EMIdle Num `json:"em_idle"`
		EMMax  Num `json:"em_max"`
	}] `json:"emission"`
	Shield Obj[struct {
		HP    Num `json:"hp"`
		Regen Num `json:"regeneration"`
	}] `json:"shield"`
	Speed Obj[struct {
		SCM Num `json:"scm"`
		Max Num `json:"max"`
	}] `json:"speed"`
	Armor Obj[struct {
		IR           Num `json:"signal_infrared"`
		EM           Num `json:"signal_electromagnetic"`
		CrossSection Num `json:"signal_cross_section"`
	}] `json:"armor"`
	Weaponry Obj[struct {
		PilotDPS       Num `json:"pilot_dps"`
		PilotAlpha     Num `json:"pilot_alpha"`
		PilotSustained Num `json:"pilot_sustained_dps"`
		MissileDamage  Num `json:"total_missile_damage"`
	}] `json:"weaponry"`
	Signature Obj[struct {
		EMGroups objectOf[Num] `json:"em_groups_shields"`
	}] `json:"signature"`
	Mounts []Mount `json:"mounting_positions"`
	Ports  []Port  `json:"ports"`
}

type vehicleEntry struct {
	v       *Vehicle
	fetched time.Time
}

type itemsEntry struct {
	rows    []Item
	fetched time.Time
}

// Vehicle returns one vehicle by name ("Sabre Comet"; case does not matter).
// The error wraps ErrNotFound when the API has no vehicle of that name.
func (c *Client) Vehicle(ctx context.Context, name string) (*Vehicle, error) {
	key := strings.ToLower(strings.TrimSpace(name))
	c.mu.Lock()
	e, ok := c.vehicles[key]
	c.mu.Unlock()
	if ok && time.Since(e.fetched) < cacheTTL {
		return e.v, nil
	}
	var resp struct {
		Data Vehicle `json:"data"`
	}
	if err := c.get(ctx, "vehicles/"+url.PathEscape(strings.TrimSpace(name)), nil, &resp); err != nil {
		return nil, err
	}
	c.mu.Lock()
	if c.vehicles == nil || len(c.vehicles) >= 64 {
		c.vehicles = map[string]vehicleEntry{}
	}
	c.vehicles[key] = vehicleEntry{v: &resp.Data, fetched: time.Now()}
	c.mu.Unlock()
	return &resp.Data, nil
}

// VehicleNames returns the names of vehicles matching a search text.
func (c *Client) VehicleNames(ctx context.Context, query string) ([]string, error) {
	var resp struct {
		Data []struct {
			Name string `json:"name"`
		} `json:"data"`
	}
	q := url.Values{"filter[query]": {query}, "page[size]": {"15"}}
	if err := c.get(ctx, "vehicles", q, &resp); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(resp.Data))
	for _, v := range resp.Data {
		names = append(names, v.Name)
	}
	return names, nil
}

// Items returns every item matching the given API filters, e.g.
// {"filter[type]": {"Cooler"}, "filter[size]": {"1"}}. Results are cached
// per query.
func (c *Client) Items(ctx context.Context, filters url.Values) ([]Item, error) {
	key := filters.Encode()
	c.mu.Lock()
	e, ok := c.items[key]
	c.mu.Unlock()
	if ok && time.Since(e.fetched) < cacheTTL {
		return e.rows, nil
	}
	var all []Item
	for page := 1; ; page++ {
		q := url.Values{"page[size]": {strconv.Itoa(pageSize)}, "page[number]": {strconv.Itoa(page)}}
		for k, v := range filters {
			q[k] = v
		}
		var resp struct {
			Data []Item `json:"data"`
			Meta struct {
				LastPage int `json:"last_page"`
			} `json:"meta"`
		}
		if err := c.get(ctx, "items", q, &resp); err != nil {
			return nil, err
		}
		all = append(all, resp.Data...)
		if len(resp.Data) == 0 || page >= resp.Meta.LastPage || page >= maxItemPages {
			break
		}
	}
	c.mu.Lock()
	if c.items == nil || len(c.items) >= 64 {
		c.items = map[string]itemsEntry{}
	}
	c.items[key] = itemsEntry{rows: all, fetched: time.Now()}
	c.mu.Unlock()
	return all, nil
}

// Item returns one item by UUID.
func (c *Client) Item(ctx context.Context, uuid string) (*Item, error) {
	key := "uuid:" + uuid
	c.mu.Lock()
	e, ok := c.items[key]
	c.mu.Unlock()
	if ok && len(e.rows) == 1 && time.Since(e.fetched) < cacheTTL {
		return &e.rows[0], nil
	}
	var resp struct {
		Data Item `json:"data"`
	}
	if err := c.get(ctx, "items/"+url.PathEscape(uuid), nil, &resp); err != nil {
		return nil, err
	}
	rows := []Item{resp.Data}
	c.mu.Lock()
	if c.items == nil || len(c.items) >= 64 {
		c.items = map[string]itemsEntry{}
	}
	c.items[key] = itemsEntry{rows: rows, fetched: time.Now()}
	c.mu.Unlock()
	return &rows[0], nil
}

type namesEntry struct {
	names   []string
	fetched time.Time
}

// VehicleRoles returns the roles vehicles are filed under, e.g. "Light
// Fighter" or "Medium Freight".
func (c *Client) VehicleRoles(ctx context.Context) ([]string, error) {
	c.mu.Lock()
	e, ok := c.names["roles"]
	c.mu.Unlock()
	if ok && time.Since(e.fetched) < cacheTTL {
		return e.names, nil
	}
	var resp struct {
		Filters struct {
			Role []struct {
				Value Text `json:"value"`
			} `json:"role"`
		} `json:"filters"`
	}
	if err := c.get(ctx, "vehicles/filters", nil, &resp); err != nil {
		return nil, err
	}
	var roles []string
	for _, r := range resp.Filters.Role {
		if r.Value != "" {
			roles = append(roles, string(r.Value))
		}
	}
	c.putNames("roles", roles)
	return roles, nil
}

// VehicleNamesByRole returns the names of the vehicles with exactly this role.
func (c *Client) VehicleNamesByRole(ctx context.Context, role string) ([]string, error) {
	key := "role:" + role
	c.mu.Lock()
	e, ok := c.names[key]
	c.mu.Unlock()
	if ok && time.Since(e.fetched) < cacheTTL {
		return e.names, nil
	}
	var names []string
	// List rows are large (about 50 KB each), so pages are kept small.
	for page := 1; page <= 10; page++ {
		var resp struct {
			Data []struct {
				Name string `json:"name"`
			} `json:"data"`
			Meta struct {
				LastPage int `json:"last_page"`
			} `json:"meta"`
		}
		q := url.Values{"filter[role]": {role}, "page[size]": {"40"}, "page[number]": {strconv.Itoa(page)}}
		if err := c.get(ctx, "vehicles", q, &resp); err != nil {
			return nil, err
		}
		for _, v := range resp.Data {
			names = append(names, v.Name)
		}
		if len(resp.Data) == 0 || page >= resp.Meta.LastPage {
			break
		}
	}
	c.putNames(key, names)
	return names, nil
}

func (c *Client) putNames(key string, names []string) {
	c.mu.Lock()
	if c.names == nil {
		c.names = map[string]namesEntry{}
	}
	c.names[key] = namesEntry{names: names, fetched: time.Now()}
	c.mu.Unlock()
}
