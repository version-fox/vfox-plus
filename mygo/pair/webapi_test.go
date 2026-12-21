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
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/env"
	"github.com/version-fox/vfox-plus/mygo/core/profile"
	"github.com/version-fox/vfox-plus/mygo/core/profile/profiletest"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/fakemachine"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/pair"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// testModel is the model of the machine of the application of a started
// workspace, which has found the installed SDKs.
func testModel(t *testing.T, runner *testsupport.FakeProcessRunner, environments ...env.Environment) *state.EnvModel {
	t.Helper()
	workspace := state.NewWorkspace(state.WorkspaceOptions{
		Runner:        runner,
		SettingsStore: settings.NewMemorySettingsStore(settings.DefaultSettings()),
		// Uploaded plugins are copied into the temporary directory of vfox there.
		Environment: map[string]string{"HOME": t.TempDir()},
		OS:          "linux",
		Profiles:    profiletest.Registry(t, profile.CurrentPlatform()),
		Locator: vfox.NewVfoxLocator(map[string]string{},
			func(path string) bool { return path == "/usr/bin/vfox" }),
		Discover:     testsupport.Discover(environments...),
		FindInstalls: fakemachine.None,
	})
	t.Cleanup(workspace.Dispose)
	workspace.Start()
	<-workspace.Discover()
	model := workspace.Local
	model.Vfox.EnsureChecked()
	deadline := time.Now().Add(5 * time.Second)
	for !model.Installed.HasValue() {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for the installed SDKs")
		}
		time.Sleep(2 * time.Millisecond)
	}
	return model
}

