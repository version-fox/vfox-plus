// Copyright 2026 Han Li and contributors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//   http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package profile

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	core "github.com/version-fox/vfox-plus/mygo/core"
)

func linux() Platform { return Platform{OS: "linux", Arch: "amd64"} }

func lookup(t *testing.T, plugin string) Profile {
	t.Helper()
	profile, ok := sourceRegistry(t, linux()).Lookup(plugin)
	if !ok {
		t.Fatalf("no profile for %s", plugin)
	}
	return profile
}

func TestTextFollowsTheLanguage(t *testing.T) {
	text := Text{EN: "Mirror", ZH: "镜像"}
	for tag, want := range map[string]string{"en": "Mirror", "": "Mirror", "zh": "镜像", "zh-Hans": "镜像", "ZH-cn": "镜像", "de": "Mirror"} {
		if got := text.For(tag); got != want {
			t.Errorf("For(%q) = %q, want %q", tag, got, want)
		}
	}
	if got := (Text{EN: "gh-proxy"}).For("zh"); got != "gh-proxy" {
		t.Errorf("a text without a translation falls back to English, got %q", got)
	}
}

func TestRegistryKnowsThePluginsOfTheOrganisation(t *testing.T) {
	registry := sourceRegistry(t, linux())
	for _, plugin := range []string{"java", "nodejs", "flutter", "gradle", "golang", "python", "maven", "php", "dart", "kotlin", "dotnet", "cmake", "etcd", "erlang", "deno", "groovy", "scala", "zig", "clang", "elixir"} {
		if profile, ok := registry.Lookup(plugin); !ok || profile.Plugin != plugin {
			t.Errorf("Lookup(%q) = %v, %v", plugin, profile.Plugin, ok)
		}
	}
	if _, ok := registry.Lookup("ruby"); ok {
		t.Error("ruby has no profile")
	}
	var missing *Registry
	if _, ok := missing.Lookup("java"); ok {
		t.Error("a nil registry knows nothing")
	}
	registry.Register(Profile{Plugin: "ruby", Guide: Text{EN: "x"}})
	if profile, ok := registry.Lookup("ruby"); !ok || profile.Guide.EN != "x" {
		t.Error("a registered profile is found")
	}
}

func TestJavaOffersEveryDistributionOfFoojay(t *testing.T) {
	java := lookup(t, "java")
	if java.Search == nil || java.Search.Default != "open" {
		t.Fatalf("search = %+v", java.Search)
	}
	if got := len(java.Search.Choices); got != 32 {
		t.Fatalf("%d choices, want the 31 distributions and all", got)
	}
	seen := map[string]bool{}
	for _, choice := range java.Search.Choices {
		if seen[choice.Value] {
			t.Errorf("%s is listed twice", choice.Value)
		}
		seen[choice.Value] = true
		if choice.Name.EN == "" {
			t.Errorf("%s has no name", choice.Value)
		}
		if choice.Value != "all" && len(choice.Aliases) != 1 {
			t.Errorf("%s should name its long name, has %v", choice.Value, choice.Aliases)
		}
	}
	for _, short := range []string{"open", "tem", "zulu", "librca", "amzn", "ms", "oracle", "sem", "sapmchn", "kona", "albba", "bsg", "graal", "graalce", "nik", "mandrel", "jb", "trava", "adpt", "adptj9", "eliya", "ojdkbld", "opnlgc", "rdht", "semcrt", "gln", "grl8", "grl11", "grl16", "grl17", "grl19", "all"} {
		if !seen[short] {
			t.Errorf("the README of vfox-java lists %s", short)
		}
	}
	if seen["lnxabi1"] || seen["lnxabi2"] || seen["loongnix"] {
		t.Error("the Loongnix JDKs are for loong64 only")
	}
	// The popular distributions come first.
	popular := true
	for _, choice := range java.Search.Choices {
		if choice.Popular && !popular {
			t.Errorf("%s is popular and comes after one that is not", choice.Value)
		}
		popular = popular && choice.Popular
	}
	if !java.Search.Choices[0].Popular || java.Search.Choices[0].Value != "open" {
		t.Errorf("the default distribution comes first: %+v", java.Search.Choices[0])
	}
}

func TestJavaOnLoong64OffersTheLoongnixJdks(t *testing.T) {
	registry := sourceRegistry(t, Platform{OS: "linux", Arch: "loong64"})
	java, _ := registry.Lookup("java")
	var values []string
	for _, choice := range java.Search.Choices {
		values = append(values, choice.Value)
	}
	if want := []string{"loongnix", "lnxabi1", "lnxabi2"}; !reflect.DeepEqual(values, want) || java.Search.Default != "loongnix" {
		t.Errorf("choices = %v, default %q", values, java.Search.Default)
	}
}

func TestSearchArgumentsAndChoices(t *testing.T) {
	java := lookup(t, "java")
	for value, want := range map[string][]string{"": nil, "open": nil, "tem": {"tem"}, "all": {"all"}} {
		if got := java.Search.Arguments(value); !reflect.DeepEqual(got, want) {
			t.Errorf("Arguments(%q) = %v, want %v", value, got, want)
		}
	}
	if choice, ok := java.Search.Choice(""); !ok || choice.Value != "open" {
		t.Errorf("the empty value is the default, got %+v", choice)
	}
	if _, ok := java.Search.Choice("nope"); ok {
		t.Error("an unknown value is no choice")
	}
	var none *Search
	if none.Arguments("tem") != nil {
		t.Error("a nil search passes nothing")
	}
	if _, ok := none.Choice("tem"); ok {
		t.Error("a nil search has no choices")
	}
	for _, plugin := range []string{"nodejs", "flutter", "gradle", "golang", "python", "maven", "php", "dart", "kotlin", "dotnet", "cmake"} {
		if lookup(t, plugin).Search != nil {
			t.Errorf("%s ignores search arguments", plugin)
		}
	}
}

func TestChoiceMatchesItsNames(t *testing.T) {
	java := lookup(t, "java")
	temurin, _ := java.Search.Choice("tem")
	for query, want := range map[string]bool{"": true, "  ": true, "tem": true, "TEMURIN": true, "adoptium": true, "zulu": false} {
		if got := temurin.Matches(query); got != want {
			t.Errorf("Matches(%q) = %v, want %v", query, got, want)
		}
	}
	bisheng, _ := java.Search.Choice("bsg")
	if !bisheng.Matches("毕昇") || !bisheng.Matches("华为") {
		t.Error("the Chinese names are matched as well")
	}
}

