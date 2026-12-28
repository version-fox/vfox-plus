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
// The rows of the configuration of vfox have no icon, so the whole row is all that pulses there, as the setting that it holds changes: where
// the person changed it, where the computer refused it, and where it was changed on the computer.

import (
	"math"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/remote"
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
// computer has answered, and a switch and a choice of the configuration, whose rows have no icon to swell.
func TestAChosenSettingSwellsTheWholeRowThatHoldsIt(t *testing.T) {
	for _, c := range []struct {
		name, title, other string
		listening          bool
		config             []remote.ConfigEntry
		touch              func(t *testing.T, root *Root, tt *ui.Tester)
	}{
		{"the lightweight mode", "Lightweight mode", "Other devices", true, nil, func(t *testing.T, root *Root, tt *ui.Tester) {
			n, on := switchOf(t, root, tt, "Lightweight mode")
			if on {
				t.Fatal("the lightweight mode is on before it is chosen")
			}
			clickNode(t, tt, n)
		}},
		{"the access of other devices", "Other devices", "Quit", false, nil, func(t *testing.T, root *Root, tt *ui.Tester) {
			if err := tt.Click("Other devices"); err != nil {
				t.Fatalf("Click(Other devices): %v", err)
			}
			tsWaitText(t, tt, "Allow other devices?")
			if err := tt.Click("Allow"); err != nil {
				t.Fatalf("Click(Allow): %v", err)
			}
		}},
		// The rows of the configuration have no icon: the row is all that swells as the person chooses, and at once, where the computer has not
		// answered.
		{"a switch of the configuration", "Read legacy version files", "Proxy URL", false, nil, func(t *testing.T, root *Root, tt *ui.Tester) {
			n, on := switchOf(t, root, tt, "Read legacy version files")
			if !on {
				t.Fatal("the switch is off before it is chosen")
			}
			clickNode(t, tt, n)
		}},
		{"a choice of the configuration", "Version used from legacy files", "Proxy URL", false, []remote.ConfigEntry{
			{Key: "proxy.url", Value: ""}, {Key: "legacyVersionFile.enable", Value: "true"}, {Key: "legacyVersionFile.strategy", Value: "specified"},
		}, func(t *testing.T, root *Root, tt *ui.Tester) {
			press(t, root, tt, "Version used from legacy files", "As written")
			tsSettle(tt)
			if err := tt.Click("Latest installed"); err != nil {
				t.Fatalf("Click(Latest installed): %v; the frame shows %q", err, tt.Texts())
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
				if c.config != nil {
					// The computer changes the entries where it is asked to, in place: the next of the two runs of a case starts from the entries
					// of the table, and not from what the first made of them.
					f.config = slices.Clone(c.config)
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

// pulsingConfigRow is a row of the configuration that the tests below follow: name says what the row is, key is its setting, title what
// the row is called in English, before and after what the computer holds for the setting, and shown whether the row shows after.
type pulsingConfigRow struct {
	name, key, title, before, after string
	shown                           func(t *testing.T, root *Root, tt *ui.Tester) bool
}

// pulsingConfigRows are the rows of the configuration, one of each item that the settings make of a key: a switch, a choice, a value that
// is edited as text, the mirror of GitHub and the folder of the versions.
func pulsingConfigRows() []pulsingConfigRow {
	text := func(want string) func(*testing.T, *Root, *ui.Tester) bool {
		return func(_ *testing.T, _ *Root, tt *ui.Tester) bool { return tsHas(tt, want) }
	}
	return []pulsingConfigRow{
		{"a switch", "legacyVersionFile.enable", "Read legacy version files", "true", "false",
			func(t *testing.T, root *Root, tt *ui.Tester) bool {
				_, on := switchOf(t, root, tt, "Read legacy version files")
				return !on
			}},
		{"a choice", "legacyVersionFile.strategy", "Version used from legacy files", "specified", "latest_installed", text("Latest installed")},
		{"a value that is edited as text", "proxy.url", "Proxy URL", "", "http://proxy:3128", text("proxy.url\nhttp://proxy:3128")},
		{"the mirror of GitHub", configGithubKey, "GitHub mirror of vfox", "", "https://gh-proxy.org/https://github.com",
			text("https://gh-proxy.org/https://github.com")},
		{"the folder of the versions", configStorageKey, "SDK storage directory", "/srv/sdks", "/data/sdks", text("/data/sdks")},
	}
}

// pulsingConfigRowsFake is a computer that holds each of the rows of pulsingConfigRows as it is before it changes.
func pulsingConfigRowsFake(t *testing.T) *tsFake {
	t.Helper()
	f := settingsServer(t)
	f.config = nil
	for _, row := range pulsingConfigRows() {
		f.config = append(f.config, remote.ConfigEntry{Key: row.key, Value: row.before})
	}
	f.storage = &remote.Storage{Path: "/srv/sdks"}
	return f
}

// changeOnTheComputer changes the setting of the row on the computer, as a terminal does, and has the computer tell the phone that what it
// read of it is out of date.
func (row pulsingConfigRow) changeOnTheComputer(f *tsFake) {
	f.mu.Lock()
	f.setConfig(row.key, row.after)
	if row.key == configStorageKey {
		f.storage = &remote.Storage{Path: row.after}
	}
	f.mu.Unlock()
	f.events <- [2]string{remote.EventInventory, "{}"}
}

// configLefts is where the title of each row of the configuration is drawn, by title, of the rows that the frame shows.
func configLefts(tt *ui.Tester) map[string]float32 {
	lefts := map[string]float32{}
	for _, row := range pulsingConfigRows() {
		if box, ok := tt.Find(row.title); ok {
			lefts[row.title] = box.X
		}
	}
	return lefts
}

// A setting that is changed on the computer swells its row, as the one that is chosen on the phone does, and only that row: the row has no
// icon, so the whole row says that it was changed, and goes back to where it was. Where the system asks for less motion it shows the new value
// and moves nothing.
func TestARowOfTheConfigurationSwellsAsItsSettingChangesOnTheComputer(t *testing.T) {
	for _, row := range pulsingConfigRows() {
		for _, reduced := range []bool{false, true} {
			name := row.name + " with the system moving"
			if reduced {
				name = row.name + " with the system asking for less motion"
			}
			t.Run(name, func(t *testing.T) {
				f := pulsingConfigRowsFake(t)
				root, tt := saWindow(t, f, reduced)
				settingsWaitLoaded(t, root)
				for _, each := range pulsingConfigRows() {
					tsWaitText(t, tt, each.title)
				}
				saStand(t, tt, "the configuration before a setting was changed on the computer")
				rest := configLefts(tt)
				if len(rest) != len(pulsingConfigRows()) {
					t.Fatalf("the frame shows the titles of %d rows of the configuration, not %d: %v", len(rest), len(pulsingConfigRows()), rest)
				}
				if row.shown(t, root, tt) {
					t.Fatalf("the row of %q shows %q before the computer has it", row.title, row.after)
				}
				row.changeOnTheComputer(f)
				moved, deadline, after := float32(0), time.Now().Add(5*time.Second), 0
				// The frames are 16 ms apart, with a moment of real time between them for what the computer answers, until the row shows what
				// the computer changed it to, and for a second of the clock of the window after.
				for after < 60 {
					if time.Now().After(deadline) {
						t.Fatalf("the row of %q does not show %q after the computer changed it; the frame shows %q", row.title, row.after, tt.Texts())
					}
					time.Sleep(2 * time.Millisecond)
					tt.Advance(16 * time.Millisecond)
					for title, left := range configLefts(tt) {
						if title == row.title {
							moved = max(moved, rest[title]-left)
						} else if math.Abs(float64(left-rest[title])) > 0.01 {
							t.Fatalf("the row of %q moved from %.2f to %.2f as the setting of %q was changed", title, rest[title], left, row.title)
						}
					}
					if row.shown(t, root, tt) {
						after++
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
					t.Errorf("the setting of %q was changed and the title of its row moved %.2f dp to the left at the most: the row swells to %.2f round its middle",
						row.title, moved, kit.PulseRowScale)
				}
				tt.Advance(2 * time.Second)
				if tt.Animating() {
					t.Errorf("the window still animates two seconds after the row swelled")
				}
				if got := titleLeft(t, tt, row.title); math.Abs(float64(got-rest[row.title])) > 0.01 {
					t.Errorf("the title of the row is at %.2f after the pulse, and was at %.2f", got, rest[row.title])
				}
			})
		}
	}
}

// A setting that is chosen swells its row as it is chosen, at once, and not as the computer answers: the row follows what it shows, which is
// what was chosen until the computer has said. The computer here keeps its answer to the change until the row has swelled and gone back, and
// then gives it: the row shows the same, and does not swell again.
func TestARowOfTheConfigurationSwellsAsASettingIsChosenAndNotAgainAsTheComputerAnswers(t *testing.T) {
	for _, c := range []struct {
		name, title string
		touch       func(t *testing.T, root *Root, tt *ui.Tester)
	}{
		{"a switch", "Read legacy version files", func(t *testing.T, root *Root, tt *ui.Tester) {
			n, on := switchOf(t, root, tt, "Read legacy version files")
			if !on {
				t.Fatal("the switch is off before it is chosen")
			}
			clickNode(t, tt, n)
		}},
		{"a choice", "Version used from legacy files", func(t *testing.T, root *Root, tt *ui.Tester) {
			press(t, root, tt, "Version used from legacy files", "As written")
			tsSettle(tt)
			if err := tt.Click("Latest installed"); err != nil {
				t.Fatalf("Click(Latest installed): %v; the frame shows %q", err, tt.Texts())
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := pulsingConfigRowsFake(t)
			root, tt := saWindow(t, f, false)
			settingsWaitLoaded(t, root)
			for _, each := range pulsingConfigRows() {
				tsWaitText(t, tt, each.title)
			}
			saStand(t, tt, "the configuration before a setting was chosen")
			rest := titleLeft(t, tt, c.title)
			arrived, release := f.tsHoldReply(t, http.MethodPut, "/api/config", nil)
			c.touch(t, root, tt)
			// swell draws frames, 16 ms apart, with a moment of real time between them for what the computer answers, and says how far the
			// title of the row went to the left of its place at the most.
			swell := func(frames int) (moved float32) {
				for range frames {
					time.Sleep(2 * time.Millisecond)
					tt.Advance(16 * time.Millisecond)
					moved = max(moved, rest-titleLeft(t, tt, c.title))
				}
				return moved
			}
			if moved := swell(60); moved < 1 || moved > 8 {
				t.Errorf("%s was chosen and the title of its row moved %.2f dp to the left at the most, before the computer answered: the row swells to %.2f",
					c.name, moved, kit.PulseRowScale)
			}
			select {
			case <-arrived:
			case <-time.After(5 * time.Second):
				t.Fatal("the computer did not receive the change")
			}
			reads := f.tsInventoryReads()
			release()
			deadline := time.Now().Add(5 * time.Second)
			for f.tsInventoryReads() == reads {
				if time.Now().After(deadline) {
					t.Fatal("the phone did not read the inventory again after the computer took the change")
				}
				swell(1)
			}
			if moved := swell(90); moved > 0.01 {
				t.Errorf("the row swelled again, by %.2f dp, as the computer answered what it had swelled for", moved)
			}
		})
	}
}

// The rows of the configuration do not swell as they are made, nor as the phone reads again what the computer holds, which is the same: a
// row swells for a setting that changed, and not for the page that is made with its values, nor for the values that a read says again.
func TestTheRowsOfTheConfigurationDoNotSwellAsTheTabLoadsOrReadsTheSameAgain(t *testing.T) {
	f := pulsingConfigRowsFake(t)
	// The folder of the versions is not set, and vfox says where it puts them then: the row shows the folder as it is read, after the row is
	// made, which is no change of the setting.
	f.setConfig(configStorageKey, "")
	root, tt := saWindow(t, f, false)
	first := map[string]float32{}
	// step draws a frame, 16 ms on, with a moment of real time before it for what the computer answers, and fails where a title that was
	// drawn is not where it was first drawn.
	step := func() {
		t.Helper()
		time.Sleep(2 * time.Millisecond)
		tt.Advance(16 * time.Millisecond)
		for title, left := range configLefts(tt) {
			if was, ok := first[title]; !ok {
				first[title] = left
			} else if math.Abs(float64(left-was)) > 0.01 {
				t.Fatalf("the row of %q moved from %.2f to %.2f without a setting that changed", title, was, left)
			}
		}
	}
	deadline := time.Now().Add(5 * time.Second)
	for len(first) < len(pulsingConfigRows()) {
		if time.Now().After(deadline) {
			t.Fatalf("the tab does not show the rows of the configuration; it shows %q", tt.Texts())
		}
		step()
	}
	settingsWaitLoaded(t, root)
	for range 60 {
		step()
	}
	reads := f.tsInventoryReads()
	f.events <- [2]string{remote.EventInventory, "{}"}
	deadline = time.Now().Add(5 * time.Second)
	for f.tsInventoryReads() == reads {
		if time.Now().After(deadline) {
			t.Fatal("the phone did not read the inventory again as the computer said that it is out of date")
		}
		step()
	}
	for range 90 {
		step()
	}
}
