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

package app

// The calls that change the computer. Each waits for the network, so the window
// runs it with Do and never calls it on the main thread. When the call succeeds,
// the resources that it can change are marked out of date, and the next read of
// each loads it again; the call's own error is returned, and a failed call changes
// no resource. A call that fails because the computer does not accept the phone
// ends the connection (see observeLocked), and the record stays saved.
//
// A call goes to the environment that the phone shows when it is made. An action that
// makes more than one call, such as the links of a selection, which the person may
// leave while the calls wait for the network, makes them with the calls that end in At
// (StartTaskAt, AddAndLinkAt, InstallProjectAt), which go to the place where the action
// was started, the computer and its environment (Place), or nowhere: they return
// ErrPlaceChanged. The screens make the calls of the actions of the shared pages
// (pages.Action) with them too.
//
// What an Undo reads and writes goes to the environment where the action was done, whichever the phone shows by then, as what was
// done there is taken back there (UndoTaskAt, UndoPlanAt, PutConfigAt, AddProjectAt, RestoreFindingAt, MarkNoticesAt,
// RestoreClearedAt, TaskAt, TaskAtAfterTaken, TasksAt, InventoryAt, AliasesAt and ProjectsAt). Only where the phone shows another
// computer by then is nothing sent, with ErrPlaceChanged (see callThere). What such a call changes in an environment that is not
// shown is read as that one is shown next.
//
// A change that the computer made and could not save the settings of (Unsaved) is returned as that error, for the window to say why, and marks
// what a change that succeeds marks. Such an answer holds no state: what a success would set to it is read again.
//
// What each call marks:
//
//	StartTask, StartTaskAt, UndoTaskAt, AddPlugin,
//	AddAndLink, AddAndLinkAt,
//	UploadPlugin              the list of tasks (the new task is in it)
//	CancelTask, RetryTask     the list, and that task and its log
//	ClearFinished             the list, and every task and log
//	RestoreClearedAt          the list, and every task and log
//	SetSearch                 the plugin's versions (every search) and profile
//	SetVariable               the plugin's profile
//	PutConfig, PutConfigAt,
//	DeleteConfig,
//	DeleteConfigAt            the inventory (its configuration)
//	PutSettings               the settings are set to the answer, and the inventory
//	                          and the doctor are marked (vfox's path can change them)
//	PutWeb                    the web state is set to the answer
//	StartEnvironment          the environments are set to the answer, and every
//	                          resource is marked when it is the chosen one
//	RefreshEnvironments       the environments are set to the answer
//	Detect                    what the plugin detects and the SDKs of the system,
//	                          even when the call fails
//	AddProject, AddProjectAt,
//	RemoveProject,
//	RemoveProjectAt           the projects are set to the answer
//	InstallProject,
//	InstallProjectAt          the list of tasks (the new tasks are in it)
//	InstallVfox               where installing vfox stands in its environment is
//	                          set to the answer, and marked (see service_install.go)
//	CheckVfox                 the inventory and the doctor, whether it fails or not
//	MarkNotices,
//	MarkNoticesAt             the notices are shown with the mark at once, and set to the
//	                          answer; a mark that fails is taken back and the notices are
//	                          marked (see service_notices.go)
//	WebPairing, Quit          nothing: they change no resource the phone keeps
//
// The answer of a call that is set is the state of the computer as of the moment that it made the change, and it is shown at
// once. Where two changes of the same resource are asked for at once, the answers may come the other way round, and the one that
// comes last may be the older: neither is set, and the resource is read again when the last has come, which says what the computer
// has (see endWrite). The computer says when it took a change, as the clock of the service shows it (ConfigTook, WebTook,
// SettingsTook): an answer that has a greater number (Resource.Answer) came after.
//
// The changes that the computer makes on its own, such as a task that finishes,
// come as events (see onEvent), not as the answer of a call.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/version-fox/vfox-plus/mygo/phone/remote"
)

// StartTask queues a task on the computer and returns it, in the environment that the
// phone shows when the call is made.
func (s *Service) StartTask(ctx context.Context, request remote.TaskRequest) (remote.Task, error) {
	return s.startTask(ctx, nil, request, s.change)
}

// StartTaskAt is StartTask for an action that was started at place, the computer and the
// environment that the phone showed then: the task goes there, or nowhere. Once the phone
// shows another place, it makes no request and returns ErrPlaceChanged. An action that
// makes more than one call, such as a loop of links, makes each of them at the place where
// it was started, which the person may leave while the calls wait for the network.
func (s *Service) StartTaskAt(ctx context.Context, place Place, request remote.TaskRequest) (remote.Task, error) {
	return s.startTask(ctx, &place, request, func(fn func(c *remote.Client) error) error { return s.changeIn(&place, fn) })
}

// UndoTaskAt queues the task that takes back what was done at place, in the environment of place, whichever the phone shows by then
// (see callThere).
func (s *Service) UndoTaskAt(ctx context.Context, place Place, request remote.TaskRequest) (remote.Task, error) {
	return s.startTask(ctx, &place, request, func(fn func(c *remote.Client) error) error { return s.changeThere(place, fn) })
}

