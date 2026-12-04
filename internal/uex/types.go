package uex

import (
	"bytes"
	"fmt"
	"strconv"
)

// These structs hold only the fields the server uses. The API returns JSON
// null for absent strings, which decodes to "".

type StarSystem struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Code        string `json:"code"`
	IsAvailable int    `json:"is_available"`
}

// Place covers planets, moons, space stations, cities and outposts, which
// share a common shape.
type Place struct {
	ID             int    `json:"id"`
	IDStarSystem   int    `json:"id_star_system"`
	IDPlanet       int    `json:"id_planet"`
	IDMoon         int    `json:"id_moon"`
	Name           string `json:"name"`
	NameOrigin     string `json:"name_origin"`
	Nickname       string `json:"nickname"`
	Code           string `json:"code"`
	IsAvailable    int    `json:"is_available"`
	StarSystemName string `json:"star_system_name"`
	PlanetName     string `json:"planet_name"`
	MoonName       string `json:"moon_name"`
	PadTypes       string `json:"pad_types"`

	IsArmistice        int `json:"is_armistice"`
	HasTradeTerminal   int `json:"has_trade_terminal"`
	HasHabitation      int `json:"has_habitation"`
	HasRefinery        int `json:"has_refinery"`
	HasCargoCenter     int `json:"has_cargo_center"`
	HasClinic          int `json:"has_clinic"`
	HasRefuel          int `json:"has_refuel"`
	HasRepair          int `json:"has_repair"`
	HasLoadingDock     int `json:"has_loading_dock"`
	HasDockingPort     int `json:"has_docking_port"`
	HasFreightElevator int `json:"has_freight_elevator"`
}

// Features lists the facilities the place has.
func (p Place) Features() []string {
	f := features(
		p.HasTradeTerminal, "trade terminal", p.HasRefinery, "refinery", p.HasCargoCenter, "cargo center",
		p.HasClinic, "clinic", p.HasHabitation, "habitation", p.HasRefuel, "refuel", p.HasRepair, "repair",
		p.HasLoadingDock, "loading dock", p.HasDockingPort, "docking port",
		p.HasFreightElevator, "freight elevator", p.IsArmistice, "armistice")
	if p.PadTypes != "" {
		f = append(f, "pads "+p.PadTypes)
	}
	return f
}

// features turns (flag, label) pairs into the labels whose flag is 1.
func features(pairs ...any) []string {
	var out []string
	for i := 0; i+1 < len(pairs); i += 2 {
		if pairs[i].(int) == 1 {
			out = append(out, pairs[i+1].(string))
		}
	}
	return out
}

type Commodity struct {
	ID          int     `json:"id"`
	Name        string  `json:"name"`
	Code        string  `json:"code"`
	Slug        string  `json:"slug"`
	Kind        string  `json:"kind"`
	PriceBuy    float64 `json:"price_buy"`
	PriceSell   float64 `json:"price_sell"`
	IsAvailable int     `json:"is_available"`
	IsIllegal   int     `json:"is_illegal"`
	IsRaw       int     `json:"is_raw"`
}

type Terminal struct {
	ID               int    `json:"id"`
	IDStarSystem     int    `json:"id_star_system"`
	IDPlanet         int    `json:"id_planet"`
	IDMoon           int    `json:"id_moon"`
	IDSpaceStation   int    `json:"id_space_station"`
	IDOutpost        int    `json:"id_outpost"`
	IDCity           int    `json:"id_city"`
	Name             string `json:"name"`
	Fullname         string `json:"fullname"`
	Nickname         string `json:"nickname"`
	Displayname      string `json:"displayname"`
	Code             string `json:"code"`
	Type             string `json:"type"`
	IsAvailable      int    `json:"is_available"`
	IsPlayerOwned    int    `json:"is_player_owned"`
	StarSystemName   string `json:"star_system_name"`
	PlanetName       string `json:"planet_name"`
	MoonName         string `json:"moon_name"`
	SpaceStationName string `json:"space_station_name"`
	OutpostName      string `json:"outpost_name"`
	CityName         string `json:"city_name"`

	MaxContainerSize   float64 `json:"max_container_size"`
	IsRefinery         int     `json:"is_refinery"`
	IsCargoCenter      int     `json:"is_cargo_center"`
	IsMedical          int     `json:"is_medical"`
	IsRefuel           int     `json:"is_refuel"`
	IsRepair           int     `json:"is_repair"`
	IsAutoLoad         int     `json:"is_auto_load"`
	HasLoadingDock     int     `json:"has_loading_dock"`
	HasDockingPort     int     `json:"has_docking_port"`
	HasFreightElevator int     `json:"has_freight_elevator"`
}

