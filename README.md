# uex-mcp

A [Model Context Protocol](https://modelcontextprotocol.io) server for the
[UEX Corp API 2.0](https://uexcorp.space/api/documentation/), giving an AI
assistant Star Citizen trade data. Read-only, stdio transport.

Crafting blueprints, missions, ship loadouts and item statistics come from a
second source, the
[Star Citizen Wiki API](https://api.star-citizen.wiki) (data from game files,
no key needed). Blueprint costs are estimated by joining its item UUIDs and
commodity names to UEX prices.

## Tools

| Tool | What it does |
|---|---|
| `uex_search` | Resolve names of commodities, terminals, locations and vehicles to `kind:id` references |
| `uex_trade_routes` | Profitable routes from an origin and/or for a commodity, sized to your cargo and budget |
| `uex_commodity_prices` | Buy and sell prices by commodity, by location, or both |
| `uex_commodity_market` | Universe-wide price averages for a commodity, plus one terminal's price history (needs a token) |
| `uex_mining_prices` | What ore buyers pay for raw mined commodities |
| `uex_refineries` | Refinery yield bonuses per raw commodity, and refining methods |
| `uex_item_prices` | Where to buy or sell armor, weapons, components and other items |
| `uex_vehicles` | One ship's specifications, in-game purchase and rental locations, pledge price and loaners |
| `uex_fuel_prices` | Hydrogen and quantum fuel prices |
| `uex_terminals` | Terminals at a location or of a type, with their facilities |
| `uex_locations` | Browse star systems and the places inside a system, planet or moon |
| `uex_distances` | Distance in gigametres between two locations |
| `uex_status` | Game versions, authentication state and reference data counts |
| `sc_blueprints` | Search crafting blueprints by crafted item, ingredient or item type |
| `sc_blueprint_details` | One blueprint: ingredients by slot, estimated material cost, quality effects, and the missions that unlock it with their giver and location |
| `sc_missions` | Search missions by giver, system, title text, legality or the blueprints they award |
| `sc_ship_loadout` | A ship's weapon hardpoints and component slots with sizes, stock fit, damage, shields and emission signature |
| `sc_item_stats` | One ship weapon or component: size, grade, class, damage, projectile speed, shield, power, quantum and emission figures |
| `sc_components` | List weapons or components by type, size, class (e.g. Stealth), grade or words, with comparable statistics |
| `sc_loadout` | Fit chosen guns and components to a ship: fit problems, totals against stock, and purchase cost |

Every tool accepts names ("Area 18", "Laranite", "CRU-L1"). Ambiguous names
return an error listing candidates as `kind:id`.

## Build and run

```
go build -o bin/uex-mcp.exe ./cmd/uex-mcp
go test ./...
```

The bearer token (from your app on <https://uexcorp.space/api/apps>) is read
from, in order: the `UEX_API_TOKEN` environment variable, `--token-file` /
`UEX_TOKEN_FILE`, `.bearer` in the working directory, `.bearer` beside the
executable. `.bearer` is git-ignored. Without a token the server still runs,
unauthenticated.

Claude Desktop / Claude Code configuration:

```json
{
  "mcpServers": {
    "uex": {
      "command": "C:\\path\\to\\sc-mcp\\bin\\uex-mcp.exe",
      "args": ["--token-file", "C:\\path\\to\\sc-mcp\\.bearer"]
    }
  }
}
```

## Layout

- `cmd/uex-mcp` - entry point: flags, token loading, stdio transport
- `internal/uex` - API client: envelope decoding, TTL cache, rate limiter
- `internal/scwiki` - Star Citizen Wiki API client for blueprints, missions, vehicles and items
- `internal/refdata` - name-to-ID index over locations, terminals, commodities, vehicles
- `internal/tools` - one file per MCP tool

Responses are cached for the lifetimes UEX documents (30 minutes for prices
and routes, 12 hours for reference data), and requests are capped at 100 per
minute, under the API's limit of 120.

The emission totals from `sc_loadout` are simple sums of each part's maximum
emission times the hull's armor factor. They compare builds; they are not the
in-game signature, which also depends on power allocation.

UEX data is community-reported and comes with no warranty; see the
[UEX terms](https://uexcorp.space/about/terms). The Star Citizen Wiki API asks
public projects to credit api.star-citizen.wiki and states that commercial use
is not permitted.

## Licence

The code is released under the [MIT Licence](LICENSE). The data it serves is
not: it remains subject to the UEX and Star Citizen Wiki terms above.
