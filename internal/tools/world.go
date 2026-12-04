package tools

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/xenoweaver/sc-mcp/internal/refdata"
	"github.com/xenoweaver/sc-mcp/internal/uex"
)

var terminalTypes = []string{"commodity", "commodity_raw", "item", "vehicle_buy", "vehicle_rent", "fuel"}

// ---- uex_terminals ----

type TerminalsInput struct {
	Location string `json:"location,omitempty" jsonschema:"a city, station, outpost, moon, planet or star system, by name or kind:id. Required unless type is given"`
	Type     string `json:"type,omitempty" jsonschema:"commodity (trade), commodity_raw (ore sales), item (shops), vehicle_buy, vehicle_rent or fuel. Required unless location is given"`
	Limit    int    `json:"limit,omitempty" jsonschema:"maximum terminals (default 30, max 200)"`
}

type TerminalOut struct {
	Ref      string   `json:"ref" jsonschema:"terminal:id reference accepted by the other tools"`
	Name     string   `json:"name"`
	Code     string   `json:"code,omitempty"`
	Type     string   `json:"type"`
	Location string   `json:"location,omitempty"`
	Features []string `json:"features,omitempty"`
}

type TerminalsOutput struct {
	Terminals []TerminalOut `json:"terminals"`
	Total     int           `json:"total" jsonschema:"terminals found before applying limit"`
}

func (d *Deps) listTerminals(ctx context.Context, _ *mcp.CallToolRequest, in TerminalsInput) (*mcp.CallToolResult, TerminalsOutput, error) {
	out := TerminalsOutput{Terminals: []TerminalOut{}}
	typ := strings.ToLower(strings.TrimSpace(in.Type))
	if typ != "" && !slices.Contains(terminalTypes, typ) {
		return nil, out, fmt.Errorf("unknown type %q (use %s)", in.Type, strings.Join(terminalTypes, ", "))
	}
	if in.Location == "" && typ == "" {
		return nil, out, fmt.Errorf("give a location, a type, or both")
	}
	var types []string
	if typ != "" {
		types = []string{typ}
	}

	var ts []uex.Terminal
	if in.Location != "" {
		e, err := d.Ref.Resolve(ctx, in.Location, nil, refdata.LocationKinds...)
		if err != nil {
			return nil, out, fmt.Errorf("location: %w", err)
		}
		if ts, err = d.Ref.TerminalsAt(ctx, e, types...); err != nil {
			return nil, out, err
		}
	} else {
		all, err := d.Ref.Terminals(ctx)
		if err != nil {
			return nil, out, err
		}
		for _, t := range all {
			if t.Type == typ {
				ts = append(ts, t)
			}
		}
	}
	sort.SliceStable(ts, func(i, j int) bool {
		if a, b := refdata.TerminalPlace(ts[i]), refdata.TerminalPlace(ts[j]); a != b {
			return a < b
		}
		return ts[i].Name < ts[j].Name
	})
	out.Total = len(ts)
	if limit := clampLimit(in.Limit, 30, 200); len(ts) > limit {
		ts = ts[:limit]
	}
	for _, t := range ts {
		out.Terminals = append(out.Terminals, TerminalOut{
			Ref: fmt.Sprintf("terminal:%d", t.ID), Name: t.Name, Code: t.Code, Type: t.Type,
			Location: refdata.TerminalPlace(t), Features: t.Features(),
		})
	}
	return nil, out, nil
}

// ---- uex_locations ----

type LocationsInput struct {
	Within string   `json:"within,omitempty" jsonschema:"a star system, planet or moon, by name or kind:id; omit to list star systems"`
	Kinds  []string `json:"kinds,omitempty" jsonschema:"restrict to: planet, moon, space_station, city, outpost"`
	Limit  int      `json:"limit,omitempty" jsonschema:"maximum locations (default 50, max 200)"`
}

type LocationOut struct {
	Ref      string   `json:"ref" jsonschema:"kind:id reference accepted by the other tools"`
	Kind     string   `json:"kind"`
	Name     string   `json:"name"`
	Code     string   `json:"code,omitempty"`
	Parent   string   `json:"parent,omitempty" jsonschema:"where it is"`
	Features []string `json:"features,omitempty"`
}

type LocationsOutput struct {
	Locations []LocationOut `json:"locations"`
	Total     int           `json:"total" jsonschema:"locations found before applying limit"`
}

