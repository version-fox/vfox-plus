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
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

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
	// Was is the version in effect there now, empty for none; in a project it is what its project file asks for, or, without
	// one, its .tool-versions. Same says that it is this one already. WasKnown says that Was was read: an empty Was that is not
	// known is no "nothing", and undoing the use does not unuse what is there. WasUnlink says that the project file asks for Was
	// without a symlink (`--unlink`), which putting it back keeps.
	Was       string
	WasKnown  bool
	WasUnlink bool
	Same      bool
	Command   string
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
	// For a project that vfox could not be asked about, it is why, or that it was not asked yet.
	Reason  string
	Unknown bool
}

// PlanCommand is a command that applying the plan queues.
type PlanCommand struct {
	Line      string
	Operation vfox.VfoxOperation
	command   vfox.VfoxCommand
	// restore puts back what a use replaced, and has no arguments where nothing is known to put back: the version that was in
	// effect was not read, or cannot be written back (unwritable). The undo of the plan then leaves the use as it is, and says
	// so.
	restore vfox.VfoxCommand
	// unwritable says that what the use replaces was read and cannot be written back as it was: a version that vfox takes none
	// of, or that of a .tool-versions that a use would not write back (see ProjectTool.comesBack).
	unwritable bool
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
}

// Empty says that applying the plan would queue nothing.
func (p Plan) Empty() bool { return len(p.Commands) == 0 }

// PlanInput is what a plan is worked out from.
type PlanInput struct {
	Cli       *vfox.Client
	Installed []core.InstalledSdk
	// InstalledKnown says that the installed SDKs were read, as RegistryKnown does of the registry. Without it nothing is known
	// of what is in effect globally, and the undo of a global use puts nothing back.
	InstalledKnown bool
	// Registry are the plugins of the registry, and RegistryKnown says that it was read.
	Registry      []core.AvailablePlugin
	RegistryKnown bool
	// Shadows are the programs that run before the commands of vfox, by the plugin.
	Shadows map[string]vfox.Shadow
	// Outside are the SDKs that the computer has besides those of vfox.
	Outside []OutsideSDK
	// Projects are what vfox says of the projects that are listed, those that it could be asked about. A project that an entry
	// uses a version in and that is not here is a problem of the entry, Unreadable says why where it is known.
	Projects []Project
	// Unreadable is why vfox could not be asked about a listed project, by its folder, in its own words.
	Unreadable map[string]string
}

// homeVariables are the variables that vfox sets for the plugins whose SDK needs one, as far as the application knows them.
var homeVariables = map[string]string{"java": "JAVA_HOME"}

