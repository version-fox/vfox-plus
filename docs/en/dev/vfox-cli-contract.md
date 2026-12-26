# vfox CLI contract

> [简体中文](../../zh-CN/dev/vfox-cli-contract.md)

This document specifies how vfox-plus drives the vfox command
line tool: which commands it runs, in which environment, how it reads their
output and how it reports errors. It describes **vfox 1.1.1**; the captured
outputs are in [`shared/fixtures`](../../../shared/fixtures), together with the
expected parser results in `cases.json`.

The minimum supported vfox version is **1.1.1**: 1.1.0 adds the link, doctor,
alias, path.mode and install --use commands and the plugin Detect and
Fingerprint hooks, and 1.1.1 adds `current --json`, `doctor --ignore`,
`install --as`, `migrate`, `include-path`, `lib-path` and `github.baseUrl`,
refuses names and versions that would damage files, and switches versions on
uninstall without a shell hook. An earlier vfox is
[read only](environments.md#vfox-in-an-environment): the application lists what
it has and changes nothing with it.

## Running vfox

### Process

- Spawn the executable directly, with an argument vector. Never go through a
  shell, so that names and versions cannot be interpreted by it.
  In another environment than the computer, the command goes through a fixed shell script that
  passes the arguments on [as they are](environments.md#running-commands).
- Close standard input immediately. vfox detects that it does not run in a
  terminal and then never prompts; an open stdin would make an unexpected
  prompt hang. A command that changes something runs in a session of its own on
  Unix, so that nothing that it starts can ask in the terminal of the application,
  and [cancelling](#cancelling) ends all of it.
- Read standard output and standard error as UTF-8, replacing malformed bytes.
- Validate user-provided values before passing them: the names of plugins, and
  the aliases that plugins are added as, match `^[a-z][a-z0-9_-]*$` and have 64
  bytes at most (`core.IsValidPluginName`, which the profiles, their schema and the
  folders of the plugins that are read take too); versions (`core.IsValidVersion`, which the
  versions that a group remembers are held to as well) must not start with `-`, must not
  contain white space of any script (the no-break space and the vertical tab
  too), a control or format character (NUL, escape, a zero-width space), `@` or a character that a shell reads as more than
  a name (``$ ( ) & | ; < > ` ' " * ? ! [ ] { } #``), and must not be a path, that
  is, hold no `/` and no `\` and not be `.` or `..`; configuration keys are
  dot-separated identifiers.
  This prevents option injection such as a plugin called `--all`.
- vfox looks a plugin up by its name in lower case, so that a plugin that was added
  under a name with capitals is never found again
  ([version-fox/vfox#883](https://github.com/version-fox/vfox/issues/883)). vfox
  refuses a name that is not a letter followed by letters, digits, `_` and `-`;
  the application asks for that, in lower case, of whatever names a plugin: a name
  from the user, a profile or another device. A tool of a project file that is
  written with capitals is the plugin in lower case, as vfox reads it.
  Names of versions, linked ones and the aliases of versions among them, which
  vfox stores elsewhere, keep `^[A-Za-z0-9][A-Za-z0-9._+-]*$`.
- The name of a second copy of a version (`install --as`) is a name of a version
  that is not only digits and dots, which would read as a version number.
- A version must not be a path. vfox refuses one since 1.1.1
  ([version-fox/vfox#899](https://github.com/version-fox/vfox/issues/899): before,
  `testsdk = "x/../../../../Documents"` in a `.vfox.toml` that came from anyone
  deleted the user's `Documents`), and the application hands no such version to
  vfox either, wherever it comes from: a project, a profile (whose shorthands may
  not be paths either), another device or a field that the user fills in. The
  versions that a plugin's own `PreInstall` hook resolves a name to are for vfox
  to check.

### Environment

Start from the environment of the GUI, then:

| Variable                                                  | Action      | Why                                                                                                                                  |
| --------------------------------------------------------- | ----------- | ------------------------------------------------------------------------------------------------------------------------------------ |
| `__VFOX_SHELL`, `__VFOX_PID`, `__VFOX_CURTMPPATH`, `__VFOX_INITIALIZED` | remove      | Set by an activated shell. A GUI started from such a terminal would otherwise act on that terminal's session scope.                   |
| user-defined variables (`extraEnvironment` setting)      | add         | Download mirrors such as `VFOX_NODEJS_MIRROR` live in shell profiles, which desktop launchers do not read.                           |
| `NO_COLOR`                                                | set to `1`  | Disables colours in most output (<https://no-color.org>).                                                                             |
| `__VFOX_SHELL`                                            | set to `bash`, for `vfox use` | See [Selecting a version](#selecting-a-version).                                                                                      |

Everything else passes through, including `VFOX_HOME`: when it is set, vfox
keeps plugins, caches and its configuration in that shared directory rather than
in `~/.vfox`.

Windows takes the names of variables in any case, and so does the application
where it puts the environment together: a variable of the extra environment called
`PATH` replaces the `Path` of the application, and the session variables are
removed whatever their case. No process therefore gets two variables that differ in
case alone, of which Windows would keep whichever came last; on the other systems
they are different variables and all pass. The variables reach a process in the
order of their names, so that the same environment is always the same list.

The home folder, where vfox keeps `.vfox`, is `%USERPROFILE%` on Windows, whatever
`HOME` says (some shells of MSYS set it), and `$HOME` on the other systems. One
lookup serves for the folder of the installed plugins that the application reads,
the temporary folder of vfox that plugin files are copied into, the configuration
of ssh and where a chooser starts.

### Working directory

vfox reads the *project* configuration (`.vfox.toml`, and legacy files such as
`.nvmrc` when enabled) from its working directory, without looking at parent
directories. Run every command that is not about a project in a directory that
cannot contain such files: **the filesystem root** (`/` on Unix, the system
drive root such as `C:\` on Windows). Do not use the home
directory: users of asdf often have a `~/.tool-versions`.

Commands for a project scope run in the project directory.

### Session directories

Every vfox invocation creates `<home>/.vfox/tmp/<yyyymmdd>-<pid>` (`~/.vfox/tmp`
on Unix, `%USERPROFILE%/.vfox/tmp` on Windows), where `<pid>` is
the PID of its parent process. Because the GUI spawns vfox directly, all
invocations share one directory per day; vfox removes stale ones itself.

## Output conventions

- Errors returned by a command are printed with exit code 1 to **standard
  error**. What a command prints before it fails, such as the reason why an
  installation failed, stays on standard output.
- Usage errors (`cli.Exit`) are printed to **standard error**, with exit code 1.
- The download progress bar is printed to **standard error**. It ignores
  `NO_COLOR`, contains ANSI colour codes and redraws itself with carriage
  returns: `\rDownloading...  42% [====>     ] (1.2 MB/s) [3s:4s]\r      \r`.
- Tree and status characters are UTF-8 (`├ └ │ ─ ┬ ✓ ✗ —`).

Parsers therefore:

1. strip ANSI escape sequences (CSI, OSC and two-byte escapes) even with
   `NO_COLOR`;
2. split lines on `\n` **and** on a lone `\r`;
3. skip every line they do not recognise instead of failing.

### Errors

The message shown to the user for a failed command (exit code ≠ 0) is computed
from its output:

1. Take the meaningful lines of standard output followed by those of standard
   error: non-blank and not a download progress line.
2. Use the last line, unless it is the generic trailer `failed to install …`
   and there is a line before it, which is then more specific
   (`failed to download maven@3.9.16 file, err:unexpected EOF`). Since vfox
   1.0.13 the trailer is on standard error and that line on standard output.
3. If no line is left, report the exit code.

An error that a hook of a plugin raises is printed with a Lua traceback:

```text
plugin [PreInstall] method error: ~/.vfox/plugin/java/hooks/pre_install.lua:42: No JDK found for 99-tem on linux/amd64. …
stack traceback:
	[G]: in function 'error'
	~/.vfox/plugin/java/hooks/pre_install.lua:42: in main chunk
	[G]: ?
```

so that rule 1 also leaves out the `stack traceback:` line and the tab-indented lines
after it, and the file and the line number of `plugin [<hook>] method error:` are
dropped: what remains is the sentence of the plugin, `No JDK found for 99-tem …`,
instead of `[G]: ?`. This matters for installing by name, where a typo is the
plugin's to report. Fixture: `install-plugin-error`.

If the executable cannot be started at all, report vfox as missing.

## Queries

Queries are read-only and may run concurrently.

A query ends after two minutes, with what vfox started, as a cancelled command
does (see [Cancelling](#cancelling)), and the interfaces then say that vfox did
not answer (`vfox.TimeoutError`). Two minutes are four answers of the network as
long as vfox waits for one by default, 30 s (`plugin.http.timeout`, for the
connection, the headers and the whole answer of each request that a plugin
makes): enough for a search that fetches several lists over a slow network, and
for a doctor or a detection of a machine with many SDKs. The setting has no upper
bound, so a query that reaches the two minutes asks vfox for it (`vfox config
plugin.http.timeout`) and goes on until four times the setting where a person
made it longer: with `2m`, a search may take eight minutes. A query that answers
in time asks nothing, and one whose launch configuration sets a deadline of its
own (`QueryTimeout`) keeps it. vfox reads its registry (`vfox available`) with no
limit of its own, so the deadline is what ends a connection that stalls there. A
task is not a query: an installation, which downloads for as long as
`plugin.http.downloadTimeout` lets it (30 minutes by default) and builds what its
plugin builds, has no deadline, and ends when vfox ends or the task is cancelled.
A query that nobody waits for any more ends at once:
that of the installed SDKs, of the registry, of the doctor or of a project, when
a newer load replaces it (a project is read again after every task that
finishes) or when its environment changed or is gone. In another environment the
program that reaches into it (`ssh`,
`wsl.exe`, `docker`) is ended; what it runs inside may run on until it ends by
itself, since neither `wsl.exe` nor `docker` passes a signal on.

### Version

```console
$ vfox --version
vfox version 1.1.1
```

The version is the first `\d+.\d+.\d+…` token. Fixture: `version`.

### Installed SDKs: `vfox list` and `vfox current`

Both commands are run; their results are merged by plugin name.

```console
$ vfox list
All installed sdk versions
├─┬maven
│ ├──3.9.16
│ └──3.8.9
├──mvn2
└─┬nodejs
  ├──24.11.1
  └──22.21.0
```

Lines matching `^([│ ]*)[├└]─[─┬](.+)$` are items; the length of the first
group divided by two is the depth. Depth 0 is a plugin (a leaf `├──name` is a
plugin without versions), depth 1 a version of the last plugin. Since vfox
1.1.0 a version carries its link and alias annotations, which are left out:
`17-system (linked → /usr/lib/jvm/java-17) [alias: j17]` parses as
`17-system`, and a second copy of a version carries the version that it holds,
`3.12-db (3.12.7)`, which parses as `3.12-db`. Order is preserved. When no plugin is installed, `vfox list` fails with
`you don't have any sdk installed yet` while `vfox current` prints nothing; this
is an empty result, not an error. Fixtures: `list`, `list-empty`.

```console
$ vfox current
maven -> 3.9.16
mvn2 -> N/A
nodejs -> 24.11.1
```

Each line is `<name> -> <version>` or `<name> -> N/A`. Where a version is asked
for and not installed, vfox says why, as in
`ninja -> N/A (1.11.1 in project scope, not installed)`; the application reads
the version and the scope from it. In the root of the file system only the global
settings ask for versions, so that such a line names a global version that is not
installed, which the application shows and offers to install. vfox 1.0.x prefixes
the version with a `v`, which the application strips again for a vfox older than
1.1.0 only (it knows the version from the check); since 1.1.0 vfox prints the
stored name verbatim, so that a linked
version that is called `v9.9.9` is `v9.9.9` in `vfox current` as in `vfox list`,
and is the current one. `vfox current <sdk>` prints `-> <version>` for one
plugin.
`vfox current` reflects the scope chain global < session < project, which is
why it must run in `/`. Fixtures: `current`, `current-unset`, `current-empty`,
`current-missing`.

### What a project asks for: `vfox current --json`

```console
$ vfox current --json
{
  "sdks": [
    {"sdk": "maven", "required": "9.9.9", "scope": "global", "installed": false, "active": null},
    {"sdk": "nodejs", "required": "24.11.1", "scope": "global", "installed": true, "active": "24.11.1"}
  ]
}
```

Every added plugin is listed: `required` is the version that the settings ask for
first (project, then session, then global) and `scope` where it is set,
`installed` whether it is installed, and `active` the version that vfox puts on
`PATH`, which is not `required` where that is not installed. The application runs
it in the folder of a project (see [Projects](#projects)) for a vfox it knows to
be 1.1.1 or newer, and reads the lines of `vfox current` otherwise. Fixtures:
`current-json`, `current-json-missing`.

### Plugin information

```console
$ vfox info nodejs --format '{{.Name}}{{"\x1f"}}{{.Version}}{{"\x1f"}}{{.Homepage}}{{"\x1f"}}{{.InstallPath}}{{"\x1f"}}{{.Description}}'
```

The Go template separates the fields with the ASCII unit separator `0x1F`, which
cannot occur in them. The description is the last field and may contain line
breaks; join any further fields back into it. Fixtures: `info`, `info-unknown`.

`vfox info <name>@<version>` prints the installation directory of a version, or
`notfound`. Fixtures: `info-version-path`, `info-version-not-installed`.

`vfox info --json <name>[@<version>]` answers a JSON object with at least
`name`, `version`, `installed`, `origin` (`installed` or `linked`), `target`
(the linked directory, empty for installs) and `home` (the runtime directory,
for example `JAVA_HOME`). The GUI reads `origin` and `target` to tell linked
versions apart. Fixture: `info-json`.

### Installable versions

```console
$ vfox search nodejs
Available versions:
 - 26.12.0 [npm 11.20.0]
 - 24.22.0 (LTS) [npm 11.19.1]
 - 3.9.16 (installed)
```

Because standard output is not a terminal, vfox prints the plain list instead of
the interactive picker. Each entry starts with ` - ` and has the form
`<version>[ (<note>)][ [<tool> <version>,…]][ (installed)]`, parsed from the
right: the `(installed)` suffix, then the bracketed additions (comma-separated,
each `<tool> <version>`, the version may be empty), then a parenthesised note.
The version is the first token. Fixtures: `search-maven`,
`search-maven-installed`, `search-nodejs`, `search-unknown`.

The installed state of a version should be taken from `vfox list` rather than
from `(installed)`, so that it stays current without searching again. A search
may take seconds, because plugins fetch the list from the network unless vfox
has it cached (`cache.availableHookDuration`).

#### Search arguments

```console
$ vfox search java
$ vfox search java tem
$ vfox search java all
```

Whatever follows the plugin name is handed to the plugin's `Available` hook as
`ctx.args`; most plugins ignore it, but vfox-java takes the short or the long name
of a distribution (`tem`, `temurin`), or `all`, and lists that distribution
instead of OpenJDK from jdk.java.net, which is what it lists without an argument
(on Linux for loong64 `loongnix`, `lnxabi1` and `lnxabi2`). vfox caches the answer
once per list of arguments. The application passes one argument, taken from the
choices of the [profile](architecture.md#plugin-profiles) of the plugin, and none for the
default. Each argument is checked: not empty, not starting
with `-`, without whitespace or control characters. The list of `java all` has 2,683
entries, the notes have the forms `LTS`, `JavaFX` and `LTS, JavaFX`, and the
version names carry the distribution: `21.0.12.1+1-tem`, `25.0.4+9-librca-fx`.
Fixtures: `search-java`, `search-java-tem`, `search-java-all`, `search-flutter`
(whose notes are channels, with `[dart <version>]` as the bundled tool, an empty
`[dart ]` for the oldest releases, and `(OpenHarmony)` for the builds of the fork).

### Plugin registry

```console
$ vfox available
AVAILABLE PLUGINS

  bun                 ✗  https://github.com/arfaWong/vfox-bun
  nodejs              ✓  https://github.com/version-fox/vfox-nodejs

  Use 'vfox add <plugin>' to install
```

Entries match `^\s+(\S+)\s+([✓✗])\s+(\S+)\s*$`: name, official (✓) and
homepage. Fixture: `available`.

### Configuration

```console
$ vfox config --list
plugin.http.timeout = 0s
proxy.url =
proxy.enable = false
…
```

Each line is `<key> = <value>`; the value may be empty. Unknown keys must be
shown and editable as text, so that the GUI keeps working when vfox adds
settings. settings. The keys of vfox 1.1.1:

| Key                           | Type                                  | Notes                                             |
| ----------------------------- | ------------------------------------- | ------------------------------------------------- |
| `proxy.enable`                | `true` / `false`                      |                                                   |
| `proxy.url`                   | URL                                   |                                                   |
| `registry.address`            | URL                                   | Empty means the official registry.               |
| `storage.sdkPath`             | directory                             | Must exist and be writable.                      |
| `legacyVersionFile.enable`    | `true` / `false`                      | `.nvmrc`, `.node-version`, `.sdkmanrc`, `gradle/wrapper/gradle-wrapper.properties`, … |
| `legacyVersionFile.strategy`  | `specified` / `latest_installed` / `latest_available` |                                  |
| `cache.availableHookDuration` | duration (`12h`), `-1` forever, `0` off |                                                |
| `plugin.http.timeout`         | duration, `0s` = default (30 s)       |                                                   |
| `plugin.http.downloadTimeout` | duration, `0s` = default (30 min)     |                                                   |
| `gitignore.enable`            | `true` / `false`                      | Adds `.vfox/` to `.gitignore` for project scopes. |
| `diagnostics.onUse`           | `true` / `false`                      | Warn about shadowed and drifted SDKs on `vfox use`. |
| `diagnostics.ignore`          | list, for example `[]`                | Finding IDs not to report.                        |
| `github.baseUrl`              | URL                                   | A mirror of GitHub for `vfox upgrade` and the downloads of plugins, which are not checked; empty is GitHub itself. |
| `path.mode`                   | `legacy` / `baseline` / `aggressive`  | `baseline` is the default since 1.1.0; see [PATH order](#path-order). |
| `path.preserve`               | list of directories                   | Directories that stay in front with `baseline` and `aggressive`. |
| `aliases`                     | map, for example `map[]`              | Version aliases; edited through `vfox alias`, not by hand. |

`vfox config <key> <value>` sets a value and `vfox config --unset <key>` resets
it. Since 1.1.0 vfox writes only the key it sets, keeping comments and the
other keys untouched. Invalid values fail with vfox's message, for example
`cache.availableHookDuration: time: invalid duration "notaduration"` (fixture
`config-set-invalid-duration`). Setting a section, a list or a table as a key
fails (`aliases holds a list or a table, which cannot be set from the command
line: edit …`), so that `diagnostics.ignore`, `path.preserve` and `aliases` can
only be reset: the parser marks them as lists (as every value printed as `[…]`
or `map[…]`), and an interface offers no field for them. Unsetting a missing key
succeeds without rewriting the file. An unknown key is **silently accepted**
(exit code 0), so only offer keys that `--list` printed. Fixtures:
`config-list`, `config-set`, `config-get`.

### Health, aliases and linked versions

```console
$ vfox doctor --json
{"ok": true, "findings": []}
$ vfox alias list
java@j17 -> java@17.0.9-tem
```

`vfox doctor [--json] [<sdk>[@<version>]]` checks vfox and the installed SDKs.
The human output says `No problems found.` or `Found … errors, … warnings and …
notices.` with a `fix:` per finding; `--json` answers
`{"ok": bool, "findings": [{id, severity, sdk, version, message, detail, hints,
fix, ignored}]}` (`sdk`, `version`, `detail`, `hints`, `fix` and `ignored` are
left out when empty) and exits 1 only on unignored errors, with the report on
standard output all the same. The application therefore reads the report whether
vfox exits with 0 or 1; another exit code, or 1 without a report, is a failure.
`--adopt` only writes the receipts that are missing (of versions from before
vfox kept receipts), so that drift can be detected later.

The findings of vfox 1.1.1, with the facts of `detail`, and what the
application can do about each (`vfox.DoctorFinding.Action`, the same in every
interface):

| ID | Severity | `detail` | `fix` | Action |
| --- | --- | --- | --- | --- |
| `sdk.drift` | `warn` installed, `info` linked | each changed fact: `{"head": "<was> -> <now>"}` (`<now>` empty where the plugin cannot read it) | `vfox install --reinstall <sdk>@<version>`; none for a linked one, which vfox does not own | reinstall; none for a linked one |
| `sdk.no-receipt` | `info` | | `vfox doctor --adopt <sdk>@<version>` | adopt |
| `sdk.fingerprint-failed` | `warn` | | | none |
| `sdk.link-dangling` | `error` | `{"target": "<folder>"}` | `vfox uninstall <sdk>@<version>` | unlink |
| `sdk.payload-empty` | `error`, or `warn` where the folders are there | `{"directories": "…"}` | `vfox install --reinstall …` for an installed one that has none of its commands; none otherwise | reinstall with that fix; none |
| `sdk.envkeys-failed` | `error` | | | none |
| `sdk.install-interrupted` | `warn` | | `vfox install <sdk>@<version>` | install |
| `sdk.plugin-missing` | `warn` | | `vfox add <sdk>` | add the plugin |
| `plugin.incompatible` | `warn` | | `vfox upgrade` | none: vfox is upgraded the way it was installed |
| `alias.dangling` | `warn` | | `vfox alias unset <sdk> <alias>` | remove the alias |
| `path.shadowed` | `warn`, or `info` where kept in front on purpose | `directory`, `commands`, `winner`, `source` | | none |
| `path.unusable` | `error` or `warn` | `path` | | none |

Only the plugins with a `Fingerprint` hook can drift: vfox-flutter records the
commit of the checkout (`head`), which `flutter upgrade` moves, and
vfox-gradle the launcher jar (`launcher`). vfox removes the old copy before it
reinstalls a version, so a reinstall whose download fails leaves no version; the
interfaces say so before. `diagnostics.ignore` silences a finding, which is then
`ignored`. `vfox doctor --ignore <id>[:<sdk>[@<version>]]` does the same for one
run; the application keeps the findings that a person ignores in its own
settings, per environment, in the same form, and applies them to the report
itself, so that ignoring and taking it back show at once.

The application asks for the report when the overview shows it, and again, if it
did, after a task, a change of the vfox executable or of its configuration, on a
refresh, and when a window that gets the focus or a resumed application finds it
older than it wants. It never asks a vfox that is too old.

The application runs vfox outside of an activated shell (see
[Environment](#environment)), so vfox always finds `path.not-activated`: an
`error` with exit code 1 on Linux and macOS, a `warn` on Windows. It describes
the process that asks, not the terminals of the person, to whom the overview
shows the activation line. The application leaves it out and works `ok` out
again from the findings that are left. Fixtures: `doctor` and `doctor-json` (in
an activated shell), `doctor-json-not-activated` (as the application runs it).
CI runs the check with the real vfox on Linux, macOS and Windows
([`activation_integration_test.go`](../../../mygo/core/vfox/activation_integration_test.go)).

`vfox alias list [<sdk>]` prints `<sdk>@<alias> -> <sdk>@<version>` per line,
or `No aliases defined. …` when there are none. `vfox alias set <sdk> <alias>
<version>` names an installed version and `vfox alias unset <sdk> <alias>`
removes it; aliases work wherever a version does (`use`, `uninstall`, `info`)
and are never written to `.vfox.toml`. Fixture: `alias-list`.

`vfox list` marks linked versions (`17-system (linked → /opt/jdk)`) and their
aliases (`[alias: j17]`); the parser keeps only the version name.
`vfox info --json` tells them apart with `origin` and `target`.

### Projects

A project is a folder with a `.vfox.toml` (or a `vfox.toml`, which vfox reads where there is no
`.vfox.toml`), whose `[tools]` names the version of each plugin, as a string or as a table with a
`version`. Of two names that differ in the case alone, vfox and the application take the one in lower
case:

```toml
[tools]
nodejs = "24.11.1"
java = { version = "21-tem" }
```

The application reads the file, at most 256 KiB, with a TOML parser as vfox does, and then asks vfox
what is in effect there. The file may come from anyone, and the parser takes time in proportion to the
square of how deep a table nests (BurntSushi/toml v1.6.0, which vfox uses too: inline tables 2,000 deep
in 8 KB take 0.3 s, in 32 KB 5 s, and a key of 40,000 segments, which has no bracket, takes more than
fourteen minutes; [version-fox/vfox#907](https://github.com/version-fox/vfox/issues/907)). So a file
that nests deeper than 32 levels is not parsed, and vfox is not asked about its project, which the
interfaces show as unreadable, with the line. A level is a segment of the header of a table, a segment
of a key (`a.b.c` has three) and each `[` and `{` that is open; a project file has three at most. The
limit leaves ten times that, and is a quarter of the 128 levels beyond which the master of the parser
refuses a table, a limit that no release has yet. What it lets a file cost is measured by
`BenchmarkReadingTheDeepestProjectFile`: a file of 256 KiB whose every line nests as deep as the limit lets
it. The dearest, keys of 31 segments that share a prefix, takes 0.48 s to read, against 0.06 s for a file of
the same size that does not nest (the median of five runs on a Ryzen 7 7840HS that was busy); the cost
grows about as the limit does, 0.23 s at 16 levels, 0.73 s at 64 and 1.6 s at 128, so a lower limit would
save a quarter of a second on a file that someone made to be slow, and refuse more of what vfox reads. What
the application asks vfox is `vfox current --json`, run in the folder (or `vfox current` for an older
vfox), which says for each plugin the version that is asked for, whether it is installed and which one is
in effect. A version that is not installed, or written in part (`21`) or as an alias, which vfox does not
resolve there, is missing, and another one, such as the global one, may be in effect instead. vfox 1.1.1
also reads the version files of the project, such as `.nvmrc`, for the plugins that the project file does
not name: the application shows those too, and offers no removal of them from the project, since they
are not in its project file.

A folder with a `.tool-versions` and no project file of vfox is the exception: any vfox command that reads
it writes a `.vfox.toml` beside it, which then counts instead of it. The application therefore reads that
file itself, as vfox does (a name and a version on each line, `#` starting a comment, lines with several
versions left out), takes what is installed and in effect globally for what is in effect there, and runs no
vfox in the folder; other version files beside it, such as `.nvmrc`, are not read there. A `.tool-versions`
without a line that names one tool and one version is left to vfox, which then writes nothing. For a missing tool the
application offers the installed versions that the written version names in part or by an alias (`21`
names `21.0.8`), to use in the project; without any, `vfox install --yes <plugin>@<version>`, which
adds a missing plugin first. It never runs `vfox install --all`. A missing tool whose plugin name or
version vfox may not be asked for ([Process](#process)) is not installed: the interfaces say why
instead of offering to install it.

A `vfox use --project` in a folder with only a `.tool-versions` writes that `.vfox.toml`. The
`.tool-versions` stays, but vfox reads it no more, also once the `.vfox.toml` names no tool: a plugin that
is taken out (`vfox unuse --project`) does not get back what the `.tool-versions` asked for. So the undo of
a use, in a [group](ui-spec.md#confirmations-and-dialogs) or in a plan, puts that version back with `vfox use --project`,
and only where that writes it as it was written, which is the name of an installed version: vfox writes
what a name stands for (`22` as `22.21.0`, an alias as what it names, `latest` as what it finds) and
refuses a name that no installed version stands for. Where it would not, the project is left as it is and
the undo says so; it never takes the plugin out. The same holds for what a `.vfox.toml` or `vfox.toml` asks
for and vfox does not have in effect there, such as a version that someone wrote in part by hand: a plan uses
it, although its name matches, and the undo of that use writes no other version in its place. Where the use
wrote the very name that was there, as that of a version that was not installed yet does, there is nothing to
put back but the `--unlink` that the use left out. A version that no command carries (`22.*`) is named with
why. The other version files, such as `.nvmrc`, lose nothing: vfox reads them again once the plugin is out
of the `.vfox.toml`. For the same reason, the undo of a use in a group compares the project file with what
vfox wrote there for the use, which the application reads right after the task succeeds, and not with the
name that was asked for.

### SDKs on the machine

What is already on the machine is listed, without linking anything, by `vfox link --detect <sdk>`
without `--yes`, which exits with 1 since nobody can confirm it:

```console
$ vfox link --detect java
Skipping 17.0.12: /opt/jdk-17 is already linked as 17-system
Skipping 21.0.12.1+1-tem: a version of that name is already installed
Found:
  java@21.0.4-ms  /opt/jdk-21  (Microsoft JDK (LTS))
Use the -y flag to link what was found in non-interactive environments
```

The last line goes to standard error, the others to standard output. The `Detect` hooks of the plugins
find the installs; vfox leaves out, with a `Skipping` line before `Found:`, those that it knows:

| Line | Reason |
| --- | --- |
| `Skipping <name>: a version of that name is already installed` | installed |
| `Skipping <name>: <path> is already linked as <version>` | linked |
| `Skipping <name>: an alias of that name already points to <version>` | alias |

Each install that is offered is `<sdk>@<name>` (vfox writes the name of the SDK in lower case), two
spaces, the path, which may hold spaces and parentheses, and optionally two spaces and a note in
parentheses. Without anything new vfox says `No new <sdk> installations found.` and exits with 0; with
`Skipping` lines before it, too. A plugin without the `Detect` hook says
`<sdk>: the plugin cannot detect SDKs installed elsewhere` and exits with 1. The names that the plugins
of the organisation return are names that vfox takes (`^[A-Za-z0-9][A-Za-z0-9._+-]*$`, not `latest`), but a
plugin may return any text, such as `1.0 beta` or `17.0.2 (Oracle)`, which the application shows as it is
and does not link under (see below). The plugins of the
version-fox organisation that have the hook are vfox-clang, vfox-cmake, vfox-dart, vfox-deno,
vfox-dotnet, vfox-elixir, vfox-erlang, vfox-etcd, vfox-flutter, vfox-golang, vfox-gradle, vfox-groovy,
vfox-java, vfox-kotlin, vfox-maven, vfox-nodejs, vfox-php, vfox-python, vfox-scala and vfox-zig.
Fixtures: `detect-system-*`.

One find is linked with `vfox link <sdk>@<name> <path>`, with the name the person chooses, which may
differ from the one that was found. vfox refuses a name of an installed version, a linked one without
`--force`, and one that an alias of the plugin has. The application checks the name against `vfox alias
list <sdk>` and the installed versions first, to say why in the language of the person.

The application looks with every plugin that is added and may have the hook (a plugin whose files show
none is not run), a few at once, and keeps what it found until a task, vfox or its configuration change
it. It also looks for the commands that the [profiles](profiles.md#the-format) name (`commands`) on
the PATH of the environment, to suggest the plugins that are not added: on the computer in the folders
of PATH, in another environment with one shell script. It leaves out the files below `.vfox` and
`.version-fox`, which vfox puts on PATH, on Windows the aliases of `Microsoft\WindowsApps`, which open
the Store, on macOS the `java` and `javac` stand-ins without any JDK, and in a distribution of WSL the
programs of the Windows drives.

The plugins find only what they know of, and only once they are added. So the application also looks,
without running anything, in the places that the profiles name for each plugin
([installs](profiles.md#installs)), such as those of nvm, fnm, Volta, SDKMAN!, asdf, mise, pyenv,
conda, Homebrew, apt, Scoop and the installers of Windows and macOS (`mygo/core/installs`): on the
computer with the file system, in another environment with one shell script (`env.FindInstalls`, one
run for forty places), whose drives of Windows in a distribution of WSL it leaves out. An install is
a folder that holds a program of its rule; its version is read from its name, from a file or file
names in it, or from the database of dpkg. What leads to the same folder, such as a link of
`update-alternatives` or `current` of SDKMAN!, is one install, and what vfox manages is left out.
By SDK, the application shows these installs together with what the plugins detect (a plugin's name
for an install comes first) and, for a plugin that is not added, its commands on the PATH:

- An install whose folder a linked version names already is left out.
- A folder that holds other programs besides the SDK, such as `/usr`, `/usr/local`,
  `/opt/homebrew`, the home folder or a shim folder of Windows, is shown but not offered to be
  linked, since vfox would put all of its programs first on the PATH.
- Linking proposes a name that no installed version has: the name of the plugin, or the version, then
  `<version>-<source>`, and `system` without a version, or with a version that no name that vfox takes
  can be made of, then `<source>` and `<source>-2`. There is always one. The name is checked against the
  aliases as above.
- For a plugin that is not added, the application adds it with `vfox add <name>` and then links.

CI looks for the SDKs that other tools installed on its runners on Linux, macOS and Windows, which
come with several, such as their JDKs and Python or CMake, .NET and Node.js, and fails when it misses
one of those (see [`machine_integration_test.go`](../../../mygo/core/installs/machine_integration_test.go)).

### PATH order

`path.mode` decides what stays in front of the vfox directories: `legacy` keeps
everything (the behaviour before 1.1.0), `baseline` (the default since 1.1.0)
keeps only what was added after activation, and `aggressive` keeps only
`VIRTUAL_ENV`, `CONDA_PREFIX` and `path.preserve`. When `node` or `java` is not
the one just selected, `vfox doctor` reports `path.shadowed` with the plugin
`shadowHints` explaining the other manager.

## Commands

State-changing commands run through the task queue, one at a time in each
[environment](environments.md), with their output streamed to the user. Before a command that takes a value away
starts, the application reads that value itself under the same locks: the current global version for a global `unuse`,
the alias target for `alias unset`, and the version in the project file for a project `unuse`. An Undo writes that
read value back, not one that a client still shows from before a terminal changed it (see `taken` in the protocol).

| Operation        | Command line                                         | Working directory | Notes |
| ---------------- | ---------------------------------------------------- | ----------------- | ----- |
| Install          | `vfox install --yes <name>@<version>`                | `/`               | Progress on standard error. Without a version vfox fails (`install-without-version`). The version may be any name the plugin resolves, see [Names that the plugin resolves](#names-that-the-plugin-resolves). |
| Install and use  | `vfox install --yes --use <name>@<version>`          | `/`               | Like Install, then switches to it in the session scope like `vfox use`. Needs `__VFOX_SHELL` for the switch; without one the install succeeds and the switch fails. |
| Reinstall        | `vfox install --yes --reinstall <name>@<version>`    | `/`               | Replaces an installed version with a fresh copy, for drifted SDKs (`flutter upgrade` moved it in place). Refuses linked versions. |
| Uninstall        | `vfox uninstall <name>@<version>`                    | `/`               | Accepts a leading `v` (`v24.11.1`). Uninstalling the current version makes vfox switch to another installed one, and removes aliases that point at it. vfox refuses to uninstall where the global `.vfox.toml` cannot be read. |
| Install a copy   | `vfox install --yes --as <as> <name>@<version>`      | `/`               | A second installation of the version under `<as>`, which is used, aliased and uninstalled by that name; see [Process](#process) for the names. With `--use` it is switched to. |
| Move versions    | `vfox migrate <path>`                                | `/`               | Moves the installed versions and sets `storage.sdkPath`; see [Where the versions are](#where-the-versions-are). |
| Include and lib  | `vfox include-path <name>@<version>`, `vfox lib-path <name>@<version>` | `/` | Print one directory, only for a plugin with the `Paths` hook; otherwise they fail with `… has no include directory: the plugin does not report one`. |
| Use (global)     | `vfox use --global <name>@<version>`                 | `/`               | Needs `__VFOX_SHELL`, see below. Aliases work as versions (`java@j17`). Prints shadow and drift warnings (disable with `diagnostics.onUse false`). |
| Use (project)    | `vfox use --project [--unlink] <name>@<version>`     | project directory | Writes `.vfox.toml`; `--unlink` records `unlink = true` and does not make a symlink. Without it, links `.vfox/sdks` and may edit `.gitignore`. |
| Stop using       | `vfox unuse --global <name>`                         | `/`               | |
| Remove from project | `vfox unuse --project <name>`                     | project directory | Takes the tool out of `.vfox.toml`, and its link out of `.vfox/sdks`. |
| Link             | `vfox link <name>@<version> <path>`                  | `/`               | Uses the SDK at `path` (its `bin` directory) as `version`; `--force` repoints a linked version. Uninstalling removes the link only. |
| Link detect      | `vfox link --detect <name> [--yes]`                  | `/`               | Lets the `Detect` hook of the plugin find [SDKs on the machine](#sdks-on-the-machine) and links them; `-y` links everything without asking. |
| Alias set        | `vfox alias set <sdk> <alias> <version>`             | `/`               | Names an installed version, for example `java@j17`. |
| Alias unset      | `vfox alias unset <sdk> <alias>`                     | `/`               | Removes the alias. |
| Doctor adopt     | `vfox doctor --adopt [<sdk>[@<version>]]`            | `/`               | Writes the missing receipts of versions installed before vfox kept them, so that drift can be detected later. |
| Add plugin       | `vfox add <name>`                                    | `/`               | |
| Add from source  | `vfox add --source <url-or-path> [--alias <alias>] [<name>]` | `/`       | The name defaults to the plugin's own. Pass a copy of a local `.lua` file, see [the quirks](#known-quirks). |
| Remove plugin    | `vfox remove --yes <name>`                           | `/`               | Also deletes every installed version. Without `--yes` it fails (`remove-without-yes`). |
| Update plugin    | `vfox update <name>`                                 | `/`               | Falls back to the plugin `manifestUrl` when the registry misses it. |
| Update all       | `vfox update --all`                                  | `/`               | |

Options always precede the positional arguments.

### Where the versions are

vfox installs into `storage.sdkPath`, or else into `cache` in `VFOX_HOME` or in
its folder in the home. Changing the setting alone leaves the installed versions
behind, so the application moves them with `vfox migrate <path>`:

```console
$ vfox migrate /data/sdks
Migrated SDK install root and updated storage.sdkPath.
Retargeted global, current project, and session links. In other projects, rerun `vfox use` to relink.
```

vfox refuses while the old folder holds anything that it does not manage, while an
installation holds a lock, for a path that is the current one (`… is already the
install root`), and where `VFOX_HOME` is not the folder in the home and the
configuration of the user sets no `storage.sdkPath`. The new folder may hold other
files. While it moves, vfox keeps `.vfox-migrating-to`, a JSON object whose `dest`
is the new folder, in the old one: a move that was interrupted leaves it, vfox then
refuses to install and link there, and running `vfox migrate` with the same path
finishes it. The application reads that file to say so and to offer to finish.
Fixtures: `migrate`, `migrate-same`.

### Names that the plugin resolves

`<version>` is not only a name from the list of a search. The plugin's `PreInstall`
hook turns what it gets into a package, and the plugins of the version-fox
organisation understand more than a listed name: vfox-nodejs takes the start of a
release (`24`, `24.21`) and `latest`; vfox-flutter takes the channels `stable` and
`beta`, with an architecture suffix, and installs the release a channel points to
under the name of that release; vfox-java takes a version and a distribution
(`21-tem`, `temurin-21`, `21.0.8-tem`, `21-zulu-fx`) or an early-access build
(`28.ea-open`); vfox-gradle takes `latest` besides the listed releases;
vfox-golang takes `latest` and release candidates such as `1.27rc3`; vfox-python takes `latest`, a partial release such as `3.13` or `3.13t`, and the full name of a GraalPy release such as `graalpy-24.2.0`. vfox-maven takes `latest` besides the listed releases;
vfox-php takes `latest` (on Windows the thread-safe build of the newest release), the start of a release (`8`, `8.4`),
`-zts` names on Linux and macOS, such as `8.5.12-zts`, and `-nts` names on
Windows. vfox-dart takes the channels `stable`, `dev` and `beta`, which resolve to the newest version on that channel, and lists a version once for every channel it is published on, every one of those rows installing the same name; vfox-kotlin takes `latest`, which is the newest release, and the whole name of a release; vfox-dotnet takes a channel or a release (`8`, `8.0`, `8.0.34`) with an optional `-runtime` or `-aspnetcore` suffix, and an exact version for a preview such as `11.0.0-rc.3`; a channel and `latest` take the newest stable release, and a preview only when the channel has none; vfox-cmake takes `latest`, which is the newest release (a candidate is listed below its release), and the whole name of a release, never a line such as `3.31`. vfox-erlang takes the names of its list: a release such as `29.1.2`, and with `USE_PREBUILT_OTP` the same release numbers, with `OTP-29.1.2` also accepted; `latest` is the newest release in the list. A name that the list does not show is refused before the download, when the list can be read; if it cannot, the download decides. Two kinds are not checked: the branch names `master`, `maint` and `maint-<number>`, which are fetched from their branch addresses (a full source install of them was not checked), and, on macOS with `USE_PREBUILT_OTP` set, the names `master-latest`, `maint-latest` and `maint-<number>-latest` (vfox-erlang #39). Other names that end in `latest` are checked (#34). A prebuilt install is recorded as `29.1.2`, and `vfox exec` does not map `OTP-29.1.2` to it. `USE_PREBUILT_OTP` accepts seven Ubuntu releases, 14.04 to 26.04, and the Options tab offers 20.04, 22.04 and 24.04. vfox-clang takes `latest`, the version its list marks as latest. vfox-deno takes `latest` and a line such as `2` or `2.1`, which resolves to the newest release of that line; the plugin sets the execute bit after it unpacks an archive, so release 0.36.0 runs, and a 0.36.0 installed by a plugin before 0.2.3 must be reinstalled. vfox-scala takes `latest`, the first version of its list, and the LTS release 3.9.0 by its number. vfox-zig takes `latest`, the newest stable release, `nightly`, the development build of its master branch, and Mach names such as `mach-latest`. vfox-groovy takes `latest`, which is the newest release, and full release names such as `4.0.33`, but no partial name such as `4`. vfox-etcd takes full release names such as `3.7.3`, with or without a `v`, and `latest`, the first line of its list, but no partial name such as `3.5`. vfox-elixir takes `latest`, the first line of its list (`1.20-latest` on Linux; with pre-built builds `latest` stops before the download), the full names of releases such as `1.20.5`, and, with pre-built builds, the names its list shows, such as `1.20.5-otp-29`, which carry the Erlang/OTP they need; a name without the `-otp-N` suffix, such as `1.20.5`, is not listed, and if it is typed the install warns that the build may not run with your Erlang/OTP. The
application therefore installs whatever name the user types,
checked like any other version (not empty, not starting with `-`, no whitespace, no
`@`, not a path), and takes the installed names from `vfox list` afterwards, since a channel
is not an installed name. The [profile](architecture.md#plugin-profiles) of each
plugin lists the names worth suggesting.

### Environment of the plugins

The plugins read environment variables from the environment of the vfox process,
which is why the application passes the extra environment of its settings to every
vfox command (see [Environment](#environment)): `VFOX_JAVA_GITHUB_MIRROR` and
`VFOX_FLUTTER_GITHUB_MIRROR` (a prefix that goes in front of a GitHub address, so it
has to start with `http://` or `https://`; vfox takes anything else for a file on
disk), `VFOX_NODEJS_MIRROR`, `FLUTTER_STORAGE_BASE_URL` and `VFOX_NODEJS_LIBC`
(`musl` or `glibc`), `VFOX_GRADLE_MIRRORS`, `VFOX_GOLANG_MIRROR` (with a trailing
`/`), `VFOX_PYTHON_MIRROR` and `VFOX_PYTHON_UV_BUILD_MIRROR` (the python.org and uv-build mirrors), `VFOX_PYTHON_USE_UV_BUILD` (`0` or `1`), `VFOX_PYTHON_UV_LIBC` (`gnu` or `musl`), `VFOX_PYTHON_REGISTER_PY_LAUNCHER` (`0` turns the Windows launcher registration off) and `VFOX_JAVA_JDKS_LINKS` (exposes JDKs to Gradle and IDEA). `VFOX_FLUTTER_OHOS_REPOSITORY`, a URL or an
absolute path, names another repository that vfox-flutter fetches the OpenHarmony builds from; the Options tab offers it
with one mirror, AtomGit. `PHP_WITH_PEAR` (PHP 7.4 and later),
`PHP_WITH_MHASH` (PHP 8.4 and later) and `PHP_WITHOUT_PCRE_JIT` (`yes` or `no`) are the build
options of vfox-php on Linux and macOS. Before PHP 7.4, PEAR is built by default and
`PHP_WITHOUT_PEAR` turns it off. The Options tab of the plugin writes these switches to that
same list. `PHP_CONFIGURE_OPTIONS` and `MAKEFLAGS` take
free text, so the Options tab does not offer them: they are set in Settings, under
Environment variables, as `KEY=VALUE`, and the application passes that list to every vfox
command. vfox-dart, vfox-kotlin, vfox-dotnet, vfox-cmake, vfox-deno, vfox-scala and vfox-zig read none of these variables: their Options tab carries the guide, the names to install and the documentation only. vfox-groovy reads `VFOX_GROOVY_MIRROR`, which its Options tab offers with one mirror of the Apache archive, dlcdn.apache.org, that keeps only the current releases. vfox-elixir reads `VFOX_ELIXIR_MIRROR`, which its Options tab offers on Linux with the `hex` value for pre-built builds. vfox-erlang reads `USE_PREBUILT_OTP` (on Linux, its
Options tab offers `ubuntu-20.04`, `ubuntu-22.04` and `ubuntu-24.04`), while
`OTP_CONFIGURE_ARGS` and `MAKEFLAGS` take free text and are set in Settings. vfox-clang
reads `Conda_Forge`, which its Options tab offers with two mirrors, and `GITHUB_URL`, which
is set in Settings and has no preset. vfox-etcd reads `BUILD_WITH_FAILPOINT`, which its Options tab does not offer, because only some releases build with failpoints; only the value `yes` turns the build on, `1` and `YES` are refused, and `no` or an empty value installs the official build. The Detect
hook of vfox-cmake reads `CMAKE_HOME`, which is set in Settings, under Environment variables,
like `PHP_CONFIGURE_OPTIONS`. vfox keeps the
answer of a search without arguments for `cache.availableHookDuration`, one for
each setting of the variables that the plugin reads, so a changed mirror shows in
the list at once; a search with arguments is not kept.

### What vfox 1.1.1 cannot be asked

Two things that other managers (nvm-desktop) offer have no mechanism in vfox, so
the application does not offer them; a control would only be a promise that vfox
does not keep.

- **An architecture to install.** `vfox install --help` takes `--all`, `--yes`,
  `--reinstall`, `--use` and `--as`, no architecture; `vfox config -l` has no such
  key; the binary reads no `VFOX_ARCH` (its `VFOX_*` variables are `VFOX_HOME`,
  `VFOX_ORIG_PATH` and the ones of shell integration). A plugin gets the platform
  in the global `RUNTIME.osType` and `RUNTIME.archType`, which are Go's `GOOS` and
  `GOARCH` *of the vfox binary* (the guide of vfox-java and vfox-flutter says so;
  changing them is a way to test a plugin, [vfox.dev/plugins/create/testing](https://vfox.dev/plugins/create/testing.html),
  not a setting of an install). So an install is always for the architecture of
  the vfox that runs it; an x86 build on an arm64 machine needs an x86 vfox, or a
  plugin that has its own option (those appear as the options of its profile, such
  as a mirror or a variable the plugin reads). `--as` names a second copy of a
  version; it does not change what is installed.
- **A name for the version file.** vfox writes `.vfox.toml` and nothing else. The
  names it *reads* besides it (`.nvmrc`, `.node-version`, `.sdkmanrc`,
  `.tool-versions`, `gradle/wrapper/gradle-wrapper.properties`, …) are declared by
  each plugin (`LegacyFilenames`), not by the user. What the user decides are the
  two settings of `legacyVersionFile` (`enable`, `strategy`), and those are on the
  settings page of all three frontends and, per plugin, on its Options tab, which
  lists the files that the plugin reads. A project with a `.vfox.toml` is read
  from it first; a version from another file is shown as "From a version file"
  and cannot be removed or written there.

### Commands a GUI does not run

| Command                                      | Why |
| -------------------------------------------- | --- |
| `vfox activate`, `vfox env`                  | Shell integration: they print shell code or a session environment. The GUI shows how to [activate a shell](#activating-a-shell) instead; only for Nushell, whose once command writes its own script, does it [run `vfox activate`](#activating-on-request), when a person asks for it. |
| `vfox use --session`, `vfox cd` | Only meaningful inside a terminal session. |
| `vfox exec` | Runs a program and ends; the interface does not run it. A version offers its command to copy, `vfox exec <sdk>@<version> --`, and on the desktop a terminal opened in that environment. |
| `vfox upgrade`                               | Replaces the vfox executable, which a package manager or an installer usually owns; vfox is upgraded the way it was installed, or the latest release is [installed](#installing-vfox) into the folder of the user when a person asks for it. |

### Installing vfox

For an environment without vfox, with one that does not work or with one older than 1.1.1, the application installs
the latest release when the person asks (`mygo/core/vfoxinstall`, `mygo/state/installer.go`):

1. It reads `https://api.github.com/repos/version-fox/vfox/releases/latest`, whose version must be 1.1.1 or newer, and
   takes the archive for the environment: `vfox_<version>_linux_<arch>.tar.gz` (`x86_64`, `aarch64`, `armv7`, `i386`,
   `loong64`), `…_macos_<arch>.tar.gz` (`x86_64`, `aarch64`) or `…_windows_<arch>.zip` (`x86_64`, `aarch64`, `i386`).
2. It shows what it would do: the version, the folder of the user's programs that vfox goes to (`~/.local/bin/vfox`,
   `%LOCALAPPDATA%\Programs\vfox\vfox.exe`, both searched for vfox), and the other ways to install vfox, for a terminal
   of the environment, each with a name, what to know of it and the script to copy: first those that need no
   administrator, then, folded away as *more ways*, those that need one (`Command.Administrator`, which the
   interfaces word as needing an administrator, not as needing sudo, since on Windows it is the approval of one):

   | Way | Where | Needs |
   | --- | ----- | ----- |
   | The install script of vfox | Linux and macOS, with `bash` and `curl` (or `wget`) | No administrator |
   | The install script, for every user | Linux and macOS, with `bash` and `curl` (or `wget`) | An administrator: without `--user` the script installs into `/usr/local/bin` and asks `sudo` itself (`WayScriptSystem`, shown as *Install script for all users*) |
   | Homebrew, `brew install vfox` | Linux and macOS | No administrator |
   | Scoop, `scoop install vfox` | Windows | No administrator |
   | WinGet, `winget install --id version-fox.vfox -e` | Windows | An administrator: the package installs for the machine (`Scope: machine`, `ElevationRequirement: elevatesSelf` in its manifest, into `%ProgramFiles%\vfox`), and its installer elevates itself |
   | apt, dnf or yum | Linux | An administrator (`sudo`, left out where the commands of the environment run as root, as in most containers, which have none), and the repositories of vfox that they add sign nothing |
   | AUR, `yay -S vfox-bin` or `paru -S vfox-bin` | Linux | An administrator (the helper runs `sudo`), and not as root, which they refuse: none is offered then |

   The version is the latest unless a person chooses another under *Advanced* (`Installer.Choose`): the release is then read
   by its tag, `…/releases/tags/v<version>`, and both the install of the application and the scripts take it. The install
   script has no other option than `--user`, `--version` and `--vfox-installer-github-base-url`, and reads `GITHUB_TOKEN` from
   the environment to lift the rate limit of the GitHub API, so there is nothing more to choose there.

   The install script is the one that vfox documents (<https://vfox.dev/guides/quick-start.html>), run as
   `(cd "$(mktemp -d)" && curl -sSL https://raw.githubusercontent.com/version-fox/vfox/v1.1.1/install.sh | bash -s -- --user --version 1.1.1)`:
   `--user` installs into `~/.local/bin` as the application does, without sudo; `--version` is the release that is shown;
   the script is the one of the tag of that release, which nothing changes after it, and not that of `main`, which can change
   under a person who pipes it into `bash` (the script of v1.1.1 has `--user`, `--version` and
   `--vfox-installer-github-base-url`); it runs in a new temporary folder, because it downloads and unpacks into the folder that
   it runs in; and it checks no digest of the download, which the download of the application does, so the dialog says so.
   With an update mirror in the settings, the script and what it downloads come through the mirror, as the quick start says:
   the script from `<mirror>https://raw.githubusercontent.com/…` and
   `--vfox-installer-github-base-url=<mirror>https://github.com`; the mirror is then trusted with a script that runs as it is,
   which the dialog says too. A mirror that is not an `https://` address (a scheme has no case: `HTTPS://` is one) is left out,
   and the command goes to GitHub as it does without one: the script is piped into `bash` as it is, so it is not fetched over a
   channel that anyone on the path can change, and an `http://` mirror, which the settings accept for the downloads that the
   application checks by their digest, is not one. That is the rule of what no digest checks, which the
   [online directory](profiles.md) of the profiles follows too (`update.HTTPSMirror`, see
   [Self updates](architecture.md#self-updates)). The plan then says that the mirror of the settings is left out
   (`Command.MirrorLeftOut`, `mirrorLeftOut` of [the remote protocol](remote-protocol.md#installing-vfox)), and the dialog
   says so on a line of its own under the note of the script (`installVfoxNoteMirrorLeftOut`), so that the person who set the
   mirror knows that the script comes from GitHub. (`MirrorURL` of the update package puts the prefix before the address, with
   a slash between.)

   Nothing pins a hash of the script. The command names the script of the tag of the release that the dialog shows, the
   latest, which the application learns only when it plans, and the releases of vfox change that script now and then (1.0.11
   and 1.0.12 did; the other releases from 1.0.0 to 1.1.0 kept the script of the one before them): a hash that the application
   carried would be that of a script that it knew when it was built, and at the first release that changes the script the
   command would have to keep to the older script, or fail, until the application is updated. A hash would check the script
   and nothing more. The script comes over https, from GitHub or from an update mirror
   that is an `https://` address, which the dialog says is trusted with it; and what the script downloads, a hash of it would
   not check, as the script checks no digest of the archive that it fetches, from GitHub or from the mirror that served it.
   The way that is checked is the application's own: it reads the release, with the SHA-256 that GitHub publishes for each
   archive (its `digest`), from the API of GitHub over https, never through the mirror (step 1); it installs nothing from an
   archive that has none; and it keeps the archive only when its SHA-256 is that one, whether it came through the update
   mirror of the settings, `http://` or `https://`, or from GitHub itself, which it is downloaded from where the mirror fails or
   sends other bytes (step 3).

   A way counts wherever a shell finds its program: WinGet through its app execution alias in `Microsoft\WindowsApps`, which
   the commands of SDKs leave out. Whether the commands of an environment run as root, which `sudo` and the AUR depend on, is
   asked with `id -u` in the same command that looks for a file at the path (in another environment, through its connection).
3. Once asked, it downloads the archive, through the update mirror of the settings where set, and keeps it only when its
   SHA-256 is the one that GitHub publishes for it. It takes the program out of it and writes it into the folder (in
   another environment through the standard input of one shell script, which checks its size), first as a new file that
   replaces the one there once it runs `--version`. It needs no administrator.
4. The environment then runs that vfox: a chosen executable in its settings is cleared, and it is chosen where another
   vfox would be found before it.

CI installs the latest release from GitHub into a home of the test, as on a computer without vfox, on runners of Linux,
macOS and Windows, and checks that the plan names the ways that they have, WinGet of Windows Server 2025
among them (see [`installer_integration_test.go`](../../../mygo/state/installer_integration_test.go)). The script of vfox was
tried in a container without sudo, as a user, with the real network and vfox 1.1.0: it put that release into `~/.local/bin`
and left the folder that it was started in as it was, also through a mirror that forwards `<mirror>https://…` as the
mirrors that vfox names do (it asks the mirror for the script, the API of the release and the archive).
On Windows the installed package of the release installs vfox too, and CI looks
for it from outside of the package, where terminals run it
([`installer_package_integration_test.go`](../../../mygo/state/installer_package_integration_test.go),
[Windows packaging](packaging-windows.md#what-is-built)).

### Selecting a version

On Linux and macOS, `vfox use` refuses to run outside an activated shell:

```console
$ vfox use --global maven@3.9.16
vfox requires hook support. Please ensure vfox is properly initialized with 'vfox activate'
```

vfox only checks that `__VFOX_SHELL` is non-empty. With `--global` or
`--project`, `use` then updates the corresponding `.vfox.toml` and the symlinks
in `~/.vfox/sdks` or `<project>/.vfox/sdks` — exactly what a GUI needs — and
prints `Now using maven@3.9.16.` The GUI therefore sets `__VFOX_SHELL=bash` for
`vfox use`, and only for it. It never uses the session scope, which has no meaning
without a shell. Fixtures: `use-global`, `use-without-hook`.

Shells started *afterwards* pick up the global versions once vfox is activated
in them; the GUI tells the user how, for their shell.

### Activating a shell

`vfox activate <shell>` knows `bash`, `zsh`, `fish`, `pwsh`, `nushell` and
`clink`. What the [quick start](https://vfox.dev/guides/quick-start.html) says
for each is what the GUI shows (`core/vfox`, `Activations`):

| Shell      | Where it goes                | Command |
| ---------- | ---------------------------- | ------- |
| Bash       | `~/.bashrc`                  | `eval "$(vfox activate bash)"` |
| Zsh        | `~/.zshrc`                   | `eval "$(vfox activate zsh)"` |
| fish       | `~/.config/fish/config.fish` | `vfox activate fish \| source` |
| PowerShell | `$PROFILE`                   | `Invoke-Expression "$(vfox activate pwsh)"` |
| Nushell    | run once                     | `vfox activate nushell $nu.default-config-dir \| save --append $nu.config-path` |
| Clink      | its scripts directory        | `clink info \| findstr scripts` shows the directory, which [`clink_vfox.lua`](https://github.com/version-fox/vfox/blob/main/internal/shell/clink_vfox.lua) goes into |

The shells offered depend on the system of the machine that runs vfox: Windows
has PowerShell, Bash (Git Bash), Clink and Nushell; macOS and Linux have Bash, Zsh,
fish, Nushell and PowerShell. The first is the one that `SHELL` names (`nu` is
Nushell), or PowerShell on Windows, Zsh on macOS and Bash elsewhere.

A new shell finds `vfox` by that name only where its folder is on `PATH`. That is so
for a vfox of a package manager, and not for the folder of the user that the application
[installs vfox into](#installing-vfox) (`~/.local/bin`, or `%LOCALAPPDATA%\Programs\vfox`
on Windows), which no `PATH` has until the person adds it. The terminals of a person have the
folders that package managers install into on their `PATH` (`/usr/bin`, `/usr/local/bin`,
`/opt/homebrew/bin`, Linuxbrew, `/snap/bin`; on Windows Program Files, the shims of Scoop and the
aliases of the Store), which an application that a desktop started often does not, such as one that
the Finder of a Mac started: a vfox there is found by its name whatever the `PATH` of the application
says. Where the application knows where vfox is and its folder is on no `PATH` of the machine, and is
none of those, or the program is not called
`vfox`, the line that it shows and writes calls the program by its whole path instead
(`Activation.Calling`), quoted as the shell reads a word:

| Shell      | Command with the path of vfox |
| ---------- | ----------------------------- |
| Bash, Zsh  | `eval "$('/home/u/.local/bin/vfox' activate bash)"`; Git Bash takes a path of Windows with slashes, as vfox writes it into its hooks: `'C:/Users/u/AppData/Local/Programs/vfox/vfox.exe'` |
| fish       | `'/home/u/.local/bin/vfox' activate fish \| source` |
| PowerShell | `Invoke-Expression "$(& '/home/u/.local/bin/vfox' activate pwsh)"` (on Windows `& 'C:\Users\u\AppData\Local\Programs\vfox\vfox.exe'`) |
| Nushell    | `^'/home/u/.local/bin/vfox' activate nushell $nu.default-config-dir \| save --append $nu.config-path` |

The hooks that `vfox activate` prints call vfox by the path that it was started by, so the line
that starts them is all that has to say where vfox is, and the script that Nushell reads does
the same. Only the hooks of Bash and Zsh call `vfox env --cleanup` by its name when the shell
ends: where the folder is on no `PATH`, the shell says `vfox: command not found` once, as it ends, and
the temporary folders of the session are cleaned up by the next `vfox env --cleanup` of another
shell; adding the folder to `PATH` avoids both that and having to type the path.
The application does not change the `PATH` of a person, on Windows too, where it would be
the environment of the user in the registry.

CI carries each activation out in its shell with the real vfox, with the folder of vfox on `PATH` and
without it (with the line that calls vfox by its path), and checks that a new shell then runs the global
version of an SDK, which it did not before: Bash,
Zsh, fish, Nushell and PowerShell on Linux and macOS, and PowerShell, Windows
PowerShell, Git Bash and Nushell on Windows (see
[`activation_integration_test.go`](../../../mygo/core/vfox/activation_integration_test.go)).
Clink's script is not run. What only those runners verify is the quoting of the paths of
Windows, in PowerShell, Windows PowerShell and Git Bash, and `'C:/…'` for Git Bash.

### Finding shells

[`mygo/core/shells`](../../../mygo/core/shells) finds the shells of a machine, as
Windows Terminal finds those of Windows, tells whether vfox is activated in each,
activates it in one when a person asks for it, and [offers](#shells-that-are-not-installed)
those that vfox works with and that the machine lacks. The machine is the computer
(`shells.Local`) or an [environment](environments.md) that the application is
connected to (`shells.Remote`). Finding shells changes nothing, runs no
interactive shell, loads no profile and starts no environment, and it is bounded
in time: 45 seconds in all, of which a PowerShell has 10, another program 5 and
the script of another environment 30.

On Windows:

| Shell | Where it is found | What it is asked |
| ----- | ----------------- | ---------------- |
| PowerShell 6 and newer | `%ProgramFiles%\PowerShell\*\pwsh.exe`, the newest first and a `-preview` after its release; `PATH`; the alias of the Store in `%LOCALAPPDATA%\Microsoft\WindowsApps`, and in its folders `Microsoft.PowerShell_8wekyb3d8bbwe`, `Microsoft.PowerShell-LTS_8wekyb3d8bbwe` and `Microsoft.PowerShellPreview_8wekyb3d8bbwe` those of each package; the shims of Scoop (of `%USERPROFILE%\scoop` too where `SCOOP` names another folder); the tools of .NET in `%USERPROFILE%\.dotnet\tools`; and last the installations for another processor in `%ProgramFiles(Arm)%\PowerShell` and `%ProgramFiles(x86)%\PowerShell`. Programs that name the same `$PSHOME` are one installation, and the alias of WindowsApps that answers nothing is left to those of the packages. | Version, `$PSHOME`, its four profiles and the execution policy |
| Windows PowerShell | `%SystemRoot%\System32\WindowsPowerShell\v1.0\powershell.exe` | The same |
| Command Prompt | `%SystemRoot%\System32\cmd.exe`. Clink: the `AutoRun` values of `Software\Microsoft\Command Processor` (machine, then user), `PATH`, `%ProgramFiles(x86)%\clink`, `%ProgramFiles%\clink`, `%LOCALAPPDATA%\clink` and Scoop | `cmd /d /c ver` (without `AutoRun`) and `clink info` |
| Git Bash | `bin\bash.exe` of the `InstallPath` of `SOFTWARE\GitForWindows` (machine and user, also under `WOW6432Node`), `%ProgramFiles%\Git`, `%ProgramFiles(x86)%\Git`, `%LOCALAPPDATA%\Programs\Git`, Scoop's `apps\git\current`, and a portable Git whose `cmd` or `bin` folder is on `PATH`. `C:\Windows\System32\bash.exe` starts WSL and is never taken for Bash. | `bash --version` |
| Nushell | `PATH`, `nu` in `%ProgramFiles%` and `%LOCALAPPDATA%\Programs`, WinGet, Cargo and Scoop | `nu --no-config-file`: version and configuration folder |
| Distributions of WSL | The [environments](environments.md#windows-subsystem-for-linux) that discovery found, listed without looking into them: *unknown* while one runs, *not running* otherwise. Their shells are found in them. | Nothing |

This covers every place that the
[profile generators of Windows Terminal](https://github.com/microsoft/terminal/tree/main/src/cascadia/TerminalSettingsModel)
look in: it has Windows PowerShell and Command Prompt of `System32` built in,
finds PowerShell in Program Files (also those of x86 and Arm), in the packages of
the Store (the stable one and the preview, not that of the LTS), among the tools of
.NET and the shims of Scoop, and the distributions of WSL, without those that
Docker Desktop and Rancher Desktop keep for themselves; it has no generator for
Git Bash. Its developer shells of Visual Studio are not listed: each runs the
Command Prompt or the PowerShell of the list, with its startup files. Neither are
its SSH hosts nor Azure Cloud Shell, which are no shells of the machine.

A PowerShell is asked with `-NoProfile -NonInteractive`, without the
`PSModulePath` and `PSExecutionPolicyPreference` that a PowerShell that started
the application would pass on, and answers in base64, which any code page passes
on. Its own `$PROFILE` is what counts, since Windows may have moved the documents
of the user, such as to OneDrive; one that does not answer in time is looked at in
the documents folder that Windows names.

On Linux and macOS, the shells are `bash`, `zsh`, `fish`, `nu` and `pwsh` that the
login shell, `PATH`, the usual folders (`/usr/local/bin`, `/opt/homebrew/bin`,
Linuxbrew, `~/.local/bin`, `~/.cargo/bin`, `/snap/bin`, `/usr/bin`, `/bin`) and
`/etc/shells` name, each file once, without the drives of Windows that WSL mounts
(`/mnt/<letter>`). Each says its version with `--version`; on the computer,
PowerShell and Nushell are asked for their files too. In another environment, one
`sh` script finds the login shell, the shells with their versions, the startup
files, the number of the user and `os-release`, so that looking costs one command
there, and further ones only for files that the startup files read from elsewhere.

The default shell, listed first, is the login shell (`SHELL`, or else the entry of
the password database; in another environment the latter comes first). On Windows
it is PowerShell 6 or newer, or else Windows PowerShell, and Git Bash for an
application that Git Bash started (its `SHELL`).

### Shells that are not installed

Finding shells also says which shells that vfox works with the machine lacks
(`shells.Offers`), so that the interfaces can [offer](ui-spec.md#terminals) each
with its official page, which a person opens on the device that shows it, and with
the command of the package manager of the system, which they copy and run there.
The application installs none.

On Windows, there is no Zsh and no fish to offer, and every command is one of
WinGet:

| Offered where there is | Official page | Command |
| ---------------------- | ------------- | ------- |
| no PowerShell 6 or newer: PowerShell 7 | <https://learn.microsoft.com/powershell/scripting/install/install-powershell> | `winget install --id Microsoft.PowerShell --source winget` |
| no Git Bash: Git for Windows | <https://gitforwindows.org/> | `winget install --id Git.Git -e --source winget` |
| no Nushell: Nushell 0.106.0 or newer, which vfox needs | <https://www.nushell.sh/book/installation.html> | `winget install Nushell.Nushell` |
| a Command Prompt without Clink: Clink 1.3.10 or newer, without which only the global versions reach cmd | <https://chrisant996.github.io/clink/> | `winget install --id chrisant996.Clink -e` |

On Linux and macOS, each of these is offered where it is missing:

| Offered | Official page | macOS (Homebrew) | Linux |
| ------- | ------------- | ---------------- | ----- |
| Bash | <https://www.gnu.org/software/bash/> | `brew install bash` | `apt`, `dnf` or `apk`: package `bash` |
| Zsh | <https://zsh.sourceforge.io/> | `brew install zsh` | `apt`, `dnf` or `apk`: package `zsh` |
| fish | <https://fishshell.com/> | `brew install fish` | `apt`, `apk`, and `dnf` on Fedora only: package `fish` |
| PowerShell | <https://learn.microsoft.com/powershell/scripting/install/install-powershell> | `brew install powershell` | Alpine: `apk add powershell`, from its community repository, which may be older. Elsewhere the packages are in the repository of Microsoft, so the page is that of the distribution instead of a command: [Ubuntu](https://learn.microsoft.com/powershell/scripting/install/install-ubuntu), [Debian](https://learn.microsoft.com/powershell/scripting/install/install-debian), [RHEL and Fedora](https://learn.microsoft.com/powershell/scripting/install/install-rhel) |
| Nushell 0.106.0 or newer | <https://www.nushell.sh/book/installation.html> | `brew install nushell` | The page only: the packages of Fedora (0.99.1) and Alpine (0.104.1) are too old, and the page names the apt, dnf and apk repositories of Nushell |

The package manager of a Linux is told by `ID` and `ID_LIKE` of
`/etc/os-release` (or else `/usr/lib/os-release`): `apk` for Alpine, `apt` for
Debian, Ubuntu and those like them, and `dnf` for Fedora, RHEL and those like
them, from version 8 on (CentOS 7 and Amazon Linux 2 have yum, and are offered
the page only), as are other distributions and a system whose `os-release` cannot
be read. The commands of `apt` and `dnf` start with `sudo` unless the commands of
the machine run as root, as in most containers; those of `apk`, which Alpine runs
as root, do not.

### Activation state

| State | Meaning |
| ----- | ------- |
| `active` | A startup file of the shell activates vfox. |
| `inactive` | None does, or something keeps it from taking effect, which a note says. |
| `notNeeded` | cmd without Clink: the global versions reach new windows through the `PATH` of the user, which `vfox use --global` writes in the registry (project and session versions need Clink). |
| `unknown` | It cannot be told: a startup file cannot be read, `ZDOTDIR` cannot be worked out, or the entry is a running distribution of WSL. |
| `notRunning` | A distribution of WSL that does not run. |

`vfox doctor` cannot tell whether terminals activate vfox, since it describes the
process that asks, so the application reads the startup files, in UTF-8 or in
UTF-16 with a byte order mark. A line activates a shell when a command names
`vfox` (or the program that the person chose, where it is called otherwise), with a path or without, quoted or not,
followed by `activate <shell>`;
comments, those of several lines of PowerShell too, count for nothing. A line that
calls it by its name does not activate the shell, as the notes say below, where the
folder of vfox is on no `PATH` of the machine and no startup file that the shell reads
puts it there (a line of such a file that names `PATH` and the folder, written out or
with `$HOME`, `~`, `$env:LOCALAPPDATA` or `%LOCALAPPDATA%`). A line that calls vfox by a path
always does. Nushell is
activated when `config.nu` or `env.nu` reads `vfox.nu`, which the once command
writes into the configuration folder, or when that file is in its `autoload`
folder. For Bash, Zsh and fish, the files that a startup file reads from the home
folder with `source` or `.` are followed too, three deep.

| Shell | The line goes into | Also read |
| ----- | ------------------ | --------- |
| Bash | `~/.bashrc` | `/etc/bash.bashrc`, `/etc/bashrc`; for login shells the login file and `/etc/profile` |
| Git Bash | `~/.bashrc`, in `HOME`, or else `HOMEDRIVE` and `HOMEPATH`, or else `USERPROFILE` | The login file, `etc\bash.bashrc` and `etc\profile` of Git |
| Zsh | `${ZDOTDIR:-~}/.zshrc`; `ZDOTDIR` may come from `.zshenv` | `.zshenv`, `/etc/zshenv`, `/etc/zshrc` and `/etc/zsh/`; for login shells `.zprofile` and `.zlogin` |
| fish | `${XDG_CONFIG_HOME:-~/.config}/fish/config.fish` | `conf.d/*.fish` of the user and of `/etc/fish` |
| PowerShell | `$PROFILE`, such as `~/.config/powershell/Microsoft.PowerShell_profile.ps1` on Linux and macOS | The three other profiles |
| Nushell | `config.nu` in `%APPDATA%\nushell`, `~/.config/nushell`, or `~/Library/Application Support/nushell` on macOS, or in `XDG_CONFIG_HOME` | `env.nu`, `autoload/vfox.nu` |
| Clink | `clink_vfox.lua` in a scripts folder that `clink info` names (else the profile folder, the folder of Clink and `CLINK_PATH`) | The `AutoRun` of cmd, which has to start Clink |

What a person should know besides, as notes that the interfaces say:

- **Execution policy**: under `Restricted` or `AllSigned`, PowerShell runs no
  profile. `Set-ExecutionPolicy -ExecutionPolicy RemoteSigned -Scope CurrentUser`
  allows the profile of the user.
- **Login file of Bash**: terminals of Git Bash and of macOS, the distributions of
  WSL and [SSH hosts](environments.md#ssh-hosts) start Bash as a login shell, which
  reads the first of `~/.bash_profile`, `~/.bash_login` and `~/.profile`, and
  `~/.bashrc` only when that file loads it. Git for Windows writes a `~/.bash_profile` that does so when
  none of the three exists; macOS does not. Otherwise the line in `~/.bashrc` does
  not reach those terminals until the login file has
  `test -f ~/.bashrc && . ~/.bashrc`. In WSL and on a Linux host over SSH, without a
  login file the shell counts as loading it.
- **vfox not on `PATH`**: the line calls vfox by its name, and no new shell finds it
  (`notOnPath`, with the folder of vfox and the line that calls it by its path, to put in its
  place): the shell is inactive. An earlier version of the application wrote such a line for a vfox that
  it had just installed. The application only adds to a startup file and changes nothing
  in it, so the person edits the line.
- **Clink**: without an `AutoRun` that injects it, new windows of cmd do not start
  it (`clink autorun install`).
- **Nushell**: `config.nu` reads a `vfox.nu` that is missing, which Nushell fails
  on.
- A startup file that cannot be read, or a `ZDOTDIR` that cannot be worked out.

### Activating on request

Activation changes files only when a person asks for it and confirms it:

- For Bash, Zsh, fish and PowerShell, the application appends a comment that says
  who added it and the line to the startup file, makes the file and its folders
  where they are missing, keeps what the file holds, its encoding (UTF-16 as
  Windows PowerShell writes it) and its line endings (CRLF for a new profile on
  Windows), and does nothing where the shell activates vfox already. A write that
  fails, as on a full disk, leaves the file as it was, in another environment too: what
  was written of the line is cut off again, and a file that the write made is removed,
  so that no half of a line is left to make every new shell fail. The line is the
  one that [finding shells](#finding-shells) shows (`command`), whatever a client sends:
  calling vfox by its path where a new shell would not find it by its name. In PowerShell
  on Windows the line has no character outside ASCII, since Windows PowerShell 5.1 reads a
  profile that has no byte order mark in the code page of the system, and the path of a
  user called José would not be read as it is written. The start of the path that a
  variable of the user names (`LOCALAPPDATA`, `APPDATA` or `USERPROFILE`) is written as
  that variable, and each other character outside ASCII as its code:
  `Invoke-Expression "$(& ($env:LOCALAPPDATA + '\Programs\vfox\vfox.exe') activate pwsh)"`.
  A profile is then read alike in every encoding that it may have, and a line that an earlier
  version wrote with the path as it is stays as it is.
- For Nushell, it runs `nu --no-config-file` with the once command, after
  `mkdir $nu.default-config-dir` and after ending `config.nu` with a new line (the
  comment that vfox appends would otherwise join the last line), with the folder of
  vfox first on `PATH`. A `vfox.nu` that is missing is written again without
  touching `config.nu`.
- For Clink, it changes nothing: the person copies the script into the folder.
- A distribution of WSL is activated in it, as its own environment.

CI finds the shells of its runners on Linux, macOS and Windows, and activates vfox
in those whose startup files are in a home folder of the test, with the real vfox
and Nushell, and then in every shell in the home of the runner's user (see
[`integration_test.go`](../../../mygo/core/shells/integration_test.go)). The unit
tests fake the registry, the folders and the programs of Windows, and run the
script of other environments with the shells of the machine.

### Download progress

While installing, read standard error line by line (splitting on `\r`) and match
`Downloading\.\.\.\s+(\d{1,3})%`. Show the last value as determinate progress,
and do not add these lines to the visible log. Fixture: `install`.

The stages of an installation come from its lines: `Preinstalling …` (looking the
package up), the progress bar (downloading), `Verifying checksum …`, `Unpacking
…` and `Install … success!`, once for the version and again, from
`Preinstalling`, for each further file that its plugin asks for. The progress bar
goes to standard error and the other lines to standard output, which are read
apart, so a redraw of the bar can arrive after what vfox said next, and the first
of it before `Preinstalling`: the download follows the look-up only, and no
look-up follows a download.

### Cancelling

A running command is cancelled by ending vfox together with everything that it
started, such as the build that the `PreInstall` hook of a plugin runs. On Unix
vfox runs in a session of its own, without the terminal of the application, so
that its group of processes gets `SIGTERM` and, five seconds later, `SIGKILL` for
what has not ended; on Windows a job holds the processes of vfox, and all of them
are killed at once. The task counts as cancelled whatever the exit code, and it
ends, so that the next task of the environment may start, once the whole group is
gone: on the computer seven seconds after the cancel at the latest. In another
environment the command is ended inside it in the same way (see
[Running commands](environments.md#running-commands)). What a process that left
the group or the job on its own does is not the application's to end. A process
that vfox left behind holding its output open does not keep the task running:
the output is read for five seconds after vfox has ended, and not longer, and the
task has the exit code of vfox.

What an interrupted `vfox install` leaves behind depends on the version:

- the signal ends vfox. The partial directory stays, next to a
  `.v-<version>.installing` marker; `vfox list` does not show that version, and
  the next `vfox install` of it removes the leftovers first.

vfox also refuses to install a version while another vfox
process, for example in a terminal, installs it:
`cannot install <name>@<version>: installation is in progress or cannot be locked: …`.

## Known quirks

These hold for vfox 1.1.1.

- If a plugin's pre-install hook cannot reach the network (for example through a
  broken proxy), `vfox install` may report `Install maven@ success!` with an
  empty version. Treat the task output, not only the exit code, as what the
  user sees.
- `vfox config` with an unknown key succeeds without doing anything. It writes
  only the key it sets and rejects sections, lists and tables as keys, bad
  booleans and bad durations with the messages above.
- Download failures name the HTTP status (`unexpected HTTP status 403
  Forbidden for <url>`) and redact URL credentials (`user:xxxxx@host`,
  `?token=****`).
- `vfox current` prints the stored name verbatim (it puts no `v` before it, as
  1.0.x did, and a name that starts with `v` stays so);
  `uninstall`, `info`, `doctor` and `use` accept a conventional leading `v`
  when it names nothing else.
- `vfox search` hands every argument after the name of the plugin to the
  plugin, one that starts with `-` too, and keeps no cache of such a search.
  The application passes one only for a [choice of the profile](architecture.md#plugin-profiles):
  vfox-java takes `--no-cache` for the name of a distribution, so no flag is
  passed to every plugin to read a list anew.
- Output is split over both streams: `vfox --version` goes to standard output,
  progress, usage errors and the errors that commands return to standard error
  (see [Output conventions](#output-conventions)).

## Testing against the real vfox

Tests that run the real vfox must not touch the vfox installation of whoever
runs them. Run vfox with `HOME` set to a new, empty directory and without
`VFOX_HOME`. The offline plugin in [`shared/test-plugin`](../../../shared/test-plugin)
together with a local HTTP server covers the registry, adding plugins,
searching, installing with download progress, using, uninstalling and removing,
without network access.

## Updating this contract

When vfox changes, capture its output again with
`vfxtool capture`, update
`cases.json` and this document, and run the parser tests. See [`shared/fixtures/README.md`](../../../shared/fixtures/README.md).