func TestVariablesValidateTheirValues(t *testing.T) {
	nodejs := lookup(t, "nodejs")
	mirror, _ := nodejs.Variable("VFOX_NODEJS_MIRROR")
	for value, ok := range map[string]bool{
		"": true, "  ": true, "https://npmmirror.com/mirrors/node": true, " http://127.0.0.1:8080/dist ": true,
		"npmmirror.com/mirrors/node": false, "ftp://example.org/node": false, "https://": false, "https://a b": false, "/usr/local/node": false,
	} {
		err := mirror.Validate(value)
		if (err == nil) != ok {
			t.Errorf("Validate(%q) = %v, want ok %v", value, err, ok)
		}
		var invalid *ValueError
		if err != nil && (!errors.As(err, &invalid) || invalid.Reason != ReasonAddress || !strings.Contains(err.Error(), "VFOX_NODEJS_MIRROR")) {
			t.Errorf("Validate(%q) = %v", value, err)
		}
	}
	libc, _ := nodejs.Variable("VFOX_NODEJS_LIBC")
	if libc.Validate("musl") != nil || libc.Validate("") != nil {
		t.Error("musl and the empty value are fine")
	}
	var invalid *ValueError
	if err := libc.Validate("gnu"); !errors.As(err, &invalid) || invalid.Reason != ReasonChoice {
		t.Errorf("Validate(gnu) = %v", err)
	}
	if _, ok := nodejs.Variable("HOME"); ok {
		t.Error("HOME is no variable of the plugin")
	}
	if preset, ok := mirror.PresetFor(" https://npmmirror.com/mirrors/node "); !ok || preset.Name.EN != "npmmirror" {
		t.Errorf("PresetFor = %+v, %v", preset, ok)
	}
	if _, ok := mirror.PresetFor("https://example.org"); ok {
		t.Error("an address of the user is no preset")
	}
}

func TestEveryPluginSaysWhatItDoes(t *testing.T) {
	want := map[string]struct {
		variables []string
		legacy    []string
	}{
		"java":    {[]string{"VFOX_JAVA_GITHUB_MIRROR"}, []string{".sdkmanrc"}},
		"nodejs":  {[]string{"VFOX_NODEJS_MIRROR", "VFOX_NODEJS_LIBC"}, []string{".node-version", ".nvmrc"}},
		"flutter": {[]string{"FLUTTER_STORAGE_BASE_URL", "VFOX_FLUTTER_GITHUB_MIRROR", "VFOX_FLUTTER_OHOS_REPOSITORY"}, nil},
		"gradle":  {[]string{"VFOX_GRADLE_MIRRORS"}, []string{"gradle/wrapper/gradle-wrapper.properties"}},
		"golang":  {[]string{"VFOX_GOLANG_MIRROR"}, nil},
		"python":  {[]string{"VFOX_PYTHON_MIRROR", "VFOX_PYTHON_USE_UV_BUILD", "VFOX_PYTHON_UV_BUILD_MIRROR", "VFOX_PYTHON_UV_LIBC"}, []string{".python-version"}},
		"maven":   {nil, nil},
		"php":     {[]string{"PHP_WITH_PEAR", "PHP_WITH_MHASH", "PHP_WITHOUT_PCRE_JIT"}, nil},
		"dart":    {nil, nil},
		"kotlin":  {nil, nil},
		"dotnet":  {nil, nil},
		"cmake":   {nil, nil},
		"etcd":    {nil, nil},
		"erlang":  {[]string{"USE_PREBUILT_OTP"}, nil},
		"deno":    {nil, nil},
		"groovy":  {[]string{"VFOX_GROOVY_MIRROR"}, nil},
		"scala":   {nil, nil},
		"zig":     {nil, nil},
		"clang":   {[]string{"Conda_Forge"}, nil},
		"elixir":  {[]string{"VFOX_ELIXIR_MIRROR"}, nil},
	}
	// Every plugin offers at least one name to install, such as latest.
	noNames := map[string]bool{}
	for plugin, expected := range want {
		profile := lookup(t, plugin)
		var keys []string
		for _, variable := range profile.Variables {
			keys = append(keys, variable.Key)
			if variable.Label.EN == "" || variable.Label.ZH == "" || variable.Help.EN == "" || variable.Help.ZH == "" {
				t.Errorf("%s of %s lacks a label or a help in one language", variable.Key, plugin)
			}
			if variable.Kind == VariableURL {
				if variable.Example == "" || len(variable.Presets) == 0 {
					t.Errorf("%s of %s needs an example and presets", variable.Key, plugin)
				}
				for _, preset := range variable.Presets {
					if err := variable.Validate(preset.Value); err != nil {
						t.Errorf("the preset %q of %s: %v", preset.Value, variable.Key, err)
					}
				}
			}
		}
		if !reflect.DeepEqual(keys, expected.variables) {
			t.Errorf("%s variables = %v, want %v", plugin, keys, expected.variables)
		}
		if !reflect.DeepEqual(profile.LegacyFiles, expected.legacy) {
			t.Errorf("%s legacy files = %v, want %v", plugin, profile.LegacyFiles, expected.legacy)
		}
		if profile.Guide.EN == "" || profile.Guide.ZH == "" || len(profile.Tips) == 0 || len(profile.Docs) == 0 {
			t.Errorf("%s needs a guide, tips and documents", plugin)
		}
		if (len(profile.Shorthands) == 0) != noNames[plugin] {
			t.Errorf("%s has %d names to install, want none: %v", plugin, len(profile.Shorthands), noNames[plugin])
		}
		for _, tip := range profile.Tips {
			if tip.EN == "" || tip.ZH == "" {
				t.Errorf("%s has a tip without both languages: %+v", plugin, tip)
			}
		}
		for _, shorthand := range profile.Shorthands {
			if shorthand.Name == "" || strings.ContainsAny(shorthand.Name, " @") || shorthand.Meaning.EN == "" || shorthand.Meaning.ZH == "" {
				t.Errorf("%s has a bad shorthand %+v", plugin, shorthand)
			}
		}
		for _, link := range profile.Docs {
			if !isPluginDocument(link, plugin) || link.Title.EN == "" {
				t.Errorf("%s has a bad link %+v", plugin, link)
			}
		}
	}
	strategyReaders := map[string]bool{"nodejs": true, "python": true}
	for _, plugin := range []string{"java", "nodejs", "flutter", "gradle", "golang", "python", "maven", "php", "dart", "kotlin", "dotnet", "cmake"} {
		if got := lookup(t, plugin).LegacyStrategy; got != strategyReaders[plugin] {
			t.Errorf("%s LegacyStrategy = %v: only vfox-nodejs and vfox-python read the strategy of the legacy version files", plugin, got)
		}
	}
}

