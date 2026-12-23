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

// The groups of the projects of an environment: projects that the user keeps on the
// same versions. Changing a version of a group uses it in each project of the group
// (`vfox use --project`), as one task for each, which the person can cancel and undo
// (see docs/en/dev/ui-spec.md#groups-of-projects).

package state

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
)

// MaxGroupName is the longest name of a group, in characters.
const MaxGroupName = 48

// The reasons that a group cannot be changed.
var (
	// ErrGroupNameEmpty reports a name without a character.
	ErrGroupNameEmpty = errors.New("a group needs a name")
	// ErrGroupNameLong reports a name of more than MaxGroupName characters.
	ErrGroupNameLong = errors.New("the name of the group is too long")
	// ErrGroupNameTaken reports a name that another group has.
	ErrGroupNameTaken = errors.New("another group has this name")
	// ErrNoGroup reports a group that is not there.
	ErrNoGroup = errors.New("there is no such group")
)

// GroupProblem is why a project cannot take a version from its group.
type GroupProblem string

// The problems of the members of a group.
const (
	// GroupMemberOK is no problem.
	GroupMemberOK GroupProblem = ""
	// GroupMemberMissing is a folder that is not there.
	GroupMemberMissing GroupProblem = "missing"
	// GroupMemberReadOnly is a folder, or the project file in it, that the application may not change.
	GroupMemberReadOnly GroupProblem = "readonly"
)

// Groups returns the groups of the environment, in the order the user made them.
func (m *EnvModel) Groups() []settings.ProjectGroup {
	return settings.CloneGroups(m.Preference().Groups)
}

// GroupNamed returns the group called name.
func (m *EnvModel) GroupNamed(name string) (settings.ProjectGroup, bool) {
	groups := m.Preference().Groups
	if index := settings.GroupNamed(groups, name); index >= 0 {
		return groups[index].Clone(), true
	}
	return settings.ProjectGroup{}, false
}

// GroupOf returns the group that holds the project in folder.
func (m *EnvModel) GroupOf(folder string) (settings.ProjectGroup, bool) {
	groups := m.Preference().Groups
	if index := settings.GroupOf(groups, folder); index >= 0 {
		return groups[index].Clone(), true
	}
	return settings.ProjectGroup{}, false
}

// ValidGroupName checks name as the name of a group, other than the group called
// except, which may keep its own: nil where it is one.
func (m *EnvModel) ValidGroupName(name, except string) error {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return ErrGroupNameEmpty
	case utf8.RuneCountInString(name) > MaxGroupName:
		return ErrGroupNameLong
	}
	groups := m.Preference().Groups
	if index := settings.GroupNamed(groups, name); index >= 0 && !strings.EqualFold(groups[index].Name, except) {
		return ErrGroupNameTaken
	}
	return nil
}

// changeGroups applies change to a copy of the groups of the environment and saves
// them, unless change fails.
func (m *EnvModel) changeGroups(change func(groups []settings.ProjectGroup) ([]settings.ProjectGroup, error)) error {
	var failure error
	m.UpdatePreference(func(current settings.EnvironmentSettings) settings.EnvironmentSettings {
		groups, err := change(settings.CloneGroups(current.Groups))
		if err != nil {
			failure = err
			return current
		}
		current.Groups = groups
		return current
	})
	if failure == nil {
		m.Projects.NotifyListeners()
	}
	return failure
}

// CreateGroup makes the group called name, without projects.
func (m *EnvModel) CreateGroup(name string) error {
	name = strings.TrimSpace(name)
	if err := m.ValidGroupName(name, ""); err != nil {
		return err
	}
	return m.changeGroups(func(groups []settings.ProjectGroup) ([]settings.ProjectGroup, error) {
		return append(groups, settings.ProjectGroup{Name: name}), nil
	})
}

// RenameGroup gives the group called from the name to.
func (m *EnvModel) RenameGroup(from, to string) error {
	to = strings.TrimSpace(to)
	if err := m.ValidGroupName(to, from); err != nil {
		return err
	}
	return m.changeGroups(func(groups []settings.ProjectGroup) ([]settings.ProjectGroup, error) {
		index := settings.GroupNamed(groups, from)
		if index < 0 {
			return nil, ErrNoGroup
		}
		groups[index].Name = to
		return groups, nil
	})
}

