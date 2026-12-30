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

// Package ui is the user interface of the mygo implementation of vfox-plus: the
// window, the shell with its navigation, and the pages, which follow
// docs/en/dev/ui-spec.md. Its widgets are those of the toolkit in ui/kit, built on the
// native user interface of mygo.
//
// The view of the window runs once, as the window opens, and what it shows follows the state of the application: the
// window mirrors the state into stores (mirror.go), which the main thread brings up to date as the state tells of a
// change, and the pages bind what they show to them.
package ui

import (
	"fmt"
	"io/fs"
	"log"
	"os"
	"runtime/debug"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/assets"
	"github.com/version-fox/vfox-plus/mygo/core/env"
	"github.com/version-fox/vfox-plus/mygo/core/i18n"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// ApplicationID is the identifier of the application on the desktop: the Wayland
// application id and the X11 window class, which the desktop entry refers to.
const ApplicationID = "dev.vfox.VfoxPlus"

// Version is the version of the application.
const Version = "0.1.0"

// Options say what the application is made of.
type Options struct {
	// Workspace is the state of the application.
	Workspace *state.Workspace
	// SSHAuth answers authentication prompts made by the SSH hosts of the workspace.
	SSHAuth *env.SSHAuthPrompts
	// Environment is the environment variables of the process.
	Environment map[string]string
	// Web is the server for other devices, which the settings switch on and off.
	Web Web
	// SettingsDir is the folder of the settings, where the size and the place of the window are
	// kept too (window_state.go). Empty, mygo keeps them in its own folder.
	SettingsDir string
}

// surface is the window as the application uses it.
type surface interface {
	// SetTitle names the window.
	SetTitle(title string)
	// Show makes the window visible, and Focus gives it the keyboard.
	Show()
	Focus()
	// OnFocus calls listener whenever the window gets the focus.
	OnFocus(listener func()) (off func())
}

// desktop is what the application asks of the desktop, which tests replace.
type desktop struct {
	// newWindow opens the window, whose content view makes.
	newWindow func(options mygo.WindowOptions, view func()) surface
	// quit ends the application.
	quit func()
	// newTray puts the icon of the application in the tray of the desktop, which it
	// fails to do where there is none.
	newTray func(options trayOptions) (trayIcon, error)
	// pageOut tells the system that the pages of the files that the process maps are not wanted
	// for now: it is what the application does when it runs without a window.
	pageOut func()
	// freeMemory returns to the system the memory that the application holds and does not use.
	freeMemory func()
	// unmapFiles takes the pages of the files that the process maps out of its page tables: what a start ran
	// once is not counted to the application any more, and what runs again is mapped from the page cache.
	unmapFiles func()
	// main has f run on the main thread once the application is ready, without waiting for it.
	main func(f func())
	// openURL opens a web address in the browser of the user.
	openURL func(address string)
	// copy puts text on the clipboard.
	copy func(text string)
	// choose lets the user choose a file or a directory; it blocks, and returns
	// an empty path when the user gives up.
	choose func(options chooseOptions) string
	// setLocale tells the toolkit the language of the interface: a BCP 47 tag, or "" to
	// follow the languages of the system (mygo.App.SetLocale).
	setLocale func(tag string)
	// trimHeap gives the system the pages that the heap of C keeps of what was freed in it, in every arena.
	trimHeap func()
}

// App is the user interface: it owns the window and builds the pages.
type App struct {
	// win is the window, or nil while there is none: before the application is ready,
	// and in the lightweight mode after the window was closed. Goroutines of any kind
	// ask whether there is one, so it is atomic.
	win         atomic.Pointer[surface]
	workspace   *state.Workspace
	web         Web
	settingsDir string
	env         *kit.Env
	environment map[string]string
	locales     []string
	desktop     desktop
	// clock tells the time that the page of the notices says how long ago each of them appeared, was read or was resolved by:
	// the time of the machine, which the notices were stamped with, and which tests replace.
	clock func() time.Time

	// mirror is the state of the application as the window shows it (mirror.go), nil before the first window, and one that
	// follows nothing (mirror.gone) after a window went; size is the size of the window in dp. They are the main thread's.
	mirror *mirror
	size   mui.Reader[mui.Size]
	// accent is the accent colour of the desktop (0xAARRGGBB) that the server for
	// other devices was told last.
	accent uint32
	// lang is the language of the interface as the views follow it, on the main thread, and l10n the same for any
	// goroutine (App.say).
	lang    *mui.Signal[*i18n.Localizations]
	l10n    atomic.Pointer[i18n.Localizations]
	english i18n.ArbCatalogue
	// toolkit is the language that the toolkit was told last, nil before it was told any;
	// mu guards it.
	toolkit *string
	// undos are what the tasks that were queued with an undo say once they succeed, in place of the usual words, until
	// they finish. The main thread's.
	undos map[*state.VfoxTask]func() kit.Snack

	// tray is the icon in the tray while the application runs without its window, and
	// nil otherwise. It is changed from the main thread, and read from goroutines of any
	// kind, which wait for the main thread while they do: trayMu guards the pointer and
	// is never held across a call to the icon.
	trayMu sync.Mutex
	tray   trayIcon

	mu sync.Mutex
	// ctx is the context of the view of the window, through which the main thread is reached, nil while there is no view;
	// pending is what was posted before the view was made, which it posts.
	ctx     *mui.Context
	pending []func()
	// sshAuth are the questions of OpenSSH that the application answers, nil where
	// it answers none.
	sshAuth *env.SSHAuthPrompts
	// sshAuthTurn is held by the native authentication dialog, of which one is
	// shown at a time.
	sshAuthTurn chan struct{}
	sshAuthID   atomic.Uint64
	// sshShown is the question of ssh that the window shows, used on the main thread.
	sshShown sshAuthShown
	// trim is the timer that pages the files out once the window has stayed closed.
	trim *time.Timer
	// rest is the timer that frees the memory of the frames once none has been drawn for a while.
	rest *time.Timer
	// settle is the timer that unmaps the files once the window has had settleDelay to start up, set by the
	// first frame of a window and reset when it goes.
	settle *time.Timer
	// released is true while the application runs without its window, when the work that
	// is meant for the window is dropped.
	released bool
	// trimmedAt is when the heap of C was trimmed last while the window drew frames.
	trimmedAt time.Time

	shell shellState
	pages pageStates
}

// New creates the application.
func New(options Options) (*App, error) {
	if options.Web == nil {
		return nil, fmt.Errorf("ui: the application needs the server for other devices to switch on and off")
	}
	table, err := assets.Files.ReadFile("icons.json")
	if err != nil {
		return nil, err
	}
	icons, err := fs.Sub(assets.Files, "icons")
	if err != nil {
		return nil, err
	}
	loadIcons(table, icons)
	english, err := readCatalogue(i18n.English)
	if err != nil {
		return nil, err
	}
	a := &App{
		workspace: options.Workspace, web: options.Web, settingsDir: options.SettingsDir, environment: options.Environment,
		locales: i18n.SystemLocales(options.Environment), english: english, clock: time.Now,
		sshAuthTurn: make(chan struct{}, 1), sshAuth: options.SSHAuth,
	}
	if options.SSHAuth != nil {
		options.SSHAuth.SetPrompt(a.sshAuthPrompt)
	}
	a.desktop = desktop{
		openURL: openURL, copy: copyText, choose: a.chooseFile, trimHeap: func() { trimCHeap() },
		newWindow: func(options mygo.WindowOptions, view func()) surface {
			options.Content = mui.View(view)
			return mygo.NewWindow(options)
		},
		quit:       mygo.App.Quit,
		newTray:    newNativeTray,
		pageOut:    func() { pageOutFiles() },
		freeMemory: freeMemory,
		unmapFiles: func() { unmapFiles() },
		main:       mygo.App.WhenReady,
		setLocale:  mygo.App.SetLocale,
	}
	a.env = a.newEnv()
	a.shell = newShellState()
	a.pages = newPageStates()
	a.loadLanguage()
	a.lang = mui.NewSignal(a.l10n.Load())
	return a, nil
}

func readCatalogue(language i18n.SupportedLanguage) (i18n.ArbCatalogue, error) {
	content, err := assets.Files.ReadFile("i18n/app_" + string(language) + ".arb")
	if err != nil {
		return nil, err
	}
	return i18n.ParseMessages(content)
}

// window is the window of the application, or nil when there is none.
func (a *App) window() surface {
	if win := a.win.Load(); win != nil {
		return *win
	}
	return nil
}

// post runs f on the main thread, where the signals and the stores of the window are written, soon: from any goroutine.
// Without a window it does nothing: what f would show has no place to be shown in. What is posted before the window's
// view is made runs once it is.
func (a *App) post(f func()) {
	a.mu.Lock()
	if a.released {
		a.mu.Unlock()
		return
	}
	c := a.ctx
	if c == nil {
		a.pending = append(a.pending, f)
		a.mu.Unlock()
		return
	}
	a.mu.Unlock()
	c.Post(f)
}

// Run opens the window and runs the application until it quits: when the window
// is closed, unless the lightweight mode keeps the application running without it.
// There is one application per user: a second one asks the first to show its
// window, and ends without a word.
func (a *App) Run() {
	prepareProcess()
	mygo.App.SetName(a.say("appTitle"))
	mygo.App.SetVersion(Version)
	mygo.App.SetLanguages(toolkitLanguages...)
	// The window has no menu bar: the application is the pages, and the text
	// fields bring their own editing commands.
	mygo.App.SetMenu(nil)
	if a.settingsDir != "" {
		mygo.App.SetWindowStateStore(newWindowStates(a.settingsDir))
	}
	if !a.allowsSeveralInstances() && !mygo.App.RequestSingleInstanceLock() {
		return
	}
	// Only the application that runs serves other devices. It stops in shutDown, as the application quits, and here
	// again for a way out of Run that does not pass there.
	a.web.Start()
	defer a.web.Close()
	mygo.App.OnWindowAllClosed(a.windowsClosed)
	mygo.App.OnSecondInstance(func([]string, string) { a.showWindow() })
	// However the application is ended, the icon goes before it does.
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		a.removeTray()
		a.shutDown()
	})
	mygo.App.WhenReady(func() {
		a.useSystemLanguages(mygo.App.PreferredLanguages())
		a.openWindow()
		a.listen()
		go a.workspace.Start()
		a.autoCheckUpdate()
		a.startE2E()
	})
	err := mygo.App.Run()
	a.shutDown()
	a.workspace.Dispose()
	if err != nil {
		log.Printf("the window failed: %v", err)
		os.Exit(1)
	}
}