// startTask is StartTask, StartTaskAt and UndoTaskAt: change makes the call, for place, or for where the phone shows now when there
// is none.
func (s *Service) startTask(ctx context.Context, place *Place, request remote.TaskRequest, change func(func(c *remote.Client) error) error) (remote.Task, error) {
	defer s.asks(place, request)()
	var task remote.Task
	err := change(func(c *remote.Client) (err error) {
		task, err = c.StartTask(ctx, request)
		return err
	})
	if err == nil {
		s.touch(func() { s.markTasksLocked(none) })
	}
	return task, err
}

// askedTask is a task that the phone has asked of the computer of place, which has not answered yet.
type askedTask struct {
	place   Place
	request remote.TaskRequest
}

// atLocked is place, or where the phone shows now when there is none. The caller holds s.mu.
func (s *Service) atLocked(place *Place) Place {
	if place != nil {
		return *place
	}
	return s.placeLocked()
}

// asks notes that request is asked of the computer at place, or where the phone shows now when there is none, until the
// returned function is called, as the computer has answered.
func (s *Service) asks(place *Place, request remote.TaskRequest) (answered func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	asked := &askedTask{place: s.atLocked(place), request: request}
	s.asking = append(s.asking, asked)
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.asking = slices.DeleteFunc(s.asking, func(a *askedTask) bool { return a == asked })
	}
}

// Asking are the tasks that the phone has asked of the computer at place which it has not answered yet, so that its list
// of tasks may not have them.
func (s *Service) Asking(place Place) []remote.TaskRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	var requests []remote.TaskRequest
	for _, asked := range s.asking {
		if asked.place == place {
			requests = append(requests, asked.request)
		}
	}
	return requests
}

// configKey is a key of the configuration of vfox at a place.
type configKey struct {
	place Place
	key   string
}

// writesConfig counts a change of key that is asked of the computer at place, or where the phone shows now when there is
// none.
func (s *Service) writesConfig(place *Place, key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.configWrites == nil {
		s.configWrites = map[configKey]int{}
	}
	s.configWrites[configKey{s.atLocked(place), key}]++
}

// ConfigWrites counts the changes of key that the phone has asked of the configuration of vfox at place, those that the
// computer has not answered yet among them. An Undo of a reset asks it, as such a change cannot be read before it is made.
func (s *Service) ConfigWrites(place Place, key string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.configWrites[configKey{place, key}]
}

// tick advances the clock of the service, which numbers the loads as they begin and the writes of the computer as it takes them,
// and returns its new reading. What a load answers has the number of the load, which is after every write that was taken before
// it began: it says the state after them. The caller holds s.mu.
func (s *Service) tick() uint64 {
	s.loads++
	return s.loads
}

// ConfigTook is the reading of the clock of the service when the computer last took a change of the configuration of vfox, which
// the inventory shows. An answer of the computer that comes with a greater number (Resource.Answer) says the state after it.
func (s *Service) ConfigTook() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.inventory.took
}

// WebTook is ConfigTook for how other devices connect, which Web shows.
func (s *Service) WebTook() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.web.took
}

// SettingsTook is ConfigTook for the settings of the application, which Settings shows.
func (s *Service) SettingsTook() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings.took
}

// TasksAt are the tasks of every environment of the computer of place, as it has them now (see TaskAt).
func (s *Service) TasksAt(ctx context.Context, place Place) ([]remote.Task, error) {
	var tasks []remote.Task
	err := s.callThere(place, func(c *remote.Client) (err error) {
		tasks, err = c.Tasks(ctx)
		return err
	})
	return tasks, err
}

// TaskAt is the task with id as the computer has it now, at place (see callThere). It, TasksAt, InventoryAt, AliasesAt and
// ProjectsAt read what an Undo checks before it writes, as the phone, and the computer itself, may not have heard yet of a
// change that was made elsewhere; what is shown is left as it is.
func (s *Service) TaskAt(ctx context.Context, place Place, id int) (remote.Task, error) {
	var task remote.Task
	err := s.callThere(place, func(c *remote.Client) (err error) {
		task, err = c.Task(ctx, id)
		return err
	})
	return task, err
}

// TaskAtAfterTaken returns a task after the computer has read what its command
// takes away, so an Undo cannot race the beginning of that command. An older
// server ignores the wait and answers without the taken fields.
func (s *Service) TaskAtAfterTaken(ctx context.Context, place Place, id int) (remote.Task, error) {
	var task remote.Task
	err := s.callThere(place, func(c *remote.Client) (err error) {
		task, err = c.TaskAfterTaken(ctx, id)
		return err
	})
	return task, err
}

// InventoryAt is the inventory of the environment of place (see TaskAt), with the sections that anew names read anew by the
// computer (remote.Client.Inventory): what was done outside of vfox+, as in a terminal, shows only then.
func (s *Service) InventoryAt(ctx context.Context, place Place, anew ...string) (remote.Inventory, error) {
	var inventory remote.Inventory
	err := s.callThere(place, func(c *remote.Client) (err error) {
		inventory, err = c.Inventory(ctx, anew...)
		return err
	})
	return inventory, err
}