// ComputePlan works out what applying the entries does. It runs nothing.
func ComputePlan(input PlanInput, entries []PlanEntry) Plan {
	var plan Plan
	installed := func(name string) (core.InstalledSdk, bool) {
		for _, sdk := range input.Installed {
			if strings.EqualFold(sdk.Name, name) {
				return sdk, true
			}
		}
		return core.InstalledSdk{}, false
	}
	var adds, installs, uses []PlanCommand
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
		// comesBack says that what the use replaces can be put back as it was.
		comesBack := true
		if entry.Scope == core.UseScopeProject {
			// What a project asks for is what vfox said of it: a project that it was not asked about, or could not answer
			// for, has no "nothing" in it, and the use is not planned over a version that may be there.
			index := slices.IndexFunc(input.Projects, func(p Project) bool { return p.Path == entry.Project })
			if index < 0 {
				reason := input.Unreadable[entry.Project]
				if reason == "" {
					reason = projectNotRead
				}
				plan.Problems = append(plan.Problems, PlanProblem{Entry: entry, Reason: reason})
				continue
			}
			use.WasKnown = true
			for _, tool := range input.Projects[index].Tools {
				if tool.replacedByUse() && strings.EqualFold(tool.Sdk, entry.Sdk) {
					use.Was, use.WasUnlink, comesBack = tool.Required, tool.Unlink, tool.comesBack()
				}
			}
		} else {
			use.WasKnown = input.InstalledKnown
			if sdk.HasCurrent {
				use.Was = sdk.Current
			}
		}
		use.Same = use.Was != "" && (use.Was == entry.Version || use.Was == target)
		command, err := input.Cli.Use(entry.Sdk, entry.Version, entry.Scope, entry.Project)
		if err != nil {
			plan.Problems = append(plan.Problems, PlanProblem{Entry: entry, Reason: err.Error()})
			continue
		}
		// What undoes a use is what was in effect before it, with the option that it had: nothing where nothing was, and
		// no command at all where that is not known or cannot be written back, since an unuse of a version that is there takes it
		// away.
		var restore vfox.VfoxCommand
		var unwritable bool
		switch {
		case !use.WasKnown:
		case !comesBack:
			unwritable = true
		case use.Was == "":
			restore, _ = input.Cli.Unuse(entry.Sdk, entry.Scope, entry.Project)
		default:
			var refused error
			restore, refused = input.Cli.UseWithOptions(entry.Sdk, use.Was, entry.Scope, entry.Project, use.WasUnlink && entry.Scope == core.UseScopeProject)
			unwritable = refused != nil
		}
		use.Command = command.CommandLine()
		plan.Uses = append(plan.Uses, use)
		if !use.Same {
			uses = append(uses, PlanCommand{Line: use.Command, Operation: command.Operation, command: command, restore: restore, unwritable: unwritable})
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
	return plan
}

// projectNotRead is why a use in a project is not planned where nothing is known of what the project asks for.
const projectNotRead = "vfox has not said yet what this project asks for"

// PlanFor works out the plan of the entries from what the environment knows now. It reads what is loaded and loads nothing,
// so that it may be called where nothing may wait: what is not loaded reads as unknown, which the plan says (a use in a project
// that was not read is a problem of its entry) and never takes for nothing (what is put back by the undo of a use is only
// what was read). AwaitPlanInputs is what has the lists loaded first.
func (m *EnvModel) PlanFor(entries []PlanEntry) Plan {
	input := PlanInput{Cli: m.Cli, Shadows: map[string]vfox.Shadow{}, Unreadable: map[string]string{}}
	input.Installed, input.InstalledKnown = m.Installed.Value()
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
		status := m.Projects.Status(ref.Path)
		// A load that failed after a good one leaves the value of the good one: what is in it is no longer known to be what
		// is in the project.
		if err := status.Error(); err != nil {
			input.Unreadable[ref.Path] = err.Error()
		} else if project, ok := status.Value(); ok {
			input.Projects = append(input.Projects, project)
		}
	}
	return ComputePlan(input, entries)
}

// planAdvisoryWait is how long AwaitPlanInputs waits for what only adds notes to a plan: the registry, which tells a plugin that
// does not exist, the SDKs of the system, which tell the commands that run before those of vfox, and the projects that the
// plan does not use a version in, which tell which of them ask for the versions of the plan. What has no answer by then is left
// out of the plan, as it is where it cannot be had. The tests shorten it.
var planAdvisoryWait = 10 * time.Second