// shutDown ends what the application has running, as it quits. The server for
// other devices ends first, and the tunnel that publishes it with it: what reaches
// the computer from outside is not to wait for the rest, and it is not to wait for
// what the application defers either, which os.Exit after a failure of the window
// and a session that the system ends do not run. Nobody answers a question of ssh
// any more, so that each ssh that asks ends; the tasks end over the connections
// that the application holds, and then the connections; and nothing of the
// sign-ins stays.
func (a *App) shutDown() {
	a.web.Close()
	a.sshAuth.Refuse()
	a.workspace.Quit()
	a.sshAuth.Close()
}

// openWindow opens the window of the application, on the main thread.
func (a *App) openWindow() {
	a.mu.Lock()
	a.released = false
	a.mu.Unlock()
	// The first frame of the window is drawn in the language of the interface.
	a.syncLanguage()
	if tag, changed := a.newToolkitLocale(); changed {
		a.desktop.setLocale(tag)
	}
	width, height := a.windowSize()
	win := a.desktop.newWindow(mygo.WindowOptions{
		Title: a.say("appTitle"), Width: width, Height: height, MinWidth: 360, MinHeight: 480,
		// The sizes are those of the pages, under the title bar: 1280 by 820 dp, and 360 by 480 dp at the least, which the
		// census holds the screens and the dialogs to, and the tools that take the pictures leave room for the title bar
		// around. A window of mygo 1.0 counts its title bar in its size otherwise: under GNOME the pages were 37 dp shorter
		// than GTK 3 had them.
		UseContentSize: true,
		// The size above is that of the first window: from then on it is the one that the person left.
		StateKey: a.windowStateKey(),
	}, a.view)
	win.OnFocus(a.windowFocused)
	a.win.Store(&win)
	a.cancelTrim()
	a.hideTray()
}