// AliasesAt are the aliases of the plugin name (see TaskAt).
func (s *Service) AliasesAt(ctx context.Context, place Place, name string) ([]remote.VersionAlias, error) {
	var aliases []remote.VersionAlias
	err := s.callThere(place, func(c *remote.Client) (err error) {
		aliases, err = c.Aliases(ctx, name)
		return err
	})
	return aliases, err
}

// ProjectsAt are the projects of the environment of place, which the computer reads anew, as their .vfox.toml files change by
// hand, too (see TaskAt).
func (s *Service) ProjectsAt(ctx context.Context, place Place) (remote.Projects, error) {
	var projects remote.Projects
	err := s.callThere(place, func(c *remote.Client) (err error) {
		projects, err = c.ReloadProjects(ctx)
		return err
	})
	return projects, err
}

// InstallPathAt returns the directory that an installed version is in, in the environment of place (see StartTaskAt).
func (s *Service) InstallPathAt(ctx context.Context, place Place, name, version string) (string, error) {
	var path string
	err := s.callIn(&place, func(c *remote.Client) (err error) {
		path, err = c.InstallPath(ctx, name, version)
		return err
	})
	return path, err
}

// DirectoriesAt returns the include and lib folders of an installed version, in the environment of place, which a plugin
// that reports them says (see Profile.ReportsDirectories).
func (s *Service) DirectoriesAt(ctx context.Context, place Place, name, version string) (remote.Directories, error) {
	var directories remote.Directories
	err := s.callIn(&place, func(c *remote.Client) (err error) {
		directories, err = c.Directories(ctx, name, version)
		return err
	})
	return directories, err
}

// IgnoreFindingAt hides finding from the health of the environment of place (see StartTaskAt), and returns the rule that
// takes it back (see RestoreFindingAt). The health and the notices are read again.
func (s *Service) IgnoreFindingAt(ctx context.Context, place Place, finding remote.DoctorFinding) (string, error) {
	var rule string
	err := s.callIn(&place, func(c *remote.Client) (err error) {
		rule, err = c.IgnoreFinding(ctx, finding)
		return err
	})
	if made(err) {
		s.touch(s.markHealthLocked)
	}
	return rule, err
}

// RestoreFindingAt takes back what rule ignores in the environment of place (see callThere).
func (s *Service) RestoreFindingAt(ctx context.Context, place Place, rule string) error {
	err := s.callThere(place, func(c *remote.Client) error { return c.RestoreFinding(ctx, rule) })
	if made(err) {
		s.touch(s.markHealthLocked)
	}
	return err
}

// unanswered marks e, which a write that was ended (endWrite) changed with no answer that says its state, as one that the computer could not save
// (Unsaved): it is read again, and an answer that comes later than now is after the change. The caller holds s.mu.
func unanswered[T any](s *Service, e *entry[T]) {
	e.dirty = true
	e.took = s.tick()
}

// markHealthLocked marks the health of the environment and the notices that are made of it out of date. The caller holds
// s.mu.
func (s *Service) markHealthLocked() {
	s.doctors.mark(nil)
	s.journal.dirty = true
}

// CancelTask cancels the task with id.
func (s *Service) CancelTask(ctx context.Context, id int) error {
	err := s.call(func(c *remote.Client) error {
		return c.CancelTask(ctx, id)
	})
	if err == nil {
		s.touch(func() { s.markTasksLocked(only(id)) })
	}
	return err
}

// RetryTask runs the task with id again.
func (s *Service) RetryTask(ctx context.Context, id int) error {
	err := s.call(func(c *remote.Client) error {
		return c.RetryTask(ctx, id)
	})
	if err == nil {
		s.touch(func() { s.markTasksLocked(only(id)) })
	}
	return err
}

// RestoreClearedAt puts back the finished tasks that the clearing of the number forgot at the computer of place (see
// ClearFinished), and returns how many they are, none where tasks were cleared again since; every task is marked. The tasks of
// every environment are cleared and put back together, so that the environment that the phone shows does not matter.
func (s *Service) RestoreClearedAt(ctx context.Context, place Place, clearing int) (int, error) {
	var restored int
	err := s.callThere(place, func(c *remote.Client) (err error) {
		restored, err = c.RestoreCleared(ctx, clearing)
		return err
	})
	if err == nil {
		s.touch(func() { s.markTasksLocked(nil) })
	}
	return restored, err
}

// ClearFinished forgets the finished tasks, so that every task is marked, and returns the number of the clearing, which
// RestoreClearedAt takes back.
func (s *Service) ClearFinished(ctx context.Context) (int, error) {
	var clearing int
	err := s.call(func(c *remote.Client) (err error) {
		clearing, err = c.ClearFinished(ctx)
		return err
	})
	if err == nil {
		s.touch(func() { s.markTasksLocked(nil) })
	}
	return clearing, err
}

// AddPlugin adds a plugin from a source, and returns the task that adds it. Its
// alias is optional.
func (s *Service) AddPlugin(ctx context.Context, source, alias string) (remote.Task, error) {
	var task remote.Task
	err := s.change(func(c *remote.Client) (err error) {
		task, err = c.AddPlugin(ctx, source, alias)
		return err
	})
	if err == nil {
		s.touch(func() { s.markTasksLocked(none) })
	}
	return task, err
}

