package tools

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/xenoweaver/sc-mcp/internal/scwiki"
	"github.com/xenoweaver/sc-mcp/internal/uex"
)

// Blueprint data comes from the Star Citizen Wiki API; prices come from UEX.
// The two share item UUIDs, and commodities are matched by name.

// ---- sc_blueprints ----

type BlueprintsInput struct {
	Query       string `json:"query,omitempty" jsonschema:"words from the crafted item's name, e.g. 'omnisky' or 'venture helmet'"`
	Ingredient  string `json:"ingredient,omitempty" jsonschema:"only blueprints that use this material, e.g. 'Hadanite' or 'Agricium'"`
	Type        string `json:"type,omitempty" jsonschema:"only this kind of crafted item, matched against its type, e.g. 'weapon', 'armor', 'cooler'"`
	DefaultOnly bool   `json:"default_only,omitempty" jsonschema:"only blueprints every player has without unlocking"`
	Limit       int    `json:"limit,omitempty" jsonschema:"maximum blueprints (default 20, max 100)"`
}

type BlueprintSummary struct {
	Name              string `json:"name" jsonschema:"the crafted item"`
	ID                string `json:"id" jsonschema:"blueprint UUID, accepted by sc_blueprint_details"`
	Type              string `json:"type,omitempty"`
	Ingredients       string `json:"ingredients" jsonschema:"materials and quantities"`
	CraftTime         string `json:"craft_time,omitempty"`
	Default           bool   `json:"available_by_default"`
	UnlockingMissions int    `json:"unlocking_missions" jsonschema:"number of missions that can award this blueprint"`
}

type BlueprintsOutput struct {
	Blueprints []BlueprintSummary `json:"blueprints"`
	Total      int                `json:"total" jsonschema:"blueprints matched before applying limit"`
	Source     string             `json:"source"`
}

const blueprintSource = "Star Citizen Wiki API (api.star-citizen.wiki)"

func (d *Deps) blueprints(ctx context.Context, _ *mcp.CallToolRequest, in BlueprintsInput) (*mcp.CallToolResult, BlueprintsOutput, error) {
	out := BlueprintsOutput{Blueprints: []BlueprintSummary{}, Source: blueprintSource}
	words := strings.Fields(strings.ToLower(in.Query))
	ingredient := strings.ToLower(strings.TrimSpace(in.Ingredient))
	typ := strings.ToLower(strings.TrimSpace(in.Type))
	if len(words) == 0 && ingredient == "" && typ == "" && !in.DefaultOnly {
		return nil, out, fmt.Errorf("give a query, an ingredient, a type, or default_only")
	}
	all, err := d.Wiki.Blueprints(ctx)
	if err != nil {
		return nil, out, err
	}
	var matched []scwiki.Blueprint
	for _, b := range all {
		if in.DefaultOnly && !b.IsAvailableByDefault {
			continue
		}
		if !containsAll(strings.ToLower(b.OutputName), words) {
			continue
		}
		if typ != "" && !strings.Contains(strings.ToLower(b.Output.TypeLabel+" "+b.Output.SubType), typ) {
			continue
		}
		if ingredient != "" && !usesIngredient(b, ingredient) {
			continue
		}
		matched = append(matched, b)
	}
	sort.SliceStable(matched, func(i, j int) bool { return matched[i].OutputName < matched[j].OutputName })
	out.Total = len(matched)
	if limit := clampLimit(in.Limit, 20, 100); len(matched) > limit {
		matched = matched[:limit]
	}
	for _, b := range matched {
		parts := make([]string, len(b.Ingredients))
		for i, ing := range b.Ingredients {
			qty, unit := ingredientQty(ing)
			parts[i] = strings.TrimSpace(fmt.Sprintf("%g %s", qty, unit)) + " " + ing.Name
		}
		out.Blueprints = append(out.Blueprints, BlueprintSummary{
			Name: b.OutputName, ID: b.UUID, Type: b.Output.TypeLabel, Ingredients: strings.Join(parts, ", "),
			CraftTime: b.CraftTimeLabel, Default: b.IsAvailableByDefault, UnlockingMissions: b.UnlockingMissionsCount,
		})
	}
	return nil, out, nil
}

func containsAll(s string, words []string) bool {
	for _, w := range words {
		if !strings.Contains(s, w) {
			return false
		}
	}
	return true
}

func usesIngredient(b scwiki.Blueprint, name string) bool {
	for _, ing := range b.Ingredients {
		if strings.Contains(strings.ToLower(ing.Name), name) {
			return true
		}
	}
	return false
}

// ingredientQty returns an ingredient's quantity and unit ("SCU" for
// resources, "" for counted items).
func ingredientQty(ing scwiki.Ingredient) (float64, string) {
	if ing.Kind == "resource" || (ing.Quantity == 0 && ing.QuantitySCU > 0) {
		return ing.QuantitySCU, "SCU"
	}
	return ing.Quantity, ""
}