func TestEveryDistributionIsDescribedInBothLanguages(t *testing.T) {
	java := lookup(t, "java")
	loong, ok := sourceRegistry(t, Platform{OS: "linux", Arch: "loong64"}).Lookup("java")
	if !ok {
		t.Fatal("no profile for java")
	}
	for _, choice := range append(append([]Choice(nil), java.Search.Choices...), loong.Search.Choices...) {
		if choice.Name.EN == "" || choice.Maker.EN == "" {
			t.Errorf("%s lacks a name or a maker", choice.Value)
		}
		// Sentences are translated; names of products are not.
		if choice.Everything && (choice.Name.ZH == "" || choice.Maker.ZH == "") {
			t.Errorf("%s stands for several distributions and needs a translation", choice.Value)
		}
	}
	for _, choice := range loong.Search.Choices {
		if choice.Maker.ZH == "" {
			t.Errorf("%s needs a translation of what it is", choice.Value)
		}
	}
}

func TestNoteTokensSplitOutsideParentheses(t *testing.T) {
	for note, want := range map[string][]string{
		"":            nil,
		"LTS":         {"LTS"},
		"LTS, JavaFX": {"LTS", "JavaFX"},
		"JDK 26+35; ABI2 (Linux 5.10 UAPI, glibc 2.34); JavaFX": {"JDK 26+35", "ABI2 (Linux 5.10 UAPI, glibc 2.34)", "JavaFX"},
		" stable ,": {"stable"},
		"a)b, c":    {"a)b", "c"},
	} {
		if got := NoteTokens(note); !reflect.DeepEqual(got, want) {
			t.Errorf("NoteTokens(%q) = %q, want %q", note, got, want)
		}
	}
}

func sampleFlutter() []core.AvailableVersion {
	return []core.AvailableVersion{
		{Version: "3.47.7-x64", Note: "stable", HasNote: true},
		{Version: "3.47.7-arm64", Note: "stable", HasNote: true},
		{Version: "3.50.0-0.1.pre-x64", Note: "beta", HasNote: true},
		{Version: "2.13.0-0.1.pre", Note: "dev", HasNote: true},
		{Version: "1.17.0", Note: "stable", HasNote: true},
		{Version: "3.41.10-ohos-1.0.0", Note: "OpenHarmony", HasNote: true},
	}
}

func TestFlutterGroupsAreBuiltFromTheVersionsThatAreListed(t *testing.T) {
	flutter := lookup(t, "flutter")
	groups := flutter.Groups(sampleFlutter())
	if len(groups) != 2 || groups[0].ID != "channel" || groups[1].ID != "architecture" {
		t.Fatalf("groups = %+v", groups)
	}
	if got, want := groups[0].Chips, []Chip{{"stable", 3}, {"beta", 1}, {"dev", 1}, {"OpenHarmony", 1}}; !reflect.DeepEqual(got, want) {
		t.Errorf("channels = %+v, want %+v", got, want)
	}
	if got, want := groups[1].Chips, []Chip{{"x64", 2}, {"arm64", 1}}; !reflect.DeepEqual(got, want) {
		t.Errorf("architectures = %+v, want %+v", got, want)
	}
	// A value no version has is not offered.
	only := flutter.Groups([]core.AvailableVersion{{Version: "3.47.7-x64", Note: "stable", HasNote: true}})
	if len(only) != 2 || len(only[0].Chips) != 1 || len(only[1].Chips) != 1 {
		t.Errorf("groups of one version = %+v", only)
	}
	if got := flutter.Groups(nil); got != nil {
		t.Errorf("no versions, no groups: %+v", got)
	}
}

func TestSelectionsFilterTheVersions(t *testing.T) {
	flutter := lookup(t, "flutter")
	versions := sampleFlutter()
	pass := func(selection Selection) []string {
		var names []string
		for _, version := range versions {
			if flutter.Matches(selection, version) {
				names = append(names, version.Version)
			}
		}
		return names
	}
	if got := pass(nil); len(got) != 6 {
		t.Errorf("no selection passes everything, got %v", got)
	}
	selection := Selection{}.Toggled("channel", "stable")
	if got := pass(selection); !reflect.DeepEqual(got, []string{"3.47.7-x64", "3.47.7-arm64", "1.17.0"}) {
		t.Errorf("stable = %v", got)
	}
	// Values of one group are alternatives; groups narrow each other.
	selection = selection.Toggled("channel", "beta")
	if got := pass(selection); len(got) != 4 {
		t.Errorf("stable or beta = %v", got)
	}
	selection = selection.Toggled("architecture", "x64")
	if got := pass(selection); !reflect.DeepEqual(got, []string{"3.47.7-x64", "3.50.0-0.1.pre-x64"}) {
		t.Errorf("stable or beta, x64 = %v", got)
	}
	if selection.Empty() || !selection.Has("architecture", "x64") || selection.Has("architecture", "arm64") {
		t.Errorf("selection = %v", selection)
	}
}

func TestToggledLeavesTheReceiverAlone(t *testing.T) {
	base := Selection{}.Toggled("channel", "stable")
	next := base.Toggled("channel", "beta")
	if base.Has("channel", "beta") || !next.Has("channel", "beta") || !next.Has("channel", "stable") {
		t.Errorf("base = %v, next = %v", base, next)
	}
	cleared := base.Toggled("channel", "stable")
	if !cleared.Empty() || len(cleared) != 0 {
		t.Errorf("toggling the only value off empties the selection: %v", cleared)
	}
	if !(Selection{"channel": {}}).Empty() || !Selection(nil).Empty() {
		t.Error("a selection without values is empty")
	}
}

