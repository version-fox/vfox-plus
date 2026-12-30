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

package ui

import (
	"bytes"
	"cmp"
	"errors"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/env"
	"github.com/version-fox/vfox-plus/mygo/core/installs"
	"github.com/version-fox/vfox-plus/mygo/core/profile"
	"github.com/version-fox/vfox-plus/mygo/core/profile/profiletest"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/shells"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/core/vfoxinstall"
	"github.com/version-fox/vfox-plus/mygo/internal/fakemachine"
	"github.com/version-fox/vfox-plus/mygo/internal/fakeshells"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/pair"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// The size of the windows of the tests: wide enough for the rail and two panes,
// and small, because every frame is drawn on the CPU.
const (
	windowWidth  = 1000
	windowHeight = 700
)

// recorder is the desktop of the tests: it notes what the application asks of
// it, and opens nothing.
type recorder struct {
	copied []string
	opened []string
	// answer is what the chooser of files answers, and asked what it was asked, in order. The application asks it on a
	// goroutine of its own, as the chooser of the system blocks.
	chooserMu sync.Mutex
	answer    string
	asked     []chooseOptions
	// quits counts the times the application was asked to end.
	quits int
	// windows are the windows that the application opened.
	windows []*fakeWindow
	// trays are the icons that the application put in the tray, and trayError is why
	// it cannot: a desktop with no tray.
	trays     []*fakeTray
	trayError error
	// pagedOut counts the times that the application told the system that it does not want the
	// pages of its files for now.
	pagedOut atomic.Int32
	// freed counts the times that the application freed the memory of the frames.
	freed atomic.Int32
	// unmapped counts the times that the application took the pages of its files out of its page tables.
	unmapped atomic.Int32
	// locales are the languages that the application told the toolkit, in order, and
	// localesMu guards them.
	localesMu sync.Mutex
	locales   []string
	// main holds what the application asked the main thread to do, until the next frame of the test.
	main chan func()
	// trimmed counts the times that the application trimmed the heap of C while its window drew frames.
	trimmed atomic.Int32
}

// choose has the chooser of files answer path, "" for a person who gives up.
func (r *recorder) choose(path string) {
	r.chooserMu.Lock()
	defer r.chooserMu.Unlock()
	r.answer = path
}

// chosen is what the chooser of files answers.
func (r *recorder) chosen() string {
	r.chooserMu.Lock()
	defer r.chooserMu.Unlock()
	return r.answer
}

// choices are what the chooser of files was asked, in order.
func (r *recorder) choices() []chooseOptions {
	r.chooserMu.Lock()
	defer r.chooserMu.Unlock()
	return slices.Clone(r.asked)
}

// forgetChoices forgets what the chooser of files was asked.
func (r *recorder) forgetChoices() {
	r.chooserMu.Lock()
	defer r.chooserMu.Unlock()
	r.asked = nil
}

// toldLocales are the languages that the application told the toolkit so far.
func (r *recorder) toldLocales() []string {
	r.localesMu.Lock()
	defer r.localesMu.Unlock()
	return slices.Clone(r.locales)
}

// fakeTray is an icon in the tray that shows nothing, and notes what the application asks of
// it. Its menu is changed and it is destroyed from goroutines other than the test's.
type fakeTray struct {
	mu        sync.Mutex
	options   trayOptions
	toolTip   string
	entries   []trayEntry
	updates   int
	destroyed bool
}

func (t *fakeTray) Update(toolTip string, entries []trayEntry) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.toolTip, t.entries = toolTip, entries
	t.updates++
}

func (t *fakeTray) Destroy() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.destroyed = true
}

// state is what the icon shows now, and whether it is gone.
func (t *fakeTray) state() (toolTip string, entries []trayEntry, destroyed bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.toolTip, t.entries, t.destroyed
}

