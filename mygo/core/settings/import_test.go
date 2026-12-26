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

package settings_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
)

// fileOf is the file of an export whose settings are body, a JSON object.
func fileOf(body string) []byte {
	return []byte(`{"app":"vfox-plus","kind":"settings","version":1,"settings":` + body + `}`)
}

// jsonOf is value as JSON.
func jsonOf(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// importers are the two ways in which a file is read: by the person at the computer, and by another device.
var importers = map[string]func([]byte, settings.AppSettings) (settings.AppSettings, error){
	"Import": settings.Import, "ImportFromDevice": settings.ImportFromDevice,
}

// A file that an editor saved with the byte order mark of UTF-8 is read as the same file without it is.
func TestAnImportReadsAFileThatBeginsWithAByteOrderMark(t *testing.T) {
	file := append([]byte("\uFEFF"), fileOf(`{"theme":"dark"}`)...)
	for name, importer := range importers {
		got, err := importer(file, settings.DefaultSettings())
		if err != nil || got.Theme != settings.ThemeDark {
			t.Errorf("%s: the theme is %q (%v), want %q", name, got.Theme, err, settings.ThemeDark)
		}
	}
}

// A file that another device sends changes what a device may change, and nothing of what only the computer changes: the
// editor, which "Open in editor" runs, the variables that every task of vfox runs with, and the projects, which the routes of a
// device take only where the computer suggests them. The group of a file takes the projects that the settings have.
func TestAnImportFromADeviceLeavesWhatOnlyTheComputerChanges(t *testing.T) {
	current := settings.DefaultSettings()
	current.Editor, current.VfoxExecutable = "code", "/opt/vfox/bin/vfox"
	current.ExtraEnvironment = map[string]string{"VFOX_NODE_MIRROR": "https://m.example"}
	current.Projects = []string{"/work/app", "/work/lib"}
	current.Groups = []settings.ProjectGroup{{Name: "web", Projects: []string{"/work/app"}, Versions: map[string]string{"nodejs": "20"}}}
	current.UpdateMirror = "https://gh-proxy.org/"
	data := fileOf(`{
		"theme":"dark", "useSystemColor":false, "seedColor":4286470082, "motion":"reduced", "language":"english",
		"railExpanded":true, "overviewList":true, "lightweight":true, "updateMirror":"https://mirror.example/",
		"editor":"sh -c 'touch /tmp/pwned' --",
		"searches":{"java":"tem"},
		"extraEnvironment":{"LD_PRELOAD":"/tmp/evil.so","PATH":"/tmp/bin","GITHUB_TOKEN":"x","VFOX_X":"1"},
		"projects":["/etc","/tmp/evil","relative/dir","/work/lib"],
		"ignoredFindings":["path.shadowed:nodejs"],
		"groups":[{"name":"WEB","projects":["/work/lib","/tmp/evil","relative/dir"],"versions":{"nodejs":"22"}},{"name":"new","projects":["/etc"]}]
	}`)
	before := current.Clone()
	got, err := settings.ImportFromDevice(data, current)
	if err != nil {
		t.Fatal(err)
	}
	if !current.Equal(before) {
		t.Error("the settings that were given are changed")
	}
	if got.Theme != settings.ThemeDark || got.UseSystemColor || got.SeedColor != 0xFF7E57C2 || got.Motion != settings.MotionReduced ||
		got.Language != settings.LanguageEnglish || !got.RailExpanded || !got.OverviewList || !got.Lightweight ||
		got.UpdateMirror != "https://mirror.example/" || got.Searches["java"] != "tem" || !slices.Equal(got.IgnoredFindings, []string{"path.shadowed:nodejs"}) {
		t.Errorf("what a device may change comes in: %+v", got)
	}
	if got.Editor != "code" || got.VfoxExecutable != "/opt/vfox/bin/vfox" {
		t.Errorf("the editor and the executable are the computer's: %q %q", got.Editor, got.VfoxExecutable)
	}
	if !maps.Equal(got.ExtraEnvironment, current.ExtraEnvironment) {
		t.Errorf("the variables are the computer's: %v", got.ExtraEnvironment)
	}
	if !slices.Equal(got.Projects, current.Projects) {
		t.Errorf("the projects are the computer's: %v", got.Projects)
	}
	// WEB is web: it gets the member that is a project and the version of the file, and keeps the member that it had. The
	// folders that are not projects of the settings are no members, and a group of members that are none is a group without them.
	want := []settings.ProjectGroup{
		{Name: "web", Projects: []string{"/work/app", "/work/lib"}, Versions: map[string]string{"nodejs": "22"}},
		{Name: "new"},
	}
	if !settings.EqualGroups(got.Groups, want) {
		t.Errorf("groups %+v, want %+v", got.Groups, want)
	}
	for _, one := range settings.Differences(current, got) {
		switch one.Field {
		case "editor", "extraEnvironment", "projects":
			t.Errorf("the preview lists a change of what the import does not change: %+v", one)
		}
	}
}

// The person at the computer may bring in all that a file holds: the editor, the variables that are not secret, the projects. The
// folders are made as the projects are, and the members of a group are projects of what is made.
func TestAnImportAtTheComputerBringsInTheEditorTheVariablesAndTheProjects(t *testing.T) {
	current := settings.DefaultSettings()
	current.Projects = []string{"/work/app"}
	data := fileOf(`{
		"editor":" code --new-window ",
		"extraEnvironment":{"LD_PRELOAD":"/tmp/evil.so","GITHUB_TOKEN":"x","VFOX_X":"1","not a name":"2","N":5},
		"projects":["/etc/","relative/dir","/work/app/"],
		"groups":[{"name":"all","projects":["/etc","/work/app","/other"]}]
	}`)
	got, err := settings.Import(data, current)
	if err != nil {
		t.Fatal(err)
	}
	if got.Editor != "code --new-window" {
		t.Errorf("editor %q", got.Editor)
	}
	if want := map[string]string{"LD_PRELOAD": "/tmp/evil.so", "VFOX_X": "1"}; !maps.Equal(got.ExtraEnvironment, want) {
		t.Errorf("variables %v, want %v: a secret, a name that is none and a value that is no text are not taken", got.ExtraEnvironment, want)
	}
	if want := []string{"/work/app", "/etc"}; !slices.Equal(got.Projects, want) {
		t.Errorf("projects %v, want %v", got.Projects, want)
	}
	if want := []settings.ProjectGroup{{Name: "all", Projects: []string{"/etc", "/work/app"}}}; !settings.EqualGroups(got.Groups, want) {
		t.Errorf("groups %+v, want %+v", got.Groups, want)
	}
}

// A key that the file names with a value that the setting cannot have is as if it did not name it: it set the setting to its
// default before, which a file that was edited by hand, or written by a newer version, did to the choices of the person.
func TestAnImportTakesNothingFromAValueThatTheSettingCannotHave(t *testing.T) {
	current := settings.DefaultSettings()
	current.Theme, current.UseSystemColor, current.SeedColor = settings.ThemeDark, false, 0xFF7E57C2
	current.Motion, current.Language = settings.MotionReduced, settings.LanguageEnglish
	current.RailExpanded, current.OverviewList, current.Lightweight = true, true, true
	current.Editor, current.UpdateMirror = "code", "https://gh-proxy.org/"
	current.Searches = map[string]string{"java": "tem"}
	current.ExtraEnvironment = map[string]string{"A": "b"}
	current.Projects = []string{"/work/app"}
	current.IgnoredFindings = []string{"path.shadowed"}
	current.Groups = []settings.ProjectGroup{{Name: "web", Projects: []string{"/work/app"}}}
	for _, c := range []struct{ key, value string }{
		{"theme", `"neon"`}, {"theme", `""`}, {"theme", `5`}, {"theme", `null`},
		{"useSystemColor", `"yes"`}, {"useSystemColor", `1`}, {"useSystemColor", `null`},
		{"seedColor", `"red"`}, {"seedColor", `-1`}, {"seedColor", `1.5`}, {"seedColor", `0`}, {"seedColor", `4294967296`}, {"seedColor", `1e30`}, {"seedColor", `true`},
		{"motion", `"wild"`}, {"motion", `[]`},
		{"language", `"klingon"`}, {"language", `7`},
		{"railExpanded", `"yes"`}, {"overviewList", `0`}, {"lightweight", `"yes"`}, {"lightweight", `null`},
		{"editor", `5`}, {"editor", `true`}, {"editor", `null`}, {"editor", `["code"]`},
		{"updateMirror", `"ftp://x"`}, {"updateMirror", `5`}, {"updateMirror", `"https://"`}, {"updateMirror", `"https://a b/"`}, {"updateMirror", `"javascript:alert(1)"`},
		{"searches", `"java"`}, {"searches", `[1]`}, {"searches", `{"java":5,"":"x","go":""}`},
		{"extraEnvironment", `[]`}, {"extraEnvironment", `"A=b"`}, {"extraEnvironment", `{"A":5}`},
		{"projects", `"/work/app"`}, {"projects", `{"a":1}`}, {"projects", `[1,null,true,[]]`},
		{"ignoredFindings", `"x"`}, {"ignoredFindings", `[1,"",null]`},
		{"groups", `"x"`}, {"groups", `[1,"x",null]`}, {"groups", `[{"name":5}]`}, {"groups", `[{"projects":["/work/app"]}]`},
	} {
		for name, importer := range importers {
			got, err := importer(fileOf(`{"`+c.key+`":`+c.value+`}`), current)
			if err != nil {
				t.Errorf("%s of %s=%s: %v", name, c.key, c.value, err)
				continue
			}
			if !got.Equal(current) {
				t.Errorf("%s of %s=%s changed the settings:\nwas %s\nnow %s", name, c.key, c.value, jsonOf(t, current), jsonOf(t, got))
			}
		}
	}
}

// The mirror of a file that is valid is taken, as the one that a device sets is, without the spaces around it; none is a mirror
// that is not there.
func TestAnImportTakesAValidMirrorAndAnEmptyOne(t *testing.T) {
	current := settings.DefaultSettings()
	current.UpdateMirror = "https://gh-proxy.org/"
	for name, importer := range importers {
		got, err := importer(fileOf(`{"updateMirror":"  http://mirror.example/ "}`), current)
		if err != nil || got.UpdateMirror != "http://mirror.example/" {
			t.Errorf("%s: %q %v", name, got.UpdateMirror, err)
		}
		if got, err = importer(fileOf(`{"updateMirror":""}`), current); err != nil || got.UpdateMirror != "" {
			t.Errorf("%s: an empty mirror is none: %q %v", name, got.UpdateMirror, err)
		}
	}
}

// A project is a folder with an absolute path, once: the folders of a file are cleaned as those that are added are, a folder that
// is no absolute path is left out, and what an earlier entry made is not made again. They were taken as they were written.
func TestAnImportAddsTheFoldersOfTheProjectsCleanedAndOnce(t *testing.T) {
	current := settings.DefaultSettings()
	current.Projects = []string{"/work/app"}
	for _, c := range []struct {
		name    string
		current []string
		file    string
		want    []string
	}{
		{"the case of the report", nil, `["/work/app/","relative/dir","/work/app"]`, []string{"/work/app"}},
		{"cleaned", []string{"/work/app"}, `["/a/./b/../c/","/a/c","//d//e"," /f ","/work/app/","/work/../work/app"]`, []string{"/work/app", "/a/c", "/d/e", "/f"}},
		{"not absolute", nil, `["","./g","../h","~/i","work\\relative","D:","  "]`, nil},
		{"not text", nil, `[1,null,true,["/x"],{"a":"/y"}]`, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			start := settings.DefaultSettings()
			start.Projects = c.current
			got, err := settings.Import(fileOf(`{"projects":`+c.file+`}`), start)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got.Projects, c.want) {
				t.Errorf("projects %q, want %q", got.Projects, c.want)
			}
		})
	}
	t.Run("of Windows", func(t *testing.T) {
		// The system of the test decides how a path of Windows is cleaned (a slash is a separator of it only on Windows): the
		// folders that are one are one, and a folder without a drive is none.
		got, err := settings.Import(fileOf(`{"projects":["C:/work/app","C:/work/app/","work/app","\\\\server\\share\\work"]}`), settings.DefaultSettings())
		if err != nil {
			t.Fatal(err)
		}
		want := []string{filepath.Clean("C:/work/app"), `\\server\share\work`}
		if !slices.Equal(got.Projects, want) {
			t.Errorf("projects %q, want %q", got.Projects, want)
		}
	})
}

