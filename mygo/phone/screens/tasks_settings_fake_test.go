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

// tsFake is a computer for the rendering tests of the tasks and the settings: the
// remote API over TLS, with the state that a test sets. Each change that a screen
// makes to the computer is recorded, so that a test can check what was asked.
// Screenshots are written only when VFOX_PHONE_SHOTS names a directory.

import (
	"bytes"
	"context"
	"encoding/json"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/phone/store"
)

// tsSession is the session of the fake computer, which the phone sends as its cookie.
const tsSession = "test-session"

type tsFake struct {
	server      *httptest.Server
	fingerprint string
	certificate []byte

	mu       sync.Mutex
	tasks    []remote.Task
	logs     map[int]string
	settings remote.AppSettings
	web      remote.WebState
	// devices is the answer of GET /api/devices; nil answers 404, as a computer with an older vfox+ does.
	devices []remote.Device
	// devicesBroken is why the computer cannot read the list of the devices: it answers GET /api/devices with that and the status
	// 500, empty where it reads it.
	devicesBroken string
	config        []remote.ConfigEntry
	calls         []string
	// storage is the answer of GET /api/storage; nil answers 404, as a computer with an older vfox+ does.
	storage *remote.Storage
	// configRefused is why the computer refuses to change the configuration, empty where it takes it.
	configRefused string
	// resetBreaks says what the computer cannot do once a key of the configuration has been reset: "read" answers no read of
	// the inventory, and "config" gives the configuration with an error. broken is what it cannot do now.
	resetBreaks, broken string
	// cleared are the tasks that the last clearing of the finished ones forgot, and clearing is its number.
	cleared  []remote.Task
	clearing int
	// pairingRefused is why the computer makes no pairing link, empty where it does.
	pairingRefused string
	// environments are those of GET /api/environments, none for an older computer.
	environments []remote.Environment

	// vfox is how the vfox of the inventory stands, one that runs when nil.
	vfox *remote.VfoxStatus
	// older says that the computer has an older vfox+, which names no features.
	older bool

	// busyPort is a port that the computer cannot use for other devices, 0 for none, and busyCoded
	// says that the computer gives the code of that refusal, as one of this version does.
	busyPort  int
	busyCoded bool

	// gates holds the paths whose answers wait for their test to release them (see tsHold).
	gates map[string]chan struct{}

	// events are the events that the computer sends over its stream, as pairs of a name and its data.
	events chan [2]string

	// outside is what was changed on the computer outside of vfox+, as in a terminal (see readAnew).
	outside map[string]func()

	// keeps says that the computer takes the changes of the configuration, the settings and the connections that it is asked
	// for and has what it had still, as one that is changed back before the phone reads it: the answer says the old value.
	keeps bool
	// reads counts the reads of each path, and holds are the answers that wait for their test (see tsHoldReply).
	reads map[string]int
	holds []*tsHold
}

// tsHold is the answer of one request that waits, once the computer has handled it, until its test lets it go.
type tsHold struct {
	method, path string
	match        func(body string) bool
	// arrived is closed once the computer has handled the request that the hold keeps, and gate lets its answer go.
	arrived, gate chan struct{}
	taken         bool
}

// tsNewFake starts a computer, and stops it when the test ends.
func tsNewFake(t *testing.T) *tsFake {
	t.Helper()
	f := &tsFake{logs: map[int]string{}, events: make(chan [2]string, 8)}
	f.server = newTLSServer(t, http.HandlerFunc(f.serve))
	base, err := url.Parse(f.server.URL)
	if err != nil {
		t.Fatal(err)
	}
	probe, err := remote.Probe(context.Background(), base)
	if err != nil {
		t.Fatal(err)
	}
	f.fingerprint = probe.Fingerprint
	f.certificate = probe.Certificate
	return f
}

