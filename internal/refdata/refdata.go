// Package refdata keeps an index of UEX reference entities (locations,
// terminals, commodities, vehicles) so tools can accept names instead of IDs.
package refdata

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/xenoweaver/sc-mcp/internal/uex"
)

type Kind string

const (
	KindCommodity    Kind = "commodity"
	KindTerminal     Kind = "terminal"
	KindStarSystem   Kind = "star_system"
	KindPlanet       Kind = "planet"
	KindMoon         Kind = "moon"
	KindSpaceStation Kind = "space_station"
	KindCity         Kind = "city"
	KindOutpost      Kind = "outpost"
	KindVehicle      Kind = "vehicle"
)

// AllKinds lists every kind, in display order.
var AllKinds = []Kind{KindCommodity, KindTerminal, KindStarSystem, KindPlanet, KindMoon,
	KindSpaceStation, KindCity, KindOutpost, KindVehicle}

// LocationKinds are the kinds accepted wherever a tool takes a location, in
// the order used to break ties between equally good name matches.
var LocationKinds = []Kind{KindPlanet, KindMoon, KindCity, KindSpaceStation, KindOutpost,
	KindTerminal, KindStarSystem}

// Entity is one resolvable thing.
type Entity struct {
	Kind    Kind
	ID      int
	Name    string
	Code    string
	Context string // where it is, or what it is
	// TerminalType is set for terminals: commodity, item, fuel, ...
	TerminalType string
	// Raw is set for unrefined commodities (ores and raw materials).
	Raw bool
	// Features lists notable facilities of a place or terminal.
	Features []string
	// SystemID, PlanetID and MoonID locate places and terminals; 0 if not
	// applicable.
	SystemID, PlanetID, MoonID int

	names []string // normalised name, code and aliases
}

// Ref is the "kind:id" form accepted by Resolve.
func (e Entity) Ref() string { return fmt.Sprintf("%s:%d", e.Kind, e.ID) }

// Match is a search hit. Score is 100 for an exact match.
type Match struct {
	Entity
	Score int
}

// AmbiguousError reports a name that matched several entities.
type AmbiguousError struct {
	Query      string
	Candidates []Match
}

func (e *AmbiguousError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%q is ambiguous; pass one of these as kind:id instead:", e.Query)
	for _, c := range e.Candidates {
		fmt.Fprintf(&b, "\n  %s  %s", c.Ref(), c.Name)
		if c.Context != "" {
			fmt.Fprintf(&b, " (%s)", c.Context)
		}
	}
	return b.String()
}

// Index loads reference data lazily and refreshes it after ttl.
type Index struct {
	c   *uex.Client
	ttl time.Duration

	mu     sync.Mutex
	snap   *snapshot
	loaded time.Time
}

type snapshot struct {
	entities  []Entity
	byRef     map[string]int // Ref -> index into entities
	terminals []uex.Terminal
	termByID  map[int]uex.Terminal
}

func New(c *uex.Client) *Index {
	return &Index{c: c, ttl: uex.TTLReference}
}

func (ix *Index) get(ctx context.Context) (*snapshot, error) {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	if ix.snap != nil && time.Since(ix.loaded) < ix.ttl {
		return ix.snap, nil
	}
	s, err := load(ctx, ix.c)
	if err != nil {
		if ix.snap != nil {
			return ix.snap, nil // serve stale data rather than fail
		}
		return nil, fmt.Errorf("loading UEX reference data: %w", err)
	}
	ix.snap, ix.loaded = s, time.Now()
	return s, nil
}