// ---- sc_blueprint_details ----

type BlueprintDetailsInput struct {
	Blueprint string `json:"blueprint" jsonschema:"crafted item name (or enough words to identify it) or a blueprint UUID from sc_blueprints"`
}

type IngredientOut struct {
	Name       string  `json:"name"`
	Quantity   float64 `json:"quantity"`
	Unit       string  `json:"unit,omitempty" jsonschema:"SCU for bulk resources; absent for counted items"`
	Slot       string  `json:"slot,omitempty" jsonschema:"the part of the item this material goes into"`
	UnitPrice  float64 `json:"unit_price,omitempty" jsonschema:"estimated aUEC per SCU or per item, from UEX"`
	Cost       float64 `json:"cost,omitempty" jsonschema:"estimated aUEC for the required quantity"`
	PriceBasis string  `json:"price_basis,omitempty" jsonschema:"what the estimate is based on"`
}

type QualityEffect struct {
	Slot         string  `json:"slot"`
	Stat         string  `json:"stat"`
	AtMinQuality float64 `json:"at_min_quality" jsonschema:"stat multiplier with the lowest quality material"`
	AtMaxQuality float64 `json:"at_max_quality" jsonschema:"stat multiplier with the highest quality material"`
}

type UnlockMission struct {
	Title            string   `json:"title"`
	Type             string   `json:"type,omitempty" jsonschema:"mission type, e.g. Mercenary"`
	Giver            string   `json:"giver,omitempty" jsonschema:"who offers the mission"`
	Legality         string   `json:"legality,omitempty" jsonschema:"Legal or Illegal"`
	RequiredStanding string   `json:"required_standing,omitempty" jsonschema:"minimum reputation rank needed to be offered the mission"`
	Systems          []string `json:"systems,omitempty" jsonschema:"star systems the mission is offered in"`
	Locations        []string `json:"locations,omitempty" jsonschema:"places the mission is available around"`
	Site             string   `json:"site,omitempty" jsonschema:"where the objective takes place, as named in the mission text"`
	Enemies          string   `json:"enemies,omitempty" jsonschema:"expected number of hostiles"`
	Shareable        bool     `json:"shareable,omitempty" jsonschema:"whether the mission can be shared with a party"`
	EstimatedMinutes float64  `json:"estimated_minutes,omitempty"`
	Rewards          []string `json:"rewards,omitempty" jsonschema:"other rewards besides blueprints"`
	Chance           float64  `json:"chance" jsonschema:"probability, 0 to 1, that the mission awards from the blueprint pool containing this blueprint"`
	PoolSize         int      `json:"blueprint_pool_size,omitempty" jsonschema:"number of blueprints in that pool; the data does not say whether the mission awards all of them or picks one"`
	URL              string   `json:"url,omitempty"`
}

// maxMissionLookups bounds the extra requests one blueprint lookup makes.
const maxMissionLookups = 8

type BlueprintDetailsOutput struct {
	Name              string          `json:"name" jsonschema:"the crafted item"`
	ID                string          `json:"id"`
	Type              string          `json:"type,omitempty"`
	Grade             string          `json:"grade,omitempty"`
	CraftTime         string          `json:"craft_time,omitempty"`
	Default           bool            `json:"available_by_default"`
	Ingredients       []IngredientOut `json:"ingredients"`
	MaterialCost      float64         `json:"material_cost,omitempty" jsonschema:"sum of the ingredient costs that could be estimated, aUEC"`
	Unpriced          []string        `json:"unpriced_ingredients,omitempty" jsonschema:"ingredients with no UEX price; material_cost excludes them"`
	ShopPrice         float64         `json:"shop_price,omitempty" jsonschema:"cheapest in-game shop price of the finished item, aUEC, if it is sold"`
	ShopTerminal      string          `json:"shop_terminal,omitempty"`
	QualityEffects    []QualityEffect `json:"quality_effects,omitempty" jsonschema:"how material quality in each slot changes the item's stats"`
	UnlockingMissions []UnlockMission `json:"unlocking_missions,omitempty"`
	MissionsNote      string          `json:"missions_note,omitempty"`
	DismantleReturns  []string        `json:"dismantle_returns,omitempty" jsonschema:"materials recovered by dismantling the item"`
	GameVersion       string          `json:"game_version,omitempty"`
	URL               string          `json:"url,omitempty"`
	Source            string          `json:"source"`
}

