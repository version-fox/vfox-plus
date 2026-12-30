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

// Package screens draws the phone app with the widgets of mygo's kit: the
// pairing page, the tabs and the pages above them. It shows the state of package
// app and of its Service, and it is the only package of the phone that depends on
// the user interface of mygo.
//
// Each kind of screen is in its own file: the tabs in the files named after them,
// the pages above the tabs in page_<kind>.go or in the files of their group (the
// plugin registry in plugins.go, the versions to download in sdk_available.go and
// the list of tasks in tasks.go), the dock of the tasks in dock.go, and the
// connection in pairing.go. Every screen is a method of Root, which holds the
// Service the screen reads, and the model that the views follow (model.go).
package screens

import (
	"context"
	"errors"
	"io/fs"
	"runtime/debug"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/assets"
	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/internal/programpages"
	"github.com/version-fox/vfox-plus/mygo/phone/pairing"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// compactWidth is the width in dp below which the bar of the tabs is at the
// bottom of the window, as it is on a phone.
const compactWidth = 600

// Root is the window of the phone app. It builds the screens for the state of the
// app and of its service, which it follows in the signals and the stores of its model
// (model.go), and keeps the state of the widgets that the model does not hold, such
// as the text of the pairing link.
type Root struct {
	app     *app.App
	service *app.Service
	router  *ui.Router
	env     *kit.Env

	// The model of the window, which only the main thread reads and writes (see sync):
	// the connection to the computer, the place that the phone shows, what the app
	// shows, the tasks of the computer, and the other resources that views read.
	status *ui.Signal[app.Status]
	place  *ui.Signal[app.Place]
	screen *ui.Signal[app.Screen]
	tab    *ui.Signal[app.Tab]
	top    *ui.Signal[shownPage]
	tasks  *ui.Store[taskState]
	src    sources
	// screenLanguage is the preference of the language of the screens, which the phone
	// keeps (see setLanguage).
	screenLanguage *ui.Signal[i18n.Preference]
	// linkText is the text of the field of the pairing link, which a deep link fills, and pairAsked how many times the dialog
	// that asks to trust a computer was asked for, which a dialog that is open asks about the link anew by.
	linkText  *ui.Signal[string]
	pairAsked *ui.Signal[int]
	// resumed is how many times the app came back from the background (Service.Resumes), which a dialog that asked the computer
	// for something in a call of its own, as the pairing dialog, asks again by where the going away cancelled the call.
	resumed *ui.Signal[int]
	// starting holds the environments that the phone asked the computer to start, and
	// that it has not answered about yet.
	starting *ui.Set[string]
	// portRefused is why the computer refused a port that the settings sent, which the
	// field of the port says.
	portRefused *ui.Signal[string]

	// seen is the session of the service that the App last copied; see sync.
	seen app.Session
	// quiet says that the strip says nothing yet of a connection that broke while the
	// phone was paired; see sessionStrip.
	quiet *ui.Signal[bool]
	// planPicked are the plugins that the registry picked for the plan, which are of the place that sync last saw, planPlace, as
	// another environment has another registry; planRuns the plans that the phone applied and whose tasks have not all ended,
	// which sync says the end of (announcePlans), also where the phone shows another environment of the computer by then
	// (followPlanPlace).
	planPicked *ui.Signal[string]
	planRuns   []planRun
	planPlace  app.Place
	// computer is the computer that the snack bars offer something of, such as to undo what was done there (followComputer), which
	// the phone paired under the name paired; left are those that the phone had before, by their count (app.Place), under whose
	// names what comes of them later is said.
	computer int
	paired   string
	left     map[int]leftComputer
	// known are the environments of that computer as they were last listed, by ID, which name one that is listed no longer (see
	// rememberEnvironments).
	known map[string]remote.Environment
	// quietEnds takes away the timer that ends the quiet of the break before.
	quietEnds func()
	// overview are the choices of how the overview shows.
	overview *overviewChoices
	// allNotices is whether the overview lists every notice that is new, not only the
	// first ones (pages.OverviewShown).
	allNotices *ui.Signal[bool]
	// markButtons are the buttons that mark a notice, by its page and ID, which the keyboard focus
	// goes to the one of the next notice as the one that was pressed leaves its list, and
	// noticesAll the button of the header of the overview that opens the page of them, where
	// the focus goes when the list is empty then. clock says what time it is for what the
	// notices say of how long ago they were. They are the main thread's.
	markButtons map[markKey]*focusHandle
	noticesAll  *focusHandle
	clock       func() time.Time
	// backs are the buttons of the way back of the pages above the tabs, by the path of the page.
	backs map[string]*focusHandle
	// terminalsAsked says that the person asked to see the shells on the overview,
	// which scrolls to them once (see overviewTerminals).
	terminalsAsked *ui.Signal[bool]

	// ctx is the context of the window that shows the screens, nil while none does.
	// Only the main thread uses it.
	ctx *ui.Context
	// syncing and again keep sync from running inside itself, as the changes that it
	// makes to the app tell it of them (see sync).
	syncing, again bool

	// mu guards post, queued, pending, said, refused, unconnected and the
	// outcomes of the calls, which the goroutines of the calls reach (see later and Do).
	mu sync.Mutex
	// post runs a function on the main thread of the window, nil while no window shows
	// the screens; queued holds what was asked to run there meanwhile.
	post   func(func())
	queued []func()
	// pending says that a sync is posted and has not run yet.
	pending bool
	// said holds the texts that calls say, such as that one did what it was asked or why the
	// computer refused it, which sync shows once (see say).
	said []saying
	// refused holds the links that the computer refused, which sync asks about one at
	// a time (see askRefused).
	refused []linkRefusal
	// unconnected holds the SSH hosts that a computer could not connect to when
	// the phone asked it to, which sync tells where no page does.
	unconnected []unconnectedHost

	// ssh is what the page of an SSH host keeps between its views.
	ssh sshPage

	// watch is the watch of the tasks that end, which sync announces on every screen.
	// Only the main thread uses it.
	watch taskWatch
	// docks are the rooms that the docks of the pages on show take at the bottom of the
	// window, which the snack bars stay above (see taskDock).
	docks map[*float32]float32

	// free returns to the system the memory that the app holds and does not use, and rest has it called once the
	// window has rested (see restAfterFrames). They are fields so that the tests count the calls.
	free func()
	rest *time.Timer

	// pickFile has the user choose a plugin file, and returns the path of a copy of it, or ""
	// when the user chose nothing. It blocks until the user answers, so it runs in the
	// background. It is a field so that the tests answer for the user; see pickPluginFile.
	pickFile func(ctx context.Context) (string, error)

	// openCamera makes the camera of the pairing page. It is a field so that the tests, which
	// have no camera, count what the screens do with one; see openSystemCamera.
	openCamera func(onCode func(string)) (pairCamera, error)
	// readCodes reads the QR codes of a photo or of a picture. It is a field so that the tests,
	// which run where the system has no reader, can give one.
	readCodes pairing.ReadCodes
	// camera is the pairing page whose camera is open, nil without one (see
	// releaseHiddenCamera). Only the main thread uses it.
	camera *pairReading
}

// New loads the icons of the interface, and assembles the app: a router, which
// shows the pages, the model, whose pages the history of the router follows, and
// the service of the computer, which reads the saved computer from the app's
// configuration directory. It does not connect: Service.Run does that. It returns
// an error when the icons cannot be loaded, or the configuration directory cannot
// be found.
func New() (*Root, error) {
	table, err := assets.Files.ReadFile("icons.json")
	if err != nil {
		return nil, err
	}
	icons, err := fs.Sub(assets.Files, "icons")
	if err != nil {
		return nil, err
	}
	if err := kit.LoadIcons(table, icons); err != nil {
		return nil, err
	}
	service, err := newService()
	if err != nil {
		return nil, err
	}
	// The window draws the bars of its pages itself, and does not ask for the system's
	// stack of screens (ui.Router.SystemStack): on Android that adds only Material's
	// toolbar over the pages, which it keeps over the tabs too, empty and 64 dp high,
	// though they draw their own heading. The back key and the predictive back gesture
	// of the system go back a page through the router either way.
	router := ui.NewRouter(app.RootPath)
	root := &Root{
		router: router, env: kit.NewEnv(kit.NewTheme(seedColor, false, false, 1)), service: service,
		pickFile: pickPluginFile, openCamera: openSystemCamera, readCodes: pairing.SystemReadCodes,
		free:  returnMemory,
		docks: map[*float32]float32{}, clock: time.Now,
	}
	root.env.Painting = root.restAfterFrames
	root.app = app.New(routerHistory{router: router})
	status := service.Status()
	root.seen = status.Session
	root.app.SetSession(root.seen)
	root.status = ui.NewSignalFunc(status, sameStatus)
	root.place = ui.NewSignal(service.Place())
	root.screen = ui.NewSignal(root.app.Screen())
	root.tab = ui.NewSignal(root.app.Tab())
	root.top = ui.NewSignal(shownPage{})
	root.tasks = ui.NewStore(taskState{})
	root.tasks.Update(func(st *taskState) { st.put(readTasks(service)) })
	root.src = newSources(service, root.shows, root.notify)
	root.screenLanguage = ui.NewSignal(loadUILanguage())
	root.linkText = ui.NewSignal("")
	root.pairAsked = ui.NewSignal(0)
	root.resumed = ui.NewSignal(service.Resumes())
	root.starting = ui.NewSet[string]()
	root.portRefused = ui.NewSignal("")
	root.quiet = ui.NewSignal(false)
	root.planPicked = ui.NewSignal("")
	root.planPlace = service.Place()
	root.computer, root.paired = root.planPlace.Computer, service.Status().Server.Name
	root.known = map[string]remote.Environment{}
	root.left = map[int]leftComputer{}
	root.allNotices = ui.NewSignal(false)
	root.markButtons = map[markKey]*focusHandle{}
	root.backs = map[string]*focusHandle{}
	root.terminalsAsked = ui.NewSignal(false)
	root.overview = newOverviewChoices()
	root.ssh = newSSHPage()
	root.app.OnChange(root.sync)
	service.SetNotify(root.notify)
	return root, nil
}

// App returns the state of the app, which the window shows.
func (r *Root) App() *app.App {
	return r.app
}

// Service returns the connection to the computer, and the data read from it. The
// window follows it through its model (see sync); the calls that change the computer
// must not be made on the main thread: they run with Service.Do.
func (r *Root) Service() *app.Service {
	return r.service
}

// restDelay is how long the window has to draw no frame before the app frees what drawing left behind.
var restDelay = 2 * time.Second

// returnMemory returns to the system what the app holds and does not use at rest: the memory that the frames left in
// the Go heap, which the runtime returns little of while the app rests, so that what loading the pages and drawing them
// grew the heap by stays resident, as on the desktop; and the pages of the program that the start read and the app does
// not read at rest (programpages), which are most of what the first screen holds (docs/en/dev/memory.md).
func returnMemory() {
	// The pages first: reading the mappings leaves some garbage in the heap, which the heap then returns with the rest.
	programpages.Release()
	debug.FreeOSMemory()
}

// restAfterFrames has the memory that the frames left returned to the system (returnMemory) once no frame has been
// painted for restDelay (kit.Env.Painting), such as the water of the map, or a frame of what changed.
func (r *Root) restAfterFrames() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.rest == nil {
		r.rest = time.AfterFunc(restDelay, r.free)
		return
	}
	r.rest.Reset(restDelay)
}

