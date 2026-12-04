package tools

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/xenoweaver/sc-mcp/internal/refdata"
)

type SearchInput struct {
	Query string   `json:"query" jsonschema:"name, code or partial name to look for"`
	Kinds []string `json:"kinds,omitempty" jsonschema:"restrict to these kinds: commodity, terminal, star_system, planet, moon, space_station, city, outpost, vehicle"`
	Limit int      `json:"limit,omitempty" jsonschema:"maximum results (default 10, max 50)"`
}

type SearchResult struct {
	Ref     string `json:"ref" jsonschema:"kind:id reference accepted by the other tools"`
	Kind    string `json:"kind"`
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Code    string `json:"code,omitempty"`
	Context string `json:"context,omitempty" jsonschema:"where the entity is, or what it is"`
	Score   int    `json:"score" jsonschema:"match quality; 100 is an exact match"`
}

type SearchOutput struct {
	Results []SearchResult `json:"results"`
}

func (d *Deps) search(ctx context.Context, _ *mcp.CallToolRequest, in SearchInput) (*mcp.CallToolResult, SearchOutput, error) {
	out := SearchOutput{Results: []SearchResult{}}
	if strings.TrimSpace(in.Query) == "" {
		return nil, out, fmt.Errorf("query is required")
	}
	var kinds []refdata.Kind
	for _, k := range in.Kinds {
		kind := refdata.Kind(strings.ToLower(strings.TrimSpace(k)))
		if !slices.Contains(refdata.AllKinds, kind) {
			return nil, out, fmt.Errorf("unknown kind %q", k)
		}
		kinds = append(kinds, kind)
	}
	ms, err := d.Ref.Search(ctx, in.Query, kinds, clampLimit(in.Limit, 10, 50))
	if err != nil {
		return nil, out, err
	}
	for _, m := range ms {
		out.Results = append(out.Results, SearchResult{
			Ref: m.Ref(), Kind: string(m.Kind), ID: m.ID, Name: m.Name, Code: m.Code,
			Context: m.Context, Score: m.Score,
		})
	}
	return nil, out, nil
}
