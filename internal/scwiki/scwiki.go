// Package scwiki is a small read-only client for the blueprint, mission,
// vehicle and item endpoints of the Star Citizen Wiki API
// (api.star-citizen.wiki).
package scwiki

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DefaultBaseURL is the public API root.
const DefaultBaseURL = "https://api.star-citizen.wiki/api"

const (
	// cacheTTL matches the max-age the API sends on blueprint responses.
	cacheTTL = 12 * time.Hour
	// pageSize is the documented maximum page size.
	pageSize = 200
	// minInterval spaces requests out; the API documents a limit only for
	// search (60 per minute), which this stays well under.
	minInterval = 250 * time.Millisecond
	maxBody     = 32 << 20
	maxDetails  = 256
)

// Ingredient is one input of a blueprint.
type Ingredient struct {
	Name        string  `json:"name"`
	Kind        string  `json:"kind"` // "resource" (measured in SCU) or "item" (counted)
	ItemUUID    string  `json:"item_uuid"`
	QuantitySCU float64 `json:"quantity_scu"`
	Quantity    float64 `json:"quantity"`
}

// Output describes the crafted item.
type Output struct {
	UUID      string `json:"uuid"`
	Name      string `json:"name"`
	TypeLabel string `json:"type_label"`
	SubType   string `json:"sub_type"`
	Grade     any    `json:"grade"`
}

// Blueprint is a row of the blueprint list.
type Blueprint struct {
	UUID                   string       `json:"uuid"`
	OutputItemUUID         string       `json:"output_item_uuid"`
	OutputName             string       `json:"output_name"`
	CraftTimeSeconds       float64      `json:"craft_time_seconds"`
	CraftTimeLabel         string       `json:"craft_time_label"`
	IsAvailableByDefault   bool         `json:"is_available_by_default"`
	GameVersion            string       `json:"game_version"`
	UnlockingMissionsCount int          `json:"unlocking_missions_count"`
	Ingredients            []Ingredient `json:"ingredients"`
	Output                 Output       `json:"output"`
	WebURL                 string       `json:"web_url"`
}

// Modifier is the effect of an ingredient slot's material quality on a stat.
type Modifier struct {
	Label      string `json:"label"`
	BetterWhen string `json:"better_when"`
	Range      struct {
		AtMinQuality float64 `json:"at_min_quality"`
		AtMaxQuality float64 `json:"at_max_quality"`
	} `json:"modifier_range"`
}

// RequirementGroup is an ingredient slot, such as "Frame".
type RequirementGroup struct {
	Name      string             `json:"name"`
	Kind      string             `json:"kind"`
	Modifiers []Modifier         `json:"modifiers"`
	Children  []RequirementGroup `json:"children"`
}

// Mission is a mission that can award the blueprint, as listed on the
// blueprint itself.
type Mission struct {
	Title       string  `json:"title"`
	RewardScope string  `json:"reward_scope"`
	Chance      float64 `json:"chance"`
	WebURL      string  `json:"web_url"`
}

// UUID returns the mission's identifier, taken from the end of its URL.
func (m Mission) UUID() string {
	if i := strings.LastIndex(m.WebURL, "/"); i >= 0 {
		return m.WebURL[i+1:]
	}
	return ""
}

// Standing is a reputation rank.
type Standing struct {
	Name          string  `json:"name"`
	MinReputation float64 `json:"min_reputation"`
}

// Location is a place a mission is tied to.
type Location struct {
	Name   string `json:"name"`
	Type   string `json:"type"`
	System string `json:"system"`
}

// objectOf decodes a JSON object into a map, and treats anything else
// (null, or the empty array the API sends for an empty object) as empty.
type objectOf[T any] map[string]T

func (o *objectOf[T]) UnmarshalJSON(b []byte) error {
	*o = nil
	if len(b) == 0 || b[0] != '{' {
		return nil
	}
	var m map[string]T
	if err := json.Unmarshal(b, &m); err != nil {
		return err
	}
	*o = m
	return nil
}

// BlueprintPool is a set of blueprints a mission can award.
type BlueprintPool struct {
	DropChance float64 `json:"drop_chance"`
	Items      []struct {
		Name string `json:"name"`
		UUID string `json:"uuid"`
	} `json:"items"`
}