// later runs fn on the main thread of the window, where the signals of the model are
// written, from any goroutine; while no window shows the screens, as soon as one does.
// It returns at once.
func (r *Root) later(fn func()) {
	r.mu.Lock()
	post := r.post
	if post == nil {
		r.queued = append(r.queued, fn)
	}
	r.mu.Unlock()
	if post != nil {
		post(fn)
	}
}

// notify is told by the service that its state changed, from the goroutine that
// changed it: it has the window sync once, however many changes come before.
func (r *Root) notify() {
	r.mu.Lock()
	pending := r.pending
	r.pending = true
	r.mu.Unlock()
	if !pending {
		r.later(func() {
			r.mu.Lock()
			r.pending = false
			r.mu.Unlock()
			r.sync()
		})
	}
}

// attach has later run what it is asked on the main thread of the window of c, from
// now until the window goes, and what it was asked before.
func (r *Root) attach(c *ui.Context) {
	r.ctx = c
	r.mu.Lock()
	r.post = c.Post
	queued := r.queued
	r.queued = nil
	r.mu.Unlock()
	for _, fn := range queued {
		c.Post(fn)
	}
	// The window syncs as it first shows: what the service did meanwhile is news.
	c.Post(r.sync)
	ui.OnCleanup(func() {
		if r.ctx == c {
			r.ctx = nil
		}
		r.mu.Lock()
		r.post = nil
		r.mu.Unlock()
	})
}

