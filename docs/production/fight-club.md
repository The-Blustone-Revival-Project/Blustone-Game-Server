# Fight Club rollout

Candidate for the integrated world. See [rules and evidence](../fight-club.md) for player-facing decisions. Rankings work independently. The reporting cutover and optional cumulative victory event require the coordinated components below.

## Reporting cutover and optional event

1. Back up the world and PV. Stop the old publisher, let PV drain its queue, then remove the obsolete statistics grants and configuration. Install Queue's gameplay contracts and subscriptions with the real identity and world number. World 4 in the sample is synthetic. Test is world 1.
2. Set PLAYER_STATISTICS_WORLDS on updated PV and WORLD_GAMEPLAY_ENABLED=1 on the world. Retain journeys, gameplay_cutover, gameplay_outbox and the FC tables together. On first upgrade existing records produce a progress baseline, never historical battle wins. Each revision carries its private My Page projection. Each real settled attack additionally carries battle ID, season, UTC settlement time, win or loss and revenge flag. No ranking index publishes events. Watch outbox size and oldest due row, and dead letters on each destination.
3. Configure only the My Page and Fight Club validation subscriptions. The broker strips private progress from the battle copy. If no event is planned, omit the second subscription instead of accumulating unconsumed attacks. Enable it before the first eligible battle. Start a single private fulfillment instance per participating world with an approved budget, operator DM recipient and fresh event ledger. Grant it consume on battles-world-N, claims-world-N and grant-results-N and publish on supply-world-N and notification. The event identity may publish only claims-world-N.
4. Set WORLD_SUPPLIES_ENABLED=1 with a 168h lifetime. Deploy the Natara pause template, device-bound Transport routes, PV and the private WebView per their instructions. After verification set FIGHT_ACCOUNT_ORIGIN (HTTPS account origin served through Transport), FIGHT_EVENT_START and FIGHT_EVENT_END (RFC3339 inclusive start, exclusive end). Match the event and fulfillment windows. Set at least one of FIGHT_EVENT_ICON (trusted HTTPS square PNG for the village) and FIGHT_BANNER_IMAGE (trusted HTTPS 640x280 image for the front banner). Leave all five unset to disable both entry points. Keep query strings out of logs.
5. Reconcile the claim receipt and grant ID in fulfillment against event_grants in the game database. A supply acknowledgement is not player collection. The game stores campaign ID, installation and collection timestamps independently of campaign cleanup. If a player has been erased no new parcel is created. During rollback hide the banner and stop issuance first. Preserve both ledgers, pending jobs and outbox. Do not restore only one component or replay currency by hand.

## Village web event button

The village uses the top-level `ret_data.web_event` array from
`/lobby/Enter`. A row contains numeric `order`, `begin_utc` and `end_utc`
(Unix seconds for the times), plus `icon_url` and `target_url`. Send an
empty array to clear the marker on the next entry. The native client
formats the fixed `/web/fight-club?web_token=%s` URL with its web login
token. No token belongs in the image URL or game response.

The recovered MAIN_ICON layout has five shared right-side buttons,
110 by 110 units on a 95-unit pitch. Start with a transparent square
icon and keep visible artwork inside roughly 90 units. The client
assigns the actual position alongside built-in events.

1. With a synthetic account that has cleared n_01_10, cold start during
   the event before opening My Page. Verify that the button appears,
   the icon loads over HTTPS and the other shortcuts remain usable.
   MakeEventBadge returns early if GetWebLoginToken is empty. If missing,
   compare with a return to the village after opening My Page and check
   whether /pv_account/get_token ran. Never record token values.
2. Tap the icon, check that the native WebView shows the correct player's
   progress and reopen after ten minutes. Check a claim and its receipt.
3. Re-enter the lobby after expiry and verify the button disappears.
   Check the front banner independently if both images are configured.

## Account lifecycle checks before enabling the banner

- Install the Event and Fulfillment queue contracts and independent
  consumer permissions. Use world 1 for Test in place of example world 4.
  Mount separate PRIVACY_PV_ORIGIN, PRIVACY_PV_CA, PRIVACY_PV_CERT and
  PRIVACY_PV_KEY settings on each worker. Add both roles to PV's
  SERVICE_MESSAGES_CONFIG_FILE with exports and erasures enabled.
- Use a synthetic account to verify the signed archive has the world's
  fight_club section, both Service-event and Service-fulfillment folders,
  and no opposing player IDs in Fight Club records. Check separate deletion
  receipts for all three. The rank process owns no durable player data.
- Keep erased_players with the world database. Erasure invalidates the
  ranking generation and blocks stale first-save requests. A gameplay
  reset remains independent. Check a delayed battle and grant after
  erasure and verify they do not restore data or replenish the budget.
- Reconcile old deletions before permitting replay after restore. Never
  run a privacy worker against a different ledger on the same queue.

## Components and persistence

The integrated Game Server owns authentication, defense publication, rival offers, reservations, scoring, friend authorization, weekly prizes, history and balance changes. The offline lab retains its isolated training fixtures. The integrated executable always uses real standings. Omitting the index only switches ranking queries to SQL.

One SQLite database per world, one writer. Keep the database and WAL on a local filesystem with reliable locking. Eight query-only connections can serve current, personal, friend and previous rankings in parallel after authentication. Each page reads a single committed snapshot. Each successful battle changes its reservation, score, save, goal and statistics together. The attacker sees a frozen opponent during the battle. Defense records show the attacker's currently published defense for revenge. A reservation does not require the other player to stay connected.