// AddAndLink adds the plugin of the registry, which the computer then links the
// installs as versions of, and returns the task that adds it. The computer links
// them once vfox has added the plugin, in tasks of their own, each under the next
// name that vfox takes where one is taken.
func (s *Service) AddAndLink(ctx context.Context, plugin string, links []remote.LinkedInstall) (remote.Task, error) {
	return s.addAndLink(ctx, nil, plugin, links)
}

// AddAndLinkAt is AddAndLink for an action that was started at place (see StartTaskAt).
func (s *Service) AddAndLinkAt(ctx context.Context, place Place, plugin string, links []remote.LinkedInstall) (remote.Task, error) {
	return s.addAndLink(ctx, &place, plugin, links)
}

// addAndLink is AddAndLink and AddAndLinkAt.
func (s *Service) addAndLink(ctx context.Context, place *Place, plugin string, links []remote.LinkedInstall) (remote.Task, error) {
	var task remote.Task
	err := s.changeIn(place, func(c *remote.Client) (err error) {
		task, err = c.AddAndLink(ctx, plugin, links)
		return err
	})
	if err == nil {
		s.touch(func() { s.markTasksLocked(none) })
	}
	return task, err
}

// UploadPlugin adds a plugin from a file of the phone, and returns the task that adds
// it. The file is a .zip archive or a .lua script, at most remote.MaxPluginFile bytes,
// and it is read as it is sent. A file that is neither, or is larger, is refused before
// anything is sent (KindNotPluginFile, KindFileTooLarge), and so is a file that cannot
// be read (KindFileUnreadable). The alias is optional.
func (s *Service) UploadPlugin(ctx context.Context, path, alias string) (remote.Task, error) {
	return s.uploadPlugin(ctx, nil, path, alias)
}

// UploadPluginAt is UploadPlugin for a file that was asked for at place (see StartTaskAt), which the person may have left while
// they chose it: the plugin is added where it was asked for, or nothing is sent.
func (s *Service) UploadPluginAt(ctx context.Context, place Place, path, alias string) (remote.Task, error) {
	return s.uploadPlugin(ctx, &place, path, alias)
}

// uploadPlugin is UploadPlugin and UploadPluginAt.
func (s *Service) uploadPlugin(ctx context.Context, place *Place, path, alias string) (remote.Task, error) {
	// The path is a copy that the picker of the system made in the app's cache, not text
	// that the user typed. Clean only normalises its spelling.
	file, err := os.Open(filepath.Clean(path))
	if err != nil {
		return remote.Task{}, fmt.Errorf("%w: %w", ErrFileUnreadable, err)
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return remote.Task{}, fmt.Errorf("%w: %w", ErrFileUnreadable, err)
	}
	// Anything but a file would fail while it is sent, and the failure of its reading would
	// look like the failure of the connection.
	if !info.Mode().IsRegular() {
		return remote.Task{}, fmt.Errorf("%w: %s is not a file", ErrFileUnreadable, filepath.Base(path))
	}
	var task remote.Task
	err = s.changeIn(place, func(c *remote.Client) (err error) {
		task, err = c.UploadPlugin(ctx, filepath.Base(path), file, info.Size(), alias)
		return err
	})
	if err == nil {
		s.touch(func() { s.markTasksLocked(none) })
	}
	return task, err
}

// SetSearch chooses what the plugin name lists. An empty value is the plugin's
// default.
func (s *Service) SetSearch(ctx context.Context, name, value string) error {
	err := s.call(func(c *remote.Client) error {
		return c.SetSearch(ctx, name, value)
	})
	if made(err) {
		s.touch(func() {
			s.versions.mark(func(key versionsKey) bool { return key.name == name })
			s.profiles.mark(func(key string) bool { return key == name })
			if e, ok := s.profiles.entries[name]; ok {
				e.took = s.tick()
			}
		})
	}
	return err
}

// ProfileTook is ConfigTook for the search choice of the plugin name, which its profile shows.
func (s *Service) ProfileTook(name string) uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e, ok := s.profiles.entries[name]; ok {
		return e.took
	}
	return 0
}

// SetVariable sets the environment variable key of the plugin name. An empty value
// takes it away.
func (s *Service) SetVariable(ctx context.Context, name, key, value string) error {
	err := s.call(func(c *remote.Client) error {
		return c.SetVariable(ctx, name, key, value)
	})
	if made(err) {
		s.touch(func() {
			s.profiles.mark(func(k string) bool { return k == name })
		})
	}
	return err
}

// PutConfig sets a key of the vfox configuration.
func (s *Service) PutConfig(ctx context.Context, key, value string) error {
	s.writesConfig(nil, key)
	err := s.change(func(c *remote.Client) error {
		return c.PutConfig(ctx, key, value)
	})
	if err == nil {
		s.touch(s.markConfigLocked)
	}
	return err
}

// PutConfigAt sets a key of the vfox configuration in the environment of place, whichever the phone shows by then (see
// callThere), as the Undo of a reset does.
func (s *Service) PutConfigAt(ctx context.Context, place Place, key, value string) error {
	s.writesConfig(&place, key)
	err := s.changeThere(place, func(c *remote.Client) error {
		return c.PutConfig(ctx, key, value)
	})
	if err == nil {
		s.touch(func() {
			if place == s.placeLocked() {
				s.markConfigLocked()
			}
		})
	}
	return err
}

