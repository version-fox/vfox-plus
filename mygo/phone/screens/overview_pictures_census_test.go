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

// The census of the overview with the picture of each function (kit.Census, docs/en/dev/design-system.md#budgets): the installation on the
// conveyor, with its stages under it, and a task of each other function on the picture of its function
// (docs/en/dev/design-system.md#the-pictures-of-the-functions), in the windows of narrow and wide phones, with the text that the system
// makes larger, and in Chinese. A picture says its task in the words of the list of the tasks and adds none to the screen, which the census
// counts: the header of the section has the way to all the tasks and nothing else.

import (
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
)

func TestThePicturesOfTheOverviewAreWithinTheBudgetsOfTheCensus(t *testing.T) {
	progress := 0.42
	installing := scene.Scene{Pipeline: scene.Pipeline{
		Current: &scene.Parcel{Task: 2, Sdk: "java", Version: "25", Status: scene.StatusRunning, Stage: scene.StageDownloading, Progress: &progress},
		Queue:   []scene.Parcel{{Task: 3, Sdk: "maven", Version: "3.9.16", Status: scene.StatusQueued}},
	}}
	doing := func(parcel scene.Parcel) scene.Scene {
		if parcel.Status == scene.StatusRunning {
			return scene.Scene{Doing: scene.Pipeline{Current: &parcel}}
		}
		return scene.Scene{Doing: scene.Pipeline{Ended: []scene.Parcel{parcel}}}
	}
	for _, window := range censusWindows(phoneWindows...) {
		t.Run(window.String(), func(t *testing.T) {
			// The picture is at the top of the page: the installation is looked at to the end of it, as the notices are, and the tasks of the
			// other functions, whose pictures are the same place, at the top.
			t.Run("installation", func(t *testing.T) {
				root, tt := censusPhone(t, pictureDesktop(t, installing), window)
				pairWaitUntil(t, tt, "the conveyor", func() bool { return hasLabel(tt, i18n.Text("conveyorInstalling", "name", "java", "version", "25")) })
				censusScrolled(t, root, tt, window, "overview-conveyor")
			})
			for _, run := range []struct {
				name   string
				parcel scene.Parcel
			}{
				{"use", scene.Parcel{Task: 4, Operation: "use", Sdk: "go", Version: "1.24", Status: scene.StatusRunning}},
				{"plugins", scene.Parcel{Task: 5, Operation: "updatePlugin", Sdk: "golang", Status: scene.StatusFailed, Error: "the plugin could not be updated"}},
				{"migrate", scene.Parcel{Task: 6, Operation: "migrate", Target: "/data/sdks", Status: scene.StatusSucceeded}},
				{"uninstall", scene.Parcel{Task: 7, Operation: "uninstall", Sdk: "go", Version: "1.22.0", Status: scene.StatusRunning}},
			} {
				t.Run(run.name, func(t *testing.T) {
					root, tt := censusPhone(t, pictureDesktop(t, doing(run.parcel)), window)
					title := parcelTitle(run.parcel)
					switch run.parcel.Status {
					case scene.StatusSucceeded:
						title = i18n.Text("taskSucceeded", "title", title)
					case scene.StatusFailed:
						title = i18n.Text("taskFailed", "title", title)
					}
					pairWaitUntil(t, tt, "the picture of "+run.name, func() bool { return hasLabel(tt, title) })
					takePhoneCensus(t, root, tt, window, "overview-"+run.name)
				})
			}
		})
	}
}