// AwaitPlanInputs waits until ctx is done for what PlanFor reads, which it has loaded: the installed SDKs, which say what is
// installed and in effect and which a plan cannot be made without; the projects of folders, which say what they ask for, and
// whose failure is the problem of the entry that uses a version in them; and, for no longer than planAdvisoryWait, the
// registry, the SDKs of the system and the other projects. It returns the error that ctx ended it with, or why the installed
// SDKs could not be read: a plan made of what is not read would install what is there and undo what it did not do.
//
// It blocks while vfox answers: run it off the main thread.
func (m *EnvModel) AwaitPlanInputs(ctx context.Context, folders []string) error {
	if !m.Vfox.Availability().Usable() {
		if err := m.Vfox.Error(); err != nil {
			return err
		}
		return errVfoxNotReady
	}
	// The loads that the plan cannot do without start together with those that it can, so that the one wait covers them all.
	installed := m.Installed.EnsureLoaded()
	var required []<-chan struct{}
	asked := map[string]bool{}
	for _, folder := range folders {
		if !asked[folder] {
			asked[folder] = true
			_, done := m.Projects.Ensure(folder)
			required = append(required, done)
		}
	}
	var advisory []<-chan struct{}
	advisory = append(advisory, m.Registry.EnsureLoadedUnlessFailed(planRetryAfter), m.System.Ensure())
	for _, ref := range m.Projects.List() {
		if !asked[ref.Path] {
			_, done := m.Projects.Ensure(ref.Path)
			advisory = append(advisory, done)
		}
	}
	if !awaitAll(ctx, append([]<-chan struct{}{installed}, required...)) {
		return fmt.Errorf("waiting for what vfox says: %w", ctx.Err())
	}
	if _, ok := m.Installed.Value(); !ok || m.Installed.Error() != nil {
		if err := m.Installed.Error(); err != nil {
			return err
		}
		return errVfoxNotReady
	}
	wait, stop := context.WithTimeout(ctx, planAdvisoryWait)
	defer stop()
	awaitAll(wait, advisory)
	return nil
}

// planRetryAfter is how long the registry that failed to load is left alone by the wait for it: a plan that is asked again
// at once would only fail again.
const planRetryAfter = 3 * time.Second

// errVfoxNotReady is why nothing is known of an environment whose vfox cannot be asked.
var errVfoxNotReady = errors.New("vfox is not ready")

// awaitAll waits until every one of done is closed or ctx is, and reports whether they were all closed.
func awaitAll(ctx context.Context, done []<-chan struct{}) bool {
	for _, one := range done {
		select {
		case <-one:
		case <-ctx.Done():
			// A channel that closed in the meantime counts, as the result of a wait for several does.
			select {
			case <-one:
			default:
				return false
			}
		}
	}
	return true
}

// PlanRun is a plan that was applied: the tasks that it queued.
type PlanRun struct {
	Plan  Plan
	Tasks []*VfoxTask

	// mu guards handled, which are the tasks of the run that an undo dealt with: a task that finishes after an undo is
	// taken back by the next one, and none is taken back twice.
	mu      sync.Mutex
	handled map[*VfoxTask]bool
}

// ErrEmptyPlan reports a plan that has nothing to do.
var ErrEmptyPlan = errors.New("the plan has nothing to do")

// ApplyPlan queues the commands of the plan, in their order. The installations and the additions of plugins are queued
// watched: the queue reads the SDKs that are installed just before each one starts and just after it succeeded, which is what
// its undo takes back (see UndoPlanRun).
func (m *EnvModel) ApplyPlan(plan Plan) (*PlanRun, error) {
	if plan.Empty() {
		return nil, ErrEmptyPlan
	}
	run := &PlanRun{Plan: plan, handled: map[*VfoxTask]bool{}}
	for _, command := range plan.Commands {
		switch command.command.Operation {
		case vfox.OperationInstall, vfox.OperationAddPlugin:
			run.Tasks = append(run.Tasks, m.Tasks.EnqueueWatched(command.command))
		default:
			run.Tasks = append(run.Tasks, m.Run(command.command))
		}
	}
	return run, nil
}

// TakenBack reports whether the run was taken back: one of its tasks was, and none that succeeded is left to be (see
// UndoPlanRun). A task that has not finished is left to be, as it may yet succeed.
func (r *PlanRun) TakenBack() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.handled) == 0 {
		return false
	}
	for _, task := range r.Tasks {
		if !r.handled[task] && (task.Status().IsActive() || task.Status() == TaskSucceeded) {
			return false
		}
	}
	return true
}

// Cancel cancels the tasks of the run that have not ended.
func (r *PlanRun) Cancel(m *EnvModel) {
	for _, task := range r.Tasks {
		if task.Status().IsActive() {
			m.Tasks.Cancel(task)
		}
	}
}