// staleAfter is how old what the application learnt of an environment has to be
// before a window that gets the focus again asks for it anew: the person may have
// changed it meanwhile, in a terminal or an editor.
const staleAfter = time.Minute

// windowFocused looks again at what the person may have changed while the window
// did not have the focus.
func (a *App) windowFocused() {
	a.post(func() { a.refreshStale(a.model(), staleAfter) })
}

// refreshStale reads again what the environment of model was asked longer ago than age: the health, the shells, the
// installed versions and what vfox says of the projects, which the person may have changed in a terminal or an editor.
func (a *App) refreshStale(model *state.EnvModel, age time.Duration) {
	model.RefreshDoctorOlderThan(age)
	model.RefreshShellsOlderThan(age)
	if !model.Vfox.Availability().Usable() {
		return
	}
	reloadOlderThan(model.Installed, age)
	for _, project := range model.Projects.List() {
		reloadOlderThan(model.Projects.Status(project.Path), age)
	}
}

// reloadOlderThan loads r again where what it holds was read longer ago than age, as the clock of the wall tells, which
// goes on while the machine sleeps.
func reloadOlderThan[T any](r *state.AsyncResource[T], age time.Duration) {
	settled, ok := r.Settled()
	if !ok || r.IsLoading() {
		return
	}
	if elapsed := time.Now().Round(0).Sub(settled.Round(0)); elapsed < 0 || elapsed >= age {
		r.Load()
	}
}