// tsRoot returns the window of a phone that is paired with the computer f. The
// configuration directory is one of the test.
func tsRoot(t *testing.T, f *tsFake) *Root {
	t.Helper()
	i18n.SetLanguage(i18n.English)
	t.Cleanup(func() {
		settingsSystemLanguages = nil
		i18n.SetLanguage(i18n.English)
	})
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	dir = filepath.Join(dir, configDirName)
	servers := store.NewFileServerStore(filepath.Join(dir, serverFile))
	sessions := store.NewFileSessionStore(filepath.Join(dir, sessionFile))
	if err := servers.Save(store.Record{Name: "desktop", Base: f.server.URL, Fingerprint: f.fingerprint, Certificate: store.EncodeCertificate(f.certificate)}); err != nil {
		t.Fatal(err)
	}
	if err := sessions.Save(tsSession); err != nil {
		t.Fatal(err)
	}
	root, err := newQuietRoot()
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// tsSetTasks replaces the tasks of the computer.
func (f *tsFake) tsSetTasks(tasks ...remote.Task) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tasks = tasks
}

// tsSetStatus changes the status of a task that the computer has.
func (f *tsFake) tsSetStatus(id int, status string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.tasks {
		if f.tasks[i].ID == id {
			f.tasks[i].Status = status
		}
	}
}

// tsRecorded returns the changes that the screens asked for, in order.
func (f *tsFake) tsRecorded() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

// tsHasCall reports whether a change was asked for, by its method and path.
func (f *tsFake) tsHasCall(call string) bool {
	for _, got := range f.tsRecorded() {
		if got == call {
			return true
		}
	}
	return false
}

// tsWaitCall draws the frames until the computer has a change, and fails at the
// deadline.
func tsWaitCall(t *testing.T, tt *ui.Tester, f *tsFake, call string) {
	t.Helper()
	tsWaitUntil(t, tt, "the computer to receive "+call, func() bool { return f.tsHasCall(call) })
}

// tsHold makes the computer keep its answer to one path until the returned function is
// called, or the test ends. A test uses it to have one read answered after the others,
// which is an order that a busy computer may give.
func (f *tsFake) tsHold(t *testing.T, path string) func() {
	t.Helper()
	gate := make(chan struct{})
	f.mu.Lock()
	if f.gates == nil {
		f.gates = map[string]chan struct{}{}
	}
	f.gates[path] = gate
	f.mu.Unlock()
	var once sync.Once
	release := func() { once.Do(func() { close(gate) }) }
	t.Cleanup(release)
	return release
}

// tsHoldReply makes the computer keep the answer of the next request of method and path whose body match accepts, any where it is
// nil, once it has handled it, until the returned function is called, or the test ends. arrived is closed once it is kept. A
// test uses it to have what the computer says arrive in another order than it was said, which a slow network may do.
func (f *tsFake) tsHoldReply(t *testing.T, method, path string, match func(body string) bool) (arrived <-chan struct{}, release func()) {
	t.Helper()
	hold := &tsHold{method: method, path: path, match: match, arrived: make(chan struct{}), gate: make(chan struct{})}
	f.mu.Lock()
	f.holds = append(f.holds, hold)
	f.mu.Unlock()
	var once sync.Once
	release = func() { once.Do(func() { close(hold.gate) }) }
	t.Cleanup(release)
	return hold.arrived, release
}

// serve answers the request, and keeps the answer where a test holds it.
func (f *tsFake) serve(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/api/events" {
		f.respond(w, r)
		return
	}
	body, _ := io.ReadAll(r.Body)
	r.Body = io.NopCloser(bytes.NewReader(body))
	f.mu.Lock()
	var held *tsHold
	for _, hold := range f.holds {
		if !hold.taken && hold.method == r.Method && hold.path == r.URL.Path && (hold.match == nil || hold.match(string(body))) {
			hold.taken, held = true, hold
			break
		}
	}
	f.mu.Unlock()
	if held == nil {
		f.respond(w, r)
		return
	}
	answer := httptest.NewRecorder()
	f.respond(answer, r)
	close(held.arrived)
	select {
	case <-held.gate:
	case <-r.Context().Done():
		return
	}
	for key, values := range answer.Header() {
		w.Header()[key] = values
	}
	w.WriteHeader(answer.Code)
	_, _ = w.Write(answer.Body.Bytes())
}

