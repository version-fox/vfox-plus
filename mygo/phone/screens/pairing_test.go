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

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/camera"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/internal/phonetest"
	"github.com/version-fox/vfox-plus/mygo/phone/pairing"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/phone/store"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// pairTestToken is the one-time token of the fake computer's pairing link.
const pairTestToken = "good-token"

// pairTestSession is the session that the fake computer gives a phone that pairs.
const pairTestSession = "session-of-the-test"

// pairTestInventory is the inventory of the fake computer: vfox 0.6.0, which three shells
// activate, Bash first, with Go in use.
const pairTestInventory = `{"vfox":{"availability":"ready","version":"0.6.0","activations":[` +
	`{"shell":"bash","name":"Bash","kind":"startup","file":"~/.bashrc","command":"eval \"$(vfox activate bash)\""},` +
	`{"shell":"nushell","name":"Nushell","kind":"once","command":"vfox activate nushell"},` +
	`{"shell":"clink","name":"Clink","kind":"script","command":"clink info","url":"https://example.org/clink_vfox.lua"}]},` +
	`"installed":{"loading":false,"value":[{"Name":"go","Versions":["1.22.0"],"Current":"1.22.0","HasCurrent":true},` +
	`{"Name":"node","Versions":["20.1.0"],"Current":"","HasCurrent":false}]},` +
	`"registry":{"loading":false,"value":[]},"config":{"loading":false,"value":[]},"complete":true,` +
	`"features":["installCopy","restoreClearedTasks","ignoreFindings","moveStorage","taskTaken"]}`

// pairDesktop is a computer for the tests: an HTTPS server that answers the requests of
// the phone with the answers the test sets, and records the tasks the phone starts.
type pairDesktop struct {
	server      *httptest.Server
	fingerprint string
	// certificate is the DER encoding of the certificate that the computer presents: what
	// the phone pins once the user has compared its fingerprint.
	certificate []byte

	mu sync.Mutex
	// used says that the pairing link was exchanged; the link is one-time.
	used bool
	// connects counts the requests of pairing links.
	connects int
	// inventory is the body of GET /api/inventory, and inventoryStatus its status when it
	// is not 200.
	inventory       string
	inventoryStatus int
	// doctor is the body of GET /api/doctor.
	doctor string
	// tasks are the requests of POST /api/tasks, in order, and taskList the body of
	// GET /api/tasks. taskPaths are the paths of those requests, which say the environment that
	// each was made for (/api/environments/<id>/tasks), and holdTask, when set, keeps the computer
	// from answering one of them, the first after holdSkip others, until it is closed.
	tasks     []remote.TaskRequest
	taskList  string
	taskPaths []string
	holdTask  chan struct{}
	holdSkip  int
	// doctorReads counts the requests of GET /api/doctor.
	doctorReads int
	// ignores are the requests that ignored findings, or took that back (serveIgnore), and unsavedIgnores says that the computer does them
	// and answers that it could not save the settings (writeUnsaved).
	ignores        []string
	unsavedIgnores bool
	// environments are those of GET /api/environments, none for an older computer, and
	// inventories their bodies of GET /api/environments/<id>/inventory.
	environments []remote.Environment
	inventories  map[string]string
	// holdStart, when set, keeps the computer from answering a start until it is
	// closed; startHeld receives once such a start waits. holdInventories keeps it from
	// answering the inventory of an environment until the channel of that environment is
	// (holdsInventoryOf).
	holdStart       chan struct{}
	startHeld       chan struct{}
	holdInventories map[string]chan struct{}
	// starts are the environments that the phone started, in order, and unreached
	// why the computer cannot connect to the SSH hosts that it cannot reach.
	starts    []string
	unreached map[string]remote.SSHFailure
	// scene is the body of GET /api/scene; a computer with an older vfox+ answers
	// nothing of it, nor of its shells and the SDKs of its system, whose bodies are
	// shells and system, and looks counts the requests to look for them again.
	scene, shells, system string
	looks                 int
	// links are the installs of the tasks addAndLink, in order, refused the answers
	// with 400 to the tasks of a path or of a plugin that they are the key of, and
	// detects the plugins that the phone had look again.
	links   [][]remote.LinkedInstall
	refused map[string]string
	// broken answers them with 500 instead, as a computer does that cannot run them.
	broken  map[string]string
	detects []string
	// greets has the event stream say hello as it opens, as the computer does, and
	// streams counts the event streams that opened.
	greets  bool
	streams int
	// installers is where installing vfox stands, by environment, which a computer
	// with an older vfox+ does not answer; installerAsks are the environments that
	// the phone asked whether vfox can be installed there, installerReads the reads
	// of it, as "environment query", which answer installerStatus when it is not 0,
	// as asks do, and those
	// that ask to look again lookStatus, and installs the installs asked for, as
	// "environment version".
	installers      map[string]remote.Installer
	installerAsks   []string
	installerReads  []string
	installerStatus int
	lookStatus      int
	installs        []string
	// events are the events that a test sends over the event stream.
	events chan [2]string
	// checksAgain has the computer check vfox again, and tell of it, as it answers
	// what a vfox that does not run is checked for: its health, the aliases and what
	// a plugin finds. probes are those requests, and probed runs as each comes, with
	// mu held. refreshed runs as the phone has the computer look for its
	// environments again, with mu held. profile is that of every plugin, none of
	// which has one while it is "".
	checksAgain bool
	probes      []string
	probed      func()
	refreshed   func()
	profile     string
	// desk is the notices of the computer, which it decides from the health report and the SDKs of the system that the phone asks for
	// (see notices_fake_test.go).
	desk *noticeDesk
}

// rescans is how often the phone had the computer look for its shells or the SDKs
// of its system again.
func (fd *pairDesktop) rescans() int {
	fd.mu.Lock()
	defer fd.mu.Unlock()
	return fd.looks
}

// openStreams is how many event streams opened.
func (fd *pairDesktop) openStreams() int {
	fd.mu.Lock()
	defer fd.mu.Unlock()
	return fd.streams
}