// UndoReason is why a task of a run that succeeded is not taken back.
type UndoReason string

// The reasons that a task is not taken back. In each of them taking it back would be a guess about what is on the computer,
// and a wrong guess takes away what the person had: so none is made.
const (
	// UndoUnknown: what was there before the task was not read, so that there is nothing to put back: the version that a use
	// replaced, the SDKs that were there before an installation.
	UndoUnknown UndoReason = "unknown"
	// UndoUnwritable: what a use replaced was read and cannot be written back as it was, such as a partial version of a
	// .tool-versions (see PlanCommand.unwritable).
	UndoUnwritable UndoReason = "unwritable"
	// UndoAmbiguous: an installation that did not add exactly one version, the one that is taken away, so that there is no
	// telling which of them it made.
	UndoAmbiguous UndoReason = "ambiguous"
	// UndoInvalid: vfox does not take the name of what is to be taken away.
	UndoInvalid UndoReason = "invalid"
)

// UndoSkip is a task of a run that succeeded and is not taken back.
type UndoSkip struct {
	Task *VfoxTask
	// Line is the command line of the task, which is what is not taken back.
	Line   string
	Reason UndoReason
	// Err is why the name of what is taken away is none that vfox takes, for UndoInvalid.
	Err error
}

// ErrUndoSkipped reports that an undo did not take back everything that it was asked to (see UndoSkippedError).
var ErrUndoSkipped = errors.New("not everything was taken back")

// UndoSkippedError lists the tasks that an undo of a plan did not take back, and why. It is an ErrUndoSkipped.
type UndoSkippedError struct {
	Skipped []UndoSkip
}

func (e *UndoSkippedError) Error() string {
	lines := make([]string, 0, len(e.Skipped))
	for _, skip := range e.Skipped {
		lines = append(lines, skip.Line+": "+skip.Message())
	}
	return "Not taken back: " + strings.Join(lines, "; ")
}

// Is makes the error an ErrUndoSkipped.
func (e *UndoSkippedError) Is(target error) bool { return target == ErrUndoSkipped }

// Message says why the task is not taken back, in words.
func (s UndoSkip) Message() string {
	switch s.Reason {
	case UndoUnwritable:
		return "the version used before can't be written back"
	case UndoAmbiguous:
		return "it did not install exactly one version"
	case UndoInvalid:
		if s.Err != nil {
			return s.Err.Error()
		}
		return "vfox does not take the name"
	}
	return "what was there before is not known"
}

// PlanUndo is what taking back a run did.
type PlanUndo struct {
	// Tasks are the tasks that take back, the last of the run first.
	Tasks []*VfoxTask
	// Undone are the tasks of the run that were dealt with, in the order of the run: those that Tasks take back, and those that
	// left nothing to take back, such as the installation of a version that was there. A task is dealt with once.
	Undone []*VfoxTask
	// Skipped are the tasks of the run that succeeded and are not taken back, which are dealt with all the same.
	Skipped []UndoSkip
}

// UndoPlan is UndoPlanRun for a caller that wants the tasks: the error says the commands that could not be made, and, as an
// ErrUndoSkipped, the tasks that were not taken back.
func (m *EnvModel) UndoPlan(run *PlanRun) ([]*VfoxTask, error) {
	undo, err := m.UndoPlanRun(run)
	if len(undo.Skipped) > 0 {
		err = errors.Join(err, &UndoSkippedError{Skipped: undo.Skipped})
	}
	return undo.Tasks, err
}

