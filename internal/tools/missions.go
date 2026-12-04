package tools

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/xenoweaver/sc-mcp/internal/scwiki"
)

// maxBlueprintNameQueries is how many exact blueprint names are queried one
// by one before falling back to fetching every blueprint-awarding mission.
const maxBlueprintNameQueries = 6

type MissionsInput struct {
	Giver     string `json:"giver,omitempty" jsonschema:"who offers the mission, or part of the name, e.g. 'Foxwell' or 'Headhunters'"`
	Blueprint string `json:"blueprint,omitempty" jsonschema:"only missions awarding a crafting blueprint whose name contains these words, e.g. 'gatling' or 'Mantis GT-220'"`
	System    string `json:"system,omitempty" jsonschema:"star system the mission is offered in: Stanton, Pyro or Nyx"`
	Query     string `json:"query,omitempty" jsonschema:"text to search for in the mission title and description"`
	Legality  string `json:"legality,omitempty" jsonschema:"legal or illegal; both if omitted"`
	Limit     int    `json:"limit,omitempty" jsonschema:"maximum missions (default 20, max 100)"`
}

type MissionOut struct {
	Title            string   `json:"title"`
	ID               string   `json:"id"`
	Giver            string   `json:"giver,omitempty"`
	Kind             string   `json:"kind,omitempty" jsonschema:"reward category, e.g. Bounty Hunter or Mining"`
	Legality         string   `json:"legality,omitempty"`
	Systems          []string `json:"systems,omitempty"`
	RequiredStanding string   `json:"required_standing,omitempty" jsonschema:"minimum reputation rank needed to be offered the mission"`
	Enemies          string   `json:"enemies,omitempty"`
	EstimatedMinutes float64  `json:"estimated_minutes,omitempty"`
	Shareable        bool     `json:"shareable,omitempty"`
	Reward           string   `json:"reward,omitempty"`
	Blueprints       []string `json:"blueprints,omitempty" jsonschema:"blueprints in the mission's reward pools: those matching the blueprint filter if one was given, otherwise the first few"`
	BlueprintCount   int      `json:"blueprint_count,omitempty" jsonschema:"total blueprints across the mission's reward pools; a mission may award only some of them per run"`
	URL              string   `json:"url,omitempty"`
}

type MissionsOutput struct {
	Missions          []MissionOut `json:"missions"`
	Total             int          `json:"total" jsonschema:"missions matched before applying limit"`
	Givers            []string     `json:"givers,omitempty" jsonschema:"the mission givers the giver filter matched"`
	BlueprintsMatched []string     `json:"blueprints_matched,omitempty" jsonschema:"distinct blueprints matching the blueprint filter across all matched missions"`
	Note              string       `json:"note,omitempty"`
	Source            string       `json:"source"`
}

