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

// The plan of a set of plugins and versions: what applying it would do, worked out from what the application already knows
// and runs nothing (see docs/en/dev/ui-spec.md#plan-a-preview). Applying it queues the commands that it listed, in their order, as
// one run that can be cancelled and undone as a whole.

package state

import (
	"cmp"
	"errors"
	"slices"
	"strings"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
)

// PlanEntry is one thing that the person wants: a plugin, and of it a version to install and to use.
type PlanEntry struct {
	// Sdk is the plugin, by the name that `vfox add` takes.
	Sdk string
	// Source is where to add the plugin from, empty for the registry.
	Source string
	// Version is the version to install, empty to ask for the plugin only.
	Version string
	// Scope is where to use the version: core.UseScopeGlobal or core.UseScopeProject, and empty to only install it.
	Scope core.UseScope
	// Project is the folder of the project to use it in, where Scope is the project.
	Project string
}

// PlanPlugin is what the plan does with a plugin.
type PlanPlugin struct {
	Name string
	// Source is the address that the plugin comes from: its homepage in the registry, or the source that was asked for. Empty
	// where nothing says it.
	Source   string
	Official bool
	// Added says that the plugin is added already: the step is skipped. Known says that the registry lists it, or that it
	// is added: a plugin that is neither cannot be added by its name.
	Added, Known bool
	Command      string
}

// PlanVersion is what the plan does with a version.
type PlanVersion struct {
	Sdk, Version string
	// Installed says that the version is installed already, which the step skips; Alias is the version that Version is
	// an alias of, where it is one, and Linked the folder that it is a link to.
	Installed bool
	Alias     string
	Linked    string
	// UsedBy are the projects whose files ask for this version.
	UsedBy  []string
	Command string
}

// PlanUse is a version that the plan puts in effect.
type PlanUse struct {
	Sdk, Version string
	Scope        core.UseScope
	Project      string
	// Was is the version in effect there now, empty for none; Same says that it is this one already.
	Was     string
	Same    bool
	Command string
}

// PlanEnv is what using a version changes in the environment of a shell, as far as it is known.
type PlanEnv struct {
	Sdk, Variable string
}

// PlanConflict is something that may make a version not the one that runs.
type PlanConflict struct {
	Sdk string
	// Kind is shadowed, for a program that vfox says runs before its own; system, for commands of the SDK that are on the
	// PATH already; and linked, for a version that is a link to a folder that vfox does not own.
	Kind string
	// Path is the file or the folder that it is about, and Version the version that it is about, where one is.
	Path, Version string
}

// PlanProblem is an entry that the plan cannot do, and why.
type PlanProblem struct {
	Entry PlanEntry
	// Reason is vfox's own words for a name that vfox does not take, or empty where Unknown says the plugin is not known.
	Reason  string
	Unknown bool
}

// PlanCommand is a command that applying the plan queues.
type PlanCommand struct {
	Line      string
	Operation vfox.VfoxOperation
	command   vfox.VfoxCommand
}

// Plan is what applying a set of entries would do.
type Plan struct {
	Plugins   []PlanPlugin
	Versions  []PlanVersion
	Uses      []PlanUse
	Env       []PlanEnv
	Conflicts []PlanConflict
	Problems  []PlanProblem
	// Commands are the commands that applying queues, in their order: the plugins to add, the versions to install, the versions
	// to use.
	Commands []PlanCommand
	// Before are the versions in effect before it, which undoing it puts back, by command.
	undo map[int]vfox.VfoxCommand
}

// Empty says that applying the plan would queue nothing.
func (p Plan) Empty() bool { return len(p.Commands) == 0 }

// PlanInput is what a plan is worked out from.
type PlanInput struct {
	Cli       *vfox.Client
	Installed []core.InstalledSdk
	// Registry are the plugins of the registry, and RegistryKnown says that it was read.
	Registry      []core.AvailablePlugin
	RegistryKnown bool
	// Shadows are the programs that run before the commands of vfox, by the plugin.
	Shadows map[string]vfox.Shadow
	// Outside are the SDKs that the computer has besides those of vfox.
	Outside []OutsideSDK
	// Projects are what vfox says of the projects that are listed.
	Projects []Project
}

// homeVariables are the variables that vfox sets for the plugins whose SDK needs one, as far as the application knows them.
var homeVariables = map[string]string{"java": "JAVA_HOME"}

