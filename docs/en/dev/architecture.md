# Architecture

> [简体中文](../../zh-CN/dev/architecture.md)

vfox-plus is a graphical front end for the [vfox](https://vfox.dev) command
line tool. It is built with [mygo](https://github.com/egoist/mygo), the
desktop application framework for Go, and its native user interface: no web
view, no HTML, no JavaScript. mygo draws the window itself, from elements that
are laid out with flexbox and painted with its own renderer, and opens it
through GTK 4 without a C compiler.

## Repository layout

```mermaid
---
config:
  theme: base
  themeVariables:
    fontFamily: "system-ui, -apple-system, 'Segoe UI', 'Noto Sans', 'Noto Sans CJK SC', 'PingFang SC', 'Microsoft YaHei', sans-serif"
    lineColor: "#7C79A8"
    primaryColor: "#FFE9D0"
    primaryBorderColor: "#F28C1B"
    primaryTextColor: "#3B2200"
    clusterBkg: "#F4F2FF"
    clusterBorder: "#B9B3F5"
    titleColor: "#1E1470"
    edgeLabelBackground: "#FFFFFF"
  flowchart:
    curve: basis
    wrappingWidth: 320
    subGraphTitleMargin:
      top: 10
      bottom: 8
---
flowchart TB
    accTitle: Repository layout
    accDescr: docs holds the documentation, shared the resources used by the application, mygo the application, the gateway of the Docker image and the phone app, and .github the CI workflows.
    subgraph docs["<b>docs/</b> · all documentation, by language, then by audience"]
        direction LR
        d1("<b>en/user/</b><br/>user guides: install, use,<br/>remote and Android") ~~~ d2("<b>en/dev/</b><br/>developer specification<br/>(this document lives here)") ~~~ d3("<b>zh-CN/user/</b><br/>Simplified Chinese<br/>user guides") ~~~ d4("<b>zh-CN/dev/</b><br/>Simplified Chinese<br/>developer specification")
    end
    subgraph shared["<b>shared/</b> · machine-readable resources used by the application"]
        direction LR
        s1("<b>i18n/</b><br/>translation catalogues<br/>(ARB: JSON with ICU messages)") ~~~ s2("<b>icons.json</b><br/>Material Symbols used<br/>by the user interface") ~~~ s3("<b>fixtures/</b><br/>captured vfox output and<br/>the expected parser results") ~~~ s4("<b>test-plugin/</b><br/>offline vfox plugin for end-to-end<br/>tests against the real vfox")
        s5("<b>packaging/linux/</b><br/>desktop entry, AppStream metadata<br/>and icon, for <code>vfxtool build-deb</code>") ~~~ s6("<b>packaging/windows/</b><br/>MSIX manifest, logos and bundle<br/>layout, for <code>vfxtool build-msix</code>") ~~~ s7("<b>tooling/</b><br/><code>vfxtool</code>, the Go tool that builds,<br/>tests and packages everything") ~~~ s8("<b>sandbox/</b><br/>shared parts of the<br/>Docker sandbox")
    end
    subgraph code["<b>Applications</b> and <b>automation</b>"]
        direction LR
        m("<b>mygo/</b><br/>the desktop application and its server<br/>for other devices (Go; it takes no arguments),<br/>and the gateway of the Docker image") ~~~ a("<b>mygo/phone/</b><br/>the phone app: a native application<br/>of mygo for Android") ~~~ g("<b>.github/</b><br/>CI and release workflows: repository<br/>checks, the build, the phone app,<br/>the memory report, the dev container,<br/>the sandbox and the release")
    end
    docs ~~~ shared ~~~ code

    classDef docs fill:#E4E0FF,stroke:#5A4BE8,color:#1E1470,stroke-width:1.5px,rx:12,ry:12
    classDef shared fill:#FFE9D0,stroke:#F28C1B,color:#3B2200,stroke-width:1.5px,rx:12,ry:12
    classDef app fill:#D9F2EA,stroke:#13836B,color:#06332A,stroke-width:1.5px,rx:12,ry:12
    classDef ci fill:#ECEBF3,stroke:#8E8BA8,color:#2B2840,stroke-width:1.5px,rx:12,ry:12
    class d1,d2,d3,d4 docs
    class s1,s2,s3,s4,s5,s6,s7,s8 shared
    class m,a app
    class g ci
    style docs fill:#F4F2FF,stroke:#B9B3F5,stroke-width:1.5px,rx:16,ry:16
    style shared fill:#F4F2FF,stroke:#B9B3F5,stroke-width:1.5px,rx:16,ry:16
    style code fill:#F4F2FF,stroke:#B9B3F5,stroke-width:1.5px,rx:16,ry:16
```

The application reads the shared resources from `shared/` and never copies
them, so that a translation or a fixture is changed in one place only.

## Layers

The application is organised in three layers. Dependencies only point
downwards.

```mermaid
---
config:
  theme: base
  themeVariables:
    fontFamily: "system-ui, -apple-system, 'Segoe UI', 'Noto Sans', 'Noto Sans CJK SC', 'PingFang SC', 'Microsoft YaHei', sans-serif"
    lineColor: "#7C79A8"
    primaryColor: "#FFE9D0"
    primaryBorderColor: "#F28C1B"
    primaryTextColor: "#3B2200"
    clusterBkg: "#F4F2FF"
    clusterBorder: "#B9B3F5"
    titleColor: "#1E1470"
    edgeLabelBackground: "#FFFFFF"
  flowchart:
    curve: basis
    wrappingWidth: 320
    subGraphTitleMargin:
      top: 10
      bottom: 8
---
flowchart TB
    accTitle: Layers of the application
    accDescr: UI depends on State, State depends on Core, and Core runs the vfox command line as child processes.
    subgraph UI["<b>UI</b> · mygo/ui"]
        direction LR
        ui1(["Pages"]) ~~~ ui2(["Components<br/>ui/kit"]) ~~~ ui3(["Theme<br/>ui/mcu · ui/shapes"]) ~~~ ui4(["Motion"]) ~~~ ui5(["Platform<br/>integration"])
    end
    subgraph State["<b>State</b> · mygo/state"]
        direction LR
        st1(["Settings"]) ~~~ st2(["vfox<br/>availability"]) ~~~ st3(["Installed<br/>SDKs"]) ~~~ st4(["Registry"]) ~~~ st5(["Configuration"]) ~~~ st6(["Task queue"]) ~~~ st7(["A model per<br/>environment"])
    end
    subgraph Core["<b>Core</b> · mygo/core · no UI framework"]
        direction LR
        co1(["Models"]) ~~~ co2(["Process runner"]) ~~~ co3(["vfox client and<br/>output parsers"]) ~~~ co4(["Settings store"]) ~~~ co5(["Environments<br/>core/env"])
    end
    UI --> State --> Core
    Core -->|"child processes"| vfox(["vfox CLI, in each<br/>environment"])

    classDef ui fill:#E4E0FF,stroke:#5A4BE8,color:#1E1470,stroke-width:1.5px
    classDef state fill:#FFE9D0,stroke:#F28C1B,color:#3B2200,stroke-width:1.5px
    classDef core fill:#D9F2EA,stroke:#13836B,color:#06332A,stroke-width:1.5px
    classDef ext fill:#17123F,stroke:#17123F,color:#FFFFFF,stroke-width:1.5px
    class ui1,ui2,ui3,ui4,ui5 ui
    class st1,st2,st3,st4,st5,st6,st7 state
    class co1,co2,co3,co4,co5 core
    class vfox ext
    style UI fill:#F4F2FF,stroke:#B9B3F5,stroke-width:1.5px,rx:16,ry:16
    style State fill:#F4F2FF,stroke:#B9B3F5,stroke-width:1.5px,rx:16,ry:16
    style Core fill:#F4F2FF,stroke:#B9B3F5,stroke-width:1.5px,rx:16,ry:16
    linkStyle default stroke-width:2px
```

**Core** is plain Go without a UI framework. It contains:

- the domain models (`InstalledSdk`, `PluginInfo`, `AvailablePlugin`,
  `AvailableVersion`, `ConfigEntry`, `UseScope`);
- a *process runner* interface with one implementation based on the platform's
  process API, and others that run processes in another environment; tests use a
  scripted fake;
- the [environments](environments.md) besides the computer (`core/env`):
  discovery, and running vfox and reading files inside them;
- the *vfox client*, which builds command lines, runs read-only queries and
  parses their output, and describes state-changing operations as *commands*
  (values) instead of running them;
- the *settings store*;
- the *translation catalogues* with their ICU messages (`core/i18n`);
- the *plugin profiles* (`core/profile`), see below;
- the SDKs that other tools installed (`core/installs`, which looks in the places
  that the profiles name, as `core/env` does in another environment; see
  [SDKs on the machine](vfox-cli-contract.md#sdks-on-the-machine));
- [installing vfox](vfox-cli-contract.md#installing-vfox) (`core/vfoxinstall`).

It is tested against `shared/fixtures`.

**State** turns core results into observable state for the UI. A `Workspace`
holds the settings, the task queue and a model of each
[environment](environments.md) (`EnvModel`: its vfox, installed SDKs, registry,
configuration and health), made when it is first asked for. The most important
piece is the *task queue*: every state-changing command (install, uninstall, use,
unuse, add, remove, update) is queued and executed **one at a time in each
environment**, because vfox does not lock its data directory. Each task streams
the output of its process, extracts the download progress, keeps a bounded log
and summarises failures. When a task finishes, the installed SDKs of its
environment are reloaded.

**UI** renders the state, following [the UI specification](ui-spec.md) and
[the design system](design-system.md). Desktop integration (browser, file
choosers, clipboard, accent colour) sits behind a small *platform services*
interface so that UI tests can replace it. The Material 3 Expressive
components live in `ui/kit`, built on mygo's elements and headless widgets;
the colour scheme (`ui/mcu`, a Go port of the Material colour utilities) and
the shapes (`ui/shapes`, a Go port of `androidx.graphics.shapes`) are plain Go
without a UI framework, like `core` and `state`.

In the sources the layers are `mygo/core`, `mygo/state` and `mygo/ui`
(`ui/kit`, `ui/mcu` and `ui/shapes` are part of the UI layer); `core` knows
nothing of the others, and `state` only knows `core`.

## Plugin profiles

vfox lists, installs, selects and removes versions the same way for every plugin,
but plugins offer more, and none of it shows in the output of vfox: `vfox search
java tem` lists one distribution of Java where `vfox search java` lists OpenJDK
only, `nodejs@24` installs the newest Node.js 24, and plugins read environment
variables that move their downloads to a mirror and version files such as
`.nvmrc`. Without knowing this, an interface can only offer what every plugin has
in common, which is how the web interface of the first version came to show the
OpenJDK list of Java and nothing else ([#43](https://github.com/version-fox/vfox-plus/issues/43)).

A *profile* writes it down as data, which the three interfaces share: the choices
of a search, the shorthands of an install, the variables, the version files, the
filters, how version names read, and a guide, tips and links in both languages.
[Plugin profiles](profiles.md) describes the format, its sources (the user, the
plugin's own `lib/vfox-plus.json`, the online directory, the application and
inference) and its security rules. In the code:

- `core/profile` reads, checks and merges the files, and is plain Go without a UI
  framework; `core/profile/builtin` holds the files that the application ships,
  which `vfxtool prepare` copies from `shared/profile/plugins` into the assets.
- `state.Workspace` makes the registry with the shipped files, the files of the user
  and the cache of the online directory (`profile.Catalog`), which it refreshes in
  the background; the end-to-end build leaves the directory out. Each
  `state.EnvModel` has it for the platform of its environment (`Profiles`).
- `state.SdkDetailController` looks the profile of a plugin up by the name that
  vfox knows it by, then by the name that `vfox info` reports (a plugin added
  with `vfox add --alias` keeps its profile), reads the files of the installed
  plugin (`Files`: its own profile, what its Lua reads and whether it can detect
  installs), and looks again when either arrives or the registry changes. A search
  that changes with it lists again. `EffectiveProfile` is what an interface
  shows, with the inferred parts and the filters of the listed versions.
- The controller carries the chosen search and the chosen facets. `SetSearch`
  forgets the earlier list and the facets (the list loads when somebody asks for
  it); `ChooseSearch` is the same for a choice of the user and also hands it to a
  `SearchMemory`, which `Workspace` implements with the `searches` setting, so that
  the choice survives the details and a restart and is the same in every
  interface. `EnvModel.SetPluginVariable` checks a value against its variable and
  stores it in the extra environment of the environment, which every vfox process
  there runs with; the interfaces ask first for a value that the application did
  not ship (`Variable.NeedsConfirmation`).

The texts of a profile are written in both languages next to the data, not in
the catalogues, because the web interface gets them over HTTP and the page does
not carry the catalogues.

## Talking to vfox

The GUI never reads or writes vfox's files directly; everything goes through the
command line, as described in [the CLI contract](vfox-cli-contract.md). This
keeps the GUI correct across vfox releases and lets vfox keep its invariants.
The contract also lists the quirks of the current vfox output that parsers must
cope with.

Read-only queries run concurrently and are cheap (about 10 ms each); only
`vfox search` and `vfox available` may touch the network. In the other
[environments](environments.md), the same commands run through `wsl.exe`,
`docker exec` or `ssh`.

On Windows the application is a program of the window subsystem
(`-H=windowsgui`), and starts every process with no console window
(`core.HideConsole`): otherwise a console would flash on the screen for each
`vfox`, `wsl.exe`, `docker.exe`, `ssh.exe` or `cloudflared` that it runs.

## Settings

Settings of the GUI itself are stored as JSON:

- on Linux, `$XDG_CONFIG_HOME/vfox-plus/settings.json` (by default
  `~/.config/vfox-plus/settings.json`);
- on Windows, `%APPDATA%/vfox-plus/settings.json`.

The folder is always a whole path. Where there is none to be had (no `HOME`, and no absolute
`XDG_CONFIG_HOME`, on Linux; no `APPDATA` on Windows), the application does not start, and says which
variables it needs: it keeps nothing in the folder that it was started in. The lock of the tasks
(`tasks.lock`), the [notices](#the-notices) (`notices.json`), the profiles of the user, and the certificate and the key of the server for other devices
(`serve-cert.pem` and `serve-key.pem`) are kept in the same folder, so none of them goes there either.
The desktop application also keeps the size, the place and the maximized state of its window there
(`window-state.json`, mygo's `WindowOptions.StateKey`); the end-to-end build keeps none, so that its windows
are the ones that a scenario asks for.
A `settings.json` that is a link, such as one to a file that a dotfile manager keeps, is written through:
the link stays, and the file that it leads to is replaced, with the mode that it had.

The settings, the notices, the cache of the online directory of the profiles, what the gateway remembers, the records of the
phone app, `cloudflared`, the vfox that the application installs, the files of an update and the file that an export of
the settings is written to (which keeps the mode of the file that it replaces, or is 0600 where it is new) are written the same
way, by [`mygo/internal/atomicfile`](../../../mygo/internal/atomicfile/atomicfile.go): into a new file in the folder of
the file, which is synced to the disk and then renamed over it, so that a crash leaves the old content or the new
one and never a part of it. The links are followed, except to a vfox that the application installs, which replaces a
link with the program as the installation in an environment does. On Windows, where another program that holds a
file open for a moment, such as a scanner of viruses, keeps it from being replaced, the rename is tried again for
two seconds, and a file that is read-only is replaced as on Linux.

The file may start with a byte order mark, as some editors of Windows write it (UTF-8, or the UTF-16
of PowerShell). A file that cannot be used, because it is not a JSON object or cannot be read, is not
replaced when the next setting is saved: it is renamed `settings.json.invalid-<date>-<time>`, the
log says so, and the application starts with the defaults. Changes made at once are saved in order,
so that the file ends as the latest settings are. A change that cannot be saved, as in a folder that
cannot be written in or on a full disk, is used all the same until the application ends: the desktop
says that the settings could not be saved, and why (`settingsNotSaved`), instead of that they were,
for every change that it makes, such as the labels of the rail, a project or the vfox that it is to run;
another device that made the change is answered the refusal `settingsNotSaved`, with the reason
([Errors](remote-protocol.md#errors)), which the web interface and the phone take as a change that was made: they
read what it changes again, keep what was chosen and offer its Undo, and say the reason; and the next save that works, of a change that changes nothing too, writes it with what changed since
(`SettingsController.SaveError`). An installation of vfox whose choice of the program cannot be saved
ends as failed, with that reason (`SettingsNotSavedError`): vfox is installed and runs, and trying
again saves it.

| Key                | Type            | Default      | Meaning                                                    |
| ------------------ | --------------- | ------------ | ---------------------------------------------------------- |
| `theme`            | string          | `"system"`   | `system`, `light` or `dark`.                               |
| `useSystemColor`   | boolean         | `true`       | Derive the colours from the desktop accent colour.         |
| `seedColor`        | integer (ARGB)  | `0xFFF28C1B` | Seed colour when the accent colour is not used.            |
| `motion`           | string          | `"system"`   | `system`, `full` or `reduced`: how much the window moves (see [motion](design-system.md#motion)). |
| `language`         | string          | `"system"`   | `system`, `english` or `simplifiedChinese`.                |
| `vfoxExecutable`   | string          | absent       | Path of vfox on the computer; absent means "detect".       |
| `extraEnvironment` | object          | `{}`         | Extra environment variables for vfox on the computer, e.g. mirrors. |
| `projects`         | array           | absent       | The folders of the [projects](ui-spec.md#projects) on the computer that the person added, in that order: `["/srv/payments-api"]`. An entry that is not text, is empty or is there already is left out. |
| `ignoredFindings`  | array           | absent       | The findings of [the health](ui-spec.md#findings) that the person ignores on the computer, as `vfox doctor --ignore` names them: `["sdk.drift:flutter@3.47.7-x64"]`. The application applies them to the report itself. |
| `environments`     | object          | absent       | The `vfoxExecutable`, `extraEnvironment`, `projects` and `ignoredFindings` of the other [environments](environments.md), by their ID: `{"wsl:Ubuntu": {"extraEnvironment": {}, "projects": ["/srv/payments-api"]}}`. |
| `sshHosts`         | array           | absent       | The [SSH hosts](environments.md#ssh-hosts) that the person added, in that order: `[{"id": "ssh:0123456789ab", "name": "Build box", "destination": "ci@build.example.com", "port": 2222, "identityFile": "~/.ssh/build"}]`, where `port` and `identityFile` may be absent. An entry that is not valid is left out. |
| `railExpanded`     | boolean         | `false`      | Whether the navigation rail shows its labels.              |
| `overviewList`     | boolean         | `false`      | Whether the overview lists what is in use rather than drawing its [map](ui-spec.md#overview). |
| `activityView`     | string          | absent       | Retired: the picture of the overview is that of the kind of task that it shows, and nobody chooses it ([the pictures of the functions](design-system.md#the-pictures-of-the-functions)). Read only, so that it is dropped from the file and from an import, and never written. |
| `groups`           | list            | `[]`         | Groups of projects, each a name, its project folders and the versions set on it. |
| `editor`           | string          | `""`         | The command that opens a project folder (the desktop only). |
| `lightweight`      | boolean         | `false`      | Closing the window leaves the application running without it, in the tray, whether or not other devices may connect. |
| `webRemote`        | boolean         | `false`      | Let other devices on the network connect, over HTTPS: the Docker gateway, phones and other computers. |
| `webInterface`, `remoteAccess` | boolean | absent | Retired: the application serves no web interface on its computer. Read only, so that they are dropped from the file, and never written. |
| `webPort`          | integer         | absent       | The port that other devices connect to, from 1024 to 65535; absent means 8369. |
| `webPublicAddress` | string          | absent       | The address at which something else publishes the server for other devices, such as `https://vfox.example.com`: a reverse proxy, a tunnel or the gateway. Pairing links and the code then carry it. |
| `webCertificate`, `webKey` | string  | absent       | The PEM files of the certificate and the private key that other devices get; absent means a certificate that the application makes for itself. |
| `searches`         | object          | `{}`         | What was chosen to list for a plugin, by its name: `{"java": "tem"}`. The default has no entry. |
| `updateMirror`     | string          | `""`         | Mirror prefix for GitHub, e.g. `https://gh-proxy.org/`. Empty means direct. The settings page and the API save only an `http://` or `https://` address. Used for self-updates and for [installing vfox](ui-spec.md#installing-vfox), whose files are checked by the SHA-256 that GitHub publishes, and, only where it is an `https://` address, for the install script of vfox and the online directory of plugin profiles (see [Self updates](#self-updates)). |

Unknown keys must be preserved or ignored, never rejected.

The vfox configuration (proxy, registry, storage directory, …) is **not** part
of these settings: it belongs to vfox and is edited through `vfox config`.

## Locating vfox

If no executable is configured, the GUI searches `PATH`, then the usual install
locations that a desktop launcher's `PATH` often lacks:

- on Linux: `/usr/local/bin`, `/usr/bin`, `~/.local/bin`, `~/bin`,
  `~/.linuxbrew/bin`, `/home/linuxbrew/.linuxbrew/bin` and `/snap/bin`, looking
  for `vfox`;
- on Windows: `%ProgramFiles%/vfox`, `%LOCALAPPDATA%/Programs/vfox`,
  `%LOCALAPPDATA%/Microsoft/WindowsApps`, `~/scoop/shims` and `~/.vfox/bin`,
  looking for `vfox.exe` (`PATH` is split at `;`, and its entries may be quoted).
  Windows takes the names of variables in any case: it writes `PATH` as `Path`.

The user can also pick the executable. If vfox is missing or broken, the GUI explains how to install it
and keeps the settings reachable. [Other environments](environments.md#looking-inside) look for it
in the same places, with their own `PATH`.

## Self updates

`core/update` checks the GitHub releases of `version-fox/vfox-plus` and
downloads the asset for the platform: `GET
https://api.github.com/repos/version-fox/vfox-plus/releases/latest` gives the
newest tag and its assets, and the download goes to
`https://github.com/.../releases/download/...`, optionally prefixed with the
`updateMirror` setting such as `https://gh-proxy.org/` where github.com is
slow. The check itself is direct; the mirror applies to the download, which
falls back to direct when the mirror fails. Nothing installs itself: the
`.deb` is left for `dpkg`, the `.snap` for `snapd` and the `.msixbundle` for the
installer. The release workflow publishes the names below.

The mirror serves three things, by one rule. What is kept only when it matches the SHA-256 that the API of GitHub gives
over https, the packages of the updates and the archive of vfox that the application installs
([`update.Download`](vfox-cli-contract.md#installing-vfox)), goes through any mirror, `http://` too: the digest decides
whether it is kept, and a download that does not match is made again from GitHub. What nothing checks so, the install
script of vfox, which is piped into `bash` as it is, and the [online directory](profiles.md) of plugin profiles, whose files
are checked against an index that comes the same way, goes through the mirror only where it is an `https://` address,
and else straight to its `https://` origin on GitHub, so that no channel that anyone on the path can change carries it.
`update.HTTPSMirror` decides that for both, so that they keep to the same rule. A mirror that is no address at all comes to
the same for the three: the first two take the origin, and a download through it fails and is made from GitHub.

On Linux the file is the one of how the running copy was installed
(`update.CurrentInstallation`, told once from where its program is), because a
package of another kind would install a second copy beside the first: the `.deb`
for a copy whose program is in `/usr/lib/vfox-plus`, where the `.deb` puts it, the
`.snap` for one inside the folder that `SNAP` names (the program of a process whose
file an update replaced, which the kernel marks with `(deleted)` after a space,
counts as it did before), and the `.tar.gz` for any other. A release that lacks the file of that
kind offers none, only its page. `TestPlatformAssetFollowsHowTheApplicationWasInstalled`
and `TestDetectInstallation` lock the choice:

| Platform | File |
| --- | --- |
| Linux amd64, from the `.deb` | `vfox-plus_<version>_amd64.deb` |
| Linux arm64, from the `.deb` | `vfox-plus_<version>_arm64.deb` |
| Linux amd64, from the snap | `vfox-plus_<version>_amd64.snap` |
| Linux, from the `.tar.gz` or built from source | `vfox-plus-<version>-linux-x64.tar.gz` / `vfox-plus-<version>-linux-arm64.tar.gz` |
| Windows x64/arm64 | `vfox-plus_<version>_x64.msix` / `vfox-plus_<version>_arm64.msix`, else `vfox-plus_<version>.msixbundle` |

The other asset of a release, the APK of the phone app, is not offered: the check looks only at the names above. The
files of a release are those that `vfxtool check-assets` takes (`shared/tooling/internal/release/assets.go`), which the
[release](contributing.md#release) lists.

A download keeps the name of its asset, which `apt` (it takes no file that does not
end in `.deb`) and the installer of Windows go by. It goes into a new folder of the
temporary directory, `vfox-plus-update-<random>`, that only the user can enter, so
that no other program replaces the file between the check and the installation,
first as `<name>.part`: the file has the name of the asset only once its sha256 is
the digest that GitHub publishes, so that a download that was cut short never looks
whole. A download that does not match is removed with its folder.

The desktop checks once silently on startup and fills the settings page; the
update section there (`updateSection`) has the check button, the mirror field,
and the download button with the releases page next to it. An update that is
newer than `ui.Version` shows the download; otherwise the page says up to
date. The remote API carries the `updateMirror` setting (`GET` and
`PUT /api/settings`), and no interface of other devices checks for updates: the
update belongs to the machine the application runs on.

## Dependencies

Every runtime dependency must fall in Category A or B of the license
classification of the Apache Software Foundation
(see <https://www.apache.org/legal/resolved>): what the ASF allows in its
products may be used here — permissive licenses (for example Apache-2.0,
MIT, BSD, Unlicense) or weak-copyleft licenses (for example MPL-2.0,
EPL-2.0). Category X (strong copyleft such as GPL and AGPL) is excluded.
Category B dependencies ship under their own license and its conditions
(their notices stay intact and their source stays obtainable); the
application links them unmodified. mygo, the framework of the application, is under the MIT license, and
the Go modules it links are purego under the Apache License 2.0, the text
shaper `go-text/typesetting` under the Unlicense or a BSD license, and the
`golang.org/x` modules under BSD licenses, as is the Go standard library; the
TOML parser `BurntSushi/toml` (MIT), the one that vfox uses, reads the `.vfox.toml` of a project; the
QR encoder `skip2/go-qrcode` (MIT) encodes the pairing link of the settings as a
QR code for the phone app to scan (the phone app reads the QR code of a photo or of a picture with mygo's
camera plugin, which uses the system's reader and needs no Go decoder); the
file lock `gofrs/flock` (BSD-3-Clause) takes the cross-process locks of the tasks on files, and
a wait for it can be ended with a context, which is how cancelling a task ends it (Nodra, the state library of
[Awesome MyGo](https://awesomemygo.dev/state), depends on it, and its five files start no process and open no socket); the
ports in `mygo/ui/mcu` and `mygo/ui/shapes` are of libraries under the Apache
License 2.0 and the MIT license, and their notices ship with the application
([`mygo/NOTICE.txt`](../../../mygo/NOTICE.txt)). The application does not link GTK 4,
GLib, Pango and Cairo, which are under the LGPL: mygo loads them from the system
when it starts, and the package depends on them as declared in
`vfxtool runtask` (`shared/tooling/internal/runtask`). The tray icon on Linux needs no library
of its own: mygo speaks the protocol of the panels over the session bus with the GLib that it has
loaded (see [The tray](#the-tray)). The public tunnel runs `cloudflared`
(Apache-2.0), which the application downloads only when the person turns the tunnel on (see
[Remote front ends](#remote-front-ends)). The tests of the SSH hosts in
`mygo` additionally use `golang.org/x/crypto` (an SSH server, BSD-3-Clause), which the application
never builds. The application
ships no strong-copyleft (Category X) code; weak-copyleft (Category B)
dependencies, if any, ship under their own license terms. The build tooling
in `shared/tooling` (`vfxtool`, never shipped in the application) additionally
uses `go-github` (the GitHub API for the memory report),
`nfpm` (Debian packaging as a library), `go-licenses` (license classification for
the license collector), `go-getter` (resumable downloads with a checksum, for the
package prefetch and the npm package of the icons, and the download and unpacking
of the zip of osslsigncode for `vfxtool sign-msix`), `chromedp` (starts Chrome and speaks the DevTools Protocol for the
measurement of the web heap and the screenshots of the web interface, MIT),
`golang.org/x/image` (the vector rasterizer that draws the
Windows logos, BSD-3-Clause), `go.yaml.in/yaml/v3` (reads the paths that a workflow
runs on, for `vfxtool check-ci`; MIT and Apache-2.0), `golang.org/x/tools` (the parser of the coverage
profiles, BSD-3-Clause) and `golang.org/x/sys` (the Windows calls of
`vfxtool sign-msix`: the token for the elevation, the certificate store;
BSD-3-Clause) and `godbus/dbus` (the session bus, for the stand-in for the host of the tray icons that
the end-to-end tests use, and for what they ask of GNOME Shell; BSD-2-Clause), all Category A. The
linter of the profiles that `vfxtool profile lint` runs, `core/profile/cmd/profilelint`, is a program of
the `mygo` module, which therefore declares the one dependency that it adds: `santhosh-tekuri/jsonschema`
(validates every profile against [its schema](profiles.md#describing-your-plugin); Apache-2.0, Category A),
which only that program imports, so the application never builds it, as a test of the program checks with
`go list -deps` of the desktop application and the phone app. The icons are Material Symbols Rounded by Google (Apache-2.0),
which `vfxtool prepare` cuts out of the npm package `@iconify-json/material-symbols` that
`shared/icons.json` pins: the package is downloaded and checked at build time, never linked,
and only the SVGs of the symbols in use are embedded. The Windows `.msix` and `.msixbundle` need no
additional runtime dependency: the Go executable is self-contained and the
package carries its own logos.
Prefer the platform and the official libraries of a technology over third-party
packages, and document why each dependency is needed next to its declaration.

The license gate is `vfxtool golicenses`, which `vfxtool prepare` runs and which fails the
build for a module that cannot be shipped. What a program compiles in depends on the system
that it is built for (the Windows program reaches modules that the Linux one does not, and
the phone app is a program of its own), so the gate lists the modules of every build that
ships: the desktop application for Linux and for Windows, each for amd64 and arm64, and the
phone app for each ABI of Android. For each module it reads the license files of the
directory of every package that a build imports, and of the directories above it up to the
root of the module. It accepts Apache-2.0, MIT, BSD-2-Clause, BSD-3-Clause, ISC and the
Unlicense (Category A), and MPL-2.0 and EPL-2.0 (Category B). A module with a license file
that has any other license that the classifier recognises, such as GPL or LGPL, fails the
build, even when another file of the module is MIT. So does a module with a license file in
which the classifier recognises no license, a `NOTICE` apart. The gate reads the notices of a
file as well as the texts of licenses: a header or a sentence that puts code under a license
of the GPL family, or an SPDX identifier of one, fails the module, also in the file of a
license that can be shipped. A module that is dual-licensed, or whose such file someone has read, and that the
application uses under a license that can be shipped, is named in `allowed` of
[`golicenses.go`](../../../shared/tooling/internal/golicenses/golicenses.go), with the license that it is used under;
none is named today. The license texts of all the modules are in one file, `licenses.txt`,
which every build embeds: the Linux packages install it, and the desktop application and the
phone app show it.

### Choosing a dependency

Look for a library before writing the code, and write the code only when none
fits. A third-party library is adopted when all of this holds:

- its license is in Category A or B (above);
- it has more than 1,000 stars on GitHub;
- it has had a release in the last six months: a tag, a GitHub release or a
  publish to its registry (the pseudo-version of a Go module is no release);
- it is in wide use: more than 200,000 downloads in the last 30 days where its
  registry counts them (npm, PyPI, crates.io; the pulls of Docker Hub for an
  image), and where nothing counts them (Go modules, GitHub Actions, dev
  container features) more than 1,000 dependents: the "Used by" of GitHub, or
  for a Go module the "Imported by" of pkg.go.dev, all major versions together.

The ecosystem of mygo is young, so a library that is listed on
[awesomemygo.dev](https://awesomemygo.dev/), or that something listed there
depends on, needs only a license in Category A or B and a look at its source
for malicious behaviour (no `os/exec`, network access, `unsafe` or `init()`
that it does not need, no binaries or encoded blobs, no advisories): its stars,
its downloads and its releases do not count. Say which of the two rules a
dependency meets in the comment next to its declaration.

Meeting the rule does not make a library fit: one that is a thin wrapper over
the standard library, that needs cgo (the application is built without it), or
that is much heavier than the code it would replace, is not adopted. The rule
is for a dependency that is added; those that are here already stay while they
do their job.

## Memory

Low memory use is a goal of the project. The application:

- keeps lists lazy (the version list of Node.js alone has close to 900
  entries, and the output of a task, up to 2000 lines, is a list that builds
  only the lines in view);
- keeps the newest 500 lines of each finished task in memory (2000 while it
  streams) and forgets finished tasks past 50; a failed task keeps its full
  log on disk, pruned to the newest 20 files;
- ships only the icons it uses, the symbols that `shared/icons.json` names, outlined and filled (about 1.1 KB of
  SVG for each symbol), parsed when first drawn;
- stops animations that are not visible, and draws no transitions on the desktop,
  whose layers stay allocated (see [the design system](design-system.md#motion));
- frees what drawing grew the Go heap by two seconds after the last frame, and gives the heap of C the
  pages that the frames left in it, at most once a second while the window draws and again when it rests;
- takes the pages of its executable and of its libraries that the start ran once out of its mappings,
  two seconds after the first frame and each time the window rests: they stay in the page cache of the
  system and map again where the code runs (see
  [the memory page](memory.md#the-pages-that-a-start-ran-once));
- avoids caching data that vfox can produce again cheaply;
- without its window, tells the system that it does not want the pages of its files for now
  (the resident set falls by 11 MB), and the Go scheduler uses at most four processors, which
  keep caches of memory of their own (see [the memory page](memory.md#the-lightweight-mode)).

[The memory page](memory.md) records what the application uses.

## Remote front ends

The application is a desktop application and has no command line: it takes no arguments, and
what else it does is a matter of its settings. One of them is whether other devices may connect.
The package `mygo/pair` holds the server for them, and a `Host` runs it as the settings say; the
window and the pages of the paired devices both write those settings. The application shows no
web interface on the computer it runs on: the Docker gateway serves the interface to browsers, and the
phone app is a native client of the same API, with screens of its own.

```mermaid
---
config:
  theme: base
  themeVariables:
    fontFamily: "system-ui, -apple-system, 'Segoe UI', 'Noto Sans', 'Noto Sans CJK SC', 'PingFang SC', 'Microsoft YaHei', sans-serif"
    lineColor: "#7C79A8"
    primaryColor: "#FFE9D0"
    primaryBorderColor: "#F28C1B"
    primaryTextColor: "#3B2200"
    clusterBkg: "#F4F2FF"
    clusterBorder: "#B9B3F5"
    titleColor: "#1E1470"
    edgeLabelBackground: "#FFFFFF"
  flowchart:
    curve: basis
    wrappingWidth: 320
    subGraphTitleMargin:
      top: 10
      bottom: 8
---
flowchart TB
    accTitle: How the settings decide whether other devices connect
    accDescr: The settings webRemote, webPort and the certificate are read by the Host. With webRemote on, it runs a server over HTTPS for the Docker gateway, phones and other computers. The window makes the pairing links, and the paired pages change the settings.
    set(["<b>Settings</b><br/>webRemote · webPort<br/>webCertificate · lightweight"]) --> host("<b>pair.Host</b><br/>follows the settings,<br/>starts and stops at once")
    rem("<b>Remote server</b><br/>0.0.0.0, the port of the settings,<br/>HTTPS only,<br/>sessions of 24 hours")
    host -->|webRemote| rem
    rem --> b2(["<b>The gateway, phones<br/>and other computers</b>"])
    win(["<b>The window</b><br/>Pair a phone"]) -->|"RemoteLink"| host
    web(["<b>Paired pages</b><br/>Other devices · Lightweight mode · Quit"]) -->|"PUT /api/web · POST /api/quit"| set

    classDef cfg fill:#E4E0FF,stroke:#5A4BE8,color:#1E1470,stroke-width:1.5px
    classDef own fill:#FFE9D0,stroke:#F28C1B,color:#3B2200,stroke-width:1.5px,rx:12,ry:12
    classDef client fill:#17123F,stroke:#17123F,color:#FFFFFF,stroke-width:1.5px
    class set,win,web cfg
    class host,rem own
    class b2 client
    linkStyle default stroke-width:2px
```

- **Other devices** (`webRemote`) start a server on `0.0.0.0` and the port of the settings, which
  speaks HTTPS only, and which `pair.NewServer` refuses to start without a certificate. The
  certificate is the one of `webCertificate` and `webKey`, or one that the application makes for
  itself next to the settings (`EnsureServerCert`), whose fingerprint the settings show for
  comparison. *Pair a phone* mints a link for it (`Host.RemoteLink`), with an address of the computer
  that the user chooses in it, and draws it as a QR code (`pair.QRMatrix`). Turning it off closes
  the server and every connection it holds, the server-sent events of the paired pages included,
  and with it the sessions. A port that is taken, or a certificate that does not load, is what the
  settings report: `Status.RemoteError`. A port that another program has when the person changes it
  is refused before anything is saved, and the server that was running is left alone (`Host.Change`,
  which binds the new port first); so is a certificate that the server cannot serve with
  (`pair.CertificateError`: `Host.Change` loads it before it saves it). The window and the paired pages
  change the connections through `Host.Change` both, and the window asks first while devices are paired,
  since the restart of the server ends their sessions. A start that failed is not recorded as applied, so
  the next `Host.Apply` tries again: any change of the settings makes one, and so does the same port saved
  again, once the program that had it has let it go.
- **A public address** lets a device outside the network of the computer connect. The setting
  `webPublicAddress` names where a reverse proxy, a tunnel or the gateway of the person publishes
  the server. The switch *Public tunnel* of the settings publishes it through a Cloudflare quick
  tunnel instead (`pair.Tunnel`), after a confirmation: the application runs `cloudflared` (the one
  that `VFOX_PLUS_CLOUDFLARED` names, one beside the application or on `PATH`, or a pinned release
  that it downloads once and checks by its SHA-256, `pair/cloudflared.go`), takes the random
  `trycloudflare.com` address that it prints, and ends it with the server. Pairing links and the
  code carry the public address. A tunnel that ends on its own, because `cloudflared` exits, is taken
  down with its address, and the settings say why (`Status.TunnelError`). The program is started with
  `core.StartBound`, so that it ends with the application however that ends, since a tunnel that
  outlives it goes on forwarding its address to `127.0.0.1` and the port, which reaches whichever
  program listens there next. On Linux the kernel sends it SIGKILL when the thread that started it
  ends (`Pdeathsig`; one goroutine that holds its thread starts the program and waits for it, since a
  thread of Go ends only when a goroutine that locked it does), and on Windows it runs in a job that
  ends its processes with the last handle to it (`JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`, in the code
  of `mygo/core/process_windows.go` that holds the processes of the tasks), which the system closes
  when the application ends. Either way the program ends when the application stops
  it: `App.shutDown` closes the host, and the tunnel with it, on every way to quit that runs it (the
  quit of the window, SIGINT and SIGTERM, which mygo turns into a quit, the end of a session, and
  `os.Exit` after a failure of the window), and not when the application is killed or crashes, or
  gets a second signal, which mygo answers by exiting at once.
- **Settings are applied at once.** `Host` listens to the settings and applies the difference
  (`Host.Apply`); it notifies its own listeners, which the window redraws on and the paired pages
  learn of by a `web` event.
- **The paired pages** can change how other devices connect, and quit the application
  (`PUT /api/web`, `POST /api/quit`, same-origin and paired only). A change that ends their own
  connection is answered first and applied a moment later.
- **The paired devices** are recorded by the server (`mygo/pair/devices.go`): each has an ID, what its
  `User-Agent` said it is, who invited it, and a session that it renews or that ends. The settings list
  them and revoke them, which ends the session of a device and of those that it invited, with the links and the
  streams (`Host.Devices`, `Host.Revoke`), as the routes of [the remote protocol](remote-protocol.md#devices) do. The
  record is a `pair.Registry`, which the [gateway](#the-gateway) keeps of its browsers too: the links, the sessions and
  revoking are written once, for both.
- **The end-to-end build** (the `e2e` tag) also starts a loopback server (`LocalLink`), when `VFOX_PLUS_E2E_LINK`
  names the file for its link. That link pairs the gateway that the tools picture and measure the interface through. The builds that are released have none
  (`mygo/pair/loopback_e2e.go` and `loopback_off.go`).

### The window and the lightweight mode

One application runs per user. `RequestSingleInstanceLock` of mygo makes a second one forward
its start to the first and end, and the first opens its window (`App.showWindow`) or, if it
has one, brings it to the front. The end-to-end builds, which tests start whatever else runs,
skip the lock.

```mermaid
---
config:
  theme: base
  themeVariables:
    fontFamily: "system-ui, -apple-system, 'Segoe UI', 'Noto Sans', 'Noto Sans CJK SC', 'PingFang SC', 'Microsoft YaHei', sans-serif"
    lineColor: "#7C79A8"
    primaryColor: "#FFE9D0"
    primaryBorderColor: "#F28C1B"
    primaryTextColor: "#3B2200"
    clusterBkg: "#F4F2FF"
    clusterBorder: "#B9B3F5"
    titleColor: "#1E1470"
    edgeLabelBackground: "#FFFFFF"
  flowchart:
    curve: basis
    wrappingWidth: 320
    subGraphTitleMargin:
      top: 10
      bottom: 8
---
stateDiagram-v2
    accTitle: The window and the lightweight mode
    accDescr: The application starts with its window. When the window is closed it quits, unless the lightweight mode is on, in which case it keeps running without a window, releasing what the window held and putting an icon in the tray. Choosing Open in the menu of the icon, or starting the application again, opens the window again; quitting from the menu of the icon, from the settings, from a paired page or by a signal ends it.
    direction LR
    [*] --> window: start
    window --> quit: window closed,<br/>lightweight off
    window --> background: window closed,<br/>lightweight on
    background --> window: tray icon ·<br/>started again
    background --> quit: Quit · signal
    window --> quit: Quit
    quit --> [*]

    classDef busy fill:#FFE9D0,stroke:#F28C1B,color:#3B2200,stroke-width:1.5px
    classDef stop fill:#ECEBF3,stroke:#8E8BA8,color:#2B2840,stroke-width:1.5px
    class window busy
    class background busy
    class quit stop
```

Closing the last window (`OnWindowAllClosed`) quits the application, unless
`Settings.Lightweight` is on (it needs no other devices: it is the option to minimize to the tray). Then `App.releaseWindow` lets go of
everything that the window held (the widgets, the page, the lists, the listeners on the tasks,
the work that was meant for the window), puts the icon in the tray (see [The tray](#the-tray)), and
returns the memory of Go to the system, and two seconds later, if the window is still closed, tells the
system that it does not want the pages of its files (`App.scheduleTrim`, see
[Memory](memory.md#what-the-application-does-about-the-pages-of-files)); a window opened later starts from a clean state. Tasks,
the server for other devices and its sessions go on, since they are not the window's. The toolkit of mygo (GTK 4 and its libraries) stays loaded, which is
why the lightweight mode saves a few MB and not the most of the memory (see
[Memory](memory.md#the-lightweight-mode)).

State-changing commands stay serialized even when two models do run side
by side (for example the applications of two users on one vfox data directory, a second
application of one user with settings of its own, or the end-to-end tests): every task holds
cross-process locks (`core.ProcessLock`) while its vfox process runs, in addition to the
in-process queue. A task of the computer first locks each data directory of vfox that its command
may change, as vfox 1.1 finds them in the environment that the application gives it
(`vfox.DataDirectories`): the folder of vfox in the home folder (`~/.version-fox` where it is
there, else `~/.vfox`), which holds the `.vfox.toml` and the links of the global scope; `VFOX_HOME`
where it is set, which holds the plugins and the installations; and the folder of
`storage.sdkPath` where one is set, which holds the installations, and which `vfox config
storage.sdkPath` says before the task takes its locks, a question that ends with the task as its
waits do. Then the task takes `tasks.lock` next to the settings, which is all that a vfox+ from
before the locks of the data directories takes, so that the two exclude each other while both are in
use. Every task takes the locks of the data directories in the order of what the directories are,
their inode and then their device (the index and the volume of their file on Windows;
`core.CompareDirectories`), whatever vfox keeps in each: first, for each, the directory itself (on
Windows the file of the computer that stands for it) and the lock file inside it, then, in the same
order, the lock files beside the directories
(`core.LockDataDirectories`), and `tasks.lock` after them. So no two tasks wait for each other, even
where the `VFOX_HOME` of one is the `storage.sdkPath` of the other.
A task of another environment takes the lock of its environment next to the settings,
`tasks-<hash>.lock`, and then the locks of the data directories there, in the same order, which the
wrapper that runs vfox takes with `flock` where the environment has it
([Running commands](environments.md#running-commands)).

The lock of a data directory (`core.NewDataDirectoryLock`) is on the directory itself, which Linux
locks with flock(2), and on a lock file. Windows locks no folder: there a file of the
computer stands for the directory, `%ProgramData%\vfox-plus\locks\<volume>-<index>.lock`, named
after the serial number of its volume and the index of its file, so that every task of the computer
takes the same one by every path to the directory, whatever its user may write in or beside it. The
users of the computer share that folder: each may make a file in it, and lock those of the others,
which they may read. Nothing is made in the folder of `storage.sdkPath`, since `vfox migrate` (vfox
1.1.1) refuses to move a folder of installations that holds anything that vfox did not put there. A
lock on a directory, like the file of the computer, holds on one machine only, also for a directory
on a network file system such as NFS, whose server holds a lock on a file there for every machine;
so the lock file in or beside the directory is what two machines that share a folder see of each
other:

- the folders of vfox, the one in the home folder and `VFOX_HOME`, hold the lock file
  `.vfox-plus.lock` inside, except where `storage.sdkPath` names one of them;
- the folder of `storage.sdkPath` has its lock file beside it, `<directory>.vfox-plus.lock`, in the
  folder that holds it: for `/mnt/share/vfox-sdks`, the file `/mnt/share/vfox-sdks.vfox-plus.lock`
  (links are resolved first; where the system cannot say where the folder leads, as on a volume of
  Windows without a drive letter, its path is taken as it is written). The task makes it where the
  user may write that folder, and locks it where it is there; where it can be neither made nor
  locked, as beside `C:\sdks` for a user who may make no file in `C:\`, the lock on the directory
  (on Windows the file of the computer) is all, and the task runs. Two machines therefore wait for
  each other only where the folder that holds that of
  the installations is shared too: where `storage.sdkPath` is the mount point of the share itself,
  name a folder below it. The file stays after the tasks, and where `vfox migrate` has moved the
  installations away; it may be deleted while no vfox+ runs.

The file beside a directory also locks one that cannot be locked itself, as one that the user may
not read or on a file system that does not lock folders, and Windows, which locks no folder, takes it
for every directory, besides the file of the computer. A directory is locked where any of these can
be taken. A data directory that is not there is not locked: it holds nothing that a command could break, and vfox
makes it. Two paths that name one directory, as a link does, lock it once. A lock file is made as
writable as the directory that it locks, whatever the umask of the user who makes it
(`core.SharedLockMode`: readable by everyone, and writable by the group or by everyone where they
may write the directory), so that the other users who may change the directory may open it for
writing; a file that the user may only read, made by another user, is locked open for reading,
which flock(2) and LockFileEx allow (a lock that flock emulates over NFS does not). A directory
that cannot be locked at all, such as a folder of installations that the user may not read in a
folder that they may not write, is not locked: the log of the application and that of the task say
so, the latter in a line that is not the summary of the task, and the command runs. Taking
`tasks.lock` makes the file and its folder where they are missing, as on a computer where no
setting was saved yet.

Another process may hold a lock for as long as it likes, and the task that waits for it shows as
running. Each wait is made with the context of the task (`ProcessLock.LockContext`, which asks for
the lock every 50 ms), so cancelling the task, or disposing of the queue, ends it at once: the task
ends cancelled and with no start time, since its command never starts (the queue looks at the
status once more after it has the locks), and the next task of the environment takes its place.

### The tray

While the application runs without its window, an icon in the tray stands for it. It is supported on
the two desktops that the application is tested on: Windows 11, where it is in the notification area,
and GNOME, where the AppIndicator extension of the shell shows it in the panel (Ubuntu enables the
extension). Others are not supported: KDE Plasma and the desktops whose tray is of the old kind (XEmbed)
are for the user to leave for GNOME, or to do without the icon, as the application then runs without
it. The code does not refuse them (on Linux the icon is made wherever a StatusNotifierWatcher is on the
session bus), and nothing of it is tested or promised.
Its menu has *Open vfox+* and *Quit vfox+*. It is the way back to the window, and the way to end the
application, that a process without a window would otherwise lack. The code is `mygo/ui/tray.go`, with
the icon, which is mygo's on both systems, in `mygo/ui/tray_native.go`, and what differs between the
systems in `mygo/ui/tray_linux.go` and `mygo/ui/tray_other.go`.

- **When.** `App.releaseWindow` makes the icon (`showTray`) as it lets go of the window, and
  `App.openWindow` removes it (`hideTray`), so the application has no icon while it has a
  window, and the state in which the memory matters most holds nothing for it.
- **The identity.** On Linux the icon is an item of the StatusNotifierItem protocol, which mygo serves on
  the session bus itself, not through a library of the desktop. The item has the ID
  `PROGRAM-dev.vfox.VfoxPlus` (mygo puts the name of the program before the ID of the application), by which a
  desktop keeps the settings it has for the icon. Each appearance is a new item with a connection to the bus of
  its own and a name of its own, `org.kde.StatusNotifierItem-PID-N-UNIQUE`, with a counter and the unique name
  of the connection. Opening the window closes the connection, so the desktop takes the icon out of its panel and
  forgets the item; closing the window again makes the next item, under the next name. On Windows the ID keeps
  the place that the user gave the icon. A new item for each appearance is the protocol's way, and it is the one
  that GNOME Shell handles. The library that the application loaded first (libayatana-appindicator3) kept one
  item for the life of the application: GNOME Shell kept the indicator it had for an item that registered again
  under the same ID, hidden, so the icon stayed out of the panel after its first appearance, and each appearance
  left a hidden indicator behind (about 1.6 MB of the shell's memory each time). `vfxtool e2e-run tray-gnome`
  checks both.
- **A seam, like the window.** `desktop.newTray` takes `trayOptions` (the PNG, the tool tip, the
  entries as label and click, and what a click does) and returns a `trayIcon` (`Update`,
  `Destroy`). `newNativeTray` calls `mygo.NewTray`. The tests replace it with a recorder (`fakeTray`) that clicks
  the entries.
- **The menu is the way back.** On Linux the item is a menu (`ItemIsMenu`), so a click on the icon shows
  it. The application listens to no click there (`listenClicks`): the item then refuses `Activate`, which has a
  desktop that would call it open the menu, and keeps the AppIndicator extension of GNOME from holding the menu
  back for the time of a double click. On Windows a click brings the window back.
- **The icon waits for a host.** The icon is shown by the host of the icons on the session bus, the
  StatusNotifierWatcher. Without a session bus there is no icon. With a session bus, but nothing that owns
  `org.kde.StatusNotifierWatcher`, the item is on the bus all the same, on its connection: mygo registers it
  when the watcher gets an owner, and again each time that the watcher starts over, as a shell does when it
  restarts with none of the icons it had. Registering starts no service.
- **A missing tray is not an error.** No session bus: one line in the log ("no icon in the tray: ..."), and the
  application goes on without it. Starting it again is still the way back. A bus that goes away ends the
  application as it ends other programs of GTK, since the session is over.
- **Removal.** The icon is removed by a goroutine after the choice that asked for the window returns, because
  the libraries of the desktop do not expect the owner of a menu item to disappear in the handler of the item
  (`hideTray`), and at once when the application ends (`OnWillQuit` → `removeTray`), because Windows shows the
  icon of a program that is gone until the pointer passes over it. On Linux, closing the connection of the icon
  takes it away in the same way. A choice of the menu is answered before the application acts on it, so the panel
  is not left without an answer by the icon that the choice removes.
- **Language.** The labels are in the language of the settings, which another device can
  change while there is no window to draw it: a listener on the settings (`refreshTray`) writes
  the menu again when the language changed.
- **The picture.** `tray.png`, 32 by 32 pixels, is the fox of the application icon without its
  plate (orange shows on a light panel and on a dark one). The repository holds no picture, so
  `vfxtool prepare` draws it with `appicon.RenderFox`, `mygo/assets` embeds it, and it is
  ignored by git like the other collected assets. On Linux the item carries its pixels (the
  protocol's `IconPixmap`, alpha first, at the picture's size and the smaller sizes that panels draw), so the
  desktop finds no file for the picture.
- **Packaging.** Nothing is linked for the icon, and the package names no library for it: mygo speaks the
  protocol over the session bus, and the panel of the desktop draws the icon.

What the icon costs in memory is in [Memory](memory.md#the-tray-icon). It is tested at four levels:

- **The logic** by the unit tests of `ui`, which replace the tray with a recorder (`fakeTray`) that
  chooses the entries; the item of Linux itself is mygo's, which has its own tests.
- **The protocol** by a stand-in for the host of the tray icons, which a CI runner needs because it
  has no panel: package `trayhost` of the tooling owns `org.kde.StatusNotifierWatcher` on the session
  bus, reads the item and its dbusmenu as the AppIndicator extension of GNOME does, and chooses entries
  (godbus, BSD-2-Clause, is its one dependency, of the tooling alone). `vfxtool e2e-run tray`, a step of the `build` job,
  closes the window and checks the icon, its ID, its tool tip, its picture (the pixels that the item carries:
  a 32 by 32 fox, with no plate) and its menu, and that it refuses `Activate`, chooses *Open vfox+* (the window comes back and the item
  leaves the bus), checks that the application opens no link (a stand-in for the browser of the user, registered as the
  handler of the links, records none), and quits from the menu (the choice is
  answered, the application ends with the code 0, and its item leaves the bus). The host also leaves the bus and comes up again, as a shell does when it restarts: the icon takes
  its place with the new host. Then the application runs where no host has come up yet, and a host that comes up
  after the window has closed takes the icon (`tray-late`). Last, the mode that keeps the application in the tray is tried on its own, with other
  devices not allowed (`lightweight`): the person turns it on in the settings, closing the window leaves the application running with its icon,
  the icon brings the window back, and with the mode off again closing the window ends the application.
- **The shell** by a real GNOME Shell. `vfxtool gnome-session` runs a command inside Ubuntu's GNOME Shell 50
  without a screen (mutter serves Wayland without a GPU) with the AppIndicator extension enabled, in the container
  of `shared/sandbox/gnome.Dockerfile`, and `vfxtool e2e-run tray-gnome`, which the `tray-gnome` job runs, is the
  scenario against it: the application closes its window, and the shell puts an indicator for it in its panel,
  makes the menu of it (what it makes is read with `org.gnome.Shell.Eval`, which the shell serves in unsafe mode),
  chooses *Open vfox+* and *Quit vfox+* as the user does, by having the extension send
  the event of the click, and the application does what they say. The shell hides the icon when the window comes
  back. Each time the window closes, the panel shows the one icon of the application, and the indicator of the
  appearance before is gone. The shell drops the icon when the application ends, and is still up after it all.
- **Windows** by the `run-windows` job, which runs `vfxtool e2e-run fake`, `vfxtool e2e-run python`, `vfxtool e2e-run plugins` and `vfxtool e2e-run tray` on Windows
  Server 2025 (x64) and Windows 11 on ARM with the end-to-end build for Windows, on the desktop of the runner
  (`explorer.exe` runs there, with its taskbar). The window comes back and the application ends as the control
  file of the end-to-end build asks, since a click on an icon of the taskbar is not for a program to make. The
  place of the icon is asked of the desktop by the application (`Tray.Bounds` of mygo, which is
  `Shell_NotifyIconGetRect`), and the application writes the answer to its log, for each icon that it makes:
  on Windows Server 2025 the icon gets a place in the notification area, both times that it is made.
  Whether a desktop can say where an icon is is found out by a plain icon that the scenario adds itself, with
  `Shell_NotifyIconW` and the structures that every program uses (`tray_windows_probe.go`), and the application's
  icon is judged against it. On the runner for Windows 11 on ARM the shell takes no icon of any program (the
  call refuses even the plain one, with `explorer.exe` and its taskbar on the same desktop, session and user as
  the test), so there the place of the icon is not checked: the scenario says so in a note and checks what it
  can, the window and the application. The first line of the scenario says which Windows it runs on. The scenario `lightweight` follows it on
  the same desktop (the lightweight mode on its own, as above), and its icon is judged in the same way.

The control file is `VFOX_PLUS_E2E_CONTROL` of the end-to-end build: the tool writes `close`, `show` or `quit`
into it, and the application does what the user does with the close button and with the two entries of the
menu, and removes it. The automation plugin of mygo has no way to close a window, and Windows has no signal to
send for it.

### The servers and the phone app

The server for other devices (package `mygo/pair`) serves one-time links and expiring
sessions. A paired device gets the API of the server: installed SDKs with
install/use/uninstall, the plugin registry with add/update/remove, tasks with live
progress and logs over server-sent events, and the settings. The server serves no
page: the interface is the gateway's (see below). The HTTP surface that the interface
uses is specified in [the remote protocol](remote-protocol.md).

The phone app (`mygo/phone`) is a native client of the same API, and it has no page of
its own. It is a mygo application for Android, whose screens are built from the components
of `ui/kit` in the theme of the desktop application (seed colour `#F28C1B`). It pairs with a
computer through the pairing link of the computer's settings, after the person has compared
the certificate fingerprint on both screens, and then drives the vfox-plus instance on that
computer. The [remote protocol](remote-protocol.md#the-phone-app) specifies how it pairs,
keeps its session and makes its calls. Its packages are `remote` (the client of the API),
`pairing` (the link and the fingerprint), `store` (the saved computer and its session),
`app` (the connection and the data that the screens show), `screens` (the interface) and `i18n` (the
language of its screens, whose texts, in English and Simplified Chinese, are the messages of the [shared
catalogues](i18n.md) that the desktop reads too).

The web interface follows the [design system](design-system.md) (seed colour, shapes, motion)
with inlined assets, the favicon among them, because the gateway serves a single
embedded page with no external requests. The gateway serves a web app manifest at
`/manifest.webmanifest`, which lets Chromium browsers install the page as an application
with the same icon.

### The pages of the desktop and the phone

The desktop application (`mygo/ui`) and the phone app (`mygo/phone/screens`) draw the same
screens from the same components, over two data layers: the desktop over its own state
(`mygo/state`), and the phone over the computer that it is paired with (`mygo/phone/app`,
through `mygo/phone/remote`). What the pages of both decide alike is in one package, `ui/pages`,
so that a rule is written, and fixed, once:

- what the [task dock](ui-spec.md#task-dock) shows, which is the newest task that runs, else the
  first that waits, else the newest failure that was not seen, and the dock itself, which one
  function draws for both (`pages.TaskDock`) in the words of the dock of the web interface;
- what the row of a version that a [project](ui-spec.md#projects) asks for says under its name and
  offers at its end (the mark of a version in effect, the installed versions that stand for it, its
  installation, or nothing where vfox may not be asked for it), and which versions the button that
  installs what a project misses installs. A version or a plugin that is a path is refused whatever
  the computer says, as an older computer says nothing of it, and so is never offered; the button
  is not offered for a project whose computer would install such a version itself. Which task the
  row follows is decided there too (`pages.Tool.Follows`), and the rows themselves are one
  function (`pages.ToolList`), with how far the task of a row has come (`pages.TaskProgress`, which
  the rows of the versions of a plugin show too);
- what a task says in the lists of the tasks, where it runs, how it stands, how far it has come and why it failed
  (`pages.TaskInfo.StatusLine`), and in the snack bar that tells that it ended (`pages.TaskInfo.Ended`), as the web interface says it;
- how the button that installs what a project misses stands: offered while there is something to install, and idle while every
  installation of it waits or runs, so that a second press does not queue them again (`pages.Project.InstallStateOf`);
- what a batch of links of the [SDKs of the system](ui-spec.md#sdks-of-the-system) does and asks: which plugins it adds first, and
  what its question says (`pages.PlanLinks`);
- what an environment is called, which icon and which line say what it is and how it is, why an SSH host cannot be reached, and how a
  task names its environment (`pages.Environment`, `pages.TaskPlace`, `pages.SSHShort`);
- what the [notices](ui-spec.md#notices) say and how the overview and their page list them: which of them the overview lists
  (the first five that are new), the groups of the page, what a notice is called and what its second line says (the
  titles of the findings of vfox, once in `pages.FindingTitle`), how long ago it was, what the snack bar says after one
  is marked and what the button that marks it is called for assistive technology (`pages.OverviewOf`, `pages.Groups`,
  `pages.Title`, `pages.Detail`, `pages.Ago`, `pages.Marked`, `pages.MarkName`);
- where an action goes: `pages.Begin` takes the place that the pages show when the person presses,
  the computer and its environment, and every call of the action (`pages.Action`) goes there, or
  nowhere, whatever the pages show by then. The installation of a version that a project asks for
  and of what a project misses go through it, and refuse, before anything is sent, a version that
  the pages refuse, whatever a page offers.

The controls that the pictures of the guides and the end-to-end scenarios click by have one set of IDs on the desktop and on the phone
(`projectRefresh`, `projectMenu`, `addTool`, `installMissing`, and those of the rows that `pages` draws), as the web interface has them.

The package imports neither `state` nor the packages of the phone. What both draw alike it draws
with the components of `ui/kit`; for the rest, each application turns what it reads into the values
of the package (`pages.Task`, `pages.Tool`), with the refusal that its computer decides (the desktop
its own, the phone what the computer answers), and draws the decision with its own pages. A part
that the package draws reads the computer through an interface of its own: the dock reads
`pages.Queue`, the queue of the tasks of the computer, which each application implements over its
tasks (`ui/dock.go` over the state, `phone/screens/dock.go` over what the computer lists): the tasks,
what the dock says of one (`pages.TaskInfo`), whether a failure was seen, and what its buttons do,
which are cancelling a task, dismissing a failure and opening the list of the tasks. The dock
follows what the methods of the queue read of the state of the application, keeps what it said
last, which it says while it closes, and the application places it at the foot of its pages. The rows of the tools of a project read `pages.ProjectRows`, which each
application implements beside its page of a project (`ui/projects.go`, `phone/screens/page_project.go`):
the task that works on a tool, and what the buttons of a row do, which are cancelling that task,
installing the version, using an installed one, taking the tool out of the project and opening its
plugin. The actions go through `pages.Backend`, which each
application implements, and which has what the actions that moved need and no more: the place that
the pages show, the installation of a version, and the installation of what a project misses. The
desktop implements it over its state (`ui/backend.go`), which reaches every environment that it
has shown, so that an action goes to its environment after the person switched to another, and an
environment whose vfox is only read refuses it. The phone implements it over its service
(`phone/screens/backend.go`), whose calls `Service.StartTaskAt` and `Service.InstallProjectAt` go to
their place or, once the phone shows another environment or computer, nowhere (`ErrPlaceChanged`).
What an Undo reads and writes (`Service.UndoTaskAt`, `Service.PutConfigAt`, `Service.AddProjectAt` and the
reads that it checks, among others) goes to the environment where the action was done, whichever the phone
shows by then, and nowhere once it shows another computer.

### The notices

What needs the person in an environment, and what became of it (see [Notices](ui-spec.md#notices)), is decided once, on the
computer that runs vfox, and the three interfaces only draw it: the desktop reads it from the model of the environment, the
phone and the web interface over [`/api/notices`](remote-protocol.md#notices). Before, each of them made the list from the
projects, the SDKs of the system and the health check itself, with its own rules.

- **The model** is [`mygo/core/notice`](../../../mygo/core/notice): a `Notice` is data in no language (what it is about, how
  bad it is, when it appeared, was read and was resolved), an `Item` is a notice as the sources say it now, with the facts
  that decide whether a notice that was read is news, and a `Journal` keeps the notices that appeared. A journal is given
  what the sources say, `Observe`, and the notices that the sources do not know yet are left alone (`unknown`); it
  resolves what a source that has spoken no longer lists, forgets what is resolved for longer than 30 days and the
  oldest beyond 200 notices, and marks (`Read`, `ReadAll`, `Unread`). A notice that was marked as read is new again when it has
  a fact that it did not have when it was read: a version that the project misses, a severity that is worse, a message or
  a detail that changed (kept as digests), one more SDK of the system. `Snapshot` orders them as the interfaces show them.
  Nothing in the package knows a language, a window or a network.
- **The board** is `state.EnvModel.Notices`, one for each environment, made with the rest of its model and disposed with it. It
  observes the projects, the SDKs of the system, the health check and vfox, and reads them again a moment after any of them
  changes, so that the burst of changes that the end of a task makes is one reading. It reads only what has settled: a project
  that vfox said how it is, the SDKs of the system once the look is over, a health check that has a report and is not being
  read again, and nothing while vfox is not ready; it asks for none of them, as the pages that need them do, and it holds
  no lock while it reads. It tells its listeners when what a snapshot says changes, which is what the event `notices` of
  the server and the mirror of the desktop follow. A mark answers with the IDs that it changed, which the interface undoes
  it with.
- **The file** is `notices.json` in the folder of the settings (`notice.FileStore`: `{"schema": 1, "environments": {id:
  [entries]}}`, with the mode 0600, written by [`atomicfile`](../../../mygo/internal/atomicfile/atomicfile.go) a second
  after the last change, and when the model ends). What the file says is not shown until a source says it again in this
  run, so a project that was put right while the application was closed is resolved, and a notice that the person read is
  still read. A file that cannot be read, or that a later version wrote, is as if there were none.
- **The server** answers `GET` and `POST /api/notices` (and the same under an environment), and has the event `notices`.
  `GET /api/doctor` takes the report of the whole environment through the same model as the pages (`EnvModel.CheckHealth`),
  so that what a device asks for is what the notices are made of.

### The gateway

The Docker image (`mygo/Dockerfile`) is a second client of the remote server, next to the phone app,
and not an instance of the application. Its program is `mygo/cmd/vfox-plus-gateway`, which takes no
arguments, and its package is `mygo/gateway`. It uses `mygo/pair` for the certificates and their
fingerprints and nothing of the window, the toolkit or vfox, so it builds without cgo into one static
binary of about 10 MB, and the image is that binary on `scratch` with the certificates of the
authorities and a home directory for the user 10001. A person who wants to reach the interface of a
vfox-plus through an address of their choice (a container host, say) pairs the gateway with it.

```mermaid
---
config:
  theme: base
  themeVariables:
    fontFamily: "system-ui, -apple-system, 'Segoe UI', 'Noto Sans', 'Noto Sans CJK SC', 'PingFang SC', 'Microsoft YaHei', sans-serif"
    lineColor: "#7C79A8"
    primaryColor: "#FFE9D0"
    primaryBorderColor: "#F28C1B"
    primaryTextColor: "#3B2200"
    clusterBkg: "#F4F2FF"
    clusterBorder: "#B9B3F5"
    titleColor: "#1E1470"
    edgeLabelBackground: "#FFFFFF"
  flowchart:
    curve: basis
    wrappingWidth: 320
    subGraphTitleMargin:
      top: 10
      bottom: 8
---
flowchart LR
    accTitle: The two pairings of the gateway
    accDescr: A browser pairs with the gateway over HTTPS with the certificate of the gateway, and holds a cookie that the gateway names after itself, vfox-plus-gateway and its ID. The gateway pairs with the remote server of an instance over HTTPS, with the certificate that a person compared as the only root, and holds the cookie vfox-plus-session. The gateway serves pages of its own and the page of the interface, and forwards the API of the instance.
    b(["<b>Browser</b>"]) -->|"HTTPS, the certificate of the gateway<br/>cookie <code>vfox-plus-gateway-#lt;id#gt;</code>"| g("<b>gateway</b><br/>its pages and the interface,<br/>and a reverse proxy")
    g -->|"HTTPS, the certificate that<br/>a person compared is the root<br/>cookie <code>vfox-plus-session</code>"| r("<b>Remote server</b><br/>of an instance")

    classDef own fill:#FFE9D0,stroke:#F28C1B,color:#3B2200,stroke-width:1.5px,rx:12,ry:12
    classDef client fill:#17123F,stroke:#17123F,color:#FFFFFF,stroke-width:1.5px
    class g,r own
    class b client
    linkStyle default stroke-width:2px
```

- **Two pairings, as the protocol has them.** A browser pairs with the gateway with a one-time link
  (`/auth/connect/<token>`, five minutes, printed when the gateway starts), by the button of the page that
  the link opens: opening the link pairs nothing, so a link-preview bot that fetches a link that was shared
  does not use it up. The browser then holds a session of its own. Its cookie is `vfox-plus-gateway-<id>`, where `<id>` is 16 hexadecimal digits that the gateway makes when it
  first starts and remembers, and not `vfox-plus-session`: cookies belong to a host and not to a port, so the cookie of
  a gateway and that of an instance on the same host would be one, and so would those of two gateways. The
  gateway pairs with an instance as the phone app does: a person pastes a pairing link of the instance
  on the page of the gateway, the gateway looks at the certificate (`certificateOf`), and the session
  cookie it gets is the gateway's. A certificate that the roots of the system vouch for is trusted;
  the one that the application makes for itself is shown as a fingerprint to compare with the settings
  of the application, and trusted, and pinned, only when the person says that they are the same. No
  connection ever skips the verification of a certificate (`InsecureSkipVerify` is not used): the one
  that is looked at is learned from the error of a connection that is verified and fails, which has the
  certificate that was presented, and the one that is pinned is kept (in the state of the gateway) and is
  the only root of the connections to that instance, so that it is verified as any certificate is, its
  dates and its use included, for a name that it has (the application names the addresses of its computer
  in it, and the gateway may reach the computer by another). The certificate that was shown is the one
  that is trusted: it is looked at again when the person agrees, and a different one is refused. A
  certificate that changes later is not served with the session of the gateway, and is asked about again
  with a warning. Plain HTTP is for loopback addresses only, and only the end-to-end build serves it, for the tools. The address
  in the pasted link is checked for its form (`hostPattern`, `checkAddress`): a host name or an IP address
  and a port from 1 to 65535, which the numbers that a resolver reads as addresses of forms of their own
  (`127.1`, `2130706433`, `0x7f.1`) are not, nor are characters that a host name has no use for. That is
  all that is said of the address. Which hosts a person may name is not restricted, since the instance may
  be anywhere, and the people who are paired with the gateway are trusted with that (the user guide says
  so); a list of the targets that the person who runs the gateway authorizes would restrict it, and the
  gateway has none.
- **What the gateway serves, and what is the instance's.** The page `/`, `/auth/connect/`, `/api/token`,
  `/api/session/renew` (which it refuses to the browsers), the forms under `/gateway/`, the page of the
  interface at `/app` and its manifest at `/manifest.webmanifest` are the gateway's (see [the remote protocol](remote-protocol.md#the-gateway)). The instance serves no page.
  The routes of `/api/*` are the instance's, forwarded by `httputil.ReverseProxy` with the session of the
  gateway. The page calls them, and it is built from the same sources as the gateway, so a gateway and an
  instance of different versions may disagree about the routes. The events are flushed as they come. The proxy takes out of the request what is the browser's
  and the gateway's and not the instance's (the cookies, `Origin`, `Referer`, `Authorization`,
  `Forwarded`, `X-Forwarded-*`, `X-Real-Ip` and `Sec-Fetch-*`: the instance refuses a change whose origin
  names another host, and the gateway has checked the origin against its own, with
  `http.CrossOriginProtection`, before it forwards), and the `Set-Cookie` of the answers.
- **Its own pages.** The pages that the gateway serves itself are one template (`pages.html`) with a part for each: the intro
  for a browser that is not paired, the page of one that is (paired with an instance, with none, or with a session that ended,
  and the browsers that are paired with the gateway, which a form of it revokes, `POST /gateway/revoke`),
  the fingerprint to compare, the link of another browser, the question before the gateway forgets its instance, and the answer
  to every request that is refused (`400`, `401`, `403`, `404`, `405`, `408`, `413`), which says why and what to do. They are
  server-rendered forms drawn in the [design system](design-system.md#the-pages-of-the-gateway) of the interface (`pages.css`, with
  the icons and shapes of `pages.svg`), and each is in one language, English or Simplified Chinese
  ([the choice](i18n.md#the-pages-of-the-gateway): `Accept-Language`, or the person's own with `?lang=`, kept in a cookie of its
  own; the texts are in `texts.go`). What went wrong with a link that was pasted, a certificate or an instance that cannot be
  reached is a code and the values that its sentence names (`problems.go`), which the page says in its language; the English text of
  the error stays what the log and the answers of `/api/*` say. The Content-Security-Policy of a page allows its one style and its
  one script by a nonce that is made for the answer (the script shows the buttons that copy a fingerprint or a link, and nothing
  else: the pages work without it), and nothing else, `unsafe-inline` least. The gateway asks before it forgets its instance: `GET
  /gateway/forget` is the question and changes nothing, and the `POST` of its form is the answer. What a tool needs of a page it reads in
  `data-page` and `data-state` of the body, in no language, and the routes of `/api/` answer in JSON as the instance's do.
- **Staying paired.** A session of an instance lasts 24 hours and ends with the instance. `keepPaired`
  renews it when the gateway starts and every six hours, with `POST /api/session/renew`, which gives the
  same device of the instance a new session; an instance that cannot be reached, or whose answer to a renewal did not
  come, is tried again after five minutes and the session is kept, since the instance may be back before it ends,
  and since an instance goes on to accept the session that a renewal replaced for ten minutes
  (`pair.DefaultRenewGrace`) and answers a second renewal with the session that the first made, so that an answer that was
  lost costs nothing; a `401` of the instance marks the session as ended (`invalidate`), and the page of the gateway asks
  for a new link. An instance that is older ends the session before it at once, so a request that was on its way with that
  one and is refused is sent again with the new one (`instanceRoundTripper`), unless its body is too large to have been kept.
  What is forwarded ends with the pairing: each pairing has a context that the gateway cancels when it
  leaves it, because it is paired anew, forgets the instance or learns that its session ended, and the
  requests and the events that were forwarded for it end with it. A renewal keeps the context. What is
  forwarded for a browser ends with the session of that browser too: the gateway watches it while it
  forwards (`pair.Registry.Watch`) and ends the request when the browser is revoked or signs out, or when
  its session expires, by the wall clock, which it looks at every 25 seconds.
- **What it remembers.** `gateway.json` (mode `0600`: it holds the session at the instance, the
  certificate of the instance that a person compared, and the ID that names the cookie of its browsers) and the
  certificate of the gateway, `serve-cert.pem` and `serve-key.pem` made by `pair.EnsureServerCert`, or
  `cert.pem` and `key.pem` that a person puts there, in `vfox-plus-gateway` of the configuration
  directory of the user (a volume in the image, whose user, 10001, has to be able to read them). The pair of the person
  is read again at the first connection after its files changed, and served from then on if it can be used
  (`servedCertificate`, the `GetCertificate` of its TLS), so a certificate that is renewed needs no restart. The sessions
  of the browsers are not remembered: a gateway that starts again prints a new link.
- **Stopping.** The events of the page never end, so a browser with the interface open would keep
  `docker stop` waiting for the whole grace period: the gateway lets the requests that are on their way
  finish for one second, and ends with the code 0.
- **What CodeQL says of it.** The pairing of the gateway makes a request to an address that a person typed,
  which `go/request-forgery` reports. It is not removed by a check on the value (the gateway is for that),
  and the check of its form above is what the query takes as validation: it accepts any match of a regular
  expression, whatever the expression says. It does not make the gateway safe from a person who is paired
  with it, and nobody should read it so.
- **Tests.** The package tests run the gateway against the real servers of `mygo/pair`, in plain HTTP and
  in HTTPS with the certificate that the application makes. Those of the pages see that every page is in one language
  and says so, that the choice is remembered and nothing else is, that a refusal is a page with the right status, that
  nothing acts before it asks, and that the style is the design system's (the colours are the scheme of the seed, the springs
  are those of `ui/kit`, the shapes and the icons are the library's and the set's). `vfxtool gateway-check` runs the image, or the
  program, against the application itself, `vfxtool gateway-shots` takes the pictures of the pages in a browser, and `vfxtool
  web-check` drives the web interface that the gateway serves in a headless Chrome (see [the implementation
  guide](implementation-mygo.md)).
