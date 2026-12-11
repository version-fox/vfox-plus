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

package screens

// What an Undo checks before it writes: it writes back what was there before only while what the action wrote is still
// there, so that a change made since, on the computer or from another device, stays (docs/en/dev/ui-spec.md#undo).

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// unchanged reports whether what an action wrote at place is there still.
type unchanged func(ctx context.Context, place app.Place) (bool, error)

// undoTask queues undo, which takes back the task with id that was started at place. A task that failed or was stopped
// changed nothing that undo should write back. Where what undo writes was changed since the task, by a task that was
// started after it, or, once it has ended, in what the computer has, nothing is written, and the person is told. A task
// that has not ended has written nothing yet, and undo runs after it.
func (r *Root) undoTask(ctx context.Context, place app.Place, id int, undo remote.TaskRequest, still unchanged) error {
	// What the phone has asked for and the computer has not answered may not be in its list of tasks. It is read before the
	// list, which has it once it is answered.
	asked := r.service.Asking(place)
	task, err := r.service.TaskAt(ctx, place, id)
	ended := true
	switch {
	case errors.Is(err, remote.ErrNotFound):
		// The task was cleared from the list, which it left only once it had ended.
	case err != nil:
		return err
	case taskActive(task.Status):
		ended = false
	case task.Status != remote.TaskSucceeded:
		return nil
	}
	tasks, err := r.service.TasksAt(ctx, place)
	if err != nil {
		return err
	}
	same := !overtaken(undo, place.Environment, id, tasks, asked)
	if same && ended {
		if same, err = still(ctx, place); err != nil {
			return err
		}
	}
	if !same {
		r.sayNotUndone("undoChangedSince")
		return nil
	}
	_, err = r.service.StartTaskAt(ctx, place, undo)
	return err
}

// overtaken reports whether what request writes in environment was written, or is to be, since the task with id was
// started: by a task that was started after it and has neither failed nor been stopped, or by one that is asked for and not
// answered. One that waits or runs has written nothing yet that could be read, and one that has succeeded may have put back
// what the action had written.
func overtaken(request remote.TaskRequest, environment string, id int, tasks []remote.Task, asked []remote.TaskRequest) bool {
	return slices.ContainsFunc(asked, func(a remote.TaskRequest) bool {
		operation := a.Operation
		if operation == remote.RequestInstall && a.Use {
			operation = remote.OperationInstallUse
		}
		return writesSame(remote.Task{Operation: operation, Sdk: a.Sdk, Alias: a.Alias, Path: a.Path}, request)
	}) || slices.ContainsFunc(tasks, func(t remote.Task) bool {
		return t.ID > id && taskEnvironment(t) == environment && (taskActive(t.Status) || t.Status == remote.TaskSucceeded) &&
			writesSame(t, request)
	})
}

// writesSame reports whether task writes what request writes: an alias of a plugin, the global version of one, or the
// version that a project asks for. A computer with an older vfox+ names no folder for a task, so that a use in a project
// counts as one of the global version there.
func writesSame(task remote.Task, request remote.TaskRequest) bool {
	if !strings.EqualFold(task.Sdk, request.Sdk) {
		return false
	}
	switch request.Operation {
	case remote.RequestAliasSet:
		return (task.Operation == remote.OperationAliasSet || task.Operation == remote.OperationAliasUnset) && task.Alias == request.Alias
	case remote.RequestUse:
		switch task.Operation {
		case remote.OperationUse, remote.OperationUnuse:
			return task.Path == request.Path
		case remote.OperationInstallUse:
			return request.Path == ""
		}
	}
	return false
}

// undoGroup is the group of the snack bars that offer to undo what was done to one thing of place, such as an alias of a
// plugin: the last of them is the one that stands, as an older one would write back what was there before the one that it
// is of.
func undoGroup(place app.Place, thing ...string) string {
	return "undo:" + strconv.Itoa(place.Computer) + "/" + place.Environment + "/" + strings.Join(thing, "/")
}

// sayNotUndone says, with the message of key, why an Undo wrote nothing, in a snack bar that what comes after it, such as
// how a task ended, does not push out. It is called from any goroutine.
func (r *Root) sayNotUndone(key string) {
	r.later(func() { r.env.ShowSnackbar(kit.Snack{Text: once(key), Keep: true}) })
}

// noGlobalVersion is that the plugin name is installed and has no global version, as giving it up left it.
func (r *Root) noGlobalVersion(name string) unchanged {
	return func(ctx context.Context, place app.Place) (bool, error) {
		inventory, err := r.service.InventoryAt(ctx, place)
		sdk, installed := sdkFindInstalled(inventory.Installed.Value, name)
		return installed && !sdk.HasCurrent, err
	}
}

// noAlias is that the plugin name has no alias of that name, as removing it left it.
func (r *Root) noAlias(name, alias string) unchanged {
	return func(ctx context.Context, place app.Place) (bool, error) {
		aliases, err := r.service.AliasesAt(ctx, place, name)
		return !slices.ContainsFunc(aliases, func(a remote.VersionAlias) bool { return a.Alias == alias }), err
	}
}

// noTool is that the project in path asks for no version of sdk in its .vfox.toml, as taking it out left it. A version
// file such as .tool-versions may name it all the same.
func (r *Root) noTool(path, sdk string) unchanged {
	return func(ctx context.Context, place app.Place) (bool, error) {
		list, err := r.service.ProjectsAt(ctx, place)
		project, listed := list.Find(path)
		return listed && !slices.ContainsFunc(project.Tools, func(t remote.ProjectTool) bool {
			return !t.Legacy && strings.EqualFold(t.Sdk, sdk)
		}), err
	}
}

// configAt is what the key of the configuration of vfox is set to as the computer has it now, at place, empty where it
// is not set, and an error where the computer cannot read the configuration.
func (r *Root) configAt(ctx context.Context, place app.Place, key string) (string, error) {
	inventory, err := r.service.InventoryAt(ctx, place)
	if config := inventory.Config; err == nil && (config.Loading || config.Error != "") {
		err = fmt.Errorf("the configuration of vfox cannot be read: %s", config.Error)
	}
	return sdkConfigValue(inventory, key), err
}
