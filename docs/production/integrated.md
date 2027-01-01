# Blustone Game Server with Platform-V

Test (world 1) upgrades from Fixture World in place. Preserve the storage, DNS,
Transport routing, credentials and reset capability. Snapshot before switching
and never run both writers together. Allocate new identities for additional worlds.

Use [compose.integrated.yaml](../../compose.integrated.yaml) as the base.
See [Fight Club rollout](fight-club.md) for the optional private ranking service and WAL migration.
It uses a separate database and bypasses the synthetic lab extensions.
The example publishes no ports and starts with admission off. Generate
the [local tables](../setup.md#generate-reference-data) first.

Set WORLD_ID to the newly registered ID. Use that same ID for private
validation, mail and queue workers.

## One-time Manda ticket repair

**Pending next Test deployment.** Run this once when deploying the corrected shop. The old monthly 300-Manda
offer saved 4★ Transcendence Tickets (914) as item stacks. Convert only
remaining units backed by the player's Manda shop purchase history. Keep
existing cards, lock state, Manda balances and purchase limits intact.
No login or service startup triggers this command.

1. Before downtime, build the standalone binary from the same Game Server
   revision for the world host architecture. Use Go 1.27.4.
   `CGO_ENABLED=0 GOOS=linux go build -trimpath -o /tmp/repair-manda-tickets ./cmd/repair-manda-tickets`
2. During Test maintenance, stop the game server and all database writers.
   Confirm the mounted Test database path and take a consistent, restorable
   backup including any WAL. Run the binary as the database owner with
   access only to the intended world volume. The normal container path is
   `/data/world.db`. Use the actual mount path on the maintenance host.
3. Run the read-only preview. Review the aggregate counts. If zero, skip
   the write. Otherwise set `N` to the exact ticket count from this preview
   and run the apply command. Do not substitute the player count.

```sh
/tmp/repair-manda-tickets -db "$WORLD_DB"
/tmp/repair-manda-tickets -db "$WORLD_DB" -apply-count "$N"
/tmp/repair-manda-tickets -db "$WORLD_DB"
```

4. Confirm committed totals match the preview and the final preview reports
   `players=0 tickets=0`. A validation failure or count mismatch aborts the
   transaction. Investigate discrepancies before reopening. If reverting
   the database, restore the offline backup before accepting new writes.
5. Start the fixed server, verify health and inventory, then reopen Test.
   Record the deployment revision, backup reference, aggregate counts and
   final preview in the deployment log. Mark this step complete. Remove the
   temporary executable from the host. Do not schedule a recurring job.

## Connect the new world

1. Set the client-facing public URL to the HTTP Transport
   address and the resource download URL to the HTTP resource origin. Set
   resource version 28010. Serve `/reslist_28010.list` and `/reslist_1634804.list` from port 8100.
   Both return the empty 28010 manifest without redirects or rewrites.
   Restrict gateway mappings to the intended
   content paths, including `/resources/village/` and `/resources/events/v2/`.
2. Supply the existing reference data in `.local/reference`. Replace the
   example URLs and SPIFFE identities in Compose via environment variables.
   Point WORLD_PRIVATE_NETWORK to the shared private Docker network.
   WORLD_ASSET_ORIGIN serves the event images. WORLD_PROFILE_URL is the
   shared fallback photo. Both are client-facing HTTP addresses.
   Run `tools/New-EventCards.ps1 -RecruitOnly` and ship all ten
   `recruit-*-v4.png` cards. Verify the 600 × 600 images and the gap between
   adjacent banners. Check the generator output for missing local Spring
   or role art. Keep the eight private
   `news-*` posters in the reference root. The posters are separate from
   generated cards. Preserve them when refreshing the reference directory.
   News and the front banner feed list only available posters at startup.
   Verify the eight 612 × 560 posters after live notices in Events, without
   timers or purchase links. Check that the previous free panel is gone,
   both paid buttons remain tappable and the countdown is readable. Run
   `FIXTURE_REQUIRE_REFERENCE=1 go test ./internal/content -count=1`
   with the staged references to verify the full archive before rollout.
3. Mount read-only files under `.secrets/integrated` readable by UID 65532.
   Use world.crt and world.key for outbound validation against WORLD_PV_ORIGIN,
   ca.crt for PV server trust, server.crt and server.key for the World TLS
   listener, and client-ca.crt for the trusted incoming issuers. Each client
   certificate must carry exactly one URI SAN. Keep the two callers distinct.
4. Set Transport's game backend to `https://game-server:9443`. Use
   backend_tls.game with a client certificate matching WORLD_TRANSPORT_IDENTITY.
   Route relation, message and purchase to PV. Keep the transport session
   service shared. The integrated HTTP listener cannot forward game forms.
5. Bind the World validator to the new ID and its current owner. Confirm
   agreement acceptance. Set the PV mail destination for that owner to
   `https://game-server:9443/internal/mail/v1/grants` and summary_url to
   `https://game-server:9443/internal/world/v1/summary`. Its client
   certificate must match WORLD_PV_IDENTITY. Keep both paths private.
6. Allow the health probe hostname and address in PV. Use HTTPS /readyz
   on port 9443 with a trusted certificate. This path allows a probe without
   a client certificate. The Compose health check measures liveness only.
   Keep registry maintenance active during testing. WORLD_ADMIT_PLAYERS=true
   enables a 200 readiness result only when SQLite and PV world authorization
   also respond. This is a readiness signal, not an access control.
7. Configure the optional erasure and export workers separately before
   advertising those capabilities. WORLD_QUEUE_ID must match WORLD_ID.
   Keep a single World writer. Back up the entire database including
   pv_mail_grants. Never switch a lab database into the integrated service.

## Optional records and voluntary resets

Use the stable PV ID in WORLD_ID and WORLD_QUEUE_ID, the broker HTTPS origin
in WORLD_QUEUE_ORIGIN and a private mTLS directory in WORLD_QUEUE_CERT_DIR.
Bind a distinct broker identity for this world. Both options default off.

- WORLD_STATISTICS_ENABLED=1 publishes cumulative snapshots to
  player-statistics-world-ID. PV consumes them with PLAYER_STATISTICS_WORLDS
  set to the participating IDs. Keep the journeys table in backups.
- WORLD_RESET_ENABLED=1 consumes fixture-reset-world-ID from PV. Give only
  PV publish access. Turn on supports_reset in the PV registry last.
  A reset clears current-run records and preserves lifetime totals. A full
  account erasure removes both.

The requesting player closes the app and confirms in a private Natara DM.
Each immediate `fixture.reset.v1` job has a five-minute lifetime. The
worker waits for active gameplay and deletes only that PVID's local save
and mail grant rows. It commits a receipt for the job ID in the same
transaction. A lost acknowledgement cannot erase a new save on delivery
retry. Expired receipts are reclaimed on subsequent requests.

This operation leaves PV login, nickname, friends, platform mail and
other worlds intact. It does not sign the player out. Reopening the game
after completion creates a fresh save. Existing backups follow their
usual retention rules. Keep this option off on ordinary game servers.

## Frozen NPC accounts

Upgrade PV before running the roster tool. Use the matching PV revision
throughout the build. Existing roster accounts migrate automatically and
do not need reprovisioning. For a new installation, provision the roster
once per PV database. The isolated lab supplies its own contacts.

PV excludes synthetic accounts from nickname searches, suggestions and
new referrals across all worlds. Direct profile lookups still work. The
tool sets the internal operator note on creation and preserves edits.

| PVID | PV nickname | Role |
| --- | --- | --- |
| 2 | `[NPC]Aurora` | Snow Patrol leader |
| 3 | `[NPC]Birch` | North Star leader |
| 5, 6 | `[NPC]Cedar`, `[NPC]Flint` | Guild applicants |
| 810001–810010 | `[NPC]Ranger01` through `[NPC]Ranger10` | Snow Patrol members |
| 810011–810020 | `[NPC]Ranger11` through `[NPC]Ranger20` | North Star members |

The guild screen asks PV for the member IDs returned by the world.
These ordinary frozen accounts provide nicknames and PV's default portrait.
Only the tagged names are claimed. Existing nickname filters still apply.
Likes, blocking and friend requests follow normal PV rules. Requests remain
pending until cancelled or otherwise removed. No bot accepts them. Never
unfreeze or link these identities. They receive no login token, visit,
activity record or world save. Raw account totals include them.

### Build the one-time tool

The **PV operator** runs this step. Keep the platform database and storage
key on the trusted host. Never give either to a world owner or mount them
in the game container. Use a disposable source copy of the exact PV revision
running on that host. The command reuses PV's own storage and nickname code.
Use Go 1.27.4 and a PV revision with account kinds and operator notes.

From the game server root, with a sibling Platform-V clone and a POSIX shell:

```sh
set -eu
work=$(mktemp -d)
git -C ../platformv archive "${PV_REVISION:?Set PV_REVISION to the matching PV commit}" > "$work/pv.tar"
tar -xf "$work/pv.tar" -C "$work"
mkdir "$work/cmd/fixture-npcs" "$work/internal/fixturenpc"
cp internal/npc/roster.go "$work/internal/fixturenpc/"
cp integration/npc-accounts/main.go.txt "$work/cmd/fixture-npcs/main.go"
cp integration/npc-accounts/main_test.go.txt "$work/cmd/fixture-npcs/main_test.go"
(cd "$work" && go test -count=1 ./cmd/fixture-npcs &&
  CGO_ENABLED=0 go build -trimpath -o fixture-npcs ./cmd/fixture-npcs)
```

### Provision and verify

Initialize both databases with the matching services first. Keep player
traffic off during initial setup. Take a consistent backup. Run the binary
on the PV host under the database owner's UID. It needs read access to the
world database for the collision check. When hosting separately, coordinate
a check against an up-to-date, access-controlled copy on the trusted host.
Substitute your local paths.

```sh
set -- -db /path/to/accounts.db -world-db /path/to/world.db
"$work/fixture-npcs" "$@"
# Review the counts before the write. A fresh installation should have 24 missing.
"$work/fixture-npcs" "$@" -key-file /path/to/accounts-storage.key -apply
"$work/fixture-npcs" "$@"
```

Expect 24 existing and zero missing after the write. A conflicting name,
reserved ID, or existing world save stops provisioning. Never reclaim an
erased ID or overwrite a player. Resolve collisions in the source roster
and all corresponding game references first. The tool inserts all missing
accounts in one transaction and verifies frozen state through PV's account
reader. Repeating it preserves existing accounts and their social data.

Set `WORLD_NPC_PROFILES=true` for the game container after verification.
Recreate Fixture World and check Snow Patrol's details, leader portrait
and hunter list before joining. This switch enables the fixed NPC hunter
details in integrated mode. It never grants access to a player's save.
Rangers are permanent members, even before a player joins or registers
for Blitz. A platform with all 24 frozen identities needs no new accounts.
The tool checks for unexpected game sessions and creates none. It uses
the current PV schema, so run the matching PV upgrade before its preflight.

Ordinary friend progress still requires a PV-approved friendship and a
save in the same world. To roll back the world, disable the flag and
revert its image. Leave the PV identities frozen so existing references
continue to resolve.

## Boundaries to test before release

Each protected gameplay request uses one PV validation call with world context. Friend data is requested only on paths that need it. No X-Fixture
extensions or local display socket are used. The lobby uses PV VIP and
the local free balance. The lab purchase probe and local VIP tickets are
disabled. Platform Manda stays off. Deploy PV with the daily-veteran endpoint before this world. A valid daily
sign-in claim asks PV for 20 XP once per account per local reward day. The seven-goal bonus has its own independent 20 XP limit. Other worlds
can grant their own calendar items with zero additional XP. World resets
preserve PV XP and the last credited day. Existing balances are retained,
with no retroactive XP. If PV is unavailable, the item claim rolls back.
A successful PV credit survives a failed world commit and retries are safe.

Player detail accepts PV-approved public players with a current save and
leader in this world. Progress and friend-only actions still require an
accepted friendship. The frozen NPC roster needs both PV approval and the
explicit local opt-in.

### Village acceptance check

Use the integrated PV listener and its configured summary URL. The isolated
guest lab uses a different social contract. Confirm a new non-friend with a
representative hunter appears in suggestions, then check their leader and
outfit. Repeat after a block in either direction and after a world reset.
A cached character may persist until the client rebuilds the pool. Check
again after a fresh login. Keep the same player in another world to confirm
that a save there cannot qualify them here.

The private summary handler also accepts a batch of up to 100 candidate IDs.
It returns only IDs with valid local saves and representative hunters.
This call shares the existing PV mTLS identity and never creates a save.
Game Chat presence is pending. PV currently ranks candidates by world visit
time. The client controls which cached profiles walk through the village.

The mission list uses the fallback photo. NPCs, guilds, arena and multiplayer
simulations remain fixtures. World mail supports `local_ap_coupon` for fuel
coupons and `FMD1` for free Manda. On claim, the quantity of `FMD1` increases
only this world's free balance. The wallet update and the unique grant
receipt commit together. Unknown items, overflow and missing saves reject
the whole grant. Check the balance after reconnecting if the client has
not refreshed its currency display.
The receiver is a source copy of PV pkg/mailgrant. Keep its wire format and
transaction semantics aligned on upgrades.

Confirm the real client can return after spending, switch worlds, render
missing friends, refresh inventory after redemption and resume after an
outage. No native acceptance is implied by the loopback tests.

## Stock equipment promotion

Configure Transport's `worlds` entry with the exact public hostname, PV registry ID and mTLS backend. Use the updated PV platform login adapter and give it the matching URI in PV's `transport_identities`. The session service needs `binding:platform` for the login adapter and `binding:world:ID` for each authorized game adapter, replacing ID with the decimal world number. The gateway must set the trusted Host. Omit `groups.game` to use the full catalog. The world table selects the backend, even for a single world.

The stock client omits `otp` on `/card_handler/RankUpEquipment`. After verifying the adapter certificate, the game forwards that operation and its opaque session alias to PV on this request only. This works immediately after a bound login, across replicas and after protected renewal. A cold exchange or pre-upgrade OTP without an association requires login for this operation. An explicit blank or invalid OTP fails. The game never stores an OTP or remembers the previous caller.

Deploy matching revisions together. Integrated readiness requires `validation_version: 3` in `world-ready`. PV serves `POST /internal/accounts/v1/resolve-player-context` for both OTP and session proofs. Account binding still needs a real login check. A missing alias produces the `missing_session_binding` category. Never log headers, OTPs or bindings.

## Private instance identifiers

Opening the world database assigns each existing save without a namespace a random 128-bit `instance_namespace` in one atomic update, including saves of inactive players. New saves get theirs on the first successful write. Deck slots, inventory IDs and the next allocation counter remain unchanged. The private reference consists of this namespace and the local instance number. A restored save keeps its namespace. A newly created save receives a fresh one. Gameplay responses and native requests retain the existing integer IDs. These references do not authenticate players or authorize mutations.

## Activity Supply

Players can collect 45 fuel once in each local window, from 08:00 to 12:00,
12:00 to 16:00, 16:00 to 20:00 and 20:00 to midnight. The end time belongs
to the next window. Missed deliveries expire. Each day starts with no
delivery until 08:00. The 28-day sign-in calendar, goals, allowances, Abyss
and Mirage resets follow that same local 08:00 boundary. Fight Club
seasons and Guild Blitz phases stay synchronized in UTC.

Deploy Platform-V first for the new `reward_day` field. Keep existing
day markers as high-water marks. On migration or moving west, an already
claimed date can delay the next claim until a later local date. Existing
Mirage runs keep the deadline set at enrollment. For mounted balance files
rename `first_hour_utc` to `first_hour_local` in markets.json, use 0 for
Rupee and 8 for Mirage, and include daily-goals.json and fishing.json.

Include [gem-gacha.json](../../config/balance/gem-gacha.json) in mounted
balance directories before starting the new server. Check the Jewel Mine
previews and result screens for a low-rank paid draw and mileage claim.
The stock client may still show fixed artwork for these pools.

An integrated world uses the current PV `world_context.activity_clock`.
PV supplies the offset for the native `GetExtra.local_time` gauge and
five absolute `boundaries_utc` timestamps. The world uses the latter for
eligibility, claims and the next refresh. Standalone games and accounts
without a zone use UTC. An expired clock cannot authorize a claim.

Zone changes take effect at the current schedule's next midnight.
Old saves keep their existing receipts. A repeated local date cannot
reopen claimed windows. A client already running through a zone or DST
change may need a new sign-in to refresh its gauge. The server rechecks
every claim. The separate public profile flag has no effect on timing.

The client shows the base fuel and the earned bonuses separately. The
server credits their sum. For example, a Guru 3 with a +4 guild benefit
receives 45 + 15 + 4 = 64 fuel. Four claims yield 256 fuel.

| Veteran tier | First XP threshold | Extra fuel per delivery |
| --- | ---: | ---: |
| Unranked | 0 | 0 |
| Beginner | 20 | 0 |
| Professional | 600 | 5 |
| Expert | 2,400 | 10 |
| Guru | 7,300 | 15 |
| Legendary | 21,900 | 20 |

Each tier has three [configured sub-ranks](../balance.md#veteran-progression). The same
bonus applies throughout that tier. In integrated mode PV supplies
`vip_exp`. A delivery never awards veteran XP. Only joined guild members
qualify for the guild bonus. See [guild benefits](../../config/balance/guild-benefits.json) for the contribution thresholds.

Edit [Veteran days](../../config/balance/veteran-days.json) to tune XP thresholds.
Each scheduled day now represents 40 XP. Existing PV balances are unchanged,
so some ranks and linked benefits can decrease when thresholds double.
The sign-in award remains 20 XP. The other 20 XP in the budget assumes a
separate daily goal completion award. The provisional daily summary still
pays rupees only. Verify both reward paths before advertising 40 XP per day.
The [reference generator](../../tools/activity-benefits.mjs) defines fuel per tier.
Regenerate the private tables with `py tools/reference.py` before upgrading
from the two-delivery version. Deploy the new tables with the server and
restart the client to refresh its references. Existing saves retain their
first two delivery receipts until midnight.

## Searching Hunter

The [ordinary search map](../../config/balance/hunter-search.json) follows the
30 portraits from the village to the summit. The server pairs each cruise area's `explore_id` in
`/reference/GetArea` with its configured hunter's search ID for the
progress-filtered Hunter List. It orders the
`/explore/GetRef` rows and numbers their display serials from 1 to 30.
Lapis keeps tutorial reference `017`. Joy precedes Locke at the turn.

For the guided Lapis battle, verify a save just after tutorial 37 step 0.
Select a recommended player even if Hunter Union is absent. The lesson
uses the client selection without granting access to another player's save.
Expect no Helium charge, 20 traces on victory and one Lapis after step 1. For an unfinished guided win recorded with ten traces, verify inventory reloads leave the balance unchanged. Win the guided replay and verify it supplies only the missing unlocked traces once. With eight remaining, expect twelve more. With twenty or more, expect no grant.
A rejected start can be retried from the same save after the update.
Check that a defeat permits another attempt and reopening the battle
after victory cannot pay twice. Ordinary Search and Abyss still require
an accepted friendship for a real helper.

The complete catalog still supplies recruitment and trace exchanges.
Existing exported tables work without regeneration.

After an update, restart the client to reload the map. A battle already
underway can finish before the next lobby entry. If its hunter has left
the map, entering the lobby abandons the unfinished battle so the player
can start missions again. Spent capsules stay spent. Helper use and target
limits follow the normal daily reset. The server never collects host
bonuses automatically. Past clears stay in the save and only current
targets appear on the map.

## Cruise stages

Regenerate the reference tables with `py tools/reference.py` and release
them with the matching World build. Have players restart the client so
a cached chest ID cannot refer to a different area. An existing save keeps
its stage IDs and claimed chest positions. The newly added areas start
unclaimed. No player reset is needed.

The area selector lists 50 destinations of ten stages each. Midgard
Snowfields is `Z001` (1–10), followed by Glacier (11–20) and Red Rock
(21–30). The client hides `Z000` and uses it for the tutorial. A guided
stage has its own map link but credits the same battle, stars and
first-clear drops as its regular counterpart. Stage 500 is the last
destination on `Z050`.

The [catalog generator](../../tools/expedition.mjs) extends the first
190 reference stages with 310 fixture encounters. The new regions reuse
existing scenery and enemy groups. Their names, strength and quantities
are provisional.

Each area has chests at 10, 20 and 30 stars. The first four areas preserve
the introductory rewards. Starting with area five, a seeded shuffle deals
supplies, materials and recruitment tickets from separate pools. Every
item in a pool appears before it is reshuffled. The first two tiers also
award Rupees. The third includes 30 free Manda. Everyone sees the same
preview for a given chest and each player can collect it once. Reopening
the map or restarting the service does not reroll it.

## Abyss Excavation

Regenerate the reference tables with `py tools/reference.py` before
starting World. Build 28010 uses **area type 3** and **area serials 0–4**
to place the markers. Each map needs its own background and eight stage
links numbered 1–8. The selector uses separate artwork. A wrong type or
serial can close the app when the player opens a map.

| Abyss | Opens on player days | Victory rewards |
| --- | --- | --- |
| Cryogenic | Sun, Mon, Thu | Broken Shell, Invincible Shell, Metron Crystal |
| Electric | Sun, Tue, Fri | Rusty Metal Piece, Unusual Metal Piece, Metron Crystal |
| Volcanic | Sun, Wed, Sat | Cold Flamestone, Scorching Flamestone, Metron Crystal |
| Golden | Sun, Mon, Wed, Fri | Withered Herb, Fruit-Bearing Herb, Rupees |
| Metron | Sun, Tue, Thu, Sat | Metron Fragment |

After 17 expedition clears, the client displays all five maps from
`/reference/GetAbyss`. Only open maps have counters in `/lobby/GetAbyss`.
Zero attempts on an open map shows the refill control. Each map tracks
its own attempts, stage clears and three chest claims. A battle started
before the reset can finish afterward. The last settlement can be retried
without granting its rewards again.

These are test settings. A win grants two of each distinct material.
Metron's three preview slots produce one fragment stack. Golden also
credits 7,500 to 60,000 rupees on victory. External abyss.json overrides
must include the eight `stage_rupees` amounts on Golden. Startup updates
the client stage reference without regenerating private files. Each map
defaults to one free entry and two paid resets per open day, plus one
reset at Guru 3 and above. Replace `entry_price_rupees` with `reset_prices`
on every map in external overrides. Verify both payment options, the shared
limit and the Missing Hunter Search retry display on a Guru 3 account.
Every battle costs 30 Fuel by default. A defeat returns both fuel and the entry
by default. Include defeat-refunds.json in any mounted balance directory.
It also controls the separate Cruise fuel refund.
Configure the [schedule, fuel cost, entry limits and reset prices](../balance.md#abyss-excavation)
per map. Include abyss.json when mounting an external balance directory. Chests
still require 3, 6 and 9 stars. The Sunday schedule is inferred from the
first weekday label. Enemy waves, quantities, costs and guaranteed drops
are provisional.

## Mirage Ruins

After 25 expedition clears, enter Mirage through Search. The client
reveals stages in groups of three. Floors 1-20 have three battles,
21-40 have six and 41-250 have nine. Build 28010 numbers the rows
and labels the final one LAST STAGE. Chest grades 1-3 select bronze,
silver and gold artwork. Grade zero leaves the center of the row empty.
Each third stage pays Mirage Fragments alongside the usual Rupees.
Only a successful claim advances the board.

Each attempt enrolls the strongest available copy of each hunter with
full HP. The main team supplies the initial formation. Fainted hunters
need first aid or a new attempt. A restart or weekly rotation preserves
the current encounter and its five ordered health values. A battle
issued by the older single-opponent fixture keeps that opponent through
settlement. The next stage uses the new lineups.

For a rematch after defeat, verify surviving enemies can heal up to 100%
and defeated slots stay at zero. A defeat should save the final health values
and return the same receipt on retry without unlocking a chest or daily credit.

The retry button becomes available at the next local 08:00 using the offset supplied
by PV, with UTC as the standalone fallback. The client counts 24 hours
from `begin_ltime`, so World projects the deadline into the client clock
and stores the actual start separately. An unfinished run survives the
deadline. Claim any outstanding victory before retrying.

`/mirage/GetNextFloor` previews a destination. Accept it with
`/mirage/GetInfo` using `reset=1, stay=0`, or restart the current floor
with `reset=1, stay=1`. Clearing the floor allows an unrestricted jump
toward the team's strength, at least one floor deeper until floor 250.
An unfinished floor offers a retreat bounded at floor 1. Moving grants
no rewards for skipped floors. The highest cleared floor remains on
record even after retreat.

The provisional target is the mean combat power of the strongest five
distinct eligible hunters (or all if fewer), divided by 75 and rounded
down. Teams rotate on Monday at 08:00 local time. Current Tips shows this week's and
next week's boosted hunters on a separate four-week cycle. The roster
order, 15% bonus, score conversion, opponent strength and rewards are
fixture choices in `internal/world/mirage_catalog.go`. Regenerate the
local reference data after updating.

## Guild Blitz schedule

Fixture World follows the weekly UTC schedule by default. Both Compose
files accept `WORLD_BLITZ_MODE=weekly` or an unset variable. The client
uses the dates from `/gvg/GetRef` to select the current phase.

| Starts (UTC) | Phase |
| --- | --- |
| Monday 00:00 | Preview of the new week |
| Wednesday 00:00 | Registration |
| Thursday 00:00 | Matching and automatic enrollment |
| Thursday 12:00 | Defense setup |
| Friday 12:00 | Attack |
| Sunday 12:00 | Score calculation |
| Sunday 13:00 | Results |
| Sunday 23:00 | Closed until Monday |

Joining a guild alone does not enroll a player. Confirm a team on
Wednesday or enable automatic participation before registration
closes. The next player request after Monday's rollover clears the
prior event and keeps the automatic participation preference.
Leaving the guild clears both.

For registration testing, set `WORLD_BLITZ_MODE=registration`.
Each calendar refresh pushes matching four weeks beyond the normal
cutoff. Entries stay in place across Mondays. The countdown can grow.
There is no automatic enrollment, deployment, combat or prize claim
while registration is held. Returning to weekly mode keeps the current
week's entries and expires older ones. After changing the setting,
recreate the world container and relaunch test clients to refresh
their cached dates.

Each built-in guild has 11 permanent members including its captain.
Joining brings the count to 12. Confirming a Blitz entry never changes
that count. Once the player has ten stage clears and a qualifying entry,
their guild fields the player and the first nine Rangers. Ranger10 or
Ranger20 sits out for the home team. The opposing guild fields all ten
Rangers. The captains stay out. Only participants contribute Blitz power,
defend camps and appear in the results. After the event closes the guild
members remain available for profile lookups. Player-created guilds do
not gain artificial members.

## Cruise dispatch cancellation

For an ordinary timed dispatch, an early `/mission/EndEntrust` ends the job.
The server uses elapsed time and the terms saved at dispatch start. Each
finished 150-second run earns its normal gold and experience. We treat a
partially finished run as unused and refund its fuel along with the queued
runs. For example, cancelling three runs after 151 seconds earns one run
and refunds two. No Manda is charged for cancelling.

The saved receipt releases the party and prevents another payout on retry.
A job finished by a skip or pass pays in full. The guided tutorial has its
own free skip and remains unchanged.

Client acceptance still needs a button test before and after the first
completed run. Check the displayed clear count, fuel, rewards and party
availability after returning to the lobby. In particular, the recovered
client count helper can display the full batch when zero rows have ended.

## Guild chat and fuel support

On the integrated Game Server set WORLD_GAME_CHAT_IDENTITY to the dedicated
Game Chat certificate URI (for example spiffe://local/game-chat). Trust its
issuer in client-ca.crt. This identity must differ from PV and Transport.
Set WORLD_QUEUE_ORIGIN and WORLD_QUEUE_ID to the configured broker and PV
world number. Grant the world worker consume on guild-fuel-N and publish
on guild-chat-N. Give Game Chat the reverse grants. Replace N in the names
and payload constraints. Use a separate world from Fixture World.

Set the matching Game Chat world's GuildURL to
https://game-server:9443/internal/world/v1/guild-membership with the actual
private DNS name covered by the server certificate. Keep the endpoint off
public ingress. The game must be admitting players. Without a chat identity,
the private lookup is closed and the original synthetic support mode remains.

Only joined saves qualify. Existing saves are indexed on startup. The two
built-in guilds share rooms among their real members even while the roster
screen is simulated. Private charter 13 gets one room per founder. NPCs
have no sockets. Only NPCs can currently be banished through the charter UI.
The membership removal path sends the old join token on departure and reset.
Account erasure relies on the separate Game Chat deletion job.

Fuel requests use the requester's last known PV offset and expire at local 08:00. Each player may request once per player
day. Up to five distinct guildmates can help once each. Help costs zero
fuel and grants 10 contribution. The requester receives
`WORLD_GUILD_FUEL_PER_HELP` (default 12, range 1–1000) immediately in
the saved balance, for 60 fuel at the default rate with all five slots filled.
See [balance evidence](../balance-evidence.md#guild-chat-fuel-requests).
Check the visible balance after refreshing the client.
Queue records carry display updates only. HTTP SupportFuel commits the
transfer and the event together. GetFuelRequests returns the current list.

Before public use test two joined players, a different guild, retries,
logout and rejoin, and expiration. Run go test ./internal/world -run
TestLiveGuild for the local save and queue contract checks.

## Cruise stage 500 and supplies

Winning stage 500 saves the victory, puts a non-expiring reward in the
Supply inbox, and makes stage 41 the next destination. Reaching the stage
on the map or losing the battle does not qualify. A retry of the same
victory cannot award a second parcel. Each new run can earn another.
Earlier saves continue from their current stage until the next stage 500 victory.

The title is “Congratulations on reaching Stage 500!” Each claim grants
one four-star Vincent, 200 Metron Fragments, two Metron Crystals,
500 Toolboxes and 50 Advanced Toolboxes. The separate Legendary 1 Vincent
reward stays independent. If the hunter roster is full, free a slot before
claiming. A failed claim leaves the entire parcel available.

Stages 1 through 40 retain their stars and chest claims. Areas 5 through 50 can
earn chests again. The previous run's chest claims remain available until
each threshold is reached again, including outstanding final chests and
older claim windows from the stage 11 and 400 loops. The server keeps prior
feature unlocks, hunter progress and the highest stage for major goals.
Verify the stage 41 map, unlocked activities, last chest and mixed supply
display on a stock client after deployment.

For Test with WORLD_CRUISE_PROFILE=playtest, verify the original tutorial
stats, stage 41 at 2,630, stage 465 at 11,473 and stage 500 at 11,550.
Check the 500 reward and return to 41. Switching back to Classic requires
recreating the world with the profile unset or set to classic. See
[profile selection](../balance.md#temporary-test-cruise-curve).

For Classic, check the opening tutorial and a multi-wave Cruise fight with the new
per-spawn monster IDs. At stage 465 verify the two beasts and Harley
appear in order, the preview shows 157,000 and the battle can finish.
Include stage-balance.json alongside cruise-power.json in any external
balance directory. For a [named profile](../balance.md#independent-server-profiles),
run the profile build and check, then mount its complete balance directory
as WORLD_BALANCE_DIR. Do not replace custom tables with Classic outputs.
The 157,000 check above applies to Classic. Check an Abyss fight for increasing enemy strength,
Lapis and a regular Search for wave scaling, and Mirage for the correct
stair count and retained damage after re-entry. Confirm the stock client
requests and renders the referenced monsters after an app restart.

## Catalog and team progression rollout

Ship the matching hunter-ranks.json with external balance directories.
Restart the client to refresh GetCard, GetCardBook, GetItem and GetLevel.
Back up the world before upgrading. Existing saves convert team XP on
their next successful action. An older binary would misread converted
XP and could discard exchange counters and gift receipts. Restore matching
data if rolling back. Check a previously capped team, the four revised
trace prices, a one-percent discovery increase and both Rupee shop payment methods.
The parcel title currently uses English. See the [localization TODO](../development.md#todo).
At Legendary 1 check the Supply indicator, Vincent portrait and zero-expiry
display. Verify that Vincent appears in inventory only after collection
and the parcel stays gone after reconnecting. Test Collect All with
a full roster and again with one free slot. Check Area 47 at 30 stars separately
from the stage 470 Major Goal.
