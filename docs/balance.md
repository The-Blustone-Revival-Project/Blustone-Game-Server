# Game balance

See [balance evidence](balance-evidence.md) for sources, confidence levels and open questions.

The server embeds the [balance files](../config/balance/) at build time.
To tune without rebuilding, mount that directory read-only and set
`WORLD_BALANCE_DIR` to its path inside the container. Restart after editing.
Supply the complete directory. Startup checks the hunter route, calendar, level order,
thresholds and minimum costs and logs a SHA-256 digest of the settings. [JSON schemas](../config/schemas/)
support editor validation. The server builds the corresponding reference responses from
these settings and ignores older extracted copies.

## Hunter base ranks

[Hunter ranks](../config/balance/hunter-ranks.json) overrides the starting
star rank by hunter ID. An optional `fallback` supplies only missing ordinary
stat rows from another hunter. Recruitment, trace exchanges and the client
catalog use the same base rank. Existing instances keep their current rank.
The server keeps older lower ranks after the main progression for saved
hunters. Awakened forms remain attached to their original progression.
Optional `level_one` and `next_rank` set HP, ATK and DEF at level one
for the starting and immediately following ranks respectively. The loader
subtracts one growth increment before publishing each stat. Use
`TestTraceHunterCatalog` to check roster membership, ranks and trace costs.
The separate strength tests use level-one benchmarks and promotion checks.
The client can reorder same-rarity cards independently of their strength.

Each distinct hunter in the book adds one percentage point of critical
damage (Offense), defense (Defense), attack (Bomber) or health (Support).
At Legendary 1, a permanent Supply inbox parcel offers one four-star
Vincent per save. A full roster leaves the parcel pending. Collect All
is atomic, so the player can claim other parcels individually or free
one slot and retry. The gift unlocks Vincent in general draws on collection.
Existing direct grants retain their receipt and cannot be collected again.

## Team progression and rupee exchange

Team level caps at 150. Ten 100-XP steps precede an estimated exponential
curve reaching 1,916,250 XP. Existing saves convert once, preserving earned
levels and fractional progress. Surplus above the old level 100 threshold
carries forward. Newly crossed levels during conversion raise capacity
without paying retroactive fuel.

The Rupee shop gives 5,000 per coupon or five Manda, five times per local
day before Veteran bonuses. Guru 1, 2 and 3 allow 17, 19 and 21 exchanges
respectively. Legendary keeps 21. The allowance resets at local 08:00.

## Cruise opponent team power

[cruise-power.json](../config/balance/cruise-power.json) sets the combined
opponent strength shown in Prepare for Battle. The `opening` array specifies
consecutive stages from 1. Each subsequent `milestones` entry pins a stage
and power. The server interpolates between them, rounding to the nearest
integer. End at stage 500 and allow at least one point per stage. Guided
battles share their regular stage values. Editing power also changes enemy
HP, attack and defense. Drops stay unchanged.

[Cruise enemies](../config/balance/cruise-enemies.json) sets
`remaining_percent` to 66. Starting with the final boss, each enemy gets
66% of the remaining points, rounded to the nearest integer with halves
rounded up. Continue across wave boundaries. The first enemy gets the
balance, or the entire budget in a solo encounter. For example, the three
enemies at stage 465 receive 18,149, 35,231 and 103,620 in spawn order.

The optional `encounters` map in `cruise-enemies.json` is keyed by Cruise
stage number. Each entry specifies fuel and an ordered lineup of one to
three opponents. Each opponent specifies resource prefix, title, attribute,
star rank, numeric level and ordinary transcendence (`overcome`). The
last opponent forms the boss wave. Area 465 uses 10 fuel and three 5★
T3 opponents at levels 5, 5 and 30. Changing power profiles leaves these
values intact.

Named enemies use their hunter catalog role. For beasts, `beast_roles`
can override the template role by resource prefix. The four `profiles`
weight HP, attack and defense as percentages of the template stats before
normalization. Tuning a profile redistributes stats within the allocated
power. Each weight accepts 1–1,000. The share accepts 51–99 percent.