// ComputePlan works out what applying the entries does. It runs nothing.
func ComputePlan(input PlanInput, entries []PlanEntry) Plan {
	var plan Plan
	plan.undo = map[int]vfox.VfoxCommand{}
	installed := func(name string) (core.InstalledSdk, bool) {
		for _, sdk := range input.Installed {
			if strings.EqualFold(sdk.Name, name) {
				return sdk, true
			}
		}
		return core.InstalledSdk{}, false
	}
	var adds, installs, uses []PlanCommand
	var useUndo []vfox.VfoxCommand
	conflicted := map[string]bool{}
	for _, entry := range entries {
		sdk, added := installed(entry.Sdk)
		if added {
			entry.Sdk = sdk.Name
		}
		step := slices.IndexFunc(plan.Plugins, func(p PlanPlugin) bool { return strings.EqualFold(p.Name, entry.Sdk) })
		if step < 0 {
			known := added
			one := PlanPlugin{Name: entry.Sdk, Added: added, Source: entry.Source}
			if listed := slices.IndexFunc(input.Registry, func(p core.AvailablePlugin) bool { return strings.EqualFold(p.Name, entry.Sdk) }); listed >= 0 {
				known = true
				one.Name, one.Official = input.Registry[listed].Name, input.Registry[listed].Official
				if one.Source == "" {
					one.Source = input.Registry[listed].Homepage
				}
			}
			known = known || entry.Source != ""
			one.Known = known
			if !added {
				command, err := input.Cli.AddPlugin(entry.Sdk, entry.Source, "")
				switch {
				case err != nil:
					plan.Problems = append(plan.Problems, PlanProblem{Entry: entry, Reason: err.Error()})
					continue
				case !known && input.RegistryKnown:
					plan.Problems = append(plan.Problems, PlanProblem{Entry: entry, Unknown: true})
					continue
				}
				one.Command = command.CommandLine()
				adds = append(adds, PlanCommand{Line: one.Command, Operation: command.Operation, command: command})
			}
			plan.Plugins = append(plan.Plugins, one)
		}
		if entry.Version == "" {
			continue
		}
		version := PlanVersion{Sdk: entry.Sdk, Version: entry.Version}
		for _, name := range sdk.Versions {
			if name == entry.Version {
				version.Installed = true
			}
		}
		if !version.Installed {
			for _, name := range sdk.Versions {
				if slices.Contains(sdk.Marks[name].Aliases, entry.Version) {
					version.Installed, version.Alias = true, name
				}
			}
		}
		target := cmp.Or(version.Alias, entry.Version)
		version.Linked = sdk.Marks[target].LinkedTo
		for _, project := range input.Projects {
			for _, tool := range project.Tools {
				if strings.EqualFold(tool.Sdk, entry.Sdk) && (tool.Required == entry.Version || tool.Required == target) {
					version.UsedBy = append(version.UsedBy, project.Path)
				}
			}
		}
		install, err := input.Cli.Install(entry.Sdk, entry.Version)
		if err != nil {
			plan.Problems = append(plan.Problems, PlanProblem{Entry: entry, Reason: err.Error()})
			continue
		}
		if !version.Installed && !slices.ContainsFunc(plan.Versions, func(v PlanVersion) bool { return v.Sdk == entry.Sdk && v.Version == entry.Version }) {
			version.Command = install.CommandLine()
			installs = append(installs, PlanCommand{Line: version.Command, Operation: install.Operation, command: install})
		}
		plan.Versions = append(plan.Versions, version)
		if version.Linked != "" {
			plan.Conflicts = append(plan.Conflicts, PlanConflict{Sdk: entry.Sdk, Kind: "linked", Path: version.Linked, Version: target})
		}
		if entry.Scope == "" {
			continue
		}
		use := PlanUse{Sdk: entry.Sdk, Version: entry.Version, Scope: entry.Scope, Project: entry.Project}
		var restore vfox.VfoxCommand
		if entry.Scope == core.UseScopeProject {
			for _, project := range input.Projects {
				if project.Path != entry.Project {
					continue
				}
				for _, tool := range project.Tools {
					if !tool.Legacy && strings.EqualFold(tool.Sdk, entry.Sdk) {
						use.Was = tool.Required
					}
				}
			}
		} else if sdk.HasCurrent {
			use.Was = sdk.Current
		}
		use.Same = use.Was != "" && (use.Was == entry.Version || use.Was == target)
		command, err := input.Cli.Use(entry.Sdk, entry.Version, entry.Scope, entry.Project)
		if err != nil {
			plan.Problems = append(plan.Problems, PlanProblem{Entry: entry, Reason: err.Error()})
			continue
		}
		if use.Was == "" {
			restore, _ = input.Cli.Unuse(entry.Sdk, entry.Scope, entry.Project)
		} else {
			restore, _ = input.Cli.Use(entry.Sdk, use.Was, entry.Scope, entry.Project)
		}
		use.Command = command.CommandLine()
		plan.Uses = append(plan.Uses, use)
		if !use.Same {
			uses = append(uses, PlanCommand{Line: use.Command, Operation: command.Operation, command: command})
			useUndo = append(useUndo, restore)
		}
		if !conflicted[entry.Sdk] {
			conflicted[entry.Sdk] = true
			plan.Env = append(plan.Env, PlanEnv{Sdk: entry.Sdk, Variable: "PATH"})
			if variable := homeVariables[strings.ToLower(entry.Sdk)]; variable != "" {
				plan.Env = append(plan.Env, PlanEnv{Sdk: entry.Sdk, Variable: variable})
			}
			if shadow, ok := input.Shadows[strings.ToLower(entry.Sdk)]; ok {
				plan.Conflicts = append(plan.Conflicts, PlanConflict{Sdk: entry.Sdk, Kind: "shadowed", Path: shadow.Winner, Version: shadow.Version})
			}
			for _, outside := range input.Outside {
				if !strings.EqualFold(outside.Plugin, entry.Sdk) {
					continue
				}
				for _, command := range outside.Commands {
					plan.Conflicts = append(plan.Conflicts, PlanConflict{Sdk: entry.Sdk, Kind: "system", Path: command.Path})
				}
			}
		}
	}
	plan.Commands = slices.Concat(adds, installs, uses)
	// What undoes a use is what was in effect before it; the commands of the installs and of the plugins are undone by their own.
	for i, restore := range useUndo {
		plan.undo[len(adds)+len(installs)+i] = restore
	}
	return plan
}