// choose chooses the item of the menu with the label, as the user would, and says whether
// there is one.
func (t *fakeTray) choose(label string) bool {
	_, entries, _ := t.state()
	for _, entry := range entries {
		if entry.label == label && entry.click != nil {
			entry.click()
			return true
		}
	}
	return false
}

// fakeWindow is a window that shows nothing, and notes what the application asks of it. The application
// asks it from any goroutine, as it asks the window of the toolkit, which allows that.
type fakeWindow struct {
	// options are what the window was opened with.
	options      mygo.WindowOptions
	mu           sync.Mutex
	title        string
	shown, focus atomic.Int32
	focused      func()
}

func (w *fakeWindow) OnFocus(listener func()) func() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.focused = listener
	return func() {}
}

func (w *fakeWindow) SetTitle(title string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.title = title
}
func (w *fakeWindow) Show()  { w.shown.Add(1) }
func (w *fakeWindow) Focus() { w.focus.Add(1) }

// windowTitle is the title that the application gave the window.
func (w *fakeWindow) windowTitle() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.title
}

// testShells play the shells of each environment of the tests, and those that it
// lacks: those of goos on the machine of the application, and those of Linux in
// the others.
func testShells(goos string) func(string) shells.Finder {
	var mu sync.Mutex
	finders := map[string]*fakeshells.Finder{}
	return func(id string) shells.Finder {
		mu.Lock()
		defer mu.Unlock()
		finder, ok := finders[id]
		if !ok {
			system := "linux"
			if id == env.LocalID {
				system = cmp.Or(goos, "linux")
			}
			finder = fakeshells.On(system)
			finders[id] = finder
		}
		return finder
	}
}

// testApp is the application against the captured output of vfox, drawn without
// a window.
type testApp struct {
	t       *testing.T
	app     *App
	runner  *testsupport.FakeProcessRunner
	tester  *mui.Tester
	desktop *recorder
	web     *pair.Host
	// width and height are the size of the window in dp, and options what the desktop says of itself to it.
	width, height float32
	options       mui.TesterOptions
	// settingsDir holds the certificate that the server for other devices makes.
	settingsDir string
	// addresses are the addresses that the server for other devices says this computer has.
	addresses *atomic.Pointer[[]string]
	// endless says that the page has a list with more rows than any window shows (censusScene.endless).
	endless bool
	// shells are those that the environments of the tests play.
	shells func(string) shells.Finder
	// commands are the commands that are on the PATH of the machine of the application, for the plugins that could be
	// added; none until a test sets them.
	commands *atomic.Pointer[[]vfox.CommandPath]
	// installs finds the SDKs of the machine of the application besides those of vfox; none until a test gives it a
	// machine (useMachine).
	installs *atomic.Pointer[findInstalls]
	// releases serves the releases of vfox that installing it reads; no request reaches the network.
	releases *atomic.Pointer[httptest.Server]
	// environment is that of the machine of the application, which a test may change before the application reads it.
	environment map[string]string
	// ssh makes the environments of the SSH hosts of the settings.
	ssh *testSSHHosts
}

// releasesTransport answers what installing vfox asks for with the server of a test, and fails every other request, so that
// no test reaches the network.
type releasesTransport struct {
	server *atomic.Pointer[httptest.Server]
}

func (t releasesTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	server := t.server.Load()
	// The release of a version is asked for by its tag, beside the latest one.
	tags := strings.TrimSuffix(vfoxinstall.LatestAPI, "latest") + "tags/"
	asked := request.URL.String()
	if server == nil || asked != vfoxinstall.LatestAPI && !strings.HasPrefix(asked, tags) && !strings.HasPrefix(asked, server.URL) {
		return nil, errors.New("the tests reach no network")
	}
	redirected := request.Clone(request.Context())
	if asked == vfoxinstall.LatestAPI || strings.HasPrefix(asked, tags) {
		path := "/latest"
		if strings.HasPrefix(asked, tags) {
			path = "/tags/" + strings.TrimPrefix(asked, tags)
		}
		address, err := url.Parse(server.URL + path)
		if err != nil {
			return nil, err
		}
		redirected.URL, redirected.Host = address, address.Host
	}
	return http.DefaultTransport.RoundTrip(redirected)
}