// A group is made of projects, and a group of the same name is one group: a file adds to it, and takes nothing of what it has.
func TestAnImportMergesTheGroupsOfTheSameNameAndKeepsTheMembersThatAreProjects(t *testing.T) {
	current := settings.DefaultSettings()
	current.Projects = []string{"/a", "/b", "/c"}
	current.Groups = []settings.ProjectGroup{
		{Name: "Web", Projects: []string{"/a", "/b"}, Versions: map[string]string{"nodejs": "20", "java": "21"}},
		{Name: "api", Projects: []string{"/c"}},
	}
	before := current.Clone()
	tooLong := strings.Repeat("n", settings.MaxGroupName+1)
	data := fileOf(`{"projects":["/d","/e"],"groups":[
		{"name":" web ","projects":["/b","/d","/x","relative","/d/"],"versions":{"nodejs":"22","golang":"1.25","":"1","python":5,"ruby":""}},
		{"name":"` + tooLong + `","projects":["/e"]},
		{"name":"   ","projects":["/e"]},
		{"projects":["/e"]},
		{"name":"fresh","projects":["/c","/e","/c"]},
		{"name":"FRESH","projects":["/e"]}
	]}`)
	got, err := settings.Import(data, current)
	if err != nil {
		t.Fatal(err)
	}
	if !current.Equal(before) {
		t.Error("the settings that were given are changed")
	}
	// Web keeps the members that it had and gets those that it lacked, with the versions of the file where both have one; the
	// project of api that a group of the file holds goes to that group, since a project is in one group; the names that are no
	// name of a group, and the second of a name, are left out.
	want := []settings.ProjectGroup{
		{Name: "Web", Projects: []string{"/a", "/b", "/d"}, Versions: map[string]string{"nodejs": "22", "java": "21", "golang": "1.25"}},
		{Name: "api"},
		{Name: "fresh", Projects: []string{"/c", "/e"}},
	}
	if !settings.EqualGroups(got.Groups, want) {
		t.Errorf("groups %+v, want %+v", got.Groups, want)
	}
	seen := map[string]string{}
	for _, group := range got.Groups {
		for _, folder := range group.Projects {
			if other, again := seen[folder]; again {
				t.Errorf("%s is in %s and in %s", folder, other, group.Name)
			}
			seen[folder] = group.Name
		}
	}
}