// DeleteConfig resets a key of the vfox configuration to its default.
func (s *Service) DeleteConfig(ctx context.Context, key string) error {
	s.writesConfig(nil, key)
	err := s.change(func(c *remote.Client) error {
		return c.DeleteConfig(ctx, key)
	})
	if err == nil {
		s.touch(s.markConfigLocked)
	}
	return err
}

// DeleteConfigAt is DeleteConfig for a reset that was asked for at place (see StartTaskAt).
func (s *Service) DeleteConfigAt(ctx context.Context, place Place, key string) error {
	s.writesConfig(&place, key)
	err := s.changeIn(&place, func(c *remote.Client) error {
		return c.DeleteConfig(ctx, key)
	})
	if err == nil {
		s.touch(s.markConfigLocked)
	}
	return err
}

// markConfigLocked marks what shows the configuration of vfox out of date: the inventory, and where the versions are
// installed, which a setting of it may name. The caller holds s.mu.
func (s *Service) markConfigLocked() {
	s.inventory.dirty = true
	s.inventory.took = s.tick()
	s.storage.dirty = true
}

// PutSettings changes the settings that patch sets, and returns all of them.
func (s *Service) PutSettings(ctx context.Context, patch remote.SettingsPatch) (remote.AppSettings, error) {
	// The answer is of the environment that is chosen now, also where another one
	// is chosen while it comes.
	s.mu.Lock()
	target := s.settings
	target.beginWrite()
	s.mu.Unlock()
	var settings remote.AppSettings
	err := s.call(func(c *remote.Client) (err error) {
		settings, err = c.PutSettings(ctx, patch)
		return err
	})
	s.touch(func() {
		endWrite(s, target, err == nil, settings)
		if Unsaved(err) {
			unanswered(s, target)
		}
		if made(err) {
			s.inventory.dirty = true
			s.doctors.mark(nil)
		}
	})
	return settings, err
}

// PutWeb changes how other devices connect, and returns the new state. Another port,
// and turning other devices off, end every session of the computer, the phone's too:
// the phone then forgets its session, and must pair again.
func (s *Service) PutWeb(ctx context.Context, patch remote.WebPatch) (remote.WebState, error) {
	// The answer is of the computer that was asked, also where another one is paired while it comes.
	computer, target := s.webOfNow()
	begin(s, target)
	var state remote.WebState
	err := s.call(func(c *remote.Client) (err error) {
		state, err = c.PutWeb(ctx, patch)
		return err
	})
	if !made(err) {
		s.touch(func() { endWrite(s, target, false, state) })
		return state, err
	}
	// The computer answers a change that it could not save all the same before it ends the connections that the change ends.
	ends := (patch.Port != nil || patch.Remote != nil && !*patch.Remote) && s.Place().Computer == computer
	if ends {
		// A session that cannot be forgotten is refused by the computer when it is used. It is forgotten
		// under the lock that a renewal of the session saves it with, so that a renewal that ends after
		// this one cannot save the session again.
		s.storeMu.Lock()
		_ = s.sessions.Forget()
		s.storeMu.Unlock()
	}
	s.touch(func() {
		endWrite(s, target, err == nil, state)
		if Unsaved(err) {
			unanswered(s, target)
		}
		if ends && s.computer == computer {
			s.dropLocked(NeedsPairing, remote.ErrUnpaired)
		}
	})
	return state, err
}

// RefreshDevices marks the list of the paired devices out of date, so that the next read asks the computer for it again.
func (s *Service) RefreshDevices() {
	s.touch(func() { s.devices.dirty = true })
}

// RevokeDevice revokes the device with id, and the devices that it invited, and returns the IDs
// of those that ended. current is the ID of the device that the phone is, as the list of the devices
// says it; where it is among those that ended, the phone forgets its session and must pair again,
// as after a change of the port (PutWeb). The list of the devices is marked out of date whether
// the computer revoked it or not: the device may be gone already, and what the phone has is old then.
func (s *Service) RevokeDevice(ctx context.Context, id, current string) ([]string, error) {
	computer, _ := s.webOfNow()
	var revoked []string
	err := s.call(func(c *remote.Client) (err error) {
		revoked, err = c.RevokeDevice(ctx, id)
		return err
	})
	s.RefreshDevices()
	if err != nil {
		return nil, err
	}
	if current != "" && slices.Contains(revoked, current) && s.Place().Computer == computer {
		s.storeMu.Lock()
		_ = s.sessions.Forget()
		s.storeMu.Unlock()
		s.touch(func() {
			if s.computer == computer {
				s.dropLocked(NeedsPairing, remote.ErrUnpaired)
			}
		})
	}
	return revoked, nil
}

// WebPairing makes a pairing link and its QR code for another device. host names
// the address to use; empty lets the computer choose.
func (s *Service) WebPairing(ctx context.Context, host string) (remote.PairingCode, error) {
	var code remote.PairingCode
	err := s.call(func(c *remote.Client) (err error) {
		code, err = c.WebPairing(ctx, host)
		return err
	})
	return code, err
}