// findInstalls is state.WorkspaceOptions.FindInstalls.
type findInstalls = func(string, map[string][]profile.InstallRule) (installs.Machine, []installs.Install, error)

// useMachine gives the machine of the application the SDKs besides those of vfox of the fake machine of goos, which the
// application finds from now on.
func (ta *testApp) useMachine(goos string) {
	ta.t.Helper()
	root := ta.t.TempDir()
	if err := fakemachine.Write(root, goos); err != nil {
		ta.t.Fatal(err)
	}
	find := fakemachine.Finder(root, goos, env.LocalID)
	ta.installs.Store(&find)
	// The places that the profiles name are those of its operating system.
	ta.app.model().Profiles.SetPlatform(profile.Platform{OS: goos, Arch: "amd64"})
	// The application may have looked already.
	ta.app.model().System.RescanInstalls()
}

// setAddresses says which addresses this computer has on the networks it is on. Two addresses of the ranges that are kept
// for documentation, which no computer has, are what a test starts with: what shows them is the same at every run, on a
// machine with no network and on one that has many.
func (ta *testApp) setAddresses(addresses ...string) { ta.addresses.Store(&addresses) }

func newTestApp(t *testing.T, runner *testsupport.FakeProcessRunner, width, height int, store settings.SettingsStore) *testApp {
	t.Helper()
	return newTestAppOn(t, "linux", runner, width, height, store)
}

// newTestAppOn is newTestApp on the operating system goos, which decides what the
// application says about the shells of the machine, whatever system runs the test.
// environments are those that the discovery lists besides the machine.
func newTestAppOn(t *testing.T, goos string, runner *testsupport.FakeProcessRunner, width, height int, store settings.SettingsStore, environments ...env.Environment) *testApp {
	t.Helper()
	return newTestAppAt(t, t.TempDir(), goos, runner, width, height, store, environments...)
}

// newTestAppAt is newTestAppOn with the home directory home, for the files that a test puts there before the application
// starts to look at them, which it may at its first frame.
func newTestAppAt(t *testing.T, home, goos string, runner *testsupport.FakeProcessRunner, width, height int, store settings.SettingsStore, environments ...env.Environment) *testApp {
	t.Helper()
	return newTestAppIn(t, home, goos, "en_US.UTF-8", runner, width, height, store, environments...)
}

// newTestAppIn is newTestAppAt on a desktop whose locale (LANG) is locale, which the application starts in.
func newTestAppIn(t *testing.T, home, goos, locale string, runner *testsupport.FakeProcessRunner, width, height int, store settings.SettingsStore, environments ...env.Environment) *testApp {
	t.Helper()
	return newTestAppRunning(t, home, goos, locale, runner, runner, width, height, store, environments...)
}

