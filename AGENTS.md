# Working in this repository

## Android

- Build and test the phone app (`mygo/phone`) in GitHub Actions
  (`.github/workflows/phone.yml`), not on this machine: no local Gradle builds,
  no local emulator. Its Go tests (`go test ./phone/...`) run anywhere.

## End-to-end scenarios

- The tests of `mygo/ui` do not drive the built application. After changing the
  role, label or key of a control, run the scenarios, which find controls by
  them (`.github/workflows/mygo.yml`, "Run the end-to-end scenarios in a virtual
  display"); they take about a minute once built.

## Commits

- A commit carries the people who wrote and reviewed the change. Do not add
  `Co-authored-by` trailers for AI agents or tools, such as `opencode`.
  An assistant that typed the change is not its author; the repository
  workflow rejects such trailers.