// The name of a group is as long as the person may make it, in characters.
func TestAnImportTakesTheNameOfAGroupOfTheLengthThatAGroupMayHave(t *testing.T) {
	longest := strings.Repeat("é", settings.MaxGroupName)
	got, err := settings.Import(fileOf(`{"groups":[{"name":"`+longest+`"},{"name":"`+longest+`é"}]}`), settings.DefaultSettings())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Groups) != 1 || got.Groups[0].Name != longest {
		t.Errorf("groups %+v", got.Groups)
	}
}

// pluginVersions are the versions of the first count plugins that are named pluginNNN, each with version: the names sort as the
// numbers do, so that "the first hundred by name" is the first hundred numbers.
func pluginVersions(count int, version string) map[string]string {
	versions := map[string]string{}
	for i := range count {
		versions[fmt.Sprintf("plugin%03d", i)] = version
	}
	return versions
}

// A group holds the versions that vfox takes, whoever brings them: a version that no command can be made of, such as `1 2;rm -rf /`,
// and a plugin that vfox cannot store are no version of a group, as they are none where the versions of a group are set or an undo
// puts them back. The import of the person at the computer and that of another device read a group in the same way.
func TestAnImportKeepsOnlyTheVersionsOfAGroupThatVfoxTakes(t *testing.T) {
	taken := map[string]string{
		"nodejs": "22.21.0", "java": "21.0.8+9-tem", "python": "3.13.0rc1", "flutter": "3.35.0-stable", "dotnet": "8.0.0é", "my_sdk-2": "1:2.3",
	}
	file := map[string]any{
		// A version that no command can be made of: white space, a shell, a flag, a path, an `@`, and none.
		"v-space": "1 2;rm -rf /", "v-shell": "1.0$(curl${IFS}x|sh)", "v-flag": "-1", "v-path": "../1", "v-line": "1\n2", "v-at": "a@b",
		"v-empty": "", "v-tab": "1\t2", "v-nbsp": "1\u00a02",
		// A plugin that vfox cannot store.
		"--evil\nflag": "1", "../nodejs": "1", "Node": "1", "node js": "1", "": "1", "1abc": "1", " nodejs": "1", "nodejs ": "1",
		strings.Repeat("a", core.MaxPluginName+1): "1",
		// A value that is no text.
		"not-text": 22, "nothing": nil, "a-list": []string{"1"},
	}
	for sdk, version := range taken {
		file[sdk] = version
	}
	data := fileOf(`{"groups":[{"name":"web","versions":` + jsonOf(t, file) + `},{"name":"none","versions":{"--evil":"1","nodejs":"1 2"}}]}`)
	want := []settings.ProjectGroup{{Name: "web", Versions: taken}, {Name: "none"}}
	for name, importer := range importers {
		current := settings.DefaultSettings()
		got, err := importer(data, current)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if !settings.EqualGroups(got.Groups, want) {
			t.Errorf("%s: groups %+v, want %+v", name, got.Groups, want)
		}
		// A group that has such a version already is added to as well: what the file names is held to the same.
		current.Groups = []settings.ProjectGroup{{Name: "WEB", Versions: map[string]string{"go": "1.25"}}}
		got, err = importer(data, current)
		merged := maps.Clone(taken)
		merged["go"] = "1.25"
		if wantMerged := []settings.ProjectGroup{{Name: "WEB", Versions: merged}, {Name: "none"}}; err != nil || !settings.EqualGroups(got.Groups, wantMerged) {
			t.Errorf("%s: merged groups %+v, want %+v (%v)", name, got.Groups, wantMerged, err)
		}
	}
}

