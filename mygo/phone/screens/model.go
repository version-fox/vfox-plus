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

// The bridge from the service of the computer to the views. The service is safe from
// any goroutine, and loads what is read of it, when it is due (app.Service); the views
// of mygo run once, and follow the signals and the stores of the main thread. The model
// holds those: the connection and the place of the service, the tab and the pages of
// the app, the tasks of the computer, and each resource that a view on show reads,
// which the view takes (source.use) for as long as it lasts. Root.sync brings the model
// up to the service and the app: the service asks for it from its goroutines as its
// state changes (Root.notify), through the Post of the window, so that it runs on the
// main thread, and the app as its methods change it (app.App.OnChange). A store changes
// only where its resource did, and only what reads that part runs again.

import (
	"reflect"
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/notice"
	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/pairing"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// source is a read of the service that views follow by its key, as Service.Profile is
// read by the name of a plugin: for each key that a view reads, the resource as the
// last sync read it, in a store of the main thread. A sync reads again only what the
// pages that show read: the router keeps the pages near the one shown, hidden, and those
// ask the computer for nothing, as a plugin that finds what it finds only while a page
// shows it (see pageScope).
type source[K comparable, T any] struct {
	read    func(K) app.Resource[T]
	entries map[K]*sourceEntry[T]
	// shows reports whether the page of a scope shows, and stale has the window sync
	// soon (Root.notify).
	shows func(scope any) bool
	stale func()
}

// sourceEntry is the resource of one key of a source, and the views that read it, by
// the scope that they are in (kit.Ctx.Scope).
type sourceEntry[T any] struct {
	store *ui.Store[app.Resource[T]]
	// last is the resource as the store holds it, which a sync compares the next read
	// with.
	last  app.Resource[T]
	users map[any]int
}

func newSource[K comparable, T any](read func(K) app.Resource[T]) *source[K, T] {
	return &source[K, T]{read: read, entries: map[K]*sourceEntry[T]{}, shows: func(any) bool { return true }}
}

// use returns the store of the resource of key, which sync keeps up with the service
// while the component, the branch or the watch that calls it lasts and its page shows.
// The first view of a key reads it, and the read loads a resource that is due, as every
// read of the service does.
func (s *source[K, T]) use(k kit.Ctx, key K) *ui.Store[app.Resource[T]] {
	e, ok := s.entries[key]
	switch {
	case !ok:
		read := s.read(key)
		e = &sourceEntry[T]{store: ui.NewStore(read), last: read, users: map[any]int{}}
		s.entries[key] = e
	case s.stale != nil && !reflect.DeepEqual(s.read(key), e.last):
		// The resource was kept for hidden pages only, which a sync passes by: the view
		// that comes has it as the service has it with the next sync, as the view is made
		// with the store, which only a sync writes.
		s.stale()
	}
	scope := k.Scope
	e.users[scope]++
	ui.OnCleanup(func() {
		if e.users[scope]--; e.users[scope] == 0 {
			delete(e.users, scope)
		}
		if len(e.users) == 0 && s.entries[key] == e {
			delete(s.entries, key)
		}
	})
	return e.store
}

// wanted is the key of a resource that a view follows, and whether it reads it.
type wanted[K comparable] struct {
	key K
	on  bool
}

// followIf is use for a key that changes, as a search, and that a view reads only while
// key reports so, as the health of a vfox that runs: it returns the resource of the key
// that key gives, which a binding that calls it follows. While key reports that the view
// reads nothing, the view asks the service for nothing, and the function returns the zero
// resource.
func (s *source[K, T]) followIf(k kit.Ctx, key func() (K, bool)) func() app.Resource[T] {
	current := ui.NewSignal[*ui.Store[app.Resource[T]]](nil)
	ui.Watch(func() wanted[K] {
		key, on := key()
		return wanted[K]{key: key, on: on}
	}, func(w, _ wanted[K]) {
		if !w.on {
			current.Set(nil)
			return
		}
		current.Set(s.use(k, w.key))
	})
	return func() app.Resource[T] {
		if st := current.Get(); st != nil {
			return st.Get()
		}
		var none app.Resource[T]
		return none
	}
}

// sync reads again each resource that a page that shows reads, which loads it where it
// is due, and gives its store the resource that changed. What only hidden pages read is
// passed by, but while the copy of it says that it loads: a copy that no sync brought up
// to the service would say so for as long as the pages stay hidden, whatever came of the
// load, and what a load makes move would go on moving under them, asking the window for
// a frame in each of its turns and painting nothing (the indicator of a pull of a tab
// spins while what the tab shows loads). A read of a resource that loads starts no load
// (app.load), so the pages that are hidden ask the computer for nothing more, but to read
// once again what was made stale while it loaded. What the computer says loads, as the
// shells that it looks for, is not followed here: what turns for it turns only while its
// page shows (Root.overviewTab).
func (s *source[K, T]) sync() {
	for key, e := range s.entries {
		if !s.shown(e) && !e.last.Loading() {
			continue
		}
		read := s.read(key)
		if reflect.DeepEqual(read, e.last) {
			continue
		}
		e.last = read
		e.store.Set(read)
	}
}

// shown reports whether a page that shows reads the entry.
func (s *source[K, T]) shown(e *sourceEntry[T]) bool {
	for scope := range e.users {
		if s.shows(scope) {
			return true
		}
	}
	return false
}

// pageScope is the page that the components of a kit.Ctx are on (kit.Ctx.Scope): the
// path that the router shows it at. Components without one, as those of a dialog, are
// of the window, which shows them.
type pageScope struct {
	path string
}

// one is the key of a source whose read takes none, as Service.Inventory.
type one = struct{}

// single makes the source of a read without a key.
func single[T any](read func() app.Resource[T]) *source[one, T] {
	return newSource(func(one) app.Resource[T] { return read() })
}

// doctorKey and versionsKey are the keys of the reads that take two names.
type doctorKey struct{ sdk, version string }

type versionsKey struct{ name, search string }

// sources are the reads of the service that the views follow.
type sources struct {
	inventory    *source[one, remote.Inventory]
	settings     *source[one, remote.AppSettings]
	web          *source[one, remote.WebState]
	devices      *source[one, []remote.Device]
	environments *source[one, remote.Environments]
	projects     *source[one, remote.Projects]
	scene        *source[one, scene.Scene]
	shells       *source[one, remote.Shells]
	system       *source[one, remote.System]
	notices      *source[one, notice.Snapshot]
	task         *source[int, remote.Task]
	taskLog      *source[int, string]
	doctor       *source[doctorKey, remote.DoctorReport]
	profile      *source[string, *remote.Profile]
	versions     *source[versionsKey, []remote.AvailableVersion]
	aliases      *source[string, []remote.VersionAlias]
	detection    *source[string, remote.Detection]
	info         *source[string, remote.PluginInfo]
	probe        *source[pairing.Link, app.Candidate]
	installer    *source[string, remote.Installer]
	storage      *source[one, remote.Storage]
	// canInstall is whether the computer installs vfox in an environment
	// (Service.CanInstallVfox), as a resource that is always loaded.
	canInstall *source[string, bool]
}

func newSources(service *app.Service, shows func(scope any) bool, stale func()) sources {
	s := sources{
		inventory:    single(service.Inventory),
		settings:     single(service.Settings),
		web:          single(service.Web),
		devices:      single(service.Devices),
		environments: single(service.Environments),
		projects:     single(service.Projects),
		scene:        single(service.Scene),
		shells:       single(service.Shells),
		system:       single(service.System),
		notices:      single(service.Notices),
		task:         newSource(service.Task),
		taskLog:      newSource(service.TaskLog),
		doctor: newSource(func(k doctorKey) app.Resource[remote.DoctorReport] {
			return service.Doctor(k.sdk, k.version)
		}),
		profile: newSource(service.Profile),
		versions: newSource(func(k versionsKey) app.Resource[[]remote.AvailableVersion] {
			return service.Versions(k.name, k.search)
		}),
		aliases:   newSource(service.Aliases),
		detection: newSource(service.Detection),
		info:      newSource(service.Info),
		probe:     newSource(service.Probe),
		installer: newSource(service.Installer),
		storage:   single(service.Storage),
		canInstall: newSource(func(environment string) app.Resource[bool] {
			var can app.Resource[bool]
			can.Succeed(service.CanInstallVfox(environment))
			return can
		}),
	}
	s.inventory.shows, s.settings.shows, s.web.shows, s.environments.shows = shows, shows, shows, shows
	s.projects.shows, s.scene.shows, s.shells.shows, s.system.shows = shows, shows, shows, shows
	s.notices.shows = shows
	s.task.shows, s.taskLog.shows, s.doctor.shows, s.profile.shows, s.versions.shows = shows, shows, shows, shows, shows
	s.aliases.shows, s.detection.shows, s.info.shows, s.probe.shows = shows, shows, shows, shows
	s.installer.shows, s.canInstall.shows, s.storage.shows, s.devices.shows = shows, shows, shows, shows
	s.inventory.stale, s.settings.stale, s.web.stale, s.environments.stale = stale, stale, stale, stale
	s.projects.stale, s.scene.stale, s.shells.stale, s.system.stale = stale, stale, stale, stale
	s.notices.stale = stale
	s.task.stale, s.taskLog.stale, s.doctor.stale, s.profile.stale, s.versions.stale = stale, stale, stale, stale, stale
	s.aliases.stale, s.detection.stale, s.info.stale, s.probe.stale = stale, stale, stale, stale
	s.installer.stale, s.canInstall.stale, s.storage.stale, s.devices.stale = stale, stale, stale, stale
	return s
}

// sync reads again what the views read of the service.
func (s sources) sync() {
	s.inventory.sync()
	s.settings.sync()
	s.web.sync()
	s.environments.sync()
	s.projects.sync()
	s.scene.sync()
	s.shells.sync()
	s.system.sync()
	s.notices.sync()
	s.task.sync()
	s.taskLog.sync()
	s.doctor.sync()
	s.profile.sync()
	s.versions.sync()
	s.aliases.sync()
	s.detection.sync()
	s.info.sync()
	s.probe.sync()
	s.installer.sync()
	s.canInstall.sync()
	s.storage.sync()
	s.devices.sync()
}

// taskState is the list of the tasks of the computer as the views show it. The window
// reads it whatever it shows, as it tells of every task that ends (Root.announceTasks).
type taskState struct {
	// Tasks are those of every environment, as the computer lists them, each kept by its
	// ID (ui.Reconcile).
	Tasks []remote.Task
	// Loaded says that the list has loaded, Loading that a load runs, and Err is the
	// error of the last load.
	Loaded, Loading bool
	Err             error
	// Computer is the computer that the tasks are of (app.Place.Computer).
	Computer int
	// Unseen are the IDs of the failed tasks whose failure the person has not seen
	// (Service.Unseen), in their order.
	Unseen []int
}

// taskID is the key of a task among those of the computer.
func taskID(task remote.Task) int { return task.ID }

// readTasks reads the tasks of the service, with whether the person has seen their
// failures.
func readTasks(service *app.Service) (app.Resource[[]remote.Task], int, []int) {
	res, computer := service.TasksOf()
	tasks, _ := res.Value()
	var unseen []int
	for _, task := range tasks {
		if service.Unseen(task) {
			unseen = append(unseen, task.ID)
		}
	}
	slices.Sort(unseen)
	return res, computer, unseen
}

// put gives the state the tasks that the service read, keeping the entries of the tasks
// that stay, and changes only what changed.
func (st *taskState) put(res app.Resource[[]remote.Task], computer int, unseen []int) {
	tasks, loaded := res.Value()
	if !reflect.DeepEqual(st.Tasks, tasks) && (len(st.Tasks) > 0 || len(tasks) > 0) {
		ui.Reconcile(&st.Tasks, tasks, taskID)
	}
	if st.Loaded != loaded || st.Loading != res.Loading() || !sameError(st.Err, res.Err()) || st.Computer != computer ||
		!slices.Equal(st.Unseen, unseen) {
		st.Loaded, st.Loading, st.Err, st.Computer, st.Unseen = loaded, res.Loading(), res.Err(), computer, unseen
	}
}

// resource is the list as a resource, for what reads it as the other resources.
func (st *taskState) resource() app.Resource[[]remote.Task] {
	var res app.Resource[[]remote.Task]
	if st.Loaded {
		res.Succeed(st.Tasks)
	}
	if st.Err != nil {
		res.Begin()
		res.Fail(st.Err)
	}
	if st.Loading {
		res.Begin()
	}
	return res
}

// sameError reports whether two errors say the same, which is what the views show of
// them.
func sameError(a, b error) bool {
	if a == nil || b == nil {
		return (a == nil) == (b == nil)
	}
	return a.Error() == b.Error()
}

// sameStatus reports whether two statuses of the connection show the same.
func sameStatus(a, b app.Status) bool {
	return a.Session == b.Session && a.Server == b.Server && sameError(a.Cause, b.Cause)
}

// shownPage is the page that the app shows above the tabs, and whether there is one.
type shownPage struct {
	page app.Page
	ok   bool
}