func TestJavaAndNodeFiltersReadTheNotes(t *testing.T) {
	versions := []core.AvailableVersion{
		{Version: "25.0.4+7-zulu-fx", Note: "LTS, JavaFX", HasNote: true},
		{Version: "25.0.4+7-zulu", Note: "LTS", HasNote: true},
		{Version: "26+35-zulu-fx", Note: "JavaFX", HasNote: true},
		{Version: "26+35-zulu"},
	}
	java := lookup(t, "java")
	groups := java.Groups(versions)
	if len(groups) != 2 || groups[0].Chips[0] != (Chip{"LTS", 2}) || groups[1].Chips[0] != (Chip{"JavaFX", 2}) {
		t.Fatalf("groups = %+v", groups)
	}
	selection := Selection{}.Toggled("support", "LTS").Toggled("flavor", "JavaFX")
	var kept []string
	for _, version := range versions {
		if java.Matches(selection, version) {
			kept = append(kept, version.Version)
		}
	}
	if !reflect.DeepEqual(kept, []string{"25.0.4+7-zulu-fx"}) {
		t.Errorf("LTS with JavaFX = %v", kept)
	}
	node := lookup(t, "nodejs")
	if groups := node.Groups([]core.AvailableVersion{{Version: "24.22.0", Note: "LTS", HasNote: true}, {Version: "26.12.0"}}); len(groups) != 1 || groups[0].Chips[0].Count != 1 {
		t.Errorf("node groups = %+v", groups)
	}
}

func TestPythonFiltersReadTheNotes(t *testing.T) {
	// The releases of CPython carry no note, as vfox-python lists them; only
	// the GraalPy builds do. So the one filter is the implementation.
	versions := []core.AvailableVersion{
		{Version: "3.12.13"},
		{Version: "3.13.14t"},
		{Version: "graalpy-24.2.0", Note: "GraalPy", HasNote: true},
		{Version: "graalpy-community-24.2.0", Note: "GraalPy Community", HasNote: true},
	}
	python := lookup(t, "python")
	groups := python.Groups(versions)
	if len(groups) != 1 || groups[0].ID != "implementation" || len(groups[0].Chips) != 2 ||
		groups[0].Chips[0] != (Chip{"GraalPy", 1}) || groups[0].Chips[1] != (Chip{"GraalPy Community", 1}) {
		t.Fatalf("groups = %+v", groups)
	}
	kept := func(selection Selection) []string {
		var names []string
		for _, version := range versions {
			if python.Matches(selection, version) {
				names = append(names, version.Version)
			}
		}
		return names
	}
	if got := kept(Selection{}); len(got) != len(versions) {
		t.Errorf("an empty selection keeps %v", got)
	}
	if got := kept(Selection{}.Toggled("implementation", "GraalPy")); !reflect.DeepEqual(got, []string{"graalpy-24.2.0"}) {
		t.Errorf("GraalPy = %v", got)
	}
	if got := kept(Selection{}.Toggled("implementation", "GraalPy Community")); !reflect.DeepEqual(got, []string{"graalpy-community-24.2.0"}) {
		t.Errorf("GraalPy Community = %v", got)
	}
}

func TestPythonOffersTheVariablesOfItsPlatform(t *testing.T) {
	shared := []string{"VFOX_PYTHON_MIRROR", "VFOX_PYTHON_USE_UV_BUILD", "VFOX_PYTHON_UV_BUILD_MIRROR"}
	withExtra := func(extra string) []string { return append(append([]string(nil), shared...), extra) }
	want := map[string][]string{
		"linux":   withExtra("VFOX_PYTHON_UV_LIBC"),
		"darwin":  shared,
		"windows": withExtra("VFOX_PYTHON_REGISTER_PY_LAUNCHER"),
	}
	for goos, expected := range want {
		profile, ok := sourceRegistry(t, Platform{OS: goos, Arch: "amd64"}).Lookup("python")
		if !ok {
			t.Fatal("no profile for python")
		}
		var keys []string
		for _, variable := range profile.Variables {
			keys = append(keys, variable.Key)
		}
		if !reflect.DeepEqual(keys, expected) {
			t.Errorf("%s variables = %v, want %v", goos, keys, expected)
		}
	}
}

func TestPHPOffersItsBuildOptionsOnUnixOnly(t *testing.T) {
	// The source builds of Linux and macOS read these; the Windows builds are
	// unpacked and read none of them.
	unix := []string{"PHP_WITH_PEAR", "PHP_WITH_MHASH", "PHP_WITHOUT_PCRE_JIT"}
	want := map[string][]string{"linux": unix, "darwin": unix, "windows": nil}
	for goos, expected := range want {
		profile, ok := sourceRegistry(t, Platform{OS: goos, Arch: "amd64"}).Lookup("php")
		if !ok {
			t.Fatal("no profile for php")
		}
		var keys []string
		for _, variable := range profile.Variables {
			keys = append(keys, variable.Key)
		}
		if !reflect.DeepEqual(keys, expected) {
			t.Errorf("%s variables = %v, want %v", goos, keys, expected)
		}
		// The build options do nothing on Windows, so no tip names them there,
		// and the Unix tips do.
		named := false
		for _, tip := range profile.Tips {
			named = named || strings.Contains(tip.EN, "PHP_CONFIGURE_OPTIONS")
		}
		if named != (goos != "windows") {
			t.Errorf("%s: the tips name the build options: %v", goos, named)
		}
	}
	// All three are switches: no and yes, as the plugin reads them. Any other
	// value is not what the plugin does with it.
	for _, key := range unix {
		variable, _ := lookup(t, "php").Variable(key)
		if variable.Validate("yes") != nil || variable.Validate("no") != nil || variable.Validate("1") == nil {
			t.Errorf("%s takes yes or no only", key)
		}
	}
	// PEAR starts off for PHP 7.4 and later, and so do the mhash functions from
	// PHP 8.4: the default preset is to leave them out, and the tips say so.
	pear, _ := lookup(t, "php").Variable("PHP_WITH_PEAR")
	if preset, ok := pear.PresetFor("no"); !ok || !strings.Contains(preset.Name.EN, "Without PEAR") {
		t.Errorf("the default preset of PEAR should say it is left out: %+v, %v", preset, ok)
	}
	mhash, _ := lookup(t, "php").Variable("PHP_WITH_MHASH")
	if mhash.Label.EN != "mhash" {
		t.Errorf("the mhash switch should be offered: %+v", mhash)
	}
}

