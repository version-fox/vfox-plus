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
	"reflect"
	"slices"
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

// groupsAsTheyAre are the groups of the environment as GET /api/groups gives them, in their order.
func groupsAsTheyAre(t *testing.T, call func(method, path, body string) (int, string)) pair.GroupsDTO {
	t.Helper()
	status, text := call(http.MethodGet, "/api/groups", "")
	if status != http.StatusOK {
		t.Fatalf("the groups: %d %s", status, text)
	}
	var groups pair.GroupsDTO
	decodeJSON(t, text, &groups)
	return groups
}

// namesOfGroups are the names of the groups, in their order.
func namesOfGroups(groups pair.GroupsDTO) []string {
	names := make([]string, len(groups.Groups))
	for i, group := range groups.Groups {
		names[i] = group.Name
	}
	return names
}

// putBackBody is the request that the page sends to put a group back (groups.ts, deleteGroup): from what it knew of the group
// before it was forgotten, and where it stood in the list.
func putBackBody(t *testing.T, group pair.GroupDTO, index int) string {
	t.Helper()
	paths := []string{}
	for _, member := range group.Projects {
		paths = append(paths, member.Path)
	}
	body, err := json.Marshal(map[string]any{"name": group.Name, "projects": paths, "versions": group.Versions, "index": index})
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// A group that was first and held no project and no version is put back first: all that the request that puts it back says of it
// is its name and its place, 0, and the place is what tells the computer that this puts a group back and does not make one, which
// goes last. A place of 0 used to be taken for no place, by its value, and the group came back last.
func TestWebAnEmptyGroupThatWasFirstIsPutBackFirst(t *testing.T) {
	runner := testsupport.FixtureRunner().
		On("list", core.ProcessOutput{Stdout: "All installed sdk versions\n"}).
		On("current", core.ProcessOutput{Stdout: ""})
	model := testModel(t, runner)
	server := webServer(t, model)
	session := webSession(t, server)
	call := func(method, path, body string) (int, string) {
		t.Helper()
		return send(t, method, server.BaseURL()+path, session, body, "")
	}
	folder := filepath.Join(t.TempDir(), "app")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := model.Projects.Add(folder); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"empty", "web", "api"} {
		if status, text := call(http.MethodPost, "/api/groups", `{"name":"`+name+`"}`); status != http.StatusOK {
			t.Fatalf("make %s: %d %s", name, status, text)
		}
	}
	member, _ := json.Marshal(map[string]string{"name": "web", "path": folder})
	if status, text := call(http.MethodPut, "/api/groups/members", string(member)); status != http.StatusOK {
		t.Fatalf("join: %d %s", status, text)
	}
	before := groupsAsTheyAre(t, call)
	if got := namesOfGroups(before); !slices.Equal(got, []string{"empty", "web", "api"}) {
		t.Fatalf("the groups are %v, want the empty one first", got)
	}
	for _, request := range []struct{ what, body string }{
		{"what the page sends", putBackBody(t, before.Groups[0], 0)},
		{"no more than the name and the place", `{"name":"empty","index":0}`},
	} {
		if status, text := call(http.MethodDelete, "/api/groups?name=empty", ""); status != http.StatusOK || strings.Contains(text, `"empty"`) {
			t.Fatalf("delete: %d %s", status, text)
		}
		if status, text := call(http.MethodPost, "/api/groups", request.body); status != http.StatusOK {
			t.Fatalf("put back with %s (%s): %d %s", request.what, request.body, status, text)
		}
		if after := groupsAsTheyAre(t, call); !reflect.DeepEqual(after, before) {
			t.Errorf("put back with %s (%s), the groups are %+v, want %+v: the empty one was first", request.what, request.body, after, before)
		}
	}
}