// newTestAppRunning is newTestAppIn whose application runs its commands with processes, which answer as runner does but
// for what a test has them do otherwise.
func newTestAppRunning(t *testing.T, home, goos, locale string, runner *testsupport.FakeProcessRunner, processes core.ProcessRunner, width, height int, store settings.SettingsStore, environments ...env.Environment) *testApp {
	t.Helper()
	environment := map[string]string{"HOME": home, "LANG": locale}
	shellsOf := testShells(goos)
	var commands atomic.Pointer[[]vfox.CommandPath]
	var found atomic.Pointer[findInstalls]
	var releases atomic.Pointer[httptest.Server]
	hosts := newTestSSHHosts(t)
	workspace := state.NewWorkspace(state.WorkspaceOptions{
		Runner: processes, SettingsStore: store, Environment: environment, OS: goos, Profiles: profiletest.Registry(t, profile.CurrentPlatform()),
		Locator:  vfox.NewVfoxLocator(map[string]string{}, func(path string) bool { return path == "/usr/bin/vfox" }),
		Discover: testsupport.Discover(environments...),
		SSH:      hosts.make,
		Shells:   shellsOf,
		// What the plugins that could be added are suggested for does not depend on the machine that runs the tests.
		FindCommands: func(id string, names []string) ([]vfox.CommandPath, error) {
			var found []vfox.CommandPath
			if list := commands.Load(); list != nil && id == env.LocalID {
				for _, command := range *list {
					if slices.Contains(names, command.Name) {
						found = append(found, command)
					}
				}
			}
			return found, nil
		},
		FindInstalls: func(id string, rules map[string][]profile.InstallRule) (installs.Machine, []installs.Install, error) {
			if find := found.Load(); find != nil {
				return (*find)(id, rules)
			}
			return fakemachine.None(id, rules)
		},
		HTTPClient: &http.Client{Transport: releasesTransport{&releases}},
	})
	settingsDir := t.TempDir()
	var addresses atomic.Pointer[[]string]
	documented := []string{"192.0.2.17", "198.51.100.23"}
	addresses.Store(&documented)
	web := pair.NewHost(workspace, pair.HostOptions{SettingsDir: settingsDir, Addresses: func() []string { return slices.Clone(*addresses.Load()) }})
	a, err := New(Options{Workspace: workspace, Environment: environment, Web: web})
	if err != nil {
		t.Fatal(err)
	}
	a.env.Reg.CollectText = true
	recording := &recorder{main: make(chan func(), 64)}
	ta := &testApp{
		t: t, app: a, runner: runner, desktop: recording, web: web, settingsDir: settingsDir, addresses: &addresses,
		shells: shellsOf, commands: &commands, installs: &found, releases: &releases, environment: environment, ssh: hosts,
		width: float32(width), height: float32(height),
		// Springs that jump to their targets keep the tests short: a dialog that
		// scales in is drawn on the slow path of the renderer for a second.
		options: mui.TesterOptions{ReduceMotion: true, Preferences: mui.Preferences{ReduceMotion: true, TextScale: 1}},
	}
	a.desktop = desktop{
		openURL: func(address string) { recording.opened = append(recording.opened, address) },
		copy:    func(text string) { recording.copied = append(recording.copied, text) },
		choose: func(options chooseOptions) string {
			recording.chooserMu.Lock()
			defer recording.chooserMu.Unlock()
			recording.asked = append(recording.asked, options)
			return recording.answer
		},
		// The window of the tests is a Tester: one that opens while the one before is there stands for it, as the window
		// that the application opened draws in it, and one that opens again after the window went is a new one.
		newWindow: func(options mygo.WindowOptions, view func()) surface {
			window := &fakeWindow{options: options}
			recording.windows = append(recording.windows, window)
			if a.mirror == nil || a.mirror.gone {
				ta.openTester(view)
			}
			return window
		},
		quit:       func() { recording.quits++ },
		pageOut:    func() { recording.pagedOut.Add(1) },
		freeMemory: func() { recording.freed.Add(1) },
		unmapFiles: func() { recording.unmapped.Add(1) },
		main:       func(f func()) { recording.main <- f },
		// The toolkit draws the text of the window in the language that it is told, English
		// where it follows the system, which is that of the tests.
		setLocale: func(tag string) {
			recording.localesMu.Lock()
			recording.locales = append(recording.locales, tag)
			recording.localesMu.Unlock()
			recording.main <- func() { ta.tester.SetLocale(cmp.Or(tag, "en")) }
		},
		newTray: func(options trayOptions) (trayIcon, error) {
			if recording.trayError != nil {
				return nil, recording.trayError
			}
			tray := &fakeTray{options: options, toolTip: options.toolTip, entries: options.entries}
			recording.trays = append(recording.trays, tray)
			return tray, nil
		},
		trimHeap: func() { recording.trimmed.Add(1) },
	}
	a.listen()
	t.Cleanup(workspace.Dispose)
	web.Start()
	t.Cleanup(web.Close)
	ta.openTester(a.view)
	return ta
}

