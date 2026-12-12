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
	"strconv"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
)

// The progress of a task does not make every row of a list of versions again: what it costs does not grow with how many
// versions the list has, so that a long list stays quick while something installs.
func TestTheProgressOfATaskDoesNotMakeTheRowsAgain(t *testing.T) {
	// work is how many times the window ran its bindings as one task got on.
	work := func(t *testing.T, page app.Page, count int) int {
		t.Helper()
		fake := sdkDetailFake(t)
		var installed []string
		var available []remote.AvailableVersion
		for i := range count {
			installed = append(installed, "1."+strconv.Itoa(i)+".0")
			available = append(available, remote.AvailableVersion{Version: "1." + strconv.Itoa(i) + ".0"})
		}
		fake.Inventory.Installed.Value[0].Versions = installed
		fake.Inventory.Installed.Value[0].Current = installed[0]
		fake.Versions = map[string][]remote.AvailableVersion{"go": available}
		half := 0.1
		fake.Tasks = []remote.Task{{
			ID: 1, Operation: remote.OperationInstall, Sdk: "go", Version: "1.0.0", Status: remote.TaskRunning, Progress: &half,
			CommandLine: "vfox install go@1.0.0", CreatedAt: "2026-11-29T10:00:00Z", Log: []string{},
		}}
		root := sdkRoot(t, fake)
		tt := sdkWindow(t, root)
		root.App().Push(page)
		sdkSettle(tt)
		sdkWait(t, tt, "the task is not shown", func() bool { return len(fake.Requests("GET", "/api/tasks")) > 0 })
		sdkWaitText(t, tt, "1.1.0")
		sdkSettle(tt)
		asked := len(fake.Requests("GET", "/api/tasks"))
		before := tt.Stats().Bindings
		change(fake, func() {
			next := 0.6
			fake.Tasks[0].Progress = &next
		})
		fake.events <- [2]string{remote.EventTask, "{}"}
		sdkWait(t, tt, "the tasks are not read again", func() bool { return len(fake.Requests("GET", "/api/tasks")) > asked })
		sdkSettle(tt)
		return tt.Stats().Bindings - before
	}
	for name, page := range map[string]app.Page{
		"the installed versions":   {Kind: app.PageSDK, Name: "go"},
		"the versions to download": {Kind: app.PageDownload, Name: "go"},
	} {
		t.Run(name, func(t *testing.T) {
			few, many := work(t, page, 5), work(t, page, 40)
			t.Logf("bindings run for a step of progress: %d with 5 versions, %d with 40", few, many)
			if many > few+60 {
				t.Errorf("a step of progress ran %d bindings with 40 versions and %d with 5", many, few)
			}
		})
	}
}