// A group in the middle of three, with projects and a version, is put back where it was, with its projects in the order that it had
// (which is no order of their names) and its version. It was put back so before the place of 0 was one: this holds that the way
// that a place is told from none does not disturb it.
func TestWebAGroupInTheMiddleIsPutBackWithItsProjectsInTheirOrderAndItsVersions(t *testing.T) {
	runner := testsupport.FixtureRunner().
		On("list", core.ProcessOutput{Stdout: "All installed sdk versions\n└─┬nodejs\n  └──20.19.0\n"}).
		On("current", core.ProcessOutput{Stdout: "nodejs -> N/A \n"})
	model := testModel(t, runner)
	server := webServer(t, model)
	session := webSession(t, server)
	call := func(method, path, body string) (int, string) {
		t.Helper()
		return send(t, method, server.BaseURL()+path, session, body, "")
	}
	root := t.TempDir()
	folders := map[string]string{}
	for _, name := range []string{"alpha", "beta", "gamma"} {
		folders[name] = filepath.Join(root, name)
		if err := os.Mkdir(folders[name], 0o700); err != nil {
			t.Fatal(err)
		}
		if _, err := model.Projects.Add(folders[name]); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"first", "middle", "last"} {
		if status, text := call(http.MethodPost, "/api/groups", `{"name":"`+name+`"}`); status != http.StatusOK {
			t.Fatalf("make %s: %d %s", name, status, text)
		}
	}
	join := func(group, project string) {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"name": group, "path": folders[project]})
		if status, text := call(http.MethodPut, "/api/groups/members", string(body)); status != http.StatusOK {
			t.Fatalf("%s joins %s: %d %s", project, group, status, text)
		}
	}
	// gamma before beta, which is not the order of their names; and the first group has a project and the last none, so that
	// putting the middle one back moves nothing else.
	join("first", "alpha")
	join("middle", "gamma")
	join("middle", "beta")
	use, _ := json.Marshal(map[string]string{"name": "middle", "sdk": "nodejs", "version": "20.19.0"})
	if status, text := call(http.MethodPost, "/api/groups/use", string(use)); status != http.StatusCreated {
		t.Fatalf("use: %d %s", status, text)
	}
	before := groupsAsTheyAre(t, call)
	middle := before.Groups[1]
	if middle.Name != "middle" || len(middle.Projects) != 2 || middle.Projects[0].Path != folders["gamma"] || middle.Projects[1].Path != folders["beta"] || middle.Versions["nodejs"] != "20.19.0" {
		t.Fatalf("the middle group is %+v, want gamma and beta in this order, with nodejs 20.19.0", middle)
	}
	if status, text := call(http.MethodDelete, "/api/groups?name=middle", ""); status != http.StatusOK || strings.Contains(text, `"middle"`) {
		t.Fatalf("delete: %d %s", status, text)
	}
	if status, text := call(http.MethodPost, "/api/groups", putBackBody(t, middle, 1)); status != http.StatusOK {
		t.Fatalf("put back: %d %s", status, text)
	}
	after := groupsAsTheyAre(t, call)
	if got := namesOfGroups(after); !slices.Equal(got, []string{"first", "middle", "last"}) {
		t.Errorf("the groups are %v after the middle one was put back, want first, middle, last", got)
	}
	if !reflect.DeepEqual(after, before) {
		t.Errorf("the groups are %+v after the middle one was put back, want %+v", after, before)
	}
}

// The index of a request is the place of the group: 0 is the first place, and one beyond the end is the end. A request with no
// index (or null) has no place: it makes a group, last, and one that puts a group back by its projects or versions alone puts it
// first, as it always has.
func TestWebAGroupIsMadeLastAndPutBackWhereTheIndexSays(t *testing.T) {
	model := testModel(t, testsupport.FixtureRunner())
	server := webServer(t, model)
	session := webSession(t, server)
	call := func(method, path, body string) (int, string) {
		t.Helper()
		return send(t, method, server.BaseURL()+path, session, body, "")
	}
	folder := filepath.Join(t.TempDir(), "app")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := model.Projects.Add(folder); err != nil {
		t.Fatal(err)
	}
	quoted, _ := json.Marshal(folder)
	var order []string
	for _, step := range []struct {
		body string
		want string
	}{
		{`{"name":"a"}`, "a"},
		{`{"name":"b"}`, "a b"},
		{`{"name":"c","index":null}`, "a b c"},                                // null is no index
		{`{"name":"d","index":99}`, "a b c d"},                                // beyond the end is the end
		{`{"name":"e","index":0}`, "e a b c d"},                               // 0 is the first place, and holds nothing
		{`{"name":"f","index":2}`, "e a f b c d"},                             // the place in the middle, and holds nothing
		{`{"name":"g","projects":[` + string(quoted) + `]}`, "g e a f b c d"}, // no place: first, as ever
	} {
		status, text := call(http.MethodPost, "/api/groups", step.body)
		if status != http.StatusOK {
			t.Fatalf("%s: %d %s", step.body, status, text)
		}
		var groups pair.GroupsDTO
		decodeJSON(t, text, &groups)
		order = namesOfGroups(groups)
		if got := strings.Join(order, " "); got != step.want {
			t.Fatalf("after %s the groups are %q, want %q", step.body, got, step.want)
		}
	}
	if status, text := call(http.MethodGet, "/api/groups", ""); status != http.StatusOK || !strings.Contains(text, folder) {
		t.Errorf("the group that was put back with no place has no project: %d %s", status, text)
	}
}