func TestPHPFiltersTheWindowsBuilds(t *testing.T) {
	// The Windows list says which build each release is, as TS or NTS. The
	// Linux and macOS lists say nothing, so the profile offers no filter there.
	for _, goos := range []string{"linux", "darwin"} {
		profile, _ := sourceRegistry(t, Platform{OS: goos, Arch: "amd64"}).Lookup("php")
		if len(profile.Facets) != 0 {
			t.Errorf("%s has no build to filter by: %+v", goos, profile.Facets)
		}
	}
	php, ok := sourceRegistry(t, Platform{OS: "windows", Arch: "amd64"}).Lookup("php")
	if !ok {
		t.Fatal("no profile for php")
	}
	versions := []core.AvailableVersion{
		{Version: "8.5.12", Note: "TS", HasNote: true},
		{Version: "8.5.12-nts", Note: "NTS", HasNote: true},
		{Version: "8.4.20", Note: "TS", HasNote: true},
	}
	groups := php.Groups(versions)
	if len(groups) != 1 || groups[0].ID != "build" || !reflect.DeepEqual(groups[0].Chips, []Chip{{"TS", 2}, {"NTS", 1}}) {
		t.Fatalf("groups = %+v", groups)
	}
	kept := func(selection Selection) []string {
		var names []string
		for _, version := range versions {
			if php.Matches(selection, version) {
				names = append(names, version.Version)
			}
		}
		return names
	}
	if got := kept(Selection{}.Toggled("build", "NTS")); !reflect.DeepEqual(got, []string{"8.5.12-nts"}) {
		t.Errorf("NTS = %v", got)
	}
	if got := kept(Selection{}.Toggled("build", "TS")); !reflect.DeepEqual(got, []string{"8.5.12", "8.4.20"}) {
		t.Errorf("TS = %v", got)
	}
}

// The plugin says in its documents what each system needs, and a tip says it only where it is true: on Linux the build
// checks the packages that it takes and names the missing ones before it compiles, on macOS it needs Homebrew and stops
// without it, and on Windows the install adds the Visual C++ runtime, when none is there or the one that is there is
// older than the PHP build needs (PHP 8.6 is built with Visual Studio 2026, which the runtime of 2022 is too old for).
func TestPHPTipsSayWhatEachSystemNeeds(t *testing.T) {
	type needs struct{ packages, homebrew, runtime bool }
	want := map[string]needs{
		"linux":   {packages: true},
		"darwin":  {homebrew: true},
		"windows": {runtime: true},
	}
	for goos, expected := range want {
		profile, ok := sourceRegistry(t, Platform{OS: goos, Arch: "amd64"}).Lookup("php")
		if !ok {
			t.Fatal("no profile for php")
		}
		var got needs
		for _, tip := range profile.Tips {
			got.packages = got.packages || strings.Contains(tip.EN, "Missing packages")
			got.homebrew = got.homebrew || strings.Contains(tip.EN, "Homebrew")
			if !strings.Contains(tip.EN, "Visual C++") {
				continue
			}
			got.runtime = true
			for _, text := range []string{tip.EN, tip.ZH} {
				if !strings.Contains(text, "2015-2026") {
					t.Errorf("the tip names the runtime of 2015 to 2026: %q", text)
				}
			}
			if !strings.Contains(tip.EN, "older than") {
				t.Errorf("the tip says that the runtime is added when it is older than the PHP build needs: %q", tip.EN)
			}
		}
		if got != expected {
			t.Errorf("%s: the tips name %+v, want %+v", goos, got, expected)
		}
	}
}

func TestDartFiltersTheChannels(t *testing.T) {
	// The note of a version is the channel it came from, and a version
	// published on several channels is listed once for each of them.
	dart := lookup(t, "dart")
	versions := []core.AvailableVersion{
		{Version: "3.14.0", Note: "stable", HasNote: true},
		{Version: "3.14.0", Note: "dev", HasNote: true},
		{Version: "3.13.0", Note: "beta", HasNote: true},
	}
	groups := dart.Groups(versions)
	want := []Group{{ID: "channel", Label: dart.Facets[0].Label, Chips: []Chip{{"stable", 1}, {"dev", 1}, {"beta", 1}}}}
	if !reflect.DeepEqual(groups, want) {
		t.Fatalf("groups = %+v, want %+v", groups, want)
	}
	kept := func(value string) []string {
		var names []string
		for _, version := range versions {
			if dart.Matches(Selection{}.Toggled("channel", value), version) {
				names = append(names, version.Version+"/"+version.Note)
			}
		}
		return names
	}
	if got := kept("stable"); !reflect.DeepEqual(got, []string{"3.14.0/stable"}) {
		t.Errorf("stable = %v", got)
	}
	if got := kept("beta"); !reflect.DeepEqual(got, []string{"3.13.0/beta"}) {
		t.Errorf("beta = %v", got)
	}
	// The channels of the install-by-name dialog are the ones the list filters by.
	for _, channel := range []string{"stable", "dev", "beta"} {
		found := false
		for _, shorthand := range dart.Shorthands {
			found = found || shorthand.Name == channel
		}
		if !found {
			t.Errorf("the profile does not offer %q as a name to install", channel)
		}
	}
}

func TestDotnetFiltersTheDistribution(t *testing.T) {
	// The distribution is the suffix of the version: a plain release is the
	// SDK, while -runtime and -aspnetcore install smaller distributions.
	dotnet := lookup(t, "dotnet")
	versions := []core.AvailableVersion{
		{Version: "8.0.34", Note: "LTS", HasNote: true},
		{Version: "8.0.34-runtime", Note: "Runtime - LTS", HasNote: true},
		{Version: "8.0.34-aspnetcore", Note: "ASP.NET Core Runtime - LTS", HasNote: true},
		{Version: "11.0.0-rc.3"},
	}
	groups := dotnet.Groups(versions)
	want := []Group{{ID: "distribution", Label: dotnet.Facets[0].Label, Chips: []Chip{{"runtime", 1}, {"aspnetcore", 1}}}}
	if !reflect.DeepEqual(groups, want) {
		t.Fatalf("groups = %+v, want %+v", groups, want)
	}
	kept := func(value string) []string {
		var names []string
		for _, version := range versions {
			if dotnet.Matches(Selection{}.Toggled("distribution", value), version) {
				names = append(names, version.Version)
			}
		}
		return names
	}
	if got := kept("runtime"); !reflect.DeepEqual(got, []string{"8.0.34-runtime"}) {
		t.Errorf("runtime = %v", got)
	}
	if got := kept("aspnetcore"); !reflect.DeepEqual(got, []string{"8.0.34-aspnetcore"}) {
		t.Errorf("aspnetcore = %v", got)
	}
}