// openTester makes the Tester of the window whose content view makes, as a window of the desktop makes its view: the
// Tester of the window before goes, once it is held to the rules of mygo's signals.
func (ta *testApp) openTester(view func()) {
	if old := ta.tester; old != nil {
		checkReactive(ta.t, old)
		old.Close()
	}
	options := ta.options
	options.FontRendering = testerFonts
	tester := mui.NewTesterWith(view, ta.width, ta.height, options)
	ta.tester = tester
	ta.t.Cleanup(func() {
		if ta.tester == tester {
			checkReactive(ta.t, tester)
			tester.Close()
		}
	})
}

// closeTester closes a tester that a test made of its own, once it is held to the rules of mygo's signals (checkReactive).
func closeTester(t testing.TB, tester *mui.Tester) {
	t.Helper()
	checkReactive(t, tester)
	tester.Close()
}

// testerFonts is how the windows that the tests make rasterize text: as mygo's Tester does, unless a test sets it.
var testerFonts mui.FontRendering

// hintedText has the windows that a test makes fit their text to the pixel grid, until it ends.
func hintedText(t testing.TB) {
	was := testerFonts
	testerFonts = mui.FontRendering{Antialias: "gray", Hinting: "medium", HintMetrics: true}
	t.Cleanup(func() { testerFonts = was })
}

// checkReactive holds what a window made to the rules of mygo's signals: nothing read once in a view's body that changes,
// no signal written in a body, an effect, a memo or a binding, no watch or effect that follows nothing, and no store
// written outside its Update.
func checkReactive(t testing.TB, tester *mui.Tester) {
	t.Helper()
	if found := tester.Untracked(); len(found) > 0 {
		t.Errorf("signals read once in a view's body: %q", found)
	}
	if found := tester.OwnedWrites(); len(found) > 0 {
		t.Errorf("signals written where they may not be: %q", found)
	}
	if found := tester.StaticEffects(); len(found) > 0 {
		t.Errorf("watches and effects that follow nothing: %q", found)
	}
	if found := tester.StoreWrites(); len(found) > 0 {
		t.Errorf("stores written outside their Update: %q", found)
	}
}

func defaultApp(t *testing.T) *testApp {
	t.Helper()
	app := newTestApp(t, testsupport.FixtureRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	app.start()
	return app
}

// start probes vfox and waits for the installed SDKs.
func (ta *testApp) start() {
	ta.t.Helper()
	ta.app.workspace.Start()
	ta.until("the installed SDKs", func() bool { return ta.app.model().Installed.HasValue() })
	ta.settle()
}

// frame draws what changed outside the view, once what the application posted to the main thread ran.
func (ta *testApp) frame() {
	ta.t.Helper()
	ta.runMain()
	ta.tester.Frame()
}

// runMain does what the application asked the main thread to do.
func (ta *testApp) runMain() {
	for {
		select {
		case f := <-ta.desktop.main:
			f()
		default:
			return
		}
	}
}

// settle draws frames until the springs and the transitions have ended.
func (ta *testApp) settle() {
	ta.t.Helper()
	ta.runMain()
	ta.tester.Frame()
	ta.tester.Advance(time.Second)
}

// until draws frames until the condition holds.
func (ta *testApp) until(description string, condition func() bool) {
	ta.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			ta.t.Fatalf("timed out waiting for %s (on screen: %q)", description, ta.texts())
		}
		time.Sleep(5 * time.Millisecond)
		ta.frame()
	}
}

// nodes are the widgets of the window as it shows them now, after a frame that draws them.
func (ta *testApp) nodes() []*kit.Node { return ta.app.env.Reg.Snapshot(ta.tester.Frame) }

