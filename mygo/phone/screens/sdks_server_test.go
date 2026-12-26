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

package screens

// The fixtures of the tests of the SDK screens: a computer that answers the remote
// API over TLS with the types of package remote, and a window that is paired with
// it. Nothing here reads the user's files or the network beyond the local server.

import (
	"bytes"
	"context"
	"encoding/json"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/pairing"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/phone/store"
)

// sdkCall is one request that the fake computer got: its method, its path with its
// query, and its body.
type sdkCall struct {
	Method string
	Path   string
	Body   string
}

// sdkFailure is an answer that the fake computer gives instead of its data: the
// status, and the text of the answer.
type sdkFailure struct {
	Status  int
	Message string
	// Code and Params are what a computer of this version says besides its message, which is in English:
	// why it refused, and the values that the message names. A computer from before the codes says none.
	Code   string
	Params map[string]string
}

// sdkFake is the computer of the tests. Its data are the fields below, which a test
// sets before it makes the window. Failures and a gate, which holds the answer of
// the inventory until the test opens it, make the loading and failure states.
type sdkFake struct {
	server *httptest.Server

	// Inventory is the answer of GET /api/inventory.
	Inventory remote.Inventory
	// Profiles are the answers of GET /api/sdks/<name>/profile; a name without one
	// gets 404, as a plugin with no profile does.
	Profiles map[string]remote.Profile
	// Aliases are the answers of GET /api/sdks/<name>/aliases.
	Aliases map[string][]remote.VersionAlias
	// Infos are the answers of GET /api/sdks/<name>/info.
	Infos map[string]remote.PluginInfo
	// Fail answers the request "METHOD /path" with a failure instead of its answer.
	Fail map[string]sdkFailure
	// Unsaved are the requests "METHOD /path" that the computer does, and answers that it could not save the settings (see unsaving).
	Unsaved map[string]bool
	// Tasks is the answer of GET /api/tasks; the computer adds the tasks that are
	// started.
	Tasks []remote.Task
	// Projects is the answer of GET /api/projects; nil answers 404, as a computer
	// with an older vfox+ does.
	Projects *remote.Projects
	// Found are the answers of GET /api/sdks/<name>/detect; a name without one gets
	// 404, as a plugin that cannot look does.
	Found map[string][]remote.Detected
	// Versions are the answers of GET /api/sdks/<name>/versions.
	Versions map[string][]remote.AvailableVersion
	// Paths are the answers of GET /api/sdks/<name>/path, by "name@version", and Directories those of
	// GET /api/sdks/<name>/directories; a version without one gets 404.
	Paths       map[string]string
	Directories map[string]remote.Directories
	// Doctor is the answer of GET /api/doctor.
	Doctor remote.DoctorReport
	// Mirrors is an environment whose requests the computer answers as it does those of
	// its own, "" for none.
	Mirrors string
	// Environments is the answer of GET /api/environments; nil answers 404, as a
	// computer with an older vfox+ does.
	Environments *remote.Environments
	// System is the answer of GET /api/system; nil answers 404, as a computer with
	// an older vfox+ does.
	System *remote.System
	// outside is what was changed on the computer outside of vfox+, as in a terminal (see readAnew).
	outside map[string]func()

	// desk is the notices of the computer, which it decides from the health report, the SDKs of the system and the projects that the
	// phone asks for (see notices_fake_test.go), and events are the events that it sends over its stream.
	desk   *noticeDesk
	events chan [2]string

	mu   sync.Mutex
	gate chan struct{}
	// held are the gates of the paths whose answers HoldPath holds.
	held map[string]chan struct{}
	// releases let go of what Hold and HoldPath hold, each once, which the end of the test does for the ones that it did not.
	releases []func()
	calls    []sdkCall
}