// Features lists the facilities at the terminal.
func (t Terminal) Features() []string {
	f := features(
		t.IsRefinery, "refinery", t.IsCargoCenter, "cargo center", t.IsMedical, "medical",
		t.IsRefuel, "refuel", t.IsRepair, "repair", t.IsAutoLoad, "auto load",
		t.HasLoadingDock, "loading dock", t.HasDockingPort, "docking port",
		t.HasFreightElevator, "freight elevator", t.IsPlayerOwned, "player owned")
	if t.MaxContainerSize > 0 {
		f = append(f, fmt.Sprintf("max container %g SCU", t.MaxContainerSize))
	}
	return f
}

type Vehicle struct {
	ID          int     `json:"id"`
	Name        string  `json:"name"`
	NameFull    string  `json:"name_full"`
	Slug        string  `json:"slug"`
	SCU         float64 `json:"scu"`
	CompanyName string  `json:"company_name"`
}

// Route is a row of commodities_routes.
type Route struct {
	IDCommodity             int     `json:"id_commodity"`
	IDStarSystemOrigin      int     `json:"id_star_system_origin"`
	IDStarSystemDestination int     `json:"id_star_system_destination"`
	IDPlanetOrigin          int     `json:"id_planet_origin"`
	IDPlanetDestination     int     `json:"id_planet_destination"`
	IDTerminalOrigin        int     `json:"id_terminal_origin"`
	IDTerminalDestination   int     `json:"id_terminal_destination"`
	PriceOrigin             float64 `json:"price_origin"`
	PriceDestination        float64 `json:"price_destination"`
	PriceROI                float64 `json:"price_roi"`
	SCUOrigin               float64 `json:"scu_origin"`
	SCUDestination          float64 `json:"scu_destination"`
	SCUReachable            float64 `json:"scu_reachable"`
	Investment              float64 `json:"investment"`
	Profit                  float64 `json:"profit"`
	Distance                float64 `json:"distance"`
	Score                   float64 `json:"score"`
	ContainerSizesOrigin    string  `json:"container_sizes_origin"`
	ContainerSizesDest      string  `json:"container_sizes_destination"`
	DateAdded               int64   `json:"date_added"`
	CommodityName           string  `json:"commodity_name"`
	OriginStarSystemName    string  `json:"origin_star_system_name"`
	OriginPlanetName        string  `json:"origin_planet_name"`
	OriginTerminalName      string  `json:"origin_terminal_name"`
	OriginPlayerOwned       int     `json:"origin_terminal_is_player_owned"`
	DestStarSystemName      string  `json:"destination_star_system_name"`
	DestPlanetName          string  `json:"destination_planet_name"`
	DestTerminalName        string  `json:"destination_terminal_name"`
	DestPlayerOwned         int     `json:"destination_terminal_is_player_owned"`
}

// CommodityPrice is a row of commodities_prices.
type CommodityPrice struct {
	IDCommodity       int     `json:"id_commodity"`
	IDTerminal        int     `json:"id_terminal"`
	PriceBuy          float64 `json:"price_buy"`
	PriceBuyAvgMonth  float64 `json:"price_buy_avg_month"`
	PriceSell         float64 `json:"price_sell"`
	PriceSellAvgMonth float64 `json:"price_sell_avg_month"`
	SCUBuy            float64 `json:"scu_buy"`
	SCUSell           float64 `json:"scu_sell"`
	SCUSellStock      float64 `json:"scu_sell_stock"`
	StatusBuy         int     `json:"status_buy"`
	StatusSell        int     `json:"status_sell"`
	ContainerSizes    string  `json:"container_sizes"`
	DateModified      int64   `json:"date_modified"`
	CommodityName     string  `json:"commodity_name"`
	StarSystemName    string  `json:"star_system_name"`
	PlanetName        string  `json:"planet_name"`
	MoonName          string  `json:"moon_name"`
	SpaceStationName  string  `json:"space_station_name"`
	CityName          string  `json:"city_name"`
	OutpostName       string  `json:"outpost_name"`
	TerminalName      string  `json:"terminal_name"`
	PlayerOwned       int     `json:"terminal_is_player_owned"`
}

// FlexFloat decodes a JSON number, a numeric string, or null.
type FlexFloat float64

