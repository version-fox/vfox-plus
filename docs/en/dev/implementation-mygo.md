# vfox+

> [简体中文](../../zh-CN/dev/implementation-mygo.md)

vfox-plus built with [mygo](https://github.com/egoist/mygo), the desktop
application framework for Go, and its **native user interface** (package `ui`):
no web view, no HTML, no JavaScript. mygo draws the window itself, from elements
that are laid out with flexbox and painted with its own renderer, and opens it
through GTK 4 without a C compiler: it calls GTK, GLib, Pango and Cairo through
[purego](https://github.com/ebitengine/purego), so that the application is one
Go executable of about 24 MB that is linked to the C library alone and loads
GTK 4 when it starts. mygo has no widgets that look like Material 3 Expressive;
everything above its elements and its headless widgets is written for this
project, in Go:

| Directory | What it does |
| --- | --- |
| [`core/`](../../../mygo/core) | The models, the process runner, the vfox client and the parsers of its output, the settings store, the translation catalogues with their ICU messages, the [plugin profiles](profiles.md) (`core/profile`: reading, merging and checking what is particular to each plugin, from the files of `shared/profile`, the plugins and the user), the [environments](environments.md) besides the computer (`core/env`), and what the pictures of the overview show (`core/scene`) — no UI |
| [`state/`](../../../mygo/state) | The observable controllers, the workspace with a model of each [environment](environments.md), the task queue (one state-changing command at a time in each environment, streamed output, download progress, cancellation, retry), and the layout of the pictures of the overview from them (`state/scene`) |
| [`ui/`](../../../mygo/ui) | The application: the window, the shell with its navigation, the pages and the dialogs |
| [`ui/kit/`](../../../mygo/ui/kit) | The toolkit: the Material 3 Expressive components, built on mygo's elements and headless widgets |
| [`ui/picture/`](../../../mygo/ui/picture) | The [pictures](design-system.md#pictures) of the overview, the conveyor of the installations and the map of what is in use, which the desktop and the phone app draw |
| [`ui/mcu/`](../../../mygo/ui/mcu) | The colour scheme: a Go port of the Material colour utilities (HCT, CAM16, tonal spot) |
| [`ui/shapes/`](../../../mygo/ui/shapes) | The shapes: a Go port of the rounded polygons and their morphs of `androidx.graphics.shapes` |
| [`assets/`](../../../mygo/assets) | What the binary embeds: the icons, the translations and the licenses (all collected at build time) |
| [`pair/`](../../../mygo/pair) | The server for other devices: the `Host` that runs it over HTTPS as the settings say, one-time pairing links and their QR codes, and the API that a paired device gets (SDKs, registry, tasks with live logs, settings). The server serves no page: the Docker gateway serves the interface (`/app`) to a browser |
| [`gateway/`](../../../mygo/gateway) and [`cmd/vfox-plus-gateway/`](../../../mygo/cmd/vfox-plus-gateway) | The Docker gateway: serves the web interface (`/app`, embedded as one page) to the browsers that pair with it, and forwards their calls to the vfox+ that it is paired with |
| [`web/`](../../../mygo/web) | The source of the web interface (TypeScript, Vite): its build writes `gateway/webapp.html`, the single page that the gateway embeds |
| [`phone/`](../../../mygo/phone) | The phone app, a native Android application of mygo with packages of its own (see [Packaging the phone app](packaging-android.md)) |
| [`main.go`](../../../mygo/main.go) | Assembles the model, the server for other devices and the window. The application takes no arguments |
| [`automation_e2e.go`](../../../mygo/automation_e2e.go) | Links the automation plugin of mygo, only with the build tag `e2e`: the end-to-end tests, the memory measurement and the screenshots drive the application through it |

The layers follow [the architecture](architecture.md): `core` knows
nothing of the others, `state` only knows `core`, and `ui` sits on top. `core`,
`state`, `ui/mcu` and `ui/shapes` are plain Go without a user interface
toolkit, and the parsers pass the [fixtures](../../../shared/fixtures/README.md).

## Requirements

- Go, the version that the `go` line of [`go.mod`](../../../mygo/go.mod) asks for, which CI and the
  containers have; mygo needs Go 1.27.

- At run time GTK 4.14 or later, fontconfig and a font, and vfox 1.1.1 or later:

  ```sh
  sudo apt install libgtk-4-1 fontconfig fonts-ubuntu fonts-noto-cjk
  ```

  No driver of a GPU: without one, mygo draws on the processor (see [Limits](#limits)).

- A C compiler only for the race detector of the unit tests (`go test -race`
  needs cgo); the application is built without one.

[Development environment](environment.md) says how to install all of this on
Ubuntu 26.04, also in WSL2, and how to have it in a dev container.

## Everyday commands

`vfxtool` is the single Go tool that builds, tests and packages the
application (`../shared/tooling/cmd/vfxtool`). Build it once and put it on
`PATH`, or prefix every command below with
`go -C ../shared/tooling run ./cmd/vfxtool`:

```sh
go -C ../shared/tooling build -o ~/.local/bin/vfxtool ./cmd/vfxtool
```

| Task | Command |
| --- | --- |
| Collect the icons, the translations and the licenses the binary embeds | `vfxtool prepare` (set `MYGO_SKIP_LICENSES=1` to skip the licenses of the Go modules, which need `go mod download`) |
| Build (`build/vfox-plus`) | `vfxtool build build/vfox-plus` |
| Cross-compile for Windows | `vfxtool build --goos windows --goarch amd64\|arm64 build/vfox-plus.exe` |
| Run | `vfxtool build build/vfox-plus && build/vfox-plus` |
| Format check (CI fails on a difference) | `golangci-lint fmt --diff` |
| Lint (CI fails on any finding) | `golangci-lint run` and `golangci-lint run --build-tags e2e`, and `go vet ./...` |
| Unit tests, as CI runs them: with the race detector, but for the packages that start no goroutine, and half an hour for each of the two runs, and a third run of the tests that hold the time of a frame to a budget (the pictures, the pages and the controls of the desktop, the screens of the phone), without the race detector and the counters of the coverage, one package at a time, with budgets that stretch for the speed of the machine, up to three times, and for the processors that are fewer than four (twice with two; with one the tests skip; a machine with more than four is timed with four) | `../shared/scripts/test-mygo.sh` (it writes `coverage.out`; flags such as `-count=1` go to the three runs, and the third runs its list whatever `-run` says) |
| Census of the screens (the unit tests skip it under `-race`) | `go test ./ui -run TestTheScreensAreWithinTheBudgets` |
| Coverage gates | `vfxtool coverage coverage.out` |
| `.deb`, `.tar.gz`, `.msix`, `.msixbundle` | see [Packaging](#packaging) |

`vfxtool prepare` cuts the SVGs of the icons of [`shared/icons.json`](../../../shared/icons.json)
(outlined and filled, see [Icons](#how-the-user-interface-works)) out of the npm package that the
file pins, copies the catalogues of [`shared/i18n`](../../../shared/i18n), and writes the licenses, all
to `mygo/assets`. It needs the network twice, the first time only: for the package (1.3 MB, checked
against its SHA-512 and kept in `vfox-plus/icons` of the cache directory of the user, or in the
directory that `VFOX_PLUS_ICONS` names, where it can be put beforehand; `VFOX_PLUS_NPM_REGISTRY` names a
mirror of the registry), and for `go mod download`, which the licenses of the Go modules need.
`vfxtool prepare --fetch` only downloads the package. The result is not committed;
`//go:embed` in [`assets/assets.go`](../../../mygo/assets/assets.go) fails the build if it is missing.

The release binary is built with `CGO_ENABLED=0`, position independent
(`-buildmode=pie`, except on Windows), stripped, without the inspector of mygo's native user
interface, and about 17 to 24 MB, depending on the system.

## Sandbox

`vfxtool sandbox` runs the checks of CI, the
end-to-end tests and the packaging in throw-away Docker containers. It needs
nothing but Docker and changes nothing on your machine: the image brings Go,
golangci-lint, GTK 4, Xvfb and vfox (it extends the shared base image, see
[`shared/sandbox`](../../../shared/sandbox)), sees the repository read-only, and keeps
the Go module and build caches in Docker volumes.

| Command | What it does |
| --- | --- |
| `vfxtool sandbox check` | Formatting, golangci-lint (also with the end-to-end tag), `go vet`, the unit tests with the race detector where code starts goroutines and without it where none does (`shared/scripts/test-mygo.sh`), and the coverage gates; and the checks of vfxtool: `gofmt`, `go vet`, its tests, and its build and `go vet` for Windows |
| `vfxtool sandbox e2e` | The end-to-end scenarios of CI: against the fixtures (`fake`, `python`, and `plugins`, the plugins of the profiles), against the real vfox (`real`), and the icon in the tray against the stand-in for its host (`tray`) |
| `vfxtool sandbox package` | Release build with a smoke test, `.deb` and `.tar.gz` (and the `.deb` for arm64, whose architecture `dpkg-deb` checks) checked by lintian, the unsigned `.msix` and `.msixbundle` with the inputs of `vfxtool sign-msix` checked by `validate-msix --self-sign`, then an installation into a clean Ubuntu 26.04 container |
| `vfxtool sandbox measure` | The memory use on the Home page and with the versions of Node.js listed |
| `vfxtool sandbox screenshots` | Screenshots of every page, of Java, Flutter and the options of Node.js, and of the settings of other devices (the question that allows them, the code that pairs a phone) |
| `vfxtool sandbox census <group>` | One group of the census of the screens, in the fonts of the container: `census`, `widest`, `sweep-wide` or `sweep-rest`. CI runs each group in a job of its own (a pull request takes a part of them: [Auditing the interface](contributing.md#auditing-the-interface)) |
| `vfxtool sandbox all` | `check`, the four groups of the census, `e2e` and `package` |
| `vfxtool sandbox shell` | A shell in the sandbox |
| `vfxtool sandbox clean` | Deletes the image, the cache volumes and the results |

Results are written to `dist/sandbox/mygo/<command>/`. Set `SANDBOX_GOPROXY`
(for example `https://goproxy.cn`) if the default Go module proxy is slow from
where you are, `SANDBOX_UBUNTU_MIRROR` for the Ubuntu archive and
`SANDBOX_NPM_REGISTRY` (for example `https://registry.npmmirror.com`) for the npm package of the icons.

## Tests

- **Unit tests** cover `core`, `state`, the colour scheme and the shapes. The
  gates are 88 % of the statements of `core` and `state` together and 75 % of
  those of `ui`, which the tests of its components and pages bring to about 90 %,
  and, for the code that other devices reach, 86 % of `pair`, 93 % of `gateway` and
  89 % of `phone`. A gate is what the unit tests of CI covered of its code when it was
  last set, less about three points, rounded down: 91.6 % of `core` and `state`,
  89.9 % of `pair`, 96.5 % of `gateway` and 92.1 % of `phone` (2026-12-07), so that a
  change that leaves its code untested fails, and one that adds a little does not. The
  floors are in [`shared/tooling/internal/coverage`](../../../shared/tooling/internal/coverage/coverage.go): a
  minimum on the command line asks for more of `core` and `state`, and not for less. A gate fails as well when the
  profile has no statements of one of its areas (`core` and `state` each count), as when a
  package has moved to another directory: nothing was measured, and what nothing
  measured is not covered. `vfxtool coverage` prints the number of statements of every area.
  The parsers run against **every** case in
  [`shared/fixtures`](../../../shared/fixtures/README.md).
- **Component and page tests** run mygo's views without a window, with its
  `ui.Tester`, which lays out and draws frames in memory, clicks, types and
  advances a clock of its own ([`ui/kit`](../../../mygo/ui/kit/behaviour_test.go)).
  [`ui/app_test.go`](../../../mygo/ui/app_test.go) runs the whole application against the
  captured output of vfox, one flow per test: Home, the navigation, the SDK
  list and detail, installing, using, uninstalling, the registry, tasks,
  settings, the compact layout and the missing vfox. Set
  `VFOX_PLUS_SNAPSHOTS=<directory>` to have the tests write PNGs of the pages
  there.
- **The rules of mygo's signals** are checked twice. Every test that makes a `ui.Tester`
  ends by checking that the view read no signal outside a binding, wrote none in a body,
  a binding or an effect, made no effect that follows nothing, and changed no store
  outside its `Update` (`Untracked`, `OwnedWrites`, `StaticEffects` and `StoreWrites` of
  the tester); and `go tool mygo vet` looks for the same mistakes in the code of every
  package of the module, in the job `lint` of CI and the task `check` of the sandbox. The
  CLI of mygo is a tool of the module (the `tool` directive of `mygo/go.mod`), so it is
  the mygo that the application is built with.
- **The census** ([`ui/census_test.go`](../../../mygo/ui/census_test.go)) draws every
  screen in five windows, from 1280 dp wide to the 360 dp that is the narrowest the
  application opens in, and fails when one is over a [budget of the design
  system](design-system.md#budgets) ([how it is taken](contributing.md#auditing-the-interface)).
- **Golden tests** compare the Go colour scheme and shapes with the JavaScript
  libraries they are ported from. [`ui/mcu/testdata`](../../../mygo/ui/mcu/testdata)
  holds the schemes of 82 seed colours in both modes, bit-exact;
  [`ui/shapes/testdata`](../../../mygo/ui/shapes/testdata) holds the outlines of the shapes,
  which agree to within 2 % of their size. Each `testdata` directory explains
  how to regenerate its file: the colour schemes need Node.js to run the
  JavaScript reference implementation, while the shapes are regenerated with
  plain `go run generate.go`, no Node.js required.
- **End-to-end scenarios** drive the built application from outside, the way
  assistive technology does. `vfxtool build --e2e` builds it with the tag `e2e`, which links the
  [automation plugin](https://github.com/egoist/mygo/blob/v1.0.0-beta.12/docs/plugins/automation.md) of
  mygo ([`automation_e2e.go`](../../../mygo/automation_e2e.go)): when `MYGO_AUTOMATION` names a Unix
  socket, the application listens on it and answers requests to list the elements of its window
  (the ones it gives screen readers, with the keys that the components set), to press them, to
  fill the fields, to send keys and to capture the window. The scenarios are in
  [`shared/tooling`](../../../shared/tooling) (`internal/e2erun`); the application has no code for
  them, except the profile of the offline test plugin, the size of the window of the compact
  layout (`VFOX_PLUS_E2E_WINDOW`, as `WIDTHxHEIGHT`), and what lets a scenario see and answer what the
  application does outside of its window: its clipboard, its file chooser and the release that it asks for
  ([the variables](contributing.md#screenshots)):

  ```sh
  vfxtool build --e2e build/vfox-plus-e2e
  xvfb-run -a -s "-screen 0 1280x800x24" dbus-run-session -- vfxtool e2e-run fake build/vfox-plus-e2e
  VFOX_PLUS_E2E_VFOX=/path/to/vfox xvfb-run -a -s "-screen 0 1280x800x24" dbus-run-session -- \
    vfxtool e2e-run real build/vfox-plus-e2e
  xvfb-run -a -s "-screen 0 1280x800x24" dbus-run-session -- vfxtool e2e-run python build/vfox-plus-e2e
  xvfb-run -a -s "-screen 0 1280x800x24" dbus-run-session -- vfxtool e2e-run plugins build/vfox-plus-e2e
  xvfb-run -a -s "-screen 0 1280x800x24" dbus-run-session -- vfxtool e2e-run tray build/vfox-plus-e2e
  ```

  Where a display of X is named and none of Wayland, as under `xvfb-run`, a scenario holds the application to it
  (`GDK_BACKEND=x11`): GTK would otherwise find the compositor of Wayland of the desktop by itself, as under WSLg, and open the
  window there.

  `fake` runs against the fake vfox of the fixtures, first on a computer where the application has never run,
  whose home directory is empty (no folder of settings, and the vfox found on the `PATH`), where it installs a version, then on one that has its
  settings, and last (`features`) on one that has projects, where it does what reaches beyond its window: it makes a group of projects, sets a
  version for the group (`vfox use --project` runs in the folder of each project, which the log of the fake vfox says; the scenario writes the `.vfox.toml` of the projects as vfox would, before the Undo and after it, since the Undo reads them again) and undoes it; it previews a
  plan, applies it and undoes it, the last command first; it copies `vfox exec` and opens a terminal on Linux, and opens a project in the editor of
  the settings, which are stand-ins that note how they were started; it exports its settings to the file that the scenario
  chooses, imports them after changes, and undoes that; and it shows the notes of a newer release, which the scenario serves. The last two
  sessions of `fake` are the motion of the pictures (`motion` and `motion-reduced`,
  [`motion.go`](../../../shared/tooling/internal/e2erun/motion.go)): on a computer that has installed a version, so that the overview has both its pictures,
  they come to rest as the entrance of the page ends, ask for no frame in 3 s at rest, draw while the pointer is over them and for their tail after it,
  and are woken by the keyboard and the wheel; the rows of the toolchain, which have no count of frames, are watched by whether the window asks for one; and with the motion set to
  Reduced, in the settings and from the start, nothing moves ([awake on touch](design-system.md#awake-on-touch) has the numbers). `python` runs against the same fake vfox on a machine that has Python installed, and `real` against the real vfox with the offline
  test plugin and its server. `tray` is the icon in the tray: on Linux against a stand-in for the host
  of the tray icons that needs the session bus that `dbus-run-session` gives
  (see [The tray](architecture.md#the-tray)), on Windows against the taskbar of the machine. On Linux `tray` also
  restarts the host of the tray icons, and `tray-late` brings the host up after the window has closed; the icon follows
  the host both times. `lightweight` is the lightweight mode on its own, with other devices not allowed: the window closes
  and the application runs on with its icon only once the mode is on, the icon brings the window back, and with the mode
  off again the application ends with its window.
  `tray-gnome` is the same icon against a real GNOME Shell with no screen, which the container of
  `shared/sandbox/gnome.Dockerfile` has (Docker; the build is mounted in):

  ```sh
  docker build --tag vfox-plus-gnome --file shared/sandbox/gnome.Dockerfile shared/sandbox
  docker run --rm --init --volume "$PWD:/repo:ro" --workdir /repo \
    --volume "$(command -v vfxtool):/usr/local/bin/vfxtool:ro" \
    --volume "$PWD/build/vfox-plus-e2e:/usr/local/bin/vfox-plus-e2e:ro" vfox-plus-gnome \
    vfxtool gnome-session vfxtool e2e-run tray-gnome /usr/local/bin/vfox-plus-e2e
  ```

  `vfxtool gnome-session` runs in a container only, and refuses a computer: as root it takes away
  `/run/systemd/seats` and `/run/systemd/sessions`, where systemd-logind keeps the login sessions, and
  in the session it sets the extensions of GNOME of its user. A process is in a container when it has the file that Docker
  (`/.dockerenv`) or Podman (`/run/.containerenv`) makes, or the variable `container`, which systemd-nspawn, LXC and
  Podman set; `--in-container` says that it is in one that leaves none of these.

  The Docker image of the gateway ([The gateway](architecture.md#the-gateway)) is checked against the
  application by `vfxtool gateway-check`. It starts the end-to-end build with other devices allowed, runs the image as a container with a volume of its own (or the program, with `--binary`, which
  listens on port 8080 of the machine), and does what a person does at a browser: it pairs the browser with the
  link in the log of the gateway, by the button of the page that the link opens, after it has seen that a browser
  that only looks at the link pairs nothing, pastes a link of the application, compares the fingerprint and uses the
  application through the gateway (its page, its API, its events, a task). It reads the pages of the gateway by
  what their body says of them (`data-page`, `data-state`) and not by their words, which are English or Chinese
  as the browser asks, and by their fingerprints and alerts as a person reads them. It stops the container with
  `docker stop` while the interface is open, starts it again and sees that it is paired still, and quits the
  application to see what the gateway says then. The `gateway` job runs it:

  ```sh
  docker build -f mygo/Dockerfile -t vfox-plus-gateway mygo
  xvfb-run -a -s "-screen 0 1280x800x24" dbus-run-session -- \
    vfxtool gateway-check --image vfox-plus-gateway build/vfox-plus-e2e
  ```

  The container runs with `--rm`, so Docker removes it, and its exit code, once it has stopped: the check reads the
  code, which has to be 0, with `docker wait`, asked for before `docker stop`. What a run made is removed when it ends
  or fails, and also when it is interrupted: a Ctrl-C (SIGINT) or a SIGTERM ends the application, also one that is
  still starting, removes its sandbox, the container, the gateway program and the volume
  `vfox-plus-gateway-check-<pid>`, and ends the command with the status 130 or 143, also where its output goes through
  a pipe to a program that the Ctrl-C ends too, as `tee`. A second Ctrl-C ends it at once.
  `web-check` and `gateway-shots` do the same, and close their headless Chrome as a person does, so that it leaves
  nothing in the temporary directory; `vfxtool smoke-test` ends the application and the virtual display with its bus
  daemon.

  The same job drives the web interface, which the unit tests of `mygo/web` drive on a fake DOM only, in the
  headless Chrome of the runner, with `vfxtool web-check`. It starts the end-to-end build with other devices allowed,
  on the machine of every official plugin of the fake vfox, and the program of the gateway, and is the person at
  the browser again: it pairs on the pages of the gateway, installs a version of Node.js, answers the request of an
  installation with the page of HTML of a proxy and reads what the page says of it, drives what the pages got last
  (the plan, the notes of a newer release that a stand-in of GitHub publishes, the groups of projects and the backup),
  records the frames that follow a click to see that the steps of a sheet and the folds of its rows move on the springs,
  and not at all where less motion is asked for ([Motion](design-system.md#motion)), takes the census of the pages
  in five windows, in both languages and both colour schemes, held to [the budgets of the design
  system](design-system.md#budgets), and makes the gateway forget the application from another tab, after which the
  page has to go where the browser pairs again. An error in the console of the browser fails it, but for the failed
  requests that a step causes on purpose ([Auditing the interface](contributing.md#auditing-the-interface)):

  ```sh
  go -C mygo build -o build/vfox-plus-gateway ./cmd/vfox-plus-gateway
  xvfb-run -a -s "-screen 0 1280x800x24" dbus-run-session -- \
    vfxtool web-check --binary build/vfox-plus-gateway --output build/web-check build/vfox-plus-e2e
  ```

  The Dockerfile builds the program in the official image of the Go that `mygo/go.mod` asks for, named by
  its digest, which Dependabot raises; a test of vfxtool keeps the two in step. Its build stage runs on the
  platform of the host, linux/amd64 or linux/arm64, and cross-compiles for that of the image, so that an
  arm64 host builds it without emulation (the `gateway-arm64` job builds and starts it on one) and `docker
  buildx build --platform linux/amd64,linux/arm64` builds both. Where the Go proxy is slow, the build
  argument `GOPROXY` says where else to get the modules from.

  `vfxtool gateway-shots` walks the same way with a headless Chrome in the place of the person, and keeps what it
  shows at each step: the pictures of the pages of the gateway for the user guide, each in English and in
  Simplified Chinese (chosen with the buttons that the page has, as a person chooses), in the light theme or the
  dark one, as wide as a column or as a phone (see [Screenshots](contributing.md#screenshots), which says how to run it).

  The end-to-end build also does what the tools write into the file that `VFOX_PLUS_E2E_CONTROL`
  names (`close`, `show`, `quit`: what a person does with the close button and the menu of the icon), and
  closes its window on `SIGUSR1`. Windows runs the scenarios in the `run-windows` job, with the end-to-end
  build that the `windows-builds` job cross-compiles. `vfxtool e2e-run` prepares a new, empty home directory, starts the
  application, waits for its window, runs the scenario and ends the application. A wait that times
  out fails the scenario, after the elements that the window showed are printed. The scenarios
  exercise the real components, the state, process spawning, streaming, cancellation (a group of processes ends with `SIGTERM`),
  the settings file and vfox itself. `vfxtool measure` and `vfxtool screenshots` start the application
  the same way (see [How it is measured](memory.md#how-it-is-measured) and
  [Screenshots](contributing.md#screenshots)). A Ctrl-C or a SIGTERM that interrupts one of the three ends the
  application and removes its sandbox, also while it starts, and the command exits with the status 130 or 143.
  `vfxtool measure-lightweight`, which starts the application in a home directory of its own, does the same.
  The build keeps the inspector of the native user
  interface, which the plugin needs and the release build leaves out; it is about 0.4 MB larger.

## How the user interface works

mygo makes the view of a window once: the elements of the window, containers
(`ui.Row`, `ui.Column`, `ui.ScrollView`, `ui.List`), text, and the widgets without a
look that handle the pointer, the keyboard and the focus (`ui.ButtonBase`,
`ui.SwitchBase`, `ui.TextInputBase`, `ui.PopoverBase`, `ui.DialogBase`,
`ui.TooltipBase`, `ui.ToastViewportBase`). What they show is bound to the state of
the application, which the views read from stores and signals (`ui.Store`,
`ui.Signal`): a property given a function, a signal, a memo or what a store selects
follows it, only what reads what changed runs again, and `ui.Show`, `ui.For` and
`ui.Dynamic` make and take away the parts that come and go. [`ui/kit`](../../../mygo/ui/kit)
gives these widgets the look of Material 3 Expressive, and the pages are made of its
components.

- **The state** of the desktop is in the models of `state.Workspace`, which tell of
  their changes through listeners, on any goroutine. A window mirrors them in stores
  ([`ui/mirror.go`](../../../mygo/ui/mirror.go)): the settings, the server for other
  devices, the environments, the tasks, and for each environment its vfox, its SDKs,
  its registry, its configuration, its health, its shells, the SDKs of its machine and
  its projects. A change is read again on the main thread, once however many come
  before it, and reconciled into the stores by the keys of what they hold, so that only
  the views of what changed run again; each task has its own entry, which its progress
  and its output update alone. The mirror goes with its window, and a window that opens
  again makes a new one from the state as it is.
- **The language** is a signal that every text reads (`App.T`), set from the settings
  or, where they follow the system, from its locale and from the display languages that
  mygo tells once the application is ready; a text says itself again where it is, and
  the toolkit is told the language after the frame that shows it. Goroutines say their
  messages in the language as it is (`App.say`).
- **Components** are functions of a `kit.Ctx` (the environment of the window)
  that make their elements once, where they are called, and return the outermost
  one, which the caller may style further. A component takes its spec as a value,
  which it reads once, `kit.Button(k, kit.ButtonSpec{…})`, or as a function, which
  it follows, `kit.Button(k, func() kit.ButtonSpec {…})`: what the function reads
  changes the button in place (the package documentation of `ui/kit` says how).
  Their actions are handlers that mygo runs between frames.
- **Motion** is a damped spring per animated value, with the spatial and effects
  springs of the Material 3 Expressive motion scheme
  ([`motion.go`](../../../mygo/ui/kit/motion.go)), given to mygo's animated values
  (`ui.Animated`, through `Ctx.Animate`), and stepped by the pictures of the overview
  as they paint (`Spring.Step`): exact solutions that keep their velocity when the
  target changes, drawn only while they move, so the window is idle when nothing
  changes. The animation setting says
  whether they move: as the desktop asks (by default), always, or never (see
  [the design system](design-system.md#motion)). In every setting the views have no
  element transitions, whose children are drawn in layers that cost memory (see
  [memory](memory.md#motion-and-memory)): pages change at once. The loading indicator
  and the wavy progress are drawn by the painter frame by frame, and stop while nothing
  moves (`Theme.Still`).
- **Overlays** — menus, tooltips, dialogs and snack bars — are mygo's popovers,
  tooltips, dialogs and toasts, which take care of the focus, Escape and the press
  outside; the kit styles them.
- **Lists** are virtual: only the rows in view are built, their heights are
  remembered, and a jump of thousands of pixels costs the same as a step. The
  version list of Node.js has 877 entries. mygo measures a row at the width that what
  it holds fits in and lays it out as wide as the list, so each row holds what it
  shows in a column as wide as the list, which it is measured at
  ([`parts.go`](../../../mygo/ui/parts.go), `listWidth`). A List gives what holds it
  no width of its own: a dialog that holds one has the width of its content at its
  widest (`kit.DialogContentWidth`), or holds a column instead where its rows are few.
- **The registry** ([`registry.go`](../../../mygo/ui/kit/registry.go)) lists the widgets
  that the components register as they are made, where a test asks for it
  (`Registry.CollectText`): role, name, state, the list item or dialog they are in.
  `Registry.Snapshot` paints a frame and gives them as the window shows them, where
  they are drawn, which the census of the screens measures; the tests find and operate
  the widgets through mygo's Tester, as a person does. It is not an accessibility tree
  (mygo gives screen readers its own, which the end-to-end scenarios read, see
  [Limits](#limits)).
- **Colours** are generated at run time from the seed colour or the accent
  colour of the desktop with the Material colour utilities
  ([`ui/mcu`](../../../mygo/ui/mcu), tonal spot 2021). mygo's
  own widgets (text fields, scroll bars, tooltips) follow them through its theme. Where
  the settings leave light or dark to the desktop, the window has a light and a dark
  theme, and mygo shows the one of the appearance of the desktop as it changes
  (`kit.Env.SetThemes`); the size of text and the wish for less motion of the desktop
  are read from mygo's preferences of the window.
- **Shapes** — the avatars, the swatches, the loading
  indicator — are the polygons and morphs of Material 3 Expressive, drawn as
  paths ([`ui/shapes`](../../../mygo/ui/shapes)).
- **Text** is laid out and drawn by Pango, in the sans-serif font of the desktop
  found with fontconfig: Ubuntu Sans on Ubuntu, with the weights of the type
  scale, and the fonts that the system chooses for Chinese (Noto Sans CJK).
- **Icons** are the SVGs of Material Symbols Rounded that `vfxtool prepare` cuts out of an npm
  package, drawn by mygo's `ui.Icon` in the colour of the text, the outlined and the filled one of
  each symbol; the fill that the navigation and the buttons animate is the cross-fade of the two
  ([`ui/kit/icon.go`](../../../mygo/ui/kit/icon.go)). An SVG is parsed when its icon is first drawn.

## Packaging

The release binary contains everything.

On Linux, the shared tool `vfxtool build-deb` packages it for amd64 and for arm64 (`--goarch`, which refuses a program of another architecture) as `vfox-plus_<version>_amd64.deb` and `vfox-plus_<version>_arm64.deb`, each with a `.tar.gz` (`vfox-plus-<version>-linux-x64.tar.gz` and `-linux-arm64`), which holds one folder of that name with the program, `LICENSE` and the third-party licenses, and no entry for the folder that it is extracted into. The `.deb` has the desktop entry,
AppStream metadata and icon of [`shared/packaging/linux`](../../../shared/packaging/linux);
the version is the one in [`VERSION`](../../../mygo/VERSION), which a test keeps equal to the
one the application shows. The application names its window `dev.vfox.VfoxPlus`
(GTK takes the application ID of Wayland and the window class of X11 from the
program name, which the application sets with `g_set_prgname` before mygo starts
GTK), so that it matches the desktop entry. The licenses of the Go modules, of
the Go standard library, of the ports and of the icons are installed as
`/usr/share/doc/vfox-plus/THIRD-PARTY-LICENSES` and shown in the
application ([`NOTICE.txt`](../../../mygo/NOTICE.txt) holds the notices of the ports; the rest
is collected by `vfxtool golicenses` for every build that ships, the Windows packages and
the phone app among them, and it fails on a license that is not compatible with the Apache
License 2.0: see [Dependencies](architecture.md#dependencies)). The phone app shows the
same file in its settings ([Licenses](packaging-android.md#licenses)).

The package depends on GTK 4.14 or later, the first that mygo runs on (`libgtk-4-1`, which
brings GLib, Pango, Cairo and the rest of what mygo loads), fontconfig and a font
(`fonts-ubuntu` or `fonts-noto-core`), and recommends `fonts-noto-cjk` for Chinese, a desktop
portal, `xdg-utils` for links, and `at-spi2-core`, the accessibility bus that GTK 4 speaks to
for screen readers. It depends on no WebKitGTK, which mygo loads only for a window that shows a
web page, and on no driver of a GPU (see [Limits](#limits)). The list is the `Depends` of
`vfxtool runtask` (`shared/tooling/internal/runtask`), and CI installs the package into a clean
Ubuntu container to prove that it is complete.

On Windows 11, `vfxtool build-msix` packages cross-compiled executables
(`vfxtool build --goos windows --goarch amd64|arm64`) as
`vfox-plus_<version>_<arch>.msix` and a `vfox-plus_<version>.msixbundle`,
with the manifest, logos and bundle layout of
[`shared/packaging/windows`](../../../shared/packaging/windows). The release gives
them the publisher of its certificate and signs them with Artifact Signing
(`vfxtool rebundle` makes the bundle again from the signed packages, and
`vfxtool install-check --trusted` installs it); users install the signed bundle
with `Add-AppxPackage`, see [Windows packaging](packaging-windows.md#signing-the-release).
CI cross-compiles and packages on Linux, unsigned, validates with
`vfxtool validate-msix`, and installs/uninstalls the bundle on Windows
Server 2025 (x64) and Windows 11 on ARM (arm64).

## Memory

Measured with `vfxtool sandbox measure`: Ubuntu 26.04 in Docker, Xvfb, a
1280 × 800 window, one process, the end-to-end build (the release build with the
inspector and the automation plugin that the measuring drives it through, which
take up to 1 MB of PSS).

| State | RSS | PSS |
| --- | ---: | ---: |
| Home page | 62 MB | 56 MB |
| Versions of Node.js listed | 45 MB | 40 MB |

mygo draws with the processor, and has GTK draw with Cairo and leave OpenGL and
Vulkan alone: a GDK that opens an OpenGL or a Vulkan connection maps a driver of
Mesa, and with the software drivers of Mesa their compiler LLVM, which is more
than the application takes (with mygo 0.11.1 and GTK 3, the same build took about
78 MB of PSS on the Home page when GDK opened OpenGL, and about 43 MB when it did
not, with every other setting equal). An interface this size
does not need the GPU, and the memory does not depend on the driver of the
machine. What is left is mostly the heap of Go, GTK with the C libraries it loads,
and the pages of the executable (with the locale data it embeds) and of the libraries
that the frames run: the application takes the other pages of its files out of its
mappings once its window has started up ([memory](memory.md#the-pages-that-a-start-ran-once)),
and they stay in the page cache of the system. The Home page is read
while the water of its map still flows; the list of versions reads 16 MB less with
its 877 versions, as its frames rest and the application gives back what they left
in the heaps of Go and of C. mygo 0.11.1 with GTK 3, which maps its files whole, read
65 and 62 MB of PSS the same way ([memory](memory.md#results)), and mygo 1.0 read 98 and
83 before it gave back the heap of C while drawing and unmapped the pages of its files.

## Limits

- **The GPU is off on purpose.** mygo draws with Vulkan where there is a GPU, and
  has GTK composite with Vulkan too, which loads the Vulkan driver of the GPU (mygo
  0.11 drew with OpenGL, and GDK's OpenGL connection alone mapped some 35 MB of PSS).
  The pages of vfox+ draw on the CPU in a fraction of a millisecond, so the
  application sets `MYGO_GPU=0` before it starts GTK, unless `MYGO_GPU` is set: mygo
  then draws on the CPU, has GTK draw with Cairo and turns GDK's OpenGL and Vulkan
  off (`GDK_DISABLE=gl,vulkan`), so that no driver of the GPU loads. With `MYGO_GPU`
  set to anything else, mygo draws with Vulkan on a GPU, and `MYGO_GPU=1` has it draw
  with Vulkan even without one, on Mesa's lavapipe. Without a GPU, as on the runners
  of CI and in the sandbox, it draws on the CPU unless `MYGO_GPU=1`. A window that is
  resized is the frame that costs most on the CPU; a machine of today draws it within
  a frame.
- **The title bar is the desktop's.** GTK draws the title bar (client-side on
  GNOME's Wayland session, the window manager's on X11) in the style of the
  desktop; mygo can hand the title bar to the application, which this implementation
  does not use yet.
- **Scaling** is the one of GTK 4: in fractions where the desktop scales so (the
  fractional scales of Wayland), else whole numbers from `GDK_SCALE` or the desktop,
  and the text scale of the desktop.
- **mygo is young** (v1.0.0-beta.12 at the time of writing, with a changing API): the
  version is pinned in [`go.mod`](../../../mygo/go.mod), and the pages follow what that
  version offers.
- **Accessibility** goes through GTK 4's `GtkAccessible`: mygo gives GTK the
  elements of the window, and GTK speaks AT-SPI for them over the accessibility bus
  of `at-spi2-core`, so that Orca reads the window. GTK 4 gives elements that are not
  widgets no AT-SPI actions, editable text, selection or tables, so a screen reader
  reads everything, but presses, focuses and types only through the keyboard. The
  end-to-end scenarios read the same elements
  through the automation plugin, which is why the components name theirs (the
  tooltip of an icon button is its name; the row of a task says its status). mygo's
  screen reader support has not been tried with Orca here.
- **Input methods** are the ones of GTK 4 (IBus, Fcitx, the Wayland text input).
- **Linux on x86-64 is the platform that is run and tested in full.** mygo has its own backends
  for Windows and macOS, and the application compiles for them and for Linux on
  arm64 (`vfxtool build --goos windows --goarch amd64` and the like). Windows runs the
  scenarios `fake`, `python`, `plugins` and `tray` in CI (the job `run-windows`). Windows 11
  is packaged as an unsigned `.msixbundle` (x64 and arm64) and validated in CI, and
  the release signs it; a CI package installs with `Add-AppxPackage -AllowUnsigned`. The census of
  the screens is taken on Windows (Server 2025 and 2022, and 11 on ARM) and on macOS (26 and 15, and 15 on Intel) in CI too
  (the job `census`): what the text
  engine and the fonts of a platform do to a layout is for a machine of that platform to say. `core` is
  portable: process termination (a group of processes with `SIGTERM`, then `SIGKILL`, on Unix; a job on Windows), a process that
  ends with the application however that ends (`StartBound`: the parent death signal on Linux, a job that ends its processes
  with its last handle on Windows, nothing on macOS), `PATH`
  splitting (`:` vs `;`), vfox lookup (`vfox` vs `vfox.exe` with Windows fallback
  directories) and the settings location (`~/.config` vs `%APPDATA%`) follow the
  platform.
- **The phone app is `mygo/phone`, not here.** Its screens are mygo's own, built from `ui/kit`, and
  not an Android View or a WebView. mygo builds the Android project of the app with
  `mygo build -platform android`, so the APK is made from this code, as
  [Packaging the phone app](packaging-android.md) describes. The phone drives the vfox-plus instance
  on the PC over the [remote protocol](remote-protocol.md#the-phone-app), and its screens follow the
  [design system](design-system.md#phone-app) (see [Remote front ends](architecture.md#remote-front-ends)).
