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

package ui

import (
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
)

// With many plugins, the overview lists the worst notices first, five of them, and all of those that are new on request: the ten
// findings of the health check and the SDKs of the system, which the machine has besides.
func TestTheOverviewListsTheWorstFindingsAndAllOfThemOnRequest(t *testing.T) {
	ta := newTestApp(t, testsupport.OfficialRunner(), 1280, 2400, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.officialReady()
	// The errors, which vfox lists after the notices of the plugins before them.
	ta.mustText("java@17-system lost its folder")
	ta.mustText("php@8.3.28 has no commands")
	notice := "flutter@system changed"
	if ta.text(notice) {
		t.Errorf("a notice is among the first findings: %q", ta.texts())
	}
	ta.button("Show all 11 new")
	ta.mustText(notice)
	ta.button("Show fewer")
	if ta.text(notice) {
		t.Error("the notice stays after asking for fewer")
	}
}

// officialReady waits until the overview has what it asks vfox for: the findings,
// what the plugins find, the shells and the projects.
func (ta *testApp) officialReady() {
	ta.t.Helper()
	model := ta.app.model()
	ta.until("what the overview shows", func() bool {
		if !model.Doctor.HasValue() || model.System.Snapshot().Scanning || !model.Shells.HasValue() {
			return false
		}
		for _, folder := range model.Projects.List() {
			if status := model.Projects.Status(folder.Path); !status.HasValue() || status.IsLoading() {
				return false
			}
		}
		return true
	})
	ta.noticesRead()
}

// noticesRead has the notices read the sources now, and draws what they say. They read them a moment after the sources tell of a
// change (state.noticeSettle: real time, so that a burst is one reading), and a test that has what it waited for does not wait for
// that moment: the frames of a test take so little that a scene may have ended by then, as the census of the widest fonts did on a
// fast machine.
func (ta *testApp) noticesRead() {
	ta.t.Helper()
	ta.app.model().Notices.Refresh()
	ta.settle()
}
