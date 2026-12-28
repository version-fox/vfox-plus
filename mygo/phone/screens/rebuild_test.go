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
//
// The window asks for less motion, which is what makes the count the step's alone: no spring of a row that comes in, and no turn of
// the refresh icon of the overview below the page, which turns while the overview loads and comes to rest as the loads end, is in
// the frames that the bindings are counted in. That icon turned for two minutes in the opens of the page in which the overview was
// still loading as the page covered it (TestTheOverviewThatAPageCoversWhileItLoadsComesToRestOnceItHasLoaded), and ran bindings in
// each frame of the two seconds that the test lets pass after the step: about a thousand where the step costs 54.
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
		tt.SetReduceMotion(true)
		root.App().Push(page)
		sdkSettle(tt)
		// The dock says how far the task has come once the window has the answer of the computer, which the request that reached the
		// computer does not say: the answer is read by a goroutine, and the work of applying it was counted in or out of the step by
		// the time that it took.
		sdkWaitText(t, tt, "Downloading 10%")
		sdkWaitText(t, tt, "1.1.0")
		sdkSettle(tt)
		if tt.Animating() {
			t.Fatalf("the window still moves with %d versions before the step of progress, so that the count would be that of its motion", count)
		}
		before := tt.Stats().Bindings
		change(fake, func() {
			next := 0.6
			fake.Tasks[0].Progress = &next
		})
		fake.events <- [2]string{remote.EventTask, "{}"}
		sdkWaitText(t, tt, "Downloading 60%")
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
			// The two lists cost the same to the binding (two hundred runs gave the same count for both, 54 and 62 on the two pages). A
			// binding more in each row is 35 more here, which ten leaves no room for.
			if many > few+10 {
				t.Errorf("a step of progress ran %d bindings with 40 versions and %d with 5", many, few)
			}
		})
	}
}
