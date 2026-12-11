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
// What each call marks:
//
//	StartTask, StartTaskAt, AddPlugin,
//	AddAndLink, AddAndLinkAt,
//	UploadPlugin              the list of tasks (the new task is in it)
//	CancelTask, RetryTask     the list, and that task and its log
//	ClearFinished             the list, and every task and log
//	SetSearch                 the plugin's versions (every search) and profile
//	SetVariable               the plugin's profile
//	PutConfig, DeleteConfig   the inventory (its configuration)
//	PutSettings               the settings are set to the answer, and the inventory
//	                          and the doctor are marked (vfox's path can change them)
//	PutWeb                    the web state is set to the answer
//	StartEnvironment          the environments are set to the answer, and every
//	                          resource is marked when it is the chosen one
//	RefreshEnvironments       the environments are set to the answer
//	Detect                    what the plugin detects and the SDKs of the system,
//	                          even when the call fails
//	AddProject, RemoveProject the projects are set to the answer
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
// The changes that the computer makes on its own, such as a task that finishes,
// come as events (see onEvent), not as the answer of a call.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/version-fox/vfox-plus/mygo/phone/remote"
)

// StartTask queues a task on the computer and returns it, in the environment that the
// phone shows when the call is made.
func (s *Service) StartTask(ctx context.Context, request remote.TaskRequest) (remote.Task, error) {
	return s.startTask(ctx, nil, request)
}

// StartTaskAt is StartTask for an action that was started at place, the computer and the
// environment that the phone showed then: the task goes there, or nowhere. Once the phone
// shows another place, it makes no request and returns ErrPlaceChanged. An action that
// makes more than one call, such as a loop of links, makes each of them at the place where
// it was started, which the person may leave while the calls wait for the network.
func (s *Service) StartTaskAt(ctx context.Context, place Place, request remote.TaskRequest) (remote.Task, error) {
	return s.startTask(ctx, &place, request)
}