// newSDKFake starts a computer on a local TLS server, which the test closes.
func newSDKFake(t *testing.T) *sdkFake {
	t.Helper()
	fake := &sdkFake{
		Profiles:    map[string]remote.Profile{},
		Aliases:     map[string][]remote.VersionAlias{},
		Infos:       map[string]remote.PluginInfo{},
		Fail:        map[string]sdkFailure{},
		Found:       map[string][]remote.Detected{},
		Versions:    map[string][]remote.AvailableVersion{},
		Paths:       map[string]string{},
		Doctor:      remote.DoctorReport{OK: true, Findings: []remote.DoctorFinding{}},
		Directories: map[string]remote.Directories{},
		events:      make(chan [2]string, 16),
	}
	fake.desk = newNoticeDesk(fake.noticeSources, fake.tellNotices)
	fake.server = newTLSServer(t, fake.unsaving(fake.serve))
	// A read that Hold holds waits in a handler, and closing the server waits for its handlers: a test that ends before it lets the read
	// go (a failed one, which ends at its first failure) would not end. The cleanups run last to first, so this one runs before the
	// server is closed.
	t.Cleanup(func() {
		fake.mu.Lock()
		releases := slices.Clone(fake.releases)
		fake.mu.Unlock()
		for _, release := range releases {
			release()
		}
	})
	return fake
}

// unsaving answers the requests of Unsaved as a computer whose settings cannot be saved does: next does what is asked, and the answer says
// that it could not be saved (pair.refuseUnsaved).
func (f *sdkFake) unsaving(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		f.mu.Lock()
		unsaved := f.Unsaved[req.Method+" "+req.URL.Path]
		f.mu.Unlock()
		if !unsaved {
			next(w, req)
			return
		}
		next(httptest.NewRecorder(), req)
		writeUnsaved(w)
	}
}

// writeUnsaved answers that the change of the settings that a request made is used and could not be saved.
func writeUnsaved(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusInternalServerError)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": unsavedMessage, "code": "settingsNotSaved", "params": map[string]string{"reason": "the disk is full"},
	})
}

// unsavedMessage is the phone's own wording of writeUnsaved, which is the computer's too.
const unsavedMessage = "Could not save the settings: the disk is full. The change is used until vfox+ ends."

// noticeSources are what the computer says of the sources of its notices now.
func (f *sdkFake) noticeSources() noticeSources {
	f.mu.Lock()
	defer f.mu.Unlock()
	var sources noticeSources
	doctor := f.Doctor
	sources.doctor = &doctor
	inventory := f.Inventory
	sources.inventory = &inventory
	if f.System != nil {
		system := *f.System
		sources.system = &system
	}
	if f.Projects != nil {
		projects := *f.Projects
		sources.projects = &projects
	}
	return sources
}

// tellNotices tells the phone that the notices changed, as the computer does over its stream of events.
func (f *sdkFake) tellNotices() {
	select {
	case f.events <- [2]string{remote.EventNotices, "{}"}:
	default:
	}
}

// Hold makes GET /api/inventory wait until the returned function is called, so
// that a test can see the loading state. The function may be called as often as
// it is, and does what it does once: a test that is to end whichever way it ends
// registers it with t.Cleanup, and calls it where the read is to go on. The end of
// the test lets go of what it held in any case (newSDKFake).
func (f *sdkFake) Hold() func() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gate = make(chan struct{})
	gate := f.gate
	var once sync.Once
	release := func() { once.Do(func() { close(gate) }) }
	f.releases = append(f.releases, release)
	return release
}

// HoldRequest is HoldPath for the requests of method, any method, to path, which wait before they are answered or refused (Fail).
func (f *sdkFake) HoldRequest(method, path string) func() { return f.HoldPath(method + " " + path) }

// HoldPath is Hold for GET path, whichever it is: the answers of the computer to it wait until the returned function is called.
func (f *sdkFake) HoldPath(path string) func() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.held == nil {
		f.held = map[string]chan struct{}{}
	}
	gate := make(chan struct{})
	f.held[path] = gate
	var once sync.Once
	release := func() { once.Do(func() { close(gate) }) }
	f.releases = append(f.releases, release)
	return release
}

// Requests returns the requests of method whose path starts with prefix, in the
// order they came.
func (f *sdkFake) Requests(method, prefix string) []sdkCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []sdkCall
	for _, call := range f.calls {
		if call.Method == method && strings.HasPrefix(call.Path, prefix) {
			out = append(out, call)
		}
	}
	return out
}