func (f *tsFake) respond(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie("vfox-plus-session"); err != nil || cookie.Value != tsSession {
		http.Error(w, "not paired", http.StatusUnauthorized)
		return
	}
	// The events of the computer, which stay open and tell what the test sends.
	if r.Method == http.MethodGet && r.URL.Path == "/api/events" {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		flusher, _ := w.(http.Flusher)
		flush := func() {
			if flusher != nil {
				flusher.Flush()
			}
		}
		flush()
		for {
			select {
			case event := <-f.events:
				_, _ = io.WriteString(w, "event: "+event[0]+"\ndata: "+event[1]+"\n\n")
				flush()
			case <-r.Context().Done():
				return
			}
		}
	}
	// A held path waits for its test outside the lock, so that the other requests are
	// answered meanwhile.
	f.mu.Lock()
	gate := f.gates[r.URL.Path]
	f.mu.Unlock()
	if gate != nil {
		<-gate
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	readAnew(f.outside, r)
	path := r.URL.Path
	// The language of the application is set through the environment that the phone shows.
	if r.Method == http.MethodPut && strings.HasPrefix(path, "/api/environments/") && strings.HasSuffix(path, "/settings") {
		path = "/api/settings"
	}
	if r.Method == http.MethodGet {
		if f.reads == nil {
			f.reads = map[string]int{}
		}
		f.reads[path]++
	}
	body, _ := io.ReadAll(r.Body)
	switch {
	case r.Method == http.MethodGet && path == "/api/inventory" && f.broken == "read":
		http.Error(w, "vfox did not answer", http.StatusInternalServerError)
	case r.Method == http.MethodGet && path == "/api/inventory":
		tsWriteJSON(w, f.inventory())
	case r.Method == http.MethodGet && path == "/api/environments" && f.environments != nil:
		tsWriteJSON(w, remote.Environments{Environments: f.environments})
	case r.Method == http.MethodGet && path == "/api/tasks":
		tsWriteJSON(w, f.tasks)
	case r.Method == http.MethodDelete && path == "/api/tasks/finished":
		f.record(r, "")
		var kept, forgotten []remote.Task
		for _, task := range f.tasks {
			if task.Status == remote.TaskQueued || task.Status == remote.TaskRunning {
				kept = append(kept, task)
			} else {
				forgotten = append(forgotten, task)
			}
		}
		f.tasks = kept
		// A clearing that takes nothing is numbered 0, and leaves what the one before took to be put back, as on the computer.
		number := 0
		if len(forgotten) > 0 {
			f.cleared = forgotten
			f.clearing++
			number = f.clearing
		}
		tsWriteJSON(w, map[string]any{"cleared": true, "clearing": number})
	case r.Method == http.MethodPost && path == "/api/tasks/finished/restore":
		f.record(r, "")
		if n := r.URL.Query().Get("clearing"); n != "" && n != strconv.Itoa(f.clearing) {
			tsWriteJSON(w, map[string]int{"restored": 0})
			return
		}
		f.tasks = append(f.tasks, f.cleared...)
		tsWriteJSON(w, map[string]int{"restored": len(f.cleared)})
		f.cleared = nil
	case strings.HasPrefix(path, "/api/tasks/"):
		f.task(w, r, strings.TrimPrefix(path, "/api/tasks/"))
	case path == "/api/settings" && r.Method == http.MethodGet:
		tsWriteJSON(w, f.settings)
	case path == "/api/settings" && r.Method == http.MethodPut:
		f.record(r, string(body))
		var patch map[string]json.RawMessage
		_ = json.Unmarshal(body, &patch)
		if raw, ok := patch["vfoxExecutable"]; ok {
			_ = json.Unmarshal(raw, &f.settings.VfoxExecutable)
		}
		if raw, ok := patch["language"]; ok && !f.keeps {
			_ = json.Unmarshal(raw, &f.settings.Language)
		}
		if raw, ok := patch["extraEnvironment"]; ok {
			f.settings.ExtraEnvironment = nil
			_ = json.Unmarshal(raw, &f.settings.ExtraEnvironment)
		}
		tsWriteJSON(w, f.settings)
	case path == "/api/web" && r.Method == http.MethodGet:
		tsWriteJSON(w, f.web)
	case path == "/api/web" && r.Method == http.MethodPut:
		f.record(r, string(body))
		var patch remote.WebPatch
		_ = json.Unmarshal(body, &patch)
		if patch.Port != nil && *patch.Port == f.busyPort {
			// As the computer answers a port that it cannot bind, saving nothing.
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusConflict)
			port, reason := strconv.Itoa(f.busyPort), "listen tcp :"+strconv.Itoa(f.busyPort)+": bind: address already in use"
			answer := map[string]any{"error": reason}
			if f.busyCoded {
				answer = map[string]any{
					"error": "Cannot listen on port " + port + ": " + reason + ". Nothing was changed.",
					"code":  "portUnavailable", "params": map[string]string{"port": port, "reason": reason},
				}
			}
			_ = json.NewEncoder(w).Encode(answer)
			return
		}
		if patch.Remote != nil && !f.keeps {
			f.web.Remote = *patch.Remote
		}
		if patch.Port != nil && !f.keeps {
			f.web.Port = *patch.Port
		}
		if patch.Lightweight != nil && !f.keeps {
			f.web.Lightweight = *patch.Lightweight
		}
		tsWriteJSON(w, f.web)
	case path == "/api/devices" && r.Method == http.MethodGet && f.devicesBroken != "":
		http.Error(w, f.devicesBroken, http.StatusInternalServerError)
	case path == "/api/devices" && r.Method == http.MethodGet && f.devices != nil:
		tsWriteJSON(w, map[string]any{"devices": f.devices})
	case strings.HasPrefix(path, "/api/devices/") && r.Method == http.MethodDelete && f.devices != nil:
		f.record(r, "")
		id := strings.TrimPrefix(path, "/api/devices/")
		revoked := []string{}
		var kept []remote.Device
		for _, device := range f.devices {
			if device.ID == id || slices.Contains(revoked, device.InvitedBy) {
				revoked = append(revoked, device.ID)
			} else {
				kept = append(kept, device)
			}
		}
		if len(revoked) == 0 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "no such device", "code": "noSuchDevice"})
			return
		}
		f.devices = kept
		tsWriteJSON(w, map[string]any{"revoked": revoked})
	case path == "/api/web/pairing" && r.Method == http.MethodPost:
		f.record(r, string(body))
		if f.pairingRefused != "" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadGateway)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": f.pairingRefused})
			return
		}
		var request struct {
			Host string `json:"host"`
		}
		_ = json.Unmarshal(body, &request)
		host := request.Host
		if host == "" {
			host = f.web.PublicAddress
		}
		tsWriteJSON(w, remote.PairingCode{URL: host + "/auth/connect/0123456789abcdef"})
	case path == "/api/storage" && r.Method == http.MethodGet && f.storage != nil:
		tsWriteJSON(w, f.storage)
	case path == "/api/config" && r.Method == http.MethodPut:
		f.record(r, string(body))
		if f.configRefused != "" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": f.configRefused})
			return
		}
		var entry remote.ConfigEntry
		_ = json.Unmarshal(body, &entry)
		if !f.keeps {
			f.setConfig(entry.Key, entry.Value)
		}
		w.WriteHeader(http.StatusNoContent)
	case path == "/api/config" && r.Method == http.MethodDelete:
		key := r.URL.Query().Get("key")
		f.record(r, key)
		f.setConfig(key, "")
		f.broken = f.resetBreaks
		w.WriteHeader(http.StatusNoContent)
	case path == "/api/quit" && r.Method == http.MethodPost:
		f.record(r, "")
		w.WriteHeader(http.StatusAccepted)
	default:
		http.NotFound(w, r)
	}
}