func load(ctx context.Context, c *uex.Client) (*snapshot, error) {
	var (
		systems     []uex.StarSystem
		commodities []uex.Commodity
		terminals   []uex.Terminal
		vehicles    []uex.Vehicle
		places      = map[Kind]*[]uex.Place{
			KindPlanet: {}, KindMoon: {}, KindSpaceStation: {}, KindCity: {}, KindOutpost: {},
		}
	)
	var wg sync.WaitGroup
	var errMu sync.Mutex
	var firstErr error
	fetch := func(resource string, out any) {
		wg.Go(func() {
			if err := c.Get(ctx, resource, nil, uex.TTLReference, out); err != nil {
				errMu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				errMu.Unlock()
			}
		})
	}
	fetch("star_systems", &systems)
	fetch("commodities", &commodities)
	fetch("terminals", &terminals)
	fetch("vehicles", &vehicles)
	fetch("planets", places[KindPlanet])
	fetch("moons", places[KindMoon])
	fetch("space_stations", places[KindSpaceStation])
	fetch("cities", places[KindCity])
	fetch("outposts", places[KindOutpost])
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}

	s := &snapshot{byRef: map[string]int{}, termByID: map[int]uex.Terminal{}}
	add := func(e Entity, aliases ...string) {
		for _, a := range append([]string{e.Name, e.Code}, aliases...) {
			if n := normalize(a); n != "" && !slices.Contains(e.names, n) {
				e.names = append(e.names, n)
			}
		}
		s.byRef[e.Ref()] = len(s.entities)
		s.entities = append(s.entities, e)
	}

	for _, x := range systems {
		if x.IsAvailable == 1 {
			add(Entity{Kind: KindStarSystem, ID: x.ID, Name: x.Name, Code: x.Code, Context: "star system", SystemID: x.ID})
		}
	}
	for _, kind := range []Kind{KindPlanet, KindMoon, KindSpaceStation, KindCity, KindOutpost} {
		for _, x := range *places[kind] {
			if x.IsAvailable != 1 {
				continue
			}
			e := Entity{Kind: kind, ID: x.ID, Name: x.Name, Code: x.Code,
				Context:  joinNonEmpty(x.StarSystemName, x.PlanetName, x.MoonName),
				Features: x.Features(),
				SystemID: x.IDStarSystem, PlanetID: x.IDPlanet, MoonID: x.IDMoon}
			switch kind {
			case KindPlanet:
				e.PlanetID = x.ID
			case KindMoon:
				e.MoonID = x.ID
			}
			add(e, x.Nickname, x.NameOrigin)
		}
	}
	for _, x := range terminals {
		if x.IsAvailable != 1 {
			continue
		}
		s.terminals = append(s.terminals, x)
		s.termByID[x.ID] = x
		add(Entity{Kind: KindTerminal, ID: x.ID, Name: x.Name, Code: x.Code, TerminalType: x.Type,
			Context:  joinNonEmpty(x.Type+" terminal", TerminalPlace(x)),
			Features: x.Features(),
			SystemID: x.IDStarSystem, PlanetID: x.IDPlanet, MoonID: x.IDMoon},
			x.Nickname, x.Displayname, x.Fullname)
	}
	for _, x := range commodities {
		ctxParts := []string{x.Kind}
		if x.IsRaw == 1 {
			ctxParts = append(ctxParts, "raw")
		}
		if x.IsIllegal == 1 {
			ctxParts = append(ctxParts, "illegal")
		}
		if x.IsAvailable != 1 {
			ctxParts = append(ctxParts, "not currently available")
		}
		add(Entity{Kind: KindCommodity, ID: x.ID, Name: x.Name, Code: x.Code, Raw: x.IsRaw == 1,
			Context: strings.Join(ctxParts, ", ")}, x.Slug)
	}
	for _, x := range vehicles {
		add(Entity{Kind: KindVehicle, ID: x.ID, Name: x.NameFull, Code: "",
			Context: fmt.Sprintf("%g SCU cargo", x.SCU)}, x.Name, x.Slug)
	}
	return s, nil
}

// Search returns the best matches for query among kinds (all kinds if empty).
func (ix *Index) Search(ctx context.Context, query string, kinds []Kind, limit int) ([]Match, error) {
	s, err := ix.get(ctx)
	if err != nil {
		return nil, err
	}
	return s.search(query, kinds, nil, limit), nil
}