// readAnew makes the changes that were made outside of vfox+ where req asks the computer to read anew what they are in: the
// installed plugins ("installed") and the configuration ("config") of GET /api/inventory?refresh=…, and the projects
// ("projects") of GET /api/projects?refresh=true. Until then the computer answers with what it read before, as vfox+ does.
func readAnew(outside map[string]func(), req *http.Request) {
	var parts []string
	switch {
	case req.Method != http.MethodGet:
	case req.URL.Path == "/api/inventory":
		parts = req.URL.Query()["refresh"]
	case req.URL.Path == "/api/projects" && req.URL.Query().Get("refresh") == "true":
		parts = []string{"projects"}
	}
	for _, part := range parts {
		if change := outside[part]; change != nil {
			change()
			delete(outside, part)
		}
	}
}

// serve answers the requests of the remote API that the screens make.
func (f *sdkFake) serve(w http.ResponseWriter, req *http.Request) {
	body, _ := io.ReadAll(req.Body)
	requested := req.URL.Path
	if req.URL.RawQuery != "" {
		requested += "?" + req.URL.RawQuery
	}
	f.mu.Lock()
	f.calls = append(f.calls, sdkCall{Method: req.Method, Path: requested, Body: string(body)})
	gate := f.gate
	held := f.held[req.URL.Path]
	requestHeld := f.held[req.Method+" "+req.URL.Path]
	failure, failing := f.Fail[req.Method+" "+req.URL.Path]
	f.mu.Unlock()

	if requestHeld != nil {
		<-requestHeld
	}

	if failing {
		if failure.Code != "" {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(failure.Status)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": failure.Message, "code": failure.Code, "params": failure.Params})
			return
		}
		http.Error(w, failure.Message, failure.Status)
		return
	}
	if req.Method == http.MethodGet && req.URL.Path == "/api/inventory" && gate != nil {
		<-gate
	}
	if req.Method == http.MethodGet && held != nil {
		<-held
	}
	if f.Mirrors != "" {
		req.URL.Path = strings.Replace(req.URL.Path, "/api/environments/"+f.Mirrors+"/", "/api/", 1)
	}
	f.mu.Lock()
	readAnew(f.outside, req)
	f.mu.Unlock()
	switch {
	case req.Method == http.MethodGet && req.URL.Path == "/api/inventory":
		f.reply(w, f.Inventory)
		f.desk.ask("inventory")
	case req.Method == http.MethodGet && req.URL.Path == "/api/tasks":
		f.mu.Lock()
		tasks := append([]remote.Task{}, f.Tasks...)
		f.mu.Unlock()
		f.reply(w, tasks)
	case req.Method == http.MethodGet && strings.HasPrefix(req.URL.Path, "/api/tasks/"):
		f.serveTask(w, req)
	case req.Method == http.MethodPost && strings.HasPrefix(req.URL.Path, "/api/tasks/") && strings.HasSuffix(req.URL.Path, "/cancel"):
		f.cancelTask(w, req)
	case req.URL.Path == "/api/notices":
		// The desk reads the body of a request that marks, which was read above.
		req.Body = io.NopCloser(bytes.NewReader(body))
		f.desk.serve(w, req)
	case req.URL.Path == "/api/projects" || req.URL.Path == "/api/projects/install":
		f.serveProjects(w, req, body)
		if req.Method == http.MethodGet && req.URL.Path == "/api/projects" {
			f.desk.ask("projects")
		}
	case req.Method == http.MethodGet && req.URL.Path == "/api/doctor":
		f.mu.Lock()
		report := f.Doctor
		f.mu.Unlock()
		f.reply(w, report)
		f.desk.ask("doctor")
	case req.Method == http.MethodGet && req.URL.Path == "/api/environments" && f.Environments != nil:
		f.reply(w, f.Environments)
	case req.Method == http.MethodGet && req.URL.Path == "/api/system" && f.System != nil:
		f.reply(w, f.System)
		f.desk.ask("system")
	case req.Method == http.MethodGet && req.URL.Path == "/api/settings":
		f.reply(w, remote.AppSettings{Language: remote.LanguageSystem})
	case req.Method == http.MethodGet && req.URL.Path == "/api/events":
		// The event stream stays open until the test ends, as the desktop's does.
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		flusher, _ := w.(http.Flusher)
		if flusher != nil {
			flusher.Flush()
		}
		for {
			select {
			case event := <-f.events:
				_, _ = io.WriteString(w, "event: "+event[0]+"\ndata: "+event[1]+"\n\n")
				if flusher != nil {
					flusher.Flush()
				}
			case <-req.Context().Done():
				return
			}
		}
	case req.Method == http.MethodPost && req.URL.Path == "/api/tasks":
		var request remote.TaskRequest
		_ = json.Unmarshal(body, &request)
		f.mu.Lock()
		task := f.queueLocked(request.Operation, request.Sdk, request.Version)
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(task)
	case strings.HasPrefix(req.URL.Path, "/api/sdks/"):
		f.serveSdk(w, req)
	case req.URL.Path == "/api/config" || req.URL.Path == "/api/config/":
		w.WriteHeader(http.StatusNoContent)
	case req.Method == http.MethodDelete && req.URL.Path == "/api/doctor/ignore":
		w.WriteHeader(http.StatusNoContent)
	case req.Method == http.MethodPost && req.URL.Path == "/api/plugins":
		f.mu.Lock()
		task := f.queueLocked(remote.OperationAddPlugin, "", "")
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(task)
	default:
		http.NotFound(w, req)
	}
}

