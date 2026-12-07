# Plugin profiles

> [简体中文](../../zh-CN/dev/profiles.md)

vfox lists, installs, selects and removes versions the same way for every
plugin, but plugins offer more than that, and none of it shows in the output of
vfox: `vfox search java tem` lists one distribution of Java where `vfox search
java` lists OpenJDK only, `nodejs@24` installs the newest Node.js 24, and
plugins read environment variables that move their downloads to a mirror. A
**profile** writes this down as data: a JSON file that every interface of vfox+
reads. Adapting a plugin, or a new release of one, is a change of data, not of
the application.

The format is [schema.json](../../../shared/profile/schema.json), which editors
use when a file names it in `"$schema"`, and which `vfxtool profile lint`
validates every profile against (see [Describing your plugin](#describing-your-plugin)).

## Where profiles come from

For an installed plugin, each section of the profile comes from the first of
these that carries it:

| Priority | Source | Where |
| --- | --- | --- |
| 1 | The user | `profiles/<plugin>.json` next to the settings (`~/.config/vfox-plus/profiles/` on Linux, `%APPDATA%\vfox-plus\profiles\` on Windows) |
| 2 | The plugin | `lib/vfox-plus.json` in the installed plugin, which vfox packs and updates with it |
| 3 | The online directory | [`shared/profile`](../../../shared/profile) on the main branch of this repository |
| 4 | The application | the same files as it shipped them |
| 5 | Inference | only for a plugin that neither 3 nor 4 describes |

A section is taken whole: a file that has `variables` replaces every variable
of the sources after it, and leaves their guide, tips and other sections. An
empty list, such as `"tips": []`, hides the section.

A plugin is looked up by the name that vfox knows it by, and when nothing has
that name, by the name that the plugin declares, so that a plugin added under an
alias (`vfox add --alias`) keeps its profile.

**The online directory.** The application fetches `index.json`, which lists
every profile with the SHA-256 of its file, at most once a day (after an hour
when a fetch fails), from `raw.githubusercontent.com`, through the update mirror
of the settings where it is an `https://` address, such as `https://gh-proxy.org/`.
It downloads only the files that differ from those it
shipped, checks them against the index, and keeps them in the cache of the user
(`vfox-plus/profiles`). The cache is dropped when the application ships other
profiles, so that an update of the application is not overridden by an older
cache. The index itself is checked against nothing, and a profile decides which
variables, and which values of them, such as the presets of a mirror, a plugin installs
with, so the directory is not fetched over a channel that anyone on the path can
change: an update mirror that is not an `https://` address, such as an `http://` one,
which serves the downloads that the application checks by the SHA-256 that GitHub
publishes, is left out here, as it is for the install script of vfox, and the
directory comes from GitHub (`update.HTTPSMirror` decides for both).

**Inference.** For a plugin that neither the directory nor the application
describes, what no other source carries is inferred: the variables from the
`os.getenv` calls of the installed plugin that name a setting (`VFOX_*`, a
mirror, a base address, a proxy), the version files from
`PLUGIN.legacyFilenames` of `metadata.lua`, the guide and the documentation from
the description and homepage of `vfox info`. For every plugin, a profile without
filters gets those that the listed versions give (notes, and shared `-suffix`
tails).

**Capabilities** come from the files of the plugin: `vfox link --detect` is
offered unless the plugin has hooks without `hooks/detect.lua` (or, for a plugin
of one file, a `main.lua` without a `Detect` function).

## The format

A profile is a JSON object of at most 256 KiB:

```json
{
  "$schema": "https://raw.githubusercontent.com/version-fox/vfox-plus/main/shared/profile/schema.json",
  "schema": 2,
  "plugin": "example",
  "variables": [
    {
      "key": "VFOX_EXAMPLE_MIRROR",
      "label": {"en": "Download mirror", "zh": "下载镜像"},
      "help": {"en": "A mirror of example.org/dist.", "zh": "example.org/dist 的镜像。"},
      "presets": [{"value": "https://mirror.example.org/dist", "name": "Example"}]
    }
  ],
  "guide": {"en": "Write the release as the list shows it.", "zh": "按列表中的样子写版本。"}
}
```

`plugin` names the plugin of a file of the user or of the directory, by a name
that vfox can store (`^[a-z][a-z0-9_-]*$`, 64 bytes at most; see the
[vfox CLI contract](vfox-cli-contract.md#process)); the file that a plugin ships
may leave it out, since it describes the plugin that it is in. Unknown fields are ignored, so that a newer file stays readable. A part that
cannot be read costs only itself: a bad item its item, a section with nothing
good in it that section, which then comes from the next source.

**Texts** are a string, which every language shows, or an object by language:
`{"en": "Mirror", "zh": "镜像"}`. The application has English and Simplified
Chinese; English is shown where Chinese is missing. The English text may be
empty only beside a Chinese one, which is then shown for it.

**Platforms.** Most parts of a list take `"when": {"os": [...], "arch": [...]}`,
as `GOOS` and `GOARCH` name them (a string or a list; a missing list stands for
every one). The platform is the one that vfox runs on.

| Section | Content |
| --- | --- |
| `search` | What follows the plugin name in `vfox search`: `label`, `default` (the choice that vfox lists without an argument), `choices` of `{value, name, maker, aliases, popular, everything}`. A list of searches with `when` gives platforms their own; the first for the platform wins |
| `naming` | How version names are read (below), or `"plain"` |
| `shorthands` | Names that `vfox install <plugin>@<name>` takes besides the listed versions: `{name, meaning}` |
| `variables` | The environment variables that the plugin reads (below) |
| `legacyFiles` | The version files that vfox reads through the plugin |
| `legacyStrategy` | Whether the setting `legacyVersionFile.strategy` of vfox changes what the plugin does with them |
| `facets` | The filters of the listed versions: `{id, label, kind, values, pattern}`; `kind` is `note` (the parts of the note, split at commas and semicolons), `suffix` (what follows the last `-` of the version) or `pattern` (what the first group of `pattern`, or its group `value`, finds in the version) |
| `guide` | A few sentences on the version names |
| `tips` | What is good to know before the first install |
| `docs` | Documentation: `{title, url}`, where `url` is an `https://` address or one by language |
| `commands` | The commands that the SDK of the plugin brings, such as `["java", "javac"]`: where one is on the PATH of an environment without the plugin, the application suggests to add it ([suggestions](#suggestions)). Each is the name of a file without folders and without the extension of Windows, such as `python3` |
| `installs` | Where other tools install the SDK of the plugin, such as nvm, SDKMAN!, Homebrew or apt ([installs](#installs)) |

### Suggestions

An interface can suggest the plugins that are not added whose `commands` it finds on the PATH of an
environment, besides the SDKs that the added plugins find (see [SDKs on the
machine](vfox-cli-contract.md#sdks-on-the-machine)). The lookup only reads the file system and
leaves out the files of vfox itself and the stand-ins of Windows and macOS for programs that are not
installed. A plugin of one of the profiles of the application, of its online directory or of the
user is suggested; a plugin that is added under another name counts as added.

### Installs

`installs` says where the SDK of a plugin is installed besides vfox, so that an interface can show
those installs and link them (see [SDKs on the machine](vfox-cli-contract.md#sdks-on-the-machine)):

```json
"installs": [
  {"source": "nvm", "path": "${NVM_DIR:-~/.nvm}/versions/node/*", "program": "bin/node", "when": {"os": ["linux", "darwin"]}},
  {"source": "apt", "path": "/usr", "program": "bin/node", "version": {"package": "nodejs"}, "when": {"os": "linux"}},
  {"source": "fnm", "path": "${FNM_DIR:-~/.local/share/fnm}/node-versions/*", "home": "installation", "program": "bin/node",
   "when": {"os": ["linux", "darwin"]}},
  {"source": "system", "path": "/usr/lib/jvm/*", "program": "bin/java",
   "version": {"file": "release", "pattern": "JAVA_VERSION=\"(?<version>[^\"]+)\""}, "when": {"os": "linux"}}
]
```

| Field | Content |
| --- | --- |
| `source` | What installs there, in lower case, such as `nvm`; the interfaces name the known ones, and `system`, `manual`, `installer` in their own language |
| `path` | The folders that may hold an install, with `/` between their parts: from `~` (the home folder), `/`, a drive of Windows or a variable, `${NAME}` or `${NAME:-default}`. A part may hold `*`, which stands for any characters of one name. No part is `..` |
| `home` | The folders of such a folder that may be the home of the install, relative to it; the first that has a program is. Without it, the folder itself is |
| `program` | Files of the home, one of which it takes to count. On Windows a name without an extension also stands for the `.exe`, `.bat` and `.cmd` of that name |
| `version` | Where the version shows: `"name"` (the default: the name of the folder that `path` matched, without a leading `v` before a digit), `{"file": …, "pattern": …}` (a file of the home), `{"names": …, "pattern": …}` (the names of files of the home), `{"package": …}` (the version of an installed package of the system, from dpkg) or `"none"` |

The paths of `home` and `program`, and the `file` and `names` of a `version`, stay in the folder of the
install: they have no `/` or `~` at their start and no `$` or `:` in them, no part of them is `..`, and
only `file` and `names` may hold `*`. [schema.json](../../../shared/profile/schema.json) takes the same
paths of an install as the application, so an editor that checks a file against it refuses a path that the
application would leave out.

A `pattern` is a regular expression of Go (RE2) with a group `version`, or groups `major`, `minor`
and `patch`, which are joined with dots; with `{"pattern": …}` alone it reads the name of the
folder. A version has a digit and is a name that vfox takes; a folder whose version cannot be read
does not count, so that a link such as `current` leaves out. The application only reads folders and
files there: it runs nothing, and leaves out what vfox itself installed.

### Variables

`key`, `label`, `help`, `advanced` (for unusual systems), `example` (shown in an
empty field) and `kind`:

| `kind` | The value | Fields |
| --- | --- | --- |
| `url` (default) | an `http://` or `https://` address | `presets`, `https://` only |
| `choice` | one of the presets | `presets` of `{value, name}` |
| `toggle` | on or off | `on` (default `"1"`), `off` (empty: unset) |
| `text` | one line of text | `presets` |

### Naming

`naming` takes a version name apart, so that `21.0.12.1+1-tem` shows Temurin and
`3.47.7-x64` shows x64:

```json
"naming": {
  "sources": [{"value": "tem", "name": "Temurin"}, {"value": "open", "name": "OpenJDK"}],
  "defaultSource": "open",
  "rules": [
    {"pattern": "^(?<version>.*?)(?:-(?<source>{sources}))?(?:-(?<flavor>fx))?$", "labels": {"fx": "JavaFX"}}
  ]
}
```

The first rule whose `pattern` (a regular expression of Go, RE2) matches a name
reads it. The group `version` is the version, the whole name without it; the
group `source` names one of `sources`, `defaultSource` when it matches nothing;
every other named group that matches adds a flavor, called as `labels` says (by
the captured text in lower case). `flavors` adds fixed ones. `{sources}` stands
for the alternation of the values of the sources.

## What a profile may not do

A profile is data, held to the same rules wherever it comes from:

- It may not offer variables that change what runs: `PATH`, `HOME` and the other
  directories of the user, the shell (`BASH_ENV`, `PROMPT_COMMAND`, …), the
  dynamic loader (`LD_*`, `DYLD_*`), `VFOX_HOME` and `__VFOX_*`, the options of
  language runtimes (`NODE_OPTIONS`, `JAVA_TOOL_OPTIONS`, `PYTHONPATH`, …),
  compilers and build tools (`CC`, `MAKEFLAGS`, …), proxies and certificates,
  Git, npm and tokens. The list is in
  [security.go](../../../mygo/core/profile/security.go). Such settings belong to
  the environment variables of the settings, where the user types them.
- Documentation links and the preset addresses of `url` variables are
  `https://` only, with a host and without a space or a control character.
  Search choices and shorthands are single arguments: no leading `-`, and no
  space or control character, of ASCII or of Unicode. A shorthand is a version
  that vfox installs, so it has no `@` either, and is not a path: no `/` and no
  `\`, and not `.` or `..` (see [the CLI contract](vfox-cli-contract.md#process)).
  The name of a version file has no control character.
- A value that the application did not ship, from the plugin, the directory or a
  file of the user, is shown and confirmed before it is set. Typing a value is
  the user's own choice and asks nothing.

## Describing your plugin

Add `lib/vfox-plus.json` to the plugin: vfox packs `lib`, so the profile arrives
with the plugin and works offline, in every vfox plus that has the plugin. Check
it against the plugin with a checkout of this repository:

```bash
go -C shared/tooling run ./cmd/vfxtool profile lint --plugin /path/to/vfox-example
```

or in the CI of the plugin:

```yaml
jobs:
  profile:
    uses: version-fox/vfox-plus/.github/workflows/profile-lint.yml@main
```

The check fails for what [schema.json](../../../shared/profile/schema.json)
refuses, for what the application cannot read, for a key twice on one platform
and for a variable that no file of the plugin names, besides its profile and its
documents. A value that the schema refuses is named by its JSON pointer, with the
reason and the keyword of the schema that refuses it:

```text
lib/vfox-plus.json: error: /installs/0/path: the schema refuses it: 'not' failed (schema.json#/$defs/install/properties/path/not)
```

## Changing the profiles of this repository

The plugins of the version-fox organisation have their profiles in
[`shared/profile/plugins`](../../../shared/profile/plugins). After a change:

```bash
go -C shared/tooling run ./cmd/vfxtool profile lint --strict
go -C shared/tooling run ./cmd/vfxtool profile index
```

`index` writes `shared/profile/index.json`; the tests of `core/profile` fail
while it is stale. Installed applications get a change within a day, from the
online directory, and the next release ships it.

The lint validates the files with [jsonschema](https://github.com/santhosh-tekuri/jsonschema)
by the draft of JSON Schema that the schema names, 2020-12, and asserts its `format`, as
editors check it. It loads no document but the schema: a `$ref` to another file or to an
address fails the lint, and nothing is fetched for it. A `pattern` of the schema is read
there by the regular expressions of Go (RE2), and in an editor by those of ECMA-262, so it
has no lookahead or lookbehind, which RE2 does not have: `not` says what a pattern would need
one for, as `shorthandName` does of `.` and `..`, and the paths of an install of a part `..`
(`leavesItsFolder`). Nor does it use `\s`, which is the spaces of ASCII in RE2 and those of
Unicode in ECMA-262, or a class of Unicode: the spaces and the control characters that the
reader refuses (U+0000 to U+0020, U+007F to U+00A0, U+1680, U+2000 to U+200A, U+2028, U+2029,
U+202F, U+205F and U+3000) are listed in a class, each written as the JSON escape of its code
point, which the decoder of JSON turns into the character before an engine reads the pattern,
so that RE2 and ECMA-262, with the flag `u` and without it, read it alike. Tests hold the
schema to the reader for the paths of an install and for every character of the BMP in a name
and in an address (`core/profile`), and for a table of names, texts and addresses through the
validator (`core/profile/cmd/profilelint`).