At startup the server builds separate monster records for each spawn and
links them to the encounter and its preview. It scales the weighted stats,
then adjusts HP to match the assigned power. Stage attack and HP
multipliers are set to 100% to avoid double counting. Startup rejects
zero, tied, decreasing or unrepresentable enemy power. This can constrain
the percentage further for low-power stages with many opponents.

### Rebuild after a new observation

Run [stage-balance](../cmd/stage-balance) from the repository root.
Recording evidence updates only the appropriate file in `references/`.
This step works without a local game export. Read the opponent team number
from Prepare for Battle. Repeating this existing example leaves the original
source intact.

```sh
go run ./cmd/stage-balance -stage 465 -power 157000 -source "Prepare for Battle, Deep in the Silent Forest"
```

Review the [Cruise observations](../references/cruise-power-evidence.json)
or [other observations](../references/stage-evidence.json). A conflicting
value for the same entry requires manual review. Recording checks the fields
and duplicates. The build separately checks progression and encounters.

With the game reference export in `.local/reference`, rebuild Classic and
verify that its files are current.

```sh
go run ./cmd/stage-balance
go run ./cmd/stage-balance -check
```

Classic combines [its provisional settings](../config/stage-profiles/classic.json)
with the observations. It preserves opening estimates where possible and
keeps stage 500 as the sole provisional milestone. An observed stage 500
replaces the estimate. Other confirmed stages constrain the interpolation.
Review and commit the evidence and resulting changes in `config/balance/`
together. Tests flag stale Classic outputs, even without a local game export.

### Independent server profiles

Create a named copy of the current Classic settings once. For example,
to configure a server named hardcore, run the first command, edit
`config/stage-profiles/hardcore.json`, then run the remaining commands.

```sh
go run ./cmd/stage-balance -profile hardcore -init
go run ./cmd/stage-balance -profile hardcore
go run ./cmd/stage-balance -profile hardcore -check
```

The profile captures Classic's current anchors as editable values. Further
builds use only that profile for stage tuning. New Classic evidence has no
effect on it. Adjust `cruise.opening` and `cruise.milestones` freely within
the increasing power and encounter constraints. Keep the last milestone
at 500. A milestone can be removed to interpolate across it. Edit the
other modes under `modes`. Individual `modes.overrides` entries use the
observation fields below without a source, for example
`{"mode":"Z903","stage":8,"power":6000}`.

Each full custom build writes a complete directory at
`.local/stage-profiles/<name>/`. Missing non-stage settings are seeded from
the embedded defaults. Rebuilds preserve existing non-stage files including
`cruise-enemies.json`. Review these separately when updating a server.
The build validates the proposed tables with the destination settings
before writing. Use the full directory as that world's `WORLD_BALANCE_DIR`
and restart the server. Commit the named profile to share its curve.
The generated directory stays local. The default embedded settings remain
Classic.

### Temporary Test Cruise curve

[Playtest](../config/stage-profiles/playtest.json) is a Cruise-only profile.
It keeps the original combat stats and stage multipliers for stages 1–40
and their guided equivalents. The opening previews are estimates because
the strength formula floors many of those monsters at zero. From stage 41,
the server applies the same per-spawn allocation and role profiles as Classic.

```sh
go run ./cmd/stage-balance -profile playtest
go run ./cmd/stage-balance -profile playtest -check
```

Commit the profile and [generated curve](../config/balance/curves/playtest.json)
together before building the binary. For another Cruise-only variant, copy
the profile to a new lowercase name, edit the anchors, and run the same
commands with that name. Omit `modes` and keep `cruise_only` true.

Set `WORLD_CRUISE_PROFILE=playtest` when starting Test. This replaces only
the Cruise power file, even when a complete external directory supplies
other settings. An unknown profile fails startup. Remove the variable or
set it to `classic` and recreate the service to use the normal power file
again. If using `WORLD_BALANCE_DIR`, that file comes from the mounted
directory. No player save migration or scheduled switch is involved.

### Other stage settings

The same command rebuilds [stage-balance.json](../config/balance/stage-balance.json)
from the selected profile. The older
`go run ./cmd/cruise-balance` command remains an alias. Both commands validate all modes when building. With no arguments they rebuild both outputs. Use
`-check` alone for a read-only check.

Choose the flags below and add `-source "description of the evidence"`.
Replace the placeholders with measured integers.

