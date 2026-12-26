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

// What takes something away that putting back costs nothing, such as giving up a global version, asks no question: it is
// done at once, and once it is, a snack bar says so with Undo (docs/en/dev/ui-spec.md#undo). The Undo goes on in the
// environment of the action, whatever the pages show by then, and what it leaves as it is is said with what it is
// (notUndone). The bar stays as the pages show another environment, and names the one of the action then (elsewhere).

package ui

import (
	"slices"
	"strings"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// undoValue is what an Undo writes back. unlink matters only for a project use.
type undoValue struct {
	value  string
	unlink bool
}

// undoable is a value of an environment that an action takes away and that its Undo writes back: the global version of a
// plugin, what an alias stands for, or the version that a project asks for.
type undoable struct {
	// sdk is the plugin that it is of.
	sdk string
	// read reads what is there, empty for nothing.
	read func() (undoValue, error)
	// writes is what a command of the plugin writes there, empty where it takes away what is there, and false for one
	// that writes something else.
	writes func(vfox.VfoxCommand) (undoValue, bool)
	// restore makes the command that writes value there, keeping the project's
	// unlink option when it had one.
	restore func(value string, unlink bool) (vfox.VfoxCommand, error)
}

// written is what command writes there, and false for one that writes something else.
func (u undoable) written(command vfox.VfoxCommand) (undoValue, bool) {
	if !strings.EqualFold(command.Sdk, u.sdk) {
		return undoValue{}, false
	}
	return u.writes(command)
}

// changedBy says of a command whether it changes what an Undo is to write back, which is value, as the web interface
// does: one that writes value changes nothing of it, and one that writes something else there, that takes the version
// away, or the plugin, does.
func (u undoable) changedBy(value undoValue) func(vfox.VfoxCommand) bool {
	return func(command vfox.VfoxCommand) bool {
		if !strings.EqualFold(command.Sdk, u.sdk) {
			return false
		}
		switch command.Operation {
		case vfox.OperationRemovePlugin:
			return true
		case vfox.OperationUninstall:
			return command.Version == value.value
		}
		written, ok := u.writes(command)
		return ok && written != value
	}
}

// runUndoably queues the command in the environment of model, as runIn does, which takes of away, and once it has
// succeeded says said, with the button that writes back what the command took away: shown, which the page says is there,
// or what was asked for before it and had not run yet. It writes nothing where the value was set since (unlessChanged),
// or a command that changes it was queued since. item names what the command takes away, for what is said where the Undo
// leaves it (notUndone).
func (a *App) runUndoably(model *state.EnvModel, command vfox.VfoxCommand, err error, said, shown, item string, of undoable) {
	// What waits or runs now writes before the command does; the newest is listed first.
	var before []*state.VfoxTask
	for _, task := range model.Tasks.Tasks() {
		if _, ok := of.written(task.Command); ok && task.Status().IsActive() {
			before = append(before, task)
		}
	}
	task, queued := a.queueTask(model, command, err)
	if !queued {
		return
	}
	if a.undos == nil {
		a.undos = map[*state.VfoxTask]func() kit.Snack{}
	}
	a.undos[task] = func() kit.Snack {
		// They have ended by now, as an environment runs one task at a time: what the last one that succeeded wrote is
		// what the command took away. A command that is queued or runs already is its own task, which is not before it.
		value := undoValue{value: shown}
		for _, earlier := range before {
			if earlier != task && earlier.Status() == state.TaskSucceeded {
				value, _ = of.written(earlier.Command)
				break
			}
		}
		// The computer read what the command took as it ran, under its locks. That is the value to write back even
		// where the page still showed an older one because a terminal changed it before this action. If it could not
		// read the value, nothing is written rather than risking a stale page value.
		if command.TakesAway() {
			taken, ready, known := task.Taken()
			if !ready || !known {
				return a.notUndoneSnack(model, item, a.T("undoUnchecked"))
			}
			value = undoValue{value: taken.Version, unlink: taken.Unlink}
			if value.value == "" {
				return a.notUndoneSnack(model, item, a.T("undoNothingToRestore"))
			}
		}
		// Where there was nothing, there is nothing to write back.
		if value.value == "" {
			return kit.Snack{Text: said, Where: a.elsewhere(model)}
		}
		changed := queuedSince(model, task, of.changedBy(value))
		refused := func(reason string) { a.notUndone(model, item, reason) }
		return kit.Snack{Text: said, Action: a.T("actionUndo"), Where: a.elsewhere(model), OnAction: a.unlessChanged(of.read, changed, refused, func() {
			again, err := of.restore(value.value, value.unlink)
			a.putBack(model, item, again, err)
		})}
	}
}

// putBack queues the command that an Undo writes with, in the environment of model, the one of the action, and says of item why it
// could not.
func (a *App) putBack(model *state.EnvModel, item string, command vfox.VfoxCommand, err error) {
	switch {
	case err != nil:
		a.notUndone(model, item, a.describeError(err))
	case model.Vfox.Availability() == state.VfoxOutdated:
		a.notUndone(model, item, a.T("environmentReadOnly"))
	default:
		model.Run(command)
	}
}

// notUndone says why an Undo leaves what item names, of the environment of model, as it is.
func (a *App) notUndone(model *state.EnvModel, item, reason string) {
	a.env.ShowSnackbar(a.notUndoneSnack(model, item, reason))
}

// notUndoneSnack is the message of notUndone: what is left and why, with the name of the environment while the pages show
// another one. It stays until it is dismissed, as what was not taken back would pass for what was.
func (a *App) notUndoneSnack(model *state.EnvModel, item, reason string) kit.Snack {
	return a.stayingOf(model, a.T("undoAbout", "name", item, "reason", reason))
}

// stayingOf is the snack bar of text about what was done in the environment of model, which is named while the pages show
// another one, that stays until it is dismissed.
func (a *App) stayingOf(model *state.EnvModel, text string) kit.Snack {
	return kit.Snack{Text: text, Persist: true, Closable: true, CloseLabel: a.T("actionClose"), Where: a.elsewhere(model)}
}

// queuedSince reports whether a task that was queued after task changes what it changed, as changes says of its command:
// one that waits or runs, which the value does not show yet, or one that has done it.
func queuedSince(model *state.EnvModel, task *state.VfoxTask, changes func(vfox.VfoxCommand) bool) func() bool {
	return func() bool {
		return slices.ContainsFunc(model.Tasks.Tasks(), func(other *state.VfoxTask) bool {
			status := other.Status()
			return other.ID > task.ID && (status.IsActive() || status == state.TaskSucceeded) && changes(other.Command)
		})
	}
}

// unlessChanged is the Undo of what has just been done, which left what read reads: it reads it now, and again once
// pressed, and runs restore only where both say the same and changed does not say that it was asked to change since. What
// was set since, here or elsewhere, is left as it is, which refused says why of, as it does where it cannot be read.
func (a *App) unlessChanged(read func() (undoValue, error), changed func() bool, refused func(reason string), restore func()) func() {
	type answer struct {
		value undoValue
		err   error
	}
	left := make(chan answer, 1)
	go func() {
		value, err := read()
		left <- answer{value, err}
	}()
	return func() {
		go func() {
			done := <-left
			value, err := read()
			a.post(func() {
				switch {
				case done.err != nil || err != nil:
					refused(a.T("undoUnchecked"))
				case value != done.value || changed():
					refused(a.T("undoChangedSince"))
				default:
					restore()
				}
			})
		}()
	}
}

// globalVersion is the version of the plugin name that is in use everywhere.
func globalVersion(model *state.EnvModel, name string) undoable {
	return undoable{
		sdk: name,
		read: func() (undoValue, error) {
			installed, err := model.Cli.InstalledSdks()
			for _, sdk := range installed {
				if sdk.Name == name {
					return undoValue{value: sdk.Current}, err
				}
			}
			return undoValue{}, err
		},
		writes: func(command vfox.VfoxCommand) (undoValue, bool) {
			switch command.Operation {
			case vfox.OperationUse:
				// The directory is that of a project: the global scope has none.
				return undoValue{value: command.Version}, command.WorkingDirectory == ""
			case vfox.OperationInstallUse:
				return undoValue{value: command.Version}, true
			case vfox.OperationUnuse:
				return undoValue{}, command.WorkingDirectory == ""
			}
			return undoValue{}, false
		},
		restore: func(version string, _ bool) (vfox.VfoxCommand, error) {
			return model.Cli.Use(name, version, core.UseScopeGlobal, "")
		},
	}
}

// aliasTarget is the version that the alias of the plugin name stands for.
func aliasTarget(model *state.EnvModel, name, alias string) undoable {
	return undoable{
		sdk: name,
		read: func() (undoValue, error) {
			aliases, err := model.Cli.Aliases(name)
			for _, one := range aliases {
				if one.Sdk == name && one.Alias == alias {
					_, version, found := strings.Cut(one.Target, "@")
					if !found {
						version = one.Target
					}
					return undoValue{value: version}, err
				}
			}
			return undoValue{}, err
		},
		writes: func(command vfox.VfoxCommand) (undoValue, bool) {
			if command.Alias() != alias {
				return undoValue{}, false
			}
			if command.Operation == vfox.OperationAliasUnset {
				return undoValue{}, true
			}
			return undoValue{value: command.Version}, true
		},
		restore: func(version string, _ bool) (vfox.VfoxCommand, error) {
			return model.Cli.AliasSet(name, alias, version)
		},
	}
}

// requiredVersion is the version of sdk that the .vfox.toml of the project in folder asks for.
func requiredVersion(model *state.EnvModel, folder, sdk string) undoable {
	goos := model.Cli.LaunchConfig().OS
	return undoable{
		sdk: sdk,
		read: func() (undoValue, error) {
			resource, _ := model.Projects.Ensure(folder)
			<-resource.Load()
			if err := resource.Error(); err != nil {
				return undoValue{}, err
			}
			project, _ := resource.Value()
			for _, tool := range project.Tools {
				if !tool.Legacy && strings.EqualFold(tool.Sdk, sdk) {
					return undoValue{value: tool.Required, unlink: tool.Unlink}, nil
				}
			}
			return undoValue{}, nil
		},
		writes: func(command vfox.VfoxCommand) (undoValue, bool) {
			if !sameFolder(goos, command.WorkingDirectory, folder) {
				return undoValue{}, false
			}
			switch command.Operation {
			case vfox.OperationUse:
				return undoValue{value: command.Version, unlink: command.Unlink}, true
			case vfox.OperationUnuse:
				return undoValue{}, true
			}
			return undoValue{}, false
		},
		restore: func(version string, unlink bool) (vfox.VfoxCommand, error) {
			return model.Cli.UseWithOptions(sdk, version, core.UseScopeProject, folder, unlink)
		},
	}
}

// configValue reads the value of the key of the configuration of vfox.
func configValue(model *state.EnvModel, key string) func() (undoValue, error) {
	return func() (undoValue, error) {
		entries, err := model.Cli.ConfigEntries()
		for _, entry := range entries {
			if entry.Key == key {
				return undoValue{value: entry.Value}, err
			}
		}
		return undoValue{}, err
	}
}