func (d *Deps) blueprintDetails(ctx context.Context, _ *mcp.CallToolRequest, in BlueprintDetailsInput) (*mcp.CallToolResult, BlueprintDetailsOutput, error) {
	out := BlueprintDetailsOutput{Ingredients: []IngredientOut{}, Source: blueprintSource + "; prices from UEX"}
	uuid, err := d.findBlueprint(ctx, in.Blueprint)
	if err != nil {
		return nil, out, err
	}
	b, err := d.Wiki.Blueprint(ctx, uuid)
	if err != nil {
		return nil, out, err
	}
	out.Name, out.ID, out.Type = b.OutputName, b.UUID, b.Output.TypeLabel
	out.CraftTime, out.Default = b.CraftTimeLabel, b.IsAvailableByDefault
	out.GameVersion, out.URL = b.GameVersion, b.WebURL
	if b.Output.Grade != nil {
		out.Grade = fmt.Sprint(b.Output.Grade)
	}

	// Slots and their quality effects.
	slotOf := map[string]string{}
	for _, g := range b.RequirementGroups {
		for _, m := range g.Modifiers {
			out.QualityEffects = append(out.QualityEffects, QualityEffect{
				Slot: g.Name, Stat: m.Label, AtMinQuality: m.Range.AtMinQuality, AtMaxQuality: m.Range.AtMaxQuality})
		}
		var walk func(children []scwiki.RequirementGroup)
		walk = func(children []scwiki.RequirementGroup) {
			for _, c := range children {
				if c.Kind != "group" && c.Name != "" {
					slotOf[c.Name] = g.Name
				}
				walk(c.Children)
			}
		}
		walk(g.Children)
	}

	// Prices are a best effort: without them the blueprint is still useful.
	prices := d.loadPriceBook(ctx)
	for _, ing := range b.Ingredients {
		qty, unit := ingredientQty(ing)
		io := IngredientOut{Name: ing.Name, Quantity: qty, Unit: unit, Slot: slotOf[ing.Name]}
		if p, basis := prices.ingredient(ing); p > 0 {
			io.UnitPrice, io.PriceBasis = p, basis
			io.Cost = math.Round(p * qty)
			out.MaterialCost += io.Cost
		} else {
			out.Unpriced = append(out.Unpriced, ing.Name)
		}
		out.Ingredients = append(out.Ingredients, io)
	}
	if offer, ok := prices.shop[b.OutputItemUUID]; ok {
		out.ShopPrice, out.ShopTerminal = offer.PriceBuy, offer.TerminalName
	}

	for i, m := range b.UnlockingMissions {
		um := UnlockMission{Title: m.Title, Type: m.RewardScope, Chance: m.Chance, URL: m.WebURL}
		if id := m.UUID(); id != "" && i < maxMissionLookups {
			// Mission details are a best effort; the title alone is still useful.
			if md, err := d.Wiki.Mission(ctx, id); err == nil {
				fillMission(&um, md, b)
			}
		}
		out.UnlockingMissions = append(out.UnlockingMissions, um)
	}
	if n := len(b.UnlockingMissions); n > maxMissionLookups {
		out.MissionsNote = fmt.Sprintf("Giver and location are shown for the first %d of %d missions.", maxMissionLookups, n)
	}
	for _, r := range b.DismantleReturns {
		qty, unit := ingredientQty(r)
		if qty == 0 {
			qty, unit = r.QuantitySCU, "SCU"
		}
		out.DismantleReturns = append(out.DismantleReturns, strings.TrimSpace(fmt.Sprintf("%g %s", qty, unit))+" "+r.Name)
	}
	return nil, out, nil
}

// fillMission adds the giver, requirements and location of a mission.
func fillMission(um *UnlockMission, md *scwiki.MissionDetail, b *scwiki.BlueprintDetail) {
	um.Giver, um.Legality, um.Shareable = md.Giver, md.LegalityLabel, md.Shareable
	if md.MissionType != "" {
		um.Type = md.MissionType
	}
	if um.Giver == "" && md.Faction != nil {
		um.Giver = md.Faction.Name
	}
	um.Systems, um.EstimatedMinutes = md.StarSystems, md.TimeToComplete
	if s := md.MinStanding; s != nil && s.Name != "" {
		um.RequiredStanding = s.Name
		if md.Prerequisite != nil && md.Prerequisite.Faction != "" {
			um.RequiredStanding += " with " + md.Prerequisite.Faction
		}
		um.RequiredStanding += fmt.Sprintf(" (%g reputation)", s.MinReputation)
	}
	seen := map[string]bool{}
	for _, l := range md.MergedLocations["Availability"] {
		label := l.Name
		if l.Type != "" {
			label += " (" + l.Type + ")"
		}
		if l.Name == "" || seen[label] {
			continue
		}
		seen[label] = true
		if len(um.Locations) == 8 {
			um.Locations = append(um.Locations, fmt.Sprintf("and %d more", len(md.MergedLocations["Availability"])-8))
			break
		}
		um.Locations = append(um.Locations, label)
	}
	um.Site = strings.Join(md.Tokens["Location"], ", ")
	switch {
	case md.EnemyCountMax > md.EnemyCountMin:
		um.Enemies = fmt.Sprintf("%g-%g", md.EnemyCountMin, md.EnemyCountMax)
	case md.EnemyCountMax > 0:
		um.Enemies = fmt.Sprintf("%g", md.EnemyCountMax)
	}
	switch {
	case md.RewardMin > 0 && md.RewardMax > md.RewardMin:
		um.Rewards = append(um.Rewards, strings.TrimSpace(fmt.Sprintf("%g-%g %s", md.RewardMin, md.RewardMax, md.RewardCurrency)))
	case md.RewardMax > 0:
		um.Rewards = append(um.Rewards, strings.TrimSpace(fmt.Sprintf("%g %s", md.RewardMax, md.RewardCurrency)))
	}
	for _, r := range md.RewardItems {
		um.Rewards = append(um.Rewards, fmt.Sprintf("%g %s", r.Amount, r.Name))
	}
	for _, pool := range md.Blueprints {
		for _, it := range pool.Items {
			if (it.UUID != "" && it.UUID == b.OutputItemUUID) || strings.EqualFold(it.Name, b.OutputName) {
				um.PoolSize, um.Chance = len(pool.Items), pool.DropChance
			}
		}
	}
	if md.WebURL != "" {
		um.URL = md.WebURL
	}
}

