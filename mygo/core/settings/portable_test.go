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

// What a file is not to hold is what no reader of it may use: a variable that a name does not give away is a secret all the same
// where its value is an address with the credentials of the person in it, or is the token of a person.
func TestAnExportLeavesOutTheVariablesThatCarryACredential(t *testing.T) {
	current := settings.DefaultSettings()
	current.ExtraEnvironment = map[string]string{ //nolint:gosec // G101: the credentials are the test's own, and what it is about is that they are left out.
		"HTTPS_PROXY":         "http://alice:hunter2@proxy.corp:8080",
		"NPM_CONFIG_REGISTRY": "https://bob:s3cret@registry.corp/",
		"GOPROXY":             "https://ghp_token@goproxy.corp,direct",
		"PIP_INDEX_URL":       "git+https://carol:pw@host.example/simple",
		"GH_PAT":              "ghp_abcdef",
		"MY_COOKIE":           "a=b",
		"SESSION_ID":          "1",
		"PATH":                "/usr/bin:/bin",
		"PATHEXT":             ".COM;.EXE",
		"HTTP_PROXY":          "http://proxy:8080",
		"KEYBOARD_LAYOUT":     "us",
		"COMPAT":              "1",
		"PATCH_LEVEL":         "3",
		"VFOX_NODE_MIRROR":    "https://m.example/mirror?next=a@b",
		"CONTACT":             "root@example.org",
		"NO_PROXY":            "localhost,10.0.0.0/8",
	}
	data, err := settings.Export(current)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, leaked := range []string{"hunter2", "s3cret", "ghp_token", "carol", "ghp_abcdef", "a=b", "GH_PAT", "MY_COOKIE", "SESSION_ID", "HTTPS_PROXY", "NPM_CONFIG_REGISTRY", "GOPROXY", "PIP_INDEX_URL"} {
		if strings.Contains(text, leaked) {
			t.Errorf("the export holds %q:\n%s", leaked, text)
		}
	}
	for _, kept := range []string{"PATH", "PATHEXT", "HTTP_PROXY", "KEYBOARD_LAYOUT", "COMPAT", "PATCH_LEVEL", "VFOX_NODE_MIRROR", "CONTACT", "NO_PROXY"} {
		if !strings.Contains(text, `"`+kept+`"`) {
			t.Errorf("the export lacks %q:\n%s", kept, text)
		}
	}
}

func TestTheVariablesThatHoldASecret(t *testing.T) {
	for name, secret := range map[string]bool{
		"TOKEN": true, "GITHUB_TOKEN": true, "gh_token": true, "NPM_API_KEY": true, "AWS_SECRET_ACCESS_KEY": true, "DB_PASSWORD": true,
		"KEY": true, "MY_KEY": true, "KEY_FILE": true, "MY_KEY_FILE": true, "GH_PAT": true, "gh_pat": true, "PAT": true, "NPM_PAT_VALUE": true,
		"MY_COOKIE": true, "COOKIES_FILE": true, "SESSION_ID": true, "XDG_SESSION_TYPE": true, "BASIC_AUTH": true, "PRIVATE_KEY_PATH": true,
		"PATH": false, "Path": false, "PATHEXT": false, "KEYBOARD_LAYOUT": false, "MONKEY": false, "COMPAT": false, "PATCH": false,
		"NPM_PATCH_LEVEL": false, "HTTP_PROXY": false, "HTTPS_PROXY": false, "VFOX_NODE_MIRROR": false, "GOPATH": false, "LANG": false,
	} {
		if got := settings.IsSecretName(name); got != secret {
			t.Errorf("IsSecretName(%q) = %v, want %v", name, got, secret)
		}
	}
	for _, c := range []struct {
		name, value string
		secret      bool
	}{
		{"HTTPS_PROXY", "http://alice:hunter2@proxy.corp:8080", true},
		{"X", "https://bob:s3cret@registry.corp/", true},
		{"X", "https://ghp_token@registry.corp/", true},
		{"X", "https://:pw@registry.corp/", true},
		{"X", "HTTPS://Bob:pw@Registry.corp", true},
		{"X", "git+ssh://git@github.com/org/repo.git", true},
		{"X", "https://a.example,http://u:p@b.example", true},
		{"X", "http://user:p@ss@host/", true},
		{"HTTP_PROXY", "http://proxy:8080", false},
		{"X", "https://registry.corp/path?mail=a@b.c", false},
		{"X", "https://registry.corp/#user@host", false},
		{"X", "root@example.org", false},
		{"X", "git@github.com:org/repo.git", false},
		{"X", "/usr/local/bin:/usr/bin", false},
		{"X", "", false},
		{"GITHUB_TOKEN", "", true},
	} {
		if got := settings.IsSecretVariable(c.name, c.value); got != c.secret {
			t.Errorf("IsSecretVariable(%q, %q) = %v, want %v", c.name, c.value, got, c.secret)
		}
	}
}
