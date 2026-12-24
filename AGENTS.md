# Working in this repository

## Android

- Build and test the phone app (`mygo/phone`) in GitHub Actions
  (`.github/workflows/phone.yml`), not on this machine: no local Gradle builds,
  no local emulator. Its Go tests (`go test ./phone/...`) run anywhere.

## Interface

- Every change to a frontend (the desktop application, the phone app, the web
  interface and the gateway pages) follows Material 3 Expressive: its icons
  (from `shared/icons.json`), its shapes, and its transitions (springs; a part
  that opens or closes animates, as the collapsible parts do). Change the three
  frontends together where they show the same thing, and update the tests that
  count what they show instead of leaving the change out for the size of it.
- Check how a screen looks: `VFOX_PLUS_SNAPSHOTS=DIR VFOX_PLUS_CENSUS=DIR go test
  ./ui -run 'TestTheScreensAreWithinTheBudgets/NAME'` (from `mygo`) writes its
  pictures, and the budgets of the design system (at most 3 sentences of eight
  words, and so on) fail a screen that says too much.

## Go tests

- The Go modules live in `mygo/` and `shared/tooling/`, not at the root. From
  the repository root, run `go -C mygo test ./...` and
  `go -C shared/tooling test ./...`; a bare `go test ./...` at the root fails
  with "go.mod file not found".

## End-to-end scenarios

- The tests of `mygo/ui` do not drive the built application. After changing the
  role, label or key of a control, run the scenarios, which find controls by
  them (`.github/workflows/mygo.yml`, "Run the end-to-end scenarios in a virtual
  display"); they take about four minutes once built, as the motion sessions
  count the frames of the pictures and wait out the tails of the clock.

## Commits

- A commit carries the people who wrote and reviewed the change. Do not add
  `Co-authored-by` trailers for AI agents or tools, such as `opencode`.
  An assistant that typed the change is not its author; the repository
  workflow rejects such trailers.
