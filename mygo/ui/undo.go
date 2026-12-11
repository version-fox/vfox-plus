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
// done at once, and once it is, a snack bar says so with Undo (docs/en/dev/ui-spec.md#undo).

package ui

import (
	"slices"
	"strings"

	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// runUndoably queues the command in the environment of model, as runIn does, and once it has succeeded says said, with
// the button that puts back what was there by queueing what restore makes, unless what read reads was set since
// (unlessChanged), or a command that changes it, as changes says of one, was queued since.
func (a *App) runUndoably(
	model *state.EnvModel, command vfox.VfoxCommand, err error, said string, read func() (string, error),
	changes func(vfox.VfoxCommand) bool, restore func() (vfox.VfoxCommand, error),
) {
	task, queued := a.queueTask(model, command, err)
	if !queued {
		return
	}
	if a.undos == nil {
		a.undos = map[*state.VfoxTask]func() kit.Snack{}
	}
	a.undos[task] = func() kit.Snack {
		return kit.Snack{Text: said, Action: a.T("actionUndo"), OnAction: a.unlessChanged(read, queuedSince(model, task, changes), func() {
			again, err := restore()
			a.runIn(model, again, err)
		})}
	}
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

// What follows says of a command whether it changes what an Undo is to write back, as the web interface does: a command
// that writes the version that the Undo writes back changes nothing of it, and one that takes that version away, or the
// plugin, does.

// changesGlobalVersion is for the Undo that puts version of the plugin name in use everywhere again.
func changesGlobalVersion(name, version string) func(vfox.VfoxCommand) bool {
	return func(command vfox.VfoxCommand) bool {
		if command.Sdk != name {
			return false
		}
		switch command.Operation {
		case vfox.OperationUse:
			// The directory is that of a project: the global scope has none.
			return command.WorkingDirectory == "" && command.Version != version
		case vfox.OperationInstallUse:
			return command.Version != version
		case vfox.OperationUnuse:
			return command.WorkingDirectory == ""
		case vfox.OperationUninstall:
			return command.Version == version
		case vfox.OperationRemovePlugin:
			return true
		}
		return false
	}
}

// changesAlias is for the Undo that has alias of the plugin name stand for version again.
func changesAlias(name, alias, version string) func(vfox.VfoxCommand) bool {
	return func(command vfox.VfoxCommand) bool {
		if command.Sdk != name {
			return false
		}
		switch command.Operation {
		case vfox.OperationRemovePlugin:
			return true
		case vfox.OperationUninstall:
			return command.Version == version
		}
		return command.Alias() == alias && (command.Operation == vfox.OperationAliasUnset || command.Version != version)
	}
}

// changesTool is for the Undo that has the project in folder, on a machine of goos, ask for version of sdk again.
func changesTool(goos, folder, sdk, version string) func(vfox.VfoxCommand) bool {
	return func(command vfox.VfoxCommand) bool {
		if !strings.EqualFold(command.Sdk, sdk) {
			return false
		}
		switch command.Operation {
		case vfox.OperationUse:
			return sameFolder(goos, command.WorkingDirectory, folder) && command.Version != version
		case vfox.OperationUnuse:
			return sameFolder(goos, command.WorkingDirectory, folder)
		case vfox.OperationUninstall:
			return command.Version == version
		case vfox.OperationRemovePlugin:
			return true
		}
		return false
	}
}

// unlessChanged is the Undo of what has just been done, which left what read reads: it reads it now, and again once
// pressed, and runs restore only where both say the same and changed does not say that it was asked to change since. What
// was set since, here or elsewhere, is left as it is, which is said.
func (a *App) unlessChanged(read func() (string, error), changed func() bool, restore func()) func() {
	type answer struct {
		value string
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
				case done.err != nil:
					a.mustSee(a.describeError(done.err))
				case err != nil:
					a.mustSee(a.describeError(err))
				case value != done.value || changed():
					a.mustSee(a.T("undoChangedSince"))
				default:
					restore()
				}
			})
		}()
	}
}

// globalVersion reads the version of the plugin name that is in use, empty for none.
func globalVersion(model *state.EnvModel, name string) func() (string, error) {
	return func() (string, error) {
		installed, err := model.Cli.InstalledSdks()
		for _, sdk := range installed {
			if sdk.Name == name {
				return sdk.Current, err
			}
		}
		return "", err
	}
}

// aliasTarget reads what the alias of the plugin name stands for, empty where there is none.
func aliasTarget(model *state.EnvModel, name, alias string) func() (string, error) {
	return func() (string, error) {
		aliases, err := model.Cli.Aliases(name)
		for _, one := range aliases {
			if one.Sdk == name && one.Alias == alias {
				return one.Target, err
			}
		}
		return "", err
	}
}

// requiredVersion reads the version of sdk that the .vfox.toml of the project in folder asks for, empty for none.
func requiredVersion(model *state.EnvModel, folder, sdk string) func() (string, error) {
	return func() (string, error) {
		resource, _ := model.Projects.Ensure(folder)
		<-resource.Load()
		if err := resource.Error(); err != nil {
			return "", err
		}
		project, _ := resource.Value()
		for _, tool := range project.Tools {
			if !tool.Legacy && strings.EqualFold(tool.Sdk, sdk) {
				return tool.Required, nil
			}
		}
		return "", nil
	}
}

// configValue reads the value of the key of the configuration of vfox.
func configValue(model *state.EnvModel, key string) func() (string, error) {
	return func() (string, error) {
		entries, err := model.Cli.ConfigEntries()
		for _, entry := range entries {
			if entry.Key == key {
				return entry.Value, err
			}
		}
		return "", err
	}
}
