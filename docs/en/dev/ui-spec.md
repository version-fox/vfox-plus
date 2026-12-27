# User interface specification

> [简体中文](../../zh-CN/dev/ui-spec.md)

This document describes what vfox-plus shows and does.
Visual details — colours, shapes, type and motion — are in
[the design system](design-system.md); texts are in
[`shared/i18n`](../../../shared/i18n) and referred to here by their keys, such as
`navOverview`. Icons are referred to by their names in
[`shared/icons.json`](../../../shared/icons.json), such as `toolchain`.

## Window and navigation

The application has four top-level destinations:

| Destination | Label key      | Icon        | Purpose                                                                          |
| ----------- | -------------- | ----------- | -------------------------------------------------------------------------------- |
| Overview    | `navOverview`  | `overview`  | What runs, what needs attention and what is in use.                              |
| Projects    | `navProjects`  | `projects`  | The folders whose `.vfox.toml` names versions, and what they miss.               |
| Toolchain   | `navToolchain` | `toolchain` | The installed plugins and their versions, and the plugin registry.               |
| Settings    | `navSettings`  | `settings`  | Appearance, language, other devices, vfox executable, vfox configuration, about. |

The [tasks](#tasks) have no destination: the [task dock](#task-dock) and the overview open
their list.

The layout follows the Material 3 window size classes of the window width:

- **Compact** (< 600 dp): a navigation bar at the bottom.
- **Medium and wider** (≥ 600 dp): the navigation rail at the start. Its menu
  button toggles between the collapsed rail (labels below icons) and the
  expanded rail (labels next to icons); the choice is remembered
  (`railExpanded`; the web interface keeps it in the browser). The menu button, the
  switcher of [environments](#environments) and the destinations are centred in the
  collapsed rail, and their icons are in a line in the expanded one. In a window too
  short for the whole rail, such as that of a phone in landscape, the web interface
  leaves out the logo and draws the rest closer, below 400 dp without the name under
  the switcher either, and the rail scrolls where even that is not enough. The web interface opens and
  closes the rail on springs, with the labels sliding out, and moves the pill of the selected destination
  from the old destination to the new, stretching it on the way, in the rail and in the bar alike
  ([the motion of the frame](design-system.md#the-motion-of-the-frame)).

Pages sit on rounded panes, 16 dp from the window edges. Switching destinations
fades through where the interface draws transitions (the web interface), and switches
at once on the desktop and in the phone app (see [the design system](design-system.md#motion)).
In the web interface the elements of the page that comes enter one after the other, along the
axis of the change, and the page itself only fades.
The selected destination's icon is filled;
the others are outlined.

The minimum window size is 360 × 480 dp. The default size is 1280 × 820 dp. Both are the size of what the
window shows, under its title bar.

## Keyboard

**Keys.** `Ctrl+K` (`⌘K` on macOS) opens and closes the command palette, which the navigation also has a button for
(the rail, and the top of a narrow window). `Ctrl+1` to `Ctrl+5` open the overview, the projects, the toolchain, the
settings and the tasks, and `Ctrl+,` the settings; the tooltips of the navigation name them. `/` and `Ctrl+F` focus the
search of the page; on a page without one `/` opens the palette. `Escape` goes where the back button leads: the tasks and
the notices back to the page that they were opened from, a page below another up to it; where a list and its details are
side by side, only back to another page that opened them. While a dialog, a sheet or a menu is open, the keys are its own.
The web interface leaves `F5`, `Ctrl+R` and, on a page without a search, `Ctrl+F` to the browser; on a page that has one
(the toolchain, the versions to download, the registry) while its field is not there, `Ctrl+F` opens the palette.

**Command palette** (`paletteTitle`): a field (`paletteHint`) over grouped results, `paletteKeys` at its foot, ↑↓ to
choose, ↵ to run, `Escape` to close; it enters with the emphasized motion (in the web interface it grows from the
search button that opened it and goes back into it, and the words that were typed
are marked in them; on all three interfaces its results enter one after the other as it opens and as they change, and a row that stays is
not made anew). Nothing typed, it lists the commands, the
installed SDKs (`sdksCurrent` / `sdksNoCurrent` under each) and the projects. What is typed is matched word by word
against each entry's title and other words (the English names of the commands, the short names `node`, `go`, `py`, `jdk`,
`js`), best at the start of a word; installed versions that are not in use and plugins of the registry that are not added
show once something is typed (at most 8 SDK entries, 6 projects, 6 plugins). Words that ask for something list it first,
without a heading: `node 24` or `use go` the installed versions to use globally (those whose numbers start with it, and
else those that hold it), `install java 21` the versions to download, searching `21`, and *install by name*, `open api`
the project, `add plugin zig` the plugin to add (verbs also in Chinese; "go" before a version is golang). `open` takes a
page by its name as well, in the language of the window or in English (`open settings`, `打开任务`), which goes first
where it is named in full. A version that is not installed is offered for download, first
where the installed ones only hold its numbers (`18` in `20.18.1`); one that is in use already is not, and its plugin
opens instead.
Commands: go to each page, `doctorCheck`, `actionRefresh`, `pluginsUpdateAll`, `tasksClearFinished`, `navAddPlugin`, add
from source, `systemTitle`, `storageMigrateTitle`, `projectsAdd`, `noticesMarkAllRead` and the switch of environments —
each only where it can run. Where vfox is read only, nothing that changes it is offered; what is named opens instead.

In the desktop application the entry that is highlighted stays the one that `↵` runs while entries come and go around
it, as when a task ends; where it goes, the one that takes its place is highlighted. A press beside the entries, on the
title of a group or on the line of the keys leaves the keyboard in the field, and the palette closes as the page that it
is over is left or another environment is shown. While an input method composes, `↵` and `Escape` are the input
method's. `navAddPlugin` opens the plugin registry with the keyboard on its search; `projectsAdd` and
`pluginsAddCustom` go to their page and open their dialog there, which gives the keyboard back to that page's own button
as it closes. `projectsAdd` is offered only where vfox works, as the projects have no page without it.

## Common states

Every view that loads data has four states:

- **Loading**: the loading indicator, centred, with a short text when the wait
  can be long (`availableLoading`).
- **Error**: the error icon on a soft-burst shape, a title saying what failed
  (`sdksLoadError`, …), vfox's error message and a retry button
  (`actionRetry`).
- **Empty**: an icon on an expressive shape, a title, an explanation and the
  action that resolves it (for example `sdksEmptyTitle` with `navAddPlugin`).
- **Content**. While reloading, the previous content stays visible.

Long-running operations never block the interface: they become [tasks](#tasks).

A snack bar that has a button or stays is not pushed out by newer ones, nor, on the desktop and in the phone app, is one
that has to be seen, such as why an Undo did nothing or that a change was not saved. Of more than three, the oldest of those
that go by themselves, with a button or kept to be seen, goes first, and the oldest of those that stay until they are dismissed
only where all the others do, so that the newest always shows. What can
be taken back is done at once, with a snack bar that has `actionUndo` (see [confirmations](#confirmations-and-dialogs)).
A refresh button shows a loading indicator while what it reads is being read. In the web interface, what is closed
(dialog, bottom sheet, menu, palette, snack bar) leaves on the fast springs — a bottom sheet slides down on a phone —
and the rows of the lists of versions, projects, tools and tasks fold away and grow in on the default spatial spring,
as notices do; with reduced motion everything is in place. After the row that had the focus goes (a version is
uninstalled, a project removed), the focus goes to the row beside it.

While the web interface does not receive the events of the application, a chip at
the top says that it reconnects (`reconnecting`); it goes away when they arrive
again. The chip is the only sign of the connection: while it is there, what the
pages show may be old.

The events cannot say why they ended, since the browser's stream reads no status, and a
session that ends from outside (a paired device that is revoked at the application, the
application started again, a gateway that is paired with another application or forgets its
own) looks like a connection that broke. So the page asks for something small when the stream
ends, through the same calls as any other. An answer `401` leads to the page that pairs the
browser again, the page of the gateway, and the page neither shows the chip nor tries again;
any other answer, or none, is a connection that broke, and the page opens the stream again
every three seconds. While the page revokes a paired device it asks nothing and opens no stream:
the computer ends what it revokes before it answers, and the answer says whether the connection of
the page ended with it.

## Environments

vfox runs on the computer and in its [environments](environments.md). The pages show one of them,
the computer at first; Overview, Projects, Toolchain and Settings are of that one, and the tasks of
all. The
interfaces offer the choice of another one on a computer with more than one environment, and while
they show another one than the computer:

- On a window with a navigation rail, the desktop and the web interface have a **switcher** under
  the menu button of the rail: the icon of the kind (`envLocal`, `envWsl`, `envContainer`, `envSsh`)
  with a mark of its health, the name (*This computer* for the computer, `environmentLocal`) and a few
  words on its state: the version of a vfox that works, `environmentShortOutdated`,
  `environmentShortNoVfox`, `environmentShortBroken`, `environmentStopped`, `environmentStarting` or
  `environmentChecking`, and of an [SSH host](#ssh-hosts) `environmentNotConnected`,
  `environmentConnecting` or why it cannot be reached. Its tooltip is `environmentSwitch`.
- On a narrow window and in the phone app, a **strip** above the pages names the environment, with
  its state, or what it is where vfox works or is only read (`environmentKindWsl`,
  `environmentKindContainer` or `environmentKindSsh`, with the image, the distribution or the
  destination), and a button that switches.
- Both open the **dialog** of the environments (`environmentTitle`): a list of them with their kind,
  name, what they are and their state with its mark, a check mark on the one that is shown, and
  `environmentStart` on each that does not run, or `environmentConnect` (`envConnect`) on an SSH host
  that is not connected; choosing one shows its pages. It says while the computer looks for them
  (`environmentDiscovering`) and has *Refresh*, and on the desktop `sshAdd`. The desktop and the web
  interface look again as they open it. The web interface remembers the choice in the browser, turns the tile
  of the switcher in as the one of the environment that was chosen, and slides the pages in along the line of the
  switcher: forward to an environment that comes later in it, back to one that comes earlier.
- Where the environment that the web interface or the phone app shows is listed no longer once the
  computer has looked, such as a container or an SSH host that was removed, they show the computer
  instead, and a snack bar says so (`envGone`). What was open over the pages closes. The desktop keeps
  it, with its tasks, but shows the computer once the person removes the SSH host that it shows.

An environment other than the computer whose vfox cannot run shows a status in place of its
Overview, Projects and Toolchain; Settings and the list of the tasks stay reachable:

- stopped: `environmentStoppedTitle` / `environmentStoppedBody` with `environmentStart`. Nothing
  starts an environment but this button and the one in the dialog, nor connects to an
  [SSH host](#ssh-hosts) but its *Connect* buttons;
- no vfox: `environmentNoVfoxTitle` / `environmentNoVfoxBody`, `installVfox` (the
  [installer](#installing-vfox)), to try again and, on the desktop, to the settings;
- a vfox that does not work, or an environment that cannot be reached: `environmentBrokenTitle`, the
  reason, `installVfox` where it was reached, to try again and, on the desktop, to the settings;
- while vfox is checked: the loading indicator with `environmentChecking`.

A vfox older than 1.1.1, on the computer too, is **read only**: the pages show what it lists, a
banner above them says so (`environmentReadOnlyTitle`, `environmentReadOnly`) with
`installVfoxUpdate` (the [installer](#installing-vfox)) and `environmentUpgrade`, which opens the
installation guide, and a change says why it is refused instead of becoming a task. Its overview has no health findings.

In another environment than the computer, a field that takes a directory takes a path inside it
(`environmentPathInside`). The desktop's browse button is there when the environment sees the files of
the computer (the drives that a distribution mounts, the mounts of a container), translates the
chosen path, and says `environmentPathHidden` when the environment does not see it.

### SSH hosts

The desktop application adds, edits and removes the [SSH hosts](environments.md#ssh-hosts); the web
interface and the phone app list them and connect to them.

- The settings of the desktop have a section **SSH hosts** (`sshTitle`) under **Other devices**: a
  segmented list of the hosts, each with an avatar of the initials of its name, its name, its
  destination with its port, and a menu (`sshMore`) with `sshEdit` and `sshRemove`, followed by
  `sshAdd`, which says what a host may be (`sshAddHelp`) while there is none.
- The dialog that adds a host (`sshAdd`) or edits one (`sshEditTitle`) takes the destination
  (`sshDestination`, hint `user@host`), under it chips of the names of `~/.ssh/config`
  (`sshDestinationSuggestions`) that hold what is typed, at most 8; the name (`sshName`, the host of
  the destination while empty); the port (`sshPort`, 22 by default); and the identity file
  (`sshIdentityFile`), with a browse button. A field says what is wrong with it
  (`sshDestinationInvalid`, `sshNameInvalid`, `sshPortInvalid`, `sshIdentityInvalid`). After one is
  added, a snack bar says so (`sshAdded`), with an action that shows it and connects to it.
- Removing a host asks first (`sshRemoveTitle`, `sshRemoveBody`).
- When OpenSSH requests a password, key passphrase or keyboard-interactive answer, the desktop shows
  a masked native dialog (`sshAuthTitle`, `sshAuthResponse`, `sshAuthContinue`) with the prompt and
  a note that the answer is not saved (`sshAuthNotStored`). A question of yes or no, such as whether
  to add a key to the agent, shows the question with `sshAuthNo` and `sshAuthYes`; a notice, such as
  to touch a security key, shows it with a note that the dialog closes once ssh goes on
  (`sshAuthWaiting`) and *Cancel*. These dialogs also appear when the connection was started by the
  web interface or phone app; they open the window if lightweight mode had closed it, closing the
  window cancels them, and the answer stays on the computer.
- In place of the pages about vfox, a host that is not connected shows `environmentNotConnectedTitle`
  / `environmentNotConnectedBody` with `environmentConnect`, and while the web interface or the phone
  app connects it, `sshConnectingBody`, which says that a password or a code is entered on the
  computer; one that cannot be connected to, or
  reached once connected, shows `sshFailureTitle` and what to do (`sshFailureAuthentication`,
  `sshFailureUnknownHostKey`, `sshFailureChangedHostKey`, `sshFailureUnreachable`,
  `sshFailureUnsupported`, `sshFailureNoClient` or `sshFailureFailed`), the command that connects to
  it in a terminal, with a copy button, where it helps (not for a host that is unreachable or
  unsupported, or without ssh), `sshDetails`, which shows what ssh said, and `environmentConnect`, or
  a button to try again while it is connected. On the desktop both have `sshEdit`. The web interface
  and the phone app say the same in their words, with the keys and the terminal of the computer.
- A connection that fails where no such page says why, such as of another host than the one shown or
  from the settings, is told in a snack bar (`environmentConnectFailed`, with the failure in a few
  words, `sshShort…`).

## vfox unavailable

While vfox is being located, every page except Settings shows the loading
indicator with `vfoxCheckingTitle`. If no executable is found it shows
`vfoxMissingTitle` (the web interface adds `vfoxMissingBody`) with four actions: `installVfox` (the
[installer](#installing-vfox)), choose the executable (`vfoxLocate`), retry and open
the installation guide (<https://vfox.dev/guides/quick-start.html>). If the executable
does not report a version it shows `vfoxBrokenTitle` / `vfoxBrokenBody` with the same
actions. Settings stay reachable in every case. This is the computer's vfox; the others
say [their own state](#environments), and an older vfox than 1.1.1 is read only.

Read only, what would change vfox is left out or disabled: the menus keep what only reads (the paths of a version),
*Add version* becomes `sdkBrowseVersions`, the switches and menus of the configuration are disabled, and the aliases of a
plugin show only where the computer listed them (it refuses to list those of a vfox that is too old).

The web interface, which cannot choose a file of the computer and does not change the path of vfox
(the computer refuses it, `changeOnComputer`), shows this in place of its pages but Settings and the
list of the tasks, with three of the actions, `installVfox`, retry and the guide: `vfoxMissingBody`
says to install vfox or to set where it is in the settings of vfox+ on the computer, and a broken
vfox shows `vfoxBrokenTitle`, the error and `vfoxPathOnComputer`. Its retry has
the computer [look for the environments again](remote-protocol.md#environments), which checks
vfox again. For a computer with an older vfox+, which installs no vfox, its pages stay as they
are, and the refresh button of the overview has the computer check vfox again.

The phone app shows the computer's page in place of the overview, the projects and the
toolchain (the tasks stay), with `installVfox`, `retry`, which has the computer look for the
environments again, and the installation guide. Its words, `phoneVfoxMissingBody`, and those of
another environment without vfox, `phoneEnvironmentNoVfoxBody`, say that the path of vfox is set
in the settings of vfox+ on the computer, which the phone does not change. It asks for the health and for what a plugin
finds only of a vfox that is ready, and for aliases only of one that runs; where vfox does
not run, `doctorCheck` and the refresh button of the overview ask for its health once, which
has the computer check it again.

### Installing vfox

`installVfox`, or `installVfoxUpdate` where vfox is too old, opens a dialog
(`installVfoxTitle` / `installVfoxUpdateTitle`) about
[installing the latest release](vfox-cli-contract.md#installing-vfox):

- `installVfoxLooking` with a loading indicator while the release is looked for;
- then what is installed where (`installVfoxPlan`, with `installVfoxReplaces` and
  `installVfoxInsteadOf` where they apply), and under `installVfoxOrTerminal` the other
  [ways to install vfox](vfox-cli-contract.md#installing-vfox) (on the desktop, these, the version field and
  `installVfoxRelease` are folded under `installVfoxDetails`, which opens them with a turning chevron; before it are the
  plan and the button that carries it out), each with its name (`installVfoxScript` for
  the install script of vfox, the name of the package manager otherwise, `installVfoxUnsigned` for a repository
  that signs nothing), what to know of it (the script: `installVfoxNoteScript`, and `installVfoxNoteMirror` where
  the update mirror serves it, or, on a line of its own under it, `installVfoxNoteMirrorLeftOut` where the script leaves
  out an update mirror that is not an `https://` address) and a copy button: first `installVfoxNoAdministrator` and the
  ways that need no administrator, then a text button with a chevron, `installVfoxMore`, that opens the ways that need one, folded
  at first and absent where there are none; `installVfoxRelease`, and the actions `actionCancel` and
  `installVfoxConfirm`. Each way has an icon before its name (`terminal` for the install script, `otherDevices` for the one for
  every user, `install` for a package manager), and `installVfoxAdvanced`, a text button with a chevron above the ways, opens, with the
  motion of the other folded parts, a field `installVfoxVersion` (icon `versions`, hint `installVfoxVersionHint`) in which a
  person types the version to install; the latest is installed with it empty, and `installVfoxVersionInvalid` says that what was
  typed cannot be one. The phone app and the web interface have the same part;
- `installVfoxDownloading` with the wavy progress and the percentage, then `installVfoxWriting`
  with an indeterminate one; `actionClose` leaves it running;
- at the end `installVfoxDone` and, on the computer, `installVfoxActivate` and
  `installVfoxTerminals`, which opens the overview's [terminals](#terminals);
- a failure in the colour of errors, with the commands and `actionRetry`.

The web interface offers the installer once the computer says that it installs vfox
(`HEAD /api/vfox/installer`, which an older vfox+ answers with 404), for another environment than
the computer where it runs and was reached. Its `installVfoxActivate` names the terminals of the
computer, where it is not run, and it has no `installVfoxInsteadOf`, as it is told of no chosen
executable. Its dialog, a sheet at the bottom of a narrow window, keeps its actions in view while
the commands scroll. A computer with an older vfox+ names no way and none that needs an administrator, so the web
interface lists what it sends under `installVfoxOrTerminal` alone, without `installVfoxNoAdministrator`.

The phone app offers the installer as the web interface does, where vfox is missing, or broken
on the computer or in an environment that was reached, with `installVfoxUpdate` under the strip
of an outdated vfox. Its dialog reads the installer anew each time it opens, has the computer
look again, once, after a failure without a plan or after an install that vfox did not outlive,
and leaves an install running when closed. It shows `installVfoxInsteadOf` from the computer's
settings, opens `installVfoxRelease` in the phone's browser, names the computer's terminals in
`installVfoxActivate`, and `installVfoxTerminals` shows the overview scrolled to them.

## Overview

The groups of the page are its sections, and each has a [section title](design-system.md#typography), larger
than the title of a group, which leads the eye down the page.

- Header: `navOverview`, `homeSubtitle` (`vfox <version>`) with the executable path, and
  a refresh button that lists the plugins and asks about the projects again.
- `overviewActivity`, while a task that has a picture is queued or runs, or has ended since the
  application started (until the finished tasks are cleared): the
  [picture](design-system.md#the-pictures-of-the-functions) of the work of every environment,
  which is that of the kind of task that it shows and which nobody chooses (the header has
  `tasksAll` and no choice of an animation),
  which opens the [list of the tasks](#tasks), with the stages of the installation that it
  shows as a row of chips under it (resolve, download with its percentage, verify, unpack
  and installed, with those that are over, the current one and the one that failed or was
  cancelled marked; a task of another kind has no stages and no chips), and, as rows of the [list of the tasks](#tasks) and in its order, the
  tasks that run and the first two that wait, then `tasksMoreQueued` for the others that
  wait (its number rolls as it changes), which opens the list (a single one more is listed instead), with `tasksAll` at the
  header. Where no task has a picture there is none, and the rows of the tasks stand alone.
- `overviewAttention`, in which what is wrong is told from the rest at a glance
  ([how bad](design-system.md#colour)): the row of an error is in the error colours and the avatar has the
  badge of its severity (the error circle, the warning triangle, the information icon), and the titles of
  what is wrong or to be looked at are emphasized. It lists the [notices](#notices) that are new and no other (those that
  were marked as read, and those that are resolved, are on the page of the notices): the five worst, the errors first, then
  the warnings, then the notices, and inside a severity the projects, then the SDKs of the system, then the findings in the
  order of vfox, which is by plugin and version. The first action of the section is the filled button of the page, and the
  others are tonal:
  - an item for each [project](#projects) that misses versions, in the error colours with the
    error badge on its tile: `overviewMissing`, the
    missing versions (`golang 1.27.0, nodejs 22`; of more than four, the first three and how
    many more, `+17`) and, when installing puts some of them right, `overviewInstall`, which is the
    filled button of the section for the first of them.
    Tapping it opens the project;
  - when a global version is not installed (`InstalledSdk.Missing`): `noticeMissingTitle` / `noticeMissingBody`, with
    Install and a press that opens the plugin;
  - when there are [SDKs of the system](#sdks-of-the-system) that vfox could link,
    `systemOverview` with their number and `systemView`, which opens their page;
  - the health of vfox and of the installed SDKs, from `vfox doctor --json` (see
    [the CLI contract](vfox-cli-contract.md#health-aliases-and-linked-versions)): an item for each finding that vfox is not
    told to ignore. vfox is asked by itself the first time, again when a task finishes, by the button of the header
    and, on the desktop, when the window gets the focus again and the report is older than a
    minute. An item shows the avatar of its plugin (the
    icon `health` for one about no plugin) with the badge of its severity, what it is in a few words in the language of the
    application (`findingTitle…`, with `<plugin>@<version>`; the message of vfox for a check
    that the application does not know), the first hint of vfox where it has one (the desktop and the web interface show its start on one line, and say the
    severity with it to assistive technology) and else its severity in words
    (`findingSeverityError`, `findingSeverityWarning`, `findingSeverityNotice`) and, at its end, what the application
    can do about it, when it can (see [findings](#findings)), as the filled button of the
    section when no row before it has a button, or else a tonal one. A press shows its details. What vfox finds about the process that asked, that
    its shell is not activated, is not among them (the [terminals](#terminals) below show where
    vfox is activated).

  Each item ends with the icon button `noticesMarkRead` (the icon `markRead`, named for its notice with
  `noticesMarkReadNamed`), which marks the notice as read: the item leaves the section at once, and a snack bar says
  `noticesMarkedRead` with `actionUndo`, which makes it new again. Nothing is asked first. The header has, besides the
  button `doctorCheck`, the icon button `noticesMarkAllRead` (the icon `markAllRead`) while two or more notices are new, which
  marks every one of them as read with one snack bar (`noticesMarkedRead` with their number), and the text button
  `noticesAll`, which opens the [page of the notices](#notices). With more than five new notices, the button
  `noticesShowAll` under them lists them all, and `findingsShowFewer` the first five again;
  another environment lists the first five. Where no notice is new, one
  item says why: `noticesNothing`, or `noticesNothingNew` where notices that were marked as read still need attention,
  with `doctorCheck`. Two items are no notices: while vfox is asked for its health for the first time, `doctorCheck`
  with a progress indicator, and when asking failed, its message with `doctorCheck`. On the desktop, nothing is not said
  to need no attention before the sources of the notices have said: the item says `loading`, or where a source could not
  be read, `noticesLoadError` with its message and `actionRetry`.

  A vfox that is [read only](#environments) has no health check: the group is then there
  only when a project misses versions.
- `overviewInUse`: what is in use, as the [map](design-system.md#pictures) of the
  environment or as lists, which the header chooses between (`viewMap` and `viewList`,
  kept as the setting `overviewList`; the web interface keeps its choice in the browser, the phone app on the phone). A press on the map opens what a node stands for: a
  project, the toolchain for the global versions, a plugin for a version or a plugin, and
  for what is missing the first project that misses it. A [crowded map](design-system.md#pictures) merges the versions into their plugins. The lists hold the plugins that
  have a version in use, with their avatar and version, which open them in the toolchain
  (`homeActiveEmpty` without any), and then each project that has a `.vfox.toml`, with its
  [tile](#projects) and the versions of its tools, the missing ones first, each with a `✕`
  (of more than four tools, the first three and how many more), which opens it. Where there is
  nothing to draw, the lists are shown without the choice.
- The [terminals](#terminals) of the machine (`shellsTitle`).
- `overviewRecent`, while nothing is queued or running: the three latest finished tasks,
  with `tasksAll`.

The page has no counts of what the lists hold and no shortcut to a page that the
navigation reaches. The one number that it has is the badge of the Overview destination: how many [notices](#notices) are
new (`noticesBadgeName`, at most 99), which says that something needs attention from every other
page. Assistive technology reads it after the name of the destination, as its description. The badge pops in and out, its number rolls, and
the icon of the destination that is selected bounces ([how it moves](design-system.md#the-system-the-navigation-and-the-palette-in-motion)).

The page is awake on touch ([how it moves](design-system.md#the-overview-and-the-page-of-the-notices)): its parts come in one after
another as it is shown, a notice that is marked collapses out and the rows after it follow, the view that *In use* is switched to rises
into its place, the icon of the refresh button turns while the page loads and comes to rest upright, and where nothing needs attention
the mark beside the title (the check on a shape of 8 rays; the phone app, on its row) breathes while it is touched. It says nothing
in words that the page did not say, so the census does not count anything new.

### Terminals

The shells of the environment, as the application
[finds them](vfox-cli-contract.md#finding-shells), the default one first, in a segmented
list with a refresh button at its header: looking happens when the overview first shows
them, again after the vfox in use or the distributions of WSL change, and, on the desktop,
when the window gets the focus and the list is older than a minute. A shell shows an avatar
of its name, its name and version (`shellCommandPrompt` for cmd, `<distribution> (WSL)`),
and whether vfox is activated: `shellStateActive`, `shellStateInactive`,
`shellStateNotNeeded`, `shellStateUnknown`, `shellStateNotRunning` or `shellStateWsl`; the
default shell is tagged `shellDefault`, and one that something keeps from reading its
activation `shellNeedsStep`.

- At its end, a filled mark (`current`) where vfox is activated, or `shellActivate` where
  the application can activate it, then a button that opens it (`shellDetails`).
- An open shell shows its program, the file that activates vfox (`shellActivatedIn`) or the
  instruction and command of its [activation](vfox-cli-contract.md#activating-a-shell)
  with a copy button (`homeShellBody` for a line of a startup file, `homeShellOnce` for
  Nushell, `homeShellScript` and `homeShellGetScript` for Clink), and its notes
  (`shellNote…`), each with its command to copy. The command is the line that the application
  writes, which calls vfox by its whole path where its folder is on no `PATH`; a line that calls
  it by its name there keeps the shell from being active (`shellNoteNotOnPath`, with the line that
  calls it by its path).
- `shellActivate` asks first (`shellActivateTitle`, naming the file in `shellActivateFile`
  or the command that runs once in `shellActivateOnce`), then
  [writes the activation](vfox-cli-contract.md#activating-on-request) and says whether
  new windows use the versions (`shellActivated`), whether something still keeps them from
  it (`shellActivatedBlocked`, with the shell open), or why it failed
  (`shellActivateFailed`).
- A distribution of WSL opens its [environment](#environments), whose overview lists its
  own shells.

After the shells, which `shellsNone` stands in for where there are none, come those that vfox
works with and that the environment lacks (see
[shells that are not installed](vfox-cli-contract.md#shells-that-are-not-installed)), in a
segmented list of their own, folded at first: one item, an icon of a download on the
9-sided cookie, `shellsMore` and their names. A press opens them under it, as the chevron
turns on the fast spatial spring and the list grows on the default spatial spring, and a
press folds them away. Each shows an avatar of its name, its name, and under it what to
know of it (`shellOfferGitBash` for Git Bash,
`shellOfferClink` for Clink, and its notes: `shellNoteMinimumVersion`,
`shellNoteCommunityPackage` or `shellNoteMicrosoftRepository`), at its end `shellDownload`,
which opens its official page, and below it each command that installs it, with a copy
button. Nothing of it is shown where the environment lacks none.

The web interface and the phone app list the same shells with the same words, without
`shellActivate`: they copy the commands, and `shellDownload` opens the page on the device
that shows them (the web interface only an `http` or `https` address). A computer whose
vfox+ says nothing of the shells that are not installed gets none of them. The phone app
shows a card with the activations of the [inventory](remote-protocol.md#inventory) for a
computer whose vfox+ does not list shells.

### Findings

What the application can do about a finding, the same in every interface
([`vfox.DoctorFinding.Action`](vfox-cli-contract.md#health-aliases-and-linked-versions)):
`versionReinstall` for an installed version that changed or lost its commands, `doctorAdopt`
for one without a record, `findingUnlink` for a link whose folder is gone, `overviewInstall`
for an installation that did not finish, `systemAddPlugin` for versions whose plugin is
missing, `findingUnsetAlias` for an alias that names nothing, and nothing for the rest, a
linked SDK that changed among them. What removes a version asks first: reinstalling
(`findingReinstallTitle`, `findingReinstallBody`: vfox removes the old copy first, so a
download that fails leaves no version). Unlinking, which loses nothing that a question would
protect, as the link points at nothing, is done at once, and so is removing an alias, which has
*Undo* on the desktop.

The details of a finding, a dialog titled `<plugin>@<version>` with the icon `health`, show
vfox's message, for a version that changed `findingChanges` (each fact, such as the commit
of a Flutter checkout, as it was and is: `findingChange`), and `findingHints` with the hints
and the commands that vfox suggests, each with a copy button; the button of what the
application can do stands beside `actionClose`.

A finding can be ignored from its details (`findingIgnore`, with `findingIgnoreHelp`) and from its row (icon
`ignoreFinding`): done at once for that plugin and version only, with a snack bar that undoes it (and that goes if the
finding is taken back another way). Under the notices that are new, and at the foot of the page of the notices, the
ignored findings are folded under their count, each with `findingStopIgnoring`; those that vfox's `diagnostics.ignore`
holds say `configListReadOnly` instead.

## SDKs of the system

The SDKs that the environment has besides those that vfox installed, by SDK: what every added
plugin finds (`vfox link --detect`, which links nothing), what other tools installed where the
[profiles](profiles.md#installs) say they do, and the commands of the plugins that are not added
(see [the CLI contract](vfox-cli-contract.md#sdks-on-the-machine)). The page `systemTitle` /
`systemSubtitle`, which `systemView` on the overview and the icon `detect` of the toolchain open,
has a back button to the toolchain and a refresh button (a loading indicator while anything looks).
A few plugins look at once; the page says which do (`systemScanning…`), and fills as they end.

- Where the installs have two or more sources, filter chips narrow them to one:
  `systemAllSources`, then each source with its count, the most first; a source is called by its
  name (`nvm`, `SDKMAN!`, `apt`, …), and `sourceSystem`, `sourceManual`, `sourceInstaller` and
  `sourcePlugin` (what only the plugin found) in the language. With more than six sources, the first
  five show (and the chosen one), and `systemMoreSources` / `systemFewerSources` unfolds the rest.
- `systemFound`, with `systemSelectAll` / `systemSelectNone` over what is shown (what a filter hides
  stays selected); where an install in a shared folder shows, `systemSharedNote` says once why such
  folders are not linked.
- One group for each SDK with installs, headed by the plugin, with `systemNotAdded` where it is not
  added, and, as far as it applies, `systemAddAndLinkAll` (not added, two or more to link),
  `systemAddPlugin` (not added, none to link) or `systemLinkAll` (added, two or more to link). On a
  narrow page the header's button goes below its title. `systemLinkAll` asks first, as
  `systemLinkSelected` does; the other buttons act at once.
- Each install: its plugin and version (`systemUnknownVersion` where nothing says it), its folder,
  sources and the plugin's note. One that can be linked has `detectLink` (added), which queues
  `vfox link`, or `systemAddAndLink` (not added), which adds the plugin and then links (the snack bar
  says `systemAdding`); a press selects it (its avatar turns into a check mark). One in a folder that
  holds other programs, marked `systemSharedFolder`, is not linked: where the plugin is added,
  `systemInstallWithVfox` opens the plugin's versions to download, searching that version.
- While installs are selected, a floating toolbar at the foot of the page, above the task dock, has
  `systemSelectNone` and `systemLinkSelected`, which asks (`systemLinkTitle`, with the list, and
  `systemAddsPlugins` for the plugins it adds first) and links them. A name that vfox cannot take
  (an installed version, a linked one, an alias) opens the [link dialog](#choices-and-names) for a
  single link, with the reason (`linkProblem…`), the folder and another name, `<version>-<source>`;
  of several, the desktop takes the next such name by itself, the web interface says which were
  refused and why, and the phone app asks about each in turn.
- A person may switch to another environment (or, in the phone app, another computer) while the
  links are made. The desktop makes the rest where they were chosen. The web interface and the phone
  app send no more of them, to either environment, and one snack bar, named after the environment
  that they were chosen in, says what was done and refused before and that the rest was left undone.
  On all three, a name that is refused once that environment is no longer shown opens no link dialog
  there: why is only said, named after it.
- The phone app shows the groups up to 50 installs, then `showMore`, and the toolbar's
  `systemSelectNone` is the icon `close` where its words do not fit.
- `systemNothing` with `systemWhere` when there is nothing besides what vfox installed, with
  `navAddPlugin` when there is no plugin.
- `systemSuggestions`: each plugin that is not added whose commands are on the PATH and of which no
  install was found, with the commands (`systemSuggestion`) and `systemAddPlugin`.
- `systemFailed`: the plugins whose look failed, with the reason, `systemLinkFolder` and a retry; `systemUnsupported`: the
  plugins that cannot look, with `systemLinkFolder`.
- `systemSkipped`: what vfox leaves out, with why (`systemSkippedInstalled`, `systemSkippedLinked`,
  `systemSkippedAlias` or vfox's sentence).

A vfox that is read only is not asked. For a computer with an older vfox+, which lists nothing by
SDK, the web interface and the phone app show what its plugins find and the plugins to add.

The page is awake on touch ([how it moves](design-system.md#the-system-the-navigation-and-the-palette-in-motion)): its blocks come in one after another as it is shown (on the desktop where a
graphics processor draws the window), and an SDK that it lists after it was shown is in its place at once. It says nothing in words that
the page did not say, so the census does not count anything new.

## Projects

A project is a folder whose `.vfox.toml` (or `vfox.toml`, or version files such as `.tool-versions` and `.nvmrc`) names
the versions that vfox puts in effect in it.
The projects of an environment are the folder of the project of a development container,
once the application connected to it, and then the folders that the person added, which
the settings keep for each [environment](environments.md). What a project asks for, and
what it misses, is what vfox says in its folder (see
[the CLI contract](vfox-cli-contract.md#projects)); it is asked when the project is first
shown and again when a task of the environment finishes.

A list-detail layout, side by side from 840 dp as the [toolchain](#toolchain) is, and one
pane at a time below, where the detail has a back button.

- **List**: the header `navProjects` with `projectsAdd`; an item for each project with its
  tile (the first letters of the first two words of its name on a rounded square, in one of
  the colour pairs of the avatars, which tells projects apart) and its name, after which comes the tag of the group that holds it
  (the group's name in a tag as the web interface has it, which grows in and collapses out on a spring as the project joins or leaves
  the group, and is not there for a project in no group), with a badge
  with the number of versions that it misses, or one of an error; its path is the tip of the row, and how it is
  (`projectsMissing`, `projectsTools`, `projectsNoFile`, `projectsChecking` or the error) is said to assistive
  technology and on its page. The projects that need a look come first; those that miss nothing
  are folded under one row (`projectsReady`) while there is something else to look at and the search is empty. From
  four projects on the list has a search (`projectsSearchHint`, matching name and path). The project
  of a development container is tagged `projectsContainerTag` in its details. Under the list,
  `projectsSuggestions`: the folders of the projects of the development containers that the
  computer made (for a distribution, those that its Docker made) and that are not listed,
  each with `projectsAddSuggestion`. A container has no suggestions.
- **Empty**: `projectsEmptyTitle` (and, in the phone app, `projectsEmptyBody`) on a flower shape with
  `projectsAdd`, and the suggestions under it.
- **Detail**: its tile, the name, the path (selectable, monospaced), a refresh button
  and, for an added project, a menu with `projectsRemove` (the files stay), which asks nothing: a snack bar says
  `projectsRemoved` with `actionUndo`, which puts the project back (the computer remembers it for ten minutes, so that the
  phone and the web interface can too). The web interface offers it also where the computer could
  not save its settings, which has removed the project all the same; its Undo then opens the project
  again too, and says why that was not saved. As it can show several snack bars at once, it names a
  project by its folder where another has its name. When
  installing puts something right, the filled button `projectsInstallMissing` queues
  `vfox install --yes <plugin>@<version>` for each such tool; vfox adds a missing plugin
  itself. A tool that vfox may not be asked for, such as one whose version is a path (see
  [the CLI contract](vfox-cli-contract.md#process)), is never installed: its item says
  `projectsRefusedPath` or `projectsRefusedName` and offers nothing to run, and neither
  `projectsInstallMissing` nor the overview counts it. Then a segmented list of the tools: avatar, `<plugin> <version>`, and
  `projectsUses` (not on the desktop, where the mark at the end says it), `projectsNotInstalled`, `projectsPluginMissing` or
  `projectsCandidates` (installed versions that a version written in part, or an alias,
  names, joined by `listSeparator`). At the end of an item: the filled mark `succeeded` when
  all is well, the progress of its task (a wavy bar over `taskStatusQueued`, `taskDownloading`
  or `taskRunning`, as the dock says them, and the icon button `actionCancel`), `projectsInstall`
  with the icon `install`, or `projectsUse` with the icon `check` for a candidate (a split
  button when there are several, whose menu is named `projectsMoreVersions`), which queues
  `vfox use --project <plugin>@<version>` in the folder. The task of an item is one that
  installs the very version that the file asks for, or that uses or unuses the plugin in this
  folder; no other task of the plugin shows there. An item whose plugin is added opens it in
  the toolchain and, unless it shows a task, has a menu at its end (`projectsToolActions`)
  with `projectsRemoveTool`, which queues `vfox unuse --project <plugin>` in the folder: vfox
  takes the tool out of the `.vfox.toml`. The desktop and the phone draw these items with one
  function (`pages.ToolList`), in the words of the web interface; the desktop moves what an
  item offers under its text where its pane is too narrow for both. Under the list, `projectsAddTool` opens a dialog (`projectsAddToolTitle`) that picks an installed plugin
  and one of its versions and queues its use in the project.
  A missing version says what is used instead (`projectToolFallback`). A version asked for by a version file says
  `projectToolLegacy` and has no *Remove from project*; a folder with version files and no project file lists their tools
  (and counts what it misses), and is in `overviewInUse` too. The path is one line whose middle gives way, with a button
  that copies it. Removing an installed tool from a project asks nothing and has *Undo*; one that is not installed asks
  first.
  Without a project file or version files: `projectsNoFileTitle` with
  `projectsAddTool`. A folder that cannot be read: `projectsError`, the reason and a retry.
- **Add a project** (`projectsAddTitle`): the field `projectsPath`, which takes the full
  path of a folder of the environment (`projectsPathAbsolute`, `useProjectInvalid`), a
  browse button where the environment can show a chooser, and a filter chip for each
  suggestion. The web interface and the phone app add suggested folders only. A project that was just added takes the
  keyboard on the first button of its details, since what added it may be gone with the page without projects.
- **Motion**: the page is awake on touch ([how it moves](design-system.md#the-projects)). The rows come in one after the other as the list is shown; the tile of a
  project breathes and leans out of its row while the pointer, a finger or the keyboard is on it, and turns while the row is pressed; the tile of a project that misses tools
  shakes once as its row is shown; a project that is added drops into the list from the button that added it, and one that is removed collapses out, with its `actionUndo`
  in the snack bar that comes in; the row of the ready projects (desktop) and the lists of a group open and close on springs, and on the web the version of a tool rolls
  as it changes. After the tail (2 s on the desktop, 3 s in the phone app, 8 s on the web) nothing moves and nothing asks for a frame, and with less motion every row is as it ends.
  It adds no word to any screen.

## Toolchain

A list-detail layout. When the page is at least 840 dp wide, the list (360 dp)
and the detail pane are side by side. The detail pane is never empty: until a
plugin is selected it shows the first plugin that has a version in use, or else the
first plugin (the page shows it without making it the selection), and it fades
through when the selection changes. With no plugin at all the list, which then has
`sdksEmptyTitle` and its action, takes the whole page. Side by side, the list and the
details scroll on their own: choosing another item leaves the list where it is, and the
details start at their top. (The web interface widens the list with larger text, to two
fifths of the page at most.) On narrower pages the list
and the detail replace each other along the horizontal shared axis, and the detail
has a back button.

### List

- Header `navToolchain` with a refresh button, *Update all plugins* (`pluginsUpdateAll`,
  a loading indicator while it runs), the icon button `systemTitle` (icon `detect`), which
  opens the [SDKs of the system](#sdks-of-the-system), and `navAddPlugin`, which opens the
  [plugin registry](#plugin-registry), and a search bar (`sdksSearchHint`) that filters
  by name.
- A segmented list of the installed plugins: avatar, name, current version
  (`sdksCurrent`, or a dash where there is none). The selected plugin is highlighted.
- A plugin whose global version is not installed is tagged with it, in the colour of warnings (`missingVersion`).
- Empty: `sdksEmptyTitle` with `navAddPlugin`.

### Detail

- Header: a 72 dp avatar, the name and a tag with the current version (the plugin
  version, `sdkPluginVersion`, is the first line of the options). Actions:
  update the plugin (`sdkUpdatePlugin`; replaced by a loading indicator while it
  runs) and a menu with `actionOpenHomepage` and `sdkRemovePlugin`. On narrow
  panes the actions move to a row above the avatar.
- The main action, a filled split button `toolchainAddVersion`: pressing it shows the
  [versions to download](#versions-to-download), and its menu has `toolchainDownload`,
  `toolchainLinkExisting` ([link one](#linking-an-install)) and `availableInstallByName`
  (the [install by name dialog](#choices-and-names)).
- For a plugin that has a [profile](architecture.md#plugin-profiles), a connected button
  group switches between `sdkTabVersions` and `sdkTabOptions` (icon `options`). The tabs
  fade through.

Above the versions of a plugin whose global version is not installed: `versionMissingGlobal` with *Install*; while a
task installs that version, also one that switches to it, a loading indicator takes the place of the button.

**Versions** lists the installed versions, newest first, each with tags that say how it is
used: `versionGlobal` for the current one, `versionInProject` for each project that uses
it, `versionLinked` (the second line ends with the folder that it points at),
`versionCopyOf`, and `@<alias>` for each alias. A version that the health check finds wrong
is tagged, with the icon `warning`, `driftTag` for one that changed and its severity for the
others, and its menu starts with `findingDetails`, which shows the
[finding](#findings). The page asks for the report of the health check itself, while a vfox
that runs shows the versions of a plugin and the report is out of date, whichever page was
visited before it: the tags are there when the page is opened by its address, too.

- The current version has a filled `current` icon and an emphasized label, and no other
  row has an icon; its menu offers
  `versionUseInProject`, `versionUnuse`, `versionCopyPath`, `versionReinstall`
  (`vfox install --reinstall`), `aliasSet` (the [alias dialog](#choices-and-names)) and
  `versionUninstall`.
- Other versions have a split button: `versionUse` makes the version the global
  default; its menu offers `versionUseGlobally` and `versionUseInProject`.
  Their overflow menu offers `versionCopyPath`, `versionReinstall`, `aliasSet` and
  `versionUninstall`. `versionCopyPath` puts the directory that vfox says the version is in
  on the clipboard (`vfox info <plugin>@<version>`; the web interface asks the computer for it,
  see [the protocol](remote-protocol.md#sdk-detail)), and `versionUnuse` gives up the global
  version (`vfox unuse --global`).
- The menu of a version has, besides the path, `versionCopyInclude` and `versionCopyLib` where the plugin has the
  `Paths` hook (`capabilities.paths`; `versionNoDirectory` where it reports none), and `versionInstallCopy` (not for a
  linked version), which opens the dialog of a copy: a suggested name `<version>-copy`, checked as it is typed
  (`copyName…`), and a switch to use it once installed; it queues `vfox install --yes [--use] --as <name>
  <plugin>@<version>`. *Install by name* has a folded field for the name of a copy, and a version that projects miss is
  tagged `{project} needs it` among the versions to download.
- While a task runs for a version, its actions are replaced by a loading
  indicator.
- Empty: `sdkInstalledEmpty` with `sdkBrowseVersions`. For a plugin that can find installs
  that are on the machine, `detectTitle` comes first, as in [Linking an
  install](#linking-an-install).
- For a plugin with a profile, a version name is taken apart under its
  title: the distribution (`Temurin`, `OpenJDK`) and the flavours (`JavaFX`,
  `x64`, `OpenHarmony`) as a second line.

The plugins move on touch, and say nothing more for it ([the plugins in motion](design-system.md#the-plugins-in-motion)): the plugins of the
list, the versions to download and the cards of the registry come in one after another as they are listed; the versions and the options come in
from the side that their tab is on; the tag *Global* and the check of the version that has become the global one are stamped on; the button that
uses a version is filled across as it is pressed; an installation shows its progress, and the check that it ends in is stamped on where the progress was; and the
menu of *Add version* opens from its arrow. Where the system asks for less motion none of it moves, and what changes is in its place at once.

#### Versions to download

The view replaces the tabs, under a button that leads back to the versions (`sdkVersions`)
and the title `toolchainDownloadTitle`. It runs `vfox search` the first time it is opened.
The first row holds:

- the **search button** `availableChoiceButton` ("Distribution: Temurin"; the
  label of the choice is the profile's, the icon `registry`), which opens the
  [choices dialog](#choices-and-names) of what the search lists, when the
  profile has such a search (`java`); the choice becomes the argument of
  `vfox search` and is kept in the settings (`searches`) per plugin, so that it
  survives a restart and is the same in the web interface, and the list of the earlier
  choice goes away at once;
- in the web interface and the phone app, `availableInstallByName`, which opens the
  [install by name dialog](#choices-and-names), for a version that the list does not
  show. The desktop application has it in the menu of `toolchainAddVersion`, and where no
  version shows (a search matches none, or the plugin lists none) and a name was typed, as
  `availableInstallNamed` under the message, which installs that name as it is.

The row stays while the list loads or fails, so that another choice can be made. Then:

- A filter field (`availableSearchHint`) matching versions and notes, a
  connected button group `availableFilterAll` / `availableFilterTagged`
  (versions with a note such as LTS) / `availableFilterInstalled`.
- **Filter chips**, one row per facet of the profile that at least one listed
  version has a value of, with the label of the facet in front (`Support`:
  LTS, JavaFX; `Channel`: stable, beta, dev, OpenHarmony; `Architecture`: x64,
  arm64), and `availableClearFilters` while a chip is on. A chip is a filter
  chip of Material 3 (see [the design system](design-system.md#components)):
  chips of one facet are alternatives, facets narrow each other and so do the
  filter field and the button group.
- A line that says how many versions the list shows (`availableCount`), in every frontend: the number rolls as the
  filters narrow it, it says `0 versions` where nothing matches, and assistive technology reads it as a status. A
  plugin that lists no version at all has no such line and no chips, and says `availableNone` (`noVersionsListed` in
  the web interface) rather than that nothing matches.
- A lazily built segmented list. Each version shows its note as a tag and the
  bundled tools (`npm 11.19.1`); for a search that lists several
  distributions, also a tag with the distribution. The trailing action is a split
  button: `versionInstall`, and in its menu `versionInstallUse` (`vfox install
  --use`: it makes the version the global default once it is installed); for an
  installed version, a disabled `versionInstalled`; while installing, a wavy
  progress indicator with `taskDownloading` and a cancel button.

#### Linking an install

An SDK that is already on the machine is linked instead of downloaded. For a plugin that
can find such installs (its files do not show that it cannot; see
[profiles](profiles.md#where-profiles-come-from)), vfox is asked for them without linking
any (`vfox link --detect <plugin>`, see
[the CLI contract](vfox-cli-contract.md#sdks-on-the-machine)): `detectLoading` while it looks, then
each install with its version, path and note and `detectLink`, which queues
`vfox link <plugin>@<version> <path>`; `detectNone` without any, and
`detectUnsupported` for a plugin that says that it cannot look.

- On the page of a plugin with no installed version, under `detectTitle`, with a refresh
  button and, when nothing is found, `detectChooseFolder`.
- Under `systemByOtherTools`, the installs of the plugin that other tools made and it does not
  find itself (see [the SDKs of the system](#sdks-of-the-system)), also for a plugin that cannot
  look; they link, or install their version with vfox, as there.
- In the dialog `linkExistingTitle` of `toolchainLinkExisting`, which ends with
  `detectChooseFolder`.

`detectChooseFolder`, and `toolchainLinkExisting` for a plugin that cannot find installs,
open the [link dialog](#choices-and-names).

**Options** is built from the profile of the plugin, in segmented lists. It holds
settings and what no control says; what a button or a dialog already says is not
said again (a name is explained in the install by name dialog, the shorthands
are its chips):

- `optionsVariables`: one item per environment variable the plugin reads (the
  GitHub mirror of Java and Flutter, the download mirror of Node.js, the
  storage mirror and the OpenHarmony repository of Flutter, the C library of Node.js, tagged
  `optionsVariableAdvanced`), with the variable name, its value (with the name
  of the mirror, if it is one that was checked) or `optionsVariableUnset` (Default), and
  `optionsVariableChange`, which opens the [variable dialog](#choices-and-names).
  A variable that is on or off has a switch at the end of its item instead;
- `optionsLegacy`: the switch `configLegacyEnable` of the vfox configuration, with
  the version files that the plugin lets vfox read as tags under its title
  (`.sdkmanrc`; `.node-version` and `.nvmrc`), and, where the strategy matters
  (Node.js), `configLegacyStrategy`. A plugin that reads no version files has no such
  section, and one that is not affected by the strategy has no choice of it;
- `aliasTitle`: the aliases of the plugin (`vfox alias list <plugin>`), loaded when
  the tab opens, each with its target and `aliasUnset`, and `aliasSet`, which opens
  the [alias dialog](#choices-and-names), with a refresh button that asks again; a plugin
  without aliases has the button and nothing else;
- `optionsTips` (Notes), at most a few lines of the profile that no control says;
- `optionsDocs`: links that open the documentation of the plugin in the
  language of the application.

### Confirmations and dialogs

A question is asked of what cannot be taken back, and of what opens the computer to others: removing a plugin, uninstalling
or reinstalling a version, linking a batch of the SDKs of the system,
revoking a paired device, allowing other devices, the public tunnel, and quitting. What can be taken back asks nothing: it is
done at once, and the snack bar that tells it has *Undo* (`actionUndo`): marking notices as read or as unread, giving up the
global version, removing an alias, removing from a project a tool whose version is installed, removing a project from the
list (the computer remembers a removed project for ten minutes, so that a device can put it back), ignoring a finding,
resetting a configuration value and clearing the finished tasks. Removing a tool whose version is not installed (Undo could
not put it back) and resetting a list of the configuration (which `vfox config` cannot write again) are asked first. The
questions of uninstalling and of removing a plugin name the projects that use what goes, and *Use in project* says under
each project what it uses of the plugin and chooses the one that the dialog was opened from.

On the desktop, *Use in project* has the field of the folder with its browse button and, under it, the projects with
their folders and what each uses of the plugin: a press on one fills the field. The project that the plugin was opened
from is chosen at first, else the only one that there is.

An Undo writes back what was there before only while what the action wrote is still there: where it was changed since, on
the computer or from another device, nothing is written and `undoChangedSince` says so, and where it cannot be read, nothing
is written either, which is said (`undoUnchecked`). Uninstalling the version that the Undo
would write back, or removing its plugin, counts as such a change too. What was asked for after the action counts as such a change before it can be read: a task that writes the
same thing (the global version of a plugin, an alias, the version that a project asks for), while it waits or runs and once
it has succeeded, and a value of the configuration that is being saved. What was there before is what the action takes
away: where a task that writes the same thing waited or ran when the action was taken, and succeeded, it is what that task
wrote, also where the page still showed the older value. The Undo of an action that failed writes nothing, and one whose
task has not run yet is queued after it.

An Undo goes on in the environment where the action was done, whichever is shown by then: what it reads, checks and writes is
about that one. Where the Undo of a global version, of an alias, of a tool of a project or of the reset of a configuration
value leaves it as it is, the message names it (`undoAbout`, with `undoItemGlobal`, `undoItemAlias`, `undoItemProject` or the
key itself), says why (`undoChangedSince`, `undoUnchecked`, `undoNothingToRestore` or the words of the refusal), begins with the
name of the environment where another one is shown, and stays until it is dismissed. The phone reaches one computer at a time:
an Undo that is under way as it gets another, or disconnects, writes nothing more and says so, those four with `undoUnchecked`
and the others with `errPlaceChanged`.

The snack bar that offers to undo or cancel what was done in an environment stays as the desktop, the web interface or the phone
app shows another one, and its button acts where the action was done. While another environment is shown, its words begin with
the name of the environment of the action (`<name>: <words>`), also as a screen reader is told them, and the name goes as that
environment is shown again. The name is said also where the computer lists only its own environment, as while the pages still show
one that it lists no longer. The message of how a task ended follows the same rule: on a computer with more than one environment it
names that of the task itself (`taskInEnvironment`), and where the computer listed only its own as the task ended, the name comes
before the words while another one is shown, also one that is listed only later. The web interface does so for a failure, which
stays; it names a success, which is soon gone, as the message comes. Snack bars of two environments do not take the place of one
another, though they read the same. What
an Undo or a Cancel says while it goes on or after it (`undoRunning`, `undoAbout`, `planUndoneNothing`, why the computer refused
it) is named the same way. What is of no one environment is not named: clearing the finished tasks, undoing the import of a
backup and adding an SSH host. As the phone app gets another computer, or none, it takes away the offers of the one before, which
could no longer be sent there, and the snack bars that say how its tasks ended, whose *View* would show the tasks of another one.
The snack bar that says what an Undo left as it is there stays. From then on it, any other snack bar about one of that
computer's environments that still shows, and whatever comes of that computer later, such as the failure of a call that was going
on or why nothing more was sent to it, is named after that computer, by the name under which the phone paired it:
`<computer>: <words>` for the computer's own environment and for what is about none, `<computer> · <environment>: <words>` for
another environment.

A request about an environment that fails says so wherever the person is by then, and while another environment is shown, its
words begin with the name of the environment that it was asked of: on the desktop and in the phone app as the words of an Undo do,
and in the web interface as the error is shown. A failure that is about no one environment, such as of a device, of an update or of
the settings of the computer, is not named, unless the phone app has left that computer by then. An environment that the computer no longer lists is still called by the name that it
had, never by its ID.

The Undo of the use of a version in a group follows the rule for each project
(`state.UndoGroupUse`, on the desktop and the web interface alike): the file of a project is read again, and only a project
that still asks for the version that vfox wrote there for the use (`22.21.0` where the use named `22`) is put back, on the
version that it asked for before, which in a project with neither a `.vfox.toml` nor a `vfox.toml` is what its `.tool-versions` said; the others are
left as they are and named, those whose earlier version was not read (`undoUnknown`), those whose earlier version was read and
cannot be written back as it was, such as a version that their `.vfox.toml` or `.tool-versions` writes in part
(`22`) or as an alias, or one that is not installed
(`undoUnwritable`, see [the contract](vfox-cli-contract.md#projects)), those that were changed since (`undoChangedProjects`) and
those for which no command can be made, such as one whose file held `22.*` (`planUndoSkipped`, with the reason), one line each,
in this order, each listing its first four and how many more (`groupUndoMore`). While the Undo reads the projects, `undoRunning`
says so in its place. Where the Undo queued tasks, the page of the tasks opens before the message, and the message stays on
it until it is dismissed. A project that was removed from the list since the use is read and put back by the desktop all the
same; the web interface, which can name no folder that the computer does not list, leaves it and says that it was removed from
the list (`undoRemovedProjects`, after those that were changed since). The Undo goes on in the environment of the change where the window shows another by then: every read,
task and write of it is about that environment, what it reads there is not shown on the pages of the other one, and the web
interface then does not go to the page of the tasks.

- Removing a plugin: `sdkRemoveTitle` / `sdkRemoveBody` (with the number of
  versions that will be deleted), destructive confirmation `sdkRemoveConfirm`.
- Uninstalling: `versionUninstallTitle` with `versionUninstallBody`, or
  `versionUninstallCurrentBody` for the current version.
- Reinstalling a version: `findingReinstallTitle` with `findingReinstallBody`, destructive
  confirmation `versionReinstall`. A linked version, which vfox does not own, is not
  offered it.
- Using in a project: `useProjectTitle` / `useProjectBody`, a directory field
  with a browse button; the directory must exist (`useProjectInvalid`). A browser cannot name a
  folder of the computer, so the web interface lists the projects instead (`useProjectList`)
  and asks for one of them, with `useProjectConfirm` (`useProjectNone` while there is none);
  the only project that there is, is chosen.

Dialogs grow on a spring, from the control that opened them ([surfaces](design-system.md#surfaces)). One that has more than one step (the plan: its field, then its preview; the web interface's
group that is made: its name, then the group) moves between them as a shared axis does ([motion](design-system.md#motion)): the
step that is further on comes in from the end and fades in, a step back comes in from the start, and the step that the dialog
opens with does not move, since the dialog itself arrives. The dialog goes to the size that the new step needs on a spring (the width
on the desktop and the phone, where the field of the plan is wider than its preview; the height on the web), and its buttons cross-fade
where they swapped at once: those of the step that goes fade out and those of the step that comes fade in ([the plugins in
motion](design-system.md#the-plugins-in-motion)). With reduced motion a step is in its place at once, and so are the size and the buttons.

A dialog that sends what a person typed or picked in it (the install by name, the link, the alias, the plugin
source or file, a value of a variable, the choice of what a search lists, the tool of a project, a folder that
the computer suggests) stays until the computer has accepted it, and its button waits while the request is under
way, so that a second press sends nothing. A computer that refuses says why under the first field, in the words of
the page's language where the answer has a code (see [the errors](remote-protocol.md#errors)), and the dialog keeps
what was typed; a refusal that comes once the dialog was closed is said in a message. A value that the application
did not ship is asked about over the dialog, which stays beneath the question whatever the answer is. The
[phone app](#phone-app) does the same.

#### Choices and names

- **Choices** (`searchChoose…`): a dialog titled with the label of the choice
  (`Distribution`), a filter field (`searchChooseHint`, matching the short name,
  the long name, the name and the maker, in both languages) and a list of the
  choices in the order of the profile, the popular ones first; each shows its
  name, its maker and its short name, a check mark where it is the current one
  and `searchChoiceDefault` where it is the one vfox lists without an argument.
  Choosing one closes the dialog and lists it.
- **Install by name** (`installName…`): a field `installNameField`, which takes
  what follows `<plugin>@` in `vfox install`, with the guide of the profile of the
  plugin under it (how a name is written), and, for
  a plugin with a profile, `installNameExamples`, one filter chip for each
  shorthand that fills the field, and the meaning of the shorthand that is
  typed. An empty name (`installNameRequired`) is refused, and so is one that has white
  space or an `@` in it, starts with a dash, or is a path: it holds a `/` or a `\`, or is `.` or
  `..` (`installNameInvalid`). vfox joins a version into the paths of its folders as it is, and
  removes the folder of a version before it installs it, so a path is never handed to it; the
  phone and the web interface refuse one before they ask the computer. The link dialog and the
  alias dialog say the same of the names that they take. A switch
  `installUseAfter`, off at first, adds `--use`. The confirmation queues `vfox install --yes [--use] <plugin>@<name>`
  and shows the list of the tasks. A disclosure `installNameAsCopy` takes the name of a copy (`copyNameLabel`), which
  adds `--as <name>`; in the desktop application and the phone app, one that is open with no name installs nothing, and
  `copyNameRequired` asks for it.
- **Link** (`linkPath…`): the name that vfox lists the version under
  (`linkVersionField`, with the rules of a version name) and the directory that holds
  the SDK (`linkPathField`, with a browse button; it is required), and a switch
  `linkForce`, off at first, that points an already linked version somewhere else
  (`--force`). The confirmation queues `vfox link [--force] <plugin>@<version> <path>`
  and shows the list of the tasks.
- **Alias** (`aliasSet`): the alias (`aliasField`, with `aliasHint` in the empty field) and the version it
  names (`linkVersionField`, which starts with the version of the row that opened
  the dialog, or else the current one). Both follow the rules of a version name.
  The confirmation queues `vfox alias set <plugin> <alias> <version>`; `aliasUnset`
  queues `vfox alias unset <plugin> <alias>`.
- **Variable** (`variable…`): the help of the variable and its name; for an
  address, a monospaced field `variableAddress` (an address needs `http://` or
  `https://`, `variableInvalidAddress`), and for a text a monospaced field
  `variableValue` (one line, `variableInvalidText`); `variablePresets`, a chip for
  every value of the profile, and a chip `variableDefaultOption` that takes the
  variable away. The chips of a choice (`musl`, `glibc`) are its only values
  (`variableInvalidChoice`). The value goes to the extra environment of the
  settings, which the settings page shows too.
- **Confirm a value** (`variableConfirm…`): before a value that the application
  did not ship is set (from the plugin's own profile, the online directory or a
  file of the user), a dialog with the `warning` icon shows `KEY=value`
  (`variableConfirmBody`), with `variableConfirmAction` and Cancel. A value that
  the user types is theirs and asks nothing.

## Plugin registry

A page of the toolchain, which `navAddPlugin` opens; its back button, and choosing the
toolchain in the navigation, return to the installed plugins.

- Header: `pluginsTitle`; actions: refresh and `pluginsAddCustom`.
- A search bar (`pluginsSearchHint`, matching name and homepage) and a
  connected button group `pluginsFilterAll` / `pluginsFilterOfficial` /
  `pluginsFilterCommunity`.
- A responsive grid of cards: avatar, name, a `verified` icon for official
  plugins (tooltip `pluginsOfficial`), the repository path (on the desktop, of the plugins of the
  community only: the mark says it of the official ones), a button that opens
  the homepage, and `pluginsAdd` (on the desktop an icon button, with the text as its tooltip) — or `pluginsAdded` (a check on the desktop) for installed plugins,
  which opens the plugin in the toolchain. In the web interface a column is at least 15 rem wide,
  so that larger text puts fewer cards in a row.
- `pluginsAddCustom` asks for a source (URL or path of a `.zip` archive or a
  `.lua` script, with a file chooser limited to these types, labelled
  `pluginsCustomFileType`) and an optional alias. vfox moves local `.lua` files
  away, so the application passes it a temporary copy (see
  [the CLI contract](vfox-cli-contract.md#known-quirks)).

## Task dock

A bar under the pages that says what runs and opens the [list of the tasks](#tasks), above
the navigation bar on a narrow window. It is on every page but the overview and the list,
which show the work themselves, while a task runs or waits, or while a task failed that
was not seen. It grows into the page as the first task comes and folds out of it as the work
ends, and it is one card for a task that runs, fails and succeeds, so that its parts move from
one state to the next ([the tasks and the dock](design-system.md#the-tasks-and-the-dock)).

- While tasks run: the mark (the shape of the stage that the installation is at, turning in a
  ring that fills as the download comes), the title of the newest running task (followed by
  ` · ` and its environment on a computer with more than one), `taskDownloading` or
  `taskRunning` (`taskStatusQueued` while it waits), then `tasksDockRunning` for the others
  that run and `tasksDockQueued` for those that wait, all joined by ` · `, the icon button
  `actionCancel` and the text button `taskView`, and under them the stages of an installation
  (four shapes that fill in turn as vfox says each stage) and a wave that follows the progress
  (it moves without a value where the computer reports none). The two counts roll as they
  change, and the line is named by the whole of it.
- With nothing queued or running but a failure that was not seen: the mark with an
  exclamation mark, `taskFailed` with the title of the task, vfox's message in at most two
  lines (nothing where vfox said nothing), `taskView` and the icon button `tasksDockDismiss`. A
  failure is seen once the list of the tasks was open, or once the dock was dismissed.
- For 1.4 s after the last task that ran succeeded, with nothing else to say: its mark with the
  check, ringing it, the title of the task, `taskStatusSucceeded` and `taskView`; then the dock
  folds away.

While it closes, the dock goes on saying what it said last. The three interfaces say the same
words in it: those of the web interface, whose word for a task that runs is `taskRunning`
(运行中 in Chinese), where the list of the tasks says `taskStatusRunning` (进行中). The desktop
and the phone draw it with one function (`pages.TaskDock`, see
[the pages of the desktop and the phone](architecture.md#the-pages-of-the-desktop-and-the-phone)).

## Tasks

The list of the tasks of every [environment](#environments), which the dock, `tasksAll` of
the overview and the snack bars open. Its back button returns to the page that it was
opened from, whose destination stays selected in the navigation. A segmented list of what
runs, then what waits in the order that it starts in, then what ended, the newest first,
with `tasksClearFinished` in the header, which has *Undo*: it takes back that clearing alone, and where the tasks were
cleared again since, as from another device, nothing is put back and `tasksNotRestored` says so. A task that was cancelled
while it ran is finished once its process has ended: until then it stays in the list and is not counted. Each task shows:

- a mark: its place in line while it waits (each environment counts its own, from 1), and
  else a face for each state, drawn as [the tasks and the dock](design-system.md#the-tasks-and-the-dock)
  say: an hourglass (queued, with no place in line), the shape of the stage that the installation
  is at in a ring that fills with the download (running), the check on a disc of the primary
  colour (succeeded), an exclamation mark on a disc of the error colour (failed) and a slashed
  circle (cancelled). It rings its check as the task succeeds and shakes as it fails. The
  avatar of the plugin no longer leads a row that ended: the title says which plugin it was about;
- its title (`taskInstall`, `taskInstallCopy` for a copy, `taskMigrate` for a move, `taskUse`, …) and status text, which begins with the
  name of its environment on a computer with more than one; failed tasks show
  vfox's error message after it, in the colour of errors and in two lines at most (the
  web interface says it whole above the output of the row that is open);
- for a running task, the wave of its progress, whose amplitude and speed follow it, and for an
  installation its stages, four shapes that fill in turn; they stay for 1.4 s after the task ended,
  while its mark rings the check (or the row shakes, for a failure), and fold away;
- a row that comes after the list was shown rises into its place and fades in;
- on the desktop, a button that copies its output without opening it (`taskCopyOutput`);
- cancel (queued or running), retry (failed or cancelled; where the vfox of the environment of the task is
  [read only](#environments), the desktop says `environmentReadOnly` instead and the computer refuses it with
  `vfoxOutdated`) and a toggle that
  expands the output: the command line and the output in a monospaced, selectable
  block with a copy button, which follows its end while lines arrive, unless the person
  scrolled it up from there (it follows again once they scroll it back to its end). Only
  the newest 500 lines of a finished task are kept; older lines are counted, not shown
  (`taskDroppedLines`).

When a task finishes while another page is shown, a snack bar reports it
(`taskSucceeded`), naming its environment on a computer with more than one
(`taskInEnvironment`). Failures (`taskFailed` plus vfox's message) stay until
dismissed and offer `taskView`, which opens the list, except on a page whose dock says
them. A task that is in the list for the first time after the interface has read it once is
reported as well when it has ended already, since the task of a vfox that fails at once ends
before the interface asks for the list again: the overview, which has no dock, would show
nothing of it but a row. The phone, which pairs with other computers, starts over with each one: the
first list that it reads of a computer reports nothing, as the tasks that ended before it are not news.
Snack bars sit above the dock, and above the toolbar of a selection while it is shown; in the web
interface, one that says what the one shown says takes its place, so that many tasks of one action do
not stack the same message. One that offers to undo what was done in an environment is not replaced so:
two that read the same undo two things.

A task's result is not reported by a snack bar on the list of the tasks, and those shown go once it is opened.

The web interface says why a request failed, in the words of the computer, in a message in the
colour of errors that goes after four seconds. It is one of the stack of the snack bars, which stays
above the task dock and the toolbar of a selection, however high they are; on a narrow window,
while a dialog or a sheet is open at its foot, the stack is at the top.

## Notices

What needs the person in an environment, and what became of it. The application decides it once, on the computer that runs
vfox ([`mygo/core/notice`](../../../mygo/core/notice), kept by the model of the environment, see
[architecture](architecture.md#the-notices)), and every interface draws what it decides, so that the desktop, the phone
and the browser say the same, and what is marked as read on one is read on all: the
[overview](#overview) lists the notices that are new, and the page of the notices lists every notice that is known.

Besides projects, the SDKs of the system and findings, a notice tells of global versions that are not installed
(*missing*). A finding's row has *Ignore* besides *Mark as read*; the ignored findings are folded at the foot of the page,
and a resolved notice of a finding that is ignored is not listed.

A notice is about one of three things: a [project](#projects) that misses versions (`overviewMissing`, an error), the
[SDKs of the system](#sdks-of-the-system) that vfox could link (`systemOverview`, a notice) or a [finding](#findings) of
the health check of vfox (with the severity that vfox gives it). What it is about tells it from the others: the same
project, the same check of the same plugin and version, the SDKs of the system. It stands in one of three states:

| State | Is | Is in |
| --- | --- | --- |
| New | something that needs attention and that nobody marked as read | the overview, and `noticesGroupNew` |
| Read | something that needs attention and that was marked as read | `noticesGroupRead` |
| Resolved | something that does not need attention any more | `noticesGroupResolved` |

- A notice is new from the moment that what it is about is known, and marking it as read is how a person says that they know.
  It is **new again only on news about it**, never by the passing of time: a project that misses a version that it did not
  miss when the notice was read, a finding that is worse (a warning that became an error) or whose message or details changed
  (a Flutter that was changed again), more SDKs of the system. A notice that gets better, with fewer missing versions or a
  finding that is milder, is no news. The page says so (`noticesNoteRead`).
- A notice whose subject is no more (the project has what it asks for, or was removed from the application, vfox does not find
  the finding, the SDKs were linked or are gone) is resolved, whether it was read or not, and says since when
  (`noticesResolvedAt`). A resolved notice that comes back is a new notice, with a new first time. Resolved notices are kept
  for 30 days (`noticesNoteResolved`), and the application keeps at most 200 notices, those that need attention never dropped.
- **What was not read is not known.** While vfox is not ready, or a project has not been looked at, or the health check or the
  look for SDKs of the system has not answered, or is being read again, the notices that depend on it are neither listed nor
  resolved: a report that is being read again does not empty the list for a moment, and a vfox that does not answer does not
  resolve what it cannot tell. A look for the SDKs of the system that fails keeps what it found before; where nothing is
  found and a look failed that none before said anything of, their notice is left as it is unless it is listed. The first
  time that the application asks after it started, the notices that it kept from the run before show only when their source
  says again that they hold.
- They are kept between runs in the settings folder (`notices.json`, one journal for each environment), and they are the
  application's: a notice is never written to a project or to the configuration of vfox. The order is the one of the
  overview: new, read, resolved, and inside the first two the worst severity first, the resolved newest first.

### Page of the notices

A page of its own, which `noticesAll` of the overview opens, with the back button of [the tasks](#tasks): it returns to
the page that it was opened from, and does not change the navigation. It has the title `noticesTitle` (the web interface and the phone app add the line
`noticesSubtitle`), and, while a notice is new, the icon button `noticesMarkAllRead` in its header. Under it, the groups of
`noticesGroupNew`, `noticesGroupRead` and `noticesGroupResolved`, each with its title and the number of its notices, and
for the last two its note (`noticesNoteRead`, `noticesNoteResolved`; under the title in the web interface and the phone app,
behind an info icon beside it on the desktop), in a segmented list each. A group that has
no notice is not there. **The resolved are folded under their title while another group exists**, as the shells that are not
installed are (a press on the title opens them, the chevron turns), and are open where they are alone: what is history
comes after what is to be done, and is one press away. In the window and in the web interface, a group that was opened
stays open as the page is left, so that going back from what a notice opened comes to its row, and is folded again once
another environment is chosen, also on coming back.

A notice is a row as it is on the overview, quieter where it is read or resolved (not in the error colours; a resolved one has
the mark `succeeded`): the avatar or tile of what it is about, `pages.Title` (`overviewMissing`, `systemOverview`, the title of
the finding) and under it the line of what it says (the missing versions; how bad a finding is, which the desktop leaves to the badge of the row) and since when:
`noticesSeen`, `noticesReadAt` or `noticesResolvedAt`, with how long ago in words (`noticesAgoNow`, `noticesAgoMinutes`,
`noticesAgoHours`, `noticesAgoDays`; the desktop says nothing of what is less than a minute old), which are said again as
the minutes pass while the page is open. At the end of a new row
is `noticesMarkRead`, at the end of a read row `noticesMarkUnread` (the icon `markUnread`), and a resolved row has none. A
press opens what it is about, as on the overview (the project, the page of the SDKs of the system, the details of the finding);
a notice whose subject is gone, such as a project that was removed, is not pressable, and a finding that is resolved opens the
page of its plugin where that is installed. Without any notice, the page says
`noticesEmptyTitle` under an icon on a shape of 8 rays that breathes while it is touched, as the mark of the overview does (the phone app
adds `noticesEmptyBody`). Where the list could not be had, it says `noticesLoadError`
with `actionRetry`; the phone and the web interface, which ask a computer, say `phoneNoticesOld` and its twin for one that
is older than they are, and show no notice.

### Marking

Marking is never a question: it is done, and undone with a button. Each mark (one, or all at once) shows a snack bar that says
what was marked (`noticesMarkedRead`, or `noticesMarkedUnread`, with how many) and offers `actionUndo`, which marks exactly
those notices the other way, in the environment that they are of, also while another one is shown (see
[Undo](#confirmations-and-dialogs)). A newer snack bar takes the place of the older of its environment, so that the last mark
there is the one that can be undone. Marking is optimistic where the interface asks a computer: the notice moves at once, the answer of the computer,
which has the last word, replaces what the interface showed, and a mark that failed puts the notice back and says why in a
snack bar. After the focus was on the button of a notice that left, it goes to the button of the next one, or of the one before
it, and where there is none to the title of the section in the web interface, and to *All notices* (on the page, to the back
button) on the desktop and the phone.

The notices move with the springs of the [motion](design-system.md#motion): the page arrives as the other pages do, its groups and its first rows rise into their places one after another ([how it moves](design-system.md#the-system-the-navigation-and-the-palette-in-motion)), and where
the interface draws transitions (the web interface) a notice that is marked folds its height away on the default spatial
spring while the ones below follow it, and one that changes group moves the same way; where it draws none (the desktop and
the phone: see [memory](memory.md)) the list changes in place. With reduced motion everything is in place.

## Settings

Grouped in segmented lists:

- **Appearance**: theme (`themeSystem` / `themeLight` / `themeDark` as a
  connected button group), the animation (`settingsMotion`: `motionSystem` /
  `motionFull` / `motionReduced` as a connected button group; see
  [motion](design-system.md#motion)), `settingsSystemColor` (switch), eight colour swatches
  (there only while the desktop colour is off, as it has nothing to choose from while it is on; choosing one turns it
  off; the selected swatch morphs into a flower shape), and the language (`languageSystem` / `English` / `简体中文`;
  language names are always written in their own language).
- **Other devices**: a section whose first switch lets the Docker gateway, phones and other
  computers connect (`settingsRemote`, a switch that asks for a confirmation first, since it opens
  the computer to the network; its subtitle says why it cannot, `webRemoteFailed`, when the port is
  taken). The application shows no web interface on its own computer, so there is no switch for one.
  The lightweight mode (`settingsLightweight`, a switch that keeps the application running in the tray without
  its window; it works whether or not other devices are allowed). While other devices are allowed, the list adds the port (`settingsWebPort`, a text field saved on Enter or when leaving the field,
  and refused when it is not a port from 1024 to 65535; another port than the one that is set asks first while devices are
  paired, in a question of the destructive kind that says that every paired device has to pair again, `webPortConfirmTitle`
  and `webSessionsEndBody`, and the field holds the port that is set again however the question is closed; a port that the
  computer cannot listen on is refused with the reason, `webPortRefused`, and nothing is saved: the server goes on with its
  port and its devices; saving the port that is set again is a new try where the server could not listen on it), the public address (`settingsWebPublicAddress`, a
  text field for the address at which a reverse proxy, a tunnel or the gateway publishes the application,
  which the pairing links and the code then carry), the public tunnel (`settingsPublish`, a switch that
  asks for a confirmation first: a Cloudflare quick tunnel; when the tunnel ends on its own, its subtitle says
  that it stopped and why, `settingsPublishEnded`), *Pair a phone* (`webPair`: the addresses of
  the computer, and a dialog with the QR code of a pairing link, the link, the choice among the
  addresses when there are several, and `webPairNew`; the dialog of the web interface also shows
  the fingerprint of the certificate, for the device that compares it) and the certificate (`webCertificate`: made by
  the application, or the files of the user, with the SHA-256 fingerprint in lines that can be
  selected; changing it, or going back to the one that the application makes, asks first while devices are paired as
  the port does, `webCertificateConfirmTitle`, and files that the server cannot serve with are refused with the reason,
  `webCertificateRefused`, and change nothing). Once a device is paired, a group of its own follows the list: *Paired devices* (`webDevices`). It
  has a row for each device, led by an avatar (the same icon on every row would not tell them apart), titled by
  what the device is (`webDeviceBrowser`, `webDeviceGateway`, `webDevicePhone` or `webDeviceOther`, and what it says
  of itself after a dot, such as *Browser · Firefox · Windows*), whose lines say when it paired and when it was last
  seen (`webDeviceSeen`), the address it paired from (`webDeviceFrom`) and which device invited it
  (`webDeviceInvitedBy`, or `webDeviceInvitedByGone` when that one is paired no longer), and ends in a button
  *Revoke* (`webDeviceRevoke`) that asks first, in a dialog of the destructive kind (`webDeviceRevokeTitle`,
  `webDeviceRevokeBody`). While no device is paired the group is left out: an empty list would say nothing that the code
  above does not. The web interface scales the code in as it loads, with a band of light that passes over it once, and
  enters the group of the devices row by row; a device that pairs while the settings are shown comes in as a row that
  is lit for a moment ([the motion of the frame](design-system.md#the-motion-of-the-frame)). The web interface is one
  of the devices that connect, and so its page goes by these rules:
  it asks before it turns other devices off (`webRemoteOffTitle`) and before it moves them to another port
  (`webPortTitle`), in questions of the destructive kind that say that this browser and every paired device must pair
  again, since both end every session of the computer, this browser's too; the computer answers first, and the page
  then says in a message that stays, and not by reconnecting for ever, that it lost its connection (`webRemoteOffDone`,
  `webPortChanged`), with *Pair again* (`pairAgain`), which leads to the page of the gateway. A port that the computer
  cannot listen on is refused (409, `refusalPortUnavailable`) and saves nothing: the row of the port says why, in the
  words of the computer, and the field holds the port that is set again. The row of the device that the page is
  connected through is marked (`webDeviceThis`), and the question before revoking it, or a device that invited it, is the one of the
  others (`webDeviceRevokeBody`, which says that devices it invited lose access too); afterwards the page says that its own connection
  ended (`webDeviceRevoked`) as it does of the others. The button that revokes is in the colour of errors. While the lightweight mode is on, *Quit vfox+* (`webQuit`,
  a tonal button in every interface, since the confirmation that it asks is the one in the colour of errors)
  ends the application after that confirmation, which closing the window no longer does. With no
  window, the application has an icon in the tray (`trayToolTip` says what it is) whose menu has
  *Open vfox+* (`trayOpen`) and *Quit vfox+* (`webQuit`, without a confirmation: there is no window
  to ask in). The icon is the fox of the application
  icon without its plate; see [the architecture](architecture.md#the-tray). The lightweight mode needs no other devices, in the
  web interface as on the desktop: its switch and *Quit vfox+* do not wait for them.
- **Appearance**, in the web interface: the light, the dark or the system (`settingsTheme`) and the animation, in full, reduced or as
  the system asks (`settingsMotion`), which the browser keeps; the computer's own are those of its application. **About** has the version of the computer's vfox+ with *Up to date* or *Update … available*, which opens *What's new in …*
  (`GET /api/update`: the notes as lines of text, which the page shows as text and never as markup, and the page of the release, kept for ten
  minutes), and links the source, the documentation and the licences. **Backup** writes the settings to a file of the browser (`GET /api/backup`) and reads one:
  the changes that the file would make are listed first (`backupPreviewTitle`), and applying them has *Undo*
  (`POST /api/backup/undo`).
- **Groups of projects**, in the web interface as on the desktop: under the list of the projects (`projectGroups`), each group opens a
  sheet to add and take out projects and to set a version for all of them (`POST /api/groups/use`, whose *Undo* has each project
  use what it used before, or take the tool out); a project row shows its group, and the menu of a project adds it to a group or takes it
  out. The section that holds the groups grows in with the first group and folds away with the last; a group of the list and,
  in the sheet, a project, a version and the line that says that there is no project fold in and out as the rows of the notices do;
  and a group that is made goes from asking its name to its sheet as a step does. Deleting a group has *Undo*, which puts the group back whole in one request (`POST /api/groups` with `projects`, `versions` and `index`): its projects in their order, the versions that it kept and its place among the groups; a project that joined another group meanwhile stays there.
- **SSH hosts**, on the desktop: the [hosts](#ssh-hosts) that the person adds, edits and removes.
- **vfox**: the executable with its origin (`settingsExecutableDetected`,
  `settingsExecutableCustom` or `settingsExecutableMissing`) and version, a
  browse button and, for a custom executable, `settingsExecutableDetect`; the
  extra environment variables as `KEY=VALUE` lines with validation
  (`settingsEnvironmentInvalid`). Save stores the lines as a whole, so the field
  follows what is stored, which the options of a plugin and other devices change
  too: it is filled anew when they do, and what the person has typed and not saved
  stays, with each variable that changed elsewhere added, changed or taken out in
  it. They are those of the environment that is
  shown, whose name heads the section for another one than the computer
  (`environmentSettingsHeader`); there the path of vfox is typed in a dialog
  (`environmentExecutableChange`, `environmentExecutableTitle`). The vfox
  configuration below is that environment's too. The lines are read as the desktop reads
  them (`settings.ParseEnvironmentLines`): blank lines and lines that begin with `#` are
  skipped, a name is letters, digits and `_` that does not begin with a digit, and the
  spaces around the name and the value go. The web interface and the phone app show the
  executable and the variables of the environment that they show, and change neither: the
  computer refuses another device a change of them (`changeOnComputer`, see
  [the remote protocol](remote-protocol.md#concepts)). The web interface shows the path in
  monospace, or `vfoxExecutableDetected` where none is chosen, and the variables a
  `KEY=value` line each, sorted by name, or `extraEnvNone`, each with `changeOnComputer`
  (*Change this on the computer.*) under it, in the size of the text of the page. Until the web interface has read the
  settings it says that they are being read, and where it cannot, why, with `actionRetry`: what is not read is not said
  to be none. The button stays while they are read again, with the keyboard focus; once they are read and it goes, its row
  takes the focus.
- **vfox configuration**: an editor for each key listed in
  [the CLI contract](vfox-cli-contract.md#configuration) — switches for booleans
  (among them `diagnostics.onUse`), a menu for `legacyVersionFile.strategy` and for
  `path.mode` (`pathModeLegacy`, `pathModeBaseline`, `pathModeAggressive`), text fields
  (saved on Enter or when leaving the field; clearing a field resets the key; a value
  that vfox refuses gives way to the one it kept) for the
  rest, and `configOther` for keys the GUI does not know. A key that holds a list or a
  table, such as `path.preserve` or `diagnostics.ignore`, which `vfox config` cannot set,
  is shown as vfox prints it, with `configListReadOnly` and, when it is not empty,
  `actionReset`. The desktop application shows `path.preserve` only while `path.mode` is `baseline` or `aggressive`.
  `aliases` is not edited here: the aliases of a plugin are in its options.
  The web interface lists the same keys with their names and the keys beside them: switches for booleans, menus for
  `legacyVersionFile.strategy` (`specified`, `latest_installed`, `latest_available`) and `path.mode`, text with a menu
  (*Edit*, whose dialog stays open with what the computer says where vfox refuses the value, and *Reset* with *Undo*) for
  the rest, lists read only with *Reset* that asks first; the keys that change rarely are folded under *Advanced*. A
  switch or a menu moves at once and goes back where vfox refuses. `github.baseUrl` (`configGithubBaseUrl`) opens a dialog
  with the preset `https://gh-proxy.org/https://github.com`, which takes only `http(s)` addresses and asks before it saves
  a value (`configGithubBaseUrlWarning`). `storage.sdkPath` shows the folder and `storageMigrate`: a dialog with the new
  folder, what comes of the move (`storageMigrateBody`, `storageMigrateProjects` with the projects,
  `storageMigrateRefused`), `storageSameFolder` and a disabled button for the folder that holds the versions, and the task
  `migrate`. An interrupted move says `storageInterrupted` with `storageResume`, also once the task that left it so is
  cleared from the list; a move that is cancelled is not said to be interrupted while vfox still ends it, and once it has,
  only where vfox could not undo it. In the desktop application,
  the dialog that the command palette opens comes once vfox has said where the versions are, and not where the person has
  left the page or the environment meanwhile.
- **Application updates** (desktop): the version with the check for a newer release, which
  offers its package or the releases page, and the update mirror (`updateMirror`, a prefix
  for GitHub downloads), a text field saved on Enter or when leaving the field that follows
  the setting where it changes elsewhere. What is neither empty nor an `http://` or
  `https://` address is not saved: the field keeps it, with a line under it that says what
  an address is (`variableInvalidAddress`), also where such a mirror is stored already.
- **About**: application name, version and license, links to the source code
  and the vfox documentation, and the open-source licenses of the dependencies,
  including the bundled Material Symbols icons (Apache-2.0, Google).

A text field that is saved when it is left is left, too, when it goes while it has the focus: with its section, as the port
does when another device turns other devices off, and with the window, before the application quits or runs on without it.
What the person typed into it is saved then, as leaving it saves it (`kit.Env.Leave`).

The settings move on touch, and say nothing more for it ([the motion of the settings](design-system.md#settings-in-motion)): the groups come in one
after another as the page is shown; the icon of a row whose setting changed pulses once, and the row a little with it, as the person changes it and as the computer does; the
colours of the appearance pop in as they arrive, and the one that is chosen has a ring; the links of *About* lift while the pointer is over them; the
notes of a release and the preview of a backup come in line by line, and the bar that undoes a backup bounces in; and the web interface fades the colours
of the page into those of the theme that is chosen. Where the system asks for less motion none of it moves, and what changes is in its place at once.

## Accessibility

- Every icon-only button has a tooltip, which also serves as its accessible
  name.
- The tabs of a plugin and the list of projects to choose from take the arrow keys, Home and End, with one stop of
  the Tab key.
- Selected items, toggles and button groups expose their selected state.
- Headers are marked as headers.
- A dialog or a sheet takes the keyboard focus, keeps it while it is open and gives it back
  once it closes; what is behind it takes no key. In the web interface a change of page, with
  the back button of the browser too, closes what lies over the pages, a confirmation among it.
- In the web interface the keyboard focus does not stay on what a change of page hid or closed,
  such as the dock of the tasks on their page, which would drop it to the document: it goes back to
  the element that opened the page that is shown again, and else to the heading of the page,
  which takes it without being a stop of the Tab key. Where what had it is still shown, as a row beside the details that
  it opened or a button of the navigation, it stays. The title of the document names the page that is shown, then the
  product (*Overview · vfox+*), so that every tab and every entry of the history has a title of its own.
- A text field has a border of the `outline` of the colour scheme, which is 3:1 and more against the page and against
  the fill of the field in both schemes (WCAG 1.4.11); the fill alone is hardly lighter or darker than the page.
- Where the system forces its colours (Windows High Contrast, `forced-colors: active`) the web interface says in
  system colours what a fill alone said: a switch that is on is a track of `Highlight` with a thumb of `HighlightText`
  and the check on it, one that is off an outline with a small thumb; the button that is pressed in a group of choices
  is `Highlight` with `HighlightText`; the row whose details are shown beside its list, the chosen
  environment in the list of them and the chosen entry of a menu of choices have a bar of
  `Highlight` at their start; buttons, icon buttons, the buttons of a group of choices and the bar of
  a search have an edge of `ButtonText`; a loading indicator and the dot of an environment whose
  vfox is ready are `CanvasText`.
- All motion stops or becomes instantaneous when the platform asks for reduced
  motion, unless the person chose full animation on the desktop (`motionFull`), and
  on the desktop when they chose reduced animation (see
  [the design system](design-system.md#motion)).
- Text follows the platform text scale; layouts wrap rather than clip. The web interface
  sizes its text in `rem`, so that it follows the font size set in the browser; the labels of
  its navigation and the letters of avatars and tiles grow to 130 % at the most.

## Phone app

The phone app ([`mygo/phone`](../../../mygo/phone)) shows the four destinations of the window with the
same names and icons, as a navigation bar at the bottom of the screen, as the compact layout above
describes, with the [task dock](#task-dock) above it.

The destinations show one [environment](#environments) of the computer at a time, with the strip and the
dialog above; a destination about a vfox that cannot run there says why, and the list of the tasks names the
environment of each task on a computer with more than one.

The app draws its bars itself, and none of the system's screens: the page of a destination heads itself
with its title under the status bar, and a page above the tabs has a bar with its title, a back button and
its actions. The system's back key and its predictive back gesture go back a page.

The pages above the tabs are the detail of an SDK, a task with its output, the full log of a task, and
the pairing page. A paired phone shows nothing above the tabs, except while it checks the saved computer
(*Connecting to the computer…*, with a progress indicator). When the computer does not answer, a bar above
the tabs says *The computer did not answer. Check the network, and that vfox+ runs on the computer.* and
offers *Retry*; the tabs stay on the screen. A connection that was working and breaks is given five seconds,
in which the phone tries again, before the bar says so, so that a break of a moment moves nothing.

The pairing page is shown when the phone has no computer, when it must pair again (*This phone must pair
again*), when the computer's certificate changed (*The computer's certificate changed*), and as a page above
the tabs for *Pair a new link*. It has a short explanation (*How to pair*) and a field for the pairing link,
which three buttons fill: *Paste*, *Photo* (the camera reads the code live in a viewfinder, with a shutter,
*Take the photo*, as the way back to a photo; a code that is no pairing link is named and the camera goes on) and *Picture* (an image of the code).
Each tab has a *Search* button in its header that opens the command palette, which the keyboard opens with Ctrl+K, and which
lists the pages, the installed SDKs and their versions, the projects and the plugins of the registry of the computer
shown, and reads the same words as the desktop (*use go 1.22*, *install java 21*, which also offers *Install java@21 by name*, *add zig*). It has the commands of the desktop that a phone has: *Check health*, *Refresh*, *Update all plugins*, *Clear finished tasks*, *Mark all as read*, *Switch environment*, *Add plugin*, *Add from source…*, *Add project* and *System*.
*Connect* checks the computer and opens the dialog *Trust this computer?*. The dialog shows
*Checking the computer…* while the check runs, then the address that the link names (`host:port`) and the
fingerprint of the certificate, each under its name, with *Cancel* and *Trust and pair*. A line in red warns
when the link names another computer than the one that the phone is paired with, which says the address of
that one and that pairing replaces it, and, where it names the same computer, when the fingerprint is not
the one paired before. The same host is the same computer, whatever its port, so that a computer that moved
to another port pairs again without a warning. The phone pairs only when the person chooses *Trust and pair*. The card of a phone that must pair again says that the
computer does not accept it any more, or, where the saved session cannot be read, as after the app was
restored from a backup, says that. A link works once, so the field is empty again once its link has paired the
phone, and after *Disconnect*. A pairing whose computer or session the phone cannot save, as when the keystore
is locked, leaves the computer that the phone was paired with, and its session, as they were.

The pairing page moves as [the chrome of the phone app](design-system.md#the-chrome-of-the-phone-app) says, and puts no word on the
page: its parts come in one after another as it is shown, the viewfinder of *Photo* opens out of the button, the code that is read
flies into the field of the link, and a pairing that worked draws a check in the dialog before it closes. The card of the last computer
(*Last computer*) takes the shape of a held card while a finger is on it, and a long press of it copies the address of the computer
(*Copied.*). The page of a tab slides in from the side of the bar that the tab is on, and the list of the environments in its dialog
is pulled to refresh. The four tabs (the overview, the projects, the toolchain and the settings) are pulled to refresh too: a pull down at their
top reads again what they show, and the indicator turns for as long as that is read ([how it moves](design-system.md#the-system-the-navigation-and-the-palette-in-motion)).

A dialog belongs to the computer and to the environment that the phone showed when it opened: it closes,
and its buttons do nothing, once the phone shows another environment or computer, or none, as when the
computer lists the chosen environment no longer, when the phone pairs with another computer and when the
computer stops accepting it. The dialog that chooses the environment belongs to the computer only, and
the dialogs of the pairing, which is how the computer changes, to neither. A dialog that sends what a
person typed in it (the install by name, the link, the alias, the plugin source or file, a value of the vfox
configuration or a variable, the tool of a project) stays, its button waiting, until the computer accepts
it. A computer that refuses says why under the first field, and the dialog keeps what was typed: the phone says
the code of the refusal in the language of the interface, with the values that the computer names, in the
words of the web interface (`refusal…`, see [Errors](remote-protocol.md#errors)), and shows the message of
the computer, which is in English, for a code that it has no words for and for an answer without one, such as
what vfox said; the field of the port says a port that the computer cannot listen on the same way; a refusal that comes once the dialog was closed, and the refusal of a task that a page queues
without a dialog, are said in a snack bar. What a person starts belongs to the computer and the environment where
they started it as well: a task that a button or a dialog queues, the installation of what a project misses,
and each of the links of a selection, which the phone sends one after the other and the person may leave
meanwhile, go there or nowhere. Once the phone
shows another environment or computer, or the person disconnects, the rest is not sent, and a snack bar says so
(`errPlaceChanged`: *Meanwhile you switched to another environment or computer, or disconnected, so the rest of this was left
undone.*), after the name of the environment that it was for while the phone shows another one of the same computer. Where it is
the computer that let the phone go, by revoking the pairing or presenting another certificate, what was still to be sent says
that instead. An Undo is no such rest: it goes
on where the action was done (see [Undo](#confirmations-and-dialogs)). The confirmations to uninstall a version and to remove a plugin
are titled with what they do, name the plugin (and the version) in monospace, which breaks where the
room is short, and say what is lost: `versionUninstallBody`, `versionUninstallCurrentBody` for the version
in use, and `sdkRemoveBody` with the number of installed versions that go with the plugin.

Settings holds the group *This phone*, a segmented list as the others are (*Connected to* the computer it
is paired with, with *Disconnect*, and *Pair a new link*), the connections of other devices (*Connections*:
*Other devices*; the *Port*, a field that is a row of its own, named by `settingsWebPort`, which says the range only
when what it holds is not a port (`phoneSetPortRange`); *Pair a phone*, with the icon `qrCode`; the lightweight
mode; and *Quit vfox+*, which quits the application on the computer, with a tonal button, since the
confirmation that it asks is the one in the colour of errors), *Application* (*vfox executable*,
*Application language*, *Interface language* and *Environment variables*) and *vfox config*, the
configuration of vfox. The application language is the computer's, and the phone sets it there. The
interface language is a preference of the phone's own, which changes only its screens: it follows the
system's languages, or is one of English and Simplified Chinese. Another one takes effect at once, in place:
the page keeps where it is scrolled to, what was typed and the focus, and an open dialog or menu says its
texts in it too. A choice of one in a card (the languages)
gives its segments the width of the card where their labels fit it, and is a dropdown where they do not.

Turning other devices off and another port end every session of the computer, this phone's too: both
ask first (`phoneSetRemoteOffTitle`, `webPortConfirmTitle`) and say that this phone and every paired device must pair
again. The port is asked about when Enter is pressed or the field is left with another port in it, and the
field holds the computer's port again once the question is answered. A port that the computer cannot
bind is answered with 409, nothing saved: the field says why in the computer's words (`phoneSetPortRefused`),
and the phone stays paired. Once the computer has changed the port or turned other devices off, the phone
forgets its session and shows the pairing page (*This phone must pair again*).

Under the connections the group *Paired devices* (`webDevices`) lists the devices that the computer says are paired
(`GET /api/devices`, see [Devices](remote-protocol.md#devices)), each with what it is, when it paired and was last seen, where it
came from, who invited it, and *Revoke* (`DELETE /api/devices/<id>`), which asks first, since only pairing again takes it back.
The device that is this phone is marked (`phoneDeviceThis`), and the question for it, and for a device that invited it, says that
the connection of this phone ends with it (`phoneDeviceRevokeThisBody`): the phone then forgets its session and shows the
pairing page. A computer with an older vfox+, which has no list, shows no group. The rows of the connections that depend on
a switch (the port, the pairing) grow in and collapse out on a spring, as the notices do, and so does the group *Paired devices* itself with its first
device and its last.

*About* shows the version, *Source code* and *vfox documentation* (both open in the browser, as on the desktop) and
*Open-source licenses*, which opens a dialog with a search (`phoneLicensesSearch`) over a list of the works, each folded under
its name: a notice opens under its row on a spring, and a search opens the notices that have the words, with the line that says that none has them
growing in as the list empties and collapsing out as it fills (the rows of the list go at once, as those of a virtual list do).

*vfox executable* and *Environment variables* are cards that show what the computer has, which can be
selected and copied: the path in monospace, or `settingsExecutableDetected` where none is chosen, and the
variables a `KEY=value` line each, sorted by name, or `phoneEnvironmentNone`, each with
`phoneChangeOnComputer` (*Change this on the computer.*) under it. The computer alone changes them, and
refuses the phone (`changeOnComputer`, see [the remote protocol](remote-protocol.md#concepts)), whose
patch of the settings has no field for them.

The overview draws the same [pictures](design-system.md#pictures) as the desktop's, from the computer's
[scene](remote-protocol.md#scene): the work that runs as a task in the [picture of its function](design-system.md#the-pictures-of-the-functions),
which the kind of task chooses and the phone does not (an installation has its stages under it), and the map of what is in use or the lists,
which the phone chooses between and keeps. A saved `activity`, the choice of an older phone, is ignored and no longer written. A
finger turns a picture sideways only, so that a swipe up or down on it scrolls the page. A computer with an
older vfox+ answers no scene, and the overview then has the rows of the tasks and the lists alone; one that says only the
installations (no `doing`) has the conveyor, as before.

The overview lists the [notices](#notices) that are new, as the desktop does: with the button that marks each as read, the one
that marks every one, and the way to the page of all of them, which opens above the tabs and which the back key and Escape close;
a badge on the Overview tab counts the notices that are new. It lists the [terminals](#terminals) of the computer too. The page of the
[SDKs of the system](#sdks-of-the-system), which a notice opens, is opened by the icon `detect` of the toolchain as well. A computer that
is older than the phone has no notices to give, and the section says so (`phoneNoticesOld`).

**Read only.** Where vfox is older than 1.1.1, the pages above the tabs that act on it (an SDK, its versions to download,
the plugin registry, a project, the SDKs of the system, the notices) have a banner (`environmentReadOnlyTitle`,
`environmentReadOnly`) with `installVfoxUpdate` where the computer can install vfox and `environmentUpgrade`, and the strip
of the environment offers one of the two. What would change vfox is left out or disabled: updating and removing plugins,
linking and installing by name, adding plugins, the tools of a project, linking the SDKs of the system, and the retry of a
task of that environment, which says `phoneErrReadOnly` instead. The versions to download can still be browsed. The options
of a plugin show the configuration of vfox disabled and no aliases, which a vfox that old cannot say; the variables, which
are those of vfox+, can still be changed.

**Older computers.** Without the feature `installCopy` in the [inventory](remote-protocol.md#inventory) no way to install a
copy is offered (the menu of a version, the install by name), as an older computer would install the version under its own
name; without `restoreClearedTasks`, clearing the finished tasks has no Undo. Without `ignoreFindings` no finding can be
ignored, and without `moveStorage` no row sends the person to the computer to move the installed versions.

**Searches that find nothing** offer the next step: the installed plugins `phoneFindInRegistry`, which opens the registry
searched for the same words; the registry `phoneAddFromSource`; the versions to download `phoneInstallNamed`, which opens
the install by name with what was searched, where that can be a version and vfox is not read only.

The places that say there is nothing say it the same way, with a status message (icon, title, and what to do next): the list of
tasks (`phoneNoTasks`, `phoneNoTasksNext`), a task or a log with no output (`taskNoOutput`), and a registry search that finds
nothing, which names the words searched for (`phoneNoPluginsFor`) and offers *Clear search* besides *Add from source*.

**Back** gives up the selected installs of the SDKs of the system first, and leaves the page the next time.

**Busy and optimistic.** Adding a plugin, updating one and updating all show a loading indicator while their task waits or
runs. The switches and dropdowns of the settings and the choice of a distribution show what was chosen at once and go back
where the computer refuses it; the list of the distribution before goes at once.

**Pairing another phone** (the dialog of *Pair a phone*): where the computer made no code it says why, with *Retry*; the
five minutes of a link are counted down (`phoneSetPairExpiresIn`), and a link that ran out is neither shown nor copied, but
says so (`phoneSetPairExpired`) with `webPairNew`. On the pairing page the keyboard's *Go* connects, *Pair again* confirms
the link on the clipboard at once, and a pairing goes on while the app is in the background.

**Screen readers** hear the buttons that copy a command named for what it is of (`phoneCopyCommandFor`), and an install
found on the computer named by its version and folder.

**About** has the version of the app (`aboutVersion`) above the licenses.

**Ignored findings.** The snack bar that offers to undo an ignoring gives way to `findingRestored` once the finding is shown
again from its row or its details.

Its components, colours, shapes and springs are the desktop's; see [the design system](design-system.md#phone-app).

## Pages of the gateway

Besides the web interface, the gateway ([architecture](architecture.md#the-gateway)) serves a few pages of its own: one for a browser
that is not paired with it, one that its pairing link opens, one for a browser that is paired, and one for each way that it refuses a
request. They are drawn in the
[design system](design-system.md#the-pages-of-the-gateway), in one language at a time ([how it is chosen](i18n.md#the-pages-of-the-gateway)),
and every one of them works without script. At the head of each is the mark of the application with the name of the gateway, and the
language: *English* and *简体中文* as a connected button group, each name in its own language and the language of the page filled.
The title of a page is its heading and the name of its tab, and the icon above it stands on a large shape.

| Page | Where | What it says and does |
| --- | --- | --- |
| Pair this browser | `/`, for a browser that is not paired | What the gateway is, and two rows: open the pairing link that the gateway printed (where to read it, and how to get another), and compare the certificate (the fingerprint of the gateway, with *Copy*). |
| Pair this browser? | `GET /auth/connect/<token>`, a pairing link of a browser that works | What the button does: it pairs the browser that shows the page with the gateway, which then shows the interface there, and the link works once and for five minutes; the certificate to compare, as on the page above; *Pair this browser* (a form that posts the link) and *Cancel*. Opening the link pairs nothing, so a preview of a link that was shared does not use it up. |
| Pair the gateway with a vfox+ | `/`, for a paired browser, when the gateway is paired with none | The field for the pairing link (and how to get one on the computer that runs vfox+) with *Pair*, and *Pair another browser*. |
| The session has ended | `/`, when the session of the gateway at its instance is gone | That the session at the address has ended; that the gateway renews its session while it runs, so it ended because vfox+ quit or started again, because the gateway could not reach it for a day, or because it was revoked under *Settings → Other devices → Paired devices*; and that it has to be paired again with a new link. The form, *Pair another browser* and *Forget this vfox+* follow. |
| Paired with vfox+ | `/`, when the gateway is paired with an instance | The address and *Open vfox+*, and a list: the trusted certificate (its fingerprint, with *Copy*; none where an authority signed it), *Pair another browser* (*Make link*), *Pair with another vfox+* (folds the form that pairs again: it opens on a press, and by itself when a link did not work) and *Forget this vfox+* (*Forget…*, which asks first). |
| Paired browsers | `/`, at the end of the three pages above | A caption, and a row for each browser that is paired with the gateway, the one that paired first first: its browser and system (or *Browser*), *This browser* on the one that asks, when it paired and last asked for something (*just now*, *5 minutes ago*, *2 hours ago*) and where from; *Sign out* (outlined) on this browser and *Revoke* (in the colour of a warning) on each other, each a form that posts at once; and a note that says what revoking ends. |
| Trust this vfox+? | the answer to `POST /gateway/connect` | The address, why its certificate has to be compared, the fingerprint (with *Copy*), the advice (the same: trust it; not the same: do not), *They are the same: trust and pair* and *Cancel*. A certificate that is not the one that was trusted for the address before is asked about with a warning and both fingerprints. |
| Pair another browser | the answer to `POST /gateway/invite` | The one-time link for another browser, which works once and for five minutes, with *Copy*, and a way back. |
| Forget this vfox+? | `GET /gateway/forget` | What happens: the gateway forgets the address, the session and the certificate; the browsers that are paired with it stay paired and show no interface until it is paired again; vfox+ is not told, and lists the gateway under *Paired devices* until it is revoked there or its session ends. *Forget* (a form that posts) and *Cancel*. The page changes nothing by itself. |

**What was refused.** A request that the gateway refuses is a page with the layout of the others: the status that says it, a title, why
and, where there is something to do, what to do, and a way back (*Back to the gateway*).

| Status | Title | When |
| --- | --- | --- |
| `403` | This pairing link does not work | A pairing link that is not valid, was used already or has expired. |
| `401` | This browser is not paired | A form of a browser that is not paired. |
| `403` | That request came from another site | A form whose origin is not the gateway's. |
| `413` | That is too much to send | A form of more than 8 KiB. |
| `408` | That took too long to send | A form whose body did not arrive in time. |
| `400` | The gateway could not read that | A form that cannot be read. |
| `404` | There is no such page | Any path that is none of the gateway's. |
| `405` | That address is for forms | The address of a form, asked for by a method that it does not take. |

What went wrong with the link that a person pasted (it is not a link of vfox+, the instance cannot be reached, it refused the link, its
certificate is not the one that was shown, …) is a banner at the head of the page of the gateway, whose field keeps what was pasted; it carries
the reason that the system gave, marked as English, and, for the address of the container itself, what to do. The routes of `/api/` answer
in JSON, as the instance's do, and the manifest in plain text: they are read by a program.

**Reading a page with a tool.** The body of a page says which it is, in no language: `data-page` is `intro`, `connect`, `home`, `trust`,
`invite`, `forget` or `error`, and `data-state` of the page `home` is `unpaired`, `ended` or `paired`. `vfxtool gateway-check`, `gateway-shots` and
`web-check` read the pages by them, by the button of the page of a pairing link (`form[action^="/auth/connect/"] button`), and by the form of
the pairing (`#link`, `form[action="/gateway/connect"] button`, the element with the role `alert`).

## Groups, plan, backup and the smaller tools

- **Groups** (Projects page): a section lists the groups; a group opens a dialog with its projects, Add project, Set version and Rename/Delete. A project belongs to one group, shown as a tag on its row; the row menu joins or leaves one (Alt+G makes a group). The section grows in as the first group is made and collapses out as the last is deleted; a group of the list, and in the dialog a project that joins or leaves, a version that the group keeps and the line that says that it has no project, grow in and collapse out too, on the springs of the [motion](design-system.md#motion). Setting a version queues one `vfox use --project` per project that can take it; the rest are named with the reason. Leaving, deleting and using have an Undo, and so has removing a project from the list, which puts it back in its place and in its group. An Undo that is pressed late, after the project was moved again (here or on another device), does nothing and says that the setting changed since; the Undo of a delete says why it cannot put the group back (a group of the name was made since); the Undo of a use leaves the projects whose version before was not read as they are and says which (`undoUnknown`), since putting back "nothing" would take away a version that may be there, and those whose version before was read and cannot be written back as it was, such as that of a `.tool-versions` which a use would not write back, and says which (`undoUnwritable`), and it leaves the projects that were changed since (their file no longer asks for the version that vfox wrote for the use, or cannot be read) as they are too, and says which (`undoChangedProjects`); the version that the group keeps is put back only while it still holds the one that the use set. The dialog of a group closes and says so when the group is gone. The icon buttons that every row has are named by what they do and the row (*Remove from group Alpha*), as a screen reader reads them one after another. Two projects of one name are told apart by the shortest part of their folders that differs (`app · a`, `app · b`; `state.NamesApart`, and `namesApart` in the web interface): in the menu that adds a project, in the messages that say that one joined, left or moved, in the list of those that a version change left out, and in the names of the buttons that take a project out, where a name that is alone in its group stays bare.
- **Plan** (Registry page, Alt+P; the same in the web interface and the phone app, where the computer works it out: `POST /api/plan`): type or pick `plugin[@version]`, choose where to use them, Preview. The preview is read-only and shows plugins, versions, what is put in effect, the variables, conflicts, what cannot be done and the commands. Apply queues them as one run, with Cancel, then Undo. The web interface and the phone app open it from the *Plan* button of the registry, which counts the plugins that the icon of a card picked (*Add to plan*), and from the command palette (*Preview a plan*); they say the same words as the desktop (`planTitle` and its keys), in a sheet and a dialog whose field and preview are two steps (*Preview* goes forward, *Back* returns, each as a [shared axis](design-system.md#motion)), and they say *N commands done.* with Undo once the tasks of the run have ended, whichever environment is shown by then, which they see in the list of the tasks that they read anyway (the phone also where the app was away as the run ended, and then once), so that nothing more is asked of the computer. The Undo of a plan takes back what its commands that succeeded did, the last first, and leaves as they are the commands whose effect the computer cannot tell (what was there before was not read, what a use replaced cannot be written back as it was, such as a version that a `.vfox.toml` or `.tool-versions` writes in part (`22`) or as an alias, an installation that added more than one version, what a use set that was changed since or that cannot be read any more, and then also the installation, or the plugin, of a version that such a use may still point at, a name that vfox does not take), since a wrong guess would take away what the person had. A use that wrote the very version that was there, such as one that a project asked for and that was not installed, is not one of them: there is nothing to take back but the `--unlink` that it left out, which is put back. It reads what a use set again before it puts anything back, so that it never writes over what came after (where a use of the same thing is queued or runs, what it is to write stands for that, and the Undo goes behind it where it is what the plan set); the desktop reads it off the main thread and says *Undoing…* (`undoRunning`) meanwhile. It names them with the reason (`planUndoSkipped`, `planUndoSkip`, `planUndoSkipUnknown`, `planUndoSkipUnwritable`, `planUndoSkipAmbiguous`, `planUndoSkipChanged`, `planUndoSkipUnread` and `planUndoSkipInUse`, and the words of vfox for the name), the first four of them and then *and N more* (`planUndoSkipMore`), so that the message is never taller than a window, in a snack bar that stays until it is dismissed, also where the others were taken back; an Undo that has nothing to take back says so (`planUndoneNothing`: the versions were there already, for one), and once an Undo has dealt with every command that succeeded, another is refused (`refusalPlanUndone`). Every uninstall, and every removal of a plugin, that the Undo queued checks again when its turn comes: where the version is then the global one, the plugin has a version installed (removing it takes them all), or a use of the run still points at it, the task fails without running anything (`not run: it is still in use`, or `not run: it could not be checked`).
- **Editor** (Settings, and Alt+E on a project): the command gets the folder as its last argument.
- **Backup** (Settings): Export writes the settings without secrets, devices or other environments, to a file that is replaced whole or not at all, so that an export over the last one is never left cut short. Import shows the changes first, in the words of the page of the settings (its titles, a colour as `#RRGGBB`, a switch as On or Off, a language by its own name), and adds, never removes. Apply imports onto the settings as they are at that moment, so that what another device changed while the dialog was open stays; the Undo is offered where the import could not be saved too, and does nothing, saying that the settings changed since, once they have.
- **What's new** (Settings, update row; in the web interface the version row of *About*, which grows in where the answer of the computer comes after the page was shown) shows the notes of the release.
- **Which**: where a shell would run another program than the version, the SDK page says which.
