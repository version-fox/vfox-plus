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

// The projects of an environment: the folders whose .vfox.toml names the versions
// that they use, or another file of versions that vfox reads, how vfox answers each, and what puts the missing ones right (see
// docs/en/dev/ui-spec.md#projects).

package state

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"sync"
	"time"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/env"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
)

// ProjectSource is why a project is listed.
type ProjectSource string

// The sources of projects.
const (
	// ProjectAdded is a project that the user added.
	ProjectAdded ProjectSource = "added"
	// ProjectContainer is the project of a development container, in it.
	ProjectContainer ProjectSource = "container"
)

// ProjectRef is a project that the pages list.
type ProjectRef struct {
	// Path is its folder in the environment.
	Path   string
	Source ProjectSource
}

// Name is the last element of the folder of the project.
func (r ProjectRef) Name() string {
	trimmed := strings.TrimRight(r.Path, `/\`)
	if name := trimmed[strings.LastIndexAny(trimmed, `/\`)+1:]; name != "" {
		return name
	}
	return r.Path
}

// NamesApart are the names that tell the projects in the folders apart, in the order of the folders: the name of each (see
// ProjectRef.Name) and, for projects of one name (`~/a/app` and `~/b/app`), the folders that hold it after the name, as few of them
// as make the projects differ and all of them where no fewer do ("app · a", "app · x/a"). A list that shows the bare names of two such
// projects shows one twice, which a menu that asks the person to pick one of them must not do. It reads no folder: the paths are all
// that it knows. The web interface says the names the same way (namesApart of project-model.ts), and each keeps the cases of the other.
func NamesApart(paths []string) []string {
	names := make([]string, len(paths))
	named := map[string][]int{}
	for at, path := range paths {
		names[at] = ProjectRef{Path: path}.Name()
		named[names[at]] = append(named[names[at]], at)
	}
	// The projects of one name are told apart among themselves, and those of another name are no concern of theirs.
	for _, same := range named {
		if len(same) < 2 {
			continue
		}
		holders := make([][]string, len(same))
		deepest := 0
		for one, at := range same {
			holders[one] = foldersHolding(paths[at])
			deepest = max(deepest, len(holders[one]))
		}
		for depth := 1; depth <= deepest; depth++ {
			tails := make([]string, len(same))
			distinct := map[string]struct{}{}
			for one, held := range holders {
				tails[one] = strings.Join(held[max(0, len(held)-depth):], "/")
				distinct[tails[one]] = struct{}{}
			}
			// The folders that are nearest are enough where they differ in each project; where no number of them does, all are said,
			// and the project that no folder holds says none.
			if depth < deepest && len(distinct) < len(tails) {
				continue
			}
			for one, at := range same {
				if tails[one] != "" {
					names[at] += " · " + tails[one]
				}
			}
			break
		}
	}
	return names
}

// foldersHolding are the folders that hold the folder at path, from the root: "/work/a/app" is held by "work" and "a". Either
// separator divides a path, as a computer with Windows takes both, and a run of them, or one at the end, divides nothing more.
func foldersHolding(path string) []string {
	parts := strings.FieldsFunc(path, func(r rune) bool { return r == '/' || r == '\\' })
	if len(parts) == 0 {
		return nil
	}
	return parts[:len(parts)-1]
}

// ProjectTool is a version that a project asks for, and how vfox answers it.
type ProjectTool struct {
	// Sdk is the name of the plugin, Required the version as the file writes it.
	Sdk, Required string
	// Unlink says the project file asks vfox not to make a symlink for this version.
	Unlink bool
	// Current is the version that vfox puts in effect in the project, empty when it
	// cannot.
	Current string
	// Fallback is the version that is in effect instead of Required where that is
	// not installed, such as the global one, empty where none is.
	Fallback string
	// Legacy reports that the version comes from a version file such as .nvmrc or
	// .tool-versions, which vfox reads, and not from the .vfox.toml or vfox.toml of
	// the project.
	Legacy bool
	// FromToolVersions reports that the version is that of the .tool-versions of a folder without a project file of vfox,
	// which the application reads itself. vfox turns that file into a .vfox.toml when it writes in the folder, and reads it no
	// more, so that a version that is taken out of the .vfox.toml does not come back from it (see replacedByUse).
	FromToolVersions bool
	// Plugin reports whether the plugin is added.
	Plugin bool
	// Candidates are the installed versions that a Required that vfox cannot use
	// names in part, such as `21` for `21.0.8+9`, newest first: the project can use
	// one of them instead.
	Candidates []string
}

// Missing reports whether vfox cannot put a version in effect in the project.
func (t ProjectTool) Missing() bool { return t.Current == "" }

// Refusal says why the application asks vfox to install nothing for the tool, and
// is empty where it may (see vfox.Requirement.Refusal).
func (t ProjectTool) Refusal() vfox.Refusal {
	refusal := vfox.Requirement{Sdk: t.Sdk, Version: t.Required}.Refusal()
	// A version file may name a release line of Node.js, such as lts/iron: vfox
	// installs it under no such name, but it is no attempt to reach a folder.
	if refusal == vfox.RefusedPath && t.Legacy && strings.HasPrefix(t.Required, "lts/") && !strings.Contains(t.Required, "..") {
		return vfox.RefusedName
	}
	return refusal
}

// Installable reports whether installing Required is what puts the tool right: it
// is missing, no installed version stands for it, and vfox may be asked for it.
func (t ProjectTool) Installable() bool {
	return t.Missing() && len(t.Candidates) == 0 && t.Refusal() == ""
}

// replacedByUse reports whether a `vfox use --project` of the plugin takes the place of this version, so that the undo of the use has to put it back: that of
// the project file, and that of a .tool-versions, which vfox turns into a .vfox.toml as it writes. A version of another version file, such as .nvmrc, is not one
// that a use writes, and it is in effect again once the plugin is taken out of the .vfox.toml.
func (t ProjectTool) replacedByUse() bool { return !t.Legacy || t.FromToolVersions }

// comesBack reports whether a use of Required writes it as it stands, which is all that puts back what a .tool-versions asked for: vfox writes the installed
// version that a name stands for (`22` as `22.21.0`, an alias as what it names, `latest` as what it finds), and refuses a name that stands for none (such as
// `system` or `ref:…` where nothing installed is called that), so only the name of an installed version comes back. What a project file asks for is put back
// as it is written there.
func (t ProjectTool) comesBack() bool { return !t.FromToolVersions || t.Current == t.Required }

// Project is what vfox says of a project.
type Project struct {
	// Path is its folder in the environment.
	Path string
	// File reports whether it has a project file of vfox, .vfox.toml or vfox.toml.
	File bool
	// Tools are the versions that the file asks for, by name, and after them those
	// that other version files ask for.
	Tools []ProjectTool
}

// Missing is the number of tools that vfox cannot put in effect.
func (p Project) Missing() int {
	count := 0
	for _, tool := range p.Tools {
		if tool.Missing() {
			count++
		}
	}
	return count
}

// ErrNoDirectory reports that the folder of a project is not there.
var ErrNoDirectory = errors.New("the folder is not there")

// ErrNotAbsolute reports that a folder is not named by an absolute path: the error of settings.CleanFolder, which adding a
// project and the import of the settings both clean a folder by.
var ErrNotAbsolute = settings.ErrNotAbsolute

// ProjectsController keeps the projects of one environment and what vfox says of
// each. Its listeners are told when the list changes, and when what vfox says of
// a project does.
type ProjectsController struct {
	Notifier
	model *EnvModel

	mu        sync.Mutex
	resources map[string]*AsyncResource[Project]
	// forgotten are the projects that were removed lately, the newest last, which a device may add again (Forgotten).
	forgotten []forgottenProject
}

// maxForgotten is how many removed projects a controller remembers, and forgottenFor for how long: the undo of a removal is a
// matter of moments, and what is remembered is only a folder that the person had added themselves.
const (
	maxForgotten = 20
	forgottenFor = 10 * time.Minute
)

// forgottenProject is a project that was removed, when, where it was in the
// list of those that the person added, and the group that it was in, by name,
// empty for none.
type forgottenProject struct {
	folder string
	at     time.Time
	index  int
	group  string
}

// now is the time of the clock of the workspace, which tests set: that of the wall clock, without the reading of the
// monotonic clock that time.Now has. Go compares two times by that reading where both have one, and the monotonic clock of
// Linux and macOS stops while the computer sleeps: the ten minutes of a removal would last as long again as the computer
// slept (see pair.Registry.now).
func (c *ProjectsController) now() time.Time {
	now := time.Now
	if clock := c.model.workspace.options.Clock; clock != nil {
		now = clock
	}
	return now().Round(0)
}

// Forgotten returns the folder of the project that was removed lately (within ten minutes, the last twenty) that folder names,
// as the controller holds it, and false for any other: a device that undoes a removal adds it again, which no other folder that
// it names may be, as it adds the folders that the computer suggests and these only. A project that is listed again is forgotten
// no more.
func (c *ProjectsController) Forgotten(folder string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	c.forgotten = slices.DeleteFunc(c.forgotten, func(f forgottenProject) bool { return now.Sub(f.at) > forgottenFor })
	i := slices.IndexFunc(c.forgotten, func(f forgottenProject) bool { return f.folder == folder })
	if i < 0 {
		return "", false
	}
	return c.forgotten[i].folder, true
}

// removedAt is where the project in folder was in the list, and the group that it
// was in, if it was removed lately, which is where its removal is undone to.
func (c *ProjectsController) removedAt(folder string) (index int, group string, removed bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	for _, f := range c.forgotten {
		if f.folder == folder && now.Sub(f.at) <= forgottenFor {
			return f.index, f.group, true
		}
	}
	return 0, "", false
}

// forget remembers that the project in folder, which was at index and in the group
// called group (empty for none), was removed, so that its removal can be undone.
func (c *ProjectsController) forget(folder string, index int, group string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.forgotten = slices.DeleteFunc(c.forgotten, func(f forgottenProject) bool { return f.folder == folder })
	c.forgotten = append(c.forgotten, forgottenProject{folder: folder, at: c.now(), index: index, group: group})
	if extra := len(c.forgotten) - maxForgotten; extra > 0 {
		c.forgotten = slices.Clone(c.forgotten[extra:])
	}
}

// remembered forgets that the project in folder was removed, as it is listed again.
func (c *ProjectsController) remembered(folder string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.forgotten = slices.DeleteFunc(c.forgotten, func(f forgottenProject) bool { return f.folder == folder })
}

func newProjectsController(model *EnvModel) *ProjectsController {
	return &ProjectsController{model: model, resources: map[string]*AsyncResource[Project]{}}
}

// List returns the projects: that of a development container first, once it was
// connected to, and then those that the user added, in their order.
func (c *ProjectsController) List() []ProjectRef {
	var list []ProjectRef
	if connection := c.model.Vfox.Connection(); connection != nil && connection.Workspace != "" {
		list = append(list, ProjectRef{Path: connection.Workspace, Source: ProjectContainer})
	}
	for _, folder := range c.model.Preference().Projects {
		if !slices.ContainsFunc(list, func(ref ProjectRef) bool { return ref.Path == folder }) {
			list = append(list, ProjectRef{Path: folder, Source: ProjectAdded})
		}
	}
	return list
}

// Groups are the groups of the projects.
func (c *ProjectsController) Groups() []settings.ProjectGroup { return c.model.Groups() }

// Suggestions are the folders of the projects of the development containers that
// the machine of the environment created and that are not listed: those of the
// Docker of the computer for the computer, and of a distribution for it. None are
// of the machine of an SSH host.
func (c *ProjectsController) Suggestions() []string {
	info := c.model.Info()
	via := ""
	switch info.Kind {
	case env.KindWSL:
		via = info.Name
	case env.KindContainer, env.KindSSH:
		return nil
	}
	listed := c.List()
	var suggestions []string
	for _, other := range c.model.workspace.Environments() {
		if other.Kind != env.KindContainer || other.Via != via || other.Project == "" ||
			slices.Contains(suggestions, other.Project) ||
			slices.ContainsFunc(listed, func(ref ProjectRef) bool { return ref.Path == other.Project }) {
			continue
		}
		suggestions = append(suggestions, other.Project)
	}
	return suggestions
}

// Add adds the project in folder, which has to be an absolute path of a folder of
// the environment; adding a listed one changes nothing. It returns the path as the
// list holds it. For another environment than the machine of the application, it
// blocks while the folder is looked at.
func (c *ProjectsController) Add(folder string) (string, error) {
	found, err := c.Find(folder)
	if err != nil {
		return "", err
	}
	c.Keep(found)
	return found, nil
}

// Find returns folder as the projects keep it, once it is a directory of the
// environment. It reaches into the environment, which takes a while in another
// one than the computer.
func (c *ProjectsController) Find(folder string) (string, error) {
	files, goos, err := c.model.Vfox.Machine()
	if err != nil {
		return "", err
	}
	folder, err = settings.CleanFolder(goos, folder)
	if err != nil {
		return "", err
	}
	if !files.IsDir(folder) {
		return "", fmt.Errorf("%s: %w", folder, ErrNoDirectory)
	}
	return folder, nil
}

// Keep adds the folder that Find returned to the projects, unless it is one of
// them. The undo of a removal (a folder that was removed lately, whoever adds it
// again) puts it back where it was in the list and in the group that it was in,
// which may be gone since, and then it is in none.
func (c *ProjectsController) Keep(folder string) {
	index, group, undone := c.removedAt(folder)
	c.remembered(folder)
	if slices.ContainsFunc(c.List(), func(ref ProjectRef) bool { return ref.Path == folder }) {
		return
	}
	c.model.UpdatePreference(func(current settings.EnvironmentSettings) settings.EnvironmentSettings {
		if !slices.Contains(current.Projects, folder) {
			// The undo of a removal puts it back where it was.
			if undone && index >= 0 && index <= len(current.Projects) {
				current.Projects = slices.Insert(current.Projects, index, folder)
			} else {
				current.Projects = append(current.Projects, folder)
			}
		}
		return current
	})
	if undone && group != "" {
		// A group that was deleted since is no reason to refuse the project: it is back, in none.
		_, _ = c.model.AddToGroup(group, folder)
	}
	c.NotifyListeners()
}

// Remove forgets the project in folder that the user added; its files stay.
func (c *ProjectsController) Remove(folder string) {
	index := slices.Index(c.model.Preference().Projects, folder)
	added := index >= 0
	c.model.UpdatePreference(func(current settings.EnvironmentSettings) settings.EnvironmentSettings {
		current.Projects = slices.DeleteFunc(current.Projects, func(p string) bool { return p == folder })
		return current
	})
	group := c.model.forgetInGroups(folder)
	if added {
		// What was removed may be put back for a while, in its place and in its group: the undo of a removal never asks.
		c.forget(folder, index, group)
	}
	c.mu.Lock()
	resource := c.resources[folder]
	delete(c.resources, folder)
	c.mu.Unlock()
	if resource != nil {
		// What vfox is asked about it is not wanted any more.
		resource.Dispose()
	}
	c.NotifyListeners()
}

// Status is what vfox says of the project in folder, which loads when it is asked
// for and again when a task of the environment finishes. A load that a newer one
// replaces ends what it asked vfox, as does one that is dropped.
func (c *ProjectsController) Status(folder string) *AsyncResource[Project] {
	c.mu.Lock()
	defer c.mu.Unlock()
	if resource, ok := c.resources[folder]; ok {
		return resource
	}
	resource := NewAsyncResourceContext(func(ctx context.Context) (Project, error) { return c.read(ctx, folder) })
	resource.AddListener(c.NotifyListeners)
	c.resources[folder] = resource
	return resource
}

// Ensure loads what vfox says of the project in folder unless it was loaded or
// is loading; a load that failed is not tried again until something changes. The
// result closes once the load settles.
func (c *ProjectsController) Ensure(folder string) (*AsyncResource[Project], <-chan struct{}) {
	resource := c.Status(folder)
	if resource.HasValue() || resource.Error() != nil {
		done := make(chan struct{})
		if !resource.IsLoading() {
			close(done)
			return resource, done
		}
	}
	return resource, resource.EnsureLoaded()
}

// read asks vfox about the project in folder, until ctx is done.
func (c *ProjectsController) read(ctx context.Context, folder string) (Project, error) {
	project := Project{Path: folder}
	files, _, err := c.model.Vfox.Machine()
	if err != nil {
		return project, err
	}
	if !files.IsDir(folder) {
		return project, fmt.Errorf("%s: %w", folder, ErrNoDirectory)
	}
	var requirements []vfox.Requirement
	for _, name := range vfox.ProjectFiles {
		content, err := files.ReadFile(files.Join(folder, name), vfox.MaxProjectFile)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return project, err
		}
		project.File = true
		// A file that is not parsed is not handed to vfox either, which would
		// read it as slowly.
		if requirements, err = vfox.ParseProjectFile(name, content); err != nil {
			return project, err
		}
		break
	}
	// Other version files, which only a vfox that can be changed reports, are
	// read even where the project file asks for nothing.
	if version, _ := c.model.Vfox.Version(); len(requirements) == 0 && !vfox.IsSupportedVersion(version) {
		return project, nil
	}
	// Without a project file, vfox reads a .tool-versions and writes a .vfox.toml
	// beside it, so that the application reads that file itself and runs no vfox
	// in the folder: looking at a project changes nothing in it. Version files
	// such as .nvmrc beside it, which only vfox reads, are not seen then. A
	// .tool-versions that names no tool is left to vfox, which writes nothing of it.
	var asdf []vfox.Requirement
	if !project.File {
		content, err := files.ReadFile(files.Join(folder, vfox.ToolVersionsFile), vfox.MaxProjectFile)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return project, err
		default:
			asdf = vfox.ParseToolVersions(content)
		}
	}
	cli := c.model.Cli.WithContext(ctx)
	var current []vfox.CurrentDetail
	var installed []core.InstalledSdk
	legacy := asdf
	if len(asdf) > 0 {
		if installed, err = cli.InstalledSdks(); err != nil {
			return project, err
		}
		current = currentOf(asdf, installed)
	} else {
		if current, err = cli.CurrentIn(folder); err != nil {
			return project, err
		}
		legacy = legacyRequirements(current, requirements)
		if len(requirements) == 0 && len(legacy) == 0 {
			return project, nil
		}
		if installed, err = cli.InstalledSdks(); err != nil {
			return project, err
		}
	}
	tool := func(requirement vfox.Requirement, fromLegacy bool) ProjectTool {
		tool := ProjectTool{Sdk: requirement.Sdk, Required: requirement.Version, Unlink: requirement.Unlink, Legacy: fromLegacy}
		for _, one := range current {
			if !strings.EqualFold(one.Sdk, tool.Sdk) || one.Active == "" {
				continue
			}
			// A vfox without `--json` says what is in effect only.
			if one.Installed {
				tool.Current = one.Active
			} else {
				tool.Fallback = one.Active
			}
		}
		for _, sdk := range installed {
			if !strings.EqualFold(sdk.Name, tool.Sdk) {
				continue
			}
			tool.Sdk, tool.Plugin = sdk.Name, true
			if tool.Missing() {
				tool.Candidates = candidates(sdk, tool.Required)
			}
		}
		return tool
	}
	for _, requirement := range requirements {
		project.Tools = append(project.Tools, tool(requirement, false))
	}
	for _, requirement := range legacy {
		one := tool(requirement, true)
		// legacy is what a .tool-versions asks for where there is one that names a tool, and else what vfox reports of other version files.
		one.FromToolVersions = len(asdf) > 0
		project.Tools = append(project.Tools, one)
	}
	return project, nil
}

// legacyRequirements are the versions that current says that the project asks
// for and that the .vfox.toml, whose requirements are listed, does not name:
// those of version files such as .nvmrc.
func legacyRequirements(current []vfox.CurrentDetail, listed []vfox.Requirement) []vfox.Requirement {
	var legacy []vfox.Requirement
	for _, one := range current {
		// vfox says "unknown" of a table of the .vfox.toml without a version.
		if one.Scope != vfox.ScopeProject || one.Required == "" || one.Required == "unknown" {
			continue
		}
		if slices.ContainsFunc(listed, func(r vfox.Requirement) bool { return strings.EqualFold(r.Sdk, one.Sdk) }) {
			continue
		}
		legacy = append(legacy, vfox.Requirement{Sdk: one.Sdk, Version: one.Required})
	}
	return legacy
}

// currentOf is what vfox would put in effect of the versions that a
// .tool-versions asks for, given the installed SDKs: the version where it is
// installed, else the global one. The plugins that are not added have none.
func currentOf(requirements []vfox.Requirement, installed []core.InstalledSdk) []vfox.CurrentDetail {
	var current []vfox.CurrentDetail
	for _, requirement := range requirements {
		for _, sdk := range installed {
			if !strings.EqualFold(sdk.Name, requirement.Sdk) {
				continue
			}
			one := vfox.CurrentDetail{Sdk: sdk.Name, Required: requirement.Version, Scope: vfox.ScopeProject}
			switch {
			case slices.Contains(sdk.Versions, requirement.Version):
				one.Installed, one.Active = true, requirement.Version
			case sdk.HasCurrent:
				one.Active = sdk.Current
			}
			current = append(current, one)
		}
	}
	return current
}

// candidates are the installed versions of sdk that required names in part, or
// by an alias: `21` names `21.0.8`, and `21-tem` names `21.0.8-tem`.
func candidates(sdk core.InstalledSdk, required string) []string {
	number, suffix, _ := strings.Cut(required, "-")
	var found []string
	for _, version := range sdk.Versions {
		named := strings.HasPrefix(version, number+".") &&
			(suffix == "" || strings.HasSuffix(version, "-"+suffix))
		if named || version == required || slices.Contains(sdk.Marks[version].Aliases, required) {
			found = append(found, version)
		}
	}
	return found
}

// InstallMissing queues the installation of every version that the project in
// folder asks for and that only installing puts right (see
// ProjectTool.Installable): vfox adds a plugin that is missing. The result has
// the tasks, and an error says which versions vfox cannot be asked for, such as
// one that is a path.
func (c *ProjectsController) InstallMissing(folder string) ([]*VfoxTask, error) {
	project, err := c.read(context.Background(), folder)
	if err != nil {
		return nil, err
	}
	var tasks []*VfoxTask
	var failures []error
	for _, tool := range project.Tools {
		// An installed version that stands for the one that is written is used, not
		// installed. What vfox may not be asked for is not installable either, and
		// Install says why.
		if !tool.Missing() || len(tool.Candidates) > 0 {
			continue
		}
		command, err := c.model.Cli.Install(tool.Sdk, tool.Required)
		if err != nil {
			failures = append(failures, fmt.Errorf("%s@%s: %w", tool.Sdk, tool.Required, err))
			continue
		}
		tasks = append(tasks, c.model.Run(command))
	}
	return tasks, errors.Join(failures...)
}

// reload loads again what was asked for.
func (c *ProjectsController) reload() {
	c.mu.Lock()
	resources := make([]*AsyncResource[Project], 0, len(c.resources))
	for _, resource := range c.resources {
		resources = append(resources, resource)
	}
	c.mu.Unlock()
	for _, resource := range resources {
		resource.Load()
	}
}

// reset forgets what was asked for, such as when the environment changed.
func (c *ProjectsController) reset() {
	c.mu.Lock()
	resources := c.resources
	c.resources = map[string]*AsyncResource[Project]{}
	c.mu.Unlock()
	for _, resource := range resources {
		resource.Dispose()
	}
	c.NotifyListeners()
}

func (c *ProjectsController) dispose() {
	c.reset()
	c.Dispose()
}
