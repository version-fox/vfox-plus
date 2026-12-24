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

// A setting that changes pulses its whole row beside its icon (docs/en/dev/design-system.md#settings-in-motion): the row swells to
// kit.PulseRowScale round its middle, which moves its left edge to the left by a few dp, and goes back. The rows of the other settings stay.

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// titleLeft is where the title of a row is drawn, the pose of the row included, or fails.
func titleLeft(t *testing.T, tt *ui.Tester, title string) float32 {
	t.Helper()
	box, ok := tt.Find(title)
	if !ok {
		t.Fatalf("the tab does not show %q: %q", title, tt.Texts())
	}
	return box.X
}

// A setting that is chosen swells the row that holds it: the lightweight mode and the access of other devices, which the row shows before the
// computer has answered.
func TestAChosenSettingSwellsTheWholeRowThatHoldsIt(t *testing.T) {
	for _, c := range []struct {
		name, title, other string
		listening          bool
		touch              func(t *testing.T, root *Root, tt *ui.Tester)
	}{
		{"the lightweight mode", "Lightweight mode", "Other devices", true, func(t *testing.T, root *Root, tt *ui.Tester) {
			n, on := switchOf(t, root, tt, "Lightweight mode")
			if on {
				t.Fatal("the lightweight mode is on before it is chosen")
			}
			clickNode(t, tt, n)
		}},
		{"the access of other devices", "Other devices", "Quit", false, func(t *testing.T, root *Root, tt *ui.Tester) {
			if err := tt.Click("Other devices"); err != nil {
				t.Fatalf("Click(Other devices): %v", err)
			}
			tsWaitText(t, tt, "Allow other devices?")
			if err := tt.Click("Allow"); err != nil {
				t.Fatalf("Click(Allow): %v", err)
			}
		}},
	} {
		for _, reduced := range []bool{false, true} {
			name := c.name + " with the system moving"
			if reduced {
				name = c.name + " with the system asking for less motion"
			}
			t.Run(name, func(t *testing.T) {
				f := settingsServer(t)
				if c.listening {
					settingsListening(f)
				}
				root, tt := saWindow(t, f, reduced)
				settingsWaitLoaded(t, root)
				settingsWaitSections(t, tt)
				saStand(t, tt, "the settings before a setting was chosen")
				rest, other := titleLeft(t, tt, c.title), titleLeft(t, tt, c.other)
				c.touch(t, root, tt)
				moved := float32(0)
				for range 90 {
					time.Sleep(2 * time.Millisecond)
					tt.Advance(0)
					if box, ok := tt.Find(c.title); ok {
						moved = max(moved, rest-box.X)
					}
					if box, ok := tt.Find(c.other); ok && box.X != other {
						t.Fatalf("the row of %q moved from %.2f to %.2f as %s was chosen", c.other, other, box.X, c.name)
					}
				}
				if reduced {
					if moved != 0 {
						t.Errorf("the row moved %.2f dp where the system asks for less motion", moved)
					}
					return
				}
				// The row is 360 dp wide less its margins and swells round its middle: 2 per cent of the way from its middle to its title, which is
				// a few dp, and never the 12 per cent of an icon, which would be tens.
				if moved < 1 || moved > 8 {
					t.Errorf("%s was chosen and the title of its row moved %.2f dp to the left at the most: the row swells to %.2f round its middle", c.name, moved, kit.PulseRowScale)
				}
				saStand(t, tt, "the settings after "+c.name+" was chosen")
				if got := titleLeft(t, tt, c.title); got-rest > 0.01 || rest-got > 0.01 {
					t.Errorf("the title of the row is at %.2f after the pulse, and was at %.2f", got, rest)
				}
			})
		}
	}
}