func TestDotnetLatestIsTheNewestStableRelease(t *testing.T) {
	// A preview can be listed above the stable release of its channel. latest
	// and a channel pick the newest stable release, and a preview only when
	// there is none, as the name to install and the guide say, in both
	// languages.
	dotnet := lookup(t, "dotnet")
	var meaning Text
	for _, shorthand := range dotnet.Shorthands {
		if shorthand.Name == "latest" {
			meaning = shorthand.Meaning
		}
	}
	for label, text := range map[string]Text{"the name": meaning, "the guide": dotnet.Guide} {
		if !strings.Contains(text.EN, "stable") || !strings.Contains(text.ZH, "稳定") {
			t.Errorf("%s should say that latest is the newest stable release: %+v", label, text)
		}
	}
}

func TestTheNewPluginsOfferNoVariables(t *testing.T) {
	// Dart, Kotlin, .NET and CMake have no mirrors or switches to configure:
	// their options tab carries the guide, the names and the documentation only.
	for _, plugin := range []string{"dart", "kotlin", "dotnet", "cmake"} {
		profile := lookup(t, plugin)
		if len(profile.Variables) != 0 {
			t.Errorf("%s has no variables to set: %+v", plugin, profile.Variables)
		}
		found := false
		for _, shorthand := range profile.Shorthands {
			found = found || shorthand.Name == "latest"
		}
		if !found {
			t.Errorf("%s should offer latest as a name to install", plugin)
		}
	}
}

func TestCMakeFiltersTheReleaseCandidates(t *testing.T) {
	// The plugin gives no note to a version: a release candidate is told by the
	// last part of its name, 4.5.0-rc1, and the plugin lists it below its release.
	cmake := lookup(t, "cmake")
	versions := []core.AvailableVersion{
		{Version: "4.5.0-rc3"}, {Version: "4.5.0-rc2"}, {Version: "4.5.0-rc1"}, {Version: "4.5.0"},
		{Version: "4.4.5"}, {Version: "4.4.0"}, {Version: "4.4.0-rc2"}, {Version: "4.4.0-rc1"},
	}
	want := []Group{{ID: "candidate", Label: cmake.Facets[0].Label, Chips: []Chip{{"rc1", 2}, {"rc2", 2}, {"rc3", 1}}}}
	if groups := cmake.Groups(versions); !reflect.DeepEqual(groups, want) {
		t.Fatalf("groups = %+v, want %+v", groups, want)
	}
	kept := func(selection Selection) []string {
		var names []string
		for _, version := range versions {
			if cmake.Matches(selection, version) {
				names = append(names, version.Version)
			}
		}
		return names
	}
	if got := kept(Selection{}.Toggled("candidate", "rc2")); !reflect.DeepEqual(got, []string{"4.5.0-rc2", "4.4.0-rc2"}) {
		t.Errorf("rc2 = %v", got)
	}
	if got := kept(Selection{}.Toggled("candidate", "rc3").Toggled("candidate", "rc1")); !reflect.DeepEqual(got, []string{"4.5.0-rc3", "4.5.0-rc1", "4.4.0-rc1"}) {
		t.Errorf("rc1 and rc3 = %v", got)
	}
	if got := kept(Selection{}); len(got) != len(versions) {
		t.Errorf("nothing chosen keeps every version, kept %v", got)
	}
	// A release has no value of the filter, and the plugin's own facet is the
	// one that the interfaces use, not the variant that a list of suffixes
	// infers.
	if values := cmake.Values(core.AvailableVersion{Version: "4.5.0"}); values != nil {
		t.Errorf("a release is no candidate: %v", values)
	}
	if facets := EffectiveFacets(cmake, versions); len(facets) != 1 || facets[0].ID != "candidate" {
		t.Errorf("effective facets = %+v", facets)
	}
	// Every candidate that the list has had is a value: CMake has not had a
	// seventh, and a value that no listed version has is left out of the chips.
	if !reflect.DeepEqual(cmake.Facets[0].Values, []string{"rc1", "rc2", "rc3", "rc4", "rc5", "rc6"}) {
		t.Errorf("values = %v", cmake.Facets[0].Values)
	}
}

func TestKotlinLatestIsTheNewestRelease(t *testing.T) {
	// The list of vfox-kotlin holds releases only, so latest, which vfox
	// resolves to the first line of the list, is the newest release. The name
	// and the guide say so, in both languages.
	kotlin := lookup(t, "kotlin")
	var meaning Text
	for _, shorthand := range kotlin.Shorthands {
		if shorthand.Name == "latest" {
			meaning = shorthand.Meaning
		}
	}
	for label, text := range map[string]Text{"the name": meaning, "the guide": kotlin.Guide} {
		if !strings.Contains(text.EN, "newest release") || !strings.Contains(text.ZH, "最新") {
			t.Errorf("%s should say that latest is the newest release: %+v", label, text)
		}
	}
}

func TestCMakeLatestIsTheNewestRelease(t *testing.T) {
	// vfox resolves latest to the first line of the list, and the list of the
	// plugin puts each release before its candidates. The name to install, the
	// guide and the first tip say that latest is the newest release, in both
	// languages.
	cmake := lookup(t, "cmake")
	var meaning Text
	for _, shorthand := range cmake.Shorthands {
		if shorthand.Name == "latest" {
			meaning = shorthand.Meaning
		}
	}
	for label, text := range map[string]Text{"the name": meaning, "the guide": cmake.Guide, "the first tip": cmake.Tips[0]} {
		if !strings.Contains(text.EN, "newest release") || !strings.Contains(text.ZH, "最新") {
			t.Errorf("%s should say that latest is the newest release: %+v", label, text)
		}
	}
	// A partial name is no release: the plugin matches the whole name, so a line
	// such as 3.31 fails, and the guide says so rather than suggest one.
	if !strings.Contains(cmake.Guide.EN, "3.31 is no release") {
		t.Errorf("the guide should say that a line is no release: %q", cmake.Guide.EN)
	}
	for _, shorthand := range cmake.Shorthands {
		if strings.Count(shorthand.Name, ".") == 1 {
			t.Errorf("%q is a line, not a release, and the plugin does not install it", shorthand.Name)
		}
	}
}