// showWindow brings the window of the application to the front, and opens it
// again when the application runs without one. It runs on the main thread.
func (a *App) showWindow() {
	win := a.window()
	if win == nil {
		a.openWindow()
		return
	}
	win.Show()
	win.Focus()
}

// windowsClosed runs when the last window has been closed. The application
// quits, unless the lightweight mode is on: then the application goes on without its
// window, in the tray, with its tasks and the server for other devices, if they may connect.
func (a *App) windowsClosed() {
	// The field that had the focus is left with the window, which shows nothing
	// more: what the person typed into it is saved as leaving it saves it, before the
	// pages that hold it are let go of or the application ends.
	a.env.Leave()
	if !a.keepsRunning() {
		a.desktop.quit()
		return
	}
	a.releaseWindow()
}

// keepsRunning tells whether closing the window leaves the application running.
func (a *App) keepsRunning() bool {
	return a.workspace.Settings.Settings().Lightweight
}

// releaseWindow lets go of everything that the window held: its widgets, the
// page the user was on, what the lists remembered, the mirror of the state, and the
// memory they took. A window that opens later starts from a clean state, as the
// application does.
func (a *App) releaseWindow() {
	a.win.Store(nil)
	a.mu.Lock()
	a.released = true
	a.pending = nil
	a.ctx = nil
	if a.settle != nil {
		a.settle.Stop()
		a.settle = nil
	}
	a.mu.Unlock()
	// What the window showed of the state stays as it was for what of the window is left until it goes, and follows nothing.
	if a.mirror != nil {
		a.mirror.dispose()
	}
	// A question of ssh goes with the window, as one that the person closed: it
	// would else hold back every other for as long as it waits.
	a.dismissSSHAuth()
	if a.pages.detail != nil {
		a.pages.detail.dispose()
	}
	a.env = a.newEnv()
	a.shell = newShellState()
	a.pages = newPageStates()
	// The icon in the tray is the way back to the window.
	a.showTray()
	// The pages read the profiles of the plugins that they showed; they are read
	// again when something asks.
	a.workspace.ForgetProfiles()
	// What the window held is garbage now; the runtime would return it to the
	// system in its own time, and the lightweight mode is about not waiting for that.
	go debug.FreeOSMemory()
	a.scheduleTrim()
}