// MissionDetail is the full record of one mission.
type MissionDetail struct {
	Title       string `json:"title"`
	MissionType string `json:"mission_type"`
	Giver       string `json:"mission_giver"`
	Faction     *struct {
		Name string `json:"name"`
	} `json:"faction"`
	LegalityLabel string    `json:"legality_label"`
	Shareable     bool      `json:"shareable"`
	StarSystems   []string  `json:"star_systems"`
	MinStanding   *Standing `json:"min_standing"`
	Prerequisite  *struct {
		Faction string `json:"faction"`
	} `json:"reputation_prerequisite"`
	EnemyCountMin  float64 `json:"enemy_count_min"`
	EnemyCountMax  float64 `json:"enemy_count_max"`
	TimeToComplete float64 `json:"time_to_complete_minutes"`
	RewardMin      float64 `json:"reward_min"`
	RewardMax      float64 `json:"reward_max"`
	RewardCurrency string  `json:"reward_currency"`
	RewardItems    []struct {
		Name   string  `json:"name"`
		Amount float64 `json:"amount"`
	} `json:"reward_items"`
	// MergedLocations is keyed by purpose, e.g. "Availability".
	MergedLocations objectOf[[]Location] `json:"merged_locations"`
	// Tokens holds the values substituted into the mission text, e.g. the
	// "Location" the objective takes place at.
	Tokens     objectOf[[]string] `json:"mission_tokens"`
	Blueprints []BlueprintPool    `json:"blueprints"`
	WebURL     string             `json:"web_url"`
}

// BlueprintDetail is the full record of one blueprint.
type BlueprintDetail struct {
	Blueprint
	DismantleReturns []Ingredient `json:"dismantle_returns"`
	Dismantle        struct {
		TimeSeconds float64 `json:"time_seconds"`
		Efficiency  float64 `json:"efficiency"`
	} `json:"dismantle"`
	RequirementGroups []RequirementGroup `json:"requirement_groups"`
	UnlockingMissions []Mission          `json:"unlocking_missions"`
}

// MissionSummary is a row of the mission list.
type MissionSummary struct {
	UUID           string    `json:"uuid"`
	Title          string    `json:"title"`
	Giver          string    `json:"mission_giver"`
	LegalityLabel  string    `json:"legality_label"`
	RewardScope    string    `json:"reward_scope"`
	Shareable      bool      `json:"shareable"`
	StarSystems    []string  `json:"star_systems"`
	MinStanding    *Standing `json:"min_standing"`
	EnemyCountMin  float64   `json:"enemy_count_min"`
	EnemyCountMax  float64   `json:"enemy_count_max"`
	TimeToComplete float64   `json:"time_to_complete_minutes"`
	RewardMin      float64   `json:"reward_min"`
	RewardMax      float64   `json:"reward_max"`
	RewardCurrency string    `json:"reward_currency"`
	Blueprints     []struct {
		Name string `json:"name"`
	} `json:"blueprints"`
	WebURL string `json:"web_url"`
}

// MissionFacets lists the values the mission list can be filtered by.
type MissionFacets struct {
	Givers     []string
	Blueprints []string
	Systems    []string
}

// maxMissionPages bounds one mission query (200 missions per page).
const maxMissionPages = 15

// Client fetches and caches blueprints. It is safe for concurrent use.
type Client struct {
	baseURL string
	ua      string
	http    *http.Client

	reqMu sync.Mutex // serialises and paces requests
	last  time.Time

	mu       sync.Mutex
	all      []Blueprint
	loaded   time.Time
	details  map[string]detailEntry
	missions map[string]missionEntry
	lists    map[string]listEntry
	facets   *MissionFacets
	facetsAt time.Time
	vehicles map[string]vehicleEntry
	items    map[string]itemsEntry
	names    map[string]namesEntry
}

type listEntry struct {
	rows    []MissionSummary
	fetched time.Time
}

type missionEntry struct {
	m       *MissionDetail
	fetched time.Time
}

type detailEntry struct {
	d       *BlueprintDetail
	fetched time.Time
}

// New returns a Client. Empty arguments select defaults.
func New(baseURL, userAgent string, hc *http.Client) *Client {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	if userAgent == "" {
		userAgent = "uex-mcp"
	}
	if hc == nil {
		hc = &http.Client{Timeout: 60 * time.Second}
	}
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), ua: userAgent, http: hc,
		details: map[string]detailEntry{}, missions: map[string]missionEntry{}, lists: map[string]listEntry{}}
}

// Blueprints returns every blueprint, loading all pages on first use and
// again when the cache expires.
func (c *Client) Blueprints(ctx context.Context) ([]Blueprint, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.all != nil && time.Since(c.loaded) < cacheTTL {
		return c.all, nil
	}
	var all []Blueprint
	for page := 1; ; page++ {
		q := url.Values{"page[size]": {strconv.Itoa(pageSize)}, "page[number]": {strconv.Itoa(page)}}
		var resp struct {
			Data []Blueprint `json:"data"`
			Meta struct {
				LastPage int `json:"last_page"`
			} `json:"meta"`
		}
		if err := c.get(ctx, "blueprints", q, &resp); err != nil {
			if c.all != nil {
				return c.all, nil // serve stale data rather than fail
			}
			return nil, err
		}
		all = append(all, resp.Data...)
		if len(resp.Data) == 0 || page >= resp.Meta.LastPage || page >= 100 {
			break
		}
	}
	c.all, c.loaded = all, time.Now()
	return all, nil
}

