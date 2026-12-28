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
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
)

// MaxGroupName is the longest name of a group, in characters: the one that the import of the settings keeps too.
const MaxGroupName = settings.MaxGroupName

// MaxGroupVersions is how many versions a group holds, one for each plugin: far more than a person keeps in one, and what
// bounds what another device may have the group hold. It is the number that the groups of the settings are held to, those that an
// import brings in too (settings.MaxGroupVersions), and not another one that has to be kept equal to it.
const MaxGroupVersions = settings.MaxGroupVersions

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
	// ErrGroupFull reports that a group would hold more than MaxGroupVersions versions.
	ErrGroupFull = errors.New("a group holds at most " + strconv.Itoa(MaxGroupVersions) + " versions")
	// ErrUndoUnknown reports what an undo did not put back, for fear of taking away what was there: the projects of a change of
	// a group whose version before it is not known (see UndoUnknownError).
	ErrUndoUnknown = errors.New("not put back, as what was there before is not known")
	// ErrUndoUnwritable reports what an undo did not put back, since what was used before it was read and cannot be written back
	// as it was: the projects of a change of a group that a use would not put back (see UndoUnwritableError).
	ErrUndoUnwritable = errors.New("not put back, as what was used before cannot be written back")
	// ErrUndoChanged reports what an undo did not put back, for fear of overwriting what came after the change: the projects of a
	// change of a group whose file no longer asks for the version that the change set (see UndoChangedError).
	ErrUndoChanged = errors.New("not put back, as it was changed since")
)

// UndoUnknownError lists the projects that the undo of a change of a group left as they are, since what they asked for before
// the change is not known (see GroupBefore.Known): putting back "nothing" would unuse a version that was there. It is an
// ErrUndoUnknown.
type UndoUnknownError struct {
	// Folders are the folders of the projects, in the order of the change.
	Folders []string
}

func (e *UndoUnknownError) Error() string {
	return "Not put back, as what these projects asked for before is not known: " + strings.Join(e.Folders, ", ")
}

// Is makes the error an ErrUndoUnknown.
func (e *UndoUnknownError) Is(target error) bool { return target == ErrUndoUnknown }

// UndoUnwritableError lists the projects that the undo of a change of a group left as they are, since what they asked for before
// the change was read and cannot be written back as it was (see GroupBefore.Unwritable), so that no use puts it back. It is an
// ErrUndoUnwritable.
type UndoUnwritableError struct {
	// Folders are the folders of the projects, in the order of the change.
	Folders []string
}

func (e *UndoUnwritableError) Error() string {
	return "Not put back, as what these projects used before cannot be written back: " + strings.Join(e.Folders, ", ")
}

// Is makes the error an ErrUndoUnwritable.
func (e *UndoUnwritableError) Is(target error) bool { return target == ErrUndoUnwritable }

// UndoChangedError lists the projects that the undo of a change of a group left as they are, since the file of the project no
// longer asks for the version that the change set: the project was changed since, by another change of the group, by another
// device, or by hand, and putting back what it asked for before the change would overwrite that. A project whose file cannot be
// read any more is one of them, for nothing says that it still asks for what the change set, and so is one that a use of the
// plugin is queued or runs in, which is about to write its file. It is an ErrUndoChanged.
type UndoChangedError struct {
	// Folders are the folders of the projects, in the order of the change.
	Folders []string
}

func (e *UndoChangedError) Error() string {
	return "Not put back, as these projects were changed since: " + strings.Join(e.Folders, ", ")
}

// Is makes the error an ErrUndoChanged.
func (e *UndoChangedError) Is(target error) bool { return target == ErrUndoChanged }

// UndoRefusedError is a project that the undo of a change of a group does not put back, as no command is made of what its file
// asked for before, such as a version that vfox reads and that no command of this application carries (`22.*`). An undo joins one
// for each such project to what else it says.
type UndoRefusedError struct {
	// Folder is the folder of the project.
	Folder string
	// Err is why no command is made: an *InvalidVersionError for a plugin or a version that vfox does not take.
	Err error
}