// pageOutDelay is how long the window has to stay closed before the files that the process maps
// are paged out: the window and the icon are torn down and made in that time, which runs code
// that would only bring the pages back, and a window that opens again in it needs them.
var pageOutDelay = 2 * time.Second

// scheduleTrim pages the files that the process maps out once the window has stayed closed
// for pageOutDelay, and returns what that took to the runtime. Most of the resident memory of the
// application without its window is clean pages of its code, its fonts and its libraries, which
// nothing runs while there is no window: the system takes them back when it needs the memory, and
// being told that it may do so at once keeps the resident set at what the application uses.
func (a *App) scheduleTrim() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.trim != nil {
		a.trim.Stop()
	}
	a.trim = time.AfterFunc(pageOutDelay, func() {
		if a.window() != nil {
			return
		}
		a.desktop.pageOut()
		// What the paging itself allocated, and what the frames of the window left in the heap of C.
		a.desktop.freeMemory()
	})
}

// cancelTrim lets the files be: a window is open, and runs what they hold.
func (a *App) cancelTrim() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.trim != nil {
		a.trim.Stop()
		a.trim = nil
	}
}

// listen follows what the application does with the state whether a window shows it or not: the icon in the tray
// follows the language, and finished tasks are announced. What the window shows of the state, the mirror of the window
// follows.
func (a *App) listen() {
	a.workspace.Settings.AddListener(a.refreshTray)
	a.workspace.Tasks.OnFinished(a.announce)
}

// newTheme is the theme of the window: the panes stand out of the window, and the items of the lists out of the panes
// (kit.Theme.StandApart), which the phone app, with its screens of one pane, does not need.
func newTheme(seed uint32, dark, reducedMotion bool, textScale float32) *kit.Theme {
	theme := kit.NewTheme(seed, dark, reducedMotion, textScale)
	theme.StandApart()
	return theme
}

// newEnv is the environment of the widgets of a window, as it is before the
// settings give it its theme.
func (a *App) newEnv() *kit.Env {
	env := kit.NewEnv(newTheme(settings.DefaultSeedColor, false, false, 1))
	env.Painting = a.painted
	return env
}

// trimEvery is how often, at most, the heap of C is trimmed while the window draws frames.
var trimEvery = time.Second

// painted runs after each frame that the window painted, whether it built the view again or painted the same.
func (a *App) painted() {
	a.restAfterFrames()
	a.trimWhileDrawing()
}

// trimWhileDrawing gives the heap of C back what the frames drawn since the last time freed in it, once a second at most,
// for as long as the window draws.
//
// Every frame of the window frees blocks as large as the window, which glibc's malloc keeps in its heap for the next
// frames (trimCHeap): a window that never rests, as the overview does while the water of its map flows, held up to 23 MB
// of the Home page that way, as the blocks of many frames lay in it one after the other. Trimmed every second, it holds
// what the frames since the last trim need: 8 MB less, for about a millisecond of a processor in the second that
// malloc_trim takes, and the faults of the pages that the frames use again. It runs where the application waits for
// nothing, off the thread that draws.
func (a *App) trimWhileDrawing() {
	a.mu.Lock()
	now := time.Now()
	due := now.Sub(a.trimmedAt) >= trimEvery
	if due {
		a.trimmedAt = now
	}
	a.mu.Unlock()
	if due {
		go a.desktop.trimHeap()
	}
}