// webOfNow and environmentsOfNow are the computer that the phone shows now, with its resource of the settings of the connection
// or of the environments: where the answer to a call of that computer is put, also where another computer is paired while it
// comes, which a late answer is not shown for.
func (s *Service) webOfNow() (computer int, web *entry[remote.WebState]) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.computer, s.web
}

func (s *Service) environmentsOfNow() (computer int, environments *entry[remote.Environments]) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.computer, s.environments
}

// StartEnvironment starts the environment with id, which does not run.
func (s *Service) StartEnvironment(ctx context.Context, id string) error {
	// Connecting an SSH host can take minutes, while the computer waits for its password.
	computer, target := s.environmentsOfNow()
	begin(s, target)
	var listed remote.Environments
	err := s.call(func(c *remote.Client) (err error) {
		listed, err = c.StartEnvironment(ctx, id)
		return err
	})
	s.touch(func() {
		endWrite(s, target, err == nil, listed)
		if err == nil && computer == s.computer && id == s.selectedLocked() {
			s.markAllLocked()
		}
	})
	if err == nil {
		return nil
	}
	// The list says why an SSH host could not be connected to. A computer that was paired meanwhile has nothing to say of it.
	if s.Place().Computer != computer {
		return err
	}
	var now remote.Environments
	if s.call(func(c *remote.Client) (listErr error) {
		now, listErr = c.Environments(ctx)
		return listErr
	}) == nil {
		s.touch(func() { set(target, now) })
	}
	return err
}

// RefreshEnvironments has the computer look for the environments again.
func (s *Service) RefreshEnvironments(ctx context.Context) error {
	_, target := s.environmentsOfNow()
	begin(s, target)
	var listed remote.Environments
	err := s.call(func(c *remote.Client) (err error) {
		listed, err = c.RefreshEnvironments(ctx)
		return err
	})
	s.touch(func() { endWrite(s, target, err == nil, listed) })
	return err
}

// Quit ends the desktop application. The stream of the computer then breaks, and
// the phone shows the computer as unreachable.
func (s *Service) Quit(ctx context.Context) error {
	return s.call(func(c *remote.Client) error {
		return c.Quit(ctx)
	})
}

// AddProject adds the project in folder, one of those that the computer suggests.
// The list of the projects is the phone's own and changes nothing of vfox, so an
// environment whose vfox is outdated takes it.
func (s *Service) AddProject(ctx context.Context, folder string) error {
	return s.projectList(nil, func(c *remote.Client) (remote.Projects, error) {
		return c.AddProject(ctx, folder)
	})
}

// AddProjectAt puts the project in folder back in the environment of place, whichever the phone shows by then (see callThere), as
// the Undo of its removal does. The computer adds the folder of a project that was removed a moment ago, besides those that it
// suggests.
func (s *Service) AddProjectAt(ctx context.Context, place Place, folder string) error {
	s.mu.Lock()
	// The list that the phone keeps is that of the environment that it shows: the answer for another one is not for it.
	var target *entry[remote.Projects]
	if place == s.placeLocked() {
		target = s.projects
		target.beginWrite()
	}
	s.mu.Unlock()
	var listed remote.Projects
	err := s.callThere(place, func(c *remote.Client) (err error) {
		listed, err = c.AddProject(ctx, folder)
		return err
	})
	s.touch(func() {
		switch {
		case target != nil:
			endWrite(s, target, err == nil, listed)
			if Unsaved(err) {
				unanswered(s, target)
			}
		case made(err) && place == s.placeLocked():
			// The environment is shown again by now, maybe with the list of before the project came back.
			unanswered(s, s.projects)
		}
	})
	return err
}

// RemoveProject forgets a project that was added. Its files stay.
func (s *Service) RemoveProject(ctx context.Context, folder string) error {
	return s.projectList(nil, func(c *remote.Client) (remote.Projects, error) {
		return c.RemoveProject(ctx, folder)
	})
}

// RemoveProjectAt is RemoveProject for a removal that was asked for at place (see StartTaskAt).
func (s *Service) RemoveProjectAt(ctx context.Context, place Place, folder string) error {
	return s.projectList(&place, func(c *remote.Client) (remote.Projects, error) {
		return c.RemoveProject(ctx, folder)
	})
}

// projectList runs a call that changes which projects the chosen environment has,
// and sets the list to its answer, unless another environment was chosen while it
// ran. A call that was started at place goes there, or nowhere (see callIn).
func (s *Service) projectList(place *Place, fn func(c *remote.Client) (remote.Projects, error)) error {
	s.mu.Lock()
	target := s.projects
	target.beginWrite()
	s.mu.Unlock()
	var listed remote.Projects
	err := s.callIn(place, func(c *remote.Client) (err error) {
		listed, err = fn(c)
		return err
	})
	s.touch(func() {
		endWrite(s, target, err == nil, listed)
		if Unsaved(err) {
			unanswered(s, target)
		}
	})
	return err
}

// InstallProject queues the installation of the versions that the project in folder
// misses, and returns the tasks.
func (s *Service) InstallProject(ctx context.Context, folder string) ([]remote.Task, error) {
	return s.installProject(ctx, nil, folder)
}