func webServer(t *testing.T, model *state.EnvModel) *pair.Server {
	t.Helper()
	server, err := pair.NewServer(pair.Options{Workspace: model.Workspace()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	return server
}

func webSession(t *testing.T, server *pair.Server) string {
	t.Helper()
	_, url, err := server.NewToken()
	if err != nil {
		t.Fatal(err)
	}
	_, _, cookies := connect(t, url)
	for _, cookie := range cookies {
		if cookie.Name == "vfox-plus-session" {
			return cookie.Value
		}
	}
	t.Fatal("pairing must issue a session")
	return ""
}

func webGet(t *testing.T, url, session string) (int, string) {
	t.Helper()
	return get(t, url, session)
}

func webPost(t *testing.T, server *pair.Server, session, path, body, origin string) (int, string) {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, server.BaseURL()+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.AddCookie(&http.Cookie{Name: "vfox-plus-session", Value: session, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	request.Header.Set("Content-Type", "application/json")
	if origin != "" {
		request.Header.Set("Origin", origin)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	content, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, string(content)
}

func TestWebInventory(t *testing.T) {
	model := testModel(t, testsupport.FixtureRunner())
	server := webServer(t, model)
	session := webSession(t, server)
	status, body := webGet(t, server.BaseURL()+"/api/inventory", session)
	if status != http.StatusOK {
		t.Fatalf("got %d: %s", status, body)
	}
	for _, want := range []string{`"availability":"ready"`, "maven", "nodejs", "proxy", `"complete":true`, `"activations":[{"shell":"`, `"vfox activate fish | source"`} {
		if !strings.Contains(body, want) {
			t.Errorf("got %s", body)
		}
	}
	if status, _ := webGet(t, server.BaseURL()+"/api/inventory", ""); status != http.StatusUnauthorized {
		t.Errorf("got %d", status)
	}
}

// The pages read the inventory again on every change that they are told of, and
// reading it tells of changes: a list that vfox cannot read must not be read
// again for each, or reading it would never end.
func TestWebInventoryKeepsAFailureForAWhile(t *testing.T) {
	runner := testsupport.FixtureRunner().On("available", core.ProcessOutput{ExitCode: 1, Stderr: "connection refused\n"})
	model := testModel(t, runner)
	server := webServer(t, model)
	session := webSession(t, server)
	reads := func() int {
		status, body := webGet(t, server.BaseURL()+"/api/inventory", session)
		if status != http.StatusOK || !strings.Contains(body, "connection refused") {
			t.Fatalf("got %d: %s", status, body)
		}
		return len(runner.Calls("available"))
	}
	first := reads()
	if second := reads(); second != first {
		t.Errorf("the failed list was read again at once: %d runs of vfox available, then %d", first, second)
	}
}

// What the inventory has is kept; a refresh of a section reads it from vfox again.
func TestWebInventoryReadsASectionAnewOnARefresh(t *testing.T) {
	runner := testsupport.FixtureRunner()
	model := testModel(t, runner)
	server := webServer(t, model)
	session := webSession(t, server)
	runs := func(query string) (int, int) {
		status, body := webGet(t, server.BaseURL()+"/api/inventory"+query, session)
		if status != http.StatusOK || !strings.Contains(body, `"complete":true`) {
			t.Fatalf("got %d: %s", status, body)
		}
		return len(runner.Calls("list")), len(runner.Calls("available"))
	}
	listed, available := runs("")
	if l, a := runs(""); l != listed || a != available {
		t.Errorf("read again without a refresh: %d, %d", l, a)
	}
	if l, a := runs("?refresh=installed"); l != listed+1 || a != available {
		t.Errorf("installed: %d list, %d available", l, a)
	}
	// The configuration is read anew too, as a terminal may have changed it.
	configured := len(runner.Calls("config --list"))
	runs("?refresh=config")
	if got := len(runner.Calls("config --list")); got != configured+1 {
		t.Errorf("config --list ran %d times, from %d", got, configured)
	}
	if l, a := runs("?refresh=registry"); l != listed+1 || a != available+1 {
		t.Errorf("registry: %d list, %d available", l, a)
	}
	if l, a := runs("?refresh=installed&refresh=registry"); l != listed+2 || a != available+2 {
		t.Errorf("both: %d list, %d available", l, a)
	}
}

func TestWebSdkDetail(t *testing.T) {
	model := testModel(t, testsupport.FixtureRunner())
	server := webServer(t, model)
	session := webSession(t, server)
	status, body := webGet(t, server.BaseURL()+"/api/sdks/nodejs/info", session)
	if status != http.StatusOK || !strings.Contains(body, "nodejs") {
		t.Errorf("got %d: %s", status, body)
	}
	status, body = webGet(t, server.BaseURL()+"/api/sdks/nodejs/versions", session)
	if status != http.StatusOK || !strings.Contains(body, "24") {
		t.Errorf("got %d: %s", status, body)
	}
	status, body = webGet(t, server.BaseURL()+"/api/sdks/nodejs/aliases", session)
	if status != http.StatusOK || strings.TrimSpace(body) != "[]" {
		t.Errorf("got %d: %s", status, body)
	}
	if status, _ := webGet(t, server.BaseURL()+"/api/sdks/nodejs/nope", session); status != http.StatusNotFound {
		t.Errorf("got %d", status)
	}
}

// The directory that a version is installed in, for the person who copies it: what vfox says of the version, in JSON; a version
// that is not installed, and one that is none, are refused with their codes.
func TestWebTheDirectoryOfAnInstalledVersion(t *testing.T) {
	runner := testsupport.FixtureRunner().
		On("info nodejs@24.11.1", testsupport.FixtureOutput("info-version-path", 0)).
		On("info nodejs@1.0.0", testsupport.FixtureOutput("info-version-not-installed", 0))
	model := testModel(t, runner)
	server := webServer(t, model)
	session := webSession(t, server)
	status, body := webGet(t, server.BaseURL()+"/api/sdks/nodejs/path?version=24.11.1", session)
	if status != http.StatusOK || strings.TrimSpace(body) != `{"path":"/tmp/vfox-sb/home/.vfox/cache/nodejs/v-24.11.1"}` {
		t.Errorf("got %d: %s", status, body)
	}
	for name, c := range map[string]struct {
		path   string
		status int
		code   string
		params map[string]string
	}{
		"a version that is not installed":   {"/api/sdks/nodejs/path?version=1.0.0", http.StatusNotFound, pair.CodeNoSuchVersion, map[string]string{"name": "nodejs", "version": "1.0.0"}},
		"a version that vfox does not take": {"/api/sdks/nodejs/path?version=a%20b", http.StatusBadRequest, pair.CodeInvalidVersion, map[string]string{"version": "a b"}},
		"no version":                        {"/api/sdks/nodejs/path", http.StatusBadRequest, pair.CodeInvalidVersion, nil},
		"a plugin that is none":             {"/api/sdks/..%2Fetc/path?version=1", http.StatusNotFound, pair.CodeNoSuchPlugin, nil},
	} {
		answer := call(t, http.MethodGet, server.BaseURL()+c.path, session, "", nil)
		if answer.status != c.status || answer.refusal.Code != c.code || answer.refusal.Error == "" {
			t.Errorf("%s: got %d %s, want %d %s", name, answer.status, answer.body, c.status, c.code)
			continue
		}
		for key, want := range c.params {
			if answer.refusal.Params[key] != want {
				t.Errorf("%s: %s is %q in %s, want %q", name, key, answer.refusal.Params[key], answer.body, want)
			}
		}
	}
	// It reads and changes nothing.
	if answer := call(t, http.MethodPost, server.BaseURL()+"/api/sdks/nodejs/path?version=24.11.1", session, "", nil); answer.status != http.StatusMethodNotAllowed {
		t.Errorf("got %d %s", answer.status, answer.body)
	}
}

// The aliases of a plugin reach the page with the names that it reads: sdk, alias, target.
func TestWebAliasesOfAPlugin(t *testing.T) {
	runner := testsupport.FixtureRunner().
		On("alias list nodejs", core.ProcessOutput{Stdout: "nodejs@lts -> nodejs@22.21.0\nnodejs@old -> nodejs@22.21.0\n"})
	model := testModel(t, runner)
	server := webServer(t, model)
	session := webSession(t, server)
	status, body := webGet(t, server.BaseURL()+"/api/sdks/nodejs/aliases", session)
	want := `[{"sdk":"nodejs","alias":"lts","target":"nodejs@22.21.0","display":"nodejs@lts -\u003e nodejs@22.21.0"},` +
		`{"sdk":"nodejs","alias":"old","target":"nodejs@22.21.0","display":"nodejs@old -\u003e nodejs@22.21.0"}]`
	if status != http.StatusOK || strings.TrimSpace(body) != want {
		t.Errorf("got %d: %s", status, body)
	}
}

// The registry of the interfaces adds a plugin by its name, which vfox then looks up
// in it; any other name is a file of the computer, which a browser may not name.
func TestWebAddsAPluginOfTheRegistry(t *testing.T) {
	model := testModel(t, testsupport.FixtureRunner())
	server := webServer(t, model)
	session := webSession(t, server)
	for body, want := range map[string]string{
		`{"operation":"add","source":"golang"}`:               `"commandLine":"vfox add golang"`,
		`{"operation":"add","source":"golang","alias":"go2"}`: `"commandLine":"vfox add --alias go2 golang"`,
	} {
		if status, answer := webPost(t, server, session, "/api/tasks", body, ""); status != http.StatusCreated || !strings.Contains(answer, want) {
			t.Errorf("%s: %d %s", body, status, answer)
		}
	}
	for _, body := range []string{`{"operation":"add","source":"nonsuch"}`, `{"operation":"add","source":"/etc/passwd"}`, `{"operation":"add"}`} {
		if status, answer := webPost(t, server, session, "/api/tasks", body, ""); status != http.StatusBadRequest {
			t.Errorf("%s: %d %s", body, status, answer)
		}
	}
}

func TestWebDoctor(t *testing.T) {
	model := testModel(t, testsupport.FixtureRunner())
	server := webServer(t, model)
	session := webSession(t, server)
	status, body := webGet(t, server.BaseURL()+"/api/doctor", session)
	if status != http.StatusOK || !strings.Contains(body, `"ok":true`) {
		t.Errorf("got %d: %s", status, body)
	}
	if status, _ := webGet(t, server.BaseURL()+"/api/doctor", ""); status != http.StatusUnauthorized {
		t.Errorf("got %d", status)
	}
}

func TestWebTasks(t *testing.T) {
	model := testModel(t, testsupport.FixtureRunner())
	server := webServer(t, model)
	session := webSession(t, server)
	status, body := webPost(t, server, session, "/api/tasks", `{"operation":"install","sdk":"go","version":"1"}`, "")
	if status != http.StatusCreated {
		t.Fatalf("got %d: %s", status, body)
	}
	waitTaskStatus(t, server, session, body, `"status":"succeeded"`)
	status, body = webGet(t, server.BaseURL()+"/api/tasks", session)
	if status != http.StatusOK || !strings.Contains(body, `"operation":"install"`) {
		t.Errorf("got %d: %s", status, body)
	}
	if status, _ := webPost(t, server, session, "/api/tasks", `{"operation":"use","sdk":"go","version":"1","scope":"project"}`, ""); status != http.StatusBadRequest {
		t.Errorf("project scopes must be rejected, got %d", status)
	}
	if status, _ := webPost(t, server, session, "/api/tasks", `{"operation":"add","source":"mine.lua"}`, ""); status != http.StatusBadRequest {
		t.Errorf("local plugin paths must be rejected, got %d", status)
	}
	if status, _ := webPost(t, server, session, "/api/tasks", `{"operation":"bogus"}`, ""); status != http.StatusBadRequest {
		t.Errorf("got %d", status)
	}
	if status, _ := webPost(t, server, session, "/api/tasks", `{"operation":"install","sdk":"go","version":"1"}`, "https://evil.example"); status != http.StatusForbidden {
		t.Errorf("cross-site requests must be rejected, got %d", status)
	}
}

// The tasks that vfox 1.1.0 brought: install and use, a fresh install, the links, the aliases and the adoption of
// what was installed before vfox kept receipts.
// A task tells every client the value that it actually took, on the route of the computer and of another environment
// alike, so that an Undo writes back that value and not what a client showed before a terminal changed it.
func TestWebTasksCarryWhatTheCommandTook(t *testing.T) {
	localRunner := testsupport.FixtureRunner().On("unuse --global maven", core.ProcessOutput{})
	insideRunner := testsupport.FixtureRunner().On("unuse --global maven", core.ProcessOutput{})
	other := testsupport.NewFakeEnvironment(env.Info{ID: "other", Kind: env.KindWSL, Name: "Other"}, insideRunner, t.TempDir())
	model := testModel(t, localRunner, other)
	otherModel, ok := model.Workspace().Model("other")
	if !ok {
		t.Fatal("the environment has no model")
	}
	for _, place := range []struct {
		name  string
		view  *state.TaskView
		route string
	}{
		{"the computer", model.Tasks, "/api/tasks"},
		{"another environment", otherModel.Tasks, "/api/environments/other/tasks"},
	} {
		t.Run(place.name, func(t *testing.T) {
			place.view.SetTakenReader(func(_ context.Context, command vfox.VfoxCommand) (state.TakenValue, error) {
				if command.Operation == vfox.OperationUnuse {
					return state.TakenValue{Version: "30"}, nil
				}
				return state.TakenValue{}, nil
			})
			server := webServer(t, model)
			session := webSession(t, server)
			if place.view == otherModel.Tasks {
				if status, body := webPost(t, server, session, "/api/environments/other/start", "", ""); status != http.StatusOK {
					t.Fatalf("start: %d %s", status, body)
				}
			}
			status, body := webPost(t, server, session, place.route, `{"operation":"unuse","sdk":"maven","scope":"global"}`, "")
			if status != http.StatusCreated {
				t.Fatalf("got %d: %s", status, body)
			}
			var created pair.TaskDTO
			decodeJSON(t, body, &created)
			// The command has not run when the answer is made: the value is read under the locks as it starts.
			waitTaskStatus(t, server, session, body, `"status":"succeeded"`)
			status, body = webGet(t, server.BaseURL()+place.route, session)
			if status != http.StatusOK {
				t.Fatalf("got %d: %s", status, body)
			}
			var listed []pair.TaskDTO
			decodeJSON(t, body, &listed)
			if len(listed) != 1 || listed[0].Taken != "30" {
				t.Errorf("the list says %+v, want the value that was taken", listed)
			}
		})
	}
}

// The task answer can precede its read of what it takes away; Undo waits for the read rather than using a blank value from
// the POST answer.
func TestWebTaskCanWaitUntilItsTakenValueIsRead(t *testing.T) {
	runner := testsupport.FixtureRunner().On("unuse --global maven", core.ProcessOutput{})
	model := testModel(t, runner)
	started, release := make(chan struct{}), make(chan struct{})
	model.Tasks.SetTakenReader(func(_ context.Context, command vfox.VfoxCommand) (state.TakenValue, error) {
		close(started)
		<-release
		return state.TakenValue{Version: "30"}, nil
	})
	server := webServer(t, model)
	session := webSession(t, server)
	status, body := webPost(t, server, session, "/api/tasks", `{"operation":"unuse","sdk":"maven","scope":"global"}`, "")
	if status != http.StatusCreated {
		t.Fatalf("start task: %d %s", status, body)
	}
	var created pair.TaskDTO
	decodeJSON(t, body, &created)
	if created.TakenReady == nil || *created.TakenReady {
		t.Fatalf("the initial answer says the value was already read: %+v", created)
	}
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("the task did not start reading the value")
	}
	type answer struct {
		status int
		body   string
		err    error
	}
	got := make(chan answer, 1)
	go func() {
		request, err := http.NewRequest(http.MethodGet, server.BaseURL()+"/api/tasks/"+strconv.Itoa(created.ID)+"?wait=taken", nil)
		if err != nil {
			got <- answer{err: err}
			return
		}
		request.AddCookie(&http.Cookie{Name: "vfox-plus-session", Value: session, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			got <- answer{err: err}
			return
		}
		defer func() { _ = response.Body.Close() }()
		content, err := io.ReadAll(response.Body)
		got <- answer{status: response.StatusCode, body: string(content), err: err}
	}()
	select {
	case response := <-got:
		t.Fatalf("wait answered before the read was released: %+v", response)
	case <-time.After(25 * time.Millisecond):
	}
	close(release)
	select {
	case response := <-got:
		if response.err != nil || response.status != http.StatusOK {
			t.Fatalf("wait: %+v", response)
		}
		var task pair.TaskDTO
		decodeJSON(t, response.body, &task)
		if task.TakenReady == nil || !*task.TakenReady || task.TakenKnown == nil || !*task.TakenKnown || task.Taken != "30" {
			t.Errorf("the waited answer is %+v, want the value that was taken", task)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the taken value")
	}
}

func TestWebTasksOfVfox110(t *testing.T) {
	model := testModel(t, testsupport.FixtureRunner())
	server := webServer(t, model)
	session := webSession(t, server)
	for _, c := range []struct{ request, operation, commandLine string }{
		{`{"operation":"install","sdk":"go","version":"1","use":true}`, "installUse", "vfox install --yes --use go@1"},
		{`{"operation":"install","sdk":"go","version":"1","reinstall":true}`, "install", "vfox install --yes --reinstall go@1"},
		{`{"operation":"link","sdk":"java","version":"17-system","path":"/opt/jdk","force":true}`, "link", "vfox link --force java@17-system /opt/jdk"},
		{`{"operation":"linkDetect","sdk":"java","yes":true}`, "linkDetect", "vfox link --detect --yes java"},
		{`{"operation":"aliasSet","sdk":"java","alias":"j17","version":"17.0.9-tem"}`, "aliasSet", "vfox alias set java j17 17.0.9-tem"},
		{`{"operation":"aliasUnset","sdk":"java","alias":"j17"}`, "aliasUnset", "vfox alias unset java j17"},
		{`{"operation":"doctorAdopt","sdk":"flutter","version":"3.47.0"}`, "doctorAdopt", "vfox doctor --adopt flutter@3.47.0"},
		{`{"operation":"doctorAdopt"}`, "doctorAdopt", "vfox doctor --adopt"},
	} {
		status, body := webPost(t, server, session, "/api/tasks", c.request, "")
		if status != http.StatusCreated || !strings.Contains(body, `"operation":"`+c.operation+`"`) || !strings.Contains(body, c.commandLine) {
			t.Errorf("%s: got %d: %s", c.request, status, body)
			continue
		}
		// The title of a task of an alias says which alias it names.
		if strings.HasPrefix(c.operation, "alias") && !strings.Contains(body, `"alias":"j17"`) {
			t.Errorf("%s: the task does not name the alias: %s", c.operation, body)
		}
		waitTaskStatus(t, server, session, body, `"status":"succeeded"`)
	}
	// Each operation refuses a request that lacks what it needs.
	for _, request := range []string{
		`{"operation":"link","sdk":"java","version":"17-system"}`,
		`{"operation":"link","sdk":"java","path":"/opt/jdk"}`,
		`{"operation":"linkDetect"}`,
		`{"operation":"aliasSet","sdk":"java","alias":"j17"}`,
		`{"operation":"aliasUnset","sdk":"java"}`,
	} {
		if status, _ := webPost(t, server, session, "/api/tasks", request, ""); status != http.StatusBadRequest {
			t.Errorf("%s: got %d, want 400", request, status)
		}
	}
}

func TestWebTaskActions(t *testing.T) {
	runner := testsupport.FixtureRunner()
	runner.OnStart("update --all", testsupport.NewFakeRunningProcess)
	model := testModel(t, runner)
	server := webServer(t, model)
	session := webSession(t, server)
	status, body := webPost(t, server, session, "/api/tasks", `{"operation":"update"}`, "")
	if status != http.StatusCreated {
		t.Fatalf("got %d: %s", status, body)
	}
	if !strings.Contains(body, `"status":"running"`) {
		t.Fatalf("got %s", body)
	}
	var created struct {
		ID int `json:"id"`
	}
	decodeJSON(t, body, &created)
	do := func(method, path string) (int, string) {
		t.Helper()
		req, err := http.NewRequest(method, server.BaseURL()+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(&http.Cookie{Name: "vfox-plus-session", Value: session, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		content, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, string(content)
	}
	id := "/api/tasks/" + strconv.Itoa(created.ID)
	if status, body := do(http.MethodGet, id); status != http.StatusOK || !strings.Contains(body, `"status":"running"`) {
		t.Errorf("got %d: %s", status, body)
	}
	if status, _ := do(http.MethodPost, id+"/cancel"); status != http.StatusOK {
		t.Errorf("got %d", status)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		_, body := do(http.MethodGet, id)
		if strings.Contains(body, `"status":"cancelled"`) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the task was not cancelled: %s", body)
		}
		time.Sleep(2 * time.Millisecond)
	}
	status, body = do(http.MethodPost, id+"/retry")
	if status != http.StatusOK {
		t.Fatalf("got %d: %s", status, body)
	}
	// The retried task waits until the process of the cancelled one has ended,
	// then runs.
	var retried struct {
		ID int `json:"id"`
	}
	decodeJSON(t, body, &retried)
	deadline = time.Now().Add(5 * time.Second)
	for {
		_, body := do(http.MethodGet, "/api/tasks/"+strconv.Itoa(retried.ID))
		if retried.ID != created.ID && strings.Contains(body, `"status":"running"`) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the retried task does not run: %s", body)
		}
		time.Sleep(2 * time.Millisecond)
	}
	if status, _ := do(http.MethodDelete, "/api/tasks/finished"); status != http.StatusOK {
		t.Errorf("got %d", status)
	}
	if status, _ := do(http.MethodGet, "/api/tasks/999999"); status != http.StatusNotFound {
		t.Errorf("got %d", status)
	}
}

func decodeJSON(t *testing.T, body string, value interface{}) {
	t.Helper()
	if err := json.Unmarshal([]byte(body), value); err != nil {
		t.Fatal(err)
	}
}

func TestWebPlugins(t *testing.T) {
	model := testModel(t, testsupport.FixtureRunner())
	server := webServer(t, model)
	session := webSession(t, server)
	status, body := webPost(t, server, session, "/api/plugins", `{"source":"https://example.com/p.zip"}`, "")
	if status != http.StatusCreated || !strings.Contains(body, `"operation":"addPlugin"`) {
		t.Errorf("got %d: %s", status, body)
	}
	for _, local := range []string{`{"source":"/etc/passwd"}`, `{"source":"mine.lua"}`, `{"source":"C:\\mine.lua"}`} {
		if status, body := webPost(t, server, session, "/api/plugins", local, ""); status != http.StatusBadRequest {
			t.Errorf("local paths must be rejected, got %d: %s", status, body)
		}
	}
	var file bytes.Buffer
	writer := multipart.NewWriter(&file)
	part, err := writer.CreateFormFile("file", "mine.lua")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("PLUGIN = {}")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPost, server.BaseURL()+"/api/plugins", &file)
	if err != nil {
		t.Fatal(err)
	}
	request.AddCookie(&http.Cookie{Name: "vfox-plus-session", Value: session, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	content, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusCreated {
		t.Errorf("got %d: %s", response.StatusCode, content)
	}
	waitTaskStatus(t, server, session, string(content), `"status":"succeeded"`)
}

// waitTaskStatus polls the task of body until its JSON contains want.
func waitTaskStatus(t *testing.T, server *pair.Server, session, body, want string) {
	t.Helper()
	var created struct {
		ID int `json:"id"`
	}
	decodeJSON(t, body, &created)
	deadline := time.Now().Add(5 * time.Second)
	for {
		status, content := webGet(t, server.BaseURL()+"/api/tasks/"+strconv.Itoa(created.ID), session)
		if status == http.StatusOK && strings.Contains(content, want) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("got %d: %s", status, content)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestWebTaskLog(t *testing.T) {
	runner := testsupport.FixtureRunner()
	runner.On("install --yes maven@3.9.16", testsupport.FixtureOutput("install-failure", 1))
	model := testModel(t, runner)
	model.Workspace().Tasks.TaskLogDir = t.TempDir()
	server := webServer(t, model)
	session := webSession(t, server)
	// A failed install keeps its full log on disk, beyond the newest lines
	// the task list shows.
	status, body := webPost(t, server, session, "/api/tasks", `{"operation":"install","sdk":"maven","version":"3.9.16"}`, "")
	if status != http.StatusCreated {
		t.Fatalf("got %d: %s", status, body)
	}
	waitTaskStatus(t, server, session, body, `"status":"failed"`)
	var created struct {
		ID int `json:"id"`
	}
	decodeJSON(t, body, &created)
	status, body = webGet(t, server.BaseURL()+"/api/tasks/"+strconv.Itoa(created.ID), session)
	if status != http.StatusOK || !strings.Contains(body, `"hasFullLog":true`) {
		t.Fatalf("got %d: %s", status, body)
	}
	status, body = webGet(t, server.BaseURL()+"/api/tasks/"+strconv.Itoa(created.ID)+"/log", session)
	if status != http.StatusOK || !strings.Contains(body, "mark installation") {
		t.Fatalf("got %d: %s", status, body)
	}
	// A task without a retained log answers 404, like an unknown task.
	status, body = webPost(t, server, session, "/api/tasks", `{"operation":"install","sdk":"go","version":"1"}`, "")
	if status != http.StatusCreated {
		t.Fatalf("got %d: %s", status, body)
	}
	waitTaskStatus(t, server, session, body, `"status":"succeeded"`)
	decodeJSON(t, body, &created)
	if status, _ := webGet(t, server.BaseURL()+"/api/tasks/"+strconv.Itoa(created.ID)+"/log", session); status != http.StatusNotFound {
		t.Fatalf("got %d", status)
	}
	if status, _ := webGet(t, server.BaseURL()+"/api/tasks/9999/log", session); status != http.StatusNotFound {
		t.Fatalf("got %d", status)
	}
	if status, _ := webGet(t, server.BaseURL()+"/api/tasks/1/log", ""); status != http.StatusUnauthorized {
		t.Fatalf("got %d", status)
	}
}

func TestWebSettings(t *testing.T) {
	model := testModel(t, testsupport.FixtureRunner())
	server := webServer(t, model)
	session := webSession(t, server)
	status, body := webGet(t, server.BaseURL()+"/api/settings", session)
	if status != http.StatusOK || !strings.Contains(body, `"language"`) {
		t.Fatalf("got %d: %s", status, body)
	}
	put := func(payload string) (int, string) {
		t.Helper()
		request, err := http.NewRequest(http.MethodPut, server.BaseURL()+"/api/settings", strings.NewReader(payload))
		if err != nil {
			t.Fatal(err)
		}
		request.AddCookie(&http.Cookie{Name: "vfox-plus-session", Value: session, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		request.Header.Set("Content-Type", "application/json")
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()
		content, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		return response.StatusCode, string(content)
	}
	if status, body := put(`{"language":"simplifiedChinese"}`); status != http.StatusOK || !strings.Contains(body, "simplifiedChinese") {
		t.Errorf("got %d: %s", status, body)
	}
	if status, _ := put(`{"language":"klingon"}`); status != http.StatusBadRequest {
		t.Errorf("got %d", status)
	}
	if status, body := put(`{"updateMirror":"https://gh-proxy.org/"}`); status != http.StatusOK || !strings.Contains(body, "gh-proxy") {
		t.Errorf("got %d: %s", status, body)
	}
	// What is no address of a mirror is refused, and changes nothing.
	if status, body := put(`{"language":"english","updateMirror":"gh-proxy.org"}`); status != http.StatusBadRequest ||
		!strings.Contains(body, pair.CodeInvalidRequest) {
		t.Errorf("got %d: %s", status, body)
	}
	if got := model.Settings.Settings(); got.UpdateMirror != "https://gh-proxy.org/" || got.Language != settings.LanguageSimplifiedChinese {
		t.Errorf("the refused request changed the settings to %q and %q", got.UpdateMirror, got.Language)
	}
	// A mirror that is stored already comes back with the other settings and is not refused.
	model.Settings.Update(func(s settings.AppSettings) settings.AppSettings { s.UpdateMirror = "abc"; return s })
	if status, body := put(`{"language":"english","updateMirror":"abc"}`); status != http.StatusOK {
		t.Errorf("got %d: %s", status, body)
	}
	if status, body := put(`{"updateMirror":""}`); status != http.StatusOK || model.Settings.Settings().UpdateMirror != "" {
		t.Errorf("got %d: %s", status, body)
	}
}

func TestWebConfig(t *testing.T) {
	runner := testsupport.FixtureRunner().
		On("config proxy.enable true", core.ProcessOutput{}).
		On("config --unset proxy.enable", core.ProcessOutput{})
	model := testModel(t, runner)
	server := webServer(t, model)
	session := webSession(t, server)
	put := func(payload string) (int, string) {
		t.Helper()
		request, err := http.NewRequest(http.MethodPut, server.BaseURL()+"/api/config", strings.NewReader(payload))
		if err != nil {
			t.Fatal(err)
		}
		request.AddCookie(&http.Cookie{Name: "vfox-plus-session", Value: session, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		request.Header.Set("Content-Type", "application/json")
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()
		content, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		return response.StatusCode, string(content)
	}
	if status, body := put(`{"key":"proxy.enable","value":"true"}`); status != http.StatusOK || !strings.Contains(body, "saved") {
		t.Errorf("got %d: %s", status, body)
	}
	request, err := http.NewRequest(http.MethodDelete, server.BaseURL()+"/api/config?key=proxy.enable", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.AddCookie(&http.Cookie{Name: "vfox-plus-session", Value: session, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		t.Errorf("got %d", response.StatusCode)
	}
}

func TestWebEvents(t *testing.T) {
	model := testModel(t, testsupport.FixtureRunner())
	server := webServer(t, model)
	session := webSession(t, server)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, server.BaseURL()+"/api/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.AddCookie(&http.Cookie{Name: "vfox-plus-session", Value: session, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	if contentType := response.Header.Get("Content-Type"); !strings.HasPrefix(contentType, "text/event-stream") {
		t.Fatalf("got %q", contentType)
	}
	reader := bufio.NewReader(response.Body)
	deadline := time.Now().Add(10 * time.Second)
	for {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for the hello event")
		}
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(line, "event: hello") {
			return
		}
	}
}

// A client learns from the inventory what the server does that it cannot tell by trying it.
func TestTheInventoryNamesTheFeaturesOfTheServer(t *testing.T) {
	server := webServer(t, testModel(t, testsupport.FixtureRunner()))
	session := webSession(t, server)
	status, body := webGet(t, server.BaseURL()+"/api/inventory", session)
	var inventory struct {
		Features []string `json:"features"`
	}
	decodeJSON(t, body, &inventory)
	if want := []string{pair.FeatureInstallCopy, pair.FeatureRestoreClearTasks, pair.FeatureIgnoreFindings, pair.FeatureMoveStorage, pair.FeatureTaskTaken}; status != http.StatusOK || !slices.Equal(inventory.Features, want) {
		t.Errorf("%d %v", status, inventory.Features)
	}
}