// restDelay is how long the window has to draw no frame before the application frees what
// drawing left behind.
var restDelay = 2 * time.Second

// settleDelay is how long the first frames of a window have to start it up before the application unmaps the files: the
// code that the start ran once is run no more. The page of the overview has been built and drawn by then, as it is in a
// second or two on a machine of today, and what is run later is mapped again from the page cache.
var settleDelay = 2 * time.Second

// freeMemory returns to the system what the heaps of the process hold and do not use: the garbage
// of the heap of Go, and the pages that the heap of C keeps of what was freed (trimCHeap).
func freeMemory() {
	debug.FreeOSMemory()
	trimCHeap()
}

// restAfterFrames has the memory that the frames left in the heaps of Go and of C returned to the
// system once no frame has been drawn for restDelay: neither a change of the pages nor something
// painted again on its own (kit.Env.Painting), such as the water of the map. The runtime collects
// it only when the heap grows again, which a window at rest does not make it do, and glibc keeps
// the room of the textures of the frames (trimCHeap), so what an animation grew them by stays
// resident (docs/en/dev/memory.md).
//
// The first frame of a window also sets the time after which the files are unmapped, once (settleDelay): the overview
// draws the water of its map for a while, and its window does not rest then.
func (a *App) restAfterFrames() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.settle == nil && !a.released {
		a.settle = time.AfterFunc(settleDelay, a.desktop.unmapFiles)
	}
	if a.rest == nil {
		a.rest = time.AfterFunc(restDelay, a.rested)
		return
	}
	a.rest.Reset(restDelay)
}

// rested gives back what a window that has drawn no frame for a while does not use: the pages of the files that it ran,
// before the garbage that reading them leaves, and then the heaps.
func (a *App) rested() {
	a.desktop.unmapFiles()
	a.desktop.freeMemory()
}

// view makes the window, once, as it opens: the shell, the dialogs and the snack bars, over the mirror of the state,
// which goes with the window.
func (a *App) view() {
	c := mui.Current()
	a.mu.Lock()
	a.ctx = c
	pending := a.pending
	a.pending = nil
	a.mu.Unlock()
	m := newMirror(a)
	a.mirror = m
	mui.OnCleanup(func() {
		m.dispose()
		a.mu.Lock()
		if a.ctx == c {
			a.ctx = nil
		}
		a.mu.Unlock()
	})
	for _, f := range pending {
		c.Post(f)
	}
	a.followTheme(c)
	a.followLanguage()
	size := c.Size()
	a.size = size
	env := a.env
	mui.Watch(func() bool { return size.Get().Width < compactWidth }, func(compact, _ bool) { env.Compact.Set(compact) })
	a.followShell()
	// A narrow window has no rail, whose button opens the command palette: the header of each page has one.
	env.PageActions = func(k kit.Ctx) {
		mui.Show(env.Compact.Get, func() {
			kit.IconButton(k, func() kit.IconButtonSpec {
				return kit.IconButtonSpec{ID: "palette", Icon: "search", Tooltip: a.T("navShortcut", "label", a.T("paletteOpen"), "keys", keysText(paletteMods, paletteKey)), Name: a.T("paletteOpen"), OnClick: a.openPalette}
			}).KeyShortcuts(paletteMods, paletteKey)
		})
	}
	k := kit.Ctx{Env: env}
	env.Window(func() { a.layoutShell(k) })
}

// themeKey is what the theme depends on: the theme is made again when it changes.
type themeKey struct {
	seed      uint32
	theme     settings.ThemePreference
	motion    settings.MotionPreference
	textScale float32
	accent    uint32
}

// themeChoice is what the settings say of the theme.
type themeChoice struct {
	theme  settings.ThemePreference
	system bool
	seed   uint32
	motion settings.MotionPreference
}