func (d *Deps) locations(ctx context.Context, _ *mcp.CallToolRequest, in LocationsInput) (*mcp.CallToolResult, LocationsOutput, error) {
	out := LocationsOutput{Locations: []LocationOut{}}
	var kinds []refdata.Kind
	for _, k := range in.Kinds {
		kind := refdata.Kind(strings.ToLower(strings.TrimSpace(k)))
		if !slices.Contains(refdata.PlaceKinds, kind) {
			return nil, out, fmt.Errorf("unknown kind %q", k)
		}
		kinds = append(kinds, kind)
	}
	var parent *refdata.Entity
	if in.Within != "" {
		e, err := d.Ref.Resolve(ctx, in.Within, nil, refdata.KindStarSystem, refdata.KindPlanet, refdata.KindMoon)
		if err != nil {
			return nil, out, fmt.Errorf("within: %w", err)
		}
		parent = &e
	}
	es, err := d.Ref.Children(ctx, parent, kinds)
	if err != nil {
		return nil, out, err
	}
	sort.SliceStable(es, func(i, j int) bool {
		if ri, rj := slices.Index(refdata.PlaceKinds, es[i].Kind), slices.Index(refdata.PlaceKinds, es[j].Kind); ri != rj {
			return ri < rj
		}
		return es[i].Name < es[j].Name
	})
	out.Total = len(es)
	if limit := clampLimit(in.Limit, 50, 200); len(es) > limit {
		es = es[:limit]
	}
	for _, e := range es {
		l := LocationOut{Ref: e.Ref(), Kind: string(e.Kind), Name: e.Name, Code: e.Code, Features: e.Features}
		if e.Kind != refdata.KindStarSystem {
			l.Parent = e.Context
		}
		out.Locations = append(out.Locations, l)
	}
	return nil, out, nil
}

// ---- uex_distances ----

type DistanceInput struct {
	Origin      string `json:"origin" jsonschema:"a terminal, city, station or outpost, by name or kind:id"`
	Destination string `json:"destination" jsonschema:"same forms as origin"`
}

type DistanceOutput struct {
	Origin           string  `json:"origin"`
	Destination      string  `json:"destination"`
	OriginOrbit      string  `json:"origin_orbit,omitempty" jsonschema:"the body or point the origin orbits; distances are measured between orbits"`
	DestinationOrbit string  `json:"destination_orbit,omitempty"`
	DistanceGM       float64 `json:"distance_gm" jsonschema:"gigametres; 0 if UEX has no distance for this pair"`
	Note             string  `json:"note,omitempty"`
}

func (d *Deps) distance(ctx context.Context, _ *mcp.CallToolRequest, in DistanceInput) (*mcp.CallToolResult, DistanceOutput, error) {
	var out DistanceOutput
	// Distances are keyed by terminal; any terminal at the place will do.
	pick := func(label, ref string) (int, string, error) {
		loc, err := d.resolveLocation(ctx, ref)
		if err != nil {
			return 0, "", fmt.Errorf("%s: %w", label, err)
		}
		switch loc.entity.Kind {
		case refdata.KindStarSystem, refdata.KindPlanet, refdata.KindMoon:
			return 0, "", fmt.Errorf("%s: %q is a %s; name a station, city, outpost or terminal there",
				label, loc.entity.Name, loc.entity.Kind)
		}
		id := 0
		for t := range loc.terminals {
			if id == 0 || t < id {
				id = t
			}
		}
		return id, loc.entity.Name, nil
	}
	from, fromName, err := pick("origin", in.Origin)
	if err != nil {
		return nil, out, err
	}
	to, toName, err := pick("destination", in.Destination)
	if err != nil {
		return nil, out, err
	}
	out.Origin, out.Destination = fromName, toName
	if from == to {
		out.Note = "Origin and destination are the same place."
		return nil, out, nil
	}
	q := url.Values{"id_terminal_origin": {strconv.Itoa(from)}, "id_terminal_destination": {strconv.Itoa(to)}}
	var td uex.TerminalDistance
	if err := d.Client.Get(ctx, "terminals_distances", q, uex.TTLReference, &td); err != nil {
		// An empty result arrives as [] rather than an object.
		if !strings.Contains(err.Error(), "decoding data") {
			return nil, out, err
		}
	}
	out.OriginOrbit, out.DestinationOrbit, out.DistanceGM = td.OrbitOrigin, td.OrbitDestination, float64(td.Distance)
	if out.DistanceGM == 0 {
		out.Note = "UEX has no distance for this pair (it may be within one orbit, or unmeasured)."
	}
	return nil, out, nil
}

// ---- uex_status ----

type StatusInput struct{}

type StatusOutput struct {
	LiveVersion   string         `json:"live_version,omitempty" jsonschema:"current live game version"`
	PTUVersion    string         `json:"ptu_version,omitempty" jsonschema:"current public test version"`
	Authenticated bool           `json:"authenticated" jsonschema:"whether the server sends a UEX bearer token"`
	Reference     map[string]int `json:"reference" jsonschema:"number of indexed entities per kind"`
}

func (d *Deps) status(ctx context.Context, _ *mcp.CallToolRequest, _ StatusInput) (*mcp.CallToolResult, StatusOutput, error) {
	out := StatusOutput{Authenticated: d.Client.Authenticated(), Reference: map[string]int{}}
	var gv uex.GameVersions
	if err := d.Client.Get(ctx, "game_versions", nil, uex.TTLItems, &gv); err != nil {
		return nil, out, err
	}
	out.LiveVersion, out.PTUVersion = gv.Live, gv.PTU
	counts, err := d.Ref.Counts(ctx)
	if err != nil {
		return nil, out, err
	}
	for k, n := range counts {
		out.Reference[string(k)] = n
	}
	return nil, out, nil
}