func (ta *testApp) text(text string) bool {
	for _, n := range ta.nodes() {
		if n.Role == kit.RoleText && n.Text == text {
			return true
		}
	}
	return false
}

func (ta *testApp) mustText(text string) {
	ta.t.Helper()
	if !ta.text(text) {
		ta.t.Fatalf("no text %q on screen; there is %q", text, ta.texts())
	}
}

func (ta *testApp) texts() []string {
	var texts []string
	for _, n := range ta.nodes() {
		if n.Role == kit.RoleText && n.Text != "" {
			texts = append(texts, n.Text)
		}
	}
	return texts
}

// find returns the node a user can reach: when a dialog or a menu is open, only
// its nodes. A tooltip, which the pointer that rests on what it names brings, blocks nothing.
func (ta *testApp) find(role kit.Role, name string) (*kit.Node, bool) {
	return ta.findIn(ta.nodes(), role, name)
}

// exactButton finds the button that is called name exactly, where find also takes a button that starts with name and a space,
// as "Install 24.11.0" in the row of 24.11.0 starts with "Install". An absence is checked with this one: "Install and use"
// is no "Install".
func (ta *testApp) exactButton(name string) (*kit.Node, bool) {
	nodes := ta.nodes()
	modal := false
	for _, n := range nodes {
		modal = modal || n.Modal && n.Visible() && n.Scope != "tooltip"
	}
	for _, n := range nodes {
		if n.Role == kit.RoleButton && n.Name == name && n.Modal == modal {
			return n, true
		}
	}
	return nil, false
}

// findIn is find among nodes.
func (ta *testApp) findIn(nodes []*kit.Node, role kit.Role, name string) (*kit.Node, bool) {
	modal := false
	for _, n := range nodes {
		modal = modal || n.Modal && n.Visible() && n.Scope != "tooltip"
	}
	for _, n := range nodes {
		if n.Role == role && n.Modal == modal && (n.Name == name || role == kit.RoleListItem && strings.HasPrefix(n.Name, name)) {
			return n, true
		}
	}
	// A button of a row says which row it is of ("Install 24.11.0"), so the name it is found by is its start, when no
	// button has the name exactly.
	if role == kit.RoleButton {
		for _, n := range nodes {
			if n.Role == role && n.Modal == modal && strings.HasPrefix(n.Name, name+" ") {
				return n, true
			}
		}
	}
	return nil, false
}

// press presses the widget that pick finds among the nodes, as a person does: where it is not in view, the page is
// scrolled to it first. It reports whether it found one.
func (ta *testApp) press(pick func(nodes []*kit.Node) (*kit.Node, bool)) bool {
	ta.t.Helper()
	n, ok := pick(ta.nodes())
	if !ok {
		return false
	}
	if !n.Visible() || n.Seen.H < n.Rect.H-1 || n.Seen.W < n.Rect.W-1 {
		if n.El.Valid() {
			// What the window did not draw is scrolled out of view: a person brings it to the middle of the page, away
			// from what the window shows over the page at its edges, as a snack bar. What shows in part is shown whole.
			options := mui.ScrollIntoViewOptions{}
			if !n.Visible() {
				options.Align = s.Center
			}
			n.El.ScrollIntoView(options)
		}
		ta.tester.Frame()
		ta.tester.Frame()
		if n, ok = pick(ta.nodes()); !ok {
			return false
		}
	}
	ta.tester.ClickAt(pressPoint(n))
	return true
}

// sameWidget reports whether two nodes are of the same widget, as the window showed it at two times: the scope of a node
// is that of where it is drawn, which a widget that the window had not drawn yet, scrolled out of view, has not.
func sameWidget(n, other *kit.Node) bool {
	return n.El.Valid() && other.El == n.El && other.Role == n.Role
}