| Mode | Flags for an observation | Scope |
| --- | --- | --- |
| Cruise | `-stage N -power P` | Combined strength for area 1–500 |
| Abyss | `-mode Z900 -stage N -power P` | Combined strength for stage 1–8 in that map |
| Missing Hunters | `-mode search -stage N -power P` | Preview and dispatch threshold for tier 1–4 or tutorial 0 |
| Mirage Ruins | `-mode mirage -stage F -stair N -balance B` | Client balance value for a stair on floor 1–250 |

Abyss IDs Z900 through Z904 correspond to Cryogenic, Electric, Volcanic,
Golden and Metron respectively. Each starts with the same provisional
eight values. The generator preserves adjacent estimates wherever possible
and adjusts them only to maintain increasing strength within that map.
Abyss uses the same per-spawn allocation and role profiles as Cruise.

Search targets sharing a stage share a tier. The generated wave HP and
attack percentages control actual difficulty separately from preview power.
Edit `waves` for the relevant tier in `modes.search` when those values are known.
Active attempts retain their saved terms.

Mirage uses three stairs through floor 20, six through 40 and nine thereafter.
The generator constrains stair balance within each floor independently.
The generated rank controls the rotating hunter team. Never enter a team
power screenshot as a stair balance without verifying that relationship.
Rotations, damage carryover, rewards and entry rules remain separate.

For a separate `WORLD_BALANCE_DIR`, ship both generated files. Reference
exports consume generated settings and the server also applies them on
startup to existing exports. Player-built Fight Club and Blitz teams
remain outside the static stage tables.

## Cruise dispatches

`dispatch.json` sets `max_runs` from 1 to 50 for timed and instant dispatches.
The default is 50. Every veteran rank receives the same limit through
GetLevel. Fuel must cover the entire batch. Active jobs keep their booked
counts and the guided tutorial retains its fixed 20 runs.

Quick Finish costs one Manda per group of `runs_per_manda` unfinished runs
(default 8, allowed 1 to 50), rounded up. A run in progress still counts.
New dispatches save this setting. Older jobs without it use 8. Guild speed
bonuses shorten the time between completions. A valid pass still finishes
for free. If the quoted price changes, refresh before retrying.

## Fourth transcendence

`fourth-transcendence.json` sets the price and partner count for the first
post-awakening step on hunters with partner recipes. The server publishes the
same settings in GetCardAwaken. Material-only hunters and later steps keep
their existing costs. A substitute ticket must match the natural star rank.

## Transcendence tickets in shops

The Manda shop's monthly 300-Manda offer for a four-star ticket (914)
arrives in generated stock as a stack. Shop setup publishes transcendence
tickets (912–914) as ranked resource cards so a purchase returns the
instance ID required by training. They do not require an empty hunter slot.
The Secret Shop's 903 and 904 offers are ordinary trainers.

This applies to new purchases only. Previously issued stacks require a
separate, audited conversion, one matching card per remaining unit.

## Fight Club invitations

[Fight Club settings](../config/balance/fight-club.json) set the regeneration
cap and seconds per invitation. New saves start full. By default, one invitation
returns every four hours up to six, independently of player level and daily
reset. Extra invitations from purchases and rewards remain spendable. At or
above the cap, no recharge time accumulates. Spending below the cap starts
a new interval. Existing saves below the cap retain their interval start when
the settings change. Both the lobby and GetExtra use the same cap.

## Market schedules

[Market settings](../config/balance/markets.json) control the Rupee and Mirage
shops. Refresh deadlines follow each player's clock. Set `refresh_hours` to a divisor
of 24 and `first_hour_local` to the first refresh hour of the day, starting
at zero and below the interval. Changes apply on restart. Include this file
in any mounted balance directory.

- Rupee refreshes at 00:00, 08:00 and 16:00 local time. Each player draws
  `random_count` distinct offers with equal probability. Reopening the shop
  or restarting with unchanged settings preserves the draw. A paid reset
  draws again without moving the next deadline. Draws can overlap.
- Mirage refreshes at 08:00 local time. Without a random count, all enabled rows
  appear in order. An optional `alternate` bundle replaces its row every
  other refresh. Avoid alternates in a random pool.