func (e *UndoRefusedError) Error() string { return "Not put back: " + e.Folder + ": " + e.Err.Error() }

func (e *UndoRefusedError) Unwrap() error { return e.Err }

// InvalidVersionError reports a plugin or a version that vfox does not take, which a group does not hold.
type InvalidVersionError struct {
	Sdk, Version string
	// Err is vfox's own words (see vfox.Client.Use).
	Err error
}

func (e *InvalidVersionError) Error() string { return e.Err.Error() }

func (e *InvalidVersionError) Unwrap() error { return e.Err }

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
	return checkGroupName(m.Preference().Groups, name, except)
}

// checkGroupName is ValidGroupName among groups. The changes of the groups run one after the other, each on what the one
// before it left (see changeGroups): the check that counts is the one that they make on the groups that they change, and
// not the one that was made before, on groups that another change may have changed since.
func checkGroupName(groups []settings.ProjectGroup, name, except string) error {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return ErrGroupNameEmpty
	case utf8.RuneCountInString(name) > MaxGroupName:
		return ErrGroupNameLong
	}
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

// CreateGroup makes the group called name, without projects. The name is checked again where the group is made, among the
// groups that the change finds: two requests for the same name that come at once make one group, and the other is told that
// the name is taken.
func (m *EnvModel) CreateGroup(name string) error {
	name = strings.TrimSpace(name)
	if err := m.ValidGroupName(name, ""); err != nil {
		return err
	}
	return m.changeGroups(func(groups []settings.ProjectGroup) ([]settings.ProjectGroup, error) {
		if err := checkGroupName(groups, name, ""); err != nil {
			return nil, err
		}
		return append(groups, settings.ProjectGroup{Name: name}), nil
	})
}

// RenameGroup gives the group called from the name to. The name is checked again where the group is renamed, as it is for
// CreateGroup.
func (m *EnvModel) RenameGroup(from, to string) error {
	to = strings.TrimSpace(to)
	if err := m.ValidGroupName(to, from); err != nil {
		return err
	}
	return m.changeGroups(func(groups []settings.ProjectGroup) ([]settings.ProjectGroup, error) {
		if err := checkGroupName(groups, to, from); err != nil {
			return nil, err
		}
		index := settings.GroupNamed(groups, from)
		if index < 0 {
			return nil, ErrNoGroup
		}
		groups[index].Name = to
		return groups, nil
	})
}

// DeleteGroup forgets the group called name, not its projects, and returns what puts it back, as it was and where it was. Putting
// it back says why it cannot be, as RestoreGroup does: a name that was taken since is not given twice.
func (m *EnvModel) DeleteGroup(name string) (restore func() error, err error) {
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
	return func() error { return m.RestoreGroup(gone, at) }, nil
}

// RestoreGroup puts back a group that was forgotten, as it was: its projects in their order, the versions that it held, and at
// the place it had among the groups (at, counted from 0; the end where there are fewer). A name that was taken since is not
// given twice (ErrGroupNameTaken), and a project that was put in another group stays there, as a project is in one group.
// What the group is put back with is what a group holds: each project once, and only those that are listed, and only the
// versions of plugins and versions that vfox takes, at most MaxGroupVersions of them.
func (m *EnvModel) RestoreGroup(gone settings.ProjectGroup, at int) error {
	gone.Name = strings.TrimSpace(gone.Name)
	if err := m.ValidGroupName(gone.Name, ""); err != nil {
		return err
	}
	listed := map[string]bool{}
	for _, ref := range m.Projects.List() {
		listed[ref.Path] = true
	}
	return m.changeGroups(func(groups []settings.ProjectGroup) ([]settings.ProjectGroup, error) {
		if err := checkGroupName(groups, gone.Name, ""); err != nil {
			return nil, err
		}
		back := gone.Clone()
		seen := map[string]bool{}
		back.Projects = slices.DeleteFunc(back.Projects, func(folder string) bool {
			drop := seen[folder] || !listed[folder] || settings.GroupOf(groups, folder) >= 0
			seen[folder] = true
			return drop
		})
		back.Versions = heldVersions(back.Versions)
		return slices.Insert(groups, max(0, min(at, len(groups))), back), nil
	})
}