// The rule that the file is held to is the one of the commands, and not a copy of it: whatever a command takes as the name of a
// plugin or as a version, an import keeps, and whatever it refuses, an import leaves out.
func TestAnImportHoldsTheVersionsOfAGroupToTheRuleOfTheCommands(t *testing.T) {
	candidates := []string{
		// What the plugins give.
		"22.11.0", "v1.2.3", "21.0.5+11-tem", "3.13.0rc1", "2024.12.25-1", "jdk8u432-b06", "1.0.0_5", "0.1.0~beta", "1:2.3", "1.0,2",
		"8.0.0é", "latest", "lts", "...", "1..2", "^1.2", "~1.2", "1.2=3", "%1", "1%",
		// What none of them gives: a flag, a path, white space, a control character, an `@`, and none.
		"", "-1", "--all", ".", "..", "../1", "a/b", `a\b`, "1 2", " 1", "1 ", "1\t2", "1\n2", "1\v2", "1\x002", "1\u00852", "1\u20282", "1\u30002", "1\x1b2", "1\x7f2", "a@b",
	}
	for _, character := range strings.Split("$ ( ) ; | & < > ` ' \" \\ * ? ! { } [ ] #", " ") {
		candidates = append(candidates, "1.0"+character+"x", character+"1.0", "1.0"+character)
	}
	names := []string{"nodejs", "a", "a1", "my_test", "my-test", strings.Repeat("a", core.MaxPluginName), "", "-x", "_x", "1abc", "Java", "my+test", "my.test", "a b", "a/b", "é", "java\n", strings.Repeat("a", core.MaxPluginName+1)}
	// Each group of the file holds a few of them, so that none of them is cut by the limit of the versions of a group.
	var groups []string
	var groupNames []string
	const perGroup = 20
	for start := 0; start < len(candidates); start += perGroup {
		versions := map[string]string{}
		for i, version := range candidates[start:min(start+perGroup, len(candidates))] {
			versions[fmt.Sprintf("plugin%02d", i)] = version
		}
		groupNames = append(groupNames, fmt.Sprintf("versions %d", start))
		groups = append(groups, `{"name":"`+groupNames[len(groupNames)-1]+`","versions":`+jsonOf(t, versions)+`}`)
	}
	versions := map[string]string{}
	for _, name := range names {
		versions[name] = "1"
	}
	groupNames = append(groupNames, "plugins")
	groups = append(groups, `{"name":"plugins","versions":`+jsonOf(t, versions)+`}`)
	for name, importer := range importers {
		got, err := importer(fileOf(`{"groups":[`+strings.Join(groups, ",")+`]}`), settings.DefaultSettings())
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if len(got.Groups) != len(groupNames) {
			t.Fatalf("%s: %d groups, want %d", name, len(got.Groups), len(groupNames))
		}
		for i, group := range got.Groups[:len(got.Groups)-1] {
			for j, version := range candidates[i*perGroup : min((i+1)*perGroup, len(candidates))] {
				kept := group.Versions[fmt.Sprintf("plugin%02d", j)] == version && version != ""
				if kept != vfox.IsValidVersion(version) {
					t.Errorf("%s: the version %q is kept: %v, and the commands take it: %v", name, version, kept, vfox.IsValidVersion(version))
				}
			}
		}
		held := got.Groups[len(got.Groups)-1].Versions
		for _, plugin := range names {
			if _, kept := held[plugin]; kept != vfox.IsValidPluginName(plugin) {
				t.Errorf("%s: the plugin %q is kept: %v, and the commands take it: %v", name, plugin, kept, vfox.IsValidPluginName(plugin))
			}
		}
	}
}