// Do runs fn in the background, where it may call the service's methods that
// wait for the computer: fn must not touch the window. When fn succeeds, the message
// of done, a key of the i18n catalogs, is shown as a snack bar, unless done is "";
// when it fails, the error is shown as a notice of the service. Call Do from the
// main thread, in a click or a key handler; it returns at once.
func (r *Root) Do(fn func(ctx context.Context) error, done string) {
	asked := r.computerItself()
	r.service.Do(func(ctx context.Context) error {
		if err := fn(ctx); err != nil {
			return err
		}
		if done != "" {
			r.confirm(asked, once(done))
		}
		return nil
	})
}

// takeSaid returns the texts that calls say, oldest first, and forgets them.
func (r *Root) takeSaid() []saying {
	r.mu.Lock()
	defer r.mu.Unlock()
	said := r.said
	r.said = nil
	return said
}

// View makes the window, once: the theme that follows the system, the pairing page or
// the router of the tabs and the pages, which follow the app, and the dialogs and the
// snack bars over them.
func (r *Root) View() {
	r.window(func(k kit.Ctx) {
		ui.DynamicOn(r.screen.Get, func(screen app.Screen) {
			if screen == app.ScreenPairing {
				r.pairingScreen(k)
				return
			}
			r.router.View(func(route *ui.Route) {
				r.route(k, route)
			})
		})
	})
}

