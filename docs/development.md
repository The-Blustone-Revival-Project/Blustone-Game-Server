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
simulated opponents and administrative permissions. Assign a distinct world
identity and storage. Exercise backup and restore before promising continuity.
The inherited pilot configuration is an example for testing.

## Keeping compatibility

Use the [API guide](https://github.com/The-Blustone-Revival-Project/Online-Services)
and client observations together. When a shared compatibility defect appears,
test it in both projects and port the smallest relevant fix. Keep each
repository independently buildable. See [setup](setup.md) for local inputs.
