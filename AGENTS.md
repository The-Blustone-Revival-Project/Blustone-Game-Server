# Blustone Game Server

Read README.md, docs/development.md and docs/setup.md first.
This repository evolves independently from the published Fixture World.
Keep changes here unless the request explicitly includes a sibling project.

- Replace simulations incrementally. Preserve existing balance until a tuning
  change is requested. Document provisional values and test the rules separately.
- Preserve client contracts, Platform-V ownership and save compatibility.
  Use synthetic players for testing. Never use live credentials or production data.
- Keep generated tables, private notes, client files and secrets out of Git.
  Do not import private research history.
- Run go test ./... and go vet ./... for Go changes. Report skipped coverage.
  Full gameplay checks require the local references described in docs/setup.md.
- Test is permanent. Upgrade world 1 in place, preserving identity, saves and resets. See docs/production/integrated.md.
- Use only the game server lab project. Check loopback ports before launch.
  Never stop another lab to free a port without permission.