// startTask is StartTask and StartTaskAt: it makes the call at place, or where the phone
// shows now when there is none.
func (s *Service) startTask(ctx context.Context, place *Place, request remote.TaskRequest) (remote.Task, error) {
	var task remote.Task
	err := s.changeIn(place, func(c *remote.Client) (err error) {
		task, err = c.StartTask(ctx, request)
		return err
	})
	if err == nil {
		s.touch(func() { s.markTasksLocked(none) })
	}
	return task, err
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

// ClearFinished forgets the finished tasks, so that every task is marked.
func (s *Service) ClearFinished(ctx context.Context) error {
	err := s.call(func(c *remote.Client) error {
		return c.ClearFinished(ctx)
	})
	if err == nil {
		s.touch(func() { s.markTasksLocked(nil) })
	}
	return err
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
	err = s.change(func(c *remote.Client) (err error) {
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
	if err == nil {
		s.touch(func() {
			s.versions.mark(func(key versionsKey) bool { return key.name == name })
			s.profiles.mark(func(key string) bool { return key == name })
		})
	}
	return err
}

// SetVariable sets the environment variable key of the plugin name. An empty value
// takes it away.
func (s *Service) SetVariable(ctx context.Context, name, key, value string) error {
	err := s.call(func(c *remote.Client) error {
		return c.SetVariable(ctx, name, key, value)
	})
	if err == nil {
		s.touch(func() {
			s.profiles.mark(func(k string) bool { return k == name })
		})
	}
	return err
}

// PutConfig sets a key of the vfox configuration.
func (s *Service) PutConfig(ctx context.Context, key, value string) error {
	err := s.change(func(c *remote.Client) error {
		return c.PutConfig(ctx, key, value)
	})
	if err == nil {
		s.touch(func() { s.inventory.dirty = true })
	}
	return err
}

// DeleteConfig resets a key of the vfox configuration to its default.
func (s *Service) DeleteConfig(ctx context.Context, key string) error {
	err := s.change(func(c *remote.Client) error {
		return c.DeleteConfig(ctx, key)
	})
	if err == nil {
		s.touch(func() { s.inventory.dirty = true })
	}
	return err
}

// PutSettings changes the settings that patch sets, and returns all of them.
func (s *Service) PutSettings(ctx context.Context, patch remote.SettingsPatch) (remote.AppSettings, error) {
	// The answer is of the environment that is chosen now, also where another one
	// is chosen while it comes.
	s.mu.Lock()
	target := s.settings
	s.mu.Unlock()
	var settings remote.AppSettings
	err := s.call(func(c *remote.Client) (err error) {
		settings, err = c.PutSettings(ctx, patch)
		return err
	})
	if err == nil {
		s.touch(func() {
			set(target, settings)
			s.inventory.dirty = true
			s.doctors.mark(nil)
		})
	}
	return settings, err
}

// PutWeb changes how other devices connect, and returns the new state. Another port,
// and turning other devices off, end every session of the computer, the phone's too:
// the phone then forgets its session, and must pair again.
func (s *Service) PutWeb(ctx context.Context, patch remote.WebPatch) (remote.WebState, error) {
	computer := s.Place().Computer
	var state remote.WebState
	err := s.call(func(c *remote.Client) (err error) {
		state, err = c.PutWeb(ctx, patch)
		return err
	})
	if err != nil {
		return state, err
	}
	ends := (patch.Port != nil || patch.Remote != nil && !*patch.Remote) && s.Place().Computer == computer
	if ends {
		// A session that cannot be forgotten is refused by the computer when it is used.
		_ = s.sessions.Forget()
	}
	s.touch(func() {
		set(s.web, state)
		if ends && s.computer == computer {
			s.dropLocked(NeedsPairing, remote.ErrUnpaired)
		}
	})
	return state, nil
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

// StartEnvironment starts the environment with id, which does not run.
func (s *Service) StartEnvironment(ctx context.Context, id string) error {
	var listed remote.Environments
	err := s.call(func(c *remote.Client) (err error) {
		listed, err = c.StartEnvironment(ctx, id)
		return err
	})
	if err == nil {
		s.touch(func() {
			set(s.environments, listed)
			if id == s.selectedLocked() {
				s.markAllLocked()
			}
		})
		return nil
	}
	// The list says why an SSH host could not be connected to.
	var now remote.Environments
	if s.call(func(c *remote.Client) (listErr error) {
		now, listErr = c.Environments(ctx)
		return listErr
	}) == nil {
		s.touch(func() { set(s.environments, now) })
	}
	return err
}

// RefreshEnvironments has the computer look for the environments again.
func (s *Service) RefreshEnvironments(ctx context.Context) error {
	var listed remote.Environments
	err := s.call(func(c *remote.Client) (err error) {
		listed, err = c.RefreshEnvironments(ctx)
		return err
	})
	if err == nil {
		s.touch(func() { set(s.environments, listed) })
	}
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
	return s.addProject(ctx, nil, folder)
}

// AddProjectAt is AddProject for an action that was started at place, such as the undo of a removal, which the person may press once the
// phone shows another environment or computer: it adds nothing, and the error is ErrPlaceChanged, then. The computer adds the folder of a
// project that was removed a moment ago, besides those that it suggests.
func (s *Service) AddProjectAt(ctx context.Context, place Place, folder string) error {
	return s.addProject(ctx, &place, folder)
}

// addProject is AddProject and AddProjectAt.
func (s *Service) addProject(ctx context.Context, place *Place, folder string) error {
	return s.projectList(place, func(c *remote.Client) (remote.Projects, error) {
		return c.AddProject(ctx, folder)
	})
}

// RemoveProject forgets a project that was added. Its files stay.
func (s *Service) RemoveProject(ctx context.Context, folder string) error {
	return s.projectList(nil, func(c *remote.Client) (remote.Projects, error) {
		return c.RemoveProject(ctx, folder)
	})
}

// projectList runs a call that changes which projects the chosen environment has,
// and sets the list to its answer, unless another environment was chosen while it
// ran. A call that was started at place goes there, or nowhere (see callIn).
func (s *Service) projectList(place *Place, fn func(c *remote.Client) (remote.Projects, error)) error {
	s.mu.Lock()
	target := s.projects
	s.mu.Unlock()
	var listed remote.Projects
	err := s.callIn(place, func(c *remote.Client) (err error) {
		listed, err = fn(c)
		return err
	})
	if err == nil {
		s.touch(func() { set(target, listed) })
	}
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
	moved := s.movedLocked(place)
	inventory, loaded := s.inventory.res.Value()
	s.mu.Unlock()
	switch {
	case moved:
		return ErrPlaceChanged
	case loaded && inventory.Vfox.Availability == remote.AvailabilityOutdated:
		return ErrReadOnly
	}
	return s.callIn(place, fn)
}

// call runs fn with the connection of the phone, in the chosen environment, and
// then reads what the answer says about the connection. Without a paired computer
// it returns ErrUnpaired.
func (s *Service) call(fn func(c *remote.Client) error) error {
	return s.callIn(nil, fn)
}

// callIn is call for what was started at place: where the phone shows another computer or
// another environment by the time of the call, nothing is sent and the error is
// ErrPlaceChanged. The connection that the call uses is the one of the place, chosen with
// the check under one lock, so that a person who switches meanwhile does not move it. A
// nil place is the place that the phone shows now.
func (s *Service) callIn(place *Place, fn func(c *remote.Client) error) error {
	s.mu.Lock()
	client := s.client
	moved := s.movedLocked(place)
	var scoped *remote.Client
	if client != nil && !moved {
		scoped = s.scopedLocked()
	}
	s.mu.Unlock()
	switch {
	case client == nil:
		return remote.ErrUnpaired
	case moved:
		return ErrPlaceChanged
	}
	err := fn(scoped)
	s.mu.Lock()
	s.observeLocked(client, err)
	s.mu.Unlock()
	s.notify()
	return err
}

// movedLocked reports whether the phone shows another place than place, which is nil for
// none that must be kept to: then it never has. A phone with no computer has no place to
// leave, and its calls say that it is unpaired. The caller holds s.mu.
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
