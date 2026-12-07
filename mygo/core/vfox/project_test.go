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
	"reflect"
	"slices"
	"strings"
	"testing"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
)

func TestParseProjectFile(t *testing.T) {
	got, err := vfox.ParseProjectFile([]byte(`# the tools of the project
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
	if got, err := vfox.ParseProjectFile(nil); err != nil || got != nil {
		t.Errorf("%#v %v", got, err)
	}
	for _, content := range []string{"[tools]\nnodejs = 24", "[tools\nnodejs = \"24\""} {
		if _, err := vfox.ParseProjectFile([]byte(content)); err == nil || !strings.HasPrefix(err.Error(), vfox.ProjectFile) {
			t.Errorf("%q: %v", content, err)
		}
	}
}

// A .vfox.toml may name anything: what is a path is refused as one, what is no
// name or version that vfox takes for its form, and neither reaches vfox.
func TestRequirementRefusal(t *testing.T) {
	got, err := vfox.ParseProjectFile([]byte(`[tools]
gradle = "x?/../../../../Documents"
testsdk = { version = "x/../../../../Documents" }
windows = "x\\..\\.."
parent = ".."
"../../x" = "1.0.0"
spaces = "20 || 22"
option = "--all"
at = "1@2"
"a b" = "1"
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

// A version with a no-break space, a vertical tab or NUL looks like a version, and
// is none that vfox takes: it is refused as a name, and never offered for
// installing.
func TestARequirementWithABlankOrAControlCharacterIsRefused(t *testing.T) {
	got, err := vfox.ParseProjectFile([]byte(`[tools]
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
	if err != nil || len(current) != 2 || !current[0].HasVersion || current[1].HasVersion {
		t.Fatalf("%#v %v", current, err)
	}
	calls := runner.Calls("current")
	if len(calls) != 1 || calls[0].WorkingDirectory != "/work/app" {
		t.Errorf("%+v", calls)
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
		runner := testsupport.NewFakeProcessRunner().
			On("list", core.ProcessOutput{Stdout: list}).On("current", core.ProcessOutput{Stdout: c.current})
		cli := vfox.NewClient(runner, vfox.DefaultLaunchConfig())
		cli.SetVersion(c.vfox)
		installed, err := cli.InstalledSdks()
		if err != nil || len(installed) != 1 || !installed[0].HasCurrent || installed[0].Current != c.want ||
			!slices.Contains(installed[0].Versions, installed[0].Current) {
			t.Errorf("vfox %q, %q: %+v %v", c.vfox, c.current, installed, err)
		}
		// What is current in a project is read the same way.
		current, err := cli.CurrentIn("/work/app")
		if err != nil || len(current) != 1 || current[0].Version != c.want {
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