// newPairDesktop starts a computer that answers on the loopback address.
func newPairDesktop(t *testing.T) *pairDesktop {
	t.Helper()
	fd := &pairDesktop{inventory: pairTestInventory, doctor: `{"ok":true,"findings":[]}`, taskList: `[]`, events: make(chan [2]string, 16)}
	fd.desk = newNoticeDesk(fd.noticeSources, fd.tellNotices)
	mux := http.NewServeMux()
	mux.HandleFunc("/api/notices", fd.desk.serve)
	mux.HandleFunc("/api/doctor/ignore", fd.serveIgnore)
	mux.HandleFunc("/api/vfox/installer", fd.serveInstaller)
	mux.HandleFunc("/auth/connect/", fd.connect)
	mux.HandleFunc("/api/settings", func(w http.ResponseWriter, r *http.Request) {
		pairWriteJSON(w, `{"vfoxExecutable":"","extraEnvironment":{},"language":"system","updateMirror":""}`)
	})
	mux.HandleFunc("/api/events", func(w http.ResponseWriter, r *http.Request) {
		// A stream that stays open, as the computer keeps it.
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		fd.mu.Lock()
		greets := fd.greets
		fd.mu.Unlock()
		if greets {
			_, _ = fmt.Fprint(w, "event: hello\ndata: {}\n\n")
		}
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		fd.mu.Lock()
		fd.streams++
		fd.mu.Unlock()
		for {
			select {
			case event := <-fd.events:
				_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event[0], event[1])
				if flusher, ok := w.(http.Flusher); ok {
					flusher.Flush()
				}
			case <-r.Context().Done():
				return
			}
		}
	})
	mux.HandleFunc("/api/inventory", fd.serveInventory)
	mux.HandleFunc("/api/doctor", func(w http.ResponseWriter, r *http.Request) {
		fd.mu.Lock()
		body := fd.doctor
		fd.doctorReads++
		fd.probeLocked(r.URL.Path)
		fd.mu.Unlock()
		pairWriteJSON(w, body)
		fd.desk.ask("doctor")
	})
	mux.HandleFunc("/api/tasks", fd.createTask)
	mux.HandleFunc("/api/scene", func(w http.ResponseWriter, r *http.Request) {
		fd.mu.Lock()
		body := fd.scene
		fd.mu.Unlock()
		if body == "" {
			http.NotFound(w, r)
			return
		}
		pairWriteJSON(w, body)
	})
	for path, body := range map[string]*string{"/api/shells": &fd.shells, "/api/system": &fd.system} {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			fd.mu.Lock()
			if r.URL.Query().Get("refresh") == "true" {
				fd.looks++
			}
			answer := *body
			fd.mu.Unlock()
			if answer == "" {
				http.NotFound(w, r)
				return
			}
			pairWriteJSON(w, answer)
			if path == "/api/system" {
				fd.desk.ask("system")
			}
		})
	}
	mux.HandleFunc("/api/sdks/", func(w http.ResponseWriter, r *http.Request) {
		name, found := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, "/api/sdks/"), "/detect")
		if !found {
			http.NotFound(w, r)
			return
		}
		fd.mu.Lock()
		fd.detects = append(fd.detects, name)
		fd.mu.Unlock()
		pairWriteJSON(w, `[]`)
	})
	mux.HandleFunc("/api/environments", fd.serveEnvironments)
	mux.HandleFunc("/api/environments/", fd.serveEnvironment)
	fd.server = newTLSServer(t, fd.withPlugins(mux))
	fd.certificate = fd.server.Certificate().Raw
	fd.fingerprint = pairing.FormatFingerprint(fd.certificate)
	return fd
}

// noticeSources are what the computer says of the sources of its notices now.
func (fd *pairDesktop) noticeSources() noticeSources {
	fd.mu.Lock()
	doctor, system, installed := fd.doctor, fd.system, fd.inventory
	fd.mu.Unlock()
	var sources noticeSources
	var report remote.DoctorReport
	if doctor != "" && json.Unmarshal([]byte(doctor), &report) == nil {
		sources.doctor = &report
	}
	var found remote.System
	if system != "" && json.Unmarshal([]byte(system), &found) == nil {
		sources.system = &found
	}
	var inventory remote.Inventory
	if installed != "" && json.Unmarshal([]byte(installed), &inventory) == nil {
		sources.inventory = &inventory
	}
	return sources
}

// tellNotices tells the phone that the notices changed, as the computer does over its stream of events.
func (fd *pairDesktop) tellNotices() {
	select {
	case fd.events <- [2]string{remote.EventNotices, "{}"}:
	default:
	}
}

// deepLink is the deep link of the pairing page that carries the pairing link of the
// computer, with the one-time token that the computer accepts: pairTestToken.
func (fd *pairDesktop) deepLink() string {
	return "vfoxplus://pair?link=" + url.QueryEscape(fd.server.URL+"/auth/connect/"+pairTestToken)
}

// connect answers a pairing link as the computer does (pair.serveConnect): a POST exchanges the one-time token for a
// session; a GET or a HEAD answers a page that says what the link is, and uses nothing and sets no cookie; any other
// method is refused. Before, a GET paired here too, where the computer pairs by a POST alone (#198), so a phone that
// paired by a GET passed these tests.
func (fd *pairDesktop) connect(w http.ResponseWriter, r *http.Request) {
	fd.mu.Lock()
	defer fd.mu.Unlock()
	fd.connects++
	works := strings.TrimPrefix(r.URL.Path, "/auth/connect/") == pairTestToken && !fd.used
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if !works {
			w.WriteHeader(http.StatusForbidden)
		}
		_, _ = fmt.Fprint(w, "<!doctype html><p>A pairing link of vfox+.</p>")
		return
	case http.MethodPost:
	default:
		w.Header().Set("Allow", "GET, HEAD, POST")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if !works {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = fmt.Fprint(w, `{"error":"the pairing link is invalid, already used or expired"}`)
		return
	}
	fd.used = true
	http.SetCookie(w, &http.Cookie{
		Name: "vfox-plus-session", Value: pairTestSession, Path: "/",
		Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode,
	})
	w.WriteHeader(http.StatusNoContent)
}

// serveInventory answers the inventory, or the status the test set for it.
func (fd *pairDesktop) serveInventory(w http.ResponseWriter, r *http.Request) {
	fd.mu.Lock()
	body, status := fd.inventory, fd.inventoryStatus
	fd.mu.Unlock()
	if status != 0 {
		http.Error(w, "vfox did not answer", status)
		return
	}
	pairWriteJSON(w, body)
	fd.desk.ask("inventory")
}

// serveIgnore ignores a finding of the health report, or takes back what a rule ignores, as the computer does.
func (fd *pairDesktop) serveIgnore(w http.ResponseWriter, r *http.Request) {
	var asked struct{ ID, Sdk, Version string }
	_ = json.NewDecoder(r.Body).Decode(&asked)
	rule := r.URL.Query().Get("rule")
	if r.Method == http.MethodPost {
		rule = vfox.IgnoreRule{ID: asked.ID, Sdk: asked.Sdk, Version: asked.Version}.String()
	}
	fd.mu.Lock()
	var report remote.DoctorReport
	_ = json.Unmarshal([]byte(fd.doctor), &report)
	for i := range report.Findings {
		f := &report.Findings[i]
		switch {
		case r.Method == http.MethodPost && f.ID == asked.ID && f.Sdk == asked.Sdk && f.Version == asked.Version:
			f.Ignored, f.Rule = true, rule
		case r.Method == http.MethodDelete && f.Rule == rule:
			f.Ignored, f.Rule = false, ""
		}
	}
	body, _ := json.Marshal(report)
	fd.doctor = string(body)
	fd.ignores = append(fd.ignores, r.Method+" "+rule)
	unsaved := fd.unsavedIgnores
	fd.mu.Unlock()
	if unsaved {
		writeUnsaved(w)
	} else if r.Method == http.MethodPost {
		pairWriteJSONValue(w, map[string]string{"rule": rule})
	} else {
		w.WriteHeader(http.StatusNoContent)
	}
	fd.desk.ask("doctor")
}

// ignored are the requests that ignored findings, or took that back, in order.
func (fd *pairDesktop) ignored() []string {
	fd.mu.Lock()
	defer fd.mu.Unlock()
	return slices.Clone(fd.ignores)
}