// DeleteGroup forgets the group called name, not its projects, and returns what puts it back, as it was and where it was.
func (m *EnvModel) DeleteGroup(name string) (restore func(), err error) {
	var gone settings.ProjectGroup
	var at int
	err = m.changeGroups(func(groups []settings.ProjectGroup) ([]settings.ProjectGroup, error) {
		at = settings.GroupNamed(groups, name)
		if at < 0 {
			return nil, ErrNoGroup
		}
		gone = groups[at]
		return slices.Delete(groups, at, at+1), nil
	})
	if err != nil {
		return nil, err
	}
	return func() { _ = m.RestoreGroup(gone, at) }, nil
}

// RestoreGroup puts back a group that was forgotten, as it was: its projects in their order, the versions that it held, and at
// the place it had among the groups (at, counted from 0; the end where there are fewer). A name that was taken since is not
// given twice (ErrGroupNameTaken), and a project that was put in another group stays there.
func (m *EnvModel) RestoreGroup(gone settings.ProjectGroup, at int) error {
	gone.Name = strings.TrimSpace(gone.Name)
	if err := m.ValidGroupName(gone.Name, ""); err != nil {
		return err
	}
	return m.changeGroups(func(groups []settings.ProjectGroup) ([]settings.ProjectGroup, error) {
		back := gone.Clone()
		back.Projects = slices.DeleteFunc(back.Projects, func(folder string) bool { return settings.GroupOf(groups, folder) >= 0 })
		back.Projects = slices.Compact(back.Projects)
		for sdk, version := range back.Versions {
			if sdk == "" || version == "" {
				delete(back.Versions, sdk)
			}
		}
		return slices.Insert(groups, max(0, min(at, len(groups))), back), nil
	})
}

// AddToGroup puts the project in folder in the group called name. A project is in one group: it leaves the one it was in,
// which is returned, empty for none.
func (m *EnvModel) AddToGroup(name, folder string) (from string, err error) {
	err = m.changeGroups(func(groups []settings.ProjectGroup) ([]settings.ProjectGroup, error) {
		index := settings.GroupNamed(groups, name)
		if index < 0 {
			return nil, ErrNoGroup
		}
		if before := settings.GroupOf(groups, folder); before == index {
			return groups, nil
		} else if before >= 0 {
			from = groups[before].Name
			groups[before].Projects = slices.DeleteFunc(groups[before].Projects, func(p string) bool { return p == folder })
		}
		groups[index].Projects = append(groups[index].Projects, folder)
		return groups, nil
	})
	return from, err
}

// RemoveFromGroup takes the project in folder out of the group it is in, and returns the name of the group, empty where it
// was in none.
func (m *EnvModel) RemoveFromGroup(folder string) (from string, err error) {
	err = m.changeGroups(func(groups []settings.ProjectGroup) ([]settings.ProjectGroup, error) {
		index := settings.GroupOf(groups, folder)
		if index < 0 {
			return groups, nil
		}
		from = groups[index].Name
		groups[index].Projects = slices.DeleteFunc(groups[index].Projects, func(p string) bool { return p == folder })
		return groups, nil
	})
	return from, err
}

// forgetInGroups takes the project in folder out of the groups, as the project is forgotten.
func (m *EnvModel) forgetInGroups(folder string) {
	if settings.GroupOf(m.Preference().Groups, folder) >= 0 {
		_, _ = m.RemoveFromGroup(folder)
	}
}

// Member is a project of a group, and whether it can take the versions of the group.
type Member struct {
	Path    string
	Problem GroupProblem
}

// CheckMember says whether the project in folder can take a version from its group: the folder has to be there, and the
// application able to write the project file in it. A machine that the application cannot ask about is not refused: the
// task says what went wrong.
func (m *EnvModel) CheckMember(folder string) GroupProblem {
	files, _, err := m.Vfox.Machine()
	if err != nil {
		return GroupMemberOK
	}
	if !files.IsDir(folder) {
		return GroupMemberMissing
	}
	if writable, ok := files.(interface{ Writable(string) bool }); ok && !writable.Writable(folder) {
		return GroupMemberReadOnly
	}
	return GroupMemberOK
}

// Members are the projects of the group called name, each with what stops it from taking a version of the group.
func (m *EnvModel) Members(name string) []Member {
	group, ok := m.GroupNamed(name)
	if !ok {
		return nil
	}
	members := make([]Member, 0, len(group.Projects))
	for _, folder := range group.Projects {
		members = append(members, Member{Path: folder, Problem: m.CheckMember(folder)})
	}
	return members
}

// GroupSkip is a project that a change of the group left alone, and why.
type GroupSkip struct {
	Path    string
	Problem GroupProblem
}