// UndoPlanRun queues what puts back what the tasks of the run that succeeded did, the last first, for the tasks that no undo
// dealt with yet: the versions in effect before (a use is put back as it was, with its `--unlink`), the versions that the
// installations added, and the plugins that were added. A task that has not finished is left for a later undo.
//
// What is taken away is what is known to be the plan's own. A version is uninstalled when the SDKs that were read before its
// installation started and after it succeeded differ by exactly it (`latest` and `22` are the names that vfox resolves, and
// what it made of them is what is taken away), a plugin is removed when it was not there before its addition, and a use is
// put back where what it replaced was read. Where that is not known, the task is not taken back, and it is in Skipped.
func (m *EnvModel) UndoPlanRun(run *PlanRun) (PlanUndo, error) {
	run.mu.Lock()
	defer run.mu.Unlock()
	if run.handled == nil {
		run.handled = map[*VfoxTask]bool{}
	}
	var undo PlanUndo
	var failures []error
	for i := len(run.Tasks) - 1; i >= 0; i-- {
		task := run.Tasks[i]
		// A task that has not been announced as finished has not read what an undo of it stands on, and is for the next one.
		if task.Status() != TaskSucceeded || !task.finished() || run.handled[task] {
			continue
		}
		run.handled[task] = true
		command, skip := m.undoOf(run, i)
		switch {
		case skip != nil:
			undo.Skipped = append(undo.Skipped, *skip)
			if skip.Err != nil {
				failures = append(failures, skip.Err)
			}
		case len(command.Arguments) > 0:
			undo.Tasks = append(undo.Tasks, m.Run(command))
		}
		undo.Undone = append(undo.Undone, task)
	}
	slices.Reverse(undo.Undone)
	return undo, errors.Join(failures...)
}

// undoOf is the command that takes back the task i of the run: none for a task that left nothing to take back, and the reason
// that it is not for one that left something that is not known well enough.
func (m *EnvModel) undoOf(run *PlanRun, i int) (vfox.VfoxCommand, *UndoSkip) {
	task, planned := run.Tasks[i], run.Plan.Commands[i]
	skip := func(reason UndoReason, err error) (vfox.VfoxCommand, *UndoSkip) {
		return vfox.VfoxCommand{}, &UndoSkip{Task: task, Line: planned.Line, Reason: reason, Err: err}
	}
	switch planned.command.Operation {
	case vfox.OperationUse:
		if len(planned.restore.Arguments) == 0 {
			reason := UndoUnknown
			if planned.unwritable {
				reason = UndoUnwritable
			}
			return skip(reason, nil)
		}
		return planned.restore, nil
	case vfox.OperationInstall:
		around := task.Around()
		if !around.BeforeKnown || !around.AfterKnown {
			return skip(UndoUnknown, nil)
		}
		// Only what was not there before the installation is taken away: one that finds a version there already says so and
		// succeeds, and then it has added nothing.
		before, _ := versionsOf(around.Before, planned.command.Sdk)
		after, _ := versionsOf(around.After, planned.command.Sdk)
		added := slices.DeleteFunc(slices.Clone(after), func(version string) bool { return slices.Contains(before, version) })
		switch len(added) {
		case 0:
			return vfox.VfoxCommand{}, nil
		case 1:
			command, err := m.Cli.Uninstall(planned.command.Sdk, added[0])
			if err != nil {
				return skip(UndoInvalid, err)
			}
			return command, nil
		}
		return skip(UndoAmbiguous, nil)
	case vfox.OperationAddPlugin:
		around := task.Around()
		if !around.BeforeKnown || !around.AfterKnown {
			return skip(UndoUnknown, nil)
		}
		// A plugin that was there is no plugin that the plan added, and removing it takes its versions with it.
		_, was := versionsOf(around.Before, planned.command.Sdk)
		_, is := versionsOf(around.After, planned.command.Sdk)
		if was || !is {
			return vfox.VfoxCommand{}, nil
		}
		command, err := m.Cli.RemovePlugin(planned.command.Sdk)
		if err != nil {
			return skip(UndoInvalid, err)
		}
		return command, nil
	}
	return vfox.VfoxCommand{}, nil
}

// versionsOf is the versions of the plugin called name among installed, and whether the plugin is there.
func versionsOf(installed []core.InstalledSdk, name string) ([]string, bool) {
	for _, sdk := range installed {
		if strings.EqualFold(sdk.Name, name) {
			return sdk.Versions, true
		}
	}
	return nil, false
}