func (s *snapshot) search(query string, kinds []Kind, filter func(Entity) bool, limit int) []Match {
	q := normalize(query)
	if q == "" {
		return nil
	}
	qTokens := strings.Fields(q)
	var out []Match
	for _, e := range s.entities {
		if len(kinds) > 0 && !slices.Contains(kinds, e.Kind) {
			continue
		}
		if filter != nil && !filter(e) {
			continue
		}
		if sc := score(q, qTokens, e.names); sc > 0 {
			out = append(out, Match{Entity: e, Score: sc})
		}
	}
	rank := func(k Kind) int {
		if i := slices.Index(kinds, k); i >= 0 {
			return i
		}
		return slices.Index(AllKinds, k)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		if ra, rb := rank(a.Kind), rank(b.Kind); ra != rb {
			return ra < rb
		}
		if len(a.Name) != len(b.Name) {
			return len(a.Name) < len(b.Name)
		}
		return a.Name < b.Name
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// exactAlias is the score of an exact match on a code or alias. Scores at or
// above it count as exact when resolving.
const exactAlias = 95

// score rates how well q matches an entity whose normalised names are given,
// primary name first. 0 means no match.
func score(q string, qTokens []string, names []string) int {
	best := 0
	for i, n := range names {
		sc := 0
		switch {
		case n == q && i == 0:
			sc = 100 // the entity's own name
		case n == q:
			sc = exactAlias // its code, nickname or another alias
		case strings.HasPrefix(n, q+" "):
			sc = 85
		case strings.HasPrefix(n, q):
			sc = 80
		case strings.Contains(" "+n+" ", " "+q+" "):
			sc = 70
		case strings.Contains(n, q):
			sc = 60
		default:
			nTokens := strings.Fields(n)
			all := true
			for _, qt := range qTokens {
				if !slices.ContainsFunc(nTokens, func(nt string) bool { return strings.HasPrefix(nt, qt) }) {
					all = false
					break
				}
			}
			if all {
				sc = 50
			}
		}
		if sc > best {
			best = sc
		}
	}
	return best
}

// Resolve turns a user reference into exactly one entity. ref may be a name,
// a code, "kind:id", or a bare number (taken as an ID of kinds[0]). filter,
// if non-nil, restricts candidates. Ties between exact matches of different
// kinds go to the kind listed first.
func (ix *Index) Resolve(ctx context.Context, ref string, filter func(Entity) bool, kinds ...Kind) (Entity, error) {
	s, err := ix.get(ctx)
	if err != nil {
		return Entity{}, err
	}
	ref = strings.TrimSpace(ref)
	if k, idStr, ok := strings.Cut(ref, ":"); ok {
		if id, err := strconv.Atoi(strings.TrimSpace(idStr)); err == nil {
			kind := Kind(strings.ToLower(strings.TrimSpace(k)))
			if !slices.Contains(kinds, kind) {
				return Entity{}, fmt.Errorf("%q: a %s is not accepted here (expected %s)", ref, kind, kindList(kinds))
			}
			return s.byID(kind, id)
		}
	}
	if id, err := strconv.Atoi(ref); err == nil && len(kinds) > 0 {
		return s.byID(kinds[0], id)
	}

	ms := s.search(ref, kinds, filter, 8)
	if len(ms) == 0 {
		return Entity{}, fmt.Errorf("nothing found matching %q among %s; try uex_search", ref, kindList(kinds))
	}
	top := ms[0]
	if len(ms) == 1 {
		return top.Entity, nil
	}
	second := ms[1]
	switch {
	case top.Score >= exactAlias && (second.Score < top.Score || second.Kind != top.Kind):
		return top.Entity, nil
	case top.Score < exactAlias && top.Score-second.Score >= 15:
		return top.Entity, nil
	}
	return Entity{}, &AmbiguousError{Query: ref, Candidates: ms}
}

func (s *snapshot) byID(kind Kind, id int) (Entity, error) {
	i, ok := s.byRef[fmt.Sprintf("%s:%d", kind, id)]
	if !ok {
		return Entity{}, fmt.Errorf("no %s with id %d", kind, id)
	}
	return s.entities[i], nil
}

// TerminalsAt returns the available terminals located at e (which may be a
// terminal itself), restricted to the given types if any.
func (ix *Index) TerminalsAt(ctx context.Context, e Entity, types ...string) ([]uex.Terminal, error) {
	s, err := ix.get(ctx)
	if err != nil {
		return nil, err
	}
	var out []uex.Terminal
	for _, t := range s.terminals {
		if len(types) > 0 && !slices.Contains(types, t.Type) {
			continue
		}
		var at int
		switch e.Kind {
		case KindTerminal:
			at = t.ID
		case KindStarSystem:
			at = t.IDStarSystem
		case KindPlanet:
			at = t.IDPlanet
		case KindMoon:
			at = t.IDMoon
		case KindSpaceStation:
			at = t.IDSpaceStation
		case KindCity:
			at = t.IDCity
		case KindOutpost:
			at = t.IDOutpost
		default:
			continue
		}
		if at == e.ID {
			out = append(out, t)
		}
	}
	return out, nil
}

// Terminal returns an available terminal by ID.
func (ix *Index) Terminal(ctx context.Context, id int) (uex.Terminal, bool, error) {
	s, err := ix.get(ctx)
	if err != nil {
		return uex.Terminal{}, false, err
	}
	t, ok := s.termByID[id]
	return t, ok, nil
}

// Terminals returns all available terminals.
func (ix *Index) Terminals(ctx context.Context) ([]uex.Terminal, error) {
	s, err := ix.get(ctx)
	if err != nil {
		return nil, err
	}
	return s.terminals, nil
}

// ByID returns the entity of the given kind and ID.
func (ix *Index) ByID(ctx context.Context, kind Kind, id int) (Entity, error) {
	s, err := ix.get(ctx)
	if err != nil {
		return Entity{}, err
	}
	return s.byID(kind, id)
}

// PlaceKinds are the kinds Children can return.
var PlaceKinds = []Kind{KindStarSystem, KindPlanet, KindMoon, KindSpaceStation, KindCity, KindOutpost}

// Children lists the places inside parent (a star system, planet or moon),
// restricted to kinds if any. A nil parent lists star systems.
func (ix *Index) Children(ctx context.Context, parent *Entity, kinds []Kind) ([]Entity, error) {
	s, err := ix.get(ctx)
	if err != nil {
		return nil, err
	}
	var out []Entity
	for _, e := range s.entities {
		if !slices.Contains(PlaceKinds, e.Kind) || (len(kinds) > 0 && !slices.Contains(kinds, e.Kind)) {
			continue
		}
		var in bool
		switch {
		case parent == nil:
			in = e.Kind == KindStarSystem
		case e.Kind == parent.Kind:
			in = false
		case parent.Kind == KindStarSystem:
			in = e.SystemID == parent.ID
		case parent.Kind == KindPlanet:
			in = e.PlanetID == parent.ID
		case parent.Kind == KindMoon:
			in = e.MoonID == parent.ID
		}
		if in {
			out = append(out, e)
		}
	}
	return out, nil
}

// Counts reports how many entities of each kind are indexed.
func (ix *Index) Counts(ctx context.Context) (map[Kind]int, error) {
	s, err := ix.get(ctx)
	if err != nil {
		return nil, err
	}
	out := map[Kind]int{}
	for _, e := range s.entities {
		out[e.Kind]++
	}
	return out, nil
}

// TerminalPlace describes where a terminal is, e.g. "Stanton > ArcCorp > Area 18".
func TerminalPlace(t uex.Terminal) string {
	return joinNonEmpty(t.StarSystemName, t.PlanetName, t.MoonName,
		firstNonEmpty(t.SpaceStationName, t.CityName, t.OutpostName))
}

func normalize(s string) string {
	var b strings.Builder
	space := true
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			space = false
		} else if !space {
			b.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(b.String())
}

func joinNonEmpty(parts ...string) string {
	var out []string
	for _, p := range parts {
		if p != "" && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return strings.Join(out, " > ")
}

func firstNonEmpty(parts ...string) string {
	for _, p := range parts {
		if p != "" {
			return p
		}
	}
	return ""
}

func kindList(kinds []Kind) string {
	ss := make([]string, len(kinds))
	for i, k := range kinds {
		ss[i] = string(k)
	}
	return strings.Join(ss, ", ")
}
