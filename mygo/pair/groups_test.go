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

package pair_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/pair"
)

func TestWebGroupsOfProjects(t *testing.T) {
	runner := testsupport.FixtureRunner().
		On("list", core.ProcessOutput{Stdout: "All installed sdk versions\n└─┬nodejs\n  └──20.19.0\n"}).
		On("current", core.ProcessOutput{Stdout: "nodejs -> N/A \n"})
	model := testModel(t, runner)
	server := webServer(t, model)
	session := webSession(t, server)
	folder := filepath.Join(t.TempDir(), "app")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := model.Projects.Add(folder); err != nil {
		t.Fatal(err)
	}
	call := func(method, path, body string) (int, string) {
		t.Helper()
		return send(t, method, server.BaseURL()+path, session, body, "")
	}
	if status, text := call(http.MethodPost, "/api/groups", `{"name":"web"}`); status != http.StatusOK || !strings.Contains(text, `"name":"web"`) {
		t.Fatalf("make: %d %s", status, text)
	}
	if status, text := call(http.MethodPost, "/api/groups", `{"name":"WEB"}`); status != http.StatusConflict || !strings.Contains(text, "groupNameTaken") {
		t.Errorf("the name is taken: %d %s", status, text)
	}
	if status, text := call(http.MethodPost, "/api/groups", `{"name":" "}`); status != http.StatusBadRequest || !strings.Contains(text, "groupNameEmpty") {
		t.Errorf("no name: %d %s", status, text)
	}
	if status, _ := send(t, http.MethodPost, server.BaseURL()+"/api/groups", session, `{"name":"x"}`, "https://evil.example"); status != http.StatusForbidden {
		t.Errorf("cross-site: %d", status)
	}
	quoted, _ := json.Marshal(map[string]string{"name": "web", "path": folder})
	if status, text := call(http.MethodPut, "/api/groups/members", `{"name":"web","path":"/etc"}`); status != http.StatusNotFound {
		t.Errorf("a project that is not listed: %d %s", status, text)
	}
	status, text := call(http.MethodPut, "/api/groups/members", string(quoted))
	var groups pair.GroupsDTO
	decodeJSON(t, text, &groups)
	if status != http.StatusOK || len(groups.Groups) != 1 || len(groups.Groups[0].Projects) != 1 || groups.Groups[0].Projects[0].Name != "app" {
		t.Fatalf("member: %d %s", status, text)
	}
	use, _ := json.Marshal(map[string]string{"name": "web", "sdk": "nodejs", "version": "20.19.0"})
	status, text = call(http.MethodPost, "/api/groups/use", string(use))
	if status != http.StatusCreated || !strings.Contains(text, `"commandLine":"vfox use --project nodejs@20.19.0"`) {
		t.Fatalf("use: %d %s", status, text)
	}
	if status, text = call(http.MethodGet, "/api/groups", ""); status != http.StatusOK || !strings.Contains(text, `"nodejs":"20.19.0"`) {
		t.Errorf("the group holds the version: %d %s", status, text)
	}
	if status, text = call(http.MethodDelete, "/api/groups/members?path="+folder, ""); status != http.StatusOK || strings.Contains(text, `"path"`) {
		t.Errorf("leave: %d %s", status, text)
	}
	// Put the project back, delete the group and restore it: its project, versions and place come back.
	if status, text = call(http.MethodPut, "/api/groups/members", string(quoted)); status != http.StatusOK {
		t.Fatalf("join: %d %s", status, text)
	}
	if status, text = call(http.MethodPost, "/api/groups", `{"name":"api"}`); status != http.StatusOK {
		t.Fatalf("second group: %d %s", status, text)
	}
	if status, text = call(http.MethodDelete, "/api/groups?name=web", ""); status != http.StatusOK || strings.Contains(text, `"web"`) {
		t.Fatalf("delete first: %d %s", status, text)
	}
	back, _ := json.Marshal(map[string]any{"name": "web", "projects": []string{folder, "/etc"}, "versions": map[string]string{"nodejs": "20.19.0"}, "index": 0})
	status, text = call(http.MethodPost, "/api/groups", string(back))
	groups = pair.GroupsDTO{}
	decodeJSON(t, text, &groups)
	if status != http.StatusOK || len(groups.Groups) != 2 || groups.Groups[0].Name != "web" || groups.Groups[1].Name != "api" ||
		len(groups.Groups[0].Projects) != 1 || groups.Groups[0].Projects[0].Path != folder || groups.Groups[0].Versions["nodejs"] != "20.19.0" {
		t.Fatalf("restore: %d %s", status, text)
	}
	if status, text = call(http.MethodPost, "/api/groups", string(back)); status != http.StatusConflict {
		t.Errorf("restored twice: %d %s", status, text)
	}
	if status, text = call(http.MethodDelete, "/api/groups?name=web", ""); status != http.StatusOK || strings.Contains(text, `"web"`) {
		t.Errorf("delete: %d %s", status, text)
	}
	if status, text = call(http.MethodDelete, "/api/groups?name=web", ""); status != http.StatusNotFound || !strings.Contains(text, "noSuchGroup") {
		t.Errorf("delete again: %d %s", status, text)
	}
}
