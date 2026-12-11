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

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
)

// While a task adds a plugin, updates one or updates them all, the button that starts it is a spinner that says which task
// it waits for.
func TestAButtonWhoseTaskRunsIsASpinner(t *testing.T) {
	for name, c := range map[string]struct {
		task   remote.Task
		button string
		// left are the buttons of that name that stay, which start other tasks.
		left    int
		spinner string
		open    func(*testing.T, *Root, *sdkFake)
	}{
		"a plugin that is added": {
			task:    remote.Task{ID: 1, Operation: remote.OperationAddPlugin, Sdk: "rust", Status: remote.TaskRunning},
			button:  "Add",
			left:    1, // That of zig, which is not being added.
			spinner: "Add plugin rust, Running",
			open: func(_ *testing.T, root *Root, _ *sdkFake) {
				root.App().SelectTab(app.TabToolchain)
				root.App().Push(app.Page{Kind: app.PagePlugins})
			},
		},
		"a plugin that is updated": {
			task:    remote.Task{ID: 1, Operation: remote.OperationUpdatePlugin, Sdk: "go", Status: remote.TaskQueued},
			button:  "Update",
			spinner: "Update go, Queued",
			open:    func(_ *testing.T, root *Root, _ *sdkFake) { root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"}) },
		},
		"every plugin being updated": {
			task:    remote.Task{ID: 1, Operation: remote.OperationUpdateAllPlugins, Status: remote.TaskRunning},
			button:  "Update all",
			spinner: "Update all, Running",
			open:    func(_ *testing.T, root *Root, _ *sdkFake) { root.App().SelectTab(app.TabToolchain) },
		},
	} {
		t.Run(name, func(t *testing.T) {
			fake := sdkDetailFake(t)
			fake.Inventory.Registry = pluginRegistry().Registry
			fake.Tasks = []remote.Task{c.task}
			root := sdkRoot(t, fake)
			tt := sdkWindow(t, root)
			c.open(t, root, fake)
			sdkSettle(tt)
			sdkWait(t, tt, "there is no spinner of "+c.spinner, func() bool {
				_, found := tt.AccessByRole(ui.RoleProgress, c.spinner)
				return found && buttons(root, tt, c.button) == c.left
			})
			sdkShot(t, tt, "busy-"+c.task.Operation)
		})
	}
}