// findBlueprint resolves a name or UUID to one blueprint UUID.
func (d *Deps) findBlueprint(ctx context.Context, ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", fmt.Errorf("blueprint is required")
	}
	all, err := d.Wiki.Blueprints(ctx)
	if err != nil {
		return "", err
	}
	q := strings.ToLower(ref)
	words := strings.Fields(q)
	var exact, partial []scwiki.Blueprint
	for _, b := range all {
		name := strings.ToLower(b.OutputName)
		switch {
		case strings.EqualFold(b.UUID, ref):
			return b.UUID, nil
		case name == q:
			exact = append(exact, b)
		case containsAll(name, words):
			partial = append(partial, b)
		}
	}
	candidates := exact
	if len(candidates) == 0 {
		candidates = partial
	}
	switch len(candidates) {
	case 0:
		return "", fmt.Errorf("no blueprint found matching %q; try sc_blueprints", ref)
	case 1:
		return candidates[0].UUID, nil
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "%q matches %d blueprints; pass one of these IDs instead:", ref, len(candidates))
	for i, b := range candidates {
		if i == 8 {
			fmt.Fprintf(&sb, "\n  ... and %d more", len(candidates)-i)
			break
		}
		fmt.Fprintf(&sb, "\n  %s  %s", b.UUID, b.OutputName)
	}
	return "", fmt.Errorf("%s", sb.String())
}

// priceBook holds the UEX prices used to cost blueprints.
type priceBook struct {
	commodities map[string]uex.Commodity     // by lower-case name
	shop        map[string]uex.TerminalPrice // cheapest shop offer by item UUID
}

func (d *Deps) loadPriceBook(ctx context.Context) priceBook {
	pb := priceBook{commodities: map[string]uex.Commodity{}, shop: map[string]uex.TerminalPrice{}}
	if cs, err := uex.List[uex.Commodity](ctx, d.Client, "commodities", nil, uex.TTLReference); err == nil {
		for _, c := range cs {
			pb.commodities[strings.ToLower(c.Name)] = c
		}
	}
	if rows, err := uex.List[uex.TerminalPrice](ctx, d.Client, "items_prices_all", nil, uex.TTLItems); err == nil {
		for _, r := range rows {
			if r.ItemUUID == "" || r.PriceBuy <= 0 {
				continue
			}
			if cur, ok := pb.shop[r.ItemUUID]; !ok || r.PriceBuy < cur.PriceBuy {
				pb.shop[r.ItemUUID] = r
			}
		}
	}
	return pb
}

// ingredient estimates the unit price of an ingredient: per SCU for
// resources, per item otherwise. It returns 0 when UEX has no usable price.
func (pb priceBook) ingredient(ing scwiki.Ingredient) (float64, string) {
	if _, unit := ingredientQty(ing); unit == "SCU" {
		c, ok := pb.commodities[strings.ToLower(ing.Name)]
		switch {
		case ok && c.PriceBuy > 0:
			return c.PriceBuy, "UEX average buy price per SCU"
		case ok && c.PriceSell > 0:
			return c.PriceSell, "UEX average sell price per SCU (not sold at terminals; must be mined or salvaged)"
		}
		return 0, ""
	}
	if offer, ok := pb.shop[ing.ItemUUID]; ok && ing.ItemUUID != "" {
		return offer.PriceBuy, "cheapest shop price, at " + offer.TerminalName
	}
	return 0, ""
}
