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
	"bytes"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/fakemachine"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/pair"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// answered is an answer of the server, whole.
type answered struct {
	status int
	header http.Header
	// closed is whether the server ends the connection with the answer.
	closed  bool
	body    string
	refusal pair.Refusal
}

// call sends a request of the device of session, with the headers that the test adds, and reads the answer.
func call(t *testing.T, method, url, session, body string, headers map[string]string) answered {
	t.Helper()
	request, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if session != "" {
		request.AddCookie(&http.Cookie{Name: "vfox-plus-session", Value: session, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	}
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	for name, value := range headers {
		if name == "Host" {
			request.Host = value
			continue
		}
		request.Header.Set(name, value)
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
	one := answered{status: response.StatusCode, header: response.Header, closed: response.Close, body: string(content)}
	if strings.HasPrefix(response.Header.Get("Content-Type"), "application/json") {
		_ = json.Unmarshal(content, &one.refusal)
	}
	return one
}

// The answers that say that something was made are JSON, with the type that says so: the status is written after the
// headers, which is what sends them.
func TestTheAnswersThatSaySomethingWasMadeAreJSON(t *testing.T) {
	releases := testsupport.VfoxReleases(t, "amd64", []byte("#!/bin/sh\n"), nil)
	folder := t.TempDir()
	if err := os.WriteFile(folder+"/.vfox.toml", []byte("[tools]\ngolang = \"1.27.0\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	workspace := state.NewWorkspace(state.WorkspaceOptions{
		Runner: testsupport.FixtureRunner(), SettingsStore: settings.NewMemorySettingsStore(settings.DefaultSettings()),
		Environment: map[string]string{"HOME": t.TempDir()}, OS: "linux", FindInstalls: fakemachine.None,
		VfoxReleases: releases.URL + "/latest", HTTPClient: releases.Client(),
	})
	t.Cleanup(workspace.Dispose)
	workspace.Start()
	<-workspace.Local.Installed.EnsureLoaded()
	if _, err := workspace.Local.Projects.Add(folder); err != nil {
		t.Fatal(err)
	}
	control := &fakeControl{}
	server, err := pair.NewServer(pair.Options{Workspace: workspace, Control: control})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	session := webSession(t, server)
	base := server.BaseURL()
	project, err := json.Marshal(map[string]string{"path": folder})
	if err != nil {
		t.Fatal(err)
	}
	// What the installer has to plan before it installs.
	for until := time.Now().Add(5 * time.Second); time.Now().Before(until); time.Sleep(10 * time.Millisecond) {
		if _, text := webGet(t, base+"/api/vfox/installer", session); strings.Contains(text, `"phase":"planned"`) {
			break
		}
	}
	for name, c := range map[string]struct {
		method, path, body string
		want               int
	}{
		"a task":                     {http.MethodPost, "/api/tasks", `{"operation":"install","sdk":"go","version":"1"}`, http.StatusCreated},
		"a plugin from a URL":        {http.MethodPost, "/api/plugins", `{"source":"https://example.com/p.zip"}`, http.StatusCreated},
		"the installs of a project":  {http.MethodPost, "/api/projects/install", string(project), http.StatusCreated},
		"the install of vfox":        {http.MethodPost, "/api/vfox/installer", `{"version":"1.1.1"}`, http.StatusAccepted},
		"the end of the application": {http.MethodPost, "/api/quit", ``, http.StatusAccepted},
	} {
		answer := call(t, c.method, base+c.path, session, c.body, nil)
		if answer.status != c.want || answer.header.Get("Content-Type") != "application/json; charset=utf-8" {
			t.Errorf("%s: %d %q: %s", name, answer.status, answer.header.Get("Content-Type"), answer.body)
		}
	}
	// The install of vfox goes on in the background, into the home of the test: it ends before the folders of the
	// test are removed, or the removal meets what it is writing.
	for until := time.Now().Add(30 * time.Second); time.Now().Before(until); time.Sleep(10 * time.Millisecond) {
		if _, text := webGet(t, base+"/api/vfox/installer", session); strings.Contains(text, `"phase":"done"`) || strings.Contains(text, `"phase":"failed"`) {
			break
		}
	}
	// The answer that ends the connection is whole, and says that it does.
	answer := call(t, http.MethodPost, base+"/api/quit", session, ``, nil)
	if length := answer.header.Get("Content-Length"); length != strconv.Itoa(len(answer.body)) || !answer.closed ||
		!strings.Contains(answer.body, `"quitting":true`) {
		t.Errorf("got %v %q", answer.header, answer.body)
	}
}

// A refusal has its code, and the values that its message names: a client says it in its own words.
func TestEveryRefusalHasItsCodeAndTheValuesOfItsMessage(t *testing.T) {
	runner := testsupport.FixtureRunner().
		On("link --detect golang", core.ProcessOutput{ExitCode: 1, Stderr: "golang: the plugin cannot detect SDKs installed elsewhere\n"})
	model := testModel(t, runner)
	control := &fakeControl{}
	server, err := pair.NewServer(pair.Options{Workspace: model.Workspace(), Control: control})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	session := webSession(t, server)
	base := server.BaseURL()
	type request struct{ method, path, body string }
	for name, c := range map[string]struct {
		request request
		status  int
		code    string
		params  map[string]string
	}{
		"a port of the system":                      {request{http.MethodPut, "/api/web", `{"port":80}`}, 400, pair.CodeInvalidPort, map[string]string{"min": "1024", "max": "65535"}},
		"a body that is no JSON":                    {request{http.MethodPut, "/api/web", `[1]`}, 400, pair.CodeInvalidRequest, nil},
		"an unknown language":                       {request{http.MethodPut, "/api/settings", `{"language":"klingon"}`}, 400, pair.CodeUnknownLanguage, nil},
		"another vfox executable":                   {request{http.MethodPut, "/api/settings", `{"vfoxExecutable":"/tmp/vfox"}`}, 403, pair.CodeChangeOnComputer, nil},
		"the section of the folder of the versions": {request{http.MethodDelete, "/api/config?key=storage", ``}, 403, pair.CodeChangeOnComputer, nil},
		"the folder of the versions in capitals":    {request{http.MethodPut, "/api/config", `{"key":"Storage.SdkPath","value":"/tmp"}`}, 403, pair.CodeChangeOnComputer, nil},
		"a method that is none":                     {request{http.MethodDelete, "/api/web", ``}, 405, pair.CodeMethodNotAllowed, nil},
		"a route that is none":                      {request{http.MethodGet, "/api/sdks/nodejs/nope", ``}, 404, pair.CodeNoSuchEndpoint, nil},
		"a task that is none":                       {request{http.MethodGet, "/api/tasks/999999", ``}, 404, pair.CodeNoSuchTask, nil},
		"a log that is none":                        {request{http.MethodGet, "/api/tasks/1/log", ``}, 404, pair.CodeNoSuchTask, nil},
		"an environment that is none":               {request{http.MethodGet, "/api/environments/nope/inventory", ``}, 404, pair.CodeNoSuchEnvironment, nil},
		"a project that is none":                    {request{http.MethodDelete, "/api/projects?path=%2Fnope", ``}, 404, pair.CodeNoSuchProject, nil},
		"a project that is not suggested":           {request{http.MethodPost, "/api/projects", `{"path":"/etc"}`}, 400, pair.CodeProjectNotSuggested, nil},
		"a project without a path":                  {request{http.MethodPost, "/api/projects", `{}`}, 400, pair.CodeMissingFields, nil},
		"a device that is none":                     {request{http.MethodDelete, "/api/devices/none", ``}, 404, pair.CodeNoSuchDevice, nil},
		"an operation that is none":                 {request{http.MethodPost, "/api/tasks", `{"operation":"bogus"}`}, 400, pair.CodeUnknownOperation, nil},
		"a task without what it needs":              {request{http.MethodPost, "/api/tasks", `{"operation":"install","sdk":"go"}`}, 400, pair.CodeMissingFields, nil},
		"a scope that the browser does not offer":   {request{http.MethodPost, "/api/tasks", `{"operation":"use","sdk":"go","version":"1","scope":"project","path":"/etc"}`}, 400, pair.CodeScopeNotOffered, nil},
		"a plugin that is a file of the computer":   {request{http.MethodPost, "/api/tasks", `{"operation":"add","source":"/etc/passwd"}`}, 400, pair.CodePluginSourceRefused, nil},
		"a plugin of no registry":                   {request{http.MethodPost, "/api/tasks", `{"operation":"addAndLink","source":"nonsuch","links":[{"version":"1","path":"/usr"}]}`}, 400, pair.CodeNotInRegistry, nil},
		"a plugin file as a source":                 {request{http.MethodPost, "/api/plugins", `{"source":"mine.lua"}`}, 400, pair.CodePluginSourceRefused, nil},
		"a plugin without a source":                 {request{http.MethodPost, "/api/plugins", `{}`}, 400, pair.CodeMissingFields, nil},
		"a name of a version that is installed":     {request{http.MethodPost, "/api/tasks", `{"operation":"link","sdk":"nodejs","version":"24.11.1","path":"/usr/local"}`}, 400, pair.CodeLinkNameInstalled, map[string]string{"sdk": "nodejs", "name": "24.11.1"}},
		"a name of a version that cannot be":        {request{http.MethodPost, "/api/tasks", `{"operation":"link","sdk":"nodejs","version":"latest","path":"/usr/local"}`}, 400, pair.CodeLinkNameInvalid, map[string]string{"name": "latest"}},
		"a mirror without a scheme":                 {request{http.MethodPut, "/api/sdks/nodejs/variables", `{"key":"VFOX_NODEJS_MIRROR","value":"npmmirror.com/mirrors/node"}`}, 400, pair.CodeVariableNotAddress, map[string]string{"key": "VFOX_NODEJS_MIRROR"}},
		"a value that is no choice":                 {request{http.MethodPut, "/api/sdks/nodejs/variables", `{"key":"VFOX_NODEJS_LIBC","value":"gnu"}`}, 400, pair.CodeVariableNotChoice, map[string]string{"key": "VFOX_NODEJS_LIBC"}},
		"a variable that the plugin does not read":  {request{http.MethodPut, "/api/sdks/nodejs/variables", `{"key":"HOME","value":"x"}`}, 400, pair.CodeUnknownVariable, map[string]string{"name": "nodejs", "key": "HOME"}},
		"a variable without a key":                  {request{http.MethodPut, "/api/sdks/nodejs/variables", `{}`}, 400, pair.CodeMissingFields, nil},
		"a plugin without a profile":                {request{http.MethodGet, "/api/sdks/mvn2/profile", ``}, 404, pair.CodeNoProfile, map[string]string{"name": "mvn2"}},
		"a choice that the plugin does not list":    {request{http.MethodGet, "/api/sdks/java/versions?search=nonsuch", ``}, 400, pair.CodeUnknownSearch, map[string]string{"name": "java", "value": "nonsuch"}},
		"a plugin that offers no choice":            {request{http.MethodPut, "/api/sdks/nodejs/search", `{"value":"x"}`}, 404, pair.CodeNoSearchChoice, map[string]string{"name": "nodejs"}},
		"a plugin that cannot look":                 {request{http.MethodGet, "/api/sdks/golang/detect", ``}, 404, pair.CodeDetectUnsupported, nil},
		"a pairing without devices that connect":    {request{http.MethodPost, "/api/web/pairing", `{}`}, 200, "", nil},
		"a session that is none":                    {request{http.MethodGet, "/api/web", ``}, 401, pair.CodeNotPaired, nil},
	} {
		cookie := session
		if c.status == 401 {
			cookie = ""
		}
		if c.code == "" {
			continue
		}
		answer := call(t, c.request.method, base+c.request.path, cookie, c.request.body, nil)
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
	// A request of another site, and a body that is read too large, say so as well.
	answer := call(t, http.MethodPut, base+"/api/web", session, `{"lightweight":true}`, map[string]string{"Origin": "https://evil.example"})
	if answer.status != http.StatusForbidden || answer.refusal.Code != pair.CodeCrossSite {
		t.Errorf("got %d %s", answer.status, answer.body)
	}
	// The pairing, once nothing lets devices connect, and the end of the application of a server that is none of one.
	for path, code := range map[string]string{"/api/web/pairing": pair.CodeOtherDevicesOff, "/api/quit": ""} {
		if code == "" {
			continue
		}
		control.mu.Lock()
		control.linkErr = pair.ErrNoRemote
		control.mu.Unlock()
		if answer := call(t, http.MethodPost, base+path, session, `{}`, nil); answer.status != http.StatusConflict || answer.refusal.Code != code {
			t.Errorf("%s: got %d %s", path, answer.status, answer.body)
		}
	}
	control.mu.Lock()
	control.linkErr = pair.ErrNoAddress
	control.mu.Unlock()
	if answer := call(t, http.MethodPost, base+"/api/web/pairing", session, `{}`, nil); answer.refusal.Code != pair.CodeNoSuchAddress || answer.status != http.StatusConflict {
		t.Errorf("got %d %s", answer.status, answer.body)
	}
	bare, _, _ := controlledServer(t, nil)
	_, bareSession := bare.BaseURL(), webSession(t, bare)
	for path, code := range map[string]string{"/api/web/pairing": pair.CodeNoPairing, "/api/quit": pair.CodeNoQuit} {
		if answer := call(t, http.MethodPost, bare.BaseURL()+path, bareSession, `{}`, nil); answer.status != http.StatusNotFound || answer.refusal.Code != code {
			t.Errorf("%s: got %d %s", path, answer.status, answer.body)
		}
	}
}

// A refusal of an upload says that the file is too large, and one that is no file says so.
func TestAnUploadThatCannotBeReadIsRefused(t *testing.T) {
	model := testModel(t, testsupport.FixtureRunner())
	server := webServer(t, model)
	session := webSession(t, server)
	upload := func(alias string, file []byte) answered {
		var form bytes.Buffer
		writer := multipart.NewWriter(&form)
		part, err := writer.CreateFormFile("file", "mine.lua")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = part.Write(file)
		_ = writer.WriteField("alias", alias)
		_ = writer.Close()
		return call(t, http.MethodPost, server.BaseURL()+"/api/plugins", session, form.String(), map[string]string{"Content-Type": writer.FormDataContentType()})
	}
	if answer := upload("a b", []byte("PLUGIN = {}")); answer.status != http.StatusBadRequest || answer.refusal.Code != pair.CodeInvalidAlias || answer.refusal.Params["alias"] != "a b" {
		t.Errorf("an alias that is none: %d %s", answer.status, answer.body)
	}
	if answer := upload("", bytes.Repeat([]byte("x"), 34<<20)); answer.status != http.StatusRequestEntityTooLarge || answer.refusal.Code != pair.CodeRequestTooLarge {
		t.Errorf("a file that is too large: %d %.200s", answer.status, answer.body)
	}
	request, err := http.NewRequest(http.MethodPost, server.BaseURL()+"/api/plugins", strings.NewReader("not a form"))
	if err != nil {
		t.Fatal(err)
	}
	request.AddCookie(&http.Cookie{Name: "vfox-plus-session", Value: session, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	request.Header.Set("Content-Type", "multipart/form-data; boundary=x")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	var refusal pair.Refusal
	if err := json.NewDecoder(response.Body).Decode(&refusal); err != nil || response.StatusCode != http.StatusBadRequest || refusal.Code != pair.CodeUploadUnreadable {
		t.Errorf("a form that cannot be read: %d %+v %v", response.StatusCode, refusal, err)
	}
}

// vfox says that it knows no plugin of the name in a way of its own, which is a 404 and not a failure of vfox.
func TestAPluginThatVfoxDoesNotKnowIsNotFound(t *testing.T) {
	notInstalled := func(extra string) core.ProcessOutput {
		return core.ProcessOutput{ExitCode: 1, Stderr: "nosuchsdk not supported, error: nosuchsdk not installed" + extra + "\n"}
	}
	runner := testsupport.FixtureRunner().
		On("info nosuchsdk --format "+vfox.PluginInfoTemplate, notInstalled("")).
		On("search nosuchsdk", core.ProcessOutput{ExitCode: 1, Stderr: "nosuchsdk not supported, error: Plugin nosuchsdk is not installed. Use the -y flag to automatically install plugins in non-interactive environments\n"}).
		On("link --detect nosuchsdk", notInstalled(" (add its plugin first: vfox add nosuchsdk)")).
		On("doctor --json nosuchsdk", notInstalled("")).
		On("info flaky --format "+vfox.PluginInfoTemplate, core.ProcessOutput{ExitCode: 1, Stderr: "connection refused\n"})
	server := webServer(t, testModel(t, runner))
	session := webSession(t, server)
	for _, path := range []string{
		"/api/sdks/nosuchsdk/info", "/api/sdks/nosuchsdk/versions", "/api/sdks/nosuchsdk/detect", "/api/doctor?sdk=nosuchsdk",
		"/api/sdks/bad%20name/info", "/api/sdks/..%252fx/versions",
	} {
		answer := call(t, http.MethodGet, server.BaseURL()+path, session, "", nil)
		if answer.status != http.StatusNotFound || answer.refusal.Code != pair.CodeNoSuchPlugin || answer.refusal.Params["name"] == "" || answer.refusal.Error == "" {
			t.Errorf("%s: got %d %s", path, answer.status, answer.body)
		}
	}
	// A failure of vfox that is no word about the plugin stays a failure of vfox.
	answer := call(t, http.MethodGet, server.BaseURL()+"/api/sdks/flaky/info", session, "", nil)
	if answer.status != http.StatusBadGateway || answer.refusal.Code != "" || !strings.Contains(answer.refusal.Error, "connection refused") {
		t.Errorf("got %d %s", answer.status, answer.body)
	}
}

// Input that vfox does not take is the mistake of whoever sent it, which is a 400 with what it is, and no failure of the
// server.
func TestInputThatVfoxDoesNotTakeIsRefusedAsInvalid(t *testing.T) {
	server := webServer(t, testModel(t, testsupport.FixtureRunner()))
	session := webSession(t, server)
	for name, c := range map[string]struct {
		method, path, body string
		code               string
		param, value       string
	}{
		"an SDK of a name that none is":       {http.MethodPost, "/api/tasks", `{"operation":"install","sdk":"bad name","version":"1"}`, pair.CodeInvalidPluginName, "name", "bad name"},
		"a version that is a flag":            {http.MethodPost, "/api/tasks", `{"operation":"install","sdk":"go","version":"-x"}`, pair.CodeInvalidVersion, "version", "-x"},
		"a version that names a place":        {http.MethodPost, "/api/tasks", `{"operation":"uninstall","sdk":"go","version":"a b"}`, pair.CodeInvalidVersion, "version", "a b"},
		"a plugin that is a path":             {http.MethodPost, "/api/tasks", `{"operation":"remove","sdk":"../x"}`, pair.CodeInvalidPluginName, "name", "../x"},
		"an update of such a plugin":          {http.MethodPost, "/api/tasks", `{"operation":"update","sdk":"-x"}`, pair.CodeInvalidPluginName, "name", "-x"},
		"an alias with a space":               {http.MethodPost, "/api/tasks", `{"operation":"aliasSet","sdk":"java","alias":"a b","version":"1"}`, pair.CodeInvalidAlias, "alias", "a b"},
		"an alias to take away":               {http.MethodPost, "/api/tasks", `{"operation":"aliasUnset","sdk":"java","alias":"-a"}`, pair.CodeInvalidAlias, "alias", "-a"},
		"an alias of an added plugin":         {http.MethodPost, "/api/tasks", `{"operation":"add","source":"https://example.com/p.zip","alias":"a b"}`, pair.CodeInvalidAlias, "alias", "a b"},
		"an alias of a plugin by URL":         {http.MethodPost, "/api/plugins", `{"source":"https://example.com/p.zip","alias":"a b"}`, pair.CodeInvalidAlias, "alias", "a b"},
		"an SDK to look for installs of":      {http.MethodPost, "/api/tasks", `{"operation":"linkDetect","sdk":"bad name"}`, pair.CodeInvalidPluginName, "name", "bad name"},
		"an SDK of a link":                    {http.MethodPost, "/api/tasks", `{"operation":"link","sdk":"bad name","version":"system","path":"/usr"}`, pair.CodeInvalidPluginName, "name", "bad name"},
		"an adoption of such an SDK":          {http.MethodPost, "/api/tasks", `{"operation":"doctorAdopt","sdk":"bad name"}`, pair.CodeInvalidPluginName, "name", "bad name"},
		"a version without an SDK":            {http.MethodPost, "/api/tasks", `{"operation":"doctorAdopt","version":"1"}`, pair.CodeMissingFields, "", ""},
		"a health check of such an SDK":       {http.MethodGet, "/api/doctor?sdk=bad%20name", ``, pair.CodeInvalidPluginName, "name", "bad name"},
		"a health check of a version":         {http.MethodGet, "/api/doctor?sdk=go&version=-x", ``, pair.CodeInvalidVersion, "version", "-x"},
		"a health check of a version of none": {http.MethodGet, "/api/doctor?version=1", ``, pair.CodeMissingFields, "", ""},
	} {
		answer := call(t, c.method, server.BaseURL()+c.path, session, c.body, nil)
		if answer.status != http.StatusBadRequest || answer.refusal.Code != c.code || answer.refusal.Error == "" {
			t.Errorf("%s: got %d %s", name, answer.status, answer.body)
			continue
		}
		if c.param != "" && answer.refusal.Params[c.param] != c.value {
			t.Errorf("%s: got %s", name, answer.body)
		}
	}
}

// A pairing link that a proxy asks for names the host that it asked, which has no port where the proxy listens on the
// port of its scheme: the port of the application is no port of the proxy.
func TestAPairingLinkNamesTheHostThatItWasAskedFor(t *testing.T) {
	server := webServer(t, testModel(t, testsupport.FixtureRunner()))
	session := webSession(t, server)
	for host, want := range map[string]string{
		"vfox.example.com":      "http://vfox.example.com/auth/connect/",
		"vfox.example.com:8443": "http://vfox.example.com:8443/auth/connect/",
		"192.168.1.5":           "http://192.168.1.5/auth/connect/",
		"[2001:db8::1]":         "http://[2001:db8::1]/auth/connect/",
		"[2001:db8::1]:8369":    "http://[2001:db8::1]:8369/auth/connect/",
	} {
		answer := call(t, http.MethodGet, server.BaseURL()+"/api/token", session, "", map[string]string{"Host": host})
		var made struct{ URL string }
		decodeJSON(t, answer.body, &made)
		if !strings.HasPrefix(made.URL, want) {
			t.Errorf("a request for %s got %q, want a link that begins with %q", host, made.URL, want)
		}
	}
	// A link that was made for a host works on the address of the application.
	_, token, _ := strings.Cut("x"+strings.TrimPrefix(call(t, http.MethodGet, server.BaseURL()+"/api/token", session, "", map[string]string{"Host": "p.example"}).body, ""), "/auth/connect/")
	token, _, _ = strings.Cut(token, `"`)
	if status, _, _ := connect(t, server.BaseURL()+"/auth/connect/"+token); status != http.StatusNoContent {
		t.Errorf("got %d", status)
	}
}

// The web interface says in its own words every code that the server answers with: a code without words shows the
// English of the message, in a page that is in Chinese.
func TestTheWebInterfaceSaysEveryCodeOfTheServer(t *testing.T) {
	codes := codesOfTheServer(t)
	if len(codes) < 30 {
		t.Fatalf("only %d codes were found: %v", len(codes), codes)
	}
	words, err := os.ReadFile("../web/src/refusals.ts")
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range codes {
		if !bytes.Contains(words, []byte("\n  "+code+": ")) {
			t.Errorf("mygo/web/src/refusals.ts does not say %q", code)
		}
	}
}

// codesOfTheServer are the values of the constants Code… of refusal.go.
func codesOfTheServer(t *testing.T) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "refusal.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var codes []string
	ast.Inspect(file, func(node ast.Node) bool {
		spec, ok := node.(*ast.ValueSpec)
		if !ok {
			return true
		}
		for i, name := range spec.Names {
			if !strings.HasPrefix(name.Name, "Code") || i >= len(spec.Values) {
				continue
			}
			if literal, ok := spec.Values[i].(*ast.BasicLit); ok {
				value, err := strconv.Unquote(literal.Value)
				if err != nil {
					t.Fatal(err)
				}
				codes = append(codes, value)
			}
		}
		return true
	})
	slices.Sort(codes)
	if len(slices.Compact(slices.Clone(codes))) != len(codes) {
		t.Errorf("two codes are the same: %v", codes)
	}
	return codes
}
