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
	"cmp"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/pair"
)

// The state-changing routes refuse what the browser says is cross-origin, with
// the cross-origin protection of net/http, and let through what it says is the
// page itself and what no browser sent.
func TestStateChangingRoutesRefuseCrossOriginBrowsers(t *testing.T) {
	model := testModel(t, testsupport.FixtureRunner())
	server := webServer(t, model)
	session := webSession(t, server)
	host := strings.TrimPrefix(server.BaseURL(), "http://")
	hostOf := func(address string) string { name, _, _ := strings.Cut(address, ":"); return name }
	const body = `{"operation":"bogus"}` // Refused with 400 once it gets past the check.
	for _, c := range []struct {
		label   string
		headers map[string]string
		want    int
	}{
		{"curl, without either header", nil, http.StatusBadRequest},
		{"the page itself, by its fetch metadata", map[string]string{"Sec-Fetch-Site": "same-origin"}, http.StatusBadRequest},
		{"the page itself, by its origin", map[string]string{"Origin": server.BaseURL()}, http.StatusBadRequest},
		{"a page of another site", map[string]string{"Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
		{"a page of the same site, on another port", map[string]string{"Sec-Fetch-Site": "same-site"}, http.StatusForbidden},
		{"a page of another origin", map[string]string{"Origin": "https://evil.example"}, http.StatusForbidden},
		{"another port of the same host", map[string]string{"Origin": "http://" + hostOf(host) + ":1"}, http.StatusForbidden},
		{"an opaque origin", map[string]string{"Origin": "null"}, http.StatusForbidden},
	} {
		request, err := http.NewRequest(http.MethodPost, server.BaseURL()+"/api/tasks", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		request.AddCookie(&http.Cookie{Name: "vfox-plus-session", Value: session, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		request.Header.Set("Content-Type", "application/json")
		for name, value := range c.headers {
			request.Header.Set(name, value)
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		if response.StatusCode != c.want {
			t.Errorf("%s: got %d, want %d", c.label, response.StatusCode, c.want)
		}
	}
}

// served is a path that a route of the server serves, the methods by which a request for it changes something on the
// computer, and the code of the refusal of the other methods that are not safe: methodNotAllowed (405) when it is empty.
type served struct {
	path    string
	changes []string
	refusal string
}

// unsafe are the methods that are not safe: a browser sends them across sites, and the cross-origin protection of
// net/http looks at no other.
var unsafe = []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete}

// Every request that can change something on the computer refuses a page of another site, on every route of the server.
// The table says, for each route, which of its requests change something; the routes are those that the server has, so
// that a route that is added fails here until the table says what it changes. Any other request that is not safe is
// refused all the same: the route does not take its method (405), or it looks at the origin first (403).
func TestEveryRequestThatChangesSomethingRefusesAPageOfAnotherSite(t *testing.T) {
	runner := testsupport.FixtureRunner()
	// A task that runs until it is cancelled, for the routes that name one.
	runner.OnStart("update --all", testsupport.NewFakeRunningProcess)
	model := testModel(t, runner)
	server, err := pair.NewServer(pair.Options{Workspace: model.Workspace(), Control: &fakeControl{}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	session := webSession(t, server)
	status, body := webPost(t, server, session, "/api/tasks", `{"operation":"update"}`, "")
	if status != http.StatusCreated {
		t.Fatalf("starting a task: %d %s", status, body)
	}
	var created struct {
		ID int `json:"id"`
	}
	decodeJSON(t, body, &created)
	token, _, err := server.NewToken()
	if err != nil {
		t.Fatal(err)
	}
	// A task, a device and a link that are there, so that a request that names one comes as far as the check of its origin.
	// The device is another one than the browser's, which a request that is let through would not revoke.
	task := "/api/tasks/" + strconv.Itoa(created.ID)
	device := currentDevice(t, server, webSession(t, server)).ID
	post, put, del := []string{http.MethodPost}, []string{http.MethodPut}, []string{http.MethodDelete}

	routes := map[string][]served{
		// A POST pairs the device that sends it, and a page of another site that has a link does not pair the browser
		// that shows it; a GET and a HEAD only look at the link.
		"/auth/connect/": {{path: "/auth/connect/" + token, changes: post}},
		// A GET makes a link, which the page that asked reads, and a page of another site cannot.
		"/api/token":         {{path: "/api/token"}},
		"/api/session/renew": {{path: "/api/session/renew", changes: post}},
		"/api/devices":       {{path: "/api/devices"}},
		"/api/devices/{id}":  {{path: "/api/devices/" + device, changes: del}},
		"/api/inventory":     {{path: "/api/inventory"}},
		"/api/sdks/": {
			{path: "/api/sdks/nodejs/info"}, {path: "/api/sdks/nodejs/versions"}, {path: "/api/sdks/nodejs/aliases"},
			{path: "/api/sdks/nodejs/profile"}, {path: "/api/sdks/nodejs/detect"}, {path: "/api/sdks/nodejs/path?version=24.11.1"},
			{path: "/api/sdks/java/search", changes: put}, {path: "/api/sdks/java/variables", changes: put},
		},
		"/api/doctor":        {{path: "/api/doctor"}},
		"/api/doctor/ignore": {{path: "/api/doctor/ignore?rule=path.shadowed", changes: []string{http.MethodPost, http.MethodDelete}}},
		"/api/tasks":         {{path: "/api/tasks", changes: post}},
		"/api/tasks/": {
			{path: task}, {path: task + "/log"}, {path: task + "/cancel", changes: post}, {path: task + "/retry", changes: post},
			{path: "/api/tasks/finished", changes: del}, {path: "/api/tasks/finished/restore", changes: post},
		},
		"/api/plugins":                          {{path: "/api/plugins", changes: post}},
		"/api/settings":                         {{path: "/api/settings", changes: put}},
		"/api/web":                              {{path: "/api/web", changes: put}},
		"/api/web/pairing":                      {{path: "/api/web/pairing", changes: post}},
		"/api/quit":                             {{path: "/api/quit", changes: post}},
		"/api/update":                           {{path: "/api/update"}},
		"/api/config":                           {{path: "/api/config?key=proxy.url", changes: []string{http.MethodPut, http.MethodDelete}}},
		"/api/storage":                          {{path: "/api/storage"}},
		"/api/projects":                         {{path: "/api/projects", changes: []string{http.MethodPost, http.MethodDelete}}},
		"/api/groups":                           {{path: "/api/groups", changes: []string{http.MethodPost, http.MethodPut, http.MethodDelete}}},
		"/api/groups/members":                   {{path: "/api/groups/members", changes: []string{http.MethodPut, http.MethodDelete}}},
		"/api/groups/use":                       {{path: "/api/groups/use", changes: post}},
		"/api/groups/use/undo":                  {{path: "/api/groups/use/undo", changes: post}},
		"/api/groups/versions":                  {{path: "/api/groups/versions", changes: put}},
		"/api/plan":                             {{path: "/api/plan", changes: post}},
		"/api/plan/apply":                       {{path: "/api/plan/apply", changes: post}},
		"/api/plan/cancel":                      {{path: "/api/plan/cancel", changes: post}},
		"/api/plan/undo":                        {{path: "/api/plan/undo", changes: post}},
		"/api/backup":                           {{path: "/api/backup", changes: post}},
		"/api/backup/undo":                      {{path: "/api/backup/undo", changes: post}},
		"/api/projects/install":                 {{path: "/api/projects/install", changes: post}},
		"/api/scene":                            {{path: "/api/scene"}},
		"/api/notices":                          {{path: "/api/notices", changes: post}},
		"/api/system":                           {{path: "/api/system"}},
		"/api/shells":                           {{path: "/api/shells"}},
		"/api/vfox/installer":                   {{path: "/api/vfox/installer", changes: post}},
		"/api/theme":                            {{path: "/api/theme"}},
		"/api/events":                           {{path: "/api/events"}},
		"/api/environments":                     {{path: "/api/environments"}},
		"/api/environments/refresh":             {{path: "/api/environments/refresh", changes: post}},
		"/api/environments/{environment}/start": {{path: "/api/environments/local/start", changes: post}},
		// The routes of an environment are those of the computer, which the table has, under its prefix (below).
		"/api/environments/{environment}/{rest...}": nil,
		// A path of the API that is no route is none, whatever the method.
		"/api/": {{path: "/api/nothing", refusal: pair.CodeNoSuchEndpoint}},
	}

	ofServer, ofEnvironment := pair.Routes(server)
	var paths []served
	for _, pattern := range ofServer {
		one, ok := routes[pattern]
		if !ok {
			t.Errorf("the route %s is not in the table: say which of its requests change something, if any", pattern)
		}
		paths = append(paths, one...)
	}
	for _, pattern := range ofEnvironment {
		one, ok := routes[pattern]
		if !ok {
			t.Errorf("the route %s of an environment is not in the table: say which of its requests change something, if any", pattern)
		}
		for _, s := range one {
			s.path = "/api/environments/local" + strings.TrimPrefix(s.path, "/api")
			paths = append(paths, s)
		}
	}
	for pattern := range routes {
		if !slices.Contains(ofServer, pattern) && !slices.Contains(ofEnvironment, pattern) {
			t.Errorf("the table names %s, which is no route of the server", pattern)
		}
	}

	for _, s := range paths {
		refusal := cmp.Or(s.refusal, pair.CodeMethodNotAllowed)
		for _, method := range unsafe {
			changes := slices.Contains(s.changes, method)
			for from, headers := range map[string]map[string]string{
				"a page of the same site":  {"Sec-Fetch-Site": "same-site"},
				"a page of another origin": {"Origin": "https://evil.example"},
			} {
				status, code := fromAnotherSite(t, server, session, method, s.path, headers)
				switch {
				case status == http.StatusForbidden && code == pair.CodeCrossSite:
				case !changes && status/100 == 4 && code == refusal:
				case changes:
					t.Errorf("%s %s from %s answers %d %q, want 403 %s", method, s.path, from, status, code, pair.CodeCrossSite)
				default:
					t.Errorf("%s %s from %s answers %d %q, want %s: a route that takes the method has to refuse another "+
						"site (requireSameOrigin), and the table has to say that the request changes something",
						method, s.path, from, status, code, refusal)
				}
			}
		}
	}
}

// fromAnotherSite sends a request of the paired browser of session, from a page that the headers say is of another
// site, and returns the status of the answer and the code of its refusal.
func fromAnotherSite(t *testing.T, server *pair.Server, session, method, path string, headers map[string]string) (int, string) {
	t.Helper()
	request, err := http.NewRequest(method, server.BaseURL()+path, strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	request.AddCookie(&http.Cookie{Name: "vfox-plus-session", Value: session, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	request.Header.Set("Content-Type", "application/json")
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	var refusal pair.Refusal
	_ = json.Unmarshal(body, &refusal)
	return response.StatusCode, refusal.Code
}