// PlanFor works out the plan of the entries from what the environment knows now.
func (m *EnvModel) PlanFor(entries []PlanEntry) Plan {
	input := PlanInput{Cli: m.Cli, Shadows: map[string]vfox.Shadow{}}
	input.Installed, _ = m.Installed.Value()
	input.Registry, input.RegistryKnown = m.Registry.Value()
	input.Outside = m.System.Snapshot().Outside
	if report, ok := m.Health(); ok {
		for _, sdk := range input.Installed {
			if shadow, found := report.Shadowing(sdk.Name); found {
				input.Shadows[strings.ToLower(sdk.Name)] = shadow
			}
		}
	}
	for _, ref := range m.Projects.List() {
		if project, ok := m.Projects.Status(ref.Path).Value(); ok {
			input.Projects = append(input.Projects, project)
		}
	}
	return ComputePlan(input, entries)
}

// PlanRun is a plan that was applied: the tasks that it queued.
type PlanRun struct {
	Plan  Plan
	Tasks []*VfoxTask
}

// ErrEmptyPlan reports a plan that has nothing to do.
var ErrEmptyPlan = errors.New("the plan has nothing to do")

// ApplyPlan queues the commands of the plan, in their order.
func (m *EnvModel) ApplyPlan(plan Plan) (*PlanRun, error) {
	if plan.Empty() {
		return nil, ErrEmptyPlan
	}
	run := &PlanRun{Plan: plan}
	for _, command := range plan.Commands {
		run.Tasks = append(run.Tasks, m.Run(command.command))
	}
	return run, nil
}

// Cancel cancels the tasks of the run that have not ended.
func (r *PlanRun) Cancel(m *EnvModel) {
	for _, task := range r.Tasks {
		if task.Status().IsActive() {
			m.Tasks.Cancel(task)
		}
	}
}

// UndoPlan queues what puts back what the tasks of the run that succeeded did, the last first: the versions in effect before, the
// versions that were installed, and the plugins that were added. It returns the tasks, and an error for the commands that could
// not be made.
func (m *EnvModel) UndoPlan(run *PlanRun) ([]*VfoxTask, error) {
	var tasks []*VfoxTask
	var failures []error
	for i := len(run.Tasks) - 1; i >= 0; i-- {
		if run.Tasks[i].Status() != TaskSucceeded {
			continue
		}
		original := run.Plan.Commands[i].command
		var command vfox.VfoxCommand
		var err error
		switch original.Operation {
		case vfox.OperationUse:
			command = run.Plan.undo[i]
		case vfox.OperationInstall:
			command, err = m.Cli.Uninstall(original.Sdk, original.Version)
		case vfox.OperationAddPlugin:
			command, err = m.Cli.RemovePlugin(original.Sdk)
		default:
			continue
		}
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if len(command.Arguments) == 0 {
			continue
		}
		tasks = append(tasks, m.Run(command))
	}
	return tasks, errors.Join(failures...)
}