// serveSdk answers the requests about one plugin, /api/sdks/<name>/<what>.
func (f *sdkFake) serveSdk(w http.ResponseWriter, req *http.Request) {
	parts := strings.SplitN(strings.TrimPrefix(req.URL.Path, "/api/sdks/"), "/", 2)
	name, what := parts[0], ""
	if len(parts) == 2 {
		what = parts[1]
	}
	switch {
	case req.Method == http.MethodGet && what == "profile":
		profile, ok := f.Profiles[name]
		if !ok {
			http.NotFound(w, req)
			return
		}
		f.reply(w, profile)
	case req.Method == http.MethodGet && what == "aliases":
		f.reply(w, f.Aliases[name])
	case req.Method == http.MethodGet && what == "info":
		info, ok := f.Infos[name]
		if !ok {
			info = remote.PluginInfo{Name: name}
		}
		f.reply(w, info)
	case req.Method == http.MethodGet && what == "versions":
		f.reply(w, append([]remote.AvailableVersion{}, f.Versions[name]...))
	case req.Method == http.MethodGet && what == "detect":
		found, ok := f.Found[name]
		if !ok {
			http.Error(w, "the plugin cannot detect SDKs installed elsewhere", http.StatusNotFound)
			return
		}
		f.reply(w, found)
	case req.Method == http.MethodGet && what == "path":
		path, ok := f.Paths[name+"@"+req.URL.Query().Get("version")]
		if !ok {
			http.NotFound(w, req)
			return
		}
		f.reply(w, map[string]string{"path": path})
	case req.Method == http.MethodGet && what == "directories":
		directories, ok := f.Directories[name+"@"+req.URL.Query().Get("version")]
		if !ok {
			http.NotFound(w, req)
			return
		}
		f.reply(w, directories)
	case req.Method == http.MethodPut && (what == "variables" || what == "search"):
		w.WriteHeader(http.StatusNoContent)
	default:
		http.NotFound(w, req)
	}
}

// queueLocked adds a task that waits, as the computer queues one. f.mu is held.
func (f *sdkFake) queueLocked(operation, sdk, version string) remote.Task {
	id := 1
	for _, task := range f.Tasks {
		id = max(id, task.ID+1)
	}
	task := remote.Task{
		ID: id, Operation: operation, Sdk: sdk, Version: version, Status: remote.TaskQueued,
		CommandLine: "vfox " + operation, CreatedAt: "2026-11-29T10:00:00Z", Log: []string{},
	}
	f.Tasks = append(f.Tasks, task)
	return task
}