// GroupUse is the change of a version of a group: a task for each of its projects, those that it left alone, and what the
// projects used before, which undoes it.
type GroupUse struct {
	// Group is the name of the group, Sdk and Version what it changed.
	Group, Sdk, Version string
	// Tasks are the tasks that use the version in the projects, in the order of the projects.
	Tasks []*VfoxTask
	// Skipped are the projects that cannot take it.
	Skipped []GroupSkip
	// Before is what each project of the tasks asked for before, by folder: empty where it asked for nothing, and unlink
	// the option that it had.
	Before map[string]GroupBefore
	// Remembered is what the group held as the version of the plugin before, empty where it held none.
	Remembered string
}

// GroupBefore is what a project asked for.
type GroupBefore struct {
	Version string
	Unlink  bool
}

// UseInGroup remembers version as the version of sdk in the group called name and queues `vfox use --project` for each of
// its projects that can take it. The projects are read first (it asks vfox, which takes a while for a group): run it off the
// main thread.
func (m *EnvModel) UseInGroup(ctx context.Context, name, sdk, version string) (*GroupUse, error) {
	group, ok := m.GroupNamed(name)
	if !ok {
		return nil, ErrNoGroup
	}
	// The command is made for the first project to see that it is one that vfox may be asked for, before anything is queued.
	use := &GroupUse{Group: group.Name, Sdk: sdk, Version: version, Before: map[string]GroupBefore{}, Remembered: group.Versions[sdk]}
	type step struct {
		folder  string
		command vfox.VfoxCommand
	}
	var steps []step
	for _, folder := range group.Projects {
		if problem := m.CheckMember(folder); problem != GroupMemberOK {
			use.Skipped = append(use.Skipped, GroupSkip{Path: folder, Problem: problem})
			continue
		}
		command, err := m.Cli.Use(sdk, version, core.UseScopeProject, folder)
		if err != nil {
			return nil, err
		}
		steps = append(steps, step{folder, command})
	}
	for _, one := range steps {
		before := GroupBefore{}
		if project, err := m.Projects.read(ctx, one.folder); err == nil {
			for _, tool := range project.Tools {
				if !tool.Legacy && strings.EqualFold(tool.Sdk, sdk) {
					before = GroupBefore{Version: tool.Required, Unlink: tool.Unlink}
				}
			}
		}
		use.Before[one.folder] = before
	}
	if err := m.changeGroups(func(groups []settings.ProjectGroup) ([]settings.ProjectGroup, error) {
		index := settings.GroupNamed(groups, name)
		if index < 0 {
			return nil, ErrNoGroup
		}
		if groups[index].Versions == nil {
			groups[index].Versions = map[string]string{}
		}
		groups[index].Versions[sdk] = version
		return groups, nil
	}); err != nil {
		return nil, err
	}
	for _, one := range steps {
		use.Tasks = append(use.Tasks, m.Run(one.command))
	}
	return use, nil
}

// Cancel cancels the tasks of the change that have not ended.
func (u *GroupUse) Cancel(m *EnvModel) {
	for _, task := range u.Tasks {
		if task.Status().IsActive() {
			m.Tasks.Cancel(task)
		}
	}
}

// Succeeded lists the folders of the projects whose task succeeded.
func (u *GroupUse) Succeeded() []string {
	var folders []string
	for _, task := range u.Tasks {
		if task.Status() == TaskSucceeded {
			folders = append(folders, task.Command.WorkingDirectory)
		}
	}
	return folders
}

// UndoGroupUse queues what puts the projects back on what they asked for before, for those whose task succeeded, and returns the
// tasks. The version that the group remembers goes back too.
func (m *EnvModel) UndoGroupUse(u *GroupUse) ([]*VfoxTask, error) {
	var tasks []*VfoxTask
	var failures []error
	for _, folder := range u.Succeeded() {
		before := u.Before[folder]
		var command vfox.VfoxCommand
		var err error
		if before.Version == "" {
			command, err = m.Cli.Unuse(u.Sdk, core.UseScopeProject, folder)
		} else {
			command, err = m.Cli.UseWithOptions(u.Sdk, before.Version, core.UseScopeProject, folder, before.Unlink)
		}
		if err != nil {
			failures = append(failures, err)
			continue
		}
		tasks = append(tasks, m.Run(command))
	}
	_ = m.changeGroups(func(groups []settings.ProjectGroup) ([]settings.ProjectGroup, error) {
		index := settings.GroupNamed(groups, u.Group)
		if index < 0 {
			return groups, nil
		}
		if u.Remembered == "" {
			delete(groups[index].Versions, u.Sdk)
		} else {
			if groups[index].Versions == nil {
				groups[index].Versions = map[string]string{}
			}
			groups[index].Versions[u.Sdk] = u.Remembered
		}
		return groups, nil
	})
	return tasks, errors.Join(failures...)
}