// InstallProjectAt is InstallProject for an action that was started at place (see
// StartTaskAt): the folder is one of the environment of place, and the computer installs
// what the project there misses, or, once the phone shows another place, nothing.
func (s *Service) InstallProjectAt(ctx context.Context, place Place, folder string) ([]remote.Task, error) {
	return s.installProject(ctx, &place, folder)
}

// installProject is InstallProject and InstallProjectAt.
func (s *Service) installProject(ctx context.Context, place *Place, folder string) ([]remote.Task, error) {
	var tasks []remote.Task
	err := s.changeIn(place, func(c *remote.Client) (err error) {
		tasks, err = c.InstallProject(ctx, folder)
		return err
	})
	if err == nil {
		s.touch(func() { s.markTasksLocked(none) })
	}
	return tasks, err
}

// RefreshProjects marks the projects out of date, so that the next read has the
// computer ask vfox about them again.
func (s *Service) RefreshProjects() {
	s.touch(func() { s.projects.dirty, s.projectsAnew = true, true })
}

// RefreshShells has the computer look for the shells again at the next read.
func (s *Service) RefreshShells() {
	s.touch(func() { s.shells.dirty, s.shellsAnew = true, true })
}

// RescanSystem has the computer look for the SDKs of the system again at the next
// read.
func (s *Service) RescanSystem() {
	s.touch(func() { s.system.dirty, s.systemAnew = true, true })
}

// Detect has the computer look again with the plugin name, whose look failed, and
// waits for it. What the plugin finds and the SDKs of the system, which keep it, are
// marked out of date, whether it finds anything or fails again.
func (s *Service) Detect(ctx context.Context, name string) error {
	err := s.call(func(c *remote.Client) error {
		_, err := c.Detect(ctx, name)
		return err
	})
	s.touch(func() {
		s.system.dirty = true
		s.detections.mark(func(key string) bool { return key == name })
	})
	return err
}

// RefreshDoctor marks the health of vfox and of the installed SDKs out of date, so
// that the next read has the computer check it again.
func (s *Service) RefreshDoctor() {
	s.touch(func() { s.doctors.mark(nil) })
}

// CheckVfox has the computer check again the vfox of the chosen environment,
// which does not run, by asking once for its health, which the computer checks it
// for; the inventory and the health are read again. The error says that vfox
// still does not run. The reads of the health ask it of a vfox that runs only,
// since the computer tells of each check.
func (s *Service) CheckVfox(ctx context.Context) error {
	err := s.call(func(c *remote.Client) error {
		_, err := c.Doctor(ctx, "", "")
		return err
	})
	s.touch(func() {
		s.inventory.dirty = true
		s.doctors.mark(nil)
	})
	return err
}

// change runs a call that changes vfox of the chosen environment, which an
// outdated vfox cannot do: the phone says so itself, with ErrReadOnly, once the
// inventory has said that it is.
func (s *Service) change(fn func(c *remote.Client) error) error {
	return s.changeIn(nil, fn)
}

// changeIn is change for what was started at place, or, where place is nil, for the
// place that the phone shows when it is called (see callIn). The environment whose vfox is
// outdated is that of place, which the phone shows while it is not refused.
func (s *Service) changeIn(place *Place, fn func(c *remote.Client) error) error {
	s.mu.Lock()
	var left error
	if s.movedLocked(place) {
		left = leftBehind(*place, ErrPlaceChanged)
	}
	inventory, loaded := s.inventory.res.Value()
	s.mu.Unlock()
	switch {
	case left != nil:
		return left
	case loaded && inventory.Vfox.Availability == remote.AvailabilityOutdated:
		return ErrReadOnly
	}
	return s.callIn(place, fn)
}

// call runs fn with the connection of the phone, in the chosen environment, and
// then reads what the answer says about the connection. Without a paired computer
// nothing is sent, and the error says why there is none (unsentLocked).
func (s *Service) call(fn func(c *remote.Client) error) error {
	return s.callIn(nil, fn)
}

// callIn is call for what was started at place: where the phone shows another computer or
// another environment by the time of the call, nothing is sent and the error is
// ErrPlaceChanged, about place (see leftBehind). The connection that the call uses is the one
// of the place, chosen with the check under one lock, so that a person who switches meanwhile
// does not move it. A nil place is the place that the phone shows now.
func (s *Service) callIn(place *Place, fn func(c *remote.Client) error) error {
	s.mu.Lock()
	if s.movedLocked(place) {
		s.mu.Unlock()
		return leftBehind(*place, ErrPlaceChanged)
	}
	client, computer := s.client, s.computer
	var scoped *remote.Client
	var unsent error
	if client != nil {
		scoped = s.scopedLocked()
	} else {
		unsent = s.unsentLocked(place)
	}
	s.mu.Unlock()
	err := s.send(computer, client, scoped, unsent, fn)
	// A phone with no computer by now has left that of the place too, and sent nothing.
	if place != nil && place.Computer != computer {
		return leftBehind(*place, err)
	}
	return err
}