// Blueprint returns the full record for a blueprint UUID.
func (c *Client) Blueprint(ctx context.Context, uuid string) (*BlueprintDetail, error) {
	c.mu.Lock()
	e, ok := c.details[uuid]
	c.mu.Unlock()
	if ok && time.Since(e.fetched) < cacheTTL {
		return e.d, nil
	}
	var resp struct {
		Data BlueprintDetail `json:"data"`
	}
	if err := c.get(ctx, "blueprints/"+url.PathEscape(uuid), nil, &resp); err != nil {
		return nil, err
	}
	c.mu.Lock()
	if len(c.details) >= maxDetails {
		clear(c.details)
	}
	c.details[uuid] = detailEntry{d: &resp.Data, fetched: time.Now()}
	c.mu.Unlock()
	return &resp.Data, nil
}

// Mission returns the full record for a mission UUID.
func (c *Client) Mission(ctx context.Context, uuid string) (*MissionDetail, error) {
	c.mu.Lock()
	e, ok := c.missions[uuid]
	c.mu.Unlock()
	if ok && time.Since(e.fetched) < cacheTTL {
		return e.m, nil
	}
	var resp struct {
		Data MissionDetail `json:"data"`
	}
	if err := c.get(ctx, "missions/"+url.PathEscape(uuid), nil, &resp); err != nil {
		return nil, err
	}
	c.mu.Lock()
	if len(c.missions) >= maxDetails {
		clear(c.missions)
	}
	c.missions[uuid] = missionEntry{m: &resp.Data, fetched: time.Now()}
	c.mu.Unlock()
	return &resp.Data, nil
}

// Missions returns every mission matching the given API filters, e.g.
// {"filter[mission_giver]": {"Headhunters"}}. Results are cached per query.
func (c *Client) Missions(ctx context.Context, filters url.Values) ([]MissionSummary, error) {
	key := filters.Encode()
	c.mu.Lock()
	e, ok := c.lists[key]
	c.mu.Unlock()
	if ok && time.Since(e.fetched) < cacheTTL {
		return e.rows, nil
	}
	var all []MissionSummary
	for page := 1; ; page++ {
		q := url.Values{"page[size]": {strconv.Itoa(pageSize)}, "page[number]": {strconv.Itoa(page)}}
		for k, v := range filters {
			q[k] = v
		}
		var resp struct {
			Data []MissionSummary `json:"data"`
			Meta struct {
				LastPage int `json:"last_page"`
			} `json:"meta"`
		}
		if err := c.get(ctx, "missions", q, &resp); err != nil {
			return nil, err
		}
		all = append(all, resp.Data...)
		if len(resp.Data) == 0 || page >= resp.Meta.LastPage || page >= maxMissionPages {
			break
		}
	}
	c.mu.Lock()
	if len(c.lists) >= 32 {
		clear(c.lists)
	}
	c.lists[key] = listEntry{rows: all, fetched: time.Now()}
	c.mu.Unlock()
	return all, nil
}

// MissionFacets returns the known mission givers, awardable blueprint names
// and star systems.
func (c *Client) MissionFacets(ctx context.Context) (*MissionFacets, error) {
	c.mu.Lock()
	f, at := c.facets, c.facetsAt
	c.mu.Unlock()
	if f != nil && time.Since(at) < cacheTTL {
		return f, nil
	}
	type facet []struct {
		Value any `json:"value"`
	}
	var resp struct {
		Filters struct {
			Givers     facet `json:"mission_giver"`
			Blueprints facet `json:"blueprint_name"`
			Systems    facet `json:"star_system"`
		} `json:"filters"`
	}
	if err := c.get(ctx, "missions/filters", nil, &resp); err != nil {
		return nil, err
	}
	values := func(fc facet) []string {
		var out []string
		for _, x := range fc {
			if s, ok := x.Value.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	f = &MissionFacets{Givers: values(resp.Filters.Givers), Blueprints: values(resp.Filters.Blueprints),
		Systems: values(resp.Filters.Systems)}
	c.mu.Lock()
	c.facets, c.facetsAt = f, time.Now()
	c.mu.Unlock()
	return f, nil
}

func (c *Client) get(ctx context.Context, path string, q url.Values, out any) error {
	c.reqMu.Lock()
	defer c.reqMu.Unlock()
	if wait := minInterval - time.Since(c.last); wait > 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
	c.last = time.Now()

	u := c.baseURL + "/" + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.ua)
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("Star Citizen Wiki API %s: %w", path, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return fmt.Errorf("Star Citizen Wiki API %s: reading response: %w", path, err)
	}
	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		return fmt.Errorf("Star Citizen Wiki API rate limit reached; try again in a minute")
	case resp.StatusCode == http.StatusNotFound:
		return fmt.Errorf("Star Citizen Wiki API %s: %w", path, ErrNotFound)
	case resp.StatusCode != http.StatusOK:
		return fmt.Errorf("Star Citizen Wiki API %s: HTTP %d", path, resp.StatusCode)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("Star Citizen Wiki API %s: decoding response: %w", path, err)
	}
	return nil
}