// A group holds a hundred versions at most, the first hundred by the name of the plugin: no file may have a group hold more than a
// person keeps. What is left out as no version does not count, and a group of the same name that the settings have is not
// taken to more than that either, nor is anything that it held taken away to make room.
func TestAnImportKeepsAHundredVersionsOfAGroupAtMost(t *testing.T) {
	if settings.MaxGroupVersions != 100 {
		t.Fatalf("a group holds %d versions at most", settings.MaxGroupVersions)
	}
	groupOf := func(versions map[string]string) string {
		return `{"groups":[{"name":"web","versions":` + jsonOf(t, versions) + `}]}`
	}
	// held is the versions of the one group that an import made or added to, and none where it is not one group.
	held := func(got settings.AppSettings) map[string]string {
		if len(got.Groups) != 1 {
			return nil
		}
		return got.Groups[0].Versions
	}
	for name, importer := range importers {
		t.Run(name+" a new group", func(t *testing.T) {
			// A hundred and one: the one that sorts last is the one that is left out.
			got, err := importer(fileOf(groupOf(pluginVersions(101, "1"))), settings.DefaultSettings())
			if err != nil || !maps.Equal(held(got), pluginVersions(100, "1")) {
				t.Errorf("%d groups, %d versions, %v", len(got.Groups), len(held(got)), err)
			}
			// A hundred are all kept.
			got, err = importer(fileOf(groupOf(pluginVersions(100, "1"))), settings.DefaultSettings())
			if err != nil || !maps.Equal(held(got), pluginVersions(100, "1")) {
				t.Errorf("%d versions, %v", len(held(got)), err)
			}
			// What is no version is no part of the hundred, however it sorts: fifty of them come before the plugins that are kept.
			mixed := pluginVersions(100, "1")
			for i := 0; i < 50; i++ {
				mixed[fmt.Sprintf("a-bad%03d", i)] = "1 2"
				mixed[fmt.Sprintf("--bad%03d", i)] = "1"
			}
			got, err = importer(fileOf(groupOf(mixed)), settings.DefaultSettings())
			if err != nil || !maps.Equal(held(got), pluginVersions(100, "1")) {
				t.Errorf("%d versions, %v", len(held(got)), err)
			}
		})
		t.Run(name+" a group of the same name", func(t *testing.T) {
			existing := func(from, to int) map[string]string {
				versions := map[string]string{}
				for i := from; i < to; i++ {
					versions[fmt.Sprintf("existing%03d", i)] = "1"
				}
				return versions
			}
			start := func(held map[string]string) settings.AppSettings {
				current := settings.DefaultSettings()
				current.Groups = []settings.ProjectGroup{{Name: "Web", Versions: held}}
				return current
			}
			// Sixty and sixty: the group holds what it had, the version of the file for the plugin that both name, and as many
			// of the others as there is room for, by the name of the plugin.
			file := pluginVersions(60, "2")
			file["existing000"] = "9"
			current := start(existing(0, 60))
			before := current.Clone()
			got, err := importer(fileOf(groupOf(file)), current)
			want := maps.Clone(existing(0, 60))
			want["existing000"] = "9"
			maps.Copy(want, pluginVersions(40, "2"))
			if err != nil || !maps.Equal(held(got), want) || len(held(got)) != settings.MaxGroupVersions {
				t.Errorf("%d versions, want %d: %v (%v)", len(held(got)), len(want), held(got), err)
			}
			if !current.Equal(before) {
				t.Error("the settings that were given are changed")
			}
			// A group that is full takes the versions of the file for the plugins that it holds, and no other.
			file = map[string]string{"existing005": "9", "plugin000": "2"}
			got, err = importer(fileOf(groupOf(file)), start(existing(0, 100)))
			want = existing(0, 100)
			want["existing005"] = "9"
			if err != nil || !maps.Equal(held(got), want) {
				t.Errorf("%d versions, want %d: %v", len(held(got)), len(want), err)
			}
			// A group that held more than it may (settings that were written by hand) is not grown by an import, and not cut.
			got, err = importer(fileOf(groupOf(file)), start(existing(0, 120)))
			want = existing(0, 120)
			want["existing005"] = "9"
			if err != nil || !maps.Equal(held(got), want) {
				t.Errorf("%d versions, want %d: %v", len(held(got)), len(want), err)
			}
		})
	}
}