// checkPair checks sdk and version as the use of the version of the plugin checks them (vfox.Client.Use), whose words say why
// either is none that vfox takes; nil where both are. What a group holds is what a command can be made of.
func (m *EnvModel) checkPair(sdk, version string) *InvalidVersionError {
	if _, err := m.Cli.Use(sdk, version, core.UseScopeGlobal, ""); err != nil {
		return &InvalidVersionError{Sdk: sdk, Version: version, Err: err}
	}
	return nil
}

// heldVersions are the versions of versions that a group may hold: those of a plugin and a version that vfox takes (see
// vfox.IsValidPluginName and vfox.IsValidVersion), the first MaxGroupVersions of them by the name of the plugin. They are
// shown, and used where the person uses them in the projects of the group, and not run as they are: but what is kept is
// what a command would be made of, and no more than a person keeps.
func heldVersions(versions map[string]string) map[string]string {
	var kept map[string]string
	for _, sdk := range slices.Sorted(maps.Keys(versions)) {
		if !vfox.IsValidPluginName(sdk) || !vfox.IsValidVersion(versions[sdk]) {
			continue
		}
		if len(kept) == MaxGroupVersions {
			break
		}
		if kept == nil {
			kept = map[string]string{}
		}
		kept[sdk] = versions[sdk]
	}
	return kept
}