// followTheme gives the window the theme that the settings and the desktop make: the colour scheme of the seed or of the
// accent colour of the desktop, the motion and the size of the text, light or dark as the settings say. Where they leave
// it to the desktop, the window has both, and mygo shows the one of the appearance of the desktop, as that changes
// (kit.Env.SetThemes).
func (a *App) followTheme(c *mui.Context) {
	choice := a.mirror.settings.Select(func(current *settings.AppSettings) themeChoice {
		return themeChoice{theme: current.Theme, system: current.UseSystemColor, seed: current.SeedColor, motion: current.Motion}
	})
	env := a.env
	mui.Watch(func() themeKey {
		chosen := choice.Get()
		preferences := c.Preferences()
		accent := argbOf(preferences.Accent)
		seed := settings.AppSettings{UseSystemColor: chosen.system, SeedColor: chosen.seed}.ColorSeed(accent)
		return themeKey{seed: seed, theme: chosen.theme, motion: chosen.motion, textScale: preferences.TextScale, accent: accent}
	}, func(key, _ themeKey) {
		if key.accent != a.accent {
			// The web interface takes its colours from the accent too.
			a.accent = key.accent
			a.web.SetAccent(key.accent)
		}
		themed := func(dark bool) *kit.Theme {
			theme := newTheme(key.seed, dark, key.motion == settings.MotionReduced, key.textScale)
			if key.motion == settings.MotionFull {
				theme.MoveFully()
			}
			return theme
		}
		switch key.theme {
		case settings.ThemeLight, settings.ThemeDark:
			env.SetTheme(themed(key.theme == settings.ThemeDark))
		default:
			env.SetThemes(themed(false), themed(true))
		}
	})
}

// argbOf is a colour as 0xAARRGGBB.
func argbOf(c s.Color) uint32 {
	return uint32(c.A)<<24 | uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B)
}

// followLanguage shows the language that the settings choose, as they change: every text of the window says itself
// again, where it is. The toolkit is told the language that the window shows, after the frame that showed it: the one
// that the settings choose, or that of the system where they follow it, which changes too as mygo tells the languages
// that the system reads, once the application is ready (useSystemLanguages).
func (a *App) followLanguage() {
	preference := a.mirror.settings.Select(func(current *settings.AppSettings) settings.LanguagePreference {
		return current.Language
	})
	mui.Watch(preference.Get, func(settings.LanguagePreference, settings.LanguagePreference) { a.syncLanguage() })
	mui.Watch(func() string { return toolkitLocale(preference.Get(), a.lang.Get().Language) }, func(string, string) {
		if tag, changed := a.newToolkitLocale(); changed {
			// The toolkit draws the window anew in the language that it is told: after this frame.
			a.desktop.main(func() { a.desktop.setLocale(tag) })
		}
	})
}

// useSystemLanguages puts the languages that the system says the user reads before the
// locales of the environment, and loads the messages again. The environment is all that
// there is before the application runs, and Windows has no variable for the display
// language, which mygo can tell only once the application is ready. On Linux it reads
// the same variables, so nothing changes there.
func (a *App) useSystemLanguages(preferred []string) {
	a.mu.Lock()
	a.locales = append(slices.Clone(preferred), a.locales...)
	a.mu.Unlock()
	a.syncLanguage()
}

// loadLanguage loads the messages of the language the settings ask for, for App.say, and reports whether the language
// changed. It may run on any goroutine.
func (a *App) loadLanguage() bool {
	a.mu.Lock()
	locales := a.locales
	a.mu.Unlock()
	language := i18n.ResolveLanguage(a.workspace.Settings.Settings().Language, locales)
	if current := a.l10n.Load(); current != nil && current.Language == language {
		return false
	}
	messages := a.english
	if language != i18n.English {
		if loaded, err := readCatalogue(language); err == nil {
			messages = loaded
		}
	}
	a.l10n.Store(i18n.NewLocalizations(language, messages, a.english))
	return true
}