// serveTask answers GET /api/tasks/<id>.
func (f *sdkFake) serveTask(w http.ResponseWriter, req *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, task := range f.Tasks {
		if "/api/tasks/"+strconv.Itoa(task.ID) == req.URL.Path {
			f.reply(w, task)
			return
		}
	}
	http.NotFound(w, req)
}

// cancelTask cancels the task of POST /api/tasks/<id>/cancel.
func (f *sdkFake) cancelTask(w http.ResponseWriter, req *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.Tasks {
		if "/api/tasks/"+strconv.Itoa(f.Tasks[i].ID)+"/cancel" == req.URL.Path {
			f.Tasks[i].Status = remote.TaskCancelled
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	http.NotFound(w, req)
}

// serveProjects answers the routes of the projects, which a computer without any
// answers with 404.
func (f *sdkFake) serveProjects(w http.ResponseWriter, req *http.Request, body []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Projects == nil {
		http.NotFound(w, req)
		return
	}
	var request struct {
		Path string `json:"path"`
	}
	_ = json.Unmarshal(body, &request)
	switch {
	case req.Method == http.MethodGet && req.URL.Path == "/api/projects":
		f.reply(w, f.Projects)
	case req.Method == http.MethodPost && req.URL.Path == "/api/projects":
		f.Projects.Suggestions = slices.DeleteFunc(f.Projects.Suggestions, func(s string) bool { return s == request.Path })
		f.Projects.Projects = append(f.Projects.Projects, remote.Project{
			Path: request.Path, Name: path.Base(request.Path), Source: remote.ProjectContainer,
		})
		f.reply(w, f.Projects)
	case req.Method == http.MethodDelete && req.URL.Path == "/api/projects":
		removed := req.URL.Query().Get("path")
		f.Projects.Projects = slices.DeleteFunc(f.Projects.Projects, func(p remote.Project) bool { return p.Path == removed })
		f.reply(w, f.Projects)
	case req.Method == http.MethodPost && req.URL.Path == "/api/projects/install":
		queued := []remote.Task{}
		project, _ := f.Projects.Find(request.Path)
		for _, tool := range project.Tools {
			// What the computer says it refuses (Refused) and nothing else, as the computer does that has no
			// check of its own beside it: the check of the pages (pages.Tool.Refusal) must not be what keeps a
			// tool out of the tasks of these tests.
			if tool.Missing() && len(tool.Candidates) == 0 && tool.Refused == "" {
				queued = append(queued, f.queueLocked(remote.OperationInstall, tool.Sdk, tool.Required))
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(queued)
	default:
		http.NotFound(w, req)
	}
}

// reply writes value as the JSON answer of a successful request.
func (f *sdkFake) reply(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}

// sdkRoot returns the window of a phone that is paired with the fake computer, in
// English. The saved computer and its session are written to a configuration
// directory of the test, which the window reads as the app does.
func sdkRoot(t *testing.T, fake *sdkFake) *Root {
	t.Helper()
	i18n.SetLanguage(i18n.English)
	t.Cleanup(func() { i18n.SetLanguage(i18n.English) })
	config := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	dir := filepath.Join(config, configDirName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	record := store.Record{
		Name:        "fake",
		Base:        fake.server.URL,
		Fingerprint: pairing.FormatFingerprint(fake.server.Certificate().Raw),
		Certificate: store.EncodeCertificate(fake.server.Certificate().Raw),
	}
	if err := store.NewFileServerStore(filepath.Join(dir, serverFile)).Save(record); err != nil {
		t.Fatal(err)
	}
	if err := store.NewFileSessionStore(filepath.Join(dir, sessionFile)).Save("test-session"); err != nil {
		t.Fatal(err)
	}
	root, err := newQuietRoot()
	if err != nil {
		t.Fatal(err)
	}
	// The app checks the saved session in Service.Run, which keeps the event
	// stream of the computer open. The tests run it the same way, and wait until
	// the computer has accepted the phone, so that the window shows the tabs.
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go root.Service().Run(ctx)
	deadline := time.Now().Add(5 * time.Second)
	for root.Service().Status().Session != app.Paired {
		if time.Now().After(deadline) {
			t.Fatalf("the computer did not accept the phone: %v", root.Service().Status().Cause)
		}
		time.Sleep(2 * time.Millisecond)
	}
	return root
}

// sdkWindow is a window of the tests, with its frames.
func sdkWindow(t testing.TB, root *Root) *ui.Tester {
	return newTester(t, root, 480, 900)
}

// sdkSettle draws the frame once the transitions of the window are over.
func sdkSettle(tt *ui.Tester) {
	tt.Advance(2 * time.Second)
	tt.Frame()
}

// sdkHasText reports whether the frame shows a text that is exactly s.
func sdkHasText(tt *ui.Tester, s string) bool {
	for _, text := range tt.Texts() {
		if text == s {
			return true
		}
	}
	return false
}

// sdkWait draws frames until the frame meets cond. The loads of the screens run in
// the background, so a test waits for them this way; it fails after a few seconds.
func sdkWait(t *testing.T, tt *ui.Tester, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		tt.Frame()
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s; the frame shows %q", what, tt.Texts())
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// sdkWaitText waits until the frame shows the text s exactly.
func sdkWaitText(t *testing.T, tt *ui.Tester, s string) {
	t.Helper()
	sdkWait(t, tt, "the frame does not show "+s, func() bool { return sdkHasText(tt, s) })
}

// sdkClickScrolled clicks the element that shows text. It scrolls the window down
// until the element is in it first, since a long list is taller than the window.
func sdkClickScrolled(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	for range 80 {
		if box, ok := tt.Find(text); ok && box.Y >= 0 && box.Y+box.H <= 900 {
			if err := tt.Click(text); err != nil {
				t.Fatalf("Click(%q): %v", text, err)
			}
			return
		}
		tt.Scroll(ui.Point{X: 240, Y: 450}, 0, 300)
		tt.Frame()
	}
	t.Fatalf("%q does not come into the window; the frame shows %q", text, tt.Texts())
}

// sdkClickSwitch clicks the switch at the end of the row whose title shows text. The
// switch is labelled with the same text, and a click on the text would reach the
// title of the row, so the switch is told apart by its place: the row's padding, and
// half of the width of the switch, from the right edge of the window.
func sdkClickSwitch(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	box, ok := tt.Find(text)
	if !ok {
		t.Fatalf("no element shows %q; the frame shows %q", text, tt.Texts())
	}
	const fromEdge = 16 + 16 + 26
	tt.ClickAt(ui.Point{X: 480 - fromEdge, Y: box.Y + box.H/2})
}

// sdkBesideGap is how far past the right edge of the anchor the click of
// sdkClickBeside lands, in points.
const sdkBesideGap = 28

// sdkClickBeside clicks the place just right of the element that shows anchor, where
// the button next to it is, in a row that ends with the anchor's button. A dialog
// titles itself with the text of its confirm button, and a click on the text would
// reach the title, so the confirm button is told apart by its place.
func sdkClickBeside(t *testing.T, tt *ui.Tester, anchor string) {
	t.Helper()
	box, ok := tt.Find(anchor)
	if !ok {
		t.Fatalf("no element shows %q; the frame shows %q", anchor, tt.Texts())
	}
	tt.ClickAt(ui.Point{X: box.X + box.W + sdkBesideGap, Y: box.Y + box.H/2})
}

// sdkShot saves the frame as a PNG in the directory named by PHONE_SDK_SHOTS, for
// the check of the layout by eye. Without the variable, nothing is saved.
func sdkShot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	checkLanguage(t, tt)
	dir := os.Getenv("PHONE_SDK_SHOTS")
	if dir == "" {
		return
	}
	file, err := os.Create(filepath.Join(dir, name+".png")) //nolint:gosec // G304, G703: PHONE_SDK_SHOTS names the directory; a developer sets it to keep the pictures.
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	if err := png.Encode(file, tt.Image()); err != nil {
		t.Fatal(err)
	}
}
