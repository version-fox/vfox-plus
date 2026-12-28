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
	"time"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// lateRead is how long a read of the mirror that is held back comes late: long enough for a test that does not wait for it to look
// before it comes, and short enough for the test that does to cost no more than that.
const lateRead = 100 * time.Millisecond

// holdTheRead has the next read of the mirror come late, as it does when the goroutine that asked for it, one that tells of a load
// that ended, is descheduled before it has put the read on the queue of the main thread. The state is told of already, the window
// is not, and until the read comes every change that the state tells is covered by it, and asks for none of its own.
func (ta *testApp) holdTheRead(delay time.Duration) {
	ta.t.Helper()
	for range 200 {
		// The reads on the queue run first, so that none is on its way, and one that a goroutine asks for between that and the hold is
		// run by the next try.
		ta.settle()
		held := false
		ta.app.mirror.all.request(func(read func()) {
			held = true
			time.AfterFunc(delay, func() { ta.app.post(read) })
		})
		if held {
			return
		}
	}
	ta.t.Fatal("a read of the mirror is on its way all the while: there is none to hold")
}

// The window reads the state anew as the state tells of a change, once, through the main thread, and a read that is on its way
// covers the changes that are told meanwhile. A goroutine that tells of a load puts its read on the queue a moment after it asked
// for it, and where it is descheduled in between, which a machine that is busy does now and then, the window shows the state as it
// was until the read comes: not what the load set, nor what a change that came meanwhile made. A test that changes the settings, or
// waits for a load, and looks once, finds the window so, which it did one run in many hundreds on a single processor. The helpers
// that change the state and wait for it wait for the window too, and this holds a read back to have them do it.
func TestTheHelpersWaitForTheWindowWhereItsReadComesLate(t *testing.T) {
	t.Run("the settings", func(t *testing.T) {
		ta := defaultApp(t)
		ta.holdTheRead(lateRead)
		ta.updateSettings(func(s *settings.AppSettings) { s.Language = settings.LanguageSimplifiedChinese })
		if _, ok := ta.find(kit.RoleButton, "工具链"); !ok {
			t.Fatalf("the window does not speak Chinese once the settings are changed: %q", ta.texts())
		}
	})
	t.Run("the configuration", func(t *testing.T) {
		ta := defaultApp(t)
		ta.openPlugin("nodejs")
		ta.holdTheRead(lateRead)
		ta.button("Options")
		ta.untilConfigured()
		ta.mustText("Version files")
	})
}