// syncLanguage loads the messages of the language the settings ask for, and shows them: the views say their texts again,
// and the window its title. It runs on the main thread.
func (a *App) syncLanguage() {
	a.loadLanguage()
	current := a.l10n.Load()
	if a.lang.Peek() == current {
		return
	}
	a.lang.Set(current)
	a.titleWindow()
}

// titleWindow names the window in the language of the interface.
func (a *App) titleWindow() {
	if win := a.window(); win != nil {
		win.SetTitle(a.say("appTitle"))
	}
}

// T returns the message key in the language of the user interface. The
// arguments are names and values in turns: T("homeSubtitle", "version", "1.0").
// It is the main thread's: a binding that calls it says its text again as the language
// changes. A goroutine says a message with say.
func (a *App) T(key string, pairs ...any) string {
	return a.lang.Get().T(key, i18n.Arguments(pairs...))
}

// say is T for any goroutine, of a message without arguments, which reads the language as it is and follows nothing.
func (a *App) say(key string) string {
	return a.l10n.Load().T(key, i18n.Arguments())
}

// announce tells the user that a task has finished, in a snack bar.
func (a *App) announce(task *state.VfoxTask) {
	a.post(func() {
		undo, undoable := a.undos[task]
		delete(a.undos, task)
		if task.Status() == state.TaskCancelled {
			return
		}
		failed := task.Status() == state.TaskFailed
		// What can be undone says so wherever the person is, as the way to undo it is there.
		if undoable && !failed {
			a.env.ShowSnackbar(undo())
			return
		}
		// The person who looks at the tasks sees how it ended there, and the dock says a failure where it shows.
		if a.shell.destination.Peek() == destTasks || failed && a.dockSays(task) {
			return
		}
		// What the snack bar says is what every interface says (pages.TaskInfo.Ended): the task by its title, with its environment on a
		// computer that has more than one, as done or failed, and for a failure what vfox said, on the line after.
		about := a.taskInfo(taskViewOf(task))
		about.Place = a.taskPlace(task.Environment)
		snack := kit.Snack{CloseLabel: a.T("actionClose"), Text: about.Ended(a.T), Kind: snackTask}
		// A machine that lists only its own environment names none in the message, over which the pages may show another one later:
		// it is named before the words then (elsewhere).
		if about.Place == "" {
			if model, ok := a.workspace.Model(task.Environment); ok {
				snack.Where = a.elsewhere(model)
			}
		}
		if failed {
			// Failures stay until the user dismisses them, so that they can be
			// read in full.
			snack.Persist, snack.Closable = true, true
			snack.Action = a.T("taskView")
			snack.OnAction = a.showTasks
		}
		a.env.ShowSnackbar(snack)
	})
}

// openURL opens a web address in the browser of the user.
func (a *App) openURL(address string) {
	if _, ok := webAddressOf(address); !ok {
		a.notify(a.T("openLinkRefused"))
		return
	}
	a.desktop.openURL(address)
}

// copy puts text on the clipboard.
func (a *App) copy(text string) { a.desktop.copy(text) }

// notify shows a short message in a snack bar. It runs on the main thread.
func (a *App) notify(text string) {
	a.env.ShowSnackbar(kit.Snack{Text: text})
}

// mustSee is notify for text that the person has to see, such as why an undo did nothing: what comes after it, as how a
// task ended, does not push it out.
func (a *App) mustSee(text string) {
	a.env.ShowSnackbar(kit.Snack{Text: text, Keep: true})
}

// notifyOf is notify of what was done in the environment of model, which is named while the pages show another one.
func (a *App) notifyOf(model *state.EnvModel, text string) {
	a.env.ShowSnackbar(kit.Snack{Text: text, Where: a.elsewhere(model)})
}

// mustSeeOf is mustSee of what was done in the environment of model, which is named while the pages show another one.
func (a *App) mustSeeOf(model *state.EnvModel, text string) {
	a.env.ShowSnackbar(kit.Snack{Text: text, Keep: true, Where: a.elsewhere(model)})
}