func TestJavaNamesAreTakenApart(t *testing.T) {
	java := lookup(t, "java")
	cases := []struct {
		name, version, source string
		flavors               []string
	}{
		{"21.0.12.1+1-tem", "21.0.12.1+1", "tem", nil},
		{"25.0.4+9-librca-fx", "25.0.4+9", "librca", []string{"JavaFX"}},
		{"25.0.2+10", "25.0.2+10", "open", nil},
		{"28-ea+19", "28-ea+19", "open", nil},
		{"17.0.12-graal", "17.0.12", "graal", nil},
		{"25.4.4.1.1-graal", "25.4.4.1.1", "graal", nil},
		{"22.3.3-grl17", "22.3.3", "grl17", nil},
		{"11.0.10-adptj9", "11.0.10", "adptj9", nil},
		{"23.1.12.1-mandrel", "23.1.12.1", "mandrel", nil},
		{"8.0.482+8-zulu", "8.0.482+8", "zulu", nil},
		{"21.0.12+8-lnxabi2-fx", "21.0.12+8", "lnxabi2", []string{"JavaFX"}},
	}
	for _, c := range cases {
		parts, ok := java.Describe(c.name)
		if !ok || parts.Version != c.version || parts.SourceValue != c.source || !reflect.DeepEqual(parts.Flavors, c.flavors) {
			t.Errorf("Describe(%q) = %+v, %v; want %q, %q, %v", c.name, parts, ok, c.version, c.source, c.flavors)
		}
	}
	if parts, _ := java.Describe("21.0.12.1+1-tem"); parts.Source.EN != "Temurin" {
		t.Errorf("source = %+v", parts.Source)
	}
}

func TestFlutterNamesAreTakenApart(t *testing.T) {
	flutter := lookup(t, "flutter")
	cases := []struct {
		name, version string
		flavors       []string
	}{
		{"3.47.7-x64", "3.47.7", []string{"x64"}},
		{"3.50.0-0.1.pre-arm64", "3.50.0-0.1.pre", []string{"arm64"}},
		{"3.47.4", "3.47.4", nil},
		{"1.17.0-3.2.pre", "1.17.0-3.2.pre", nil},
		{"3.41.10-ohos-1.0.0", "3.41.10-ohos-1.0.0", []string{"OpenHarmony"}},
		{"3.41.9+ohos-1.0.2", "3.41.9+ohos-1.0.2", []string{"OpenHarmony"}},
	}
	for _, c := range cases {
		parts, ok := flutter.Describe(c.name)
		if !ok || parts.Version != c.version || !reflect.DeepEqual(parts.Flavors, c.flavors) || parts.SourceValue != "" {
			t.Errorf("Describe(%q) = %+v, %v", c.name, parts, ok)
		}
	}
	if _, ok := lookup(t, "nodejs").Describe("24.22.0"); ok {
		t.Error("the names of nodejs have no structure to read")
	}
}

// isPluginDocument tells whether a link goes to the documentation of the plugin:
// a page of its docs folder with a Chinese counterpart, its README, with a
// Chinese README_CN.md where the plugin has one, or its documentation site,
// whose English pages are under /en/ and whose root is the Chinese one.
func isPluginDocument(link Link, plugin string) bool {
	repository := "https://github.com/version-fox/vfox-" + plugin + "/blob/main/"
	site := "https://version-fox.github.io/vfox-" + plugin + "/"
	switch {
	case strings.HasPrefix(link.URL.EN, repository+"docs/"):
		return strings.Contains(link.URL.ZH, "/docs/zh-CN/")
	case link.URL.EN == repository+"README.md":
		return link.URL.ZH == link.URL.EN || link.URL.ZH == repository+"README_CN.md"
	case strings.HasPrefix(link.URL.EN, site+"en/"):
		return link.URL.ZH == site
	default:
		return false
	}
}

func TestReadmeLinksTheChineseReadmeWhereThereIsOne(t *testing.T) {
	// vfox-clang has a README_CN.md on main too, so Chinese readers get it.
	want := map[string]string{
		"erlang": "https://github.com/version-fox/vfox-erlang/blob/main/README_CN.md",
		"clang":  "https://github.com/version-fox/vfox-clang/blob/main/README_CN.md",
	}
	for plugin, zh := range want {
		found := false
		for _, link := range lookup(t, plugin).Docs {
			if strings.HasSuffix(link.URL.EN, "/README.md") {
				found = true
				if link.URL.ZH != zh {
					t.Errorf("the Chinese README of %s is %s, want %s", plugin, link.URL.ZH, zh)
				}
			}
		}
		if !found {
			t.Errorf("%s links no README", plugin)
		}
	}
}

func TestTheNewPluginsOfferWhatTheyWork(t *testing.T) {
	// The names to install were installed with vfox 1.1.0 and each plugin. latest
	// is the first line of each list.
	names := map[string][]string{
		"etcd":   {"latest"},
		"erlang": {"latest"},
		"deno":   {"latest"},
		"groovy": {"latest"},
		"scala":  {"latest"},
		"zig":    {"latest", "nightly"},
		"clang":  {"latest"},
		"elixir": {"latest"},
	}
	for plugin, want := range names {
		var got []string
		for _, shorthand := range lookup(t, plugin).Shorthands {
			got = append(got, shorthand.Name)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s offers %v to install, want %v", plugin, got, want)
		}
	}
	// Only the mirrors of the conda channel that were checked are offered, and
	// GITHUB_URL, which has none, is named in a tip instead.
	conda, ok := lookup(t, "clang").Variable("Conda_Forge")
	if !ok || len(conda.Presets) != 2 || conda.Presets[0].Value != "https://prefix.dev/conda-forge" {
		t.Fatalf("Conda_Forge = %+v", conda)
	}
	if _, ok := lookup(t, "clang").Variable("GITHUB_URL"); ok {
		t.Error("GITHUB_URL has no checked mirror, so it is a tip and no variable")
	}
	// etcd offers no failpoint switch: only some releases build with failpoints.
	if _, ok := lookup(t, "etcd").Variable("BUILD_WITH_FAILPOINT"); ok {
		t.Error("the failpoint build is a tip, not a variable")
	}
	// None of these has filters: deno and etcd have no notes, and the notes of
	// zig join with | and the filters split only at commas and semicolons.
	for _, plugin := range []string{"etcd", "erlang", "deno", "scala", "zig", "clang", "elixir"} {
		if len(lookup(t, plugin).Facets) != 0 {
			t.Errorf("%s offers filters, but its notes give none", plugin)
		}
	}
}