// window is the window of the screens around content: it follows the service, the
// theme, the size of the window and the back key, and shows the dialogs and the snack
// bars. content says its texts again in another language, in place (see tr).
func (r *Root) window(content func(k kit.Ctx)) {
	c := ui.Current()
	r.attach(c)
	r.followTheme(c)
	size := c.Size()
	ui.Watch(func() bool { return size.Get().Width < compactWidth }, func(compact, _ bool) { r.env.Compact.Set(compact) })
	// The history goes back by itself as the system's back gesture goes back a page, and
	// the pages of the app follow it.
	ui.Watch(r.router.Path, func(string, string) { r.app.Reconcile() })
	// The system's back key is taken where the App takes the back gesture: on a tab other
	// than the overview tab, with no page above the tabs (see app.App.TakesBack). Pages
	// take it through the router, and on the overview tab it is left to the system. A
	// dialog takes it itself.
	// Ctrl+K opens the command palette on a phone with a keyboard attached, as it does on the desktop.
	ui.Shortcut(paletteMods, paletteKeyCode, r.OpenPalette)
	ui.Show(r.takesBack, func() {
		ui.Shortcut(0, ui.KeyBack, func() { r.app.Back() })
	})
	// A link that the computer refused waits for the dialogs to close (see askRefused).
	ui.Watch(r.env.HasDialog, func(open, _ bool) {
		if !open {
			r.askRefused(r.env)
		}
	})
	r.env.Window(func() {
		content(kit.Ctx{Env: r.env})
	})
}

// takesBack reports whether the app takes the system's back key, which a binding
// follows.
func (r *Root) takesBack() bool {
	top := r.top.Get()
	return !top.ok && r.screen.Get() == app.ScreenTabs && r.tab.Get() != app.TabOverview
}

// sync brings the model of the window up to the service and the app, on the main
// thread. The session of the App is copied from the service when the service's
// session changes, so a session that the App was given otherwise is kept until then.
// The failures of tasks are seen while the list of tasks or one of its pages is shown.
// The notices of the calls that ran in the background are shown as snack bars, once
// each, and so are the messages of the tasks that end.
func (r *Root) sync() {
	if r.syncing {
		r.again = true
		return
	}
	r.syncing = true
	defer func() { r.syncing = false }()
	for {
		r.again = false
		r.syncOnce()
		if !r.again {
			return
		}
	}
}