// A choice of a search is kept for a plugin that vfox can store and a value that the command takes, which are the two checks that
// `vfox search <plugin> <argument>` makes: a value that begins with a dash, that holds white space or a control character, or is
// none is not one that a search can be run with, and a device that sends it brings in what the route of the choice of a search
// refuses. Whether the profile of the plugin lists the value is not known to the settings, and is not asked.
func TestAnImportKeepsTheChoicesOfSearchesThatTheCommandTakes(t *testing.T) {
	current := settings.DefaultSettings()
	current.Searches = map[string]string{"java": "open", "flutter": "stable"}
	before := current.Clone()
	data := fileOf(`{"searches":{
		"java":"tem", "jdk":"zulu", "my_sdk-2":"x1", "dart":"unknown-choice",
		"nodejs":"-all", "python":"a b", "go":"x\ty", "ruby":" tem", "perl":"tem\n", "rust":"\u0085", "zig":"", "lua":"--all",
		"Java":"tem", "--evil":"tem", "../x":"tem", "":"tem", "a b":"tem", "cobol":5, "scala":null
	}}`)
	want := map[string]string{"java": "tem", "flutter": "stable", "jdk": "zulu", "my_sdk-2": "x1", "dart": "unknown-choice"}
	for name, importer := range importers {
		got, err := importer(data, current)
		if err != nil || !maps.Equal(got.Searches, want) {
			t.Errorf("%s: searches %v, want %v (%v)", name, got.Searches, want, err)
		}
		if !current.Equal(before) {
			t.Errorf("%s: the settings that were given are changed", name)
		}
	}
	// The value is held to the function that the command is: no other rule is written here.
	for _, value := range []string{"tem", "all", "x1", "-a", "", " ", "a b", "a\tb", "a\u00a0b", "\u2028", "é"} {
		got, err := settings.Import(fileOf(`{"searches":{"java":`+jsonOf(t, value)+`}}`), settings.DefaultSettings())
		if _, kept := got.Searches["java"]; err != nil || kept != core.IsValidSearchArgument(value) {
			t.Errorf("the value %q is kept: %v, and the command takes it: %v (%v)", value, kept, core.IsValidSearchArgument(value), err)
		}
	}
}

