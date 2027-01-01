# Blustone Game Server

A Go game server for Blustone 2.8.0.1, build 28010. Development starts
from [Fixture World](https://github.com/The-Blustone-Revival-Project/Fixture-World/tree/a411c632de08edc1f26d882b7593e72790e515d6).
The goal is to make player actions and persistent world data determine
outcomes. The inherited economy and reward values are provisional.

**Next Test deployment** — [Run the one-time Manda ticket repair](docs/production/integrated.md#one-time-manda-ticket-repair) while the world is offline.

See [game balance](docs/balance.md) for gem polishing and guild benefits.
See the [development plan](docs/development.md) for how to replace simulations
incrementally and tune the game later. The existing executable and Docker
service still use the name `fixture-world` for compatibility with lab tooling.

[Setup](docs/setup.md) · [Diagnostics](docs/diagnostics.md) · [Platform-V integration](docs/production/integrated.md) · [License](LICENSE)

## What you can test

Follow a new player through the opening tutorial, inspect Village screens
and exercise progression, inventory, combat and reward flows. Integrated worlds use [real-player Fight Club](docs/fight-club.md).
The offline lab keeps simulated rivals for isolated tests. There is no live billing.

World handles 226 game routes and three mixed routes from the 280-operation
[online services guide](https://github.com/The-Blustone-Revival-Project/Online-Services).
Platform-V and Transport own the remaining routes. The catalog records
ownership. Client behavior still needs to be verified for individual flows.

## Start here

With Go 1.27.4, run these commands from the repository root.

```sh
go test -v ./...
go vet ./...
go build ./cmd/fixture-world
```

Gameplay tests report a skip when the local reference directory is absent.
To run the full suite or start a server, [generate reference data](docs/setup.md#generate-reference-data).
The client, resource packs, generated tables, credentials and player saves
are excluded from this repository.

| Goal | Guide |
| --- | --- |
| Test a disposable guest on your PC | [Run the isolated lab](docs/setup.md#run-the-isolated-lab) |
| Connect to existing services | [Configure the integrated pilot](docs/production/integrated.md) |
| Investigate a failed startup | [Inspect manifest attempts and game responses](docs/diagnostics.md) |

## How it works

Transport authenticates and decodes requests. World checks the player's
credentials with Platform-V and applies each mutation to a private copy
of the save. Inventory and progression checks run before commit. A failed
operation rolls back the entire mutation.

Both `/reslist_28010.list` and `/reslist_1634804.list` serve build 28010 with zero packages. Other
manifest names return 404. The diagnostic log records each attempt that
reaches World, including retries.

| Directory | Purpose |
| --- | --- |
| [cmd/fixture-world](cmd/fixture-world) | Startup, listeners and health checks |
| [internal/world](internal/world) | Game rules, SQLite saves and service clients |
| [internal/content](internal/content) | Resource manifest and sample Village pages |
| [internal/diagnostics](internal/diagnostics) | HTTP and game result reporting |
| [internal/mailgrant](internal/mailgrant) | Idempotent reward delivery |
| [integration/pv](integration/pv) | Guest lab extensions applied inside the lab image |
| [analytics](analytics) | Optional Alloy collector and Grafana dashboard |

## License

The authored software uses the [GNU General Public License, version 3 only](LICENSE)
(`GPL-3.0-only`). See [Notices](NOTICE.md) for attribution and third-party material.

## World supplies

Set WORLD_SUPPLIES_ENABLED=1 with integrated PV and a matching WORLD_QUEUE_ID
and WORLD_ID. Grant the world worker consume access to supply-world-<id>.
Configure the private summary endpoint in PV for the current owner. Test in
Natara with one player before selecting all players.

The owner preview reads eligible item names from the loaded GetItem table
over the existing private summary connection. The optional `items` field
on a supply job contains up to 20 comma-separated `ID:quantity` pairs.
The worker validates unique IDs and positive quantities up to 100000.
RP1, BP1 and FC1 credit rupees, invitations and Fight Chips. Other eligible
items use unlocked inventory stacks. AP1 and FMD1 use the original Fuel
and Manda fields. Shop controls, platform XP, special boxes, trainers,
quest-only veteran gifts and fish require other workflows. Older campaign
rows migrate with an empty list. Claims commit the entire bundle together.

Each job creates one row in supply_campaigns after checking current PV
authorization. Keep broker and world clocks synchronized. The worker
installs scheduled offers immediately. Lobby entry and Supply Inbox refresh
assign local parcel IDs. A successful claim commits the receipt and wallet
together. A repeat delivery cannot duplicate the offer.

For All players, an optional `ends_at` replaces the default claim period.
Every eligible save shares this exclusive deadline, even on a late first
visit. It does not admit saves created after opening. For Login events,
`ends_at` closes enrollment and each eligible player keeps their own window.

| Audience | Qualification | Collection period begins |
| --- | --- | --- |
| All | Existing saves at opening, including older saves without a creation timestamp | Distribution start |
| One player | The named save at submission. Reset and deletion remove the grant | Distribution start |
| Login event | First successful /lobby/Enter from opening up to but excluding the deadline, including new players | That player's qualifying entry |

A refresh alone cannot qualify a player for a login event. Returning or
resetting a save cannot restart a collection period. A reset during an
open event stores a temporary exclusion only for already qualified saves.
Account deletion removes it. No general login history is needed.

Set WORLD_SUPPLY_CLAIM_LIFETIME (default 168h, maximum 8760h) and
WORLD_SUPPLY_CLEANUP_INTERVAL (default 1h, maximum 24h) as Go durations,
at least 1m and in whole seconds. Restart to apply. The collection period
is fixed when an offer is installed. A change invalidates outstanding previews.
Keep the worker active through the final login deadline plus the collection
period. Expired rewards disappear immediately, independently of cleanup.