- Each price buys the entire quantity once per issuance. Optional `daily`
  and `shared` caps further limit purchases per player day within the shop and
  across participating shops. Fuel and invitations also share refill limits.
  Disabled bundles are excluded from both display and purchase.

Non-rotating shops (Manda, Guild and Secret) keep each offer's serial across
purchases because the client reuses the displayed row. Each accepted purchase
charges the listed price again. The server checks balances and purchase limits
on every request. Rotating shops invalidate previous offers on refresh.

When changing a bundle quantity without changing its price or item ID, assign
a new offer serial if old listings must be rejected. The client sends a count
of bundles, so the server cannot verify the quantity shown on a cached row.
Purchase limits follow the shop and item ID across serial changes.

## Searching Hunter

[Hunter search](../config/balance/hunter-search.json) lists 30 map positions
from village to summit. Keep Lapis (`017`) first for the tutorial. Each
`card_id` must have a distinct playable ordinary search offer. Pair it with
one visible cruise `area_id` in ascending order from `Z001` through `Z050`.
To reorder hunters, swap the card IDs and keep the area IDs in order.

The server builds both the map and the Hunter List links from these rows.
Changing positions preserves search IDs, costs, limits and rewards. Restart
the client to reload both references. Check the list on a new save and
again after clearing an area. The client filters the list by cruise progress.

## Veteran progression

[Veteran days](../config/balance/veteran-days.json) lists 15 cumulative
thresholds in groups of three. Each full day represents 40 XP, budgeting
20 for signing in and 20 for earning the daily goal bonus. Legendary 3
requires 73,000 XP, equivalent to 1,825 full days or 3,650 sign-ins alone.
PV owns the balance. No consecutive streak is required. Higher balances
remain valid above the last rank.

| Tier | Days for rank 1 | Rank 2 | Rank 3 |
| --- | ---: | ---: | ---: |
| Beginner | 1 | 2 | 4 |
| Professional | 7 | 11 | 16 |
| Expert | 32 | 180 | 270 |
| Guru | 365 | 548 | 730 |
| Legendary | 1,095 | 1,460 | 1,825 |

## Daily Sign In Supply

[Daily sign-in](../config/balance/daily-sign-in.json) defines the 28 days
in order. Edit `ref_id` and `qty` for each day. Use existing GetItem IDs.
RP1, FMD1, AP1 and BP1 credit rupees, free Manda, fuel and invitations.
Other rewards enter inventory. Claims follow the same schedule as previews.
Attendance, welcome and timed Activity Supply rewards have separate schedules.

Hunter gifts without an explicit rank use the world's catalog starting rank
at collection. For example, the seventh welcome reward grants Lantern (001)
at three stars with the skills for that rank. An explicit gift rank takes
precedence. The player's highest recorded rank does not affect the grant.
Existing hunter instances retain their ranks.