func (d *Deps) missions(ctx context.Context, _ *mcp.CallToolRequest, in MissionsInput) (*mcp.CallToolResult, MissionsOutput, error) {
	out := MissionsOutput{Missions: []MissionOut{}, Source: blueprintSource}
	fail := func(err error) (*mcp.CallToolResult, MissionsOutput, error) { return nil, out, err }

	giver := strings.ToLower(strings.TrimSpace(in.Giver))
	bpWords := strings.Fields(strings.ToLower(in.Blueprint))
	query := strings.TrimSpace(in.Query)
	if giver == "" && len(bpWords) == 0 && in.System == "" && query == "" {
		return fail(fmt.Errorf("give a giver, a blueprint, a system or a query"))
	}
	facets, err := d.Wiki.MissionFacets(ctx)
	if err != nil {
		return fail(err)
	}

	base := url.Values{}
	if giver != "" {
		for _, g := range facets.Givers {
			if strings.Contains(strings.ToLower(g), giver) {
				out.Givers = append(out.Givers, g)
			}
		}
		if len(out.Givers) == 0 {
			return fail(fmt.Errorf("no mission giver matches %q", in.Giver))
		}
		sort.Strings(out.Givers)
		base.Set("filter[mission_giver]", strings.Join(out.Givers, ","))
	}
	if in.System != "" {
		i := slices.IndexFunc(facets.Systems, func(s string) bool { return strings.EqualFold(s, strings.TrimSpace(in.System)) })
		if i < 0 {
			return fail(fmt.Errorf("unknown system %q (use %s)", in.System, strings.Join(facets.Systems, ", ")))
		}
		base.Set("filter[star_system]", facets.Systems[i])
	}
	switch strings.ToLower(strings.TrimSpace(in.Legality)) {
	case "":
	case "legal":
		base.Set("filter[illegal]", "false")
	case "illegal":
		base.Set("filter[illegal]", "true")
	default:
		return fail(fmt.Errorf("unknown legality %q (use legal or illegal)", in.Legality))
	}
	if query != "" {
		base.Set("filter[query]", query)
	}

	// The API matches blueprint names exactly and one at a time, so a keyword
	// is first expanded to the names that contain it.
	queries := []url.Values{base}
	exactBP := ""
	if len(bpWords) > 0 {
		var names []string
		for _, n := range facets.Blueprints {
			if containsAll(strings.ToLower(n), bpWords) {
				names = append(names, n)
			}
		}
		if len(names) == 0 {
			return fail(fmt.Errorf("no mission awards a blueprint matching %q", in.Blueprint))
		}
		// A blueprint named exactly as asked wins over longer names that
		// merely contain it ("Mirage" the shield, not the "Mirage" rifle).
		for _, n := range names {
			if strings.EqualFold(n, strings.TrimSpace(in.Blueprint)) {
				names, exactBP = []string{n}, n
				break
			}
		}
		with := func(k, v string) url.Values {
			q := url.Values{}
			for key, val := range base {
				q[key] = val
			}
			q.Set(k, v)
			return q
		}
		if len(names) <= maxBlueprintNameQueries {
			queries = queries[:0]
			for _, n := range names {
				queries = append(queries, with("filter[blueprint_name]", n))
			}
		} else {
			queries = []url.Values{with("filter[has_blueprints]", "true")}
		}
	}

	seen := map[string]bool{}
	matchedBP := map[string]bool{}
	var rows []scwiki.MissionSummary
	for _, q := range queries {
		rs, err := d.Wiki.Missions(ctx, q)
		if err != nil {
			return fail(err)
		}
		for _, r := range rs {
			if seen[r.UUID] {
				continue
			}
			seen[r.UUID] = true
			if len(bpWords) > 0 {
				hit := false
				for _, b := range r.Blueprints {
					if exactBP != "" && b.Name != exactBP {
						continue
					}
					if containsAll(strings.ToLower(b.Name), bpWords) {
						hit, matchedBP[b.Name] = true, true
					}
				}
				if !hit {
					continue
				}
			}
			rows = append(rows, r)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Title != rows[j].Title {
			return rows[i].Title < rows[j].Title
		}
		return strings.Join(rows[i].StarSystems, ",") < strings.Join(rows[j].StarSystems, ",")
	})
	for n := range matchedBP {
		out.BlueprintsMatched = append(out.BlueprintsMatched, n)
	}
	sort.Strings(out.BlueprintsMatched)

	out.Total = len(rows)
	if limit := clampLimit(in.Limit, 20, 100); len(rows) > limit {
		rows = rows[:limit]
	}
	for _, r := range rows {
		m := MissionOut{Title: r.Title, ID: r.UUID, Giver: r.Giver, Kind: r.RewardScope, Legality: r.LegalityLabel,
			Systems: r.StarSystems, EstimatedMinutes: r.TimeToComplete, Shareable: r.Shareable,
			BlueprintCount: len(r.Blueprints), URL: r.WebURL}
		if s := r.MinStanding; s != nil && s.Name != "" {
			m.RequiredStanding = fmt.Sprintf("%s (%g reputation)", s.Name, s.MinReputation)
		}
		switch {
		case r.EnemyCountMax > r.EnemyCountMin:
			m.Enemies = fmt.Sprintf("%g-%g", r.EnemyCountMin, r.EnemyCountMax)
		case r.EnemyCountMax > 0:
			m.Enemies = fmt.Sprintf("%g", r.EnemyCountMax)
		}
		switch {
		case r.RewardMin > 0 && r.RewardMax > r.RewardMin:
			m.Reward = strings.TrimSpace(fmt.Sprintf("%g-%g %s", r.RewardMin, r.RewardMax, r.RewardCurrency))
		case r.RewardMax > 0:
			m.Reward = strings.TrimSpace(fmt.Sprintf("%g %s", r.RewardMax, r.RewardCurrency))
		}
		for _, b := range r.Blueprints {
			if len(bpWords) > 0 {
				if (exactBP == "" || b.Name == exactBP) && containsAll(strings.ToLower(b.Name), bpWords) {
					m.Blueprints = append(m.Blueprints, b.Name)
				}
			} else if len(m.Blueprints) < 8 {
				m.Blueprints = append(m.Blueprints, b.Name)
			}
		}
		out.Missions = append(out.Missions, m)
	}
	if out.Total == 0 {
		out.Note = "No missions match these filters."
	}
	return nil, out, nil
}