// SetGroupVersions replaces the versions that the group called name holds with versions, by the name of the plugin: a plugin
// with an empty version is one that the group holds none of. Nothing is changed where any of them is none that vfox takes
// (an *InvalidVersionError), where there are more than MaxGroupVersions of them (ErrGroupFull), or where there is no such
// group (ErrNoGroup). It is what puts back the versions that a group held before a change of one (GroupUse.Remembered).
func (m *EnvModel) SetGroupVersions(name string, versions map[string]string) error {
	held := make(map[string]string, len(versions))
	for sdk, version := range versions {
		// A plugin with no version is one that is taken out: only its name has to be one that vfox takes.
		probe := version
		if probe == "" {
			probe = "0"
		}
		if failure := m.checkPair(sdk, probe); failure != nil {
			failure.Version = version
			return failure
		}
		if version != "" {
			held[sdk] = version
		}
	}
	if len(held) > MaxGroupVersions {
		return ErrGroupFull
	}
	return m.changeGroups(func(groups []settings.ProjectGroup) ([]settings.ProjectGroup, error) {
		index := settings.GroupNamed(groups, name)
		if index < 0 {
			return nil, ErrNoGroup
		}
		groups[index].Versions = held
		if len(held) == 0 {
			groups[index].Versions = nil
		}
		return groups, nil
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

// forgetInGroups takes the project in folder out of the groups, as the project is forgotten, and returns the name of the group
// that it was in, empty for none.
func (m *EnvModel) forgetInGroups(folder string) (from string) {
	if settings.GroupOf(m.Preference().Groups, folder) >= 0 {
		from, _ = m.RemoveFromGroup(folder)
	}
	return from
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
	// the option that it had. What a project without a project file asked for is what its .tool-versions said. A project that
	// is not in it, or whose entry is not Known, is left as it is by the undo.
	Before map[string]GroupBefore
	// Remembered is what the group held as the version of the plugin before, empty where it held none.
	Remembered string
}

// GroupBefore is what a project asked for.
type GroupBefore struct {
	Version string
	Unlink  bool
	// Known says that the project was read and that what it asked for can be put back, so that an empty Version is "asked
	// for nothing". The zero value is not known: a project that could not be read. An undo puts back nothing that is not
	// Known, for an unuse takes away the version that is there.
	Known bool
	// Unwritable says that the project was read and that what it asked for cannot be written back as it was, such as a version
	// of a .tool-versions that a use would not write back (see replacedBy); Known is false then, and the undo says so apart
	// from what was not read.
	Unwritable bool
}

// askedFor reads the project in folder anew and says what its project file asks for of sdk: the version as the file writes it,
// empty where it asks for none, and whether it asks for it without a symlink. It is what the undo of a use compares with, so that
// a version that another version file asks for, such as an .nvmrc or the .tool-versions of a folder without a project file, is
// not counted: a use writes the project file. Known is false where the project cannot be read, the zero value that says that
// nothing is known of what it asks for. It asks vfox, which takes a while: not on the main thread.
func (m *EnvModel) askedFor(ctx context.Context, folder, sdk string) GroupBefore {
	project, err := m.Projects.read(ctx, folder)
	if err != nil {
		return GroupBefore{}
	}
	asked := GroupBefore{Known: true}
	for _, tool := range project.Tools {
		if !tool.Legacy && strings.EqualFold(tool.Sdk, sdk) {
			asked.Version, asked.Unlink = tool.Required, tool.Unlink
		}
	}
	return asked
}

// replacedBy reads the project in folder anew and says what a use of sdk in it replaces, which the undo of the use puts back:
// what its project file asks for, as askedFor says it, or, in a folder without one, what its .tool-versions asks for. vfox
// turns that file into a .vfox.toml as it writes the version, and reads it no more, so that taking the plugin out of the
// .vfox.toml would lose what was asked for. A version of a .tool-versions that a use would not write back as it stands (see
// ProjectTool.comesBack) is GroupBefore.Unwritable: the undo neither puts it back nor takes the plugin out. One that no
// command carries is kept, so that the undo says why it makes none.
func (m *EnvModel) replacedBy(ctx context.Context, folder, sdk string) GroupBefore {
	project, err := m.Projects.read(ctx, folder)
	if err != nil {
		return GroupBefore{}
	}
	asked := GroupBefore{Known: true}
	for _, tool := range project.Tools {
		if !tool.replacedByUse() || !strings.EqualFold(tool.Sdk, sdk) {
			continue
		}
		if !tool.comesBack() && m.checkPair(sdk, tool.Required) == nil {
			return GroupBefore{Unwritable: true}
		}
		asked.Version, asked.Unlink = tool.Required, tool.Unlink
	}
	return asked
}

// UseInGroup remembers version as the version of sdk in the group called name and queues `vfox use --project` for each of
// its projects that can take it. The projects are read first (it asks vfox, which takes a while for a group): run it off the
// main thread. A plugin or a version that vfox does not take is refused before anything is remembered or queued, also where
// the group has no project to use it in (an *InvalidVersionError), and so is a group that would hold too many versions
// (ErrGroupFull).
func (m *EnvModel) UseInGroup(ctx context.Context, name, sdk, version string) (*GroupUse, error) {
	group, ok := m.GroupNamed(name)
	if !ok {
		return nil, ErrNoGroup
	}
	if failure := m.checkPair(sdk, version); failure != nil {
		return nil, failure
	}
	if _, held := group.Versions[sdk]; !held && len(group.Versions) >= MaxGroupVersions {
		return nil, ErrGroupFull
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
		// A project that could not be read is still used in, as the person asked, and not put back: what it asked for before
		// is not known, and "nothing" is a version that the undo would take away (Known).
		use.Before[one.folder] = m.replacedBy(ctx, one.folder, sdk)
	}
	if err := m.changeGroups(func(groups []settings.ProjectGroup) ([]settings.ProjectGroup, error) {
		index := settings.GroupNamed(groups, name)
		if index < 0 {
			return nil, ErrNoGroup
		}
		if _, held := groups[index].Versions[sdk]; !held && len(groups[index].Versions) >= MaxGroupVersions {
			return nil, ErrGroupFull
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
// tasks; and has the group remember again what it remembered before. It takes back what the change did and nothing that came
// after it, as the web interface does, on two conditions:
//
//   - A project is put back only while its file asks for the version that the change set, which is the one that vfox wrote for
//     the name of the change (see VfoxTask.Wrote): `22` is written as `22.21.0`, and an alias as what it names. The file is read
//     anew, as a project changes by hand, on another device and by a later change of the group, which what is put back would
//     overwrite; the reading asks vfox, which takes a while for a group, so run it off the main thread. A project whose file
//     asks for another version (or none) is left as it is, and so is one that cannot be read any more, and one that a use of
//     the plugin is queued or runs in, which is about to write it: the error says which, as an ErrUndoChanged (an
//     *UndoChangedError).
//   - The group remembers its former version only while it remembers the version that the change gave it: a later change of the
//     group is not undone with this one, and the group is not touched by the change that it is not the one of.
//
// A project whose version before the change is not known (see GroupBefore.Known) is left as it is too, for what is put back there
// is a guess that takes away a version that may be the person's: the error says which, as an ErrUndoUnknown (an
// *UndoUnknownError) for those that could not be read, and as an ErrUndoUnwritable (an *UndoUnwritableError) for those whose
// version cannot be written back as it was, together with the projects for which no command could be made, each an
// *UndoRefusedError around the *InvalidVersionError of the plugin or the version that vfox does not take (a file may ask for
// one). Where ctx is done before the projects are read, nothing is queued or changed, and the error is its own.
func (m *EnvModel) UndoGroupUse(ctx context.Context, u *GroupUse) ([]*VfoxTask, error) {
	var unknown, unwritable, changed, putBack []string
	for _, task := range u.Tasks {
		if task.Status() != TaskSucceeded {
			continue
		}
		folder := task.Command.WorkingDirectory
		before, found := u.Before[folder]
		if before.Unwritable {
			unwritable = append(unwritable, folder)
			continue
		}
		if !found || !before.Known {
			unknown = append(unknown, folder)
			continue
		}
		now := m.askedFor(ctx, folder, u.Sdk)
		if !now.Known && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		// The name of the change stands for itself where what vfox wrote for it was not read. A use of the plugin in the project
		// that is queued or runs is about to write its file, so that what it says now is not what it will.
		if !now.Known || now.Version != cmp.Or(task.Wrote(), u.Version) ||
			m.aboutToBeSet(vfox.VfoxCommand{Sdk: u.Sdk, WorkingDirectory: folder}) {
			changed = append(changed, folder)
			continue
		}
		putBack = append(putBack, folder)
	}
	var tasks []*VfoxTask
	var failures []error
	for _, folder := range putBack {
		before := u.Before[folder]
		var command vfox.VfoxCommand
		var err error
		if before.Version == "" {
			command, err = m.Cli.Unuse(u.Sdk, core.UseScopeProject, folder)
		} else {
			command, err = m.Cli.UseWithOptions(u.Sdk, before.Version, core.UseScopeProject, folder, before.Unlink)
		}
		if err != nil {
			// What a project asked for before is read from its file, which may hold a version that vfox reads and that no command of
			// this application carries (`22.*`). The error says which project and which version, as the others of the group do (an
			// *InvalidVersionError), so that a window can say them in its own words and not in the English of the client of vfox.
			failures = append(failures, &UndoRefusedError{Folder: folder, Err: &InvalidVersionError{Sdk: u.Sdk, Version: before.Version, Err: err}})
			continue
		}
		tasks = append(tasks, m.Run(command))
	}
	if len(unknown) > 0 {
		failures = append(failures, &UndoUnknownError{Folders: unknown})
	}
	if len(unwritable) > 0 {
		failures = append(failures, &UndoUnwritableError{Folders: unwritable})
	}
	if len(changed) > 0 {
		failures = append(failures, &UndoChangedError{Folders: changed})
	}
	_ = m.changeGroups(func(groups []settings.ProjectGroup) ([]settings.ProjectGroup, error) {
		index := settings.GroupNamed(groups, u.Group)
		if index < 0 || groups[index].Versions[u.Sdk] != u.Version {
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