// syncOnce is one pass of sync.
func (r *Root) syncOnce() {
	status := r.service.Status()
	if session := status.Session; session != r.seen {
		quiet := r.seen == app.Paired && session == app.Unreachable && r.ctx != nil
		r.quiet.Set(quiet)
		// The time that an earlier break had is over with it: each break has the whole of it.
		if r.quietEnds != nil {
			r.quietEnds()
			r.quietEnds = nil
		}
		if quiet {
			r.quietEnds = r.ctx.After(unreachableGrace, func() { r.quiet.Set(false) })
		}
		r.seen = session
		r.app.SetSession(session)
	}
	r.status.Set(status)
	r.place.Set(r.service.Place())
	r.resumed.Set(r.service.Resumes())
	r.screen.Set(r.app.Screen())
	r.tab.Set(r.app.Tab())
	page, ok := r.app.Top()
	r.top.Set(shownPage{page: page, ok: ok})
	r.leaveAGoneEnvironment()
	r.followPlanPlace(r.place.Peek())
	r.followComputer(r.place.Peek())
	r.rememberEnvironments()
	// The shells that the person asked to see are those of the overview of the
	// computer.
	if r.app.Tab() != app.TabOverview || r.service.Selected() != remote.LocalEnvironment {
		r.terminalsAsked.Set(false)
	}
	if ok && showsTasks(page.Kind) {
		r.service.SeeFailures()
	}
	r.syncTasks()
	r.src.sync()
	for _, notice := range r.service.TakeNotices() {
		if text := failureText(notice); text != "" {
			// A change that could not be saved is to be seen: what comes after it, as the offer to undo it, does not push it out.
			r.env.ShowSnackbar(kit.Snack{Text: text, Keep: app.Unsaved(notice.Err), Where: r.failedIn(notice.Err)})
		}
	}
	for _, said := range r.takeSaid() {
		snack := kit.Snack{Text: said.text, Keep: said.keep}
		switch {
		case said.confirms:
			snack.Where = r.onceLeft(said.at)
		case said.at != (app.Place{}):
			snack.Where = r.elsewhereAt(said.at)
		}
		r.env.ShowSnackbar(snack)
	}
	r.askRefused(r.env)
	r.tellUnconnected()
	// The tasks that ended are announced on every screen, as the web announces them on
	// every page, so the watch is read here and not on the list of tasks only.
	r.announceTasks()
}

// failureText is what the snack bar of a call that failed in the background says: why the computer refused it or failed, in
// the words of the phone where it gives a code and in its own otherwise, and else what the kind of the failure says; "" for
// nothing to say. A computer that has no such route, as one with an older vfox+, says no more than the kind does, and a
// connection that ended says that it did.
func failureText(notice app.Notice) string {
	var api *remote.APIError
	if errors.As(notice.Err, &api) {
		if key, args, said := i18n.RefusalMessage(api.Code, api.Params); said {
			return once(key, args...)
		}
		switch notice.Kind {
		case app.KindUnavailable, app.KindRejected, app.KindServer, app.KindOther:
			if api.Message != "" {
				return api.Message
			}
		}
	}
	return noticeTextBy(once, notice.Kind)
}

// noticeText is the message of a notice of the service, which a binding follows, or ""
// for a notice that shows nothing: a call that the app's suspension cancelled.
func noticeText(kind app.Kind) string { return noticeTextBy(tr, kind) }

// noticeTextBy is noticeText said with say.
func noticeTextBy(say sayer, kind app.Kind) string {
	switch kind {
	case app.KindNotLink:
		return say("phoneErrNotLink")
	case app.KindNotPluginFile:
		return say("phoneErrNotPluginFile")
	case app.KindFileTooLarge:
		return say("phoneErrFileTooLarge")
	case app.KindFileUnreadable:
		return say("phoneErrFileUnreadable")
	case app.KindPairingRefused:
		return say("phoneErrPairingRefused")
	case app.KindUnpaired:
		return say("phoneErrUnpaired")
	case app.KindCertificateChanged:
		return say("phoneErrCertificateChanged")
	case app.KindUnreachable:
		return say("phoneErrUnreachable")
	case app.KindUnavailable:
		return say("phoneErrUnavailable")
	case app.KindNotFound:
		return say("phoneErrNotFound")
	case app.KindRejected:
		return say("phoneErrRejected")
	case app.KindServer:
		return say("phoneErrServer")
	case app.KindReadOnly:
		return say("phoneErrReadOnly")
	case app.KindPlaceChanged:
		return say("phoneErrPlaceChanged")
	case app.KindOther:
		return say("phoneErrOther")
	}
	return ""
}

// shows reports whether the page of scope shows (see pageScope): it is the page of the
// router, or no page at all.
func (r *Root) shows(scope any) bool {
	page, ok := scope.(*pageScope)
	return !ok || page == nil || ui.Untrack(r.router.Path) == page.path
}

// showing is shows for a binding, which follows the router by it and so runs again as
// another page comes to show in place of that of scope, or goes.
func (r *Root) showing(scope any) bool {
	page, ok := scope.(*pageScope)
	return !ok || page == nil || r.router.Path() == page.path
}

