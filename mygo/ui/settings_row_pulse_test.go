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

// A setting that changes pulses its whole row beside its icon (docs/en/dev/design-system.md#settings-in-motion): the row swells to
// kit.PulseRowScale round its middle, which moves what is at its left edge to the left, and goes back. The rows of the other settings stay.

import (
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"

	mui "github.com/egoist/mygo/ui"
)

func TestAChangeFromElsewhereSwellsTheWholeRowOfItsSetting(t *testing.T) {
	for _, c := range []struct {
		name, title string
		change      func(*settings.AppSettings)
	}{
		{"the editor", "Editor command", func(s *settings.AppSettings) { s.Editor = "code" }},
		{"the mirror of the updates", "Update mirror", func(s *settings.AppSettings) { s.UpdateMirror = "https://gh-proxy.org/" }},
		{"the animation", "Animation", func(s *settings.AppSettings) { s.Motion = settings.MotionFull }},
	} {
		t.Run(c.name, func(t *testing.T) {
			ta := smApp(t, 1280, 3400, nil)
			ta.button("Settings")
			ta.runMain()
			ta.tester.Advance(time.Second)
			left := func(title string) float32 {
				box, ok := ta.tester.Find(title)
				if !ok {
					t.Fatalf("the page does not show %q: %q", title, ta.texts())
				}
				return box.X
			}
			rest, other := left(c.title), left("Language")
			ta.app.updateSettings(c.change)
			ta.runMain()
			moved := float32(0)
			ta.smSteps(700*time.Millisecond, func(time.Duration) {
				moved = max(moved, rest-left(c.title))
				if got := left("Language"); got != other {
					t.Fatalf("the row of the language moved from %.2f to %.2f as %s changed", other, got, c.name)
				}
			})
			// The row is as wide as the page, so a swell of 2 per cent moves its left edge by a few dp, and it never moves it by the 12 per cent
			// of an icon, which would be tens of dp.
			if moved < 1 || moved > 25 {
				t.Errorf("%s changed and the title of its row moved %.2f dp to the left at the most: the row swells to %.2f round its middle", c.name, moved, kit.PulseRowScale)
			}
			smRests(t, ta, -1, c.name)
			if got := left(c.title); got-rest > 0.01 || rest-got > 0.01 {
				t.Errorf("the title of the row is at %.2f after the pulse, and was at %.2f", got, rest)
			}
		})
	}
}

// Where the desktop asks for less motion the row of a setting that changed does not move.
func TestTheRowOfASettingThatChangedStaysWhereTheDesktopAsksForLessMotion(t *testing.T) {
	ta := smApp(t, 1280, 3400, nil)
	ta.tester.SetPreferences(mui.Preferences{TextScale: 1, ReduceMotion: true})
	ta.button("Settings")
	ta.tester.Advance(time.Second)
	box, ok := ta.tester.Find("Editor command")
	if !ok {
		t.Fatalf("the page does not show the editor: %q", ta.texts())
	}
	ta.app.updateSettings(func(s *settings.AppSettings) { s.Editor = "code" })
	ta.runMain()
	ta.smSteps(700*time.Millisecond, func(at time.Duration) {
		if got, ok := ta.tester.Find("Editor command"); !ok || got.X != box.X || got.W != box.W {
			t.Fatalf("the row of the editor moved at %v where the desktop asks for less motion: %+v, it was %+v", at, got, box)
		}
	})
}