// pressPoint is where a person presses a widget: the middle of what shows of it, and for an item of a list, where its
// title starts, away from the buttons at its end.
func pressPoint(n *kit.Node) mui.Point {
	r := n.Seen
	if r.W <= 0 || r.H <= 0 {
		r = n.Rect
	}
	if n.Role == kit.RoleListItem {
		return mui.Point{X: r.X + min(r.W/2, n.PadLeft+48), Y: r.Y + r.H/2}
	}
	return mui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
}

// click does what a click on the widget does, and lets the interface react.
func (ta *testApp) click(role kit.Role, name string) {
	ta.t.Helper()
	if !ta.press(func(nodes []*kit.Node) (*kit.Node, bool) { return ta.findIn(nodes, role, name) }) {
		ta.t.Fatalf("nothing to click: %s %q (%q)", role, name, ta.texts())
	}
	ta.settle()
}

func (ta *testApp) button(name string) { ta.t.Helper(); ta.click(kit.RoleButton, name) }

// pressNode presses the widget of n, a node that the window showed, as a person does, without letting the interface react:
// the widget of the same role, name and scope, the one that is drawn where n was, where there are several.
func (ta *testApp) pressNode(n *kit.Node) {
	ta.t.Helper()
	if !ta.press(func(nodes []*kit.Node) (*kit.Node, bool) {
		var found *kit.Node
		for _, other := range nodes {
			if sameWidget(n, other) {
				return other, true
			}
			if other.Role != n.Role || other.Name != n.Name || other.Scope != n.Scope {
				continue
			}
			if found == nil || other.Rect == n.Rect {
				found = other
			}
		}
		return found, found != nil
	}) {
		ta.t.Fatalf("nothing to press: %s %q (%q)", n.Role, n.Name, ta.texts())
	}
}

// snapshot saves what the window shows to the directory that VFOX_PLUS_SNAPSHOTS
// names, if it is set: the way to look at the pages.
func (ta *testApp) snapshot(name string) {
	ta.t.Helper()
	saveSnapshot(ta.t, os.Getenv("VFOX_PLUS_SNAPSHOTS"), name, ta.tester.Image())
}

// snapshotOf is snapshot for a screen of the census, which breaks the budgets of the design system where over names them, and
// holds where over is empty. A screen that breaks them keeps its picture in the directory of the census (VFOX_PLUS_CENSUS), which
// is what CI uploads when a run fails. The pictures of the screens that hold are encoded only when every picture is asked for
// (VFOX_PLUS_SNAPSHOTS), since most screens hold and encoding a picture takes time.
func (ta *testApp) snapshotOf(name string, over []string) {
	ta.t.Helper()
	if len(over) > 0 {
		saveSnapshot(ta.t, os.Getenv("VFOX_PLUS_CENSUS"), name, ta.tester.Image())
	}
	ta.snapshot(name)
}

// saveSnapshot writes img as name.png into dir, if dir is set.
func saveSnapshot(t *testing.T, dir, name string, img image.Image) {
	t.Helper()
	if dir == "" {
		return
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o750); err != nil { //nolint:gosec // The directory is the choice of whoever looks at the pages.
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".png"), encoded.Bytes(), 0o600); err != nil { //nolint:gosec // Likewise.
		t.Fatal(err)
	}
}

// mustNamed fails unless something on the screen is named name for assistive technology: a mark that has no text, and a tip.
func (ta *testApp) mustNamed(name string) {
	ta.t.Helper()
	if _, ok := ta.tester.AccessNamed(name); !ok {
		ta.t.Fatalf("nothing is named %q; the screen says %q", name, ta.texts())
	}
}

// mustButton fails unless the screen has a button named name.
func (ta *testApp) mustButton(name string) {
	ta.t.Helper()
	if _, ok := ta.find(kit.RoleButton, name); !ok {
		ta.t.Fatalf("no button %q; the screen says %q", name, ta.texts())
	}
}