// route makes the page of one route of the router, once, as the router first shows
// it: the tabs at the root, and the page of its path above them. Its components are in
// the scope of its page.
func (r *Root) route(k kit.Ctx, route *ui.Route) {
	k.Scope = &pageScope{path: route.Path()}
	page, ok := app.ParsePage(route.Path())
	if !ok {
		r.tabShell(k)
		return
	}
	// The router announces the title to a screen reader as the page shows.
	route.Title(func() string { return pageTitle(page) })
	r.pageScreen(k, page)
}

// tabSide tells where the tab that is shown now lies along the bar, from the one shown before it: -1 on the side of the start
// of the bar, 1 on the side of its end, 0 where it is the same tab (the first one that is shown). The view of a tab slides in from
// that side (kit.SharedAxisX), as the bar moves from one destination to the next; first is the tab shown as the view is made,
// and now gives the tab shown, which tabSide reads as a view is made for it, once.
func tabSide(first app.Tab, now func() app.Tab) func() float32 {
	last := first
	return func() float32 {
		tab := now()
		side := float32(0)
		switch {
		case tabIndex(tab) > tabIndex(last):
			side = 1
		case tabIndex(tab) < tabIndex(last):
			side = -1
		}
		last = tab
		return side
	}
}

// tabIndex is where a tab is in the bar, from its start.
func tabIndex(tab app.Tab) int {
	for i, t := range app.Tabs() {
		if t == tab {
			return i
		}
	}
	return -1
}

// tabShell is the root of the router: the page of the tab shown, above the dock of
// the tasks and the bar of the tabs. The route of the tabs has no title, so the page
// has its name, which is the tab's, for a screen reader.
func (r *Root) tabShell(k kit.Ctx) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Label(func() string { return tabTitle(r.tab.Get()) }).Children(func() {
		// The connection's state (checking, or not answering) is shown above the tabs.
		r.sessionStrip(k)
		// The tabs are of the chosen environment, which the strip above them names.
		view := r.environments(k)
		r.environmentStrip(k, view)
		// What is new is told on the tab of the overview, whichever tab is shown.
		notices := r.src.notices.use(k, one{})
		unread := func() int {
			snapshot, _ := notices.Get().Value()
			return pages.BadgeCount(snapshot)
		}
		environment := func() string { return view().chosen.ID }
		// Another environment is another set of tabs, which rise into their place; another tab of the same environment is a step
		// along the bar, which slides in from the side that it is on (tabSide).
		kit.SwitchView(k, kit.FadeThrough, nil, environment, func(string) {
			kit.SwitchView(k, kit.SharedAxisX, tabSide(r.tab.Peek(), r.tab.Get), r.tab.Get, func(tab app.Tab) {
				// The overview says so itself, beside the tasks of every environment, and the
				// settings stay, where another executable of vfox can be named.
				if tab == app.TabOverview || tab == app.TabSettings {
					r.tabPage(k, tab)
					return
				}
				r.unlessUnavailable(k, func() string { return tabTitle(tab) }, view, func() { r.tabPage(k, tab) })
			}).Style(s.Grow(1), s.Shrink(1))
		}).Style(s.Grow(1), s.Shrink(1))
		r.taskDock(k, func() bool { return tabHasDock(r.tab.Get()) }, 8)
		kit.NavBar(k, func() kit.NavBarSpec {
			return kit.NavBarSpec{
				ID:           "tabs",
				Destinations: destinations(unread()),
				Selected:     int(r.tab.Get()),
				OnSelect: func(index int) {
					r.app.SelectTab(app.Tabs()[index])
				},
			}
		})
	})
}

// seedColor is the seed of the colour scheme: the brand colour of the desktop and
// of the web interface, from which the web's light primary colour, #88521C, is
// generated.
const seedColor uint32 = 0xFFF28C1B

// look is what the themes depend on; they are made again when it changes.
type look struct {
	reduced   bool
	textScale float32
}

// followTheme gives the window the themes of the app. Its colours follow the system's
// light or dark appearance (kit.Env.SetThemes), and its text size and motion follow the
// system's preferences.
func (r *Root) followTheme(c *ui.Context) {
	ui.Watch(func() look {
		prefs := c.Preferences()
		return look{reduced: prefs.ReduceMotion, textScale: prefs.TextScale}
	}, func(l, _ look) {
		r.env.SetThemes(kit.NewTheme(seedColor, false, l.reduced, l.textScale), kit.NewTheme(seedColor, true, l.reduced, l.textScale))
	})
}
