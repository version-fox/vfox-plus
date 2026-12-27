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

// The state of the application as the window shows it. The views of mygo run once, and what they show follows signals and
// stores; the state of the application (package state) knows nothing of them, and tells its listeners that it changed, on any
// goroutine. The mirror is the bridge between the two: a store for each part of the state that the pages show, which the main
// thread brings up to date each time that the part tells of a change (App.post), reconciling the lists by the keys of their
// entries, so that a page follows only the parts that it shows, and the row of an entry only the entry. The mirror belongs to
// the window: the window's view makes it, with what the state is then, it listens while the window is open, and it goes with the
// window, so that a window that opens again starts from the state as it is then.

import (
	"slices"
	"sync/atomic"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/env"
	"github.com/version-fox/vfox-plus/mygo/core/notice"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/shells"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/pair"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// resource is what the window shows of an asynchronous resource of the state (state.AsyncResource): its value, once it has
// one, whether it loads, and why it failed.
type resource[T any] struct {
	Value   T
	Has     bool
	Loading bool
	Err     error
}

// resourceOf is r as it is now.
func resourceOf[T any](r *state.AsyncResource[T]) resource[T] {
	value, has := r.Value()
	return resource[T]{Value: value, Has: has, Loading: r.IsLoading(), Err: r.Error()}
}

// keepResource brings the store of r up to date with it.
func keepResource[T any](st *mui.Store[resource[T]], r *state.AsyncResource[T]) {
	st.Set(resourceOf(r))
}

// keepList brings the store of r, a resource of a list, up to date with it: the entries whose keys stay keep their place in
// the store, and wake their readers only where they changed.
func keepList[T any, K comparable](st *mui.Store[resource[[]T]], r *state.AsyncResource[[]T], key func(T) K) {
	fresh := resourceOf(r)
	st.Update(func(v *resource[[]T]) {
		mui.Reconcile(&v.Value, fresh.Value, key)
		v.Has, v.Loading, v.Err = fresh.Has, fresh.Loading, fresh.Err
	})
}

// part is a part of the mirror that the main thread reads again from the state as the state tells that it changed. A change
// that the state tells while a reading is on its way to the main thread needs no other: that reading reads it too.
type part struct {
	read    func()
	pending atomic.Bool
}

// request has the part read on the main thread, through post, unless that is asked already.
func (p *part) request(post func(func())) {
	if p.pending.CompareAndSwap(false, true) {
		post(func() {
			p.pending.Store(false)
			p.read()
		})
	}
}

// mirror is the state of the application as the window shows it.
type mirror struct {
	app *App
	// settings are the settings of the application.
	settings *mui.Store[settings.AppSettings]
	// web is the server for other devices.
	web *mui.Store[webView]
	// world is the workspace: the environments that discovery lists, and those that have a model.
	world *mui.Store[worldView]
	// tasks are the tasks of every environment, the newest first, as the queue lists them.
	tasks *mui.Store[[]taskView]
	// envs are the environments that have a model, by ID. The map is the main thread's.
	envs map[string]*envMirror
	// watched stops listening to each task that the tasks list.
	watched map[*state.VfoxTask]func()
	// all is the reading of the whole mirror, which the state asks for as it tells of a change.
	all *part
	// stops stop listening to the state.
	stops []func()
	gone  bool
}

// webView is what the window shows of the server for other devices.
type webView struct {
	Status  pair.Status
	Devices []pair.Device
}

// worldView is what the window shows of the workspace.
type worldView struct {
	// Environments are those that discovery lists, the machine of the application first.
	Environments []env.Info
	// Discovering says that discovery looks for them.
	Discovering bool
	// Models are the IDs of the environments that have a model, the machine of the application first: those that the mirror
	// has.
	Models []string
}

// taskView is what the window shows of a task.
type taskView struct {
	ID int
	// Task is the task, for what acts on it.
	Task        *state.VfoxTask
	Command     vfox.VfoxCommand
	Environment string
	Status      state.TaskStatus
	// Ended reports that the task is over: the process of one that was cancelled goes on until it has ended.
	Ended bool
	// Progress is how far its download has come, where HasProgress says that it said.
	Progress    float64
	HasProgress bool
	Stage       vfox.InstallStage
	// Error is what vfox said of its failure, and ErrorCode the code of its reason, where there is one (see state.VfoxTask.ErrorCode).
	Error     string
	ErrorCode string
	// Log is the output that it keeps, after Dropped lines that it dropped; LogFile is where it is whole.
	Log     []string
	Dropped int
	LogFile string
}

// taskViewOf reads task as it is now.
func taskViewOf(task *state.VfoxTask) taskView {
	view := taskView{
		ID: task.ID, Task: task, Command: task.Command, Environment: task.Environment, Status: task.Status(), Stage: task.Stage(),
	}
	_, view.Ended = task.FinishedAt()
	view.Progress, view.HasProgress = task.Progress()
	view.Error, _ = task.ErrorMessage()
	view.ErrorCode = task.ErrorCode()
	// The lines and the count of those dropped before them are read apart. One that was dropped between the two reads moves the
	// numbers of all the lines by one, so the pair is read again.
	for {
		dropped := task.DroppedLines()
		view.Log = task.Log()
		if task.DroppedLines() == dropped {
			view.Dropped = dropped
			break
		}
	}
	view.LogFile, _ = task.LogFile()
	return view
}

// taskID is the key of a task.
func taskID(task taskView) int { return task.ID }

// envMirror is the state of an environment as the window shows it: a store for each controller of its model.
type envMirror struct {
	model     *state.EnvModel
	vfox      *mui.Store[vfoxView]
	installed *mui.Store[resource[[]core.InstalledSdk]]
	registry  *mui.Store[resource[[]core.AvailablePlugin]]
	config    *mui.Store[configView]
	doctor    *mui.Store[resource[vfox.DoctorReport]]
	shells    *mui.Store[resource[shells.Detection]]
	system    *mui.Store[state.SystemSDKs]
	installer *mui.Store[state.InstallState]
	projects  *mui.Store[projectsView]
	notices   *mui.Store[noticesView]
	// movesEnded counts the moves of the installed versions that have ended, which the list of the tasks does not keep.
	movesEnded *mui.Store[int]
}

// vfoxView is what the window shows of vfox in an environment, and of the environment itself.
type vfoxView struct {
	// Info is what discovery said of the environment when the model was made, or last.
	Info         env.Info
	Availability state.VfoxAvailability
	Version      string
	HasVersion   bool
	Executable   string
	// HasExecutable says that vfox was found, and Custom that the person named it.
	HasExecutable, Custom bool
	Checking              bool
	Err                   error
	// Connected says that the environment was reached, and Browse that the paths of the machine of the application can be
	// found in it.
	Connected, Browse bool
	// Starting says that the environment is being started, or an SSH host connected to, and StartFailure why that failed last.
	Starting     bool
	StartFailure error
}

// configView is what the window shows of the configuration of vfox.
type configView struct {
	resource[[]core.ConfigEntry]
	// Saving are the keys that are being saved, and Lists those that hold a list.
	Saving map[string]bool
	Lists  map[string]bool
}

// projectsView is what the window shows of the projects of an environment.
type projectsView struct {
	// Projects are the projects that the person added, in their order.
	Projects []projectEntry
	// Suggestions are folders that look like projects.
	Suggestions []string
	// Groups are the groups of the projects.
	Groups []settings.ProjectGroup
}

// projectEntry is a project and what vfox says of it.
type projectEntry struct {
	Ref    state.ProjectRef
	Status resource[state.Project]
}

// projectPath is the key of a project.
func projectPath(entry projectEntry) string { return entry.Ref.Path }

// newMirror makes the mirror of the window, with the state as it is now, and has it follow the state. It runs on the main
// thread, as the window's view is made.
//
// Every part of the state that tells of a change has the whole mirror read again, once, on the main thread: some parts
// change without telling, as the path of vfox does with the settings that set it, and the window showed them as the next
// change read the state anew. The stores tell apart what changed, so that only the views that show it run again. The tasks
// tell of their progress and their output many times a second: each of them has only its own entry read again.
func newMirror(a *App) *mirror {
	m := &mirror{app: a, envs: map[string]*envMirror{}, watched: map[*state.VfoxTask]func(){}}
	m.all = &part{read: func() {
		if !m.gone {
			m.readAll()
		}
	}}
	w := a.workspace
	// Each part listens before it reads, so that a change made between the two is read again.
	m.follow(w.Settings)
	m.follow(a.web)
	m.follow(w)
	m.follow(w.Tasks)
	m.stops = append(m.stops, w.OnModel(func(*state.EnvModel) { m.all.request(a.post) }))
	m.settings = mui.NewStore(w.Settings.Settings())
	m.web = mui.NewStore(webViewOf(a.web))
	for _, model := range w.Models() {
		m.add(model)
	}
	m.world = mui.NewStore(m.worldNow())
	tasks := w.Tasks.Tasks()
	views := make([]taskView, len(tasks))
	for i, task := range tasks {
		views[i] = taskViewOf(task)
		m.watch(task)
	}
	m.tasks = mui.NewStore(views)
	return m
}

// follow has the mirror read again whenever l tells of a change.
func (m *mirror) follow(l state.Listenable) {
	m.stops = append(m.stops, l.AddListener(func() { m.all.request(m.app.post) }))
}

// readAll reads the whole mirror again.
func (m *mirror) readAll() {
	w := m.app.workspace
	m.settings.Set(w.Settings.Settings())
	m.web.Set(webViewOf(m.app.web))
	m.readWorld()
	m.readTasks()
	for _, e := range m.envs {
		e.read()
	}
}

// dispose stops following the state: the window goes.
func (m *mirror) dispose() {
	m.gone = true
	for _, stop := range m.stops {
		stop()
	}
	m.stops = nil
	for task, stop := range m.watched {
		stop()
		delete(m.watched, task)
	}
}

func webViewOf(web Web) webView {
	return webView{Status: web.Status(), Devices: web.Devices()}
}

// worldNow is the workspace as it is now.
func (m *mirror) worldNow() worldView {
	w := m.app.workspace
	view := worldView{Environments: w.Environments(), Discovering: w.Discovering()}
	for _, model := range w.Models() {
		view.Models = append(view.Models, model.ID())
	}
	return view
}

// readWorld brings the store of the workspace up to date.
func (m *mirror) readWorld() {
	// A model that the workspace made since is followed from now on.
	for _, model := range m.app.workspace.Models() {
		m.add(model)
	}
	now := m.worldNow()
	m.world.Update(func(v *worldView) {
		mui.Reconcile(&v.Environments, now.Environments, func(info env.Info) string { return info.ID })
		mui.Reconcile(&v.Models, now.Models, func(id string) string { return id })
		v.Discovering = now.Discovering
	})
}

// readTasks brings the list of the tasks up to date, and follows each of them.
func (m *mirror) readTasks() {
	tasks := m.app.workspace.Tasks.Tasks()
	present := make(map[*state.VfoxTask]bool, len(tasks))
	fresh := make([]taskView, len(tasks))
	for i, task := range tasks {
		present[task] = true
		fresh[i] = taskViewOf(task)
		m.watch(task)
	}
	for task, stop := range m.watched {
		if !present[task] {
			stop()
			delete(m.watched, task)
		}
	}
	m.tasks.Update(func(list *[]taskView) { mui.Reconcile(list, fresh, taskID) })
}

// watch follows a task of the list, which tells of its progress and its output.
func (m *mirror) watch(task *state.VfoxTask) {
	if _, ok := m.watched[task]; ok {
		return
	}
	p := &part{read: func() {
		if !m.gone {
			m.readTask(task)
		}
	}}
	m.watched[task] = task.AddListener(func() { p.request(m.app.post) })
}

// readTask brings one task of the list up to date.
func (m *mirror) readTask(task *state.VfoxTask) {
	i := slices.IndexFunc(m.tasks.Peek(), func(v taskView) bool { return v.Task == task })
	if i < 0 {
		return
	}
	fresh := taskViewOf(task)
	m.tasks.Update(func(list *[]taskView) { (*list)[i] = fresh })
}

// add mirrors the environment of model, unless it is mirrored already.
func (m *mirror) add(model *state.EnvModel) *envMirror {
	if e, ok := m.envs[model.ID()]; ok {
		return e
	}
	e := &envMirror{model: model}
	m.envs[model.ID()] = e
	for _, l := range []state.Listenable{
		model.Vfox, model.Installed, model.Registry, model.VfoxConfig, model.Doctor, model.Shells, model.System, model.Installer,
		model.Projects, model.Notices,
	} {
		m.follow(l)
	}
	e.vfox = mui.NewStore(vfoxViewOf(model))
	e.installed = mui.NewStore(resourceOf(model.Installed))
	e.registry = mui.NewStore(resourceOf(model.Registry))
	e.config = mui.NewStore(configViewOf(model.VfoxConfig))
	e.doctor = mui.NewStore(healthOf(model))
	e.shells = mui.NewStore(resourceOf(model.Shells))
	e.system = mui.NewStore(model.System.Snapshot())
	e.installer = mui.NewStore(model.Installer.State())
	e.projects = mui.NewStore(projectsViewOf(model.Projects))
	e.notices = mui.NewStore(noticesViewOf(model))
	e.movesEnded = mui.NewStore(model.Tasks.MovesEnded())
	return e
}

// read reads the mirror of the environment again.
func (e *envMirror) read() {
	model := e.model
	e.vfox.Set(vfoxViewOf(model))
	keepList(e.installed, model.Installed, sdkName)
	keepList(e.registry, model.Registry, pluginName)
	e.config.Set(configViewOf(model.VfoxConfig))
	keepHealth(e, model)
	keepResource(e.shells, model.Shells)
	e.system.Set(model.System.Snapshot())
	e.installer.Set(model.Installer.State())
	e.movesEnded.Set(model.Tasks.MovesEnded())
	fresh := projectsViewOf(model.Projects)
	e.projects.Update(func(v *projectsView) {
		mui.Reconcile(&v.Projects, fresh.Projects, projectPath)
		v.Suggestions = fresh.Suggestions
		v.Groups = fresh.Groups
	})
	e.keepNotices()
}

// keepNotices brings the store of the notices up to date: the notices whose IDs stay keep their place in it, and wake their
// readers only where they changed, so that the row of a notice follows only its notice. A mark that the person made reads
// them at once (App.markNotices), where the state would tell the mirror a frame later.
func (e *envMirror) keepNotices() {
	fresh := noticesViewOf(e.model)
	e.notices.Update(func(v *noticesView) {
		mui.Reconcile(&v.Snapshot.Notices, fresh.Snapshot.Notices, noticeID)
		v.Snapshot.Unread = fresh.Snapshot.Unread
		v.Loaded, v.Failed = fresh.Loaded, fresh.Failed
	})
}

// env is the mirror of the environment of model, which is made where there is none yet: on the main thread, out of the
// bindings of the views, as a handler or a view's body does.
func (m *mirror) env(model *state.EnvModel) *envMirror { return m.add(model) }

// existing is the mirror of the environment of id, nil where it has no model. A binding that calls it reads which models
// there are, and follows them.
func (m *mirror) existing(id string) *envMirror {
	if !slices.Contains(m.world.Get().Models, id) {
		return nil
	}
	return m.envs[id]
}

func sdkName(sdk core.InstalledSdk) string          { return sdk.Name }
func pluginName(plugin core.AvailablePlugin) string { return plugin.Name }

// vfoxViewOf reads vfox in the environment of model as it is now.
func vfoxViewOf(model *state.EnvModel) vfoxView {
	controller := model.Vfox
	view := vfoxView{
		Info: model.Info(), Availability: controller.Availability(), Custom: controller.IsCustomExecutable(),
		Checking: controller.Checking(), Err: controller.Error(), Connected: controller.Connection() != nil, Browse: canBrowse(model),
		Starting: model.Starting(), StartFailure: model.StartFailure(),
	}
	view.Version, view.HasVersion = controller.Version()
	view.Executable, view.HasExecutable = controller.Executable()
	return view
}

// configViewOf reads the configuration of vfox as it is now.
func configViewOf(config *state.VfoxConfigController) configView {
	view := configView{resource: resourceOf(config.AsyncResource), Saving: map[string]bool{}, Lists: map[string]bool{}}
	for _, entry := range view.Value {
		if config.IsSaving(entry.Key) {
			view.Saving[entry.Key] = true
		}
		if config.IsList(entry.Key) {
			view.Lists[entry.Key] = true
		}
	}
	for _, key := range configKeys {
		if config.IsSaving(key) {
			view.Saving[key] = true
		}
		if config.IsList(key) {
			view.Lists[key] = true
		}
	}
	return view
}

// valueFor is the value of key in the configuration, empty where it has none.
func (c configView) valueFor(key string) string {
	for _, entry := range c.Value {
		if entry.Key == key {
			return entry.Value
		}
	}
	return ""
}

// noticesView is what the window shows of the notices of an environment (docs/en/dev/ui-spec.md#notices): the snapshot of
// its journal, which the computer decided, and how far the sources that the notices are decided from have said what they
// hold. The notices are in process here, so there is no request to wait for, and no failure of one: what a person may wait
// for, and what may fail, is what the pages load.
type noticesView struct {
	Snapshot notice.Snapshot
	// Loaded says that every source of the notices has answered, with what it holds or with why it could not: a snapshot
	// without notices then says that nothing needs attention, and before that only that nobody has looked yet.
	Loaded bool
	// Failed says that a source could not be read, such as the health check of vfox: the notices that it would have said are
	// not known, which is not the same as there being none.
	Failed bool
}

// noticeID is the key of a notice.
func noticeID(n notice.Notice) string { return n.ID }

// noticesViewOf reads the notices of the environment of model as they are now.
func noticesViewOf(model *state.EnvModel) noticesView {
	view := noticesView{Snapshot: model.Notices.Snapshot()}
	view.Loaded, view.Failed = noticeSourcesOf(model)
	return view
}

// noticeSourcesOf says how far the sources of the notices of the environment of model have said what they hold: the projects
// that vfox is asked about, and, where vfox is ready to be asked, the SDKs of the system and the health check (what
// state.Notices reads of them: a source that has not said leaves its notices as they were, and one that failed does too). A
// vfox that cannot be asked has said nothing.
func noticeSourcesOf(model *state.EnvModel) (loaded, failed bool) {
	availability := model.Vfox.Availability()
	if !availability.Usable() {
		return false, false
	}
	pending := false
	for _, ref := range model.Projects.List() {
		status := model.Projects.Status(ref.Path)
		_, has := status.Value()
		switch {
		case status.Error() != nil:
			failed = true
		case status.IsLoading() || !has:
			pending = true
		}
	}
	if availability == state.VfoxReady {
		system := model.System.Snapshot()
		switch {
		case system.Err != nil:
			failed = true
		case system.Scanning || system.Wanted:
			pending = true
		}
		_, has := model.Doctor.Value()
		switch {
		case model.Doctor.Error() != nil:
			failed = true
		case model.Doctor.IsLoading() || !has:
			pending = true
		}
	}
	return !pending, failed
}

// projectsViewOf reads the projects as they are now.
func projectsViewOf(projects *state.ProjectsController) projectsView {
	var view projectsView
	for _, ref := range projects.List() {
		view.Projects = append(view.Projects, projectEntry{Ref: ref, Status: resourceOf(projects.Status(ref.Path))})
	}
	view.Suggestions = projects.Suggestions()
	view.Groups = projects.Groups()
	return view
}