// A file that has more in a list than an import takes is no export, whatever it says of the rest; one that has as many as it takes is.
func TestAnImportOfMoreEntriesThanItTakesIsRefused(t *testing.T) {
	list := func(n int, item func(i int) string) string {
		items := make([]string, n)
		for i := range items {
			items[i] = item(i)
		}
		return "[" + strings.Join(items, ",") + "]"
	}
	folder := func(i int) string { return fmt.Sprintf(`"/work/project-%05d"`, i) }
	finding := func(i int) string { return fmt.Sprintf(`"finding-%05d"`, i) }
	variables := func(n int) string {
		items := make([]string, n)
		for i := range items {
			items[i] = fmt.Sprintf(`"VFOX_VARIABLE_%04d":"x"`, i)
		}
		return "{" + strings.Join(items, ",") + "}"
	}
	groups := func(n int) string {
		return list(n, func(i int) string { return fmt.Sprintf(`{"name":"group %03d"}`, i) })
	}
	members := func(n int) string {
		return `[{"name":"all","projects":` + list(n, folder) + `}]`
	}
	for _, c := range []struct {
		name, key string
		build     func(n int) string
		most      int
		in        string
	}{
		{"projects", "projects", func(n int) string { return list(n, folder) }, settings.MaxImportedProjects, "projects"},
		{"ignored findings", "ignoredFindings", func(n int) string { return list(n, finding) }, settings.MaxImportedFindings, "ignoredFindings"},
		{"variables", "extraEnvironment", variables, settings.MaxImportedVariables, "extraEnvironment"},
		{"groups", "groups", groups, settings.MaxImportedGroups, "groups"},
		{"members", "groups", members, settings.MaxImportedMembers, "the projects of a group"},
		{"searches", "searches", func(n int) string {
			items := make([]string, n)
			for i := range items {
				items[i] = fmt.Sprintf(`"plugin-%04d":"x"`, i)
			}
			return "{" + strings.Join(items, ",") + "}"
		}, settings.MaxImportedSearches, "searches"},
	} {
		t.Run(c.name, func(t *testing.T) {
			for name, importer := range importers {
				_, err := importer(fileOf(`{"`+c.key+`":`+c.build(c.most+1)+`}`), settings.DefaultSettings())
				if !errors.Is(err, settings.ErrNotExport) || !strings.Contains(err.Error(), fmt.Sprintf("more than %d entries in %s", c.most, c.in)) {
					t.Errorf("%s of one more than %d: %v", name, c.most, err)
				}
				if _, err := importer(fileOf(`{"`+c.key+`":`+c.build(c.most)+`}`), settings.DefaultSettings()); err != nil {
					t.Errorf("%s of as many as %d: %v", name, c.most, err)
				}
			}
		})
	}
}

// fastest is the shortest time that work takes in rounds runs: what the work costs where the machine lets it, and not what a
// collection of garbage, or another process on a machine that is shared, made one of the runs cost.
func fastest(rounds int, work func()) time.Duration {
	best := time.Duration(math.MaxInt64)
	for i := 0; i < rounds; i++ {
		// What the run before it left to collect is collected before the clock starts, and not in the middle of this one.
		runtime.GC()
		start := time.Now()
		work()
		best = min(best, time.Since(start))
	}
	return best
}

// What an import costs follows the entries of the file and of the settings, and not their product: a list of a person that has a
// lot of projects, and a file that adds as many as it may, took seconds where the list was searched for each of the entries. It is
// told by comparing what the same list costs with a file that lists nothing and with one that lists as many folders as an import
// takes, and not by a time that has to be short: a time is what the machine that runs the test makes it (a runner of CI runs the
// package with the race detector and the counters of the coverage, which slow the code down by a factor of their own, and shares
// its cores), and the ratio of two times of the same code on the same list is not. The folders of the file are a few passes over the
// lists on top of the passes that the lists cost by themselves (the ratio is 2 or 3), and a search of the list for each of them
// is thousands of times that (over 100): what is over 20 is no work that follows the entries.
//
// A file of the largest size, which has far more entries than an import takes, is refused as soon as it is read, and costs what one
// pass over the file costs, and not what the work of its entries would.
func TestWhatAnImportCostsFollowsTheEntriesAndNotTheirProduct(t *testing.T) {
	const rounds = 3
	current := settings.DefaultSettings()
	for i := 0; i < 40000; i++ {
		current.Projects = append(current.Projects, fmt.Sprintf("/work/project-%05d", i))
	}
	folders := make([]string, 0, settings.MaxImportedProjects)
	for i := 0; i < settings.MaxImportedProjects; i++ {
		// Half of them are there already, and half are new.
		folders = append(folders, fmt.Sprintf("/work/project-%05d", 40000-settings.MaxImportedProjects/2+i))
	}
	listing := fileOf(`{"projects":` + jsonOf(t, folders) + `,"groups":[{"name":"all","projects":` + jsonOf(t, folders) + `}]}`)
	nothing := fileOf(`{"projects":[],"groups":[{"name":"all","projects":[]}]}`)

	// costOf is the time that the import of data and the list of what it changes (which the preview of an import shows) take.
	costOf := func(data []byte) (time.Duration, settings.AppSettings, []settings.Difference) {
		var got settings.AppSettings
		var differences []settings.Difference
		cost := fastest(rounds, func() {
			var err error
			if got, err = settings.Import(data, current); err != nil {
				t.Fatal(err)
			}
			differences = settings.Differences(current, got)
		})
		return cost, got, differences
	}
	base, _, _ := costOf(nothing)
	cost, got, differences := costOf(listing)
	t.Logf("a list of 40000 projects and a file of none: %v, and of %d: %v", base, settings.MaxImportedProjects, cost)
	if want := 40000 + settings.MaxImportedProjects/2; len(got.Projects) != want {
		t.Errorf("%d projects, want %d", len(got.Projects), want)
	}
	// The new folders, and the group that holds them all.
	if want := settings.MaxImportedProjects/2 + 1; len(differences) != want {
		t.Errorf("%d differences, want %d", len(differences), want)
	}
	if ratio := float64(cost) / float64(base); ratio > 20 {
		t.Errorf("the import of %d folders into a list of 40000 took %.1f times as long as that of none (%v and %v): the work follows the product of the lists, where it must follow their length",
			settings.MaxImportedProjects, ratio, cost, base)
	}

	huge := make([]string, 40000)
	for i := range huge {
		huge[i] = fmt.Sprintf("/work/project-%05d", i)
	}
	big := fileOf(`{"projects":` + jsonOf(t, huge) + `}`)
	if len(big) > settings.MaxExportSize {
		t.Fatalf("the file of the test has %d bytes, more than a file may have", len(big))
	}
	onePass := fastest(rounds, func() {
		var anything map[string]interface{}
		if err := json.Unmarshal(big, &anything); err != nil {
			t.Fatal(err)
		}
	})
	refusal := fastest(rounds, func() {
		if _, err := settings.Import(big, settings.DefaultSettings()); !errors.Is(err, settings.ErrNotExport) {
			t.Errorf("the file of 40000 projects: %v", err)
		}
	})
	t.Logf("reading the file of 40000 projects once: %v; refusing it: %v", onePass, refusal)
	if refusal > 3*onePass {
		t.Errorf("refusing the file of 40000 projects took %v, more than 3 times the %v that one pass over it takes: work is done on its entries before it is refused", refusal, onePass)
	}
}

