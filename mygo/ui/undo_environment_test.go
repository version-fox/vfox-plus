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
	"sync/atomic"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/env"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// The Undo of giving up a global version, pressed once the pages show another environment, goes on in the environment where the version
// was given up: what it reads and writes is that one's. Where it leaves the version as it is, it says so with that environment and what
// it is about, until it is dismissed.
func TestTheUndoPressedOnAnotherEnvironmentGoesOnWhereTheVersionWasGivenUp(t *testing.T) {
	for _, changed := range []bool{false, true} {
		name := "nothing changed there"
		if changed {
			name = "changed there since"
		}
		t.Run(name, func(t *testing.T) {
			const id = "wsl:Ubuntu"
			var current atomic.Value
			there := globalMaven(&current).On("use --global maven@3.9.16", core.ProcessOutput{})
			here := testsupport.FixtureRunner()
			ubuntu := testsupport.NewFakeEnvironment(env.Info{ID: id, Kind: env.KindWSL, Name: "Ubuntu", Running: true}, there, t.TempDir())
			ta := newTestAppOn(t, "linux", here, windowWidth, windowHeight,
				settings.NewMemorySettingsStore(settings.DefaultSettings()), ubuntu)
			ta.start()
			<-ta.app.workspace.Discover()
			ta.settle()
			ta.show(id)
			ta.openPlugin("maven")
			ta.until("the versions", func() bool { return ta.text("3.9.16") })
			ta.button("More actions for 3.9.16")
			ta.click(kit.RoleMenuItem, "Stop using")
			ta.until("what is said", func() bool { return ta.text("maven has no global version now") })
			ta.show(env.LocalID)
			if changed {
				current.Store("maven -> 3.8.9\nnodejs -> 24.11.1\n")
			}
			reads := len(here.Calls("current"))
			ta.button("Undo")
			said := "Ubuntu: Global version of maven · Not undone: it was changed since"
			if changed {
				ta.until("why not, with the environment", func() bool { return ta.text(said) })
				ta.tester.Advance(time.Minute)
				ta.settle()
				if !ta.text(said) {
					t.Fatalf("the message went by itself: %q", ta.texts())
				}
				ta.button("Close")
				ta.until("the message to be dismissed", func() bool { return !ta.text(said) })
				if calls := there.Calls("use --global"); len(calls) != 0 {
					t.Errorf("the Undo overwrites what was changed since: %v", calls)
				}
			} else {
				ta.until("the version again, there", func() bool { return len(there.Calls("use --global maven@3.9.16")) == 1 })
				if ta.shows("Not undone") {
					t.Errorf("a message of nothing left: %q", ta.texts())
				}
			}
			if calls := here.Calls("use --global"); len(calls) != 0 {
				t.Errorf("the Undo writes in the environment that the pages show: %v", calls)
			}
			if after := len(here.Calls("current")); after != reads {
				t.Errorf("the Undo reads the environment that the pages show: %d reads, and %d before", after, reads)
			}
		})
	}
}
