# Development plan

Fixture World remains the compatibility reference. This repository is where
we replace simulated outcomes with decisions based on saved player and world
state. Balance can change gradually as players test those decisions.

## First change to consider

Start with a single reward table, such as [daily sign-in supplies](../internal/world/login_supply.go).
Record the existing schedule in tests, then move the values into a versioned
data file. Preserve the current amounts, claim eligibility and response shape.
Validate item references and reject duplicate days before accepting the file.
Test a claim, a retry and a restart against a disposable save. A separate
balance change can adjust quantities later without touching the claim logic.

## Working through a subsystem

1. Identify which information comes from the client, Platform-V, game data
   and the world database. Record any assumptions about missing data.
2. Capture current behavior with a small test before changing it. Include
   failures such as missing inventory, double claims and interrupted writes.
3. Keep eligibility, consumption and grants in one transaction. Persist
   random outcomes that must survive retries. Decide what happens to an
   ongoing activity when its data changes.
4. Verify old saves still load. Document migrations and test them with
   synthetic records. Keep permanent progression distinct from test resets.
5. Review any tuning separately. Use the inherited values until there is
   evidence or an explicit decision to change them.

## Before admitting persistent players

Review the inherited reset worker, test grants, synthetic guild members,
simulated opponents and administrative permissions. The game server will
[upgrade Test in place](production/integrated.md). Test remains on world 1.
Keep the lab isolated and test backup and restore before cutover.

## Keeping compatibility

Use the [API guide](https://github.com/The-Blustone-Revival-Project/Online-Services)
and client observations together. When a shared compatibility defect appears,
test it in both projects and port the smallest relevant fix. Keep each
repository independently buildable. See [setup](setup.md) for local inputs.

## TODO

- [ ] Localize the Legendary 1 Vincent supply parcel using the player's game
  language. Platform-V stores the login language for chat, but the current
  `resolve-player-context` response omits it. Lobby entry and special inbox
  refresh supply no language field. Expose the authenticated player's game
  language in the existing PV response and pass it through Game Server
  identity. Render the title when listing the parcel, with English fallback
  for an unknown or absent preference. Never infer language from the flag.
  Test English, Korean, Japanese, Simplified Chinese and Traditional Chinese.
  Change language with a pending gift, verify that lobby and inbox show the
  new title with the same ID, and confirm a single claim across languages.
