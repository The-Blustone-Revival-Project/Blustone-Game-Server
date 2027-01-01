# Fixture World diagnostics

Both listeners emit one JSON `world_request` event on completion. There is no
sampling or retry deduplication. Request IDs are random per attempt and returned
in `X-World-Request-ID`. Timestamps record completion. Use elapsed_ms to
estimate start time. The IDs do not identify players or link separate attempts.

## Capture the manifest experiment

Keep port 8100 behind the content gateway. Forward **all** matching paths to
that listener with caching, negative caching, redirects and rewrites disabled.
The lab Caddyfile does this for reslist prefixes, .list, .manifest and .pkg
suffixes, including case variants and nested names. Both root paths
/reslist_28010.list and /reslist_1634804.list serve the same ten-byte 28010 header.
Keep the requested filename in logs. Other manifest paths return 404.

A manifest event gives the filename, revision when numeric, known flag, root
flag, method, range, HTTP status, body bytes written, elapsed time and completion
state. A repeated request gets its own event. HEAD reports zero body bytes.
An unexpected single range can produce 416. A successful write cannot prove
that the device applied a resource or even received the response.

Collect the current lab container's Docker logs before rotation or recreation.
Run from the repository root in PowerShell. For integrated mode add
`-f compose.integrated.yaml` after `docker compose`.

```powershell
$events = docker compose logs --since 30m --no-log-prefix --no-color fixture-world
$events | python tools/request_report.py
$events | python tools/request_report.py --manifests | Set-Content -Encoding utf8 .local/manifest-attempts.jsonl
```

The summary groups filename, path fingerprint and status, counts failures and
calculates p95 latency per request type. The JSON Lines export preserves every
manifest attempt in input order. Compare clean, returning 28010 and returning
1634804 runs in separate windows. Record the first failed operation after each
404 and whether the next startup stage succeeds. Avoid inferring that adjacent
requests on a shared server came from one client.

## Read game failures

Check result_code even for HTTP 200. Code 1 indicates success. Review failure
for credential, PV availability, friend lookup and save transaction failures.
A rejected operation can include a fixed game-rule reason. Unknown operations
return 501. See validation_ms for the combined credential and context calls,
transaction_ms for the local save and gameplay work, and elapsed_ms for total
handler time. Tutorial fields describe attempts. Verify result_code before
counting progress. Readiness, mail, summaries and content use separate kinds.

## Fight Club and rewards

Import [the Fight Club dashboard](../analytics/fight-club.json) with the
shared Loki source. The integrated game process, ranking server, live
event API and fulfillment worker each emit one aggregate JSON window per
minute, including idle periods. There is no new listener or synthetic
ranking traffic. An unfinished minute can be lost on restart. The shared
collector accepts the three additional service names `fight-club`,
`fight-club-event` and `fulfillment` in the same Compose project with
`observability.collect=true`. Only summary rows pass for those processes.
Use a separate Loki scope for each world. The dashboard aggregates one
world and its event workers.

- Check summary coverage first. Expect about three samples per active
  process in three minutes. Zero means missing telemetry. Index enabled
  reports configuration, even while the socket is unreachable.
- The game measures successful and fallback rank and page lookups, not
  player requests. Fallback share is fallbacks divided by hits plus
  fallbacks over five minutes. Idle periods have no percentage.
  DirectSQL means no index configured. Score updates and recovery probes
  do not enter the percentage. SQLite remains authoritative for writes.
- NearDeadline counts successful lookups taking at least 60 ms of the
  80 ms budget. Compare peak game read latency with rank process latency
  and concurrent requests. MaxSQLMS measures the subsequent SQL path.
  Inspect timeouts, unavailable sockets and the five-second retry cooldown
  separately. Invalid responses and other HTTP failures indicate protocol
  or service trouble.
- A conflict can be normal at startup. Persistent conflicts, missed score
  updates or repeated superseded restores suggest the index cannot converge
  on the committed generation. The ranking process includes probes in its
  own read count. Its Ready flag means a snapshot has loaded, not that
  it is current.
- Event counters cover authenticated page and claim operations. Queued
  means a broker receipt was saved. Fulfillment counts acknowledged jobs,
  including redeliveries. Unsent grants await submission and in-flight
  grants await a completion receipt. Neither proves player collection.
  Investigate a rising oldest age, retries, or a pause before resuming
  distribution. GaugeError means the ledger read failed and its gauges
  show -1.

## Optional shared Grafana and Loki

1. Use [the shared overlay](../compose.analytics.shared.yaml) with either
   base Compose file. Set MONITORING_NETWORK, WORLD_LOKI_PUSH_URL and DOCKER_GID
   for the existing private monitoring network. The collector needs the Docker
   socket. Treat that permission as privileged even when mounted read-only.