| Table | Purpose |
| --- | --- |
| fc_seasons | World-local week, immutable carry percentage for that week, closed status and opaque generation |
| fc_scores | One row per participant per week, score ordering key, win/loss totals, public summary, final placement and claim marker |
| fc_defenses | Latest published defense per participant, including equipped gems and collection bonuses |
| fc_battles | Unique battle ID, participants, timing, revenge link, outcome and score delta. The temporary defender snapshot is cleared at settlement or expiry. |

Account erasure and Test resets remove the participant's rows, including battles involving them. Archived ranks of other players remain frozen. A canceled reservation returns its invitation on the next successful player sync. The existing save export includes the player's personal Club state. The new shared tables are outside the save export.

The [ranking service](https://github.com/The-Blustone-Revival-Project/Blustone-Fight-Club/tree/501440d5cf63b4b7cff2a3cf7abcf69cbc044ef5) holds only player ID, points and time. It accepts no client traffic. The private Unix socket belongs to UID 65532. Never share the socket volume between worlds. Current-generation reads use the index. A timeout, missing service or version mismatch falls back to SQL. New rank keys use a new random generation inside the score transaction. If a transaction rolls back, its version cannot be selected by a committed reader.

Recovery reads the current standings in batches and checks the generation again before publishing. Continuous writes can delay a full rebuild. Allow a quieter period to warm a large cold index. The 3-million-entry microbenchmark covers the in-memory index, not throughput of the single writer, recovery, native payloads or end-of-season SQL. Load-test these separately before scaling. Closing a season ranks all participants in a single write transaction. Large rollovers can stall other writes. Monitor disk, WAL growth, memory, CPU and transaction latency.

## Local capacity check

A local file-backed SQLite trial using synthetic standings took 1.04 seconds
to close and carry 100,000 entries and 46.85 seconds at 3,000,000 entries.
Both trials checked every carried score, reset win counter and unique final
placement. No traffic, player saves, open battles or remote database were
part of this timing. The three-million run is reproducible with
`go test -tags clubscale ./internal/world -run '^TestLiveClubScale$' -v -count=1`.
Use a disposable development machine with several GB of free disk.

At that scale, a single synchronous weekly transaction is too long for
uninterrupted gameplay. Before admitting a population of that size, move
settlement off the request writer or schedule maintenance. Do not extrapolate
these timings to the Test host.

## Prepare without starting services

Use these steps on the candidate branch with the ordinary private reference directory. Pin the partner repository to the tested commit. The example only checks and builds.

```sh
git clone https://github.com/The-Blustone-Revival-Project/Blustone-Fight-Club.git ../Blustone-Fight-Club
export WORLD_CLUB_SOURCE="$(cd ../Blustone-Fight-Club && pwd)"
git -C "$WORLD_CLUB_SOURCE" checkout --detach 501440d5cf63b4b7cff2a3cf7abcf69cbc044ef5
tools_dir="$(mktemp -d)"
(cd "$WORLD_CLUB_SOURCE" && go vet ./... && go test -race ./... && go build -o "$tools_dir/club" .)
export CLUB_TEST_BINARY="$tools_dir/club" FIXTURE_REQUIRE_REFERENCE=1
go vet ./...
go test ./...
go test -race ./internal/world -run TestLiveClub -count=1
docker compose -f compose.integrated.yaml -f compose.fight-club.yaml config --quiet
docker compose -f compose.integrated.yaml -f compose.fight-club.yaml build
```

Supply WORLD_ID and the existing production environment as described in [integration](integrated.md). The optional overlay adds a network-isolated container and the socket mount. For other orchestrators mount the same private directory writable to the index and read-only to the game. Set WORLD_CLUB_SOCKET to /run/club/rank.sock. WORLD_CLUB_CARRY_PERCENT accepts integers from 0 through 100, default 90. It is stored when each season is created. A mid-season configuration change first affects the close of the next newly created season.

## Authorized rollout checklist

1. Check UTC clock synchronization and choose a quiet window. Disable admission and drain requests. Stop writers and take a restorable SQLite backup including any outstanding WAL. Preserve world ID, volume and existing secrets.
2. Use the new game binary with the paired index. Startup adds tables and indexes, enables WAL for the integrated file database, and rolls missed weeks forward. Never run the old and new writers together. The simulated score is discarded on first successful sync. No bulk import of NPC standings is required.
3. Verify service health and look for fight_club_index_restored after opening rankings. Investigate fight_club_index_unavailable, fight_club_index_rejected, fight_club_rollover_failed or save transaction errors. An empty world can legitimately have no index snapshot until registration.
4. With test accounts, check one-player empty matchmaking, a second registration, paid refresh with and without an alternative, friendly play, comments, a changed defense during battle, relaunch, and a win and loss. Inspect chip, points, invitation, daily goal, defense notification and revenge behavior on both devices.
5. On an isolated clock-controlled database verify cutoff refusal, refund on RefreshFuel and reconnect, a previous-season page, exactly one payout per eligible season and 90% carry. Never advance a shared production clock. Check that the client tolerates the empty rival list and shows refunded invitations correctly.
6. Resume admission only after the client checks. If the index fails, use SQL alone. For a full rollback before reopening, restore the pre-upgrade database and previous game image together. After live play has resumed, preserve new saves and reconcile results before any restore.

The original client reports the outcome. Server checks bind the participant, target, revenge mode, reservation, result shape, deadline and one-time settlement. They do not simulate combat. The client omits a battle ID on completion, so identical delayed results across separate starts against the same target cannot always be distinguished. Monitor unusual outcomes before treating this as a high-stakes competition.
