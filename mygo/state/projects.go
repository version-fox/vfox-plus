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
	"path"
	"path/filepath"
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

// ErrNotAbsolute reports that a folder is not named by an absolute path.
var ErrNotAbsolute = errors.New("a project folder needs an absolute path")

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

// forgottenProject is a project that was removed, when, and where it was in the
// list of those that the person added.
type forgottenProject struct {
	folder string
	at     time.Time
	index  int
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

// removedAt is where the project in folder was in the list, if it was removed
// lately, which is where its removal is undone to.
func (c *ProjectsController) removedAt(folder string) (int, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	for _, f := range c.forgotten {
		if f.folder == folder && now.Sub(f.at) <= forgottenFor {
			return f.index, true
		}
	}
	return 0, false
}

// forget remembers that the project in folder, which was at index, was removed,
// so that its removal can be undone.
func (c *ProjectsController) forget(folder string, index int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.forgotten = slices.DeleteFunc(c.forgotten, func(f forgottenProject) bool { return f.folder == folder })
	c.forgotten = append(c.forgotten, forgottenProject{folder: folder, at: c.now(), index: index})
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
	folder, err = cleanFolder(goos, folder)
	if err != nil {
		return "", err
	}
	if !files.IsDir(folder) {
		return "", fmt.Errorf("%s: %w", folder, ErrNoDirectory)
	}
	return folder, nil
}

// Keep adds the folder that Find returned to the projects, unless it is one of
// them.
func (c *ProjectsController) Keep(folder string) {
	index, undone := c.removedAt(folder)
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
	c.NotifyListeners()
}

// cleanFolder is folder, an absolute path of a machine of goos, without what
// does not matter in it.
func cleanFolder(goos, folder string) (string, error) {
	folder = strings.TrimSpace(folder)
	if goos == "windows" {
		// The drive of a path of Windows is no volume to the filepath of another
		// system, where the application runs for a distribution.
		drive := len(folder) > 2 && folder[1] == ':'
		if filepath.VolumeName(folder) == "" && !strings.HasPrefix(folder, `\\`) && !drive {
			return "", ErrNotAbsolute
		}
		return filepath.Clean(folder), nil
	}
	if !strings.HasPrefix(folder, "/") {
		return "", ErrNotAbsolute
	}
	return path.Clean(folder), nil
}

// Remove forgets the project in folder that the user added; its files stay.
func (c *ProjectsController) Remove(folder string) {
	index := slices.Index(c.model.Preference().Projects, folder)
	added := index >= 0
	c.model.UpdatePreference(func(current settings.EnvironmentSettings) settings.EnvironmentSettings {
		current.Projects = slices.DeleteFunc(current.Projects, func(p string) bool { return p == folder })
		return current
	})
	c.model.forgetInGroups(folder)
	if added {
		// What was removed may be put back for a while: the undo of a removal never asks.
		c.forget(folder, index)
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
		project.Tools = append(project.Tools, tool(requirement, true))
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