// callThere is call for an Undo of what was done at place: it goes to the environment of place, whichever the phone shows by then,
// as what was done there is taken back there. Where the phone shows another computer by the time of the call, nothing is sent and
// the error is ErrPlaceChanged, as the connection to the computer of the action is gone; with no computer, it says why there is
// none (unsentLocked).
func (s *Service) callThere(place Place, fn func(c *remote.Client) error) error {
	s.mu.Lock()
	client, computer := s.client, s.computer
	var scoped *remote.Client
	unsent := ErrPlaceChanged
	switch {
	case client == nil:
		unsent = s.unsentLocked(&place)
	case place.Computer == s.computer:
		scoped = client.In(place.Environment)
	}
	s.mu.Unlock()
	err := s.send(computer, client, scoped, unsent, fn)
	if place.Computer != computer {
		return leftBehind(place, err)
	}
	return err
}

// changeThere is change for an Undo of what was done at place (see callThere). Where the phone shows that environment and knows
// that its vfox is outdated, it refuses the change itself (ErrReadOnly); of another one it has no inventory, and the computer
// refuses it.
func (s *Service) changeThere(place Place, fn func(c *remote.Client) error) error {
	s.mu.Lock()
	shown := place == s.placeLocked()
	inventory, loaded := s.inventory.res.Value()
	s.mu.Unlock()
	if shown && loaded && inventory.Vfox.Availability == remote.AvailabilityOutdated {
		return ErrReadOnly
	}
	return s.callThere(place, fn)
}

// send runs fn with scoped, the connection of client, the one to computer, for the environment that a call goes to, and then reads
// what the answer says about the connection. Where the call may not be made, scoped is nil: nothing is sent, and the error is
// unsent, which says why.
func (s *Service) send(computer int, client, scoped *remote.Client, unsent error, fn func(c *remote.Client) error) error {
	if scoped == nil {
		return unsent
	}
	err := fn(scoped)
	s.mu.Lock()
	s.observeLocked(client, err)
	err = s.tagLocked(computer, err)
	s.mu.Unlock()
	s.notify()
	return err
}

// tagLocked is err, the failure of a request to computer, saying which computer that was (remote.EnvironmentError.Computer): where
// it was about one of its environments, and where the phone has another computer, or none, by now. The caller holds s.mu.
func (s *Service) tagLocked(computer int, err error) error {
	var about *remote.EnvironmentError
	switch {
	case errors.As(err, &about):
		about.Computer = computer
	case err != nil && s.computer != computer:
		return &remote.EnvironmentError{Computer: computer, Err: err}
	}
	return err
}

// leftBehind is err, why nothing was sent of what was asked at place, which the phone shows no longer: a screen names the
// environment of place before its words, and its computer where the phone has that one no longer (remote.EnvironmentError).
func leftBehind(place Place, err error) error {
	return &remote.EnvironmentError{Environment: place.Environment, Computer: place.Computer, Err: err}
}

// Unsent is why nothing more is sent of what was asked at place, which the phone shows no longer: ErrPlaceChanged, or, while the
// phone has no computer, what unsentLocked says.
func (s *Service) Unsent(place Place) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.client == nil {
		return s.unsentLocked(&place)
	}
	return ErrPlaceChanged
}

// unsentLocked is why nothing is sent, while the phone has no computer, of what was asked at place, nil for what was asked of no
// place. It was left undone (ErrPlaceChanged) where the person disconnected, or had left the computer of place before the phone
// lost another; where the computer let the phone go by itself, it is what that one did (remote.ErrUnpaired,
// remote.ErrCertificateChanged). The error names the computer that the phone lost last (remote.EnvironmentError). A phone that has
// lost none is unpaired. The caller holds s.mu.
func (s *Service) unsentLocked(place *Place) error {
	if s.lostComputer == 0 {
		return remote.ErrUnpaired
	}
	why := remote.ErrUnpaired
	switch {
	case s.state == Unpaired || place != nil && place.Computer < s.lostComputer:
		why = ErrPlaceChanged
	case s.state == CertificateChanged:
		why = remote.ErrCertificateChanged
	}
	return &remote.EnvironmentError{Computer: s.lostComputer, Err: why}
}

// movedLocked reports whether the phone shows another place than place, which is nil for
// none that must be kept to: then it never has. A phone with no computer has no place to
// leave, and its calls say why it has none (unsentLocked). The caller holds s.mu.
func (s *Service) movedLocked(place *Place) bool {
	return place != nil && s.client != nil && *place != s.placeLocked()
}

// touch runs mark with s.mu held, and asks the window for a frame.
func (s *Service) touch(mark func()) {
	s.mu.Lock()
	mark()
	s.mu.Unlock()
	s.notify()
}

// markTasksLocked marks the list of tasks, the pictures of the overview, and the
// tasks and logs whose ID match out of date. A nil match marks every one. The caller holds s.mu.
func (s *Service) markTasksLocked(match func(id int) bool) {
	s.tasks.dirty = true
	// The conveyor carries the installations, and the map shows what installs.
	s.pictures.dirty = true
	s.task.mark(match)
	s.logs.mark(match)
}

// none matches no task: the list alone is marked.
func none(int) bool { return false }

// only returns the match of the task with id.
func only(id int) func(int) bool {
	return func(key int) bool { return key == id }
}