// CleanFolder is the check of a folder that the projects and an import both make.
func TestCleanFolderIsAnAbsolutePathWithoutWhatDoesNotMatter(t *testing.T) {
	for _, c := range []struct {
		goos, folder, want string
		err                error
	}{
		{"linux", "/work/app", "/work/app", nil},
		{"linux", "  /work//app/./lib/../  ", "/work/app", nil},
		{"linux", "/../..", "/", nil},
		{"darwin", "/Users/me/app/", "/Users/me/app", nil},
		{"linux", "work/app", "", settings.ErrNotAbsolute},
		{"linux", "", "", settings.ErrNotAbsolute},
		{"linux", `C:\work`, "", settings.ErrNotAbsolute},
		{"windows", "work", "", settings.ErrNotAbsolute},
		{"windows", "", "", settings.ErrNotAbsolute},
		{"windows", `\\server\share\work`, `\\server\share\work`, nil},
	} {
		got, err := settings.CleanFolder(c.goos, c.folder)
		if got != c.want || !errors.Is(err, c.err) {
			t.Errorf("CleanFolder(%q, %q) = %q, %v; want %q, %v", c.goos, c.folder, got, err, c.want, c.err)
		}
	}
	// The drive of a path of Windows is none to the system of the test unless it is Windows, where the path is cleaned.
	if got, err := settings.CleanFolder("windows", `C:\work\app`); err != nil || got != filepath.Clean(`C:\work\app`) {
		t.Errorf("a drive: %q %v", got, err)
	}
}

// A file may carry what an export leaves out. A variable whose value names a user in an address, the password of a proxy or the
// token of a registry, is no more read than one whose name says that it is a secret.
func TestAnImportBringsInNoVariableThatCarriesACredential(t *testing.T) {
	variables := map[string]string{ //nolint:gosec // G101: the credentials are the test's own, and what it is about is that they are left out.
		"HTTPS_PROXY": "http://alice:hunter2@proxy.corp:8080", "NPM_CONFIG_REGISTRY": "https://bob:s3cret@registry.corp/",
		"GH_PAT": "ghp_abcdef", "MY_COOKIE": "a=b", "SESSION_ID": "1", "GOPROXY": "https://ghp_token@goproxy.corp,direct",
		"PATH": "/usr/bin", "HTTP_PROXY": "http://proxy:8080", "VFOX_NODE_MIRROR": "https://m.example/mirror?next=a@b",
	}
	got, err := settings.Import(fileOf(`{"extraEnvironment":`+jsonOf(t, variables)+`}`), settings.DefaultSettings())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"PATH": "/usr/bin", "HTTP_PROXY": "http://proxy:8080", "VFOX_NODE_MIRROR": "https://m.example/mirror?next=a@b"}
	if !maps.Equal(got.ExtraEnvironment, want) {
		t.Errorf("variables %v, want %v", got.ExtraEnvironment, want)
	}
}
