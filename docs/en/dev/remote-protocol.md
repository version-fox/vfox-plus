# Remote protocol

> [简体中文](../../zh-CN/dev/remote-protocol.md)

This document specifies the HTTP surface of the server for other devices
(`mygo/pair`, run by the application when its settings say so): the contract that the Docker
gateway (`mygo/gateway`) and the phone app (`mygo/phone`) program against. The server serves
the API only. The web interface is a single page that the gateway serves (see
[the web interface](#web-interface)). The implementation is `mygo/pair/pair.go` (`Server`),
`host.go` (`Host`), `web.go` and `webapi.go`.

## Concepts

- A **pairing link** is a one-time URL `/auth/connect/<token>`. Tokens work
  once and expire after 5 minutes. The device that holds one pairs by posting to it: the server
  answers the `POST` with `204 No Content` and `Set-Cookie: vfox-plus-session=<session>` (`Secure`,
  `HttpOnly`, `SameSite=Lax`) and no redirect, since it serves no page to go on to (see
  [the web interface](#web-interface)). Opening the link in a browser pairs nothing (see
  [Pairing](#pairing)). The application makes the links:
  *Pair a phone* in its settings, for the devices of the network, which copy the link to the
  gateway or scan its code.
- A **session** cookie authenticates every route except `/auth/connect/*`. A session lasts 24 hours
  from the pairing, or from its renewal (`POST /api/session/renew`, see [Devices](#devices)), and ends
  sooner when its device is revoked, when other devices are turned off or the port changes, and when the
  application quits or starts again. An ended session answers 401 and must pair again. Links and sessions go by
  the wall clock of the computer: the time that it sleeps counts, so a session that would end in the night has
  ended when the computer wakes in the morning (Go compares two readings of `time.Now` by its monotonic clock,
  which stops during a sleep on Linux, so the server takes its times without that reading).
- A paired device can run programs on the computer, as the person who runs vfox+: `POST /api/plugins`
  adds a plugin from any URL, and a plugin is a Lua program that vfox runs; and a browser that is paired
  with the gateway can have the gateway connect to any address that its container reaches (see
  [the gateway](#the-gateway)). Pairing a device gives it that much, which the question before other
  devices are allowed says, in the settings of the desktop and of the web interface; the computer does not
  ask again before a paired device adds a plugin. Adding plugins and installing what they bring is what
  another device is for, and a plugin is code that vfox runs however it comes, so a question on the
  computer would add little to the one before the pairing.
- What chooses the program itself is changed on the computer only: the `vfoxExecutable` and the
  `extraEnvironment` of an environment, which every task that runs starts vfox with. `PUT /api/settings`
  answers a change of either with 403 `changeOnComputer` (see
  [Settings and vfox configuration](#settings-and-vfox-configuration)), and the web interface and the phone
  app show both without a way to change them. The person at the computer changes them in its own settings,
  and a question there before another device changes them would ask that person to allow what they can do
  themselves, and is one click to pass. The variables that the profile of a plugin lists, such as its
  mirror, are still set from a paired device (`PUT /api/sdks/<name>/variables`, in [SDK detail](#sdk-detail)):
  the profile names each key, a key that changes where programs are found or what they load (`PATH`,
  `LD_PRELOAD`, `NODE_OPTIONS`) is none that a profile may list, and the value is checked as the variable
  takes it, an address, one of its values or one short line. Installing vfox from a device
  ([Installing vfox](#installing-vfox)) has the environment run the vfox that it installed, a release of
  vfox whose digest the computer checks, at the path that the computer chose.
- State-changing routes additionally refuse the cross-origin requests of
  browsers, with the cross-origin protection of `net/http`: a request whose
  `Sec-Fetch-Site` is not `same-origin` (or `none`), or, without that header,
  whose `Origin` names another host than the one asked, answers 403. Requests with
  neither header (like curl) are allowed through with the session cookie. A request
  by a method that a route does not take answers 405, whatever its origin. A test
  sends every method that is not safe (`POST`, `PUT`, `PATCH`, `DELETE`) to every
  route of this server and of the gateway, as a page of another site: it takes the
  routes from the servers themselves and has a table of the requests that change
  something, so a route that is added fails it until the table says what that route
  changes (`crossorigin_test.go` in `mygo/pair` and in `mygo/gateway`).
- The **remote server** is the one server of the builds that are released (the end-to-end
  build also starts a loopback server for the tools), and it shares the application state with
  nothing else (see [the architecture](architecture.md#remote-front-ends)). It listens on
  `0.0.0.0` on the port of the setting `webPort` (8369 by default), over HTTPS only, while
  `webRemote` is on. Turning the setting off closes the server and every connection it holds;
  the sessions end with it, as they do when the port changes. Pairing does not survive a restart of the
  application.
- The web interface can read and change how other devices connect and whether the
  application stays up without its window, and can quit the application (`/api/web`,
  `/api/quit`).

## Pairing

| Method and path | Auth | Meaning |
| --- | --- | --- |
| `POST /auth/connect/<token>` | token | Consume the token, set the session cookie, answer `204 No Content`. Invalid, reused or expired tokens answer 403. |
| `GET /auth/connect/<token>` | none | A page that says what the link is: `200` while it works, `403` once it does not. It uses nothing up and sets no cookie; so does `HEAD`. |
| `GET /api/token` | session | Mint another one-time pairing link for a second browser: `{url}` rendered with the caller's host. The device that pairs with it is recorded as invited by the caller (see [Devices](#devices)). A request of another site (a `Sec-Fetch-Site` that is neither `same-origin` nor `none`, or an `Origin` of another host) answers `403` `crossSite` and makes no link, so that a page of another site cannot use up the open links. Another method answers `405` and makes no link. The answer is `Cache-Control: no-store`: a cache that kept it would give the next request a link that is spent already. |

Only a `POST` pairs a device and uses the link up, and the clients send one: the phone app, the gateway and the tools of
the repository. A `GET` or a `HEAD` is what a browser that the link is opened in sends, and a link-preview bot, or the
scanner of a mail or of a messenger: it is answered with a small page that says what the link is, a pairing link of
vfox+ that pairs the phone app or a gateway once it is pasted there, and that opening it in a browser does nothing; or,
for a link that is not valid, was used or expired, that it does not work and where to make a new one. The page is in
English and in Simplified Chinese at once, each part marked with its language, as the server does not know which one the
person reads; it says nothing of the token, is `Cache-Control: no-store` and has a Content-Security-Policy that allows
nothing to load, run, post or frame it. Neither pairs anybody, sets a cookie or uses the link up, however often it is
sent. A `POST` that a page of another site makes a browser send is refused as every request that changes something is,
`403` `crossSite`, and uses nothing up: a page that holds a link does not pair the browser that shows it. Any other method
answers `405` with `Allow: GET, HEAD, POST`.

The pairing code of the settings is the pairing link of the remote server, with an
address of the computer on a network in it (`Host.RemoteLink`), as a QR code
(`mygo/pair.QRMatrix`; the page of the web interface gets it as an SVG from
`POST /api/web/pairing`), so that the phone app reads it from a photo or a picture instead of typing.
Other devices are off by default: the settings ask for a confirmation before they
open the computer to the network.

## Devices

The server knows each device that is paired with it, by an ID of its own that the list gives, and ends the access of one
when it is told to.

| Method and path | Meaning |
| --- | --- |
| `GET /api/devices` | The devices whose sessions last, the one that paired first first: `{devices: [{id, kind, name?, address?, pairedAt, lastSeenAt, expiresAt?, invitedBy?, current}]}`. |
| `DELETE /api/devices/<id>` | Revoke a device (same-origin). Its session ends at once, and so do the sessions of the devices that it invited, directly or through others, the pairing links that they made and the streams that they read. Answers `{revoked: [id, …]}`, those that ended; an ID that no device has answers 404 `noSuchDevice`. A device may revoke itself: its next request answers 401. |
| `POST /api/session/renew` | Replace the session of the caller with a new one (same-origin): `204 No Content` with the cookie of the new session, as pairing answers. It lasts 24 hours from now, and the device stays the same one of the list. The old session is still accepted for ten minutes more (see below), and then ends. A request without a session that lasts answers 401. |

A renewal can be asked for again. The server keeps the session that a renewal replaced for ten minutes, and not past the
time that it would have lasted anyway: for those ten minutes it is a session of the device for every route, and a renewal
that carries it is answered with the session that the first renewal made, not with another. So a device that did not get
the answer (the connection broke, a tunnel hiccupped, the request timed out) goes on with the session that it has, and
learns the new one when it asks again in time. A device has the session of its last renewal and the one before it, and no
more: a renewal with the newer one ends the older at once, and revoking the device ends both. Once the ten minutes are over,
the old session answers 401, and a device that never learned the new one has to pair again.

Ten minutes is the time of the tries that the clients make by themselves. The gateway waits 20 seconds for the answer and
asks again five minutes later, so its second request reaches the computer within 5 minutes 40 seconds of the first, which a
test of the gateway holds to the grace, 4 minutes 20 seconds before it ends. The phone asks again every half minute while it
is in the foreground, each try waiting 10 seconds at most: 15 to 20 tries. A renewal changes the value of the session,
and the old value works ten minutes more: while a device renews every six hours, a value works for 6 hours 10 minutes at
most, not for the day that a session lasts. A grace long enough for a device that is away, a computer that sleeps or a
phone whose app ended before the answer came, would be hours, and the old value would work for most of its day: the
renewal would change nothing. Such a device pairs again; it takes the loss of one answer, on a renewal that a device asks
for every six hours and when the phone comes to the foreground. A phone that goes to the background reads the answer of a
renewal that is under way all the same (see [The phone app](#the-phone-app)).

A device is described like this:

```json
{"id": "9f2c41d0a7b3e586", "kind": "phone", "name": "Pixel 9", "address": "192.168.1.20",
 "pairedAt": "2026-12-01T09:00:00Z", "lastSeenAt": "2026-12-01T10:15:00Z", "expiresAt": "2026-12-02T09:00:00Z",
 "invitedBy": "c01d7e4a52b9f368", "current": false}
```

- `kind` is `browser`, `gateway`, `phone` or `other`, and `name` says more where the request that paired the device
  did: the browser and the system of a browser (`Firefox · Windows`), the model of a phone. It is the same in every
  language, printable, and at most 64 characters long. Both come from the `User-Agent` of the request of the pairing
  link: `vfox-plus-gateway` is a gateway, `vfox-plus-phone/<version> (<model>)` a phone, a `Mozilla/…` a browser, and
  anything else is `other`, named by its product. A client that is one of the first two says so; the gateway does.
- `address` is where the device paired from. `pairedAt`, `lastSeenAt` and `expiresAt` are times in UTC; `expiresAt` is
  when the session ends unless it is renewed, left out where sessions last as long as the server. `lastSeenAt` is the
  time of the last request of the device, and of the last heartbeat of its events.
- `invitedBy` is the ID of the device whose link paired this one, left out for a link that the computer made. That
  device may be listed no longer, because its own session ended: a device whose session ended stays on record, unlisted,
  as long as a device that it invited is paired or a link that it made has not been used or expired, so that revoking
  an ancestor reaches those that are left. `current` is true for the device that asks.
- A device that pairs or is revoked is told by the `web` [event](#events).

Revoking is the way to end a session early. The settings of the desktop do it (*Paired devices*, *Revoke*), and so may
any paired device through this route: a paired device has the interface already, with which it can run programs on the
computer (see [Concepts](#concepts)), and revoking another one gives it nothing more.

## Web interface

The server serves no page: the web interface is a single embedded page, with no
external requests and all assets inlined, and the gateway serves it at `GET /app`
(see [the gateway](#the-gateway)). It follows the [design system](design-system.md)
(seed colour, shapes, motion) with inlined SVG icons, takes the colours of the application
(the [theme](#theme)), and calls the routes of this document. This server answers `404` for `/`, `/app` and `/manifest.webmanifest`.

The web app manifest of the page is the gateway's too: `GET /manifest.webmanifest` on
the gateway (no session) serves `application/manifest+json`, `Cache-Control: no-cache`:
`name` and `short_name` `vfox+`, `id` and `start_url` `/app`, `scope` `/`, `display`
`standalone`, the colours of the page, and one icon, the favicon as an SVG data URI of
the size `any`. Chromium browsers offer to install the web interface as an application
with it. It needs no session because it names only the application and its start page,
and because a browser may process a manifest without the page that links it (the
specification mentions installing from a sync service), and so without the session cookie.

## Environments

vfox runs on the computer and in the [environments](environments.md) that it reaches: distributions
of WSL, development containers and the [SSH hosts](environments.md#ssh-hosts) that a person added in
the desktop application. These routes list SSH hosts and connect to them; only the desktop
application adds, edits and removes them. The routes about vfox below are those of the computer. Every
other environment has them under `/api/environments/<id>/`, with its ID URL-encoded.

| Method and path | Meaning |
| --- | --- |
| `GET /api/environments` | The environments, the computer first, then those that the last [discovery](environments.md#discovery) found, then the SSH hosts: `{environments, discovering}`. |
| `POST /api/environments/refresh` | Look for them again (same-origin) and answer the list; `504` when that takes more than two minutes. A vfox that did not work, of the computer too, is checked again, in the background. |
| `POST /api/environments/<id>/start` | Start an environment that does not run, or connect to an SSH host (same-origin), and answer the list once it runs. A failure answers `502` with `{"error": "…"}`; the computer and an unknown ID `404`. |
| `/api/environments/<id>/inventory`, `…/sdks/<name>/…`, `…/projects`, `…/projects/install`, `…/scene`, `…/system`, `…/shells`, `…/doctor`, `…/doctor/ignore`, `…/notices`, `…/tasks`, `…/tasks/…`, `…/plugins`, `…/settings`, `…/config`, `…/storage` | The route of that name below, of the environment. An unknown ID answers `404`. |

When `start` connects to an SSH host that asks for a password, passphrase or
keyboard-interactive response, yes or no, or to touch a security key, the desktop
shows a native prompt and the request waits for it (up to two minutes). If lightweight mode closed the window,
the desktop opens it to show the prompt. The answer is entered on the computer,
not sent in this HTTP request or saved. The same applies to the web interface and
phone app; cancelling the prompt makes the start fail. A connected host whose
[shared connection](environments.md#sharing-a-connection) was lost may ask again
when a request needs it, which waits for the answer likewise.

An environment is
`{id, kind, name, detail?, project?, running, starting?, vfox?, failure?}`, such as
`{"id": "wsl:Ubuntu", "kind": "wsl", "name": "Ubuntu", "running": true, "vfox": {…}}`: `kind` is
`local`, `wsl`, `container` or `ssh`; the computer has an empty `name`, which a client calls *This
computer*; `detail` is the image of a container, after the distribution whose Docker runs it, or the
destination of an SSH host, with its port; `project` is the folder of its project; `running` of an
SSH host says that it is connected, and `starting` that it is being connected to; and `vfox`, as in
the [inventory](#inventory), is there once something asked for the vfox of the environment.

`failure`, `{reason, command?, message?}`, is why the computer cannot reach an SSH host: why the
latest connection to it failed while it is not connected, or why vfox could not be checked there
since. `reason` is a [failure of SSH](environments.md#connecting) (`authentication`,
`unknownHostKey`, `changedHostKey`, `unreachable`, `unsupported`, `noClient` or `failed`; a client
takes one that it does not know as `failed`), `command` connects to the host in a terminal of the
computer, and `message` is what ssh, or the host, said. The `error` of a failed start of an SSH host
says the same in English, for a client that does not know `failure`.

The inventory of another environment connects to it first. One that cannot run vfox, because it does
not run, has no vfox or one that does not work, answers empty sections with `complete: true`, and
`vfox` says why. Where vfox is [outdated](environments.md#vfox-in-an-environment), on the computer
too, `POST …/tasks` and `POST …/plugins` answer `400` with the reason, and the other requests that
need what it lacks answer its error as any vfox failure (`502`).

## Inventory

`GET /api/inventory` (session) answers the installed SDKs, the
registry and the vfox configuration in one fetch. Each section carries its
own loading and error state, like the desktop interface. What was loaded is
kept; `?refresh=installed` and `?refresh=registry`, which the refresh buttons
of the interfaces ask for, one or both, load that section again before they
answer, and `?refresh=config` reads the configuration of vfox again, which a
terminal may have changed:

```json
{
  "vfox": {"availability": "unknown|checking|ready|outdated|notFound|broken|stopped", "version": "1.1.1", "error": "",
    "activations": [{"shell": "bash", "name": "Bash", "kind": "startup", "file": "~/.bashrc", "command": "eval \"$(vfox activate bash)\""}]},
  "installed": {"loading": false, "value": [{"Name": "nodejs", "Versions": ["24.11.1"], "Current": "24.11.1", "HasCurrent": true,
    "Marks": {"24.11.1": {"Aliases": ["lts"]}}}]},
  "registry": {"loading": false, "value": [{"Name": "nodejs", "Homepage": "https://…", "Official": true}]},
  "config": {"loading": false, "value": [{"Key": "proxy.enable", "Value": "false"}]},
  "complete": true,
  "features": ["installCopy", "restoreClearedTasks", "ignoreFindings", "moveStorage", "taskTaken"]
}
```

Field names follow the Go models (`core.InstalledSdk`, `core.AvailablePlugin`,
`core.ConfigEntry`). `Marks` says what `vfox list` says about a version besides its name, left out
where it says nothing: `LinkedTo`, the folder that a linked version points to, `CopyOf`, the version
that a copy holds, and `Aliases`. A configuration entry that holds a list or a table, such as
`diagnostics.ignore`, `path.preserve` or `aliases`, has `"List": true` (left out otherwise): vfox
cannot set it, so that a client offers to reset it only. `complete` reports whether all three sections finished
within the load timeout (2 minutes). A section that failed to load, such as the
registry while the machine is offline, is not tried again for 3 seconds, so that a
request within that time answers the same failure. `activations` are the ways to
[activate vfox](vfox-cli-contract.md#activating-a-shell) in the shells of the
computer that runs it, the shell of its user first (`vfox.Activation`): `kind`
is `startup` (the command goes into `file`), `once` (run it once) or `script`
(the command shows the directory that the script at `url` goes into).

`features` names what the server does that a client cannot tell by trying it, since an older one answers as
if it had understood: `installCopy`, an install with `as` makes a copy (an older server ignores `as`, and
installs the version under its own name), `restoreClearedTasks`, `POST /api/tasks/finished/restore`
takes a clearing back, `ignoreFindings`, findings can be ignored (`/api/doctor/ignore`), and `moveStorage`, the
installed versions can be moved. `taskTaken` means task details carry the value removed by an operation and
`GET /api/tasks/<id>?wait=taken` waits for it to be read. A client offers none of these where the inventory does not name it.

## SDK detail

| Method and path | Meaning |
| --- | --- |
| `GET /api/sdks/<name>/info` | Plugin metadata (`core.PluginInfo`): `{Name, Version, Homepage, InstallPath, Description}`. Unknown plugins answer 404; vfox failures answer 502. |
| `GET /api/sdks/<name>/versions[?search=<value>]` | Installable versions (`core.AvailableVersion[]`): `{Version, Note, HasNote, Additions: [{Name, Version}], Installed}`. Without `search` the plugin lists the choice that the user made (what `PUT .../search` kept; the default of the plugin when none was made). `search` is the value of a choice of the plugin's [profile](#plugin-profiles) (for `java` the short name of a distribution, or `all`) and becomes the argument of `vfox search` for this request only; an unknown value, and any value for a plugin without such a choice, answer 400. For a plugin with a profile each version also has `parts` (the name taken apart: `{version, source: {value, name: {en, zh}}, flavors}`) and `facets` (`{<facet id>: [values]}`, left out when empty), so that the page needs no rules of its own. Searches may take seconds; timeouts answer 504. |
| `GET /api/sdks/<name>/profile` | The profile of the plugin, see below. Plugins without one answer 404. |
| `PUT /api/sdks/<name>/search` | Choose what the plugin lists: `{value}`, the value of a choice of its profile; the default of the plugin is a choice too, and an empty value means it. The application keeps the choice in the settings, so that it is what the plugin lists from now on, in every interface and after a restart. Answers `{value}`, the choice now. An unknown value and a body without a value answer 400, a plugin whose search takes no argument (and one without a profile) 404. A choice that is used and cannot be saved answers 500 `settingsNotSaved`. |
| `GET /api/sdks/<name>/aliases` | Version aliases (`vfox.VersionAlias[]`): `{sdk, alias, target, display}`. Timeouts answer 504. |
| `GET /api/sdks/<name>/path?version=<version>` | The directory that an installed version is in (`vfox info <name>@<version>`), for the person who copies it: `{path}`. A version that is not installed answers 404 `noSuchVersion`, one that vfox does not take 400 `invalidVersion`; vfox failures 502 and timeouts 504. |
| `GET /api/sdks/<name>/detect` | The installs of the machine that the plugin finds and vfox does not know yet, without linking any (see [the CLI contract](vfox-cli-contract.md#sdks-on-the-machine)): `[{version, path, note?}]`. A plugin that cannot look answers 404; vfox failures 502, with `{"error": "…"}`. It looks anew each time, and [the SDKs of the system](#sdks-of-the-system) keep what it finds. Linking one is the task `link` with its `version` and `path`. |
| `GET /api/sdks/<name>/directories?version=<version>` | The include and lib directories that the plugin reports for an installed version (`vfox include-path` and `vfox lib-path`, see [the CLI contract](vfox-cli-contract.md#commands)): `{include, lib}`, each empty where the plugin reports none; only a plugin with `capabilities.paths` in its profile reports any. A version that vfox does not take answers 400 `invalidVersion`; vfox failures 502 and timeouts 504. |
| `PUT /api/sdks/<name>/variables` | Set one environment variable that the profile lists: `{key, value}`, an empty value takes it away. A variable the plugin does not read, a value it does not take and a body without a key answer 400 with the reason, a plugin without a profile 404. The value joins the extra environment of the settings, and a value that is used and cannot be saved answers 500 `settingsNotSaved`. A client shows a value that is among the variable's `unvetted` ones and asks before it sends it. This is how another device sets a variable: the extra environment as a whole is changed on the computer only (see [Concepts](#concepts)). |

### Plugin profiles

`GET /api/sdks/<name>/profile` answers what the application knows about the plugin
(see [plugin profiles](profiles.md); the profile is looked up and its parts are
inferred as [the architecture](architecture.md#plugin-profiles) says). Every
text comes in both languages, `{"en": …, "zh": …}` (`zh` is left out where it would repeat
`en`), so that the page chooses by its own language setting:

```json
{
  "plugin": "java",
  "search": {"label": {"en": "Distribution", "zh": "发行版"}, "default": "open", "current": "tem",
             "choices": [{"value": "tem", "name": {"en": "Temurin"}, "maker": {"en": "Eclipse Adoptium"}, "aliases": ["temurin"], "popular": true}]},
  "shorthands": [{"name": "21-tem", "meaning": {"en": "The newest Temurin 21", "zh": "最新的 Temurin 21"}}],
  "variables": [{"key": "VFOX_JAVA_GITHUB_MIRROR", "label": {"en": "GitHub mirror"}, "help": {"en": "…"},
                 "kind": "url", "presets": [{"value": "https://gh-proxy.org/", "name": {"en": "gh-proxy"}}], "example": "https://gh-proxy.org/", "value": ""}],
  "legacyFiles": [".sdkmanrc"], "legacyStrategy": false,
  "facets": [{"id": "support", "label": {"en": "Support"}, "values": ["LTS"]}],
  "guide": {"en": "…"}, "tips": [{"en": "…"}], "docs": [{"title": {"en": "Versions and names"}, "url": {"en": "https://…"}}],
  "capabilities": {"detect": true, "paths": false},
  "installed": {"21.0.12.1+1-tem": {"version": "21.0.12.1+1", "source": {"value": "tem", "name": {"en": "Temurin"}}, "flavors": []}}
}
```

`variables[].value` is what vfox runs with now, and `installed` takes the names of the
installed versions apart. `search.current` is the value of the choice that the plugin lists.
A variable's `kind` is `url`, `choice`, `toggle` (with `on` and `off`, where an empty `off`
takes the variable away) or `text`, and `unvetted` lists the values that come from a profile
that the application did not ship. `capabilities.detect` is false for a plugin that cannot
find installs on the machine, for which a client does not look for them (`detect`) and does not offer
`linkDetect`; a client takes a missing `capabilities` as true. `capabilities.paths` is true for a plugin that reports the include
and lib directories of a version (see `directories` above); a client takes a missing one as false. A newer client ignores the
`naming` that older applications send.

A plugin that was added under an alias (`vfox add --alias coffee java`) is named by the
alias in every path of `/api/sdks/<name>/…`, and has the profile of the plugin it was made
from: the server asks `vfox info` which plugin it is. The choice of its search is kept under
the alias.

## Tasks

Task life cycle:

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
    accTitle: Task life cycle
    accDescr: A task is queued, runs, and ends as succeeded, failed or cancelled; a queued task can also be cancelled.
    direction LR
    [*] --> queued: POST /api/tasks
    queued --> running: its turn
    queued --> cancelled: cancel
    running --> succeeded: exit code 0
    running --> failed: cannot start, or<br/>exit code ≠ 0
    running --> cancelled: cancel, the<br/>process is killed
    succeeded --> [*]
    failed --> [*]
    cancelled --> [*]

    classDef wait fill:#E4E0FF,stroke:#5A4BE8,color:#1E1470,stroke-width:1.5px
    classDef busy fill:#FFE9D0,stroke:#F28C1B,color:#3B2200,stroke-width:1.5px
    classDef good fill:#D9F2EA,stroke:#13836B,color:#06332A,stroke-width:1.5px
    classDef bad fill:#FFDAD6,stroke:#BA1A1A,color:#410002,stroke-width:1.5px
    classDef stop fill:#ECEBF3,stroke:#8E8BA8,color:#2B2840,stroke-width:1.5px
    class queued wait
    class running busy
    class succeeded good
    class failed bad
    class cancelled stop
```

One state-changing command runs at a time in each environment; the rest queue,
and different environments run side by side. The queue is per process, and every
task additionally holds cross-process file locks while its vfox process runs, so
the applications of two users, or of two settings folders, on one vfox data directory
still serialize mutations: one of each data directory of vfox that its command may
change (which a task of another environment takes there, with `flock`, where the
environment has it; see [the architecture](architecture.md#the-window-and-the-lightweight-mode)),
and the lock of its environment next to the
settings (`tasks.lock` for the computer, `tasks-<hash>.lock` for another). A task that waits for one of them, while another process holds it, shows as
`running` and has no process; cancelling it ends the wait, and it ends `cancelled`, with no
`startedAt`, since its command never started. A command that is queued or runs already is not queued twice, but only
where it is the last one on its plugin: a request for it after another command on that plugin
queues it again, so that the last choice of the person is the one that holds (use 20, use 22 and
use 20 once more ends with 20; install, uninstall and install ends installed). A command without a
plugin, such as updating all of them, counts for every plugin.

| Method and path | Meaning |
| --- | --- |
| `GET /api/tasks` | List the tasks of the environment, newest first, with the newest 50 log lines each. An installation has `stage`, as in the [scene](#scene). `?environment=all`, on the route of the computer, lists those of every environment. |
| `POST /api/tasks` | Start a task in the environment: `{operation, sdk?, version?, scope?, source?, alias?, path?, force?, yes?, use?, reinstall?, as?, unlink?}`. `unlink` is valid for a project `use` and asks vfox not to make a symlink. Answers 201 with the task. |
| `GET /api/tasks/<id>[?wait=taken]` | One task with the newest 500 log lines. `wait=taken` waits until a command that removes a value has read it (or the request times out). The route of the computer, as the three below it, takes a task of any environment; that of another environment only its own. |
| `GET /api/tasks/<id>/log` | The retained full log of a failed task as plain text (404 when none was kept). |
| `POST /api/tasks/<id>/cancel` | Cancel a queued or running task. |
| `POST /api/tasks/<id>/retry` | Run a finished task again; one that is queued or runs already, as a retry of it, is answered instead. Refused with `vfoxOutdated` where the vfox of the environment of the task is too old, whichever route asks. |
| `DELETE /api/tasks/finished` | Take the finished tasks of the environment out of the list, with `?environment=all` on the route of the computer those of every environment: `{cleared: true, clearing}`, the number of this clearing, 0 where there was nothing to clear. A task that was cancelled while it ran is finished once its process has ended (it has a `finishedAt` then): until then it stays listed. |
| `POST /api/tasks/finished/restore[?clearing=<number>]` | Take a clearing back (same-origin), of the environment or, with `?environment=all` on the route of the computer, of every one: `{restored: <count>}`. With `clearing`, only that one, and nothing where tasks were cleared again since; without it, the latest. A client offers no undo of a clearing of nothing. The application keeps the cleared tasks and the log files of the failed ones until a later clearing takes something, or it ends. |

A task names its `environment` by ID (`local` for the computer). It carries `hasFullLog` when its complete output was kept on disk. The
queue spills every running task to per-task files under the OS user cache
(`vfox-plus/tasks`), capped per file and pruned to the newest 20; only
failed tasks keep theirs, successful and cancelled ones delete theirs, and a
forgotten finished task deletes its file with it, once no clearing can be taken
back. A task looks like this:

```json
{"id": 3, "environment": "local", "operation": "install", "sdk": "nodejs", "version": "24.11.1",
 "commandLine": "vfox install --yes nodejs@24.11.1", "status": "running",
 "progress": 0.42, "createdAt": "…", "startedAt": "…",
 "log": ["…"], "droppedLines": 0}
```

A failed task has `errorMessage`, what vfox or the computer said, and, where the failure has a reason with a code of its own, `errorCode` (such as `planUndoRunInUse`, a task that an undo did not run because the version is still in use). A client says the words of a code in its own language and shows `errorMessage` for a code that it does not know, or none; a computer that is older than the code sends no `errorCode`.

A task that works in the folder of a project, such as a use or an unuse in the project scope, has
`path`, that folder. A task of `aliasSet` or `aliasUnset` also has `alias`, the alias that it names, which the
title of the task says. An install of a second copy of a version has `copyOf`, that version, while `version` is the
name of the copy.
A project `use` made with `unlink` also has `unlink: true` on the task. Once a project `use` has succeeded, the task
has `wrote`: the version that vfox wrote in the project file, which is the installed version that the name of the command
stands for (`22` as `22.21.0`, an alias as what it names), left out where it was not read, and by older computers.

A task that takes a value away — a global unuse, an alias unset, or an unuse of a project tool — carries `takenReady`
and `takenKnown`. The first is false until the computer has read under its locks what the command removes; the second
says that read succeeded. `taken` is that value: the global version, the version the alias stood for, or the version the
project file asked for. An empty `taken` with `takenKnown: true` means there was nothing to restore. Where a project
value had `unlink = true`, `takenUnlink` is true too. New clients wait for the read and write `taken` back rather than
the value they showed before a terminal changed it; they do not restore a stale value when the read failed or the task
is no longer available. A retry reads again as it runs. Older servers leave these fields out, so clients retain their
legacy behavior.

Operations: `install` (sdk + version, optional `use` to switch after installing and `reinstall` for a fresh copy, or
`as`, a name for a second copy of the version (`vfox install --as`), which excludes `reinstall`), `uninstall` (sdk + version), `use`
(sdk + version, the `global` scope, or the `project` scope with the `path` of a [listed project](#projects); optional
`unlink` on a project use to keep vfox from making a symlink), `unuse`
(sdk, the `global` scope, which is also the scope of a request that names none, or the `project` scope with the `path`
of a listed project; a request cannot name another directory of the machine that runs vfox), `add` (the name of a
plugin of the registry, or a remote URL, as `source`, + optional `alias`; local paths are rejected), `remove` (sdk),
`update` (sdk, or empty for `--all`), `link` (sdk + version + `path`, optional `force`),
`linkDetect` (sdk, optional `yes`), `aliasSet` (sdk + alias + version),
`aliasUnset` (sdk + alias), `doctorAdopt` (optional sdk + version), `migrate` (`path`, an absolute folder, to which
vfox moves the installed versions and which it then uses, see
[where the versions are](vfox-cli-contract.md#where-the-versions-are); a relative one answers 400 `notAbsolute`), `addAndLink` (the name of a plugin of the registry
as `source`, and `links`, up to 100 of `{version, path}`: it adds the plugin and, once vfox has, links each folder as
the version, or as the next of `<version>-system`, `<version>-system-2`, … that vfox can take; the answer is the task
that adds, and the links are tasks of their own. Asked again while the plugin is added, it answers the same task,
and the folders of every request are linked). Unknown operations and missing fields answer 400.

The application checks the name of a `link` first, which blocks while vfox answers: a name that vfox does not take
(`latest`, or other characters than letters, digits, `.`, `_`, `+` and `-`), one that an alias of the plugin has,
one of an installed version, and one of a linked version without `force` answer 400 with the reason, in English, and
as a [code](#errors) (`linkNameInvalid`, `linkNameInstalled`, `linkNameLinked` or `linkNameAlias`). The name of a copy
(`as`) is checked in the same way, and may not be only digits and dots (`linkNameNumber`). `linkDetect` with `yes`
links all that is found without that check: a client links the finds one by one with `link`.

## SDKs of the system

`GET /api/system` (session) answers what the environment has besides the versions that vfox installed: what each
added plugin finds (`vfox link --detect`, which links nothing) and the plugins that could be added, because
commands of their SDKs are on the PATH of the environment (`mygo/state/system.go`). It waits for vfox to be checked as the other routes do, but not for the looks, which may take long: it
starts, in the background, those that are needed and answers what is known now. The [events](#events) say `system`
when more is known, and the client reads the answer again. `?refresh=true` looks for everything again, such as when
the person asks to: a client sends it once, and reads without it afterwards.

```json
{"vfox": {"availability": "ready", "version": "1.1.1", "activations": []}, "scanning": true,
 "plugins": [
  {"plugin": "java", "state": "done", "checkedAt": "2026-11-30T09:00:00Z",
   "found": [{"version": "21.0.4-ms", "path": "/opt/jdk-21", "note": "Microsoft JDK (LTS)"}],
   "skipped": [{"version": "17.0.12", "reason": "linked", "path": "/opt/jdk-17", "existing": "17-system",
                "message": "17.0.12: /opt/jdk-17 is already linked as 17-system"}]},
  {"plugin": "golang", "state": "failed", "error": "…", "checkedAt": "…",
   "found": [], "skipped": []},
  {"plugin": "mvn2", "state": "unsupported", "found": [], "skipped": [], "checkedAt": "…"},
  {"plugin": "nodejs", "state": "running", "found": [], "skipped": []}],
 "suggestions": [{"plugin": "python", "commands": [{"name": "python3", "path": "/usr/bin/python3"}]}],
 "outside": [
  {"plugin": "golang", "added": false, "commands": [], "installs": [
    {"version": "1.23.4", "name": "1.23.4", "path": "/usr/local/go", "sources": [{"id": "golang-org", "name": "go.dev"}]}]},
  {"plugin": "nodejs", "added": true, "commands": [], "installs": [
    {"version": "18.20.4", "name": "18.20.4", "path": "/home/u/.nvm/versions/node/v18.20.4",
     "sources": [{"id": "nvm", "name": "nvm"}], "note": "installed by nvm"},
    {"version": "18.19.1", "path": "/usr", "sources": [{"id": "apt", "name": "apt"}], "shared": true}]},
  {"plugin": "python", "added": false, "installs": [], "commands": [{"name": "python3", "path": "/usr/bin/python3"}]}]}
```

- `vfox` is as in the [inventory](#inventory). Nothing is looked for unless `availability` is `ready` (an
  [outdated](environments.md#vfox-in-an-environment) vfox is never asked, and an environment that is stopped is not
  started), and `plugins` and `suggestions` are then empty.
- `scanning` is true while looks run or wait. A few plugins look at once.
- `error` says why the added plugins are not known, such as a failure of `vfox list`.
- `plugins` are the added plugins, in the order of the inventory. A `state` is `pending` (waiting), `running`,
  `done`, `unsupported` (the plugin cannot look: its SDKs are linked by hand) or `failed`. While a plugin looks
  again, `found`, `skipped` and `error` are those of the look before.
- `found` are the installs that vfox can link, `skipped` those that vfox leaves out, with `reason` `installed` (a
  version of that name is installed), `linked` (its folder is linked as `existing`, with its `path`), `alias` (an
  alias of the name names `existing`) or `other`, and `message`, which is vfox's sentence.
- `suggestions` are plugins that are not added although commands that their [profile](profiles.md) names are on
  the PATH, with each command and where it is; a plugin that was added under an alias counts as added once its
  files were read. Adding one is the task `add` with the name as `source`. They are found by looking at the files of
  the PATH, in one script run in another environment.
- `outside` puts together, by SDK and in the order of their names, the installs that vfox does not know and could
  link: those that the plugins find (`found`) and those where the [profiles](profiles.md#installs) say other tools
  install them (see [SDKs on the machine](vfox-cli-contract.md#sdks-on-the-machine)), and the commands of the plugins
  that are not added. `plugin` is the name that an added plugin has, or the one that `addAndLink` takes where `added`
  is false. An install has `version` (left out where nothing says it), `path`, `sources` (each with an `id` and the
  `name` that is the same in every language, but for `system`, `manual`, `installer` and `vfox` (the plugin alone),
  which a client names in its language), `note` and either `name`, the version name that linking it proposes, or
  `shared`: its folder holds other programs besides the SDK, which a client does not offer to link. A computer with
  an older vfox+ leaves `outside` out; a client then shows `found` and `suggestions`.

The application keeps what it found until something changes it: a task that changes versions or plugins marks the
plugins that it touched as out of date, and the next request looks with them again; a change of the vfox executable,
of its configuration or of the settings of the environment forgets everything.

## Shells

`GET /api/shells` (session) answers the shells of the environment, whether vfox is activated in each and those that
it lacks, as the application finds them (see [finding shells](vfox-cli-contract.md#finding-shells),
[shells that are not installed](vfox-cli-contract.md#shells-that-are-not-installed) and
[activation state](vfox-cli-contract.md#activation-state)). The route only reads: the application alone activates
vfox in a shell, on its own machine, once the person agrees, so another device shows how to activate one and copies
the command. As the [SDKs of the system](#sdks-of-the-system), it does not wait for the look: it starts one when
nothing is known, and answers what is known now; the [events](#events) say `shells` when that changes.
`?refresh=true` looks again.

```json
{"vfox": {"availability": "ready", "version": "1.1.1", "activations": []}, "loading": false, "loaded": true,
 "shells": [
  {"id": "pwsh:c:\\program files\\powershell\\7\\pwsh.exe", "family": "pwsh", "name": "PowerShell 7",
   "path": "C:\\Program Files\\PowerShell\\7\\pwsh.exe", "version": "7.5.4", "default": true, "vfoxShell": "pwsh",
   "kind": "startup", "file": "C:\\Users\\u\\Documents\\PowerShell\\Microsoft.PowerShell_profile.ps1",
   "command": "Invoke-Expression \"$(vfox activate pwsh)\"", "state": "active",
   "activatedIn": "C:\\Users\\u\\Documents\\PowerShell\\Microsoft.PowerShell_profile.ps1"},
  {"id": "wsl:Ubuntu", "family": "wsl", "name": "Ubuntu", "state": "unknown", "environment": "wsl:Ubuntu"}],
 "available": [
  {"id": "clink", "name": "Clink", "url": "https://chrisant996.github.io/clink/",
   "commands": ["winget install --id chrisant996.Clink -e"],
   "notes": [{"kind": "minimumVersion", "value": "1.3.10"}]}]}
```

- `vfox` is as in the [inventory](#inventory). The shells of another environment than the computer are looked for
  only while its vfox answers; the computer's are looked for whatever its vfox.
- `loading` is true while a look runs, and `loaded` once one found the shells; `error` says why the latest look failed,
  while `shells` and `available` keep what was found before.
- `available` lists what vfox works with and the environment lacks, a list of its own so that a client that knows
  nothing of it shows nothing new; an older application answers none. An item is `{id, name, url, commands?, notes?}`:
  `id` is `bash`, `zsh`, `fish`, `pwsh`, `nushell`, `gitBash` or `clink` (Windows only, for a Command Prompt without
  Clink), `url` its official page, which a client opens on its own device (only as an `http` or `https` address),
  and `commands` what installs it with the package manager of the environment, none where only the page says how. Its
  notes are of the kinds `minimumVersion` (vfox works with `value` or newer), `communityPackage` (the package may be
  older) and `microsoftRepository` (the packages are in the repository of Microsoft, which the page adds).
- A shell is `{id, family, name, path?, version?, default?, vfoxShell?, kind?, file?, command?, url?, state,
  activatedIn?, notes?, environment?}`: `family` is `pwsh`, `windowsPowerShell`, `cmd`, `gitBash`, `bash`,
  `zsh`, `fish`, `nushell` or `wsl`; `state` is one of the [activation states](vfox-cli-contract.md#activation-state);
  `kind`, `file`, `command` and `url` say how to activate it, as an activation of the [inventory](#inventory) does;
  `activatedIn` is the file that activates vfox, also where the shell does not read it; a distribution of WSL names its
  `environment`.
- A note is `{kind, file?, command?, value?}`, with `kind` `executionPolicy`, `loginFile`, `mintty`, `globalOnly`,
  `clinkNotStarted`, `scriptMissing`, `unreadable`, `zdotdir` or `notOnPath`; the client says it in its language. The
  kinds `executionPolicy`, `loginFile`, `clinkNotStarted`, `scriptMissing` and `notOnPath` keep an activation from taking
  effect. For `notOnPath` the line of `file` calls vfox by its name and no new shell finds it, `value` is the folder of
  vfox and `command` the line that calls it by its path, to put in its place. A shell's `command` is the line that the
  application writes: it calls vfox by its path where a new shell would not find it by its name
  ([the contract](vfox-cli-contract.md#activating-a-shell)).

## Installing vfox

`GET /api/vfox/installer` (session) answers where [installing vfox](vfox-cli-contract.md#installing-vfox) in the
environment stands, after having started, in the background, to look for the latest release where nothing is planned;
`?refresh=true` looks again, and alone looks past a failure, which every other `GET` answers, so that a client that
reads again after each event is told of it. `?version=1.1.1` plans the release of that version, looked for by its tag
(`releases/tags/v1.1.1`), in place of the latest, and `?version=` with nothing the latest again; a word that cannot be a
version (anything but ASCII letters and digits and `.-+`, after a leading `v`) is refused with 400 `invalidRequest`, and so
is a choice while a release installs, with `installRunning`. The choice lasts as long as a plan does (ten minutes), until
the install is done, or until the dialog of the desktop opens again, and a release that is not there fails to be planned like
any other look. `POST /api/vfox/installer` (session, same origin) with
`{"version": "1.1.1"}` installs the release that was planned, which must be that version (409 otherwise), and answers
202. Neither waits: the [events](#events) say `installer` as it goes. A computer with an older vfox+ answers 404,
which `HEAD`, answered 405 otherwise, tells without starting anything.

```json
{"vfox": {"availability": "notFound", "activations": [], "error": "…"}, "phase": "planned",
 "plan": {"version": "1.1.1", "page": "https://github.com/version-fox/vfox/releases/tag/v1.1.1",
          "path": "/home/u/.local/bin/vfox",
          "commands": [{"id": "script", "manager": "install script",
                        "script": "(cd \"$(mktemp -d)\" && curl -sSL … | bash -s -- --user --version 1.1.1)"},
                       {"id": "apt", "manager": "apt", "script": "echo … | sudo tee /etc/apt/sources.list.d/versionfox.list\n…",
                        "administrator": true, "unsigned": true}]}}
```

- `phase` is `idle`, `planning`, `planned`, `downloading` (with `progress`, from 0 to 1, where the size is known),
  `writing`, `done` or `failed`; `error` says why it failed, in English. A `done` install made the environment use the
  vfox at `plan.path`, as its settings say when needed.
- `plan.replaces` is true where a file is at `plan.path` already. `plan.commands` are the other ways to install vfox, which a
  person runs in a terminal of the environment, those that need no administrator first
  ([the contract](vfox-cli-contract.md#installing-vfox) lists them): `id` names the way (`script`, the install script of
  vfox, `homebrew`, `scoop`, `winget`, `apt`, `dnf`, `yum` or `aur`); `administrator` is true for a way that needs an
  administrator, which the clients keep behind a "more ways"; `unsigned` is true where the repository that it adds signs
  nothing; `mirrored` is true for a script and a download that come through the update mirror of the settings, and
  `mirrorLeftOut` for the install script where the settings have an update mirror that is not an `https://` address, which
  the script does not go through: it comes from GitHub, which the clients say on a line of its own under the note of the
  script. What is false is left out. An older vfox+ sends neither `id`,
  `administrator` nor `mirrored`, so a client lists its commands as it listed them, without saying that they need no
  administrator, and one that sends them without `mirrorLeftOut` says nothing of a mirror that it leaves out; a client that
  does not know a field ignores it.
- An environment that is stopped is not started: planning there fails.

## Health

`GET /api/doctor[?sdk=<name>[&version=<version>]]` (session) answers the health of vfox and of the installed SDKs,
as `vfox doctor --json` says, without the findings about the process that asked (see
[the CLI contract](vfox-cli-contract.md#health-aliases-and-linked-versions)). Timeouts answer 504, an outdated
vfox 502. A request without `sdk` asks for the report of the whole environment that the desktop and the
[notices](#notices) read: one that arrives while the report is being read waits for it and does not read it again, and
one that arrives after it reads it again, which the desktop and the other devices see too. A report that is dropped while
a request waits for it, as when vfox stops being ready or the environment is made again, is not answered as one that
found nothing: vfox is asked again, and where it cannot answer, the request is refused with its reason (502). A request
with `sdk` asks vfox about that plugin alone and changes nothing else.

```json
{"ok": false, "findings": [{"id": "sdk.drift", "severity": "warn", "sdk": "flutter", "version": "3.47.7-x64",
  "message": "flutter@3.47.7-x64 has changed since vfox installed it (head: 9e4f1c0a6b7d… -> 7c1a2f9d0e8b…).",
  "detail": {"head": "9e4f1c0a6b7d8e2f3a4b5c6d7e8f9a0b1c2d3e4f -> 7c1a2f9d0e8b4a6c5d3e2f1a0b9c8d7e6f5a4b3c"},
  "hints": ["…"], "fix": ["vfox install --reinstall flutter@3.47.7-x64"], "ignored": false,
  "action": "reinstall"}]}
```

A finding is `{id, severity, sdk, version, message, detail?, hints, fix, ignored, action, alias?, rule?}`; `severity` is
`info`, `warn` or `error`, `detail` holds facts of the check, such as each changed fact of `sdk.drift` as
`<was> -> <now>`, and `action` is what the application can do about it, the same in every interface
(`vfox.DoctorFinding.Action`), run as a task:

| `action` | Finding | Task |
| --- | --- | --- |
| `reinstall` | an installed version that changed (`sdk.drift`) or has no command (`sdk.payload-empty`) | `install` with `reinstall`. vfox removes the old copy first, so a download that fails leaves no version: say so before. |
| `adopt` | `sdk.no-receipt` | `doctorAdopt` |
| `unlink` | `sdk.link-dangling` | `uninstall`, which removes the link only |
| `install` | `sdk.install-interrupted` | `install` |
| `addPlugin` | `sdk.plugin-missing` | `add` with the name as `source` |
| `unsetAlias` | `alias.dangling` | `aliasUnset` with `alias` |
| `none` | the others, among them a linked SDK that changed, which vfox does not own and does not replace, `plugin.incompatible` (vfox is upgraded the way it was installed) and `path.shadowed` | the hints say what the person can do |

A finding that the person does not want to see is ignored in vfox+, which applies the rules to the report itself, so
that ignoring and taking it back show at once. `POST /api/doctor/ignore` (session, same origin) with the `{id, sdk?,
version?}` of a finding hides it and answers `{rule}`, such as `sdk.drift:flutter@3.47.7-x64`, as `vfox doctor
--ignore` names it; `DELETE /api/doctor/ignore?rule=<rule>` takes it back and answers `{restored: true}`. The rules are
kept per environment in the settings, and a change that cannot be saved answers 500 `settingsNotSaved`; a body without a
finding answers 400 `missingFields`. In a report, a finding that a rule matches is `ignored`, carries the `rule` that
matches it, and does not make `ok` false.

## Notices

What needs the person in an environment, and what became of it, as the computer decides it (see
[Notices](ui-spec.md#notices)): the [projects](#projects) that miss versions, the [SDKs of the system](#sdks-of-the-system)
that vfox could link, and the findings of the [health check](#health). The web interface and the phone app only draw it.

`GET /api/notices` (session) answers the notices as they stand, and `POST /api/notices` (session, same-origin) marks
them as read or as new again. Another method answers `405`.

```json
{"notices": [
   {"id": "project:/home/me/api", "kind": "project", "severity": "error", "path": "/home/me/api", "name": "api",
    "missing": [{"sdk": "nodejs", "required": "22"}], "state": "new", "first": "2026-12-09T10:00:00Z"},
   {"id": "finding:sdk.drift:flutter@3.47.7-x64", "kind": "finding", "severity": "warn",
    "finding": {"id": "sdk.drift", "sdk": "flutter", "version": "3.47.7-x64", "severity": "warn", "message": "…",
      "hints": ["…"], "fix": ["vfox install --reinstall flutter@3.47.7-x64"], "ignored": false, "action": "reinstall"},
    "state": "read", "first": "2026-12-08T09:00:00Z", "read": "2026-12-09T10:05:00Z"},
   {"id": "system", "kind": "system", "severity": "info", "found": 2, "state": "resolved",
    "first": "2026-12-01T08:00:00Z", "resolved": "2026-12-07T08:00:00Z"}],
 "unread": 1, "changed": []}
```

- A notice is `{id, kind, severity, state, first, read?, resolved?}` with the fields of its `kind`. `kind` is `project`
  (`path`, `name` and `missing`, the versions that the project asks for and vfox cannot put in effect, each
  `{sdk, required}`), `system` (`found`, how many SDKs of the system vfox could link) or `finding` (`finding`, a finding
  of [the health check](#health) with its `action` and `alias`). The `id` stays the same for as long as the same thing
  needs attention: `project:<folder>`, `system`, and `finding:<check>:<plugin>@<version>`, with `:<alias>` for an alias,
  and `:<directory>` for `path.shadowed` or `:<path>` for `path.unusable`, which tell of each folder in a finding of its
  own. Findings that have one ID all the same get `#2`, `#3` and so on, in the order of vfox.
  `severity` is `error`, `warn` or `info`. The times are RFC 3339 in UTC; `read` is there while the notice is read, and
  `resolved` once it is.
- `state` is `new` (it needs attention and nobody marked it), `read` (it needs attention and was marked as read) or
  `resolved` (it does not need attention any more). The answer is in the order that the interfaces show: those that are
  new, then those that were read, the worst first and, among equals, in the order of the sources (the projects, the
  SDKs of the system, the findings in the order of vfox), then those that are resolved, the newest first. `unread` is
  how many are new. A client does not sort again.
- A notice that was marked as read is new again on **news** about it, and only then: a version that the project did not
  miss before, a finding that is worse, or whose message or details changed, more SDKs of the system. A notice that is
  not found any more is resolved, read or not, and a resolved one that returns is a new notice. Resolved notices are
  kept for 30 days, and the computer keeps at most 200 notices, those that need attention never dropped.
- What the computer has not read is not known: while vfox is not ready, a project has not been looked at, or the
  health check or the look for SDKs of the system has not answered (or is being read again), the notices of that source
  are neither listed nor resolved. A look for the SDKs of the system that fails keeps what it found before. The notices
  are decided from what the pages of the environment load, so a client still asks for [`/api/projects`](#projects),
  [`/api/system`](#sdks-of-the-system) and [`/api/doctor`](#health) as it does for its own pages; `GET /api/notices` loads
  nothing.
- `POST` takes `{"action": "read", "ids": [...]}`, `{"action": "read", "all": true}`, which marks every notice that
  is new, or `{"action": "unread", "ids": [...]}`, and answers as `GET` does, with `changed`, the IDs of the notices
  whose state changed: an unknown ID, and a notice that is in that state already, change nothing and are not in it. **Undo
  is the opposite action with exactly the IDs of `changed`.** More than 200 IDs to `read` (`unread` takes any number, as
  the undo of `all` names what it marked), an action that is neither, `all` with `unread`, and no IDs answer `400`
  (`invalidRequest`, `missingFields`); a page of another site `403`. Marking is seen by every device at once: the
  [events](#events) say `notices`.
- The marks and what became of the notices are kept between runs of the computer, in `notices.json` next to the settings,
  for each environment alone (see [architecture](architecture.md#the-notices)).
- A computer from before the notices answers `404`: a client says that the computer needs an update and lists none, and
  does not make the list itself. The web interface takes any `404` of the route for that, but the one that says that the
  environment is none (`noSuchEnvironment`), which is an error of its own.

## Plugins

`POST /api/plugins` (session, same-origin) adds a plugin from a JSON body
`{source, alias?}` (remote URLs only) or from a `multipart/form-data` upload
(`file` plus optional `alias`, at most 33 MiB). vfox gets a copy of an upload in
a new directory, of its user only, of its temporary directory in the environment,
which the task finalizer deletes (and a file of the form that the temporary directory
kept while the upload was read, which is deleted once it is); vfox moves the file away when it adds it, even when
that fails, so a retry of the task (`POST /api/tasks/<id>/retry`) writes a new copy
of the file, which the task keeps for that if it is no larger than 4 MiB. The retry of
a plugin that the person added from a file of the computer copies that file again, as it
is then. A retry that cannot make its copy is a task that failed, with the reason.
Answers 201 with the task.

## Projects

The projects of an environment (see [the interface](ui-spec.md#projects)): folders whose `.vfox.toml` names the
versions that vfox puts in effect in them. A request names a project only to pick one that the application holds,
whose own path it then uses; no request names a folder of the machine for the application to open.

| Method and path | Meaning |
| --- | --- |
| `GET /api/projects` | The projects with what vfox says of each, and the folders that the computer suggests, see below. It waits for vfox up to the load timeout; a project still being asked about, or one that waits for vfox to be probed, has `loading`. With `?refresh=true`, vfox is asked again about every project, as their `.vfox.toml` files change by hand, too. |
| `POST /api/projects` | Add a suggested folder (or a listed one), `{path}` (same-origin), or one that was removed lately: a project that `DELETE` forgot, or that the application removed, is remembered for ten minutes by the wall clock, the time that the computer sleeps among them (the last twenty), which is how a device **undoes a removal**, as a removal asks nothing; whoever adds it again in that time, a device that types the folder too, finds it in the group that it was in. Another folder answers 400 `projectNotSuggested`. Answers the list. |
| `DELETE /api/projects?path=<path>` | Forget an added project, whose files stay (same-origin). 404 for a project that is not listed. Answers the list. The list is a setting: a change of it that cannot be saved, by this request or by `POST`, answers 500 `settingsNotSaved`, and is used. |
| `POST /api/projects/install` | Queue `vfox install` for each version of a listed project that only installing puts right, `{path}` (same-origin): 201 with the tasks. 404 for a project that is not listed, 400 where vfox is outdated. |

```json
{"projects": [{"path": "/work/app", "name": "app", "source": "added", "loading": false, "file": true,
  "tools": [{"sdk": "maven", "required": "3.9.16", "current": "3.9.16", "plugin": true, "unlink": true},
            {"sdk": "nodejs", "required": "22", "fallback": "24.11.1", "plugin": true, "candidates": ["22.21.0"]},
            {"sdk": "python", "required": "3.12.7", "current": "3.12.7", "legacy": true, "plugin": true}], "missing": 1}],
 "suggestions": ["/home/me/other"]}
```

`source` is `added`, or `container` for the project of a development container, which cannot be forgotten.
`group` is the name of the group that holds the project, left out where it is in none; a client that does not know it shows no tag,
and a computer from before the groups leaves it out. `error` says why a project cannot be read. `file` says whether it has a `.vfox.toml` or a `vfox.toml`. `unlink: true` says the
project file asks vfox not to make a symlink for the version. A tool is missing without
`current`, the version that vfox puts in effect in the folder; `fallback` is the version that is in effect instead of
`required` where that is not installed, such as the global one, left out where none is. `legacy` is true where a
version file of the project, such as `.nvmrc` or `.tool-versions`, asks for the version and the project file does not
name the tool: a client offers no removal of it from the project. A tool can be installed when it is missing, has no
`candidates`, installed versions that the written version names in part or by an alias, and is not `refused`.
`refused` is left out where vfox may be asked for the tool; it is `path` where the plugin name or the version is
a path (see [the CLI contract](vfox-cli-contract.md#process)), which vfox would take into the paths of its folders,
and `invalid` where it is not one that vfox takes. Clients say why instead of offering to install it; no request
installs it. `plugin` says whether the plugin is added; installing adds it.

## Scene

`GET /api/scene` (session) answers what the pictures of the [overview](ui-spec.md#overview) show of an
environment, which the web interface and the phone app draw from this answer, as the desktop draws its own
(`mygo/core/scene`, which `mygo/state/scene` lays out). It waits for vfox as the projects do.

```json
{"pipeline": {"current": {"task": 4, "environment": "local", "sdk": "java", "version": "21-tem", "status": "running",
   "stage": "download", "progress": 0.42, "line": "Preinstalling java@21-tem..."},
  "queue": [], "ended": []},
 "doing": {"current": {"task": 5, "environment": "local", "sdk": "java", "version": "21-tem", "operation": "use", "scope": "global",
     "status": "running"},
   "queue": [], "ended": [{"task": 3, "environment": "local", "sdk": "", "version": "", "operation": "migrate",
     "target": "/data/sdks", "status": "succeeded", "ended": 1766563200000}]},
 "map": {"nodes": [{"id": "global", "layer": 0, "kind": "global", "state": "ready", "x": 0, "z": 0},
   {"id": "version:java@21-tem", "layer": 1, "kind": "version", "label": "21-tem", "sdk": "java", "state": "installing", "x": 0, "z": 0},
   {"id": "plugin:java", "layer": 2, "kind": "plugin", "label": "java", "sdk": "java", "versions": 2, "state": "ready", "x": 0, "z": 0}],
  "links": [{"from": "version:java@21-tem", "to": "plugin:java", "state": "installing"}]}}
```

- `pipeline` is the conveyor of the installations of every environment: `current`, the one that runs (left
  out without one), `queue`, those that wait, the oldest first (installations that run beside the current one
  are among them), and `ended`, the three latest that ended, the newest first. `stage` is what vfox said it
  reached: `resolve`, `download`, `verify`, `unpack` or `done`, left out before it said any.
- `doing` is the same for the other tasks that have a [picture of their function](design-system.md#the-pictures-of-the-functions):
  `current`, the one that runs and was started last (left out without one), `queue`, the others that run or wait, the oldest first,
  and `ended`, of each family the three latest that ended, the newest first. It is left out of the answer where it would be empty. A
  parcel of it has `operation`, the name that the task gives the operation of vfox (`use`, `unuse`, `addPlugin`, `removePlugin`,
  `updatePlugin`, `updateAllPlugins`, `migrate` or `uninstall`; a parcel of `pipeline` has none, which says an installation) and, of a
  migration, `target`, the folder that the versions move to, and, of a `use` and an `unuse`, `scope`, where they act: `global` for the
  user or `project` for one folder, as the flag of the command line says (`vfox use --global|--project`); `scope` is left out of every
  other parcel, and a client that finds none draws no scope (a computer that is older sends none, and a client that is older ignores
  it). It has no `stage` and no `progress`, which only an installation has;
  `line` and `error` are the last line that vfox printed and what it said of a failure. The operations that no picture is for (`link`,
  `linkDetect`, `aliasSet`, `aliasUnset` and `doctorAdopt`) are in neither list. Which picture a client shows is no field of the answer:
  each client chooses by one rule, from the family of each operation (`scene.Choose`, and `choosePicture` in `mygo/web/src/family.ts`).
- A parcel that ended, of either list, has `ended`: when its task ended, in milliseconds since the epoch. It is left out of a parcel that
  has not ended, and by a computer that is older. Tasks that run in other environments run beside each other, so the task that was
  started first may end last; of the tasks that ended, the client draws the [picture](design-system.md#the-pictures-of-the-functions) of
  the one that ended last, by `ended` and, where one of the two parcels says none or both say the same, by the task numbers, which grow
  as tasks are started.
- The two are compatible both ways. `pipeline` is the installations alone, as it always was, and the rivers of the map read it only. A
  client that does not know `doing` ignores it and draws the installations on the conveyor; one that knows it, and gets none from a
  computer that is older, draws the same. A parcel whose `operation` a client does not know is left out of its pictures.
- `map` is the environment in three planes: `layer` 0 holds the global versions (`kind` `global`, which a
  client names) and the projects, 1 the versions that they use, miss or that are installed now, and 2 the
  plugins. A `state` is `ready`, `missing` or `installing`. `x` and `z`, from -1 to 1, place a node on its
  plane, in an order that crosses few links; the nodes come plane by plane, in that order.

## Theme

`GET /api/theme` (session) answers the colour scheme of the application, which the web interface takes
on over the defaults of its style sheet:

```json
{"seed": "#f28c1b",
 "light": {"primary": "#88521c", "on-primary": "#ffffff", "surface-container-low": "#fff1e8"},
 "dark": {"primary": "#ffb779", "on-primary": "#4c2700", "surface-container-low": "#221a14"}}
```

`seed` is the colour that the scheme is generated from: the accent colour of the desktop while the
settings follow it and the application has learned it from its window, which it keeps while it runs
without one, and otherwise the colour chosen in the settings. `light` and `dark` hold every colour
role of the scheme (the example shows three), by the names of the tokens of `mygo/ui/mcu`
(`surface-container-low`), as `#rrggbb`. The scheme is the application's and not an environment's,
so the route has no `/api/environments/<id>/` form. The [events](#events) say `web` when the seed
changes. Methods other than `GET` answer `405`.

## Settings and vfox configuration

| Method and path | Meaning |
| --- | --- |
| `GET /api/settings` | The GUI settings: `{vfoxExecutable, extraEnvironment, language, updateMirror}`; `vfoxExecutable` and `extraEnvironment` are those of the environment of the route, which another device reads and does not change. The mirror prefixes the GitHub downloads of releases, which are checked by the SHA-256 that GitHub publishes, and, only where it is an `https://` address, the install script of vfox and the online directory of plugin profiles, e.g. `https://gh-proxy.org/` ([Self updates](architecture.md#self-updates)). |
| `PUT /api/settings` | Update `language` (`system`, `english` or `simplifiedChinese`) and `updateMirror`. Unknown languages answer 400, and so does, with `invalidRequest`, an `updateMirror` that is not the stored one and neither empty nor an `http://` or `https://` address. A request that would change `vfoxExecutable` or `extraEnvironment` answers 403 `changeOnComputer` and changes nothing, not the language and the mirror that it names either: the computer changes them, in its own settings (see [Concepts](#concepts)). One that names them with the values that they have, as a client that sends back what it read does, changes the rest: the executable is compared without the spaces around it, and no variables are the same as `{}`. A change that the computer cannot save, as in a folder that cannot be written in, answers 500 `settingsNotSaved` with the `reason`: it is used all the same until vfox+ ends. |
| `GET /api/web` | How other devices connect, and whether the application stays up without its window: `{remote, port, lightweight, listening, addresses[], publicAddress, tunnel, fingerprint, selfSigned, error}`. `remote`, `port` and `lightweight` are the settings `webRemote`, `webPort` and `lightweight`; the rest says what the remote server made of them: whether it is `listening`, the `addresses` of the computer on its networks (IPv4 first), the `publicAddress` at which something else publishes the server (the setting `webPublicAddress`, or the address of the Cloudflare quick tunnel while the application publishes it through one, in which case `tunnel` is true; empty when there is none; a tunnel that ends on its own, because its program exits, is taken down with its address, and the `web` event says so), the SHA-256 `fingerprint` of its certificate and whether the application made it (`selfSigned`), and `error` when other devices are allowed and cannot connect (the port is taken, the certificate does not load). |
| `PUT /api/web` | Change any of `{remote, port, lightweight}` (same-origin). A `port` outside 1024 to 65535 answers 400 `invalidPort`. A port that cannot be listened on, such as one that is in use, answers 409 `portUnavailable` and changes nothing: the server binds it before the setting is saved. The answer is the new `GET /api/web`. A change that ends the connection of the caller, which turning other devices off and moving the port do, is answered before it is applied: the answer is whole, says `Connection: close`, and the server applies the change a moment later, so that `listening` and `port` say how it will be. The sessions end with the move, and the devices pair again; a client says so before it asks. Any other change is applied before the answer. A change that is used and cannot be saved answers 500 `settingsNotSaved`, as for `PUT /api/settings`, and a change that ends the connection is answered so before it is applied. |
| `POST /api/web/pairing` | Make a pairing link for a device on the network (same-origin): the body may name the `host`, one of the `addresses` or the `publicAddress`, and answers `{url, svg}`, the link and its QR code as an SVG. 409 when other devices cannot connect or the address is none of the computer's. |
| `POST /api/quit` | Quit the application (same-origin): answers 202 `{quitting: true}` and quits shortly after. Cancels the tasks that run. |
| `PUT /api/config` | Set one vfox key: `{key, value}`. vfox failures answer 502 with its message. `storage.sdkPath`, and the section `storage` that holds it, answer 403 `changeOnComputer`: the path alone would leave the installed versions behind, so another device moves them with the `migrate` task instead. |
| `DELETE /api/config?key=<key>` | Reset one vfox key to its default; `storage` and `storage.sdkPath` answer 403 `changeOnComputer`. |
| `GET /api/storage` | Where the versions of the environment are installed (see [where the versions are](vfox-cli-contract.md#where-the-versions-are)): `{path, pending?}`. `pending` is the folder that an interrupted migration was moving them to, which the `migrate` task finishes; none is said while a `migrate` task waits or runs, nor while one that was cancelled has no `finishedAt` yet. vfox failures answer 502 and timeouts 504. |

## Events

`GET /api/events` (session) is a server-sent-events stream; another method answers `405`. Messages are
`event: <kind>` with a JSON payload, `{}` but for `inventory`, `vfox`, `projects`, `system`, `notices`, `shells` and `installer`
of another environment than the computer, which name it: `{"environment": "<id>"}`. The
client refetches what changed. Kinds: `hello` (after connecting), `task`,
`inventory`, `vfox`, `projects` (the projects of an environment, or what vfox says of one, changed),
`system` (what is known of the [SDKs of the system](#sdks-of-the-system) changed, which happens as each plugin
ends its look, and when something puts what was found out of date), `notices` (the [notices](#notices) changed: one
appeared, was resolved or came back as news, or a device marked some), `shells` (what is known of the
[shells](#shells) changed), `installer` ([installing vfox](#installing-vfox) went on), `environments` (the list of environments, or
whether they are being looked for, changed), `settings` (the [settings of the application](#settings-and-vfox-configuration)
changed, on the computer or on a device, so that an open page reads them again) and `web` (the connections of other devices, the [devices](#devices) that
are paired, or the seed of the [theme](#theme), changed). A
`: ping` heartbeat comment every 25 seconds keeps proxies from closing idle
connections. It is also how a client tells that the computer is there: a network that was
cut without a word leaves the connection open, and so does a computer that hangs while its
system still answers, which TCP alone tells in minutes or never. The phone app takes a stream
that is silent for 65 seconds as broken (see [the phone app](#the-phone-app)).

A stream ends when the session that opened it ends: when that session would expire, even if the device renewed it
meanwhile (a renewal ends nothing that is open, and a client that reads on connects again with its new session), and at
once when its device is revoked. The client that asks again is told 401 if the session is gone. The timer of a stream
stops while the computer sleeps, and the session does not, so every heartbeat looks at the session too: a stream whose
session ended during a sleep ends within 25 seconds of the computer waking.

## Errors

A request that is refused or fails answers with a status and a JSON body, with the type `application/json`:

```json
{"error": "Choose a port between 1024 and 65535.", "code": "invalidPort", "params": {"min": "1024", "max": "65535"}}
```

`error` says why, in English. `code` names the reason and `params` the values that the message names, which a client
says in its own words; both are left out of an answer that only passes on what another program said, such as vfox, in
its own words. A client says the codes that it knows and shows `error` for the others: a code keeps its meaning, so
that a code that is new needs no new client, and a client that reads `error` alone, as every client did before the codes,
still works. The web interface has words in both languages for every code below, and a test of the server keeps its
list the same as this one (`mygo/pair/refusal.go`). The phone app has the same words, as messages of the [shared
catalogues](i18n.md), under keys that start with `refusal` but for two that the desktop says itself (the table of the
codes is `mygo/phone/i18n/refusals.go`),
and a test of it keeps its codes, and the values that their words name, the same as the server's.

A path under `/api/` that is no route is answered the same way: `404` `noSuchEndpoint` for a paired device, as a client
that is newer than the server is told, and `401` `notPaired` for anyone else, as every route answers them; so is one
under the routes of an [environment](#environments).

A reverse proxy, a tunnel or the gateway may stand between the client and the server, and what a proxy answers on its
own is not this JSON: the page of an error, a line of plain text, a page that asks for a sign-in in place of a `200`, or
no answer at all. The web interface says such a failure in the language of its page and shows no raw body: an answer that
is not this JSON is said by its status (*Request failed (502).*), except that a short line of `text/plain`, at most 200
characters and one line, such as the `Too Many Requests` of a proxy, is shown as it is; a `2xx` that is not JSON is said as
an answer that is not from the server; and a connection that was lost, or cut while the answer arrived, as a lost
connection.

| Code | Status | Params | Why |
| --- | --- | --- | --- |
| `notPaired` | 401 | | The request carries no session that lasts. |
| `crossSite` | 403 | | A page of another site made a request that changes something. |
| `methodNotAllowed` | 405 | | The route does not take the method. |
| `noSuchEndpoint` | 404 | | There is no such route: the server may be older than the client. |
| `invalidRequest` | 400 | | The body cannot be read. |
| `requestTooLarge` | 413 | | The body is larger than the server takes (see [Limits](#limits)). |
| `requestTooSlow` | 408 | | The body did not arrive in time (see [Limits](#limits)). |
| `timeout` | 504 | | vfox did not answer in time; what the request changes may still change (see [Timeouts](#timeouts)). |
| `serverFailed` | 500, 502 | | The server could not do what was asked; `error` says why. |
| `vfoxOutdated` | 400, 502 | `version`, `minimum` | vfox is older than the change needs: 400 for a task or a plugin, else 502. |
| `vfoxNotFound` | 502 | `reason` | vfox cannot be started. |
| `vfoxTimedOut` | 502 | | vfox did not answer in time and was stopped. |
| `environmentNotRunning` | 502 | | The environment does not run. |
| `environmentUnreachable` | 502 | `reason` | The environment cannot be reached. |
| `noSuchEnvironment` | 404 | | There is no environment with that ID. |
| `missingFields` | 400 | | The request lacks what it needs; `error` says what. |
| `unknownOperation` | 400 | | The task has no known operation. |
| `scopeNotOffered` | 400 | | From another device, only the global scope and the listed projects are changed. |
| `pluginSourceRefused` | 400 | | A plugin is added from the registry or a URL, never from a file of the computer. |
| `notInRegistry` | 400 | | Only a plugin of the registry is added with its installs linked (`addAndLink`). |
| `invalidPluginName` | 400 | `name` | The name is none of a plugin. |
| `invalidAlias` | 400 | `alias` | The name is none that an alias has. |
| `invalidVersion` | 400 | `version` | vfox takes no version of that name. |
| `linkNameInvalid` | 400 | `name` | The name cannot name a linked version. |
| `linkNameInstalled` | 400 | `sdk`, `name` | A version of that name is installed. |
| `linkNameLinked` | 400 | `sdk`, `name`, `target` | A folder is linked under that name already. |
| `linkNameAlias` | 400 | `sdk`, `name`, `target` | An alias has that name. |
| `linkNameNumber` | 400 | `name` | The name of a copy is only digits and dots. |
| `notAbsolute` | 400 | `path` | The folder is not named by an absolute path. |
| `noSuchTask` | 404 | | No task has the ID. |
| `noTaskLog` | 404 | | No full log was kept for the task. |
| `uploadUnreadable` | 400 | | The uploaded file cannot be read. |
| `projectNotSuggested` | 400 | | Another device adds the folders that the computer suggests, and those removed a moment ago, only. |
| `noSuchProject` | 404 | | The project is not listed. |
| `noDirectory` | 400 | `path` | The folder is not there. |
| `installRunning` | 400 | | vfox is being installed already. |
| `notPlanned` | 409 | | The release to install is not the one that was planned. |
| `noSuchPlugin` | 404 | `name` | vfox knows no plugin of that name: it says so for a name that is not added, which the server answers as 404 and not as a failure of vfox. |
| `noSuchVersion` | 404 | `name`, `version` | No version of the plugin is installed under that name. |
| `noProfile` | 404 | `name` | The application knows nothing more of the plugin. |
| `noSearchChoice` | 400, 404 | `name` | The plugin offers no choice of what it lists. |
| `unknownSearch` | 400 | `name`, `value` | The plugin lists no such choice. |
| `detectUnsupported` | 404 | `name` | The plugin cannot look for the installs of the computer. |
| `unknownVariable` | 400 | `name`, `key` | The plugin does not read the variable. |
| `variableNotAddress` | 400 | `key` | The variable takes an address that starts with `http://` or `https://`. |
| `variableNotChoice` | 400 | `key` | The variable takes one of its listed values. |
| `variableNotText` | 400 | `key` | The variable takes one short line of text. |
| `noPairing` | 404 | | This server cannot pair other devices. |
| `noQuit` | 404 | | This server cannot end the application. |
| `otherDevicesOff` | 409 | | Other devices are not allowed to connect. |
| `noSuchAddress` | 409 | | The computer has no such address on a network. |
| `noSuchDevice` | 404 | | No paired device has the ID. |
| `invalidPort` | 400 | `min`, `max` | The port is none that other devices may connect to. |
| `portUnavailable` | 409 | `port`, `reason` | The port cannot be listened on, and nothing was changed. |
| `unknownLanguage` | 400 | | The application has no such language. |
| `settingsNotSaved` | 500 | `reason` | The change of the settings is used until the application ends, but the settings could not be saved. |
| `changeOnComputer` | 403 | | The vfox executable, the environment variables and `storage.sdkPath` alone are changed on the computer only; nothing of the request was changed. |
| `notExport` | 400 | | The file is no export of the settings of vfox+, or one that this version cannot read (see `POST /api/backup`). |
| `nothingToUndo` | 409 | | No import was applied, or the settings changed since it (see `POST /api/backup/undo`). |
| `groupNameEmpty` | 400 | | A group needs a name. |
| `groupNameLong` | 400 | | The name of the group is too long. |
| `groupNameTaken` | 409 | | Another group has the name. |
| `noSuchGroup` | 404 | | There is no such group. |
| `noSuchGroupUse` | 404 | | There is no such change of a group: the computer keeps the last twenty. |
| `groupUseUndone` | 409 | | The change of a group was taken back already. |
| `planEmpty` | 409 | | The plan has nothing to do. |
| `noSuchPlanRun` | 404 | | There is no such applied plan: the computer keeps the last twenty. |
| `planUndone` | 409 | | The plan was taken back already: an undo dealt with its tasks, and none that succeeded is left. |
| `gatewayNotPaired` | 401 | | The gateway is paired with no vfox+, or its session ended (see [the gateway](#the-gateway)). |
| `instanceUnreachable` | 502 | `address`, `reason` | The gateway cannot reach vfox+. |
| `instanceCertificate` | 502 | `address`, `fingerprint`, `trusted` | The certificate of vfox+ is not the one that the gateway trusts. |
| `instanceChanged` | 502 | | The gateway was paired with another vfox+ while the request was under way. |
| `sessionRenewed` | 503 | | The gateway renewed its session while the request was under way, and it cannot send it again (see [the gateway](#the-gateway)). |
| `gatewayRenews` | 403 | | The session of the gateway is the gateway's to renew. |

What is not JSON is the pages of the gateway, which a browser opens and a person reads (the answer to a pairing link that does not
work is one of them, a `403` page that says why and what to do; see [the gateway](#the-gateway)); the web app manifest; and a
log, which is text.

## Timeouts

A request waits for vfox for two minutes at most, however many things it waits for: the time begins once the server has
read the request, and is one for all of them together (a search, the versions that it needs, the aliases). What happens
when it is over depends on the route.

- A route that can answer what it has does, and says that it is not all: the inventory with `complete: false`, the
  sections that did not finish as they were, and the projects and the scene with what is known now.
- Any other stops waiting and answers 504 `timeout`: the health check, the looks of `/api/sdks/<name>/…` and
  `detect`, and what changes something, such as a key of the configuration, or the plugin that a task adds. The 504 of
  a change says that it may still happen: vfox goes on, and the [events](#events) tell.
- Starting an environment (`POST /api/environments/<id>/start`) has two minutes and fifteen seconds: connecting to
  an SSH host waits for the person to answer its question for two minutes by itself, and says why it failed after that.
- The undo of a plan (`POST /api/plan/undo`) has its two minutes also where the client is gone, as a phone in the
  background or a page that was reloaded is: given up with the request, it would take nothing back and say nothing.
- A task has no time limit: it runs for as long as it takes.

## Limits

What a request may keep of the server, so that a client that stalls or lies cannot hold it.

- **Bodies.** The body of a request is at most 1 MiB, but for the file of a plugin (`POST /api/plugins`), which may be
  33 MiB, and the import of a backup (`POST /api/backup`), which may be 2 MiB and 4 KiB (2101248 bytes): an export is
  1 MiB at most, and sent as a string it grows to twice that with its escapes. A larger one answers 413 `requestTooLarge`;
  a file of more than 1 MiB inside that limit is no export (400 `notExport`).
- **The time of a body.** A paired device has a minute to send the body of a request, and ten minutes for the file of a
  plugin; one that is later answers 408 `requestTooSlow`. A request that is not paired, or that is refused before its
  body is read, has a second: nothing that is not paired sends a body, so the server answers (`401`, `403`, `404`, …)
  without waiting for it, and over HTTP/1 closes the connection with the answer.
- **Headers and idle connections.** The headers of a request have ten seconds to arrive, the handshake of TLS
  included. A connection that has no request is closed after two minutes. The events, which have no body, are bounded by
  neither: they last as long as their session.

The gateway keeps the same times for its browsers: for the headers, the body and the idle connection. The size of a
body is the instance's to refuse, and it does so for a body that the gateway forwards to it.

## TLS

The remote server always speaks HTTPS, and `NewServer` refuses to listen beyond loopback
without a certificate. Without `webCertificate` and `webKey` in the settings, the
application generates a self-signed pair next to the settings the first time
that other devices are allowed (`mygo/pair/tlscert.go`) and the settings show its SHA-256
fingerprint. Clients — the browser and the phone app — must show that fingerprint for
comparison before trusting the certificate. Bringing your own certificate avoids the warning.
The session cookie is always `Secure`: loopback origins are trustworthy, so
browsers send it back over plain HTTP there, which only the end-to-end build serves, for the tools.

## The phone app

`mygo/phone` is a native client of this API, for Android. It has no page and no web view: its
screens are mygo's own, and it reads and changes the computer through the routes of this document.
It keeps one computer.

- **Pairing.** The person gives the phone the pairing link that the computer shows under
  *Settings → Other devices → Pair a phone → Show code*: by pasting it, by reading its QR code
  with the camera (*Photo*) or from a picture of it (*Picture*), or by opening the deep link
  `vfoxplus://pair?link=…`. A deep link only fills in the link and starts the check; the phone
  pairs when the person chooses *Trust and pair*. A link is `https://host[:port]/auth/connect/<token>`,
  and a bare `host[:port]/auth/connect/<token>` is read as https. A query, a fragment, user
  information or another path is refused before any request is made.
- **Fingerprint.** Before it trusts the computer, the phone looks at its certificate. No connection
  of the phone skips the verification of a certificate (`InsecureSkipVerify` is not used): the phone
  connects over TLS and verifies the certificate as any is verified, with the roots of the system. The
  certificate that the computer makes for itself fails that, and the error of a connection that is
  verified and fails has the certificate that was presented, which the phone shows by its SHA-256
  fingerprint in the form that the computer shows: 32 pairs of upper-case hexadecimal digits
  separated by colons. The person compares it with the fingerprint under *Other devices* on the
  computer. The dialog shows the address that the link names, `host[:port]`, beside it, which the
  fingerprint does not say, and says in red that the computer is another one where its host is not that
  of the computer that the phone is paired with. *Trust and pair* then calls `POST /auth/connect/<token>` over a connection whose only
  root is that certificate: it is verified as any certificate is, its dates and its use included, for
  a name that it has, since the computer names its own addresses in it and the phone may reach it by
  another. The phone saves the host, the address, the fingerprint and that certificate, which is
  public, in the record of the computer, and every later connection has the same only root. A
  certificate that is another one is refused, and the pairing page says that the computer's
  certificate changed. A certificate that the roots of the system vouch for (a computer behind a
  public name) is trusted as it is and is not pinned, so that its renewal needs no pairing. The
  gateway trusts a certificate the same way (see [the gateway](#the-gateway)).
- **Session.** A successful pairing answers `204 No Content` with the session cookie
  `vfox-plus-session`. On Android the phone keeps its value in the secret storage of mygo, encrypted
  with a key of the Android keystore that never leaves the phone: the system copies the private
  directory of an app in a backup of it and to a new phone, which mygo cannot have it leave out, and
  the copy holds nothing that signs in. Run on a computer, the app keeps it in a file of mode `0600`.
  Either way it is apart from the saved address and fingerprint, which hold no secret. It sends the cookie
  with every call and with the event stream, and it does not follow redirects, so the cookie goes
  only to the address of the computer. *Disconnect* (in *Settings → This phone*) forgets the
  computer and the session on the phone. It does not end the session on the computer, which lasts until it
  expires or the phone is revoked there (see [Devices](#devices)).
- **Renewing.** The phone renews its session with `POST /api/session/renew` (see [Devices](#devices)) when the app starts
  and every time it comes back to the foreground, before it opens the event stream, so that the stream opens once, with
  the new session; and every six hours while the app stays in the foreground, which opens the stream again, since the
  computer ends a stream when the session that opened it would have expired. It saves the new session as it saved the
  first, and goes on with it: it stays the same device of the computer, with a session that lasts 24 hours from the
  renewal, so a phone that is opened once a day does not have to pair again. A renewal waits for 10 seconds at most, so
  that a computer that does not answer does not hold the stream back. Going to the background does not end a renewal that
  is under way, as it ends the other calls: the computer replaced the session when it got the request, and accepts the old
  one for ten minutes only, so the phone reads the answer and saves the new session, without opening the stream or asking
  anything else in the background. When the app comes back, the phone renews that session, as it does whenever it comes
  back, and opens the stream with what it got. Only the end of the app ends a renewal half way. Nor does going to the
  background end an Undo that the person pressed: the phone reads what it has to read before it writes, writes, and reads
  what was not taken back, within five minutes. There is one renewal at a time: the one that the
  app's coming back asks for waits for one that is under way, such as that of the six hours, and is not made when that
  one renewed the session. A renewal that gets no usable answer (the connection breaks, the call is late, an error status)
  changes nothing: the phone goes on with the session that it has, which the computer accepts for ten minutes after the
  renewal that it handled, and asks again after half a minute, or when the app comes back from the background, and is
  answered with the session that the first request made. A `401` ends the pairing, as for any call (*This phone must pair
  again*). A computer that has no such route (`404`) is older than the phone: the phone does not ask it again, and the
  session ends within a day.
- **Name.** Every request of the phone says `User-Agent: vfox-plus-phone/<version> (<model>)`: the pairing link, the
  calls and the event stream alike. The version is the one that mygo packaged the app with (`mygo.json`), and the
  model is that of the phone as Android names it (`Build.MODEL`, such as `Pixel 9`, which needs no permission), left
  out, with its parentheses, where it is not known, as it is on a computer. The computer lists a paired device by the
  `User-Agent` of the request that paired it ([Devices](#devices)), so this is what has it list the phone as a phone,
  named by its model, and not as another device. The characters that would end the comment or the header (the
  parentheses, what cannot be printed) are left out of the model, and it is cut to 64 characters. The model is known
  once the app is ready, a moment after it starts: the requests of that moment say `vfox-plus-phone/dev`, the product
  alone, and the pairing, which the person starts, comes later. The check of the certificate (*Probe*) is a TLS
  handshake and no request, so it says nothing.
- **Events.** While the app is in the foreground, the phone keeps `GET /api/events` open with the
  session and reads its `event:` lines. Each kind marks what it names as out of date: `hello`
  (everything, and the phone is paired), `task` (the tasks), `inventory` of the chosen environment
  (the inventory, the doctor, and the versions, profiles, aliases and plugin information of the
  SDKs), `notices` of the chosen environment (its notices), `vfox` (the environments, and of the chosen one the inventory and the doctor),
  `environments` (the environments), `installer` (where [installing vfox](#installing-vfox) stands in that
  environment, and the settings of the chosen one), `settings` (the settings and the health of the chosen environment) and `web`
  (how other devices connect). The events carry no data
  but the environment: a resource is loaded again when the screen reads it next. The stream ends
  when the app goes to the background; when the app comes back, the phone connects again and loads
  everything anew. A broken stream is tried again after three seconds. An answer of `401` means that
  the computer no longer accepts the session, and the phone asks the person to pair again.
  A stream is also broken when it says nothing for 65 seconds, from the request on: the computer
  pings every 25 seconds, so two pings are missed and a third is not waited for, and the phone shows
  the computer as unreachable a minute or so after it went silent. What the callbacks take is not
  counted. A silent stream also has the connections that the phone keeps closed, as they may be dead
  ones. The phone also has the system probe a connection that is idle: after 15 seconds of silence,
  three times, 15 seconds apart. A call that waits on a computer that is gone, such as a
  long one for vfox, fails within a minute too, and not at the bound of 150 seconds.
- **Environments.** The phone shows one environment at a time, the computer itself when the app
  starts and after a new pairing. It makes the calls about vfox on the routes of the chosen
  environment, lists the tasks of every environment, and refuses a change where vfox is outdated
  before it asks the computer.
- **Calls.** The phone reads `GET /api/inventory`, `GET /api/doctor`, `GET /api/notices`, the `info`, `versions`,
  `profile` and `aliases` routes of an SDK, `GET /api/tasks` with `GET /api/tasks/<id>` and its
  `/log`, `GET /api/environments`, `GET` and `HEAD /api/vfox/installer` (see
  [Installing vfox](#installing-vfox)), and `GET /api/settings` and `GET /api/web`. It changes the
  computer with the other routes of this document: `POST /api/vfox/installer` installs vfox; `POST /api/notices` marks notices as read or as new again, and undoes it (see [Notices](#notices)); `POST /api/tasks` starts a task, such as an install, a use or an uninstall (see
  [Tasks](#tasks)); `POST /api/plugins` adds a plugin, from a source URL or from the file that the person chose with the picker of the system (a `.zip` or a `.lua` of at most 32 MiB, sent as the form that [Plugins](#plugins) describes, with its length declared); `PUT /api/sdks/<name>/search` and
  `PUT /api/sdks/<name>/variables` set an SDK's search and environment variables; `PUT` and
  `DELETE /api/config` set and reset a vfox key; `PUT /api/settings` sets the language of the
  application, and sends neither the vfox executable nor the variables, which the computer alone changes;
  `PUT /api/web` changes how other devices connect; `POST /api/web/pairing` makes a pairing link for another
  device, which the phone shows as text and as a QR code; and `POST /api/quit` quits the application
  on the computer, after the person confirms it. A call waits for its answer for at most 150 seconds,
  which is longer than the two minutes that the server waits for vfox (two minutes and fifteen seconds for an
  environment to start) before it answers `504`. The
  phone accepts an answer of up to 64 MiB, the size of the largest answer, a full task log.
- **Notices.** The phone shows a mark at once, as the row leaves the list or comes back to it, and sends the marks to the computer
  one at a time, in the order in which they were made, so that an undo never overtakes what it undoes. Each answer replaces what the
  phone showed, and a mark that fails is taken out of it and says why. While a mark waits, the phone does not ask for the list, as an
  answer to that would be older than the mark, and the events that come meanwhile have the list read once the marks are answered. The
  snack bar with Undo is shown once the computer has answered, as Undo marks the IDs that the computer changed. The page of the notices
  says its times again as the minutes pass, with a clock that stops while another page covers it.

## The gateway

`mygo/gateway` (the Docker image, see [the gateway](architecture.md#the-gateway)) serves the interface
of one instance to the browsers that are paired with it, over HTTPS on port 8080. It speaks this
protocol twice. To its browsers it is a server: the same one-time links (`/auth/connect/<token>`, five
minutes) and sessions (24 hours), with the cookie `vfox-plus-gateway-<id>`: `<id>` is 16 hexadecimal digits that the
gateway makes when it first starts and keeps in `gateway.json`, so that two gateways on one host, to which a browser sends
the same cookies whatever their ports, keep their browsers apart. To the remote server of an
instance it is a client, as the phone app is: a pairing link that a person pasted, the session cookie
`vfox-plus-session`, and the certificate trusted by the roots or by a fingerprint. It names itself in the
`User-Agent` of its requests, `vfox-plus-gateway`, so that the instance lists it as a gateway (see
[Devices](#devices)).

| Route | Answered by | Notes |
| --- | --- | --- |
| `GET /` | the gateway | The page that says how to pair, for a browser that is not paired; for one that is, the instance it is paired with (or none, or a session that ended), the forms below, and the browsers that are paired with the gateway, each with *Revoke*, or *Sign out* for the one that asks. Its body says which page it is (`data-page`, and `data-state` of the page of a paired browser: `unpaired`, `ended` or `paired`). |
| `GET /auth/connect/<token>` | the gateway | The page that asks whether to pair the browser that shows it (`data-page="connect"`), with the fingerprint of the certificate of the gateway and a button, a form that posts the link. It uses nothing up and sets no cookie, and neither does a `HEAD`: a link-preview bot or the scanner of a mail or of a messenger that fetches a shared link before the person leaves it good for the browser that it was made for. `403`, a page that says why and what to do, for a link that is not valid, was used or expired. |
| `POST /auth/connect/<token>` | the gateway | The button of that page: pairs the browser, `303` to `/app` when the gateway is paired with an instance, to `/` when it is not. A request of another site is refused as the forms of the gateway refuse one (`403`), and uses nothing up; a link that does not work answers the page of the `403` above. Any other method is `405` with `Allow: GET, HEAD, POST`. |
| `GET /api/token` | the gateway | A session of the gateway: `{"url": "https://<host of the request>/auth/connect/<token>"}`, a link for a second browser. A request of another site answers `403` `crossSite` and makes no link, as on the instance, and the answer is `Cache-Control: no-store`. |
| `POST /gateway/connect` | the gateway | A paired browser, from the page, with the form field `link`: a pairing link of an instance. `303` to `/app` when the gateway is paired with it; `200` with the fingerprint to compare when nobody vouches for its certificate and it is not the one that was trusted; `400` when it is not a pairing link (an address that is not a host name or an IP address, with a port from 1 to 65535 or none, is not one); `403` when the instance refused it; `502` when it cannot be reached. What went wrong is a banner of the page of the gateway, which keeps the link in its field. |
| `POST /gateway/trust` | the gateway | `link` and `fingerprint`, from the page that shows it: pairs with the certificate that has that fingerprint (`409` when the certificate at the address is not the one that was shown). |
| `POST /gateway/invite` | the gateway | A page with a link for another browser. |
| `GET /gateway/forget` | the gateway | The question before the gateway forgets its instance, a page that says what happens (`200`), and changes nothing. `401` for a browser that is not paired; `303` to `/` when the gateway is paired with none. |
| `POST /gateway/forget` | the gateway | The answer to the question: forgets the instance and the session at it; `303` to `/`. |
| `POST /gateway/revoke` | the gateway | `id`, from the list of the paired browsers of the page: ends the session of that browser, and of the browsers that were paired with a link that it made, with the links that they made. `303` to `/`; where the browser that asks ended its own session (*Sign out*), with its cookie taken away. An ID that no browser has ends nothing. |
| `POST /gateway/language` | the gateway | A page that is the answer to a form, shown again in the language that `?lang=` of the request says: `page` (`trust` or `invite`) with the fields that the page carries (`link`, and for `trust` `fingerprint`). It pairs with nothing and makes no link; any other page is `303` to `/`. |
| `GET /app` | the gateway | The single page of the interface, for a browser that is paired with the gateway while the gateway holds a session at an instance: `200`, `Cache-Control: no-store`, and no request to the instance (the page makes its calls to `/api/*`). No page may frame it (`Content-Security-Policy: frame-ancestors 'none'`: the cookie of the session, `SameSite=Lax`, keeps a frame of another site out, but not one of the same site, such as another port of the host), its type is not sniffed (`X-Content-Type-Options: nosniff`), and it sends no `Referer` (`Referrer-Policy: no-referrer`). A browser whose `Accept-Encoding` takes gzip (`gzip` or `x-gzip`, or `*`, with a weight above 0 and not under that of the page as it is, as RFC 9110 has it; a weight that cannot be read is 0) is sent the page compressed (`Content-Encoding: gzip`, with the length of the compressed page in `Content-Length`), which is a third of its size, held to 400 KB by a test, as the page is `no-store` and a phone fetches it over a mobile link at each visit. Any other is sent the page as it is. Both answers say `Vary: Accept-Encoding`. The compressed page is made once, by the first request that takes it. A browser that is not paired with the gateway is redirected to `/` (`302`). `GET` and `HEAD`; another method answers `405` with `Allow: GET, HEAD`. |
| `GET /manifest.webmanifest` | the gateway | The web app manifest of the page, to any browser, with no session. `GET` and `HEAD`; another method answers `405` with `Allow: GET, HEAD`. |
| `/api/session/renew` | the gateway | Refused to a paired browser, whatever the method: `403` `gatewayRenews`. The session at the instance is the gateway's, which renews it by itself (see below), and one that a browser renewed would be taken from the gateway. |
| `/api/*` | the instance | Forwarded with the session of the gateway. |

The forms of the gateway need a paired browser (`401`), the origin of the gateway (`403`) and at most 8 KiB
(`413`; a form that cannot be read is `400`, and one whose body is late `408`), and answer in HTML: a form that is refused is
a page, with the layout of the others, that says why and what to do. So are any other path (`404`) and a form asked for by a method
that it does not take (`405`, with `Allow`). The pages are in one language at a time, English or Simplified Chinese: that of `?lang=` in the
request (the person's choice, which the gateway keeps for a year in the cookie `vfox-plus-gateway-language`, a cookie that holds
nothing else and is made only for a choice, and which the web interface reads and writes as the language of its page), else of that cookie, else the first that `Accept-Language` asks for (every Chinese
tag is Simplified), else English. They say it in `lang` and `Content-Language` (`en`, `zh-CN`), are `Cache-Control: no-store` and vary by
`Accept-Language` and `Cookie`, and carry a Content-Security-Policy that allows no source (`default-src 'none'`), inline data for the icon, the
gateway's own forms, and the one style and the one script of the page by a nonce that is made for the answer (`style-src` and `script-src`
`'nonce-…'`; `unsafe-inline` is in neither). What the gateway refuses on a route of `/api/*` is [JSON with a code](#errors), as
the instance's refusals are: `401` `notPaired` for a browser that is not paired, `401` `gatewayNotPaired` for every route
when the gateway is paired with no instance or its session ended, `403` `crossSite` for a request of another site, `408`
`requestTooSlow` for a body that is late, and `502` `instanceUnreachable` or `instanceCertificate` when the instance
cannot be reached or does not have the certificate that was trusted; the page of the interface is still served then:
it shows what its calls get. What the instance answers is passed on as it is, its `401` too.
Everything of the browser that identifies it (its cookies, `Origin`, `Referer`, the `Forwarded` headers)
stays with the gateway, and the `Set-Cookie` of the instance does not reach the browser.

**Renewing.** The gateway renews its session at the instance when it starts and every six hours, with
`POST /api/session/renew` (see [Devices](#devices)): it stays the same device of the instance, with a session that lasts
24 hours from the renewal. An instance that has no such route (`404`) is older than the gateway, which says so: it
cannot renew its session, which then ends within a day, and that instance has to be updated. A renewal that gets no
answer (the connection breaks, the instance says nothing in 20 seconds, a tunnel answers with an error) leaves the
gateway with the session that it had, which the instance has replaced if it handled the request. The gateway keeps that
session, goes on with it, and renews again after five minutes: the instance accepts the session that it replaced for ten
minutes and answers the second renewal with the session that the first one made (see [Devices](#devices)), so the gateway
stays paired. An instance that is older ends the session before it at once, so that a request of a browser that was on
its way with that one is refused, and the gateway does not take that for the end of its session either: it sends the
request again with the new one. It keeps the body of a request for that, up to 1 MiB; a request with a larger body, the
file of a plugin or the import of a backup that large, answers `503` `sessionRenewed` and the client sends it again.

**Leaving a pairing.** What the gateway forwards ends with the pairing that it was forwarded for. When the gateway is
paired with another instance, forgets its instance, or learns that its session ended (the instance answers `401`, or a
renewal says so), the requests that are under way, the events among them, end, and the connections to the instance
close. A request that was under way answers `502` `instanceChanged` where the gateway has another instance now, and `401`
`gatewayNotPaired` where it has none. The instance also ends the events of a gateway that it revokes (see
[Devices](#devices)): the browser that reads them through the gateway sees them end, asks again, and is told that the
gateway is not paired. The web interface asks for its colours then (`GET /api/theme`), and the `401` leads it to the page of
the gateway ([the interface](ui-spec.md#common-states)).

**The session of a browser.** What the gateway forwards for a browser ends with the session of that browser too, as the
events of a device end at the instance (see [Events](#events)): once the browser is revoked or signs out, or its 24 hours
are over, the events that it reads end, and a request of it that is under way answers `401` `notPaired`, or breaks off
where its answer had begun. The instance may have done what it was asked by then. The 24 hours go by the wall clock,
which the gateway looks at every 25 seconds: a gateway whose computer slept past them ends what it forwards within 25
seconds of waking.

**Invited devices.** The browsers of the gateway are the gateway's, and the instance does not know them. A device that
pairs with a link that was made through the gateway (*Pair a phone* in the interface that it shows, which is `POST
/api/web/pairing`) is recorded as invited by the gateway, so that revoking the gateway at the instance revokes it too.

## Groups, backup and plan

- `GET /api/groups`, `POST /api/groups {name}`, `PUT /api/groups {name,newName}`, `DELETE /api/groups?name=`: the groups of the environment. `PUT /api/groups/members {name,path}` puts a project in a group (it leaves its former group), `DELETE /api/groups/members?path=` takes it out. `POST /api/groups/use {name,sdk,version}` answers 201 with `{id,tasks,skipped,before,unwritable?,unlink?,remembered?}`: `id` names the change for its undo, one `vfox use --project` task per project that can take it, the projects that were left out with the reason, and what to undo with. `before` has the version that each project of the tasks asked for before, by its path (in a project without a project file of vfox, what its `.tool-versions` asked for), and an empty one for a project that asked for nothing, which an unuse undoes; a project that is not in it has no known version, or one that cannot be written back, so that an undo leaves it as it is, for what would be put there is a guess that takes away a version that may be the person's. `unwritable` has, by path, the projects of the tasks whose version before was read and cannot be written back as it was, such as one whose project file or `.tool-versions` asked for a version that a use would not write back ([projects](vfox-cli-contract.md#projects)), so that an undo says that of them (`undoUnwritable`) and not that they were not read (`undoUnknown`). `unlink` has, by path, the projects that asked for the version without a symlink (`--unlink`), which putting them back keeps. `remembered` is the version that the group held for the plugin, left out where it held none. `PUT /api/groups/versions {name,versions}` replaces the versions that the group holds, by the name of the plugin (a plugin with an empty version is taken out), which is what puts `remembered` back; a plugin or a version that vfox does not take refuses it (`invalidPluginName`, `invalidVersion`), so do more than a hundred plugins (`invalidRequest`), and another group is 404 `noSuchGroup`; nothing is changed then. The versions of a group are those that vfox takes, a hundred at most. The undo of a use, which the desktop and the web interface make alike, puts a project back only while its file still asks for the version that vfox wrote there for the use (the `wrote` of its task, and the version of the request where the task has none): one that was changed since, or whose file cannot be read, is left as it is and named (`undoChangedProjects`, after the projects whose earlier version was not read, `undoUnknown`, and those whose earlier version cannot be written back, `undoUnwritable`), and the group gets its old version back only while it still holds the one that the use set. It is made of requests about the environment of the change, `/api/environments/<id>/…` for another than the computer, whatever the page shows by then. `POST /api/groups/use/undo {id}` takes the change back on the computer, whole, and goes on where the client is gone: it answers 201 with `{tasks,left}`, the tasks that put the projects back and `left`, the projects that it left as they are, each with its `path` and a `reason` (`unknown`, `unwritable` or `changed`, or `refused` with the `message` of the computer). A change is taken back once, so a second undo is 409 `groupUseUndone`, and a change that the computer does not keep (only the last twenty are kept) is 404 `noSuchGroupUse`. The web interface takes the change back this way where the computer has the route, and puts the projects back one by one where it answers 404.
- `GET /api/update` answers `{current,version,newer,page?,notes,truncated?}`: the newest release of the application and what it says of itself. `notes` are the lines that the desktop shows (the comments of HTML and the blank lines in excess are gone, cut at 4000 characters, `truncated` says so; a first line that is longer is itself cut, at a character, so that a release written as one line has its first characters and not none): text of someone else, which a client shows as text and never as markup; `page` is there only where it is an https address. The computer keeps the answer for ten minutes, and a look that failed for one minute; `?refresh=1` asks GitHub again, once a minute at most (it is answered from what is kept otherwise), and the requests that come while GitHub is asked wait for that one look, which goes on when one of them gives up. The end-to-end build keeps none of this where `VFOX_PLUS_E2E_UPDATE_API` names the address that stands in for GitHub (`CheckReleaseEveryTime`): every request asks that address again (a look that is under way is still shared), so that a scenario that changes what it serves is answered with what it serves; no other build does. Where GitHub cannot be reached it answers 200 with an empty `version` (and no notes), not an error: offline is a normal state, and a failed request would show in the console of the browser.
- `POST /api/groups {name,projects,versions,index}` with any of the last three puts back a group that was forgotten, as it was: the listed projects (those that are not listed are left out, and so are those that another group has now) in their order, the versions that it held, and its place (`index`) among the groups, counted from 0, the first; a place beyond the end is the end. A group that held no project and no version has nothing but its place to say that it is put back, so a request that has `index`, 0 included, puts a group back, and a client that puts one back always sends it, also for the first place (the web interface does). A request that has none of the three makes an empty group, last (`index: null` is no `index`); one that lists projects or versions and has no `index` puts the group back first. 409 `groupNameTaken` where another group has the name.
- `GET /api/backup` answers the export of the settings, which holds no variable that carries a credential: one whose name contains `TOKEN`, `SECRET`, `PASSWORD`, `PASSWD`, `CREDENTIAL`, `PRIVATE`, `COOKIE`, `SESSION`, `AUTH`, `API_KEY` or `ACCESS_KEY` (the underscore is optional), or has `KEY`, `PAT`, `PASS`, `PASSPHRASE` or `PWD` as a word of it, between underscores (`PATH` is none; `PWD` itself with a path as its value is the working directory of the shell and is kept), or whose value names a user in an address (`http://user:secret@proxy`). `POST /api/backup {bundle,apply}` answers `{differences, applied}`: the differences, and whether the settings were changed, which `apply` asks for when it is true (`applied` is false where they were as the file says already: nothing was changed, and there is nothing to undo). A device changes by it what a device may change by the routes of the settings, of the web interface and of the groups (the preferences, the searches, the ignored findings, the groups, and the update mirror where it is one that the settings accept), and nothing that only the computer changes: the editor, the variables of vfox and the projects stay as they are (`settings.ImportFromDevice`), and a group takes as members the projects that are listed and no others. The differences are those of that result, so that none is one that applying it would not make. A value that the setting cannot have is as if the file did not name it, and a file with more than 5000 projects, 5000 ignored findings, 1000 variables, 1000 searches, 200 groups, or 5000 projects in a group is no export (400 `notExport`). The versions that a group holds in the file are held to what the commands take (a plugin name and a version that vfox accepts, `core.IsValidPluginName` and `core.IsValidVersion`) and to a hundred at most: the versions of the file win for a plugin that the group has too, are added for another while the group holds fewer than a hundred, and none that the group holds is taken away. The choice of a search is kept where its plugin is a valid name and the choice a valid argument of the command (`core.IsValidSearchArgument`: not empty, no leading `-`, no white space); that it is one of the choices that the plugin lists is not checked on import, which knows no profile, and `PUT /api/sdks/<name>/search` still refuses it (`unknownSearch`). The import is made on the settings as they are when it is applied, as one change, and so is its undo: what another device changes meanwhile is neither written over nor taken back. `POST /api/backup/undo` takes the last import back while the settings are unchanged since, and also where the import could not be saved (500 `settingsNotSaved`, which the settings are used all the same after); once, whatever comes of the save; where no import was applied, or the settings changed since it, it answers 409 `nothingToUndo`. Refusal codes: `notExport`, `nothingToUndo`.
- Refusal codes: `groupNameEmpty`, `groupNameLong`, `groupNameTaken`, `noSuchGroup`, `noSuchGroupUse`, `groupUseUndone`.
- **Plan** (see [the plan](ui-spec.md#groups-plan-backup-and-the-smaller-tools)). The computer works the plan out from what it knows (`state.ComputePlan`), as the desktop does, so every client says the same. All four are `POST`, of the session and of the same origin, and each environment has them under its own route.
  - `POST /api/plan {entries}` answers `{plugins,versions,uses,env,conflicts,problems,commands}`, lists that are always there: what applying the entries would do, in the order that it does it, and the commands that it queues (`commands[].line`). It runs nothing. It waits for what it is made of: vfox says what is installed and what the projects that the entries use a version in ask for, and a plan is never made of what was not read (a project that vfox could not be asked about is a problem of the entry that uses a version in it, and not a project that asks for nothing); the registry, the SDKs of the system and the other projects are waited for a few seconds and left out where they have no answer. It answers 502 where vfox cannot say what is installed, and 504 where it does not answer in time. An entry is `{sdk, source?, version?, scope?, project?}`: `source` is a plugin URL (a file of the computer is refused with `pluginSourceRefused`), `scope` is `global` or `project`, and `project` is a listed folder (`noSuchProject` for another). A plan takes one to a hundred entries; an entry that vfox does not take, or a plugin that no registry lists, is in `problems` and does not fail the plan.
  - `POST /api/plan/apply {entries}` works the plan out again from what the computer knows now, and answers 201 with `{id, plan, tasks}`: one task for each command, in their order, which are one run. The computer keeps the last twenty runs. Where the plan has nothing to do, it answers 409 `planEmpty`; an environment whose vfox is outdated refuses it as the other changes.
  - `POST /api/plan/cancel {id}` cancels the tasks of the run that have not ended, and answers 201 with its tasks. `POST /api/plan/undo {id}` queues what takes back what its tasks that succeeded did, the last first: the version that was in effect before, put back with the `--unlink` that it had; an uninstall of the one version that an installation added, which the computer tells from the installed SDKs that it reads just before the installation starts and just after it succeeded (so that `latest` and `22` take away what they became, and an installation that found its version there takes away nothing); a removal of a plugin that the plan added. It answers 201 with `{tasks, undone?, skipped?}`: the tasks that take back, the ids of the tasks of the run that this undo dealt with (`undone`), and the tasks that succeeded and are not taken back, with why (`skipped`: `{task, line, reason, message?}`, where `reason` is `unknown` for what was there before was not read, `unwritable` for what a use replaced that was read and cannot be written back as it was, unless the use wrote that very version, `ambiguous` for an installation that did not add exactly one version, `invalid` for a name that vfox does not take, `changed` for a use whose effect is not there any more, `unread` for a use whose effect could not be read, and `inUse` for an installation, or the addition of a plugin, of what a use that is not taken back may still point at; a client says the `message` of a reason that it does not know. Before it puts a use back, the computer reads again what the use set, the version in effect globally or the one that the project file asks for. It puts back what was there before only where that is still what the use set, and does nothing where it is already what putting it back would set. Anything else is left as it is: what was set since by another use, a person or a device (`changed`), and a value that cannot be read (`unread`). Where a use or an unuse of the same plugin there is queued or running, what the last of them is to write stands for what is there: the use is put back behind it where that is what the run set, and left as `changed` where it is something else. The uses of a run that set the same thing are taken back together, by one command, once none of them is queued or running. A version that a use which is not taken back may still point at is not uninstalled, and a plugin that holds it is not removed (`inUse`): where the use is `unknown`, `unwritable` or `unread`, or `changed` and what is there is that version, also in part (`24` of `24.11.1`). While such a use is queued or running, neither is taken away, and both are left for the undo that takes the use back. A wrong guess takes away what the person had, so none is made). Every uninstall, and every removal of a plugin, that an undo queues checks again when its turn comes: a plugin is not removed while any version of it is installed (`vfox remove` would take those that were installed since too), a version is not uninstalled while it is the global one, and neither is taken away while a use of the run still points at it, as where the task that puts the use back failed or was cancelled. Where that is so, or cannot be read, the task fails without running any command (`not run: it is still in use`, `not run: it could not be checked`), and a retry of it checks again; the same command asked for outright while it waits runs without that check. A task is dealt with once, whenever it ended: an undo that comes after a task that was still running takes that one back, and `tasks` is `[]` where none has succeeded yet. Where an undo has dealt with at least one task of the run and no task is left that succeeded and was not dealt with, 409 `planUndone`; a run in which no task succeeded has nothing to take back, and every undo of it answers 201 with `tasks: []`. The clients offer the undo once the tasks of the run have ended: one that comes sooner takes back what has ended and nothing that is still to run stands on, and leaves the rest for the next one. Where the plugin of a use is gone there is nothing to put back, and where vfox switched to another version as the one that the use set was uninstalled, the use is left as `changed`. A run that the computer does not keep is 404 `noSuchPlanRun`.
  - Refusal codes: `planEmpty`, `noSuchPlanRun`, `planUndone`.