// createTask records the task the phone starts, and answers it as queued; a read
// lists the tasks.
func (fd *pairDesktop) createTask(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		fd.mu.Lock()
		body := fd.taskList
		fd.mu.Unlock()
		pairWriteJSON(w, body)
		return
	}
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		remote.TaskRequest
		Links []remote.LinkedInstall `json:"links"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	request := body.TaskRequest
	fd.mu.Lock()
	fd.tasks = append(fd.tasks, request)
	fd.taskPaths = append(fd.taskPaths, r.URL.Path)
	if request.Operation == "addAndLink" {
		fd.links = append(fd.links, body.Links)
	}
	reason, refused := fd.refused[cmp.Or(request.Path, request.Source)]
	failure, fails := fd.broken[cmp.Or(request.Path, request.Source)]
	var hold chan struct{}
	if fd.holdSkip > 0 {
		fd.holdSkip--
	} else {
		hold, fd.holdTask = fd.holdTask, nil
	}
	fd.mu.Unlock()
	if hold != nil {
		select {
		case <-hold:
		case <-r.Context().Done():
			return
		}
	}
	if refused {
		http.Error(w, reason, http.StatusBadRequest)
		return
	}
	if fails {
		http.Error(w, failure, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_, _ = fmt.Fprint(w, `{"id":1,"operation":"doctorAdopt","status":"queued","commandLine":"","createdAt":"","log":[],"droppedLines":0}`)
}

// linked returns the installs of the tasks addAndLink, in order.
func (fd *pairDesktop) linked() [][]remote.LinkedInstall {
	fd.mu.Lock()
	defer fd.mu.Unlock()
	return slices.Clone(fd.links)
}

// detected returns the plugins that the phone had look again, in order.
func (fd *pairDesktop) detected() []string {
	fd.mu.Lock()
	defer fd.mu.Unlock()
	return slices.Clone(fd.detects)
}

// tasksMadeFor returns the paths of the requests of tasks that the phone made, in order: the path of
// the computer is /api/tasks, and that of an environment /api/environments/<id>/tasks.
func (fd *pairDesktop) tasksMadeFor() []string {
	fd.mu.Lock()
	defer fd.mu.Unlock()
	return slices.Clone(fd.taskPaths)
}

// holdsTheFirstTask keeps the computer from answering the first request of a task until the function
// that it returns is called, as a computer does that is slow or far away.
func (fd *pairDesktop) holdsTheFirstTask() (release func()) { return fd.holdsTheTaskAfter(0) }

// holdsTheTaskAfter is holdsTheFirstTask for the request that comes after skip others.
func (fd *pairDesktop) holdsTheTaskAfter(skip int) (release func()) {
	hold := make(chan struct{})
	fd.mu.Lock()
	fd.holdTask, fd.holdSkip = hold, skip
	fd.mu.Unlock()
	var once sync.Once
	return func() { once.Do(func() { close(hold) }) }
}

// tasksStarted returns the tasks the phone started, in order.
func (fd *pairDesktop) tasksStarted() []remote.TaskRequest {
	fd.mu.Lock()
	defer fd.mu.Unlock()
	return append([]remote.TaskRequest(nil), fd.tasks...)
}

// pairWriteJSON answers body as JSON.
func pairWriteJSON(w http.ResponseWriter, body string) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = fmt.Fprint(w, body)
}

// pairSavedRoot returns the window of a phone that has saved the computer at base, with
// the fingerprint given. The phone is paired when session is set, and otherwise the
// saved computer needs pairing. The configuration directory is the test's own.
func pairSavedRoot(t *testing.T, base string, certificate []byte, session bool) *Root {
	t.Helper()
	i18n.SetLanguage(i18n.English)
	t.Cleanup(func() { i18n.SetLanguage(i18n.English) })
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	config := filepath.Join(dir, configDirName)
	if err := os.MkdirAll(config, 0o700); err != nil {
		t.Fatal(err)
	}
	record, err := json.Marshal(store.Record{
		Name:        "127.0.0.1",
		Base:        base,
		Fingerprint: pairing.FormatFingerprint(certificate),
		Certificate: store.EncodeCertificate(certificate),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(config, serverFile), record, 0o600); err != nil {
		t.Fatal(err)
	}
	if session {
		saved := fmt.Sprintf(`{"session":%q}`, pairTestSession)
		if err := os.WriteFile(filepath.Join(config, sessionFile), []byte(saved), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	root, err := newQuietRoot()
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// pairStartService runs the connection of the phone, as the app does, until the test ends.
func pairStartService(t *testing.T, root *Root) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go root.Service().Run(ctx)
}

// pairWaitFor draws the frames until the frame shows text, and until it has stopped changing (pairQuiet). It fails when
// the text does not come within a few seconds: the reads and the calls run in the background.
func pairWaitFor(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !hasText(tt, text) {
		if time.Now().After(deadline) {
			t.Fatalf("the frame does not show %q; it shows %q", text, tt.Texts())
		}
		time.Sleep(5 * time.Millisecond)
		tt.Frame()
	}
	pairQuiet(tt)
}

// pairWaitUntil draws the frames until ok reports true, and fails at the deadline. The frame has stopped changing when
// it returns (pairQuiet).
func pairWaitUntil(t *testing.T, tt *ui.Tester, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("%s did not happen; the frame shows %q", what, tt.Texts())
		}
		time.Sleep(5 * time.Millisecond)
		tt.Frame()
	}
	pairQuiet(tt)
}

// pairQuiet draws frames, a few milliseconds of the clock apart, until the texts of the frame have been the same in three
// of them in a row. The parts of a page load one after the other, from a computer that answers as the machine lets it, and
// a press and a release that find different pages make no click: the tests of CI that tapped as soon as the first part showed
// lost a tap now and then, in the unit tests of the run for e6611d7 and of the run for f8194b9.
func pairQuiet(tt *ui.Tester) {
	last, same := strings.Join(tt.Texts(), "\n"), 0
	for range 200 {
		time.Sleep(10 * time.Millisecond)
		tt.Frame()
		if now := strings.Join(tt.Texts(), "\n"); now != last {
			last, same = now, 0
		} else if same++; same == 3 {
			return
		}
	}
}

// pairSavePicture writes the frame to the directory named by the VFOXPLUS_SHOTS variable,
// for the people who read the screens; without the variable nothing is written.
func pairSavePicture(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	checkLanguage(t, tt)
	dir := os.Getenv("VFOXPLUS_SHOTS")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o750); err != nil { //nolint:gosec // G703: VFOXPLUS_SHOTS names the directory; a developer sets it to keep the pictures.
		t.Fatal(err)
	}
	// The transitions of the dialogs and of the labels end after a moment: the picture
	// is of the settled screen.
	tt.Advance(2 * time.Second)
	tt.Frame()
	file, err := os.Create(filepath.Join(dir, name+".png")) //nolint:gosec // G304, G703: the directory of the pictures, as above.
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	if err := png.Encode(file, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

// pairCaptureStdout redirects the standard output to a buffer until the test ends, and
// returns a function that says what has been written so far.
func pairCaptureStdout(t *testing.T) func() string {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	var (
		mu  sync.Mutex
		out strings.Builder
	)
	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 4096)
		for {
			n, err := reader.Read(buf)
			mu.Lock()
			out.Write(buf[:n])
			mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	saved := os.Stdout
	os.Stdout = writer
	t.Cleanup(func() {
		os.Stdout = saved
		_ = writer.Close()
		<-done
		_ = reader.Close()
	})
	return func() string {
		mu.Lock()
		defer mu.Unlock()
		return out.String()
	}
}

// TestTheDeepLinkOpensTheFingerprintDialog checks that a deep link fills the field,
// probes the computer and asks for the fingerprint, and does not pair by itself.
func TestTheDeepLinkOpensTheFingerprintDialog(t *testing.T) {
	fd := newPairDesktop(t)
	root := newRoot(t)
	tt := newTester(t, root, 480, 900)
	root.OpenURL(fd.deepLink())
	pairWaitFor(t, tt, "Trust and pair")
	if !hasText(tt, "Trust this computer?") {
		t.Errorf("the dialog has no title; the frame shows %q", tt.Texts())
	}
	if !hasText(tt, fd.fingerprint) {
		t.Errorf("the dialog does not show the fingerprint %s; it shows %q", fd.fingerprint, tt.Texts())
	}
	if want := fd.server.URL + "/auth/connect/" + pairTestToken; root.linkText.Peek() != want {
		t.Errorf("the field holds %q, want the pairing link %q", root.linkText.Peek(), want)
	}
	pairSavePicture(t, tt, "pair-confirm")
	if session := root.Service().Status().Session; session != app.Unpaired {
		t.Errorf("the deep link paired the phone: session %v", session)
	}
	fd.mu.Lock()
	connects := fd.connects
	fd.mu.Unlock()
	if connects != 0 {
		t.Errorf("the deep link exchanged the token %d times before the user confirmed", connects)
	}
}

// TestTrustAndPairPairsThePhoneAndPrintsTheLine checks the confirmation: the phone pairs
// once the user taps Trust and pair, goes to the overview, and the standard output has
// the line of the pairing.
func TestTrustAndPairPairsThePhoneAndPrintsTheLine(t *testing.T) {
	fd := newPairDesktop(t)
	root := newRoot(t)
	tt := newTester(t, root, 480, 900)
	out := pairCaptureStdout(t)
	root.OpenURL(fd.deepLink())
	pairWaitFor(t, tt, "Trust and pair")
	if err := tt.Click("Trust and pair"); err != nil {
		t.Fatalf("Click(Trust and pair): %v", err)
	}
	pairWaitUntil(t, tt, "the pairing", func() bool { return root.Service().Status().Session == app.Paired })
	pairWaitUntil(t, tt, "the line of the pairing", func() bool {
		return strings.Contains(out(), "vfoxplus: paired")
	})
	want := "vfoxplus: paired host=127.0.0.1 fingerprint=" + fd.fingerprint + "\n"
	if got := out(); !strings.Contains(got, want) {
		t.Errorf("the standard output is %q, want the line %q", got, want)
	}
	tt.Frame()
	if root.App().Screen() != app.ScreenTabs {
		t.Errorf("after pairing the window shows the pairing page, not the tabs")
	}
	if hasText(tt, "Trust and pair") {
		t.Errorf("the dialog is still open after pairing")
	}
	pairSavePicture(t, tt, "pair-home-after")
}

// pairFieldOf reads the field of the pairing link of the frame, and whether the button that connects can
// be pressed.
func pairFieldOf(t *testing.T, root *Root, tt *ui.Tester) (text string, connects bool) {
	t.Helper()
	found := false
	for _, n := range nodes(root, tt) {
		switch {
		case n.Role == kit.RoleTextField && n.Name == i18n.Text("phonePairLinkLabel"):
			text, found = (textField{t: t, tt: tt, node: n}).Value(), true
		case n.Role == kit.RoleButton && n.Name == i18n.Text("phoneConnect"):
			connects = n.Enabled
		}
	}
	if !found {
		t.Fatalf("the frame has no field of the pairing link; it shows %q", shownTexts(root, tt))
	}
	return text, connects
}

// TestTheFieldOfTheLinkIsEmptyOnceItsLinkWasUsed checks that a link, which works once, does not stay in the
// field after it paired the phone: Settings, Pair a new link, opens the form with nothing in the field, and
// Connect waits for a link, as it did before the first pairing.
func TestTheFieldOfTheLinkIsEmptyOnceItsLinkWasUsed(t *testing.T) {
	fd := newPairDesktop(t)
	root := newRoot(t)
	tt := newTester(t, root, 480, 900)
	root.OpenURL(fd.deepLink())
	pairWaitFor(t, tt, "Trust and pair")
	if text, _ := pairFieldOf(t, root, tt); text != fd.server.URL+"/auth/connect/"+pairTestToken {
		t.Fatalf("the field holds %q before the pairing, want its link", text)
	}
	if err := tt.Click("Trust and pair"); err != nil {
		t.Fatalf("Click(Trust and pair): %v", err)
	}
	pairWaitUntil(t, tt, "the pairing", func() bool { return root.Service().Status().Session == app.Paired })
	settle(tt)
	if root.linkText.Peek() != "" {
		t.Errorf("the field holds %q after its link paired the phone", root.linkText.Peek())
	}
	if !root.App().Push(app.Page{Kind: app.PagePair}) {
		t.Fatal("Push refused the pairing page")
	}
	settle(tt)
	if text, connects := pairFieldOf(t, root, tt); text != "" || connects {
		t.Errorf("the form of a new link has %q in the field, and Connect can be pressed: %t; want an empty field and a button that waits", text, connects)
	}
}

// TestDisconnectingEmptiesTheFieldOfTheLink checks that the link of the field, of the computer that the phone
// forgets, is not there when the phone shows the pairing page again.
func TestDisconnectingEmptiesTheFieldOfTheLink(t *testing.T) {
	fd := newPairDesktop(t)
	root := pairSavedRoot(t, fd.server.URL, fd.certificate, true)
	pairStartService(t, root)
	window := newTester(t, root, 480, 900)
	pairWaitUntil(t, window, "the connection", func() bool { return root.Service().Status().Session == app.Paired })
	root.linkText.Set(fd.server.URL + "/auth/connect/" + pairTestToken)
	tt := newPartTester(t, root, root.phoneGroup)
	if err := tt.Click("Disconnect"); err != nil {
		t.Fatalf("Click(Disconnect): %v", err)
	}
	pairWaitFor(t, tt, i18n.TextIn(i18n.English, "phoneOutTitle"))
	if root.linkText.Peek() == "" {
		t.Error("the field was emptied before the confirmation")
	}
	if err := tt.Click("Disconnect"); err != nil {
		t.Fatalf("Click(Disconnect) to confirm: %v", err)
	}
	pairWaitUntil(t, tt, "the disconnection", func() bool { return root.Service().Status().Session == app.Unpaired })
	pairWaitUntil(t, window, "the pairing page", func() bool { return root.App().Screen() == app.ScreenPairing })
	if text, connects := pairFieldOf(t, root, tt); text != "" || connects {
		t.Errorf("the pairing page has %q in the field, and Connect can be pressed: %t; want an empty field and a button that waits", text, connects)
	}
}

// pairDialogWith opens the dialog that asks to trust the computer of fd, which the deep link of a page or a
// message may start with any computer, in the window of a phone that has saved the computer at base with
// the certificate given, and none that is paired: base is "" for a phone that has none.
func pairDialogWith(t *testing.T, fd *pairDesktop, base string, certificate []byte) *ui.Tester {
	t.Helper()
	var root *Root
	if base == "" {
		root = newRoot(t)
	} else {
		root = pairSavedRoot(t, base, certificate, false)
	}
	tt := newTester(t, root, 480, 900)
	root.OpenURL(fd.deepLink())
	pairWaitFor(t, tt, "Trust and pair")
	return tt
}

// TestTheDialogShowsTheAddressThatItConnectsTo checks that the dialog says to which address the phone is about
// to connect, besides the fingerprint of what it found there, and that a phone with no computer has nothing
// to warn of: a link from a page may name any computer, and the fingerprint alone does not tell which.
func TestTheDialogShowsTheAddressThatItConnectsTo(t *testing.T) {
	fd := newPairDesktop(t)
	tt := pairDialogWith(t, fd, "", nil)
	for _, want := range []string{
		"Trust this computer?", "Address", strings.TrimPrefix(fd.server.URL, "https://"), "Fingerprint", fd.fingerprint,
		i18n.TextIn(i18n.English, "phonePairConfirmBody"),
	} {
		if !hasText(tt, want) {
			t.Errorf("the dialog has no %q; the frame shows %q", want, tt.Texts())
		}
	}
	for _, text := range tt.Texts() {
		if strings.HasPrefix(text, "This is not the computer") || text == i18n.TextIn(i18n.English, "phonePairCertDiffers") {
			t.Errorf("a phone with no computer is warned: %q", text)
		}
	}
	pairSavePicture(t, tt, "pair-confirm-address")
}

// TestTheDialogSaysThatTheLinkIsOfAnotherComputer checks a link that names another computer than the one that
// the phone is paired with: it says so, with the address of that one, and does not say that the certificate
// is not the one paired before, which another computer cannot have.
func TestTheDialogSaysThatTheLinkIsOfAnotherComputer(t *testing.T) {
	fd := newPairDesktop(t)
	// The computer saved is at another address, and has another certificate than the one that answers.
	tt := pairDialogWith(t, fd, "https://192.168.1.10:8369", phonetest.Another(t))
	address := strings.TrimPrefix(fd.server.URL, "https://")
	other := i18n.Text("phonePairOtherComputer", "address", "192.168.1.10:8369")
	if !hasText(tt, other) {
		t.Errorf("the dialog does not say that this is another computer; the frame shows %q", tt.Texts())
	}
	if !hasText(tt, address) || !hasText(tt, fd.fingerprint) {
		t.Errorf("the dialog does not show the address %s and the fingerprint %s; the frame shows %q", address, fd.fingerprint, tt.Texts())
	}
	if hasText(tt, i18n.TextIn(i18n.English, "phonePairCertDiffers")) {
		t.Error("the dialog says that the certificate is not the one paired before, of another computer")
	}
	pairSavePicture(t, tt, "pair-confirm-other-computer")
}

// TestTheDialogWarnsOfAChangedCertificateOnlyOfTheSameComputer checks the computer that the phone was paired
// with, whose certificate is not the one saved: that is what the dialog says, and not that the computer is
// another one.
func TestTheDialogWarnsOfAChangedCertificateOnlyOfTheSameComputer(t *testing.T) {
	fd := newPairDesktop(t)
	tt := pairDialogWith(t, fd, fd.server.URL, phonetest.Another(t))
	if !hasText(tt, i18n.TextIn(i18n.English, "phonePairCertDiffers")) {
		t.Errorf("the dialog does not warn of the certificate; the frame shows %q", tt.Texts())
	}
	for _, text := range tt.Texts() {
		if strings.HasPrefix(text, "This is not the computer") {
			t.Errorf("the dialog says that the computer that was paired is another one: %q", text)
		}
	}
	pairSavePicture(t, tt, "pair-confirm-certificate")
}

// TestTheDialogWarnsOfNothingForTheComputerThatWasPaired checks the way of a phone that pairs again: the
// computer is the same, with the same certificate, also on another port, which a change of the port of the
// computer makes it pair again on; nothing is said but what the dialog says always.
func TestTheDialogWarnsOfNothingForTheComputerThatWasPaired(t *testing.T) {
	fd := newPairDesktop(t)
	for name, base := range map[string]string{"the same address": fd.server.URL, "another port": "https://127.0.0.1:1"} {
		t.Run(name, func(t *testing.T) {
			tt := pairDialogWith(t, fd, base, fd.certificate)
			for _, text := range tt.Texts() {
				if strings.HasPrefix(text, "This is not the computer") || text == i18n.TextIn(i18n.English, "phonePairCertDiffers") {
					t.Errorf("the computer that was paired is warned of: %q", text)
				}
			}
		})
	}
}

// TestWhatTheDialogWarnsOf checks the choice between the warnings, which are the red lines of the dialog.
func TestWhatTheDialogWarnsOf(t *testing.T) {
	i18n.SetLanguage(i18n.English)
	link := func(address string) app.Candidate {
		parsed, err := pairing.ParseLink(address + "/auth/connect/abc")
		if err != nil {
			t.Fatal(err)
		}
		return app.Candidate{Link: parsed, Fingerprint: "AA"}
	}
	pinned := func(base string) store.Record {
		return store.Record{Base: base, Fingerprint: "AA", Certificate: "cert"}
	}
	differs := i18n.TextIn(i18n.English, "phonePairCertDiffers")
	other := func(address string) string { return i18n.Text("phonePairOtherComputer", "address", address) }
	changed := pinned("https://192.168.1.10:8369")
	changed.Fingerprint = "BB"
	trusted := changed
	trusted.Certificate = ""
	for name, tc := range map[string]struct {
		saved     store.Record
		candidate app.Candidate
		want      string
	}{
		"no computer saved":                                          {store.Record{}, link("https://192.168.1.10:8369"), ""},
		"the same computer":                                          {pinned("https://192.168.1.10:8369"), link("https://192.168.1.10:8369"), ""},
		"the same computer on another port":                          {pinned("https://192.168.1.10:8369"), link("https://192.168.1.10:9000"), ""},
		"the same computer, named in other case":                     {pinned("https://Desk.Example.com:8369"), link("https://desk.example.COM:8369"), ""},
		"the same computer, its certificate changed":                 {changed, link("https://192.168.1.10:8369"), differs},
		"the same computer on another port, its certificate changed": {changed, link("https://192.168.1.10:9000"), differs},
		"the same computer, which the roots vouch for":               {trusted, link("https://192.168.1.10:8369"), ""},
		"another address":                                            {pinned("https://192.168.1.10:8369"), link("https://192.168.1.11:8369"), other("192.168.1.10:8369")},
		"another name":                                               {pinned("https://desk.example.com"), link("https://laptop.example.com"), other("desk.example.com")},
		"another computer, whose certificate changed":                {changed, link("https://192.168.1.11:8369"), other("192.168.1.10:8369")},
		"another computer of an address in brackets":                 {pinned("https://192.168.1.10:8369"), link("https://[2001:db8::1]:8369"), other("192.168.1.10:8369")},
		"a saved address that names no host":                         {store.Record{Base: "https://", Certificate: "cert"}, link("https://192.168.1.10:8369"), other("https://")},
	} {
		if got := pairWarning(tc.saved, tc.candidate); got != tc.want {
			t.Errorf("%s: the warning is %q, want %q", name, got, tc.want)
		}
	}
}

// TestTheDialogIsInChinese checks the words of the dialog that are new: the names of what it shows, and the
// warning that the computer is another one.
func TestTheDialogIsInChinese(t *testing.T) {
	fd := newPairDesktop(t)
	root := pairSavedRoot(t, "https://192.168.1.10:8369", phonetest.Another(t), false)
	i18n.SetLanguage(i18n.Chinese)
	tt := newTester(t, root, 480, 900)
	root.OpenURL(fd.deepLink())
	pairWaitFor(t, tt, "信任并配对")
	for _, want := range []string{
		"信任这台电脑吗？", "地址", strings.TrimPrefix(fd.server.URL, "https://"), "指纹", fd.fingerprint,
		"这不是这台手机已配对的电脑（192.168.1.10:8369）。配对会替换原来的那台。",
	} {
		if !hasText(tt, want) {
			t.Errorf("the dialog has no %q; the frame shows %q", want, tt.Texts())
		}
	}
}

// TestAFailedProbeSaysWhyInTheDialog checks that a computer that does not answer is
// said so in the dialog, which offers no way to trust it.
func TestAFailedProbeSaysWhyInTheDialog(t *testing.T) {
	fd := newPairDesktop(t)
	closed := fd.server.URL
	fd.server.Close()
	root := newRoot(t)
	tt := newTester(t, root, 480, 900)
	root.OpenURL("vfoxplus://pair?link=" + url.QueryEscape(closed+"/auth/connect/"+pairTestToken))
	pairWaitFor(t, tt, noticeText(app.KindUnreachable))
	if hasText(tt, "Trust and pair") {
		t.Error("a computer that did not answer can be trusted")
	}
	// Under the words of the app is the reason, which names the address that did not answer and
	// never the token of the link: a person who is told that the computer did not answer needs to
	// know whether it refused, timed out or has no route.
	var detail string
	for _, text := range tt.Texts() {
		if strings.Contains(text, strings.TrimPrefix(closed, "https://")) {
			detail = text
		}
	}
	if detail == "" {
		t.Errorf("the dialog does not say why the computer did not answer; it shows %q", tt.Texts())
	}
	if strings.Contains(detail, pairTestToken) {
		t.Errorf("the reason holds the token of the pairing link: %q", detail)
	}
	pairSavePicture(t, tt, "pair-error")
}

// TestAFailureSaysItsReasonOnlyWhereTheWordsDoNot checks which failures show the text of their error
// under their message: the ones that the words of the app do not explain, cut to what a dialog holds.
func TestAFailureSaysItsReasonOnlyWhereTheWordsDoNot(t *testing.T) {
	timeout := fmt.Errorf("remote: the request failed: %w", context.DeadlineExceeded)
	for kind, want := range map[app.Kind]string{
		app.KindUnreachable:        timeout.Error(),
		app.KindCertificateChanged: timeout.Error(),
		app.KindOther:              timeout.Error(),
		app.KindPairingRefused:     "",
		app.KindNotLink:            "",
		app.KindUnpaired:           "",
		app.KindCanceled:           "",
		app.KindNone:               "",
	} {
		if got := pairFailureDetail(kind, timeout); got != want {
			t.Errorf("the reason of kind %v = %q, want %q", kind, got, want)
		}
	}
	if got := pairFailureDetail(app.KindUnreachable, nil); got != "" {
		t.Errorf("the reason of no error = %q", got)
	}
	long := errors.New(strings.Repeat("x", 2*pairDetailRunes))
	if got := []rune(pairFailureDetail(app.KindOther, long)); len(got) != pairDetailRunes+1 || got[len(got)-1] != '…' {
		t.Errorf("a long reason has %d runes and ends with %q, want %d and an ellipsis", len(got), got[len(got)-1], pairDetailRunes+1)
	}
}

// TestOpeningTheDialogAgainProbesAComputerThatDidNotAnswer checks the way of a person whose phone was
// not on the network yet: the dialog says that the computer did not answer, the computer comes up, the
// person closes the dialog and opens it again with the same link, and the dialog finds the computer. A
// probe that failed is not shown again as it was.
func TestOpeningTheDialogAgainProbesAComputerThatDidNotAnswer(t *testing.T) {
	fd := newPairDesktop(t)
	address := fd.server.Listener.Addr().String()
	handler := fd.server.Config.Handler
	fd.server.Close() // The computer is down.
	root := newRoot(t)
	tt := newTester(t, root, 480, 900)
	deepLink := "vfoxplus://pair?link=" + url.QueryEscape("https://"+address+"/auth/connect/"+pairTestToken)
	root.OpenURL(deepLink)
	pairWaitFor(t, tt, noticeText(app.KindUnreachable))

	up := httptest.NewUnstartedServer(handler)
	_ = up.Listener.Close()
	var err error
	if up.Listener, err = net.Listen("tcp", address); err != nil {
		t.Skipf("the address of the computer was taken before it came up: %v", err)
	}
	up.Config.ErrorLog = log.New(io.Discard, "", 0)
	up.StartTLS()
	t.Cleanup(up.Close)
	if err := tt.Click("Close"); err != nil {
		t.Fatalf("Click(Close): %v", err)
	}
	settle(tt)
	if hasText(tt, noticeText(app.KindUnreachable)) {
		t.Fatal("the dialog is still open after Close")
	}
	root.OpenURL(deepLink)
	pairWaitFor(t, tt, "Trust and pair")
	if hasText(tt, noticeText(app.KindUnreachable)) {
		t.Error("the dialog shows the failure of the probe of before")
	}
}

// TestAPairingLinkThatIsNotOneSaysSoInTheField checks the validation of the field.
func TestAPairingLinkThatIsNotOneSaysSoInTheField(t *testing.T) {
	root := newRoot(t)
	tt := newTester(t, root, 480, 900)
	root.linkText.Set("not a link")
	tt.Frame()
	if !hasText(tt, noticeText(app.KindNotLink)) {
		t.Errorf("the field does not say that the text is not a link; the frame shows %q", tt.Texts())
	}
	if hasText(tt, "Trust and pair") {
		t.Error("a text that is not a link opened the dialog")
	}
	pairSavePicture(t, tt, "pair-link-invalid")
}

// TestPasteFillsTheFieldFromTheClipboard checks the paste entry, with a clipboard that
// holds a link and with one that holds no text.
func TestPasteFillsTheFieldFromTheClipboard(t *testing.T) {
	root := newRoot(t)
	tt := newTester(t, root, 480, 900)
	link := "https://192.168.1.10:8369/auth/connect/abc123"
	tt.SetClipboard(link)
	tt.Frame()
	if err := tt.Click("Paste"); err != nil {
		t.Fatalf("Click(Paste): %v", err)
	}
	tt.Frame()
	if root.linkText.Peek() != link {
		t.Errorf("the field holds %q after the paste, want %q", root.linkText.Peek(), link)
	}
	tt.SetClipboard("")
	if err := tt.Click("Paste"); err != nil {
		t.Fatalf("Click(Paste) with an empty clipboard: %v", err)
	}
	pairWaitFor(t, tt, i18n.TextIn(i18n.English, "phonePairClipboardEmpty"))
}

// A clipboard that holds more than a pairing link can be is not pasted: the field is not filled with a document, and says that the text
// is not a pairing link, as of a shorter text that is none, and not in the words of the camera, which speak of a code, since nothing was
// scanned. A link that fills the limit is pasted.
func TestPasteTakesNoTextOfMoreThanTwoKilobytes(t *testing.T) {
	root := newRoot(t)
	tt := newTester(t, root, 480, 900)
	notLink := i18n.TextIn(i18n.English, "phoneErrNotLink")
	tt.SetClipboard("https://192.168.1.10:8369/auth/connect/abc123\n" + strings.Repeat("a document ", 400))
	tt.Frame()
	if err := tt.Click("Paste"); err != nil {
		t.Fatalf("Click(Paste): %v", err)
	}
	pairWaitFor(t, tt, notLink)
	if got := root.linkText.Peek(); got != "" {
		t.Errorf("the field holds %d bytes of the clipboard, want none of a text over 2 KB", len(got))
	}

	// The limit counts bytes, which are not what a person counts in a language whose letters take three of them: 700 of them are
	// over it as 2 100 bytes, and 600 are under it as 1 800.
	tt.SetClipboard(strings.Repeat("链", 700))
	if err := tt.Click("Paste"); err != nil {
		t.Fatalf("Click(Paste) of 2 100 bytes: %v", err)
	}
	if got := root.linkText.Peek(); got != "" {
		t.Errorf("the field holds %d bytes of a clipboard of 2 100 bytes, want none", len(got))
	}
	tt.SetClipboard(strings.Repeat("链", 600))
	if err := tt.Click("Paste"); err != nil {
		t.Fatalf("Click(Paste) of 1 800 bytes: %v", err)
	}
	tt.Frame()
	if got := root.linkText.Peek(); len(got) != 1800 {
		t.Errorf("the field holds %d bytes of a clipboard of 1 800 bytes, want all of them", len(got))
	}
}

// The note of a read that gave no link is of the text that the field held then: it goes as the field changes, typed, pasted with
// the pair again or the last computer, or filled by a deep link.
func TestTheNoteOfAnEarlierReadGoesAsTheLinkChanges(t *testing.T) {
	fd := newPairDesktop(t)
	root := pairSavedRoot(t, fd.server.URL, fd.certificate, false)
	tt := newTester(t, root, 480, 900)
	empty := i18n.TextIn(i18n.English, "phonePairClipboardEmpty")
	link := fd.server.URL + "/auth/connect/" + pairTestToken
	failToPaste := func(button string) {
		t.Helper()
		root.linkText.Set("")
		tt.Frame()
		tt.SetClipboard("")
		if err := tt.Click(button); err != nil {
			t.Fatalf("Click(%s): %v", button, err)
		}
		pairWaitFor(t, tt, empty)
	}
	gone := func(how string) {
		t.Helper()
		tt.Frame()
		if hasText(tt, empty) {
			t.Errorf("the note of the clipboard stays once the link is %s; the frame shows %q", how, tt.Texts())
		}
	}

	failToPaste("Paste")
	if err := tt.Click("Pairing link"); err != nil {
		t.Fatalf("Click(Pairing link): %v", err)
	}
	tt.Type(link)
	gone("typed")

	failToPaste("Pair again")
	tt.SetClipboard(link)
	if err := tt.Click("Pair again"); err != nil {
		t.Fatalf("Click(Pair again): %v", err)
	}
	gone("pasted with Pair again")
	// Pair again asks to confirm the link at once, as the card of the last computer does.
	pairWaitFor(t, tt, "Trust and pair")
	envClick(t, tt, "Cancel")
	settle(tt)

	// The first Connect of the page is that of the last computer, which is above the field.
	failToPaste("Connect")
	root.OpenURL(fd.deepLink())
	gone("filled by a deep link")
}

// The key of the keyboard that submits the field of the link connects with it, as the button does.
func TestTheLinkFieldConnectsAsItIsSubmitted(t *testing.T) {
	fd := newPairDesktop(t)
	root := newRoot(t)
	tt := newTester(t, root, 480, 900)
	if err := tt.Click("Pairing link"); err != nil {
		t.Fatalf("Click(Pairing link): %v", err)
	}
	tt.Type(fd.server.URL + "/auth/connect/" + pairTestToken)
	tt.Key(0, ui.KeyEnter)
	pairWaitFor(t, tt, "Trust and pair")
	if root.Service().Status().Session != app.Unpaired {
		t.Errorf("submitting the field paired the phone before the confirmation: %v", root.Service().Status().Session)
	}
}

// TestThePhotoEntryDegradesWithoutACamera checks the photo entry where no camera can be
// used, as on a desktop, where the window has no camera and the permission is not asked.
func TestThePhotoEntryDegradesWithoutACamera(t *testing.T) {
	root := newRoot(t)
	tt := newTester(t, root, 480, 900)
	if err := tt.Click("Photo"); err != nil {
		t.Fatalf("Click(Photo): %v", err)
	}
	pairWaitFor(t, tt, i18n.TextIn(i18n.English, "phonePairCameraUnavailable"))
	pairSavePicture(t, tt, "pair-photo-unavailable")
}

// TestTheUnpairedPageHasItsEntries checks the first screen: its lead, the field, the
// three ways to get a link, the button that connects and the way to learn how.
func TestTheUnpairedPageHasItsEntries(t *testing.T) {
	root := newRoot(t)
	tt := newTester(t, root, 480, 900)
	for _, text := range []string{"This phone", "Paste", "Photo", "Picture", "Connect", "How to pair"} {
		if !hasText(tt, text) {
			t.Errorf("the pairing page has no %q; the frame shows %q", text, tt.Texts())
		}
	}
	pairSavePicture(t, tt, "pair-unpaired")
}

// TestAPairedPhoneCanPairANewLinkAboveTheTabs checks that the page of a new link keeps
// the session, and shows the form, above the tabs.
func TestAPairedPhoneCanPairANewLinkAboveTheTabs(t *testing.T) {
	fd := newPairDesktop(t)
	root := pairSavedRoot(t, fd.server.URL, fd.certificate, true)
	pairStartService(t, root)
	tt := newTester(t, root, 480, 900)
	pairWaitUntil(t, tt, "the connection", func() bool { return root.Service().Status().Session == app.Paired })
	if !root.App().Push(app.Page{Kind: app.PagePair}) {
		t.Fatal("Push refused the pairing page")
	}
	settle(tt)
	if !hasText(tt, "Paste") || !hasText(tt, "Connect") {
		t.Errorf("the page of a new link shows %q; want the pairing form", tt.Texts())
	}
	if root.Service().Status().Session != app.Paired {
		t.Errorf("the session of the phone is %v while a new link is paired", root.Service().Status().Session)
	}
	pairSavePicture(t, tt, "pair-new-link")
}

// TestTheDeepLinkOfAPairedPhoneOpensThePairingPage checks that a deep link opens the
// pairing page above the tabs of a paired phone, and asks for the fingerprint there.
func TestTheDeepLinkOfAPairedPhoneOpensThePairingPage(t *testing.T) {
	fd := newPairDesktop(t)
	root := pairSavedRoot(t, fd.server.URL, fd.certificate, true)
	pairStartService(t, root)
	tt := newTester(t, root, 480, 900)
	pairWaitUntil(t, tt, "the connection", func() bool { return root.Service().Status().Session == app.Paired })
	root.OpenURL(fd.deepLink())
	pairWaitFor(t, tt, "Trust and pair")
	if top, ok := root.App().Top(); !ok || top.Kind != app.PagePair {
		t.Errorf("the top page is %+v, %v; want the pairing page", top, ok)
	}
	if root.Service().Status().Session != app.Paired {
		t.Errorf("the deep link changed the session to %v", root.Service().Status().Session)
	}
}

// TestTheHowToPairDialogExplainsTheSteps checks the explanation of the pairing, which
// the page offers under its button.
func TestTheHowToPairDialogExplainsTheSteps(t *testing.T) {
	root := newRoot(t)
	tt := newTester(t, root, 480, 900)
	if err := tt.Click("How to pair"); err != nil {
		t.Fatalf("Click(How to pair): %v", err)
	}
	pairWaitFor(t, tt, i18n.TextIn(i18n.English, "phonePairHowTitle"))
	pairSavePicture(t, tt, "pair-how")
}

// TestACameraWithoutPermissionAsksForIt checks the dialog that a phone whose camera is
// denied shows: why the camera is needed, and the settings where the user allows it.
func TestACameraWithoutPermissionAsksForIt(t *testing.T) {
	root := newRoot(t)
	tt := newTester(t, root, 480, 900)
	root.pairCameraDenied()
	pairWaitFor(t, tt, i18n.TextIn(i18n.English, "phonePairCameraTitle"))
	for _, text := range []string{i18n.TextIn(i18n.English, "phoneOpenSettings"), "Cancel"} {
		if !hasText(tt, text) {
			t.Errorf("the dialog has no %q; the frame shows %q", text, tt.Texts())
		}
	}
}

// pairPictureFile writes data as a file of the test's directory, and returns its path.
func pairPictureFile(t *testing.T, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "picture")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestAPictureOfACodeGivesItsLinkAndIsRemoved checks the reading of a picture: a picture
// of a pairing code gives its link, and the copy of the picture is removed afterwards. The
// system reads the codes, which the reader of this test does in its place.
func TestAPictureOfACodeGivesItsLinkAndIsRemoved(t *testing.T) {
	link := "https://192.168.1.10:8369/auth/connect/Ab-9_z"
	path := pairPictureFile(t, []byte("a picture of the code"))
	var read []byte
	root := &Root{readCodes: func(_ context.Context, data []byte) ([]string, error) {
		read = data
		return []string{"https://example.com", link}, nil
	}}
	got, note := root.pairReadCode(t.Context(), path)
	if got != link || note != "" {
		t.Errorf("pairReadCode = %q, %q; want the link and no note", got, note)
	}
	if string(read) != "a picture of the code" {
		t.Errorf("the reader was given %q, not the picture", read)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the copy of the picture was kept: %v", err)
	}
}

// TestAPictureThatHoldsNoCodeSaysWhy checks the notes of the pictures that give no link:
// a picture without a code, a file that is not a picture, and a copy that is missing.
func TestAPictureThatHoldsNoCodeSaysWhy(t *testing.T) {
	cases := []struct {
		name string
		path string
		read error
		want string
	}{
		{"a picture without a code", pairPictureFile(t, []byte("blank")), nil, "phonePairNoQRCode"},
		{"a file that is not a picture", pairPictureFile(t, []byte("not a picture")), camera.ErrBadImage, "phonePairNotPicture"},
		{"a copy that is missing", filepath.Join(t.TempDir(), "missing"), nil, "phonePairPhotoFailed"},
	}
	for _, c := range cases {
		root := &Root{readCodes: func(context.Context, []byte) ([]string, error) { return nil, c.read }}
		link, note := root.pairReadCode(t.Context(), c.path)
		if link != "" || note != c.want {
			t.Errorf("%s: pairReadCode = %q, %q; want no link and the note %q", c.name, link, note, c.want)
		}
	}
}

// TestConnectAsksForTheFingerprintOfTheTypedLink checks the button that connects with the
// link of the field: it asks for the fingerprint of the computer, and does not pair.
func TestConnectAsksForTheFingerprintOfTheTypedLink(t *testing.T) {
	fd := newPairDesktop(t)
	root := newRoot(t)
	tt := newTester(t, root, 480, 900)
	root.linkText.Set(fd.server.URL + "/auth/connect/" + pairTestToken)
	tt.Frame()
	if err := tt.Click("Connect"); err != nil {
		t.Fatalf("Click(Connect): %v", err)
	}
	pairWaitFor(t, tt, fd.fingerprint)
	if !hasText(tt, "Trust and pair") {
		t.Errorf("the dialog has no way to trust the computer; the frame shows %q", tt.Texts())
	}
	if root.Service().Status().Session != app.Unpaired {
		t.Errorf("connecting paired the phone before the confirmation: %v", root.Service().Status().Session)
	}
}

// TestARefusedLinkSaysSoInTheDialog checks a pairing that the computer refuses, because
// the link was used before: the dialog says why, and the phone stays unpaired.
func TestARefusedLinkSaysSoInTheDialog(t *testing.T) {
	fd := newPairDesktop(t)
	fd.used = true
	root := newRoot(t)
	tt := newTester(t, root, 480, 900)
	root.OpenURL(fd.deepLink())
	pairWaitFor(t, tt, "Trust and pair")
	if err := tt.Click("Trust and pair"); err != nil {
		t.Fatalf("Click(Trust and pair): %v", err)
	}
	pairWaitFor(t, tt, noticeText(app.KindPairingRefused))
	if hasText(tt, "Trust and pair") {
		t.Error("the dialog still offers to trust after the link was refused")
	}
	if root.Service().Status().Session != app.Unpaired {
		t.Errorf("a refused link paired the phone: %v", root.Service().Status().Session)
	}
	pairSavePicture(t, tt, "pair-refused")
}

// A deep link that comes while the dialog says that a pairing failed is asked about anew: what failed was the link before, or the
// same link before it was opened again, and the new one has its computer probed and its fingerprint confirmed.
func TestADeepLinkAfterAFailedPairingIsAskedAbout(t *testing.T) {
	fd, other := newPairDesktop(t), newPairDesktop(t)
	fd.used = true
	root := newRoot(t)
	tt := newTester(t, root, 480, 900)
	refused := noticeText(app.KindPairingRefused)
	address := func(fd *pairDesktop) string { return strings.TrimPrefix(fd.server.URL, "https://") }
	asked := func(fd *pairDesktop) {
		t.Helper()
		pairWaitFor(t, tt, "Trust and pair")
		if !hasText(tt, address(fd)) || hasText(tt, refused) {
			t.Fatalf("the dialog does not ask about %s anew; the frame shows %q", address(fd), tt.Texts())
		}
	}
	trust := func() {
		t.Helper()
		envClick(t, tt, "Trust and pair")
		pairWaitFor(t, tt, refused)
	}
	root.OpenURL(fd.deepLink())
	asked(fd)
	trust()

	// The same link, opened again.
	root.OpenURL(fd.deepLink())
	asked(fd)
	trust()

	// Another link, of another computer, which pairs.
	root.OpenURL(other.deepLink())
	asked(other)
	envClick(t, tt, "Trust and pair")
	pairWaitUntil(t, tt, "the pairing", func() bool { return root.Service().Status().Session == app.Paired })
}

// TestTheWaysToGetALinkNeverBreakTheirLabels checks that the three buttons that get a
// pairing link are side by side where their labels have the room, and one above the
// other otherwise, as on a phone of 360 dp, and that no label is broken.
func TestTheWaysToGetALinkNeverBreakTheirLabels(t *testing.T) {
	for _, c := range []struct {
		name     string
		language i18n.Language
		width    int
		scale    float32
		stacked  bool
	}{
		{"wide", i18n.English, 480, 1, false},
		{"narrow", i18n.English, 360, 1, true},
		{"narrow, Chinese", i18n.Chinese, 360, 1, false},
		{"narrow, Chinese, large text", i18n.Chinese, 360, 2, true},
		{"wide, large text", i18n.English, 480, 1.3, false},
		{"wide, larger text", i18n.English, 480, 2, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := newRoot(t)
			i18n.SetLanguage(c.language)
			tt := newTesterWith(t, root, float32(c.width), 900, ui.TesterOptions{Preferences: ui.Preferences{TextScale: c.scale}})
			settle(tt)
			var buttons []ui.AccessInfo
			for _, key := range []string{"phonePairPaste", "phonePairPhoto", "phonePairPicture"} {
				button, ok := tt.AccessByRole(ui.RoleButton, i18n.Text(key))
				if !ok {
					t.Fatalf("no button %q; the frame shows %q", i18n.Text(key), tt.Texts())
				}
				buttons = append(buttons, button)
			}
			for _, b := range buttons {
				// One line of text, with its padding, is 40 dp high at the default size.
				if limit := 40*c.scale + 8; b.Bounds.H > limit {
					t.Errorf("%q is %v dp high: its label is broken", b.Name, b.Bounds.H)
				}
				if b.Bounds.X < 0 || b.Bounds.X+b.Bounds.W > float32(c.width) {
					t.Errorf("%q spans %v to %v of a window of %d", b.Name, b.Bounds.X, b.Bounds.X+b.Bounds.W, c.width)
				}
			}
			if stacked := buttons[0].Bounds.Y < buttons[1].Bounds.Y; stacked != c.stacked {
				t.Errorf("stacked %v, want %v: %v %v %v", stacked, c.stacked, buttons[0].Bounds, buttons[1].Bounds, buttons[2].Bounds)
			}
		})
	}
}

// The key back closes the dialog of the pairing while the computer has not answered, and the pairing goes on: once it is
// done, the overview shows the computer, and the link that was used is not left in its field, as where the dialog stayed.
func TestAPairingThatTheKeyBackLeftStillShowsTheNewComputer(t *testing.T) {
	old, next := newPairDesktop(t), newPairDesktop(t)
	hold := make(chan struct{})
	inner := next.server.Config.Handler
	next.server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/auth/connect/") {
			<-hold
		}
		inner.ServeHTTP(w, r)
	})
	root := pairSavedRoot(t, old.server.URL, old.certificate, true)
	pairStartService(t, root)
	tt := newTester(t, root, 480, 900)
	pairWaitUntil(t, tt, "the connection", func() bool { return root.Service().Status().Session == app.Paired })
	root.OpenURL(next.deepLink())
	pairWaitFor(t, tt, "Trust and pair")
	envClick(t, tt, "Trust and pair")
	systemBack(root, tt)
	phoneFrames(tt, time.Second)
	if root.env.HasDialog() {
		t.Fatal("the key back does not close the dialog while it waits")
	}
	close(hold)
	pairWaitUntil(t, tt, "the new pairing", func() bool { return root.Service().Status().Server.Base == next.server.URL })
	settle(tt)
	if got := root.linkText.Peek(); got != "" {
		t.Errorf("the used link is left in the field: %q", got)
	}
	if top, ok := root.App().Top(); ok {
		t.Errorf("a page is left over the overview: %+v", top)
	}
}