2. Review the combined configuration before enabling the analytics profile.
   For example, run `docker compose -f compose.integrated.yaml -f compose.analytics.shared.yaml --profile analytics config --quiet`.
   Apply both files together with the profile when starting the pilot. This
   labels Fixture World and starts world-alloy. Avoid a second collector for
   the same container.
3. Import [the dashboard](../analytics/fixture-world.json) in Grafana, selecting
   the shared Loki data source. The dashboard includes traffic, application
   failures, slow responses, tutorial activity, callbacks and raw manifest
   events. Filter by instance in Explore when comparing deployments.
4. Confirm collection by requesting a unique, nonexistent manifest once.
   Verify its 404 and request ID in Docker and Loki. Check the current header
   separately. A zero dashboard count alone never establishes reachability.

```logql
{job="blustone-fixture-world",service_name="fixture-world"} |= `"kind":"manifest"` | json | known="false"
```

Keep filenames and request IDs out of indexed labels. Filenames are limited
to 128 ASCII letters, digits, periods, underscores and hyphens. Other names
are redacted with a stable truncated SHA-256 path fingerprint. Only conventional
single byte ranges are retained. The recorder omits IPs, query strings, form
values, cookies, user agents, credentials and response bodies. Treat paths
as untrusted and keep reports private. Docker rotation caps lab logs at two
5 MB files and integrated logs at four 10 MB files. Shared Loki retention
is controlled by its operator.

Requests satisfied from device or edge caches, blocked upstream, routed to
another service, or interrupted by process termination before completion can
be absent. Grafana log views also have row limits. Preserve the local export
for experiments. This instrumentation covers the World boundary only.

## Stock client acceptance

Record the package, build, CPU ABI, assertion behavior and the last server
request separately. A stock 28010 ARM64 installation can be checked by
comparing the SHA-256 of its installed base APK and ARM64 split with the
corresponding files in the original XAPK. Keep the client and saves intact.

The ARMv7 instrumented build used in the early walkthrough suppresses the
empty-value assertion in GMLevelDB::Put. A completed battle there does not
verify that a stock client can persist the start response. Recheck on stock
after changes to stage admission, reward previews or replay handling. Other
instrumented builds may have different settings.

- After prologue 0/5, the name prompt reports Airport 1/0 on completion.
  With `nickname_confirm=1` the client skips that prompt and can start at
  1/1. A displayed nickname alone does not establish confirmation. Accept
  either sequence. Recording 1/0 with 1/1 only advances world tutorial
  progress. PV owns nickname confirmation. Check that steps 2 and 3 follow
  in order and duplicate reports preserve progress.
- On /mission/Start the native callback writes mission.item to local storage
  before transitioning to battle. It needs a nonempty string, even for no
  drops ("[]"). The fixture encodes potential drops as a JSON string of
  item IDs, one per unit. The client converts each element to text and counts
  entries. This quantity convention is a fixture assumption. The first-clear
  marker belongs to completion. No first-clear-only item rule is assumed.
  Gold and both experience fields use the reserved stage terms. Rewards are
  applied on a successful /mission/Complete only.
- For an existing reservation repeat the same stage and deck. Verify the
  preview, battle ID and AP debit survive a restart. A successful HTTP
  response alone cannot confirm the client made it into combat. Record
  actual combat entry, settlement and any subsequent assertion separately.

## Hunter recruitment

The recruitment panels in [the Grafana dashboard](../analytics/fixture-world.json)
use the selected time range. Each committed hunter grant produces one
`hunter_recruited` event. The event contains the hunter reference, starting
stars, duplicate status, source, ticket type, bundle size, one-based slot,
bonus flag and free Manda charge. It has no player, request or instance ID.

A 300-Manda bundle produces eleven events. Count slot one for transactions.
Only that slot carries the cost. A duplicate means the hunter was in the book
before that slot, even if first acquired earlier in the same transaction.

| Panel scope | Included outcomes |
| --- | --- |
| Standard draws | Ordinary Manda and GC2 or GC10 ticket slots |
| Bonus hunters | Final slot in a 10+1 bundle |
| Ticket types | Hunters granted by draw and selection tickets |
| All recruits | All of the above plus fixed-rank, tutorial, timed event and daily hunter grants |

The source field distinguishes `manda`, `ticket`, `selection`, `tutorial`,
`event` and `daily`. Manda spent is gross, including tutorial charges.
Skin, jewel and trace draws do not grant hunters directly. Mileage tickets
count only when redeemed. The top ten chart uses stable hunter references.
The current sequence is deterministic. Observed frequencies include player
choices and guaranteed results and cannot establish drop probabilities.