func TestErlangOffersItsPrebuiltBuildsOnLinuxOnly(t *testing.T) {
	// The prebuilt builds were checked on Linux, for three Ubuntu releases. The
	// plugin reads no variable on Windows, and the macOS builds were not checked.
	want := map[string][]string{"linux": {"ubuntu-20.04", "ubuntu-22.04", "ubuntu-24.04"}, "darwin": nil, "windows": nil}
	for goos, expected := range want {
		profile, ok := sourceRegistry(t, Platform{OS: goos, Arch: "amd64"}).Lookup("erlang")
		if !ok {
			t.Fatal("no profile for erlang")
		}
		var values []string
		for _, variable := range profile.Variables {
			if variable.Key != "USE_PREBUILT_OTP" {
				t.Errorf("%s offers %s", goos, variable.Key)
			}
			for _, preset := range variable.Presets {
				values = append(values, preset.Value)
			}
		}
		if !reflect.DeepEqual(values, expected) {
			t.Errorf("%s presets = %v, want %v", goos, values, expected)
		}
	}
}

func TestThePluginsWithADocumentationWebsiteLinkIt(t *testing.T) {
	// The documentation websites that the plugins publish with GitHub Pages, as
	// they were checked on 2026-11-21: vfox-erlang and vfox-etcd have one, and
	// the other plugins with a profile have none. A website comes first in the
	// documents, in English under /en/ and in Chinese at the root.
	withWebsite := map[string]bool{"elixir": true, "erlang": true, "etcd": true}
	for _, plugin := range []string{"java", "nodejs", "flutter", "gradle", "golang", "python", "maven", "php", "dart", "kotlin", "dotnet", "cmake", "etcd", "erlang", "deno", "groovy", "scala", "zig", "clang", "elixir"} {
		profile := lookup(t, plugin)
		base := "https://version-fox.github.io/vfox-" + plugin + "/"
		websites := 0
		for i, link := range profile.Docs {
			if !strings.HasPrefix(link.URL.EN, base) {
				continue
			}
			websites++
			if i != 0 || link.URL.EN != base+"en/" || link.URL.ZH != base {
				t.Errorf("%s: the website comes first, in English under /en/ and in Chinese at the root: %+v", plugin, link)
			}
		}
		if (websites != 0) != withWebsite[plugin] {
			t.Errorf("%s links %d documentation websites, want a website: %v", plugin, websites, withWebsite[plugin])
		}
	}
}

func TestGroovyFiltersItsStagesAndOffersItsMirror(t *testing.T) {
	// The notes of vfox-groovy mark its pre-releases and its incubator releases.
	// VFOX_GROOVY_MIRROR is offered with dlcdn.apache.org only: it keeps only the
	// current releases. The Tsinghua mirror lists them, but refused the downloads.
	groovy := lookup(t, "groovy")
	versions := []core.AvailableVersion{
		{Version: "6.0.0"},
		{Version: "6.0.0-RC-2", Note: "pre-release", HasNote: true},
		{Version: "2.4.5-incubating", Note: "incubating", HasNote: true},
	}
	groups := groovy.Groups(versions)
	wantGroups := []Group{{ID: "stage", Label: groovy.Facets[0].Label, Chips: []Chip{{"pre-release", 1}, {"incubating", 1}}}}
	if !reflect.DeepEqual(groups, wantGroups) {
		t.Fatalf("groups = %+v, want %+v", groups, wantGroups)
	}
	kept := func(value string) []string {
		var names []string
		for _, version := range versions {
			if groovy.Matches(Selection{}.Toggled("stage", value), version) {
				names = append(names, version.Version)
			}
		}
		return names
	}
	if got := kept("pre-release"); !reflect.DeepEqual(got, []string{"6.0.0-RC-2"}) {
		t.Errorf("pre-release = %v", got)
	}
	if got := kept("incubating"); !reflect.DeepEqual(got, []string{"2.4.5-incubating"}) {
		t.Errorf("incubating = %v", got)
	}
	mirror, ok := groovy.Variable("VFOX_GROOVY_MIRROR")
	if !ok {
		t.Fatal("no mirror variable for groovy")
	}
	var values []string
	for _, preset := range mirror.Presets {
		values = append(values, preset.Value)
	}
	wantValues := []string{"https://dlcdn.apache.org/groovy"}
	if !reflect.DeepEqual(values, wantValues) {
		t.Errorf("mirror presets = %v, want %v", values, wantValues)
	}
}

func TestElixirOffersThePrebuiltBuildsOnLinuxOnly(t *testing.T) {
	// The pre-built builds of hex.pm were checked on Linux. The installer of
	// Windows runs before the hex check, and the macOS builds were not checked.
	want := map[string][]string{"linux": {"hex"}, "darwin": nil, "windows": nil}
	for goos, expected := range want {
		profile, ok := sourceRegistry(t, Platform{OS: goos, Arch: "amd64"}).Lookup("elixir")
		if !ok {
			t.Fatal("no profile for elixir")
		}
		var values []string
		for _, variable := range profile.Variables {
			if variable.Key != "VFOX_ELIXIR_MIRROR" {
				t.Errorf("%s offers %s", goos, variable.Key)
			}
			for _, preset := range variable.Presets {
				values = append(values, preset.Value)
			}
		}
		if !reflect.DeepEqual(values, expected) {
			t.Errorf("%s presets = %v, want %v", goos, values, expected)
		}
	}
}