See [calendar evidence](balance-evidence.md#daily-sign-in-supply).

## Shared item icons

[Item icons](../config/balance/item-icons.json) maps existing sprite names
to replacements from the installed client. The defaults enlarge Manda and
recruitment tickets across screens using GetItem thumbnails and GetGacha
mileage icons. An `item:` prefix targets one GetItem ID and takes priority
over a sprite replacement. For example, `item:STP1` selects the Trace
Magnifier without changing other items using the same chest. Each field
is mapped once. Remove a mapping to keep the
original icon or use an empty object to disable all overrides. Reward IDs,
prices and inventory quantities stay unchanged. Refresh client reference
data when testing. Artwork hardcoded in the client is outside this setting.

## Gem gacha

[gem-gacha.json](../config/balance/gem-gacha.json) sets the Jewel Mine's
`percent_by_star` in ascending order from one through five stars. The
defaults are 45%, 30%, 18%, 6% and 1%. Use five positive percentages in
increments of 0.1 percentage points totaling 100. Invalid settings prevent
startup. Restart the server after changing the file.

Daily free draws, paid singles, all eleven slots of a 10+1 and each
mileage redemption use independent rolls from this distribution. There
is no minimum above one star. At the defaults a bundle has about a 10.5%
chance of at least one five-star gem. The selected family, rotating
equipment slots and prices are unchanged.

The stock gem buttons require 5, 12 and 25 paid draws. One paid single
earns one point and a 10+1 earns ten. Each milestone grants one gem from
the selected family. Claims may arrive in any order. After all three,
the next cycle uses any mileage above 25. The ten paid draws per day
limit remains in force. Free and reward draws do not advance mileage.

The server maps older 10/30/50 reference packs to the client keys at
startup. Existing saves keep all earned points, including 50 for each
previously completed cycle. Earlier claims count against the corresponding
reward positions. This can unlock additional rewards on older accounts.
Verify on a freshly opened client by tapping a lit milestone, selecting
a family and checking inventory and claim status after relaunch.

## Gem polishing

Each row in [gem-polishing.json](../config/balance/gem-polishing.json) names
the destination level. Probabilities and bonuses use percentage points in
tenths. The base rates and failure increments follow the client tables.
Rupee prices remain provisional.

For each attempt, add the event bonus (default zero) and the failure bonus
times previous failures on that jewel to the base rate. Cap at 100%.
For example, the first two attempts to reach level 15 have chances of 5.5%
and 6.1%. The stock display can truncate fractional compensation and does
not reflect the event bonus.

Check the budget for the full batch. Stop on the first success and charge
only attempts made. Success clears the failure count. An unsuccessful batch
still saves the count and spends rupees. The server logs completed batches
as `gem_polishing` with attempts, success, failures, cost and starting and
ending odds per thousand.

## Guild benefits

[Guild benefits](../config/balance/guild-benefits.json) are totals at each
level. Use the highest threshold reached. Discounts do not stack across
levels. The following values are provisional except where noted.

| Level | Minimum contribution | Gem and equipment | Training | Dispatch | Extra fuel |
|---|---:|---:|---:|---:|---:|
| 0 | 0 | 0% | 0% | 0% | 0 |
| 1 | 20,000 | 0% | 0% | 0% | 0 |
| 2 | 120,000 | 1% | 1% | 1% | 1 |
| 3 | 620,000 | 2% | 2% | 2% | 2 |
| 4 | 3,120,000 | 2.5% | 3% | 3% | 4 |
| 5 | 15,620,000 | 3% | 4% | 3% | 4 |
| 6 | 35,620,000 | 3% | 4% | 3% | 4 |
| 7 | 75,620,000 | 3% | 4% | 3% | 4 |
| 8 | 135,620,000 | 3% | 4% | 3% | 4 |

Screenshots establish the entry thresholds for levels 1, 3, 5 and 6 and
show the benefits at levels 4 and 5. We interpret these benefits as totals.
Levels 6 through 8 repeat the last observed benefits. Contribution earning and reward
milestones are separate from this table.

Apply the discount before truncating each polishing attempt, ordinary
equipment upgrade, training partner or dispatch run. Existing dispatches
keep their scheduled end time. Guild membership affects polishing cost only.

## Guild chat fuel requests

The integrated game server credits **12 fuel immediately per helper**.
Five distinct guildmates can help once each for **60 fuel total** at the
default rate. Helpers spend no fuel. One request is available per player day.

The daily request, five-helper limit, 60 fuel total and free help are
**confirmed** by the original client help. The uniform 12 fuel credit is
a **strong inference**. Immediate payment and local 08:00 are **operator
choices**. See [fuel evidence](balance-evidence.md#guild-chat-fuel-requests).

Set `WORLD_GUILD_FUEL_PER_HELP` (1–1000, default 12) in the integrated
deployment to change the credit for subsequent assists. The five-slot
limit follows the stock client. Activity Supply bonuses are separate.

## Hunter recruitment

Ordinary Manda and unrestricted ticket draws select a star rank first,
then choose uniformly among eligible hunters of that rank. Of the 98
hunters in the catalog, 77 start in the general pool, including Captain.
The counts below apply before discovery unlocks and seasonal additions.

| Stars | Hunters | Ordinary draw | 10+1 bonus slot |
|---|---:|---:|---:|
| 1 | 11 | 50% | 0% |
| 2 | 9 | 30% | 0% |
| 3 | 30 | 15% | 75% |
| 4 | 27 | 5% | 25% |

The odds are provisional operator choices in `internal/world/recruit.go`.
Rank-specific tickets retain their guarantees. The tutorial has its own reward.

[Recruitment settings](../config/balance/recruitment.json) list exceptions
by hunter ID. All other ordinary hunters enter the general pool automatically.
`never` excludes hunters from these draws. `after_discovery` uses each
save's collection book, including hunters later released.

Selection tickets use only the original unrestricted catalog. Even after
discovery or during a banner, the server excludes every hunter listed in
`never`, `after_discovery` or `banners` from both selection menus and
redemptions. Trace exchanges, tutorial grants and outfits have independent
rules.

Each seasonal pool adds its own `banners` entries to that player's general
pool. Roll the usual rarity first, including the 3 or 4 star bonus slot.
Each featured hunter then has `featured_weight` times the chance of each
ordinary hunter of that rank (default 3, integer range 2–100). They stay
exclusive to the named banner even after discovery. A hunter may appear
in only one exception list.

Type banners filter each player's general pool by the role in GetCard.
They use the same star odds and uniform selection within each tier.
Only matching discovery unlocks join these pools. Starting counts are
shown below.

| Type | 1★ | 2★ | 3★ | 4★ | Total |
|---|---:|---:|---:|---:|---:|
| Attack | 3 | 3 | 10 | 6 | 22 |
| Defense | 2 | 2 | 9 | 7 | 20 |
| Gunner | 3 | 2 | 6 | 7 | 18 |
| Support | 2 | 2 | 6 | 7 | 17 |

The ordered `active_banners` list controls which offers appear.
All six seasonal and four type banners are enabled for testing.
Use an empty array to hide all banner
offers. Restart after editing. Repeatable singles cost 30 Manda and 10+1
costs 300 Manda. Paid draws earn the usual mileage. The optional
`daily_free_single` defaults to false because the next card covers the free
button on the stock client. Enabling it adds one free single per banner
per local day at 08:00. Paid draws leave that allowance untouched.
Claims follow the banner key across restarts, reordering
and temporary removal. The usual tutorial, stage and roster limits apply.

For older external configurations, replace the singular `active_banner`
and add `featured_weight` using the values from [recruitment.json](../config/balance/recruitment.json).
Remove the former `lantern` key and move 059 into `halloween`. The old daily
Lantern claim does not affect the Halloween allowance. Run `tools/New-EventCards.ps1` when
updating a reference directory. Include all ten `recruit-*-v4.png` files.
Each background fits a 600 × 600 event cell. For Spring and the four role
banners, `-JetRoot` selects the local pack exports (the sibling
`blustone-resources/jet` directory by default). Without those exports
the tool warns and uses the themed fallback. Keep the assets private.

## Defeat refunds

[defeat-refunds.json](../config/balance/defeat-refunds.json) sets three
independent switches per server. All default to true. Set all three to
false for a hardcore world. Include the file in any external balance directory.

| Switch | What a confirmed defeat returns |
| --- | --- |
| cruise_fuel | The Fuel charged at the start of a Cruise battle |
| abyss_fuel | The Fuel charged at the start of an Abyss battle |
| abyss_entry | One free or purchased Abyss entry, usable that same player day |

The server saves the policy when a battle starts. Older reservations without
policy fields receive full refunds. Victory consumes the reserved resources.
A duplicate result cannot issue another refund. Dispatch cancellation has
separate rules.

### Interrupted battles at login

On `/lobby/Enter`, settle unfinished Cruise and Abyss reservations using
the saved refund switches before returning fuel and its regeneration timer.
The next `/lobby/GetAbyss` reflects the restored entry for the same player
day. Entries never carry over into the next day's allowance.

An interrupted Missing Hunters search counts as a zero-wave defeat. The
next `/lobby/GetItemInven` includes the returned helium. The used partner
and attempt still count. The free tutorial remains retryable.

Ranked [Fight Club](fight-club.md) battles follow the forfeit and cutoff
rules. Login preserves dispatches, Mirage HP and pending rewards, and
Blitz timeouts. Background polls do not trigger this recovery.

## Abyss Excavation

Edit [abyss.json](../config/balance/abyss.json) and restart the server.
The client reference and the game use the same values. Changing entry rules
does not require regenerating local map data.

| Field | Meaning |
| --- | --- |
| abyss | One row each for Cryogenic, Electric, Volcanic, Golden and Metron. Order does not matter. |
| days | One or more distinct English weekday names, Sunday through Saturday. The day changes at 08:00 local time. |
| fuel_cost | Fuel spent at battle start on every stage of this map, including retries after defeat. Positive whole number, default 30. |
| free_entries | Free attempts on each open day, 0–99. Default 1. |
| purchasable_entries | Base resets per open day, 0–99. Default 2. Zero disables purchases for all ranks. |
| stage_rupees | Required for Golden only. Eight positive integer victory payouts, ordered from stage 1 to 8. Defaults rise from 7,500 to 60,000 in steps of 7,500. |
| reset_prices | Ordered prices per currency. Each row requires positive integer `rupees` and `manda`. Repeat the last row for later purchases. |

Guru 3 and above receive one additional reset. Both currencies count toward
the same daily map limit. Each uses its own price sequence, matching the
client popup. The first Rupee purchase costs 30,000 and later ones cost
60,000. The first Manda purchase costs 30 and later ones cost 60.

A player can purchase one entry when out of attempts and outside a battle.
A defeat returns both the entry and Fuel by default. Refunding a purchased
entry keeps the purchase against the daily limit and does not reimburse either currency.
Unused entries expire at 08:00 local time, even if a battle finishes later.
The server tracks each Abyss separately. Midday edits preserve free attempts
spent and purchased entries already granted. A battle in progress keeps its
reservation. Closed maps stay visible in the selector.


## Daily goals and Ice Fishing

Deploy Platform-V before enabling the new Game Server. The existing
daily-veteran endpoint accepts an optional goals source. PV records one
daily credit for each source independently across worlds. A failed PV
call rolls back the local claim. Old sign-in requests keep their format.

Include daily-goals.json and fishing.json in any WORLD_BALANCE_DIR
override. The embedded defaults include both. The daily goal IDs are
bound to gameplay events. List daily goals in first-to-last sequence and keep TODAY_QUEST last. The full list displays higher serials first within the same claim status and type. Its target selects the
number of distinct daily goal rewards to collect for the bonus. Player days start at 08:00 local time. See the [deployment notes](production/integrated.md) for the coordinated UTC exceptions.

Fishing prices are bronze, silver and gold in that order. The three
distance rows run from near to far. Silver and gold are percentages,
with the remainder bronze. Weight controls relative species frequency.
Initial sets the starting gauge out of 100. Gain, drain and burn control
the normal increase, decay and burn penalty. Keep existing species IDs
when editing the pool to preserve saved catches. See balance-evidence.md
for the observed values and assumptions.

## Recruitment slingshot

[Slingshot settings](../config/balance/slingshot.json) control both the
amounts published in `/reference/GetGacha` and the Rupees credited in the
draw transaction. A miss pays zero. A successful shot pays once per
purchase, including a 10+1 bundle. Good and Great must be positive and
the amounts must be in ascending order. Keep `enable_perfect` off for
2.8.0.1. Only enable it for a client that can earn and report level 3.

The client shares the slingshot settings across paid singles, bundles
and events. The stock 10+1 ticket and direct repeat paths skip the shot.
The server accepts a supported shot level on 10+1 ticket requests from
clients that play it. Ticket singles, free events and the tutorial do
not pay shot bonuses. The client reports the level. The server checks
the level and payment, but cannot verify aim from the request.

### Quick Rank Up offers

Leave `WORLD_SUPPRESS_QUICK_RANK_UP` unset or set it to `1` to backdate hunter
`regdate` by 3,601 seconds in client responses. This puts new acquisitions
outside the client's one-hour offer window while preserving acquisition order.
Saved dates and account exports keep the original times. Verify the village
icon and the immediate popup separately on a device after rollout.

Set `WORLD_SUPPRESS_QUICK_RANK_UP=0` to send the actual acquisition times
and allow the normal client countdown. This setting does not configure
billing. Restart the server after changing it.

### Scheduling active recruitment banners

Set `WORLD_BANNER_END_UTC` to a UTC timestamp such as `2027-01-06T00:00:00Z`
for a shared exclusive cutoff. All active banners retain their IDs through
local daily resets. At the cutoff the server stops listing the events and
rejects stale purchases. Optional free claims still reset daily. Leave this
variable unset for recurring local-day events. Restart after changing it.