Rejected requests, rolled-back changes and tutorial replays that grant
nothing emit no outcomes. A repeat that commits another purchase counts
again. Logs are best effort after commit and subject to collector outages
and retention. Use saved inventory for reconciliation.

### Android Back during a 10+1 reveal

Use an isolated lab account with room for at least 22 more hunters. The
following steps can spend a second ticket or another 300 Manda.

1. Start with three GC10 tickets in one stack. Recruit once, reveal a card
   and open its info button. From **See Details**, tap the in-game arrow,
   then **Okay** on **Recruited**. Verify the same partial grid returns
   and only one request reached `/shop/GachaPremium`.
2. Open the portrait again. Send a short Android Back press while
   **Recruited** is visible. Check for the opening movie and another
   request. Opening details and locking a hunter are both optional.
3. Compare with **Reveal All** followed by **One more time!**. This goes
   directly to the next grid. Repeat with Manda and with a single ticket.
   Check the persisted roster, payment, locks and mileage after reconnect.

In BlueStacks the short press could restart the purchase. With tickets the
roster went from 3 to 14 to 25. With Manda the second draw cost another
300. With no ticket left the extra request failed and the first grant
remained. A longer press returned to the grid in one trial. Timing is a
suspected factor. Use the on-screen controls for the workaround.

The two navigation paths can produce identical request bodies. In an
isolated Transport replay experiment, Back and then an explicit repeat
both hit the same cached Manda response. There was no intervening game
request. A blanket cache can show old cards as a new purchase. Splitting
three coupons into individual inventory rows also failed the test. The
client offered a Manda repeat with two coupons still in the save.

A fix should consume the purchase intent once and restore the existing
result on scene re-entry. Only a deliberate repeat should create a new
intent. Verify both payment paths, including a last ticket, partial reveals
and rapid Back presses. A server-only fallback that limits each visit to
one bundle would also affect the explicit repeat button.

#### Empty result experiment

In two BlueStacks trials, the first 10+1 used one of two stacked GC10
tickets. Only the second request received a synthetic success response
with `result_code=1`, `cnt=11`, empty `card` and `consumed_inst_list` arrays,
zero cost and grants, and unchanged balances and mileage.

| Trigger for second request | Destination |
| --- | --- |
| Short Android Back from the portrait during a partial reveal | Recruit Hunters |
| One more time! after Reveal All | Village |

Both paths displayed “Network communication is not stable. Please try
again. (1)” and discarded the reveal screen. The saved hunter IDs, ticket
count, Manda, mileage and recruitment count stayed unchanged on the
second request. An empty success cannot resume a reveal. These trials
used ticket purchases only.

#### First response and slingshot experiment

The client records the purchase instruction before sending the draw.
On success it builds a separate result record with its own navigation
counts. The premium response parser exposes no field for changing those
counts or clearing the purchase instruction. Returning to the lottery
screen can therefore start the same purchase again.

In a BlueStacks Android 9 lab with client 2.8.0.1, supplying nonzero
`bonus` entries for levels 1 and 2 in `/reference/GetGacha` restored the
slingshot interaction for a 300-Manda bundle. Values 1 and 2 were probes
only. The experiment did not establish historical amounts or award rules.

- GC10 still skipped the slingshot. Android Back from the first revealed
  portrait spent the second ticket and raised the roster from 25 to 36.
- After the Manda draw, Back reopened the slingshot. Repeated Back presses
  did not dismiss it. No new request arrived until another launch, which
  spent 300 more Manda (1,500 to 1,200) and raised the roster from 47 to 58.

Neither path restored the partial grid. Do not rely on bonus settings to
prevent repeat charges.

In the same client the card information button covers the revealed card.
The visible information symbol is a separate sprite. Tapping the center
of a revealed card without a visible symbol still opened its portrait.
Hiding the symbol alone would leave this route available.

## 10+1 repeat purchase protection

A successful premium bundle sets a persistent per-player flag. Until the
same player calls `/shop/GetGachaEventRef2`, further 10+1 requests return
success with empty card and consumption lists and zero cost. Look for
`draw_blocked_by_reveal=true` in request diagnostics. An inventory refresh
or period lookup alone leaves the flag set. Single draws are unchanged.

The menu fetch is a proxy for leaving the reveal. The server cannot tell
Android Back from an intentional "One more time!" purchase. Advise players
to choose Okay and start another bundle from Recruit Hunters.

Verified with the same BlueStacks client after adding protection:

- Back from the first portrait triggered a blocked request, a brief network
  warning and a menu refresh. The roster stayed at 25 and the second ticket
  remained available. Buying from the menu then added exactly 11 hunters.
- With no tickets left, "One more time!" showed a warning and returned to
  the village. The balance stayed at 1,800 Manda and the roster at 36.
  Reopening Recruit Hunters cleared the flag.
