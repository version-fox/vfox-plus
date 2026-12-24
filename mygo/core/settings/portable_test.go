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
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
)

func exportedSettings() settings.AppSettings {
	current := settings.DefaultSettings()
	current.Theme = settings.ThemeDark
	current.Editor = "code"
	current.VfoxExecutable = "/opt/vfox/bin/vfox"
	current.WebRemote, current.WebPort, current.WebKey = true, 9000, "/home/me/key.pem"
	current.SSHHosts = []settings.SSHHost{{ID: "ssh:1", Name: "box", Destination: "box.example"}}
	current.ExtraEnvironment = map[string]string{"VFOX_NODE_MIRROR": "https://m.example", "GITHUB_TOKEN": "ghp_x", "NPM_API_KEY": "k", "MY_KEY": "k"}
	current.Projects = []string{"/work/app"}
	current.Groups = []settings.ProjectGroup{{Name: "web", Projects: []string{"/work/app"}, Versions: map[string]string{"nodejs": "22"}}}
	current.Environments = map[string]settings.EnvironmentSettings{"wsl:x": {Projects: []string{"/home/x"}}}
	return current
}

func TestAnExportHoldsNothingOfTheComputerNorSecret(t *testing.T) {
	data, err := settings.Export(exportedSettings())
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, leaked := range []string{"/opt/vfox", "9000", "key.pem", "box.example", "ghp_x", "NPM_API_KEY", "MY_KEY", "wsl:x", "webRemote"} {
		if strings.Contains(text, leaked) {
			t.Errorf("the export holds %q:\n%s", leaked, text)
		}
	}
	for _, kept := range []string{`"app": "vfox-plus"`, `"theme": "dark"`, `"editor": "code"`, "VFOX_NODE_MIRROR", "/work/app", `"nodejs": "22"`} {
		if !strings.Contains(text, kept) {
			t.Errorf("the export lacks %q:\n%s", kept, text)
		}
	}
}

func TestAnImportAddsAndChangesAndTakesNothingAway(t *testing.T) {
	data, err := settings.Export(exportedSettings())
	if err != nil {
		t.Fatal(err)
	}
	current := settings.DefaultSettings()
	current.Projects = []string{"/other"}
	current.Groups = []settings.ProjectGroup{{Name: "old", Projects: []string{"/work/app", "/other"}}}
	current.VfoxExecutable = "/mine/vfox"
	result, err := settings.Import(data, current)
	if err != nil {
		t.Fatal(err)
	}
	if result.Theme != settings.ThemeDark || result.Editor != "code" || result.VfoxExecutable != "/mine/vfox" {
		t.Errorf("%+v", result)
	}
	if strings.Join(result.Projects, ",") != "/other,/work/app" {
		t.Errorf("projects are added: %v", result.Projects)
	}
	if len(result.Groups) != 2 || len(result.Groups[0].Projects) != 1 || result.Groups[0].Projects[0] != "/other" || result.Groups[1].Name != "web" {
		t.Errorf("a project is in one group: %+v", result.Groups)
	}
	if len(current.Groups[0].Projects) != 2 || current.Theme == settings.ThemeDark {
		t.Error("the settings that were given are not changed")
	}
	differences := settings.Differences(current, result)
	fields := map[string]bool{}
	for _, one := range differences {
		fields[one.Field] = true
	}
	for _, field := range []string{"theme", "editor", "projects", "groups", "extraEnvironment"} {
		if !fields[field] {
			t.Errorf("no difference of %s in %+v", field, differences)
		}
	}
	if fields["language"] || fields["motion"] {
		t.Errorf("what does not change is not listed: %+v", differences)
	}
	if again := settings.Differences(result, result); len(again) != 0 {
		t.Errorf("%+v", again)
	}
}

func TestAnImportOfAnOlderVersionThatChoseThePictureOfTheInstallationsStillComesIn(t *testing.T) {
	// The older exports had activityView among the preferences. It is no choice now: the file is no less an export, what else it
	// says comes in, and what is written afterwards, and what the next export holds, has no trace of it.
	text := `{"app":"vfox-plus","kind":"settings","version":1,"settings":{"theme":"dark","activityView":"orbit","overviewList":true}}`
	result, err := settings.Import([]byte(text), settings.DefaultSettings())
	if err != nil {
		t.Fatal(err)
	}
	if result.Theme != settings.ThemeDark || !result.OverviewList {
		t.Errorf("the other preferences come in: %+v", result)
	}
	if _, kept := result.Unknown["activityView"]; kept {
		t.Error("the choice is kept as an unknown key")
	}
	written, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	exported, err := settings.Export(result)
	if err != nil {
		t.Fatal(err)
	}
	for name, raw := range map[string]string{"the settings": string(written), "the next export": string(exported)} {
		if strings.Contains(raw, "activityView") {
			t.Errorf("%s hold the retired choice: %s", name, raw)
		}
	}
	for _, one := range settings.Differences(settings.DefaultSettings(), result) {
		if one.Field == "activityView" {
			t.Errorf("the retired choice is listed as a difference: %+v", one)
		}
	}
}

func TestAnImportOfSomethingElseIsRefused(t *testing.T) {
	for _, text := range []string{``, `[]`, `{"app":"other","kind":"settings","version":1,"settings":{}}`, `{"app":"vfox-plus","kind":"settings","version":2,"settings":{}}`,
		`{"app":"vfox-plus","kind":"settings","version":1}`} {
		if _, err := settings.Import([]byte(text), settings.DefaultSettings()); !errors.Is(err, settings.ErrNotExport) {
			t.Errorf("%q: %v", text, err)
		}
	}
	// A file that names a secret variable does not bring it in.
	text := `{"app":"vfox-plus","kind":"settings","version":1,"settings":{"extraEnvironment":{"GITHUB_TOKEN":"x","A":"b"}}}`
	result, err := settings.Import([]byte(text), settings.DefaultSettings())
	if err != nil || result.ExtraEnvironment["GITHUB_TOKEN"] != "" || result.ExtraEnvironment["A"] != "b" {
		t.Errorf("%+v %v", result.ExtraEnvironment, err)
	}
}
