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

package vfox_test

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
)

func TestParseProjectFile(t *testing.T) {
	got, err := vfox.ParseProjectFile(vfox.ProjectFile, []byte(`# the tools of the project
[tools]
nodejs = "24.11.1" # as vfox use writes it
"java" = { version = "21.0.8-tem", vendor = "temurin" }
golang = { note = "no version" }
python = ""

[other]
tools = 3
`))
	want := []vfox.Requirement{{Sdk: "java", Version: "21.0.8-tem"}, {Sdk: "nodejs", Version: "24.11.1"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%#v %v", got, err)
	}
	if got, err := vfox.ParseProjectFile(vfox.ProjectFile, nil); err != nil || got != nil {
		t.Errorf("%#v %v", got, err)
	}
	for _, content := range []string{"[tools]\nnodejs = 24", "[tools\nnodejs = \"24\""} {
		if _, err := vfox.ParseProjectFile(vfox.ProjectFile, []byte(content)); err == nil || !strings.HasPrefix(err.Error(), vfox.ProjectFile) {
			t.Errorf("%q: %v", content, err)
		}
	}
}

// vfox looks a plugin up whatever the case of its name, which plugins are added under in lower case, so a tool written
// with capitals is that plugin and may be installed; of two that differ in the case alone, the one in lower case stands,
// as in vfox.
func TestAToolWrittenWithCapitalsIsThatPlugin(t *testing.T) {
	got, err := vfox.ParseProjectFile(vfox.ProjectFile, []byte("[tools]\nPathSDK = \"3.12.8\"\nNodeJS = \"24.11.1\"\nnodejs = \"22.21.0\"\n"))
	want := []vfox.Requirement{{Sdk: "nodejs", Version: "22.21.0"}, {Sdk: "pathsdk", Version: "3.12.8"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%#v %v", got, err)
	}
	for _, requirement := range got {
		if refusal := requirement.Refusal(); refusal != "" {
			t.Errorf("%+v is refused: %s", requirement, refusal)
		}
	}
}

// A .tool-versions is read as vfox reads it: a comment and a line with several versions are left out, the last line of a
// name stands, and the name in lower case counts before others.
func TestParseToolVersions(t *testing.T) {
	got := vfox.ParseToolVersions([]byte("# asdf\nnodejs 22.21.0\r\nnodejs\t24.11.1 # the newest\njava 21.0.8 17.0.1\n" +
		"Python 3.12.7\npython 3.11.0\n\ngolang\n"))
	want := []vfox.Requirement{{Sdk: "nodejs", Version: "24.11.1"}, {Sdk: "python", Version: "3.11.0"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%#v", got)
	}
}

// A .vfox.toml may name anything: what is a path is refused as one, what is no
// name or version that vfox takes for its form, and neither reaches vfox.
func TestRequirementRefusal(t *testing.T) {
	got, err := vfox.ParseProjectFile(vfox.ProjectFile, []byte(`[tools]
gradle = "x?/../../../../Documents"
testsdk = { version = "x/../../../../Documents" }
windows = "x\\..\\.."
parent = ".."
"../../x" = "1.0.0"
spaces = "20 || 22"
option = "--all"
at = "1@2"
"a b" = "1"
"my+test" = "1.0.0"
"my.test" = "1.0.0"
MyTest = "1.0.0"
1abc = "1.0.0"
nodejs = "24.11.1"
java = { version = "21.0.8+9-tem" }
`))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]vfox.Refusal{
		"gradle": vfox.RefusedPath, "testsdk": vfox.RefusedPath, "windows": vfox.RefusedPath, "parent": vfox.RefusedPath,
		"../../x": vfox.RefusedPath, "spaces": vfox.RefusedName, "option": vfox.RefusedName, "at": vfox.RefusedName,
		"a b": vfox.RefusedName, "nodejs": "", "java": "",
		// Names of plugins that vfox cannot store.
		"my+test": vfox.RefusedName, "my.test": vfox.RefusedName, "MyTest": vfox.RefusedName, "1abc": vfox.RefusedName,
	}
	if len(got) != len(want) {
		t.Fatalf("%#v", got)
	}
	for _, requirement := range got {
		if refusal := requirement.Refusal(); refusal != want[requirement.Sdk] {
			t.Errorf("%q %q: %q, want %q", requirement.Sdk, requirement.Version, refusal, want[requirement.Sdk])
		}
	}
}

// A .vfox.toml may come from anyone, and BurntSushi/toml v1.6.0 takes time in
// proportion to the square of how deep a table nests: 8 KB of inline tables take
// 0.3 s, 32 KB take 5 s, and a key of 40,000 segments, which has no bracket, takes
// more than fourteen minutes. What nests deeper than MaxProjectDepth is refused
// before it is parsed, with the line.
func TestAProjectFileThatNestsTooDeepIsRefusedBeforeItIsParsed(t *testing.T) {
	rep := strings.Repeat
	for name, c := range map[string]struct {
		content string
		line    int
	}{
		"inline tables":                       {"[tools]\nx = " + rep("{a=", 4000) + "1" + rep("}", 4000) + "\n", 2},
		"inline tables that are not closed":   {"[tools]\nx = " + rep("{a=", 4000) + "1\n", 2},
		"a key of many segments":              {"[tools]\n" + rep("a.", 4000) + "a = 1\n", 2},
		"a key of many segments, spaced":      {"[tools]\n" + rep("a . ", 4000) + "a = 1\n", 2},
		"a header of many segments":           {"[tools." + rep("a.", 4000) + "a]\nb = 1\n", 1},
		"an array of tables of many segments": {"\n\n[[" + rep("a.", 4000) + "a]]\n", 3},
		"the keys of an inline table":         {"[tools]\nx = {" + rep("a.", 4000) + "a = 1}\n", 2},
		"arrays":                              {"[tools]\nx = " + rep("[", 4000) + "1" + rep("]", 4000) + "\n", 2},
		"arrays of inline tables":             {"[tools]\nx = " + rep("[{a=", 2000) + "1" + rep("}]", 2000) + "\n", 2},
		"in an array":                         {"[tools]\nx = [\n1,\n" + rep("{a=", 4000) + "1" + rep("}", 4000) + "]\n", 4},
		"keys of quoted segments":             {"[tools]\n" + rep(`"a".`, 4000) + "a = 1\n", 2},
		"after a long file":                   {"[tools]\n" + rep("a = 1\n", 10000) + rep("b.", 4000) + "b = 1\n", 10002},
	} {
		_, err := vfox.ParseProjectFile(vfox.ProjectFile, []byte(c.content))
		if !errors.Is(err, vfox.ErrProjectTooDeep) || !strings.HasPrefix(err.Error(), fmt.Sprintf("%s: line %d: ", vfox.ProjectFile, c.line)) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// The limit counts each segment of a header and of a key, and each bracket that is
// open: a file may nest as deep as it says, and not one level more.
func TestAProjectFileMayNestAsDeepAsTheLimitSays(t *testing.T) {
	rep := strings.Repeat
	if vfox.MaxProjectDepth != 32 {
		t.Fatalf("the cases are for a limit of 32, not %d", vfox.MaxProjectDepth)
	}
	for name, c := range map[string]struct{ allowed, refused string }{
		// The header of [tools] is one level.
		"a key":    {"[tools]\n" + rep("a.", 30) + "a = 1\n", "[tools]\n" + rep("a.", 31) + "a = 1\n"},
		"a header": {"[" + rep("a.", 31) + "a]\n", "[" + rep("a.", 32) + "a]\n"},
		"arrays":   {"[tools]\nx = " + rep("[", 30) + rep("]", 30) + "\n", "[tools]\nx = " + rep("[", 31) + rep("]", 31) + "\n"},
		// Each inline table is a bracket and the key of a pair.
		"inline tables": {
			"[tools]\nx = " + rep("{a=", 15) + "1" + rep("}", 15) + "\n",
			"[tools]\nx = " + rep("{a=", 16) + "1" + rep("}", 16) + "\n",
		},
		"the segments of a header and of a key": {
			"[a.a.a.a.a.a.a.a.a.a.a.a.a.a.a]\n" + rep("b.", 15) + "b = 1\n",
			"[a.a.a.a.a.a.a.a.a.a.a.a.a.a.a]\n" + rep("b.", 17) + "b = 1\n",
		},
	} {
		if _, err := vfox.ParseProjectFile(vfox.ProjectFile, []byte(c.allowed)); errors.Is(err, vfox.ErrProjectTooDeep) {
			t.Errorf("%s: what the limit allows is refused: %v", name, err)
		}
		if _, err := vfox.ParseProjectFile(vfox.ProjectFile, []byte(c.refused)); !errors.Is(err, vfox.ErrProjectTooDeep) {
			t.Errorf("%s: one level too many is not refused: %v", name, err)
		}
	}
}

// A project file that is as large as may be read is parsed, and one byte more is
// refused.
func TestAProjectFileIsReadUpToTheLimitOfItsSize(t *testing.T) {
	head := "[tools]\nnodejs = \"24.11.1\"\n# "
	content := head + strings.Repeat("x", vfox.MaxProjectFile-len(head))
	got, err := vfox.ParseProjectFile(vfox.ProjectFile, []byte(content))
	if len(content) != vfox.MaxProjectFile || err != nil || !reflect.DeepEqual(got, []vfox.Requirement{{Sdk: "nodejs", Version: "24.11.1"}}) {
		t.Fatalf("%d bytes: %#v %v", len(content), got, err)
	}
	if _, err := vfox.ParseProjectFile(vfox.ProjectFile, []byte(content+"x")); !errors.Is(err, core.ErrTooLarge) || !strings.HasPrefix(err.Error(), vfox.ProjectFile) {
		t.Errorf("%v", err)
	}
}

// What looks like depth and is none is read: brackets in strings, in comments and
// in the keys that are quoted, the dots of numbers and dates, and strings of lines
// whose last quotes touch what ends them.
func TestAProjectFileThatIsOnlyLongToLookAtIsRead(t *testing.T) {
	// B and C stand for forty brackets and forty braces, and the document is the
	// same text each time they are put in.
	fill := strings.NewReplacer("B", strings.Repeat("[", 40), "C", strings.Repeat("{", 40))
	document := fill.Replace(`# a project: B C in a comment
[tools]
nodejs = "24.11.1" # B C
"java" = { version = "21.0.8-tem", vendor = "temB", unlink = true }
'python' = '''C
a literal string of lines B
'''
golang = """
a string of lines with "quotes", ""two"" and \""" an escaped one, B
C and one that ends touching its quotes: ""\\"""
gradle = { version = "8.10", flags = ["--a", ["--b", ["--c"]]], note.deep.deeper = "x" }
"a.b.c.d.e.f.g.h.i.j.k.l.m.n.o.p.q.r.s.t.u.v.w.x.y.z.a.b.c.d.e.f.g.h.i.j" = "1.0"
'q.B' = "2"

[other]
pi = 3.14159
date = 1979-05-27T07:32:00.999-08:00
many = [
  1.5, 2.5, # B
  [[1.5], [2.5]],
  { a.b.c.d = 1.5 },
]
a.b.c.d.e.f.g.h.i.j.k.l.m.n.o.p.q.r.s.t.u.v.w.x.y.z = 1

[[plugins]]
name = "x"
[[plugins]]
name = "y"
`)
	want := []vfox.Requirement{
		{Sdk: "a.b.c.d.e.f.g.h.i.j.k.l.m.n.o.p.q.r.s.t.u.v.w.x.y.z.a.b.c.d.e.f.g.h.i.j", Version: "1.0"},
		{Sdk: "golang", Version: fill.Replace("a string of lines with \"quotes\", \"\"two\"\" and \"\"\" an escaped one, B\nC and one that ends touching its quotes: \"\"\\")},
		{Sdk: "gradle", Version: "8.10"},
		{Sdk: "java", Version: "21.0.8-tem", Unlink: true},
		{Sdk: "nodejs", Version: "24.11.1"},
		{Sdk: "python", Version: fill.Replace("C\na literal string of lines B\n")},
		{Sdk: fill.Replace("q.B"), Version: "2"},
	}
	for name, content := range map[string]string{
		"as it is":      document,
		"with CRLF":     strings.ReplaceAll(document, "\n", "\r\n"),
		"with a prefix": "\n\n  \n" + document,
	} {
		got, err := vfox.ParseProjectFile(vfox.ProjectFile, []byte(content))
		// A CRLF is part of a string of lines, which the parser keeps as it is.
		if name == "with CRLF" && len(got) == len(want) {
			for i := range got {
				got[i].Version = strings.ReplaceAll(got[i].Version, "\r\n", "\n")
			}
		}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %#v %v", name, got, err)
		}
	}
}

// A version with a no-break space, a vertical tab or NUL looks like a version, and
// is none that vfox takes: it is refused as a name, and never offered for
// installing.
func TestARequirementWithABlankOrAControlCharacterIsRefused(t *testing.T) {
	got, err := vfox.ParseProjectFile(vfox.ProjectFile, []byte(`[tools]
gradle = "1.0.0 x"
maven = "1.0.0\u000bx"
zig = "1.0.0\u0000x"
scala = { version = "3.9.0 x" }
nodejs = "24.11.1"
`))
	if err != nil || len(got) != 5 {
		t.Fatalf("%#v %v", got, err)
	}
	for _, requirement := range got {
		want := vfox.RefusedName
		if requirement.Sdk == "nodejs" {
			want = ""
		}
		if refusal := requirement.Refusal(); refusal != want {
			t.Errorf("%q %q: %q, want %q", requirement.Sdk, requirement.Version, refusal, want)
		}
	}
}

// The findings of `vfox link --detect` of vfox 1.1.0, with the paths shortened.
func TestDetect(t *testing.T) {
	findings := core.ProcessOutput{
		ExitCode: 1, Stdout: "Found:\n  finder@21  /opt/jdk 21  (Temurin (LTS))\n  finder@sys  /opt/(x86)\n",
		Stderr: "Use the -y flag to link what was found in non-interactive environments\n",
	}
	runner := testsupport.FixtureRunner().
		On("link --detect finder", findings).
		On("link --detect none", core.ProcessOutput{Stdout: "No new none installations found.\n"}).
		On("link --detect testsdk", core.ProcessOutput{ExitCode: 1, Stderr: "testsdk: the plugin cannot detect SDKs installed elsewhere\n"}).
		On("link --detect broken", core.ProcessOutput{ExitCode: 1, Stderr: "plugin [Detect] method error: cannot look\n"})
	cli := vfox.NewClient(runner, vfox.DefaultLaunchConfig())
	found, err := cli.Detect("finder")
	want := []vfox.DetectedInstall{{Version: "21", Path: "/opt/jdk 21", Note: "Temurin (LTS)"}, {Version: "sys", Path: "/opt/(x86)"}}
	if err != nil || !reflect.DeepEqual(found, want) {
		t.Fatalf("%#v %v", found, err)
	}
	if found, err := cli.Detect("none"); err != nil || len(found) != 0 {
		t.Errorf("%#v %v", found, err)
	}
	if _, err := cli.Detect("testsdk"); !errors.Is(err, vfox.ErrDetectUnsupported) {
		t.Errorf("%v", err)
	}
	var failure *vfox.VfoxError
	if _, err := cli.Detect("broken"); !errors.As(err, &failure) {
		t.Errorf("%v", err)
	}
	if _, err := cli.Detect("--all"); err == nil {
		t.Error("an option as a name")
	}
	cli.SetVersion("1.0.13")
	var outdated *vfox.OutdatedError
	if _, err := cli.Detect("finder"); !errors.As(err, &outdated) {
		t.Errorf("%v", err)
	}
}

func TestCurrentInAProject(t *testing.T) {
	runner := testsupport.FixtureRunner().On("current", core.ProcessOutput{Stdout: "nodejs -> 24.11.1\njava -> N/A \n"})
	cli := vfox.NewClient(runner, vfox.DefaultLaunchConfig())
	current, err := cli.CurrentIn("/work/app")
	if err != nil || len(current) != 2 || current[0].Active != "24.11.1" || !current[0].Installed || current[1].Active != "" {
		t.Fatalf("%#v %v", current, err)
	}
	calls := runner.Calls("current")
	if len(calls) != 1 || calls[0].WorkingDirectory != "/work/app" {
		t.Errorf("%+v", calls)
	}
}

// A vfox that can be changed answers a project with `current --json`, which says
// what is asked for, where, and what stands in for a version that is not
// installed; the line of `vfox current` says the version and the scope only.
func TestTheDetailsOfWhatIsInEffect(t *testing.T) {
	runner := testsupport.FixtureRunner().On("current --json", testsupport.FixtureOutput("current-json-missing", 0))
	cli := vfox.NewClient(runner, vfox.DefaultLaunchConfig())
	cli.SetVersion("1.1.1")
	got, err := cli.CurrentIn("/work/app")
	want := []vfox.CurrentDetail{
		{Sdk: "maven", Required: "9.9.9", Scope: vfox.ScopeGlobal},
		{Sdk: "nodejs", Required: "24.11.1", Scope: vfox.ScopeGlobal, Installed: true, Active: "24.11.1"},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%#v %v", got, err)
	}
	lines := vfox.DetailsOf(vfox.ParseCurrent(testsupport.FixtureOutput("current-missing", 0).Stdout))
	if !reflect.DeepEqual(lines, []vfox.CurrentDetail{
		{Sdk: "maven", Required: "9.9.9", Scope: vfox.ScopeGlobal},
		{Sdk: "nodejs", Required: "24.11.1", Installed: true, Active: "24.11.1"},
	}) {
		t.Errorf("%#v", lines)
	}
	runner.On("current --json", core.ProcessOutput{Stdout: "not json"})
	if _, err := cli.CurrentIn("/work/app"); err == nil {
		t.Error("what is not JSON is no answer")
	}
}

// vfox 1.1.0 prints the stored name of a version: a linked version that is called
// v9.9.9 is listed and current as v9.9.9, and is the current one. Only a vfox
// before it puts a v before the version that `vfox current` prints.
func TestTheCurrentVersionIsTheOneThatVfoxListsWhateverItsName(t *testing.T) {
	list := "All installed sdk versions\n└─┬testsdk\n  ├──v9.9.9 (linked → /opt/sdk)\n  └──1.0.0\n"
	for _, c := range []struct{ vfox, current, want string }{
		{"1.1.0", "testsdk -> v9.9.9\n", "v9.9.9"},
		{"1.1.1", "testsdk -> v9.9.9\n", "v9.9.9"},
		{"", "testsdk -> v9.9.9\n", "v9.9.9"},
		{"1.1.0", "testsdk -> 1.0.0\n", "1.0.0"},
		{"1.0.13", "testsdk -> v1.0.0\n", "1.0.0"},
		{"1.0.13", "testsdk -> vv9.9.9\n", "v9.9.9"},
	} {
		// A vfox that can be changed answers a project with `--json`.
		runner := testsupport.NewFakeProcessRunner().
			On("list", core.ProcessOutput{Stdout: list}).On("current", core.ProcessOutput{Stdout: c.current}).
			On("current --json", core.ProcessOutput{Stdout: `{"sdks":[{"sdk":"testsdk","required":"` + c.want +
				`","scope":"project","installed":true,"active":"` + c.want + `"}]}`})
		cli := vfox.NewClient(runner, vfox.DefaultLaunchConfig())
		cli.SetVersion(c.vfox)
		installed, err := cli.InstalledSdks()
		if err != nil || len(installed) != 1 || !installed[0].HasCurrent || installed[0].Current != c.want ||
			!slices.Contains(installed[0].Versions, installed[0].Current) {
			t.Errorf("vfox %q, %q: %+v %v", c.vfox, c.current, installed, err)
		}
		// What is current in a project is read the same way.
		current, err := cli.CurrentIn("/work/app")
		if err != nil || len(current) != 1 || current[0].Active != c.want {
			t.Errorf("vfox %q, %q in a project: %+v %v", c.vfox, c.current, current, err)
		}
	}
}

func TestTheMarksOfInstalledVersions(t *testing.T) {
	// `vfox list` of vfox 1.1.0, with the paths shortened, and a copy of a vfox
	// after it (`vfox install --as`).
	got := vfox.ParseInstalledTree("All installed sdk versions\n└─┬testsdk\n" +
		"  ├──system (linked → C:\\Program Files (x86)\\sdk) [alias: a1, b2]\n" +
		"  ├──2.0.0 [alias: lts, stable]\n" +
		"  ├──3.12-db (3.12.7)\n" +
		"  └──1.0.0\n")
	want := map[string]core.VersionMarks{
		"system":  {LinkedTo: `C:\Program Files (x86)\sdk`, Aliases: []string{"a1", "b2"}},
		"2.0.0":   {Aliases: []string{"lts", "stable"}},
		"3.12-db": {CopyOf: "3.12.7"},
	}
	if len(got) != 1 || !reflect.DeepEqual(got[0].Versions, []string{"system", "2.0.0", "3.12-db", "1.0.0"}) || !reflect.DeepEqual(got[0].Marks, want) {
		t.Fatalf("%#v", got)
	}
	merged := vfox.MergeInstalledSdks(got, []vfox.CurrentVersion{{Name: "testsdk", Version: "system", HasVersion: true}})
	if len(merged) != 1 || merged[0].Current != "system" || !reflect.DeepEqual(merged[0].Marks, want) {
		t.Errorf("%#v", merged)
	}
}