// task answers the calls on one task: its detail, its log, and its cancel and retry.
func (f *tsFake) task(w http.ResponseWriter, r *http.Request, rest string) {
	idText, action, _ := strings.Cut(rest, "/")
	id, err := strconv.Atoi(idText)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	index := -1
	for i := range f.tasks {
		if f.tasks[i].ID == id {
			index = i
		}
	}
	switch {
	case action == "" && r.Method == http.MethodGet && index >= 0:
		tsWriteJSON(w, f.tasks[index])
	case action == "log" && r.Method == http.MethodGet:
		text, ok := f.logs[id]
		if !ok {
			http.Error(w, "no complete log", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, text)
	case (action == "cancel" || action == "retry") && r.Method == http.MethodPost && index >= 0:
		f.record(r, "")
		if action == "cancel" {
			f.tasks[index].Status = remote.TaskCancelled
		} else {
			f.tasks[index].Status = remote.TaskQueued
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		http.NotFound(w, r)
	}
}

// record keeps a change of the computer, as "METHOD path" and its body.
func (f *tsFake) record(r *http.Request, body string) {
	call := r.Method + " " + r.URL.Path
	if body != "" {
		call += " " + body
	}
	f.calls = append(f.calls, call)
}

// setConfig sets a key of the configuration, which the inventory lists.
func (f *tsFake) setConfig(key, value string) {
	for i := range f.config {
		if f.config[i].Key == key {
			f.config[i].Value = value
			return
		}
	}
	f.config = append(f.config, remote.ConfigEntry{Key: key, Value: value})
}

// inventory is the inventory of the computer: vfox, which runs, and the configuration.
func (f *tsFake) inventory() remote.Inventory {
	vfox := remote.VfoxStatus{Availability: remote.AvailabilityReady, Version: "0.9.0"}
	if f.vfox != nil {
		vfox = *f.vfox
	}
	features := []string{
		remote.FeatureInstallCopy, remote.FeatureRestoreClearedTasks, remote.FeatureIgnoreFindings, remote.FeatureMoveStorage,
	}
	if f.older {
		features = nil
	}
	return remote.Inventory{
		Vfox:      vfox,
		Installed: remote.Section[[]remote.InstalledSdk]{Value: []remote.InstalledSdk{}},
		Registry:  remote.Section[[]remote.AvailablePlugin]{Value: []remote.AvailablePlugin{}},
		Config:    f.configSection(),
		Complete:  true,
		Features:  features,
	}
}

// configSection is the section of the configuration of the inventory.
func (f *tsFake) configSection() remote.Section[[]remote.ConfigEntry] {
	section := remote.Section[[]remote.ConfigEntry]{Value: f.config}
	if f.broken == "config" {
		section.Error = "vfox config list failed"
	}
	return section
}

// tsWriteJSON answers v as JSON, with the status 200.
func tsWriteJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(v)
}

// tsSettle draws the frames once the transitions of the window are over.
func tsSettle(tt *ui.Tester) {
	tt.Advance(2 * time.Second)
	tt.Frame()
}

// tsHas reports whether the frame shows a text that is exactly s.
func tsHas(tt *ui.Tester, s string) bool {
	for _, text := range tt.Texts() {
		if text == s {
			return true
		}
	}
	return false
}

// tsWaitText draws the frames until the frame shows the text s, and fails at the deadline.
func tsWaitText(t *testing.T, tt *ui.Tester, s string) {
	t.Helper()
	tsWaitUntil(t, tt, "the text "+strconv.Quote(s), func() bool { return tsHas(tt, s) })
}

// tsWaitUntil draws the frames until ok reports true, and fails at the deadline.
func tsWaitUntil(t *testing.T, tt *ui.Tester, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		// The transitions of the window end with the time that the frames advance by.
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
		if ok() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("waiting for %s; the frame shows %q", what, tt.Texts())
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// tsShot saves the frame as a PNG, in the directory that VFOX_PHONE_SHOTS names. The
// transitions of the window are over in it: a page slides in, and a dialog scales in.
func tsShot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	checkLanguage(t, tt)
	dir := os.Getenv("VFOX_PHONE_SHOTS")
	if dir == "" {
		return
	}
	tsSettle(tt)
	if err := os.MkdirAll(dir, 0o750); err != nil { //nolint:gosec // G703: VFOX_PHONE_SHOTS names the directory; a developer sets it to keep the pictures.
		t.Fatal(err)
	}
	file, err := os.Create(filepath.Join(dir, name+".png")) //nolint:gosec // G304, G703: the directory of the pictures, as above.
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	if err := png.Encode(file, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

// tsTask is a task of the fake computer, with the time of its creation.
func tsTask(id int, operation, sdk, version, status string) remote.Task {
	return remote.Task{
		ID: id, Operation: operation, Sdk: sdk, Version: version, Status: status,
		CommandLine: "vfox " + operation + " " + sdk + "@" + version,
		CreatedAt:   "2026-11-20T10:00:00Z",
	}
}

// tsInventoryReads is how many reads of the inventory the computer has answered.
func (f *tsFake) tsInventoryReads() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reads["/api/inventory"]
}

// tsReadsOf is how many reads of path the computer has answered.
func (f *tsFake) tsReadsOf(path string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reads[path]
}

// tsBreakDevices has the computer fail to read the list of the devices with why, and read it again once why is "".
func (f *tsFake) tsBreakDevices(why string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.devicesBroken = why
}
