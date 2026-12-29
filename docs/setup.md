# Running Blustone Game Server

The server supports two profiles. The isolated lab uses synthetic guests
on world 4. The [integrated pilot](production/integrated.md) uses the existing
Test record on world 1, a different database and separately issued identities.
Keep each profile's credentials and volumes separate.

## Generate reference data

The tested exporter uses Windows, PowerShell 7, Python 3.11 or later with
the Windows Python launcher, Node.js 24 and Git. It reads the base APK
locally, checks package hashes and exports reference tables and event
images under `.local/reference`. Keep that directory private.

1. Obtain a compatible Blustone 2.8.0.1 base APK containing the bundled
   resources. Supply the APK file itself, outside the repository.
2. Check out [Blustone-Server](https://github.com/The-Blustone-Revival-Project/Blustone-Server)
   at the community_server commit in [sources.lock.json](../references/sources.lock.json).
   The exporter checks the revision before loading its reference modules.
3. From the Blustone Game Server root, substitute your own paths below.

```powershell
$env:FIXTURE_APK = 'C:\Games\Blustone\base.apk'
$env:FIXTURE_COMMUNITY = 'C:\Projects\Blustone-Server'
py tools/reference.py
$env:FIXTURE_REQUIRE_REFERENCE = '1'
go test -count=1 ./...
```

**Skill Training** reads the static English `skill.name` and `skill.desc`
from `/reference/GetCard`. Regenerate and ship the private `GetCard.json`
with the next release. A binary-only rollout leaves the old blanks in place.
The exporter matches the full card ID (including awakening suffix) and skill
type to the pinned LevelDB exports. It skips cost and trigger rows and
summarizes effects without formula placeholders. Numeric previews still
come from the existing combat data. Trainers and tickets have no skills.

The original English training screenshot confirms Teddy Bomber's first
title and description. Other missing descriptions are mechanical summaries
from `SKILL_REF`, with `SKILL_TAG` and `TAG_REF` titles replacing numbered
placeholders. These are approximations, not verified original flavor text.
Check the text box fit and line wrapping on a stock client after updating.

An optional `FIXTURE_LAYOUTS` directory can contain extracted language
layouts under `{KO,EN,JA,SC,TC}/SR_REWARD`. The Supply quiz stays disabled
unless the exporter verifies the required controls across all five layouts.

A missing or mismatched package stops generation. Correct the input and
rerun the exporter. Never mix tables from different client builds. The
strict test flag makes a missing directory an error, including in automation.

## Run the isolated lab

This lab has its own Compose project, images and volumes. It uses the same
loopback ports as Fixture World. Run only one lab at a time. Generate fresh
lab credentials here and keep each server's database separate.

Use Docker Desktop with Linux containers, Compose v2 with additional build
contexts, Go 1.27.4 and Python's cryptography package (42 or later). The
Compose build expects these sibling directory names. Clone this project as
`blustone-game-server` even if its GitHub repository name differs.

| Checkout | Directory |
| --- | --- |
| Blustone Game Server | `blustone-game-server` |
| [Platform-V](https://github.com/The-Blustone-Revival-Project/Platform-V) | `platformv` |
| [Transport](https://github.com/The-Blustone-Revival-Project/Transport-Services) | `blustone-transport` |

Use clean companion checkouts at the lab revisions in the source record.
The lab image applies its guest-only extensions inside Docker. Keep it
isolated from live services. Use a disposable client configured for the lab.

```powershell
py -m pip install "cryptography>=42"
./tools/Initialize-Lab.ps1
./tools/lab.ps1 up
./tools/lab.ps1 smoke
./tools/lab.ps1 wire-smoke
./tools/lab.ps1 status
```

The Windows gateway is `http://127.0.0.1:18180`. BlueStacks Pie64 uses
`http://10.0.2.2:18180`. The private service links use mTLS. The game
uses HTTP at the client boundary. Restrict the listener to the test host.

Check `http://127.0.0.1:18185/healthz` for World liveness. Lab readiness
deliberately returns 503 to prevent accidental admission. The gateway's
readiness check measures Transport separately. The wire smoke test uses
one adapter twice and checks the diagnostic exchange only.

Use `./tools/lab.ps1 stop` to retain saves. Development certificates expire
after seven days. Preserve storage keys when renewing certificates. Never
commit the contents of `.secrets` or `.local`.