func (f *FlexFloat) UnmarshalJSON(b []byte) error {
	b = bytes.Trim(b, `"`)
	if len(b) == 0 || string(b) == "null" {
		*f = 0
		return nil
	}
	v, err := strconv.ParseFloat(string(b), 64)
	if err != nil {
		return fmt.Errorf("not a number: %s", b)
	}
	*f = FlexFloat(v)
	return nil
}

// CommodityAverage is a row of commodities_averages: prices across all
// terminals.
type CommodityAverage struct {
	PriceBuy          float64 `json:"price_buy"`
	PriceBuyMin       float64 `json:"price_buy_min"`
	PriceBuyMax       float64 `json:"price_buy_max"`
	PriceBuyAvgWeek   float64 `json:"price_buy_avg_week"`
	PriceBuyAvgMonth  float64 `json:"price_buy_avg_month"`
	PriceSell         float64 `json:"price_sell"`
	PriceSellMin      float64 `json:"price_sell_min"`
	PriceSellMax      float64 `json:"price_sell_max"`
	PriceSellAvgWeek  float64 `json:"price_sell_avg_week"`
	PriceSellAvgMonth float64 `json:"price_sell_avg_month"`
}

// PriceHistory is a row of commodities_prices_history.
type PriceHistory struct {
	PriceBuy     float64 `json:"price_buy"`
	PriceSell    float64 `json:"price_sell"`
	SCUBuy       float64 `json:"scu_buy"`
	SCUSell      float64 `json:"scu_sell"`
	StatusBuy    int     `json:"status_buy"`
	StatusSell   int     `json:"status_sell"`
	DateAdded    int64   `json:"date_added"`
	TerminalName string  `json:"terminal_name"`
}

// TerminalPrice is the compact row shared by commodities_raw_prices_all,
// fuel_prices_all and items_prices_all.
type TerminalPrice struct {
	IDCommodity   int     `json:"id_commodity"`
	IDItem        int     `json:"id_item"`
	IDTerminal    int     `json:"id_terminal"`
	PriceBuy      float64 `json:"price_buy"`
	PriceSell     float64 `json:"price_sell"`
	DateModified  int64   `json:"date_modified"`
	CommodityName string  `json:"commodity_name"`
	ItemName      string  `json:"item_name"`
	ItemUUID      string  `json:"item_uuid"`
	TerminalName  string  `json:"terminal_name"`
}

type RefineryMethod struct {
	Name        string `json:"name"`
	Code        string `json:"code"`
	RatingYield int    `json:"rating_yield"`
	RatingCost  int    `json:"rating_cost"`
	RatingSpeed int    `json:"rating_speed"`
}

// RefineryYield is a row of refineries_yields; Value is a yield bonus in
// percent.
type RefineryYield struct {
	IDCommodity   int     `json:"id_commodity"`
	IDTerminal    int     `json:"id_terminal"`
	Value         float64 `json:"value"`
	ValueMonth    float64 `json:"value_month"`
	DateModified  int64   `json:"date_modified"`
	CommodityName string  `json:"commodity_name"`
	TerminalName  string  `json:"terminal_name"`
}

// VehiclePrice is a row of vehicles_purchases_prices or
// vehicles_rentals_prices.
type VehiclePrice struct {
	IDTerminal       int     `json:"id_terminal"`
	PriceBuy         float64 `json:"price_buy"`
	PriceRent        float64 `json:"price_rent"`
	DateModified     int64   `json:"date_modified"`
	StarSystemName   string  `json:"star_system_name"`
	PlanetName       string  `json:"planet_name"`
	MoonName         string  `json:"moon_name"`
	SpaceStationName string  `json:"space_station_name"`
	CityName         string  `json:"city_name"`
	OutpostName      string  `json:"outpost_name"`
	TerminalName     string  `json:"terminal_name"`
}

// VehiclePledge is a row of vehicles_prices: real-money store prices.
type VehiclePledge struct {
	IDVehicle    int     `json:"id_vehicle"`
	Price        float64 `json:"price"`
	PriceWarbond float64 `json:"price_warbond"`
	OnSale       int     `json:"on_sale"`
	Currency     string  `json:"currency"`
	DateModified int64   `json:"date_modified"`
}

type TerminalDistance struct {
	OrbitOrigin      string    `json:"orbit_name_origin"`
	OrbitDestination string    `json:"orbit_name_destination"`
	Distance         FlexFloat `json:"distance"`
}

type GameVersions struct {
	Live string `json:"live"`
	PTU  string `json:"ptu"`
}
