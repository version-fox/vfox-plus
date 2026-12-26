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

// The number that the label of a button, a chip or a tab, the title of a row or of a group, says rolls as it changes while the page is
// watched (ButtonSpec.Count, ChipSpec.Count, Segment.Count, ListItemSpec.TitleCount, kit.TitleCount;
// docs/en/dev/design-system.md#the-primitives-of-motion), and the control is named by the whole label, which is what the census, the
// end-to-end scenarios and assistive technology find it by. The kit holds the mechanics of the roll (kit/labelcount_test.go); what these
// hold is that each place of the desktop that says a number gives it: the label is the one text that a label is where it says none, the
// whole line, and the number that rolls in it is the Counted of that text (kit.Node.Counted); only the label of a segment of a group of
// buttons is made of pieces, and says its number as a text of its own beside its words.

import (
	"fmt"
	"image"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/installs"
	"github.com/version-fox/vfox-plus/mygo/core/profile"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// said reports whether the window shows a line that says label: a text, or a control named by the whole of it, as a segment is whose
// label says a number that rolls (Segment.Count): the window draws it as the texts of its words and of its number, and names it by the
// line.
func (ta *testApp) said(label string) bool {
	for _, n := range ta.nodes() {
		if n.Role == kit.RoleText && n.Text == label || n.Role != kit.RoleText && n.Name == label {
			return true
		}
	}
	return false
}

// mustSay fails the test unless the window shows a line that says label (said).
func (ta *testApp) mustSay(label string) {
	ta.t.Helper()
	if !ta.said(label) {
		ta.t.Fatalf("nothing on screen says %q; there is %q", label, ta.texts())
	}
}

// countedControl is a place of the desktop whose label says a number that changes while it is watched: a control, or the title of a row
// or of a group.
type countedControl struct {
	name string
	// role is the role of the control that the label names, and kit.RoleText for a title that no control holds, such as that of a group.
	role kit.Role
	// pieces says that the label is made of pieces, as the label of a segment of a group of buttons is (Segment.Count): the words before
	// the number and after it, and the number, each a text of its own. Every other label is one text, whole, whatever number it says, and
	// the number that rolls in it is the Counted of that text.
	pieces bool
	// clock is how many frames the page draws by itself in a minute at rest: the page of the notices has a clock that tells it each minute
	// how long ago its notices came (pageClock), which is one.
	clock int
	// reach shows the control with the label before, in a window whose springs move unless reduced says that the desktop asks for less
	// motion, and gives what changes the number to the one that the label after says.
	reach func(t *testing.T, reduced bool) (ta *testApp, change func())
	// before and after are the whole labels, and from and to the numbers that the counter shows in them.
	before, after, from, to string
}

// node is what the window shows of the label: the control of the role that is named by it, or the text itself where the role is the
// text's.
func (c countedControl) node(ta *testApp, label string) (*kit.Node, bool) {
	if c.role != kit.RoleText {
		return ta.find(c.role, label)
	}
	for _, n := range ta.nodes() {
		if n.Role == kit.RoleText && n.Text == label && n.Visible() {
			return n, true
		}
	}
	return nil, false
}

// says checks that the window shows the label named by the whole of it, as it is drawn: one text, the whole line, inside the control,
// whose Counted is number (and none, "", where number is empty, as the label that says no number is); where the label is made of
// pieces, the number is a text of its own beside the words, and the whole line is none.
func (c countedControl) says(t *testing.T, ta *testApp, label, number string) {
	t.Helper()
	control, ok := c.node(ta, label)
	if !ok {
		t.Fatalf("%s: no %s is named %q (on screen: %q)", c.name, c.role, label, ta.texts())
	}
	if c.pieces {
		if !slices.Contains(ta.texts(), number) {
			t.Errorf("%s: %q does not say %s as a counter of its own, apart from its words: %q", c.name, label, number, ta.texts())
		}
		if slices.Contains(ta.texts(), label) {
			t.Errorf("%s: the label %q is drawn as one text, and the number does not roll", c.name, label)
		}
		return
	}
	var whole []*kit.Node
	for _, n := range ta.nodes() {
		// A control that is scrolled away is drawn nowhere, and its text with it: the text is the control's where there is one of the label.
		if n.Role != kit.RoleText || control.Visible() && !n.Inside(control) {
			continue
		}
		switch n.Text {
		case label:
			whole = append(whole, n)
		case number:
			if number != "" {
				t.Errorf("%s: the number %s of %q is a text of its own, and the label is one text", c.name, number, label)
			}
		}
	}
	if len(whole) != 1 {
		t.Fatalf("%s: %q is drawn as %d texts that say it whole, want the one (on screen: %q)", c.name, label, len(whole), ta.texts())
	}
	if whole[0].Counted != number {
		t.Errorf("%s: the text %q rolls the number %q, want %q", c.name, label, whole[0].Counted, number)
	}
}

// snackBarGoes is long enough for a snack bar that a change brought to go, and for the tails of what the page does as it is shown: the
// window is at rest after it.
const snackBarGoes = 12 * time.Second

// noticesKnown has the notices read their sources now and draws the badge that counts them into its place. They read them by themselves
// 100 ms of real time after the last source told of a change (state.noticeSettle), which is a moment that no step of a test that follows
// the window in frames of a clock of its own can know: the number of the badge that changes then rolls in the frames after it, and a
// window that is held to rest, as these hold it, would be caught awake by a control that has nothing to do with the one under test.
func (ta *testApp) noticesKnown() {
	ta.t.Helper()
	ta.app.model().Notices.Refresh()
	ta.settle()
}

// restsAfter checks that the window asks for no frame, and that none is drawn in a minute.
func restsAfter(t *testing.T, ta *testApp, what string) {
	t.Helper()
	restsAfterWith(t, ta, what, 0)
}

// restsAfterWith is restsAfter for a page that has a clock of its own, which tells it each minute how long ago its notices came
// (pageClock) and has it draw a frame then: clock frames of them in a minute are the page's, and no fault of what is under test.
func restsAfterWith(t *testing.T, ta *testApp, what string, clock int) {
	t.Helper()
	if ta.tester.Animating() || ta.tester.FrameRequested() {
		t.Errorf("%s: the window asks for frames (animating %v, requested %v)", what, ta.tester.Animating(), ta.tester.FrameRequested())
	}
	frames := ta.tester.Stats().Frames
	ta.tester.Advance(time.Minute)
	if got := ta.tester.Stats().Frames - frames; got > clock {
		t.Errorf("%s: %d frames were drawn at rest", what, got)
	}
}

// check changes the number of the control and follows the window frame by frame: the control is named by the whole of the new label from
// the first frame that shows it, the number rolls over several frames where the springs move and is in its place at once where the desktop
// asks for less motion, no layer is made as it rolls, and the window rests after it.
func (c countedControl) check(t *testing.T) {
	t.Helper()
	for _, reduced := range []bool{false, true} {
		t.Run(whichMotion(reduced), func(t *testing.T) {
			ta, change := c.reach(t, reduced)
			ta.noticesKnown()
			ta.tester.Advance(snackBarGoes)
			c.says(t, ta, c.before, c.from)
			restsAfterWith(t, ta, c.name+" before the number changes", c.clock)
			layers := ta.tester.Stats().Layers
			change()
			deadline := time.Now().Add(10 * time.Second)
			for {
				ta.runMain()
				ta.tester.Frame()
				if _, ok := c.node(ta, c.after); ok {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("%s: the control is not named %q (on screen: %q)", c.name, c.after, ta.texts())
				}
				time.Sleep(2 * time.Millisecond)
			}
			if _, ok := c.node(ta, c.before); ok {
				t.Errorf("%s: the control is named %q as well as %q: it is named by the whole of its label", c.name, c.before, c.after)
			}
			moving := 0
			for range 90 {
				ta.runMain()
				ta.tester.Frame()
				if ta.tester.Animating() {
					moving++
				}
			}
			switch {
			case reduced && moving != 0:
				t.Errorf("%s: %d frames moved where the desktop asks for less motion", c.name, moving)
			case !reduced && moving < 3:
				t.Errorf("%s: the number changed and the window moved in %d frames: it should roll over several", c.name, moving)
			}
			ta.tester.Advance(snackBarGoes)
			// The change told the sources of the notices too, which they read 100 ms of real time later (noticesKnown).
			ta.noticesKnown()
			c.says(t, ta, c.after, c.to)
			restsAfterWith(t, ta, c.name+" after the number rolled", c.clock)
			if got := ta.tester.Stats().Layers - layers; got != 0 {
				t.Errorf("%s: %d layers were made as the number rolled, and the roll moves poses only", c.name, got)
			}
		})
	}
}

// threeMavens is what vfox lists once a third version of Maven is installed.
const threeMavens = "All installed sdk versions\n├─┬maven\n│ ├──3.9.16\n│ ├──3.8.9\n│ └──3.6.3\n├──mvn2\n└─┬nodejs\n  ├──24.11.1\n  └──22.21.0\n"

func TestTheNumbersOfTheLabelsOfTheButtonsAndTheTabsRollAsTheyChange(t *testing.T) {
	for _, c := range []countedControl{
		{
			name: "the button that shows the notices that are new", role: kit.RoleButton,
			// A notice that the overview does not list is marked as read: no row moves, and the number is what changes.
			reach: func(t *testing.T, reduced bool) (*testApp, func()) {
				ta := overviewMotionApp(t, reduced)
				model := ta.app.model()
				all := pages.OverviewOf(model.Notices.Snapshot(), true).Shown
				hidden := all[len(all)-1]
				return ta, func() { model.Notices.Read(hidden.ID) }
			},
			before: "Show all 12 new", after: "Show all 11 new", from: "12", to: "11",
		},
		{
			name: "the button that links the SDKs that are selected", role: kit.RoleButton,
			reach: func(t *testing.T, reduced bool) (*testApp, func()) {
				ta := systemApp(t, testsupport.SystemRunner())
				ta.openSystem()
				ta.item("Select golang 1.26.4")
				ta.reveal(kit.RoleListItem, "Select java 21.0.4-ms")
				if !reduced {
					ta.withMotion()
				}
				n, ok := ta.find(kit.RoleListItem, "Select java 21.0.4-ms")
				if !ok {
					t.Fatalf("no row to select (on screen: %q)", ta.texts())
				}
				return ta, func() { ta.pressNode(n) }
			},
			before: "Link 1 selected", after: "Link 2 selected", from: "1", to: "2",
		},
		{
			name: "the button of the plan", role: kit.RoleButton,
			reach: func(t *testing.T, reduced bool) (*testApp, func()) {
				ta := defaultApp(t)
				if !reduced {
					ta.withMotion()
				}
				ta.openRegistry()
				ta.until("the registry", func() bool { return ta.app.model().Registry.HasValue() })
				ta.app.togglePlan("nodejs")
				ta.settle()
				return ta, func() { ta.app.togglePlan("java") }
			},
			before: "Plan (1)", after: "Plan (2)", from: "1", to: "2",
		},
		{
			// A segment of a group of buttons says its number as a text of its own beside its words (Segment.Count).
			name: "the tab of the versions", role: kit.RoleButton, pieces: true,
			reach: func(t *testing.T, reduced bool) (*testApp, func()) {
				ta := defaultApp(t)
				if !reduced {
					ta.withMotion()
				}
				ta.button("Toolchain")
				ta.mustSay("Versions (2)")
				ta.until("the details of maven", func() bool { return ta.app.pages.detail != nil && ta.app.pages.detail.name == "maven" })
				ta.settle()
				return ta, func() {
					ta.runner.On("list", core.ProcessOutput{Stdout: threeMavens})
					ta.app.model().Installed.Load()
				}
			},
			before: "Versions (2)", after: "Versions (3)", from: "2", to: "3",
		},
		{
			name: "the button that lists the findings that are ignored", role: kit.RoleButton,
			reach: func(t *testing.T, reduced bool) (*testApp, func()) {
				ta := systemApp(t, testsupport.SystemRunner())
				ta.until("the report", func() bool { return ta.text("java@11-system lost its folder") && ta.text("flutter@system changed") })
				ta.button("Ignore: java@11-system lost its folder")
				ta.mustSay("1 ignored finding")
				if !reduced {
					ta.withMotion()
				}
				n, ok := ta.find(kit.RoleButton, "Ignore: flutter@system changed")
				if !ok {
					t.Fatalf("no button to ignore the finding (on screen: %q)", ta.texts())
				}
				return ta, func() { ta.pressNode(n) }
			},
			before: "1 ignored finding", after: "2 ignored findings", from: "1", to: "2",
		},
		{
			name: "the button that installs what a project misses", role: kit.RoleButton,
			reach: func(t *testing.T, reduced bool) (*testApp, func()) {
				ta := livingApp(t, reduced)
				folder := namedProject(t, "gamma", toolsMissingTwo)
				if _, err := ta.app.model().Projects.Add(folder); err != nil {
					t.Fatal(err)
				}
				ta.until("what vfox says of the project", func() bool {
					resource := ta.app.model().Projects.Status(folder)
					return resource.HasValue() && !resource.IsLoading()
				})
				ta.app.showProject(folder)
				ta.until("the button", func() bool { _, ok := ta.find(kit.RoleButton, "Install missing (2)"); return ok })
				ta.settle()
				return ta, func() {
					if err := os.WriteFile(folder+"/.vfox.toml", []byte(toolsMissingOne), 0o600); err != nil {
						t.Fatal(err)
					}
					ta.app.model().Projects.Status(folder).Load()
				}
			},
			before: "Install missing (2)", after: "Install missing (1)", from: "2", to: "1",
		},
		{
			// The scan finds one source of installs fewer, of the sources that the chips do not show, which the button that shows them
			// counts.
			name: "the button that shows more sources", role: kit.RoleButton,
			reach: func(t *testing.T, reduced bool) (*testApp, func()) {
				ta := machineApp(t, testsupport.SystemRunner())
				ta.openFound()
				ta.reveal(kit.RoleButton, "15 more")
				if !reduced {
					ta.withMotion()
				}
				return ta, func() { ta.findsFewer(without("zvm", 1)) }
			},
			before: "15 more", after: "14 more", from: "15", to: "14",
		},
	} {
		t.Run(c.name, c.check)
	}
}

// A label that says no number is a text that rolls none, the line with a number is the same one text with its number rolling, and the one
// goes over to the other as the number comes and goes: the button of the plan says only Plan while no plugin is picked.
func TestTheButtonOfThePlanSaysNoNumberForNoPlugin(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		t.Run(whichMotion(reduced), func(t *testing.T) {
			ta := defaultApp(t)
			if !reduced {
				ta.withMotion()
			}
			ta.openRegistry()
			ta.until("the registry", func() bool { return ta.app.model().Registry.HasValue() })
			ta.settle()
			c := countedControl{name: "the button of the plan", role: kit.RoleButton}
			plain := func(what string) {
				t.Helper()
				c.says(t, ta, "Plan", "")
				restsAfter(t, ta, what)
			}
			plain("no plugin is picked")
			ta.app.togglePlan("nodejs")
			ta.settle()
			ta.tester.Advance(time.Second)
			c.says(t, ta, "Plan (1)", "1")
			ta.app.togglePlan("nodejs")
			ta.settle()
			ta.tester.Advance(time.Second)
			plain("the plugin is not picked any more")
		})
	}
}

// The button that shows more of the sources of the SDKs of the system says how many there are, and says none where it folds them again.
func TestTheButtonThatShowsMoreSourcesSaysItsNumberAndNoneWhereItFoldsThemAgain(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		t.Run(whichMotion(reduced), func(t *testing.T) {
			ta := machineApp(t, testsupport.SystemRunner())
			ta.openFound()
			ta.noticesKnown()
			if !reduced {
				ta.withMotion()
			}
			c := countedControl{name: "the button of the sources", role: kit.RoleButton}
			ta.reveal(kit.RoleButton, "15 more")
			c.says(t, ta, "15 more", "15")
			ta.button("15 more")
			ta.tester.Advance(time.Second)
			c.says(t, ta, "Fewer", "")
			ta.button("Fewer")
			ta.tester.Advance(time.Second)
			c.says(t, ta, "15 more", "15")
			restsAfter(t, ta, "the sources are folded again")
		})
	}
}

// The button that shows every notice that is new says Show fewer, as one text, where it folds the list again.
func TestTheButtonThatShowsEveryNoticeSaysNoNumberWhereItFoldsTheListAgain(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		t.Run(whichMotion(reduced), func(t *testing.T) {
			ta := overviewMotionApp(t, reduced)
			c := countedControl{name: "the button of the notices", role: kit.RoleButton}
			ta.tester.Advance(afterTheTails)
			c.says(t, ta, "Show all 12 new", "12")
			ta.reveal(kit.RoleButton, "Show all 12 new")
			ta.button("Show all 12 new")
			ta.tester.Advance(afterTheTails)
			c.says(t, ta, "Show fewer", "")
			restsAfter(t, ta, "every notice is listed")
		})
	}
}

// noticesPageApp is the page of all the notices of the machine of every official plugin, with its notices in the three groups that the page
// has: eight that are new, two that were read and two that are resolved. Its springs move unless reduced says that the desktop asks for
// less motion.
func noticesPageApp(t *testing.T, reduced bool) *testApp {
	t.Helper()
	ta := officialNoticesApp(t, 1280)
	ta.threeGroups()
	ta.openNotices()
	if !reduced {
		ta.withMotion()
	}
	return ta
}

// without is what keeps, of the installs that a scan finds, all but the first n that a source installed.
func without(source string, n int) func([]installs.Install) []installs.Install {
	return func(all []installs.Install) []installs.Install {
		kept, dropped := slices.Clone(all), 0
		return slices.DeleteFunc(kept, func(install installs.Install) bool {
			if dropped < n && slices.Contains(install.Sources, source) {
				dropped++
				return true
			}
			return false
		})
	}
}

// findsFewer has the machine of the application find what keep makes of the installs that it found until now, and has the application scan
// it again.
func (ta *testApp) findsFewer(keep func([]installs.Install) []installs.Install) {
	ta.t.Helper()
	found := *ta.installs.Load()
	fewer := func(root string, rules map[string][]profile.InstallRule) (installs.Machine, []installs.Install, error) {
		machine, all, err := found(root, rules)
		return machine, keep(all), err
	}
	ta.installs.Store(&fewer)
	ta.app.model().System.RescanInstalls()
}

// findsMore has the machine of the application find n installs more than it found until now, all of source and of a plugin of their
// own, and has the application scan it again.
func (ta *testApp) findsMore(source string, n int) {
	ta.t.Helper()
	found := *ta.installs.Load()
	more := func(root string, rules map[string][]profile.InstallRule) (installs.Machine, []installs.Install, error) {
		machine, all, err := found(root, rules)
		all = slices.Clone(all)
		for range n {
			// Each is a version and a folder of its own, also where the machine found more before.
			version := fmt.Sprintf("1.%d", len(all))
			path := fmt.Sprintf("/home/u/.%s/candidates/bulk/%s", source, version)
			all = append(all, installs.Install{Plugin: "bulk", Sources: []string{source}, Version: version, Path: path, Resolved: path})
		}
		return machine, all, err
	}
	ta.installs.Store(&more)
	ta.app.model().System.RescanInstalls()
}

// The chip of a source writes its number as every other label of the window does, with the separator of the language from a
// thousand on ("SDKMAN! 1,234", as the web interface writes it), and the number that rolls in it is the one that is written.
func TestTheChipOfASourceWritesAThousandInstallsWithTheSeparatorOfTheNumbers(t *testing.T) {
	for _, language := range []settings.LanguagePreference{settings.LanguageEnglish, settings.LanguageSimplifiedChinese} {
		t.Run(string(language), func(t *testing.T) {
			ta := machineApp(t, testsupport.SystemRunner())
			// openFound waits for what the page says in English, so that the language is chosen after it.
			ta.openFound()
			ta.inLanguage(language)
			ta.settle()
			// The list is narrowed to another source, so that the page draws a few rows and not the twelve hundred that are added: the
			// chips count all the installs whichever is chosen.
			ta.button("apt 5")
			// SDKMAN! has seven installs on this machine.
			ta.findsMore("sdkman", 1227)
			ta.until("the chip that counts them", func() bool { return ta.said("SDKMAN! 1,234") })
			if ta.said("SDKMAN! 1234") {
				t.Error("the chip writes the number without its separator")
			}
			for _, n := range ta.nodes() {
				if n.Role == kit.RoleText && n.Text == "SDKMAN! 1,234" && n.Counted != "1,234" {
					t.Errorf("the number that rolls in the chip is %q, want the one that is written, 1,234", n.Counted)
				}
			}
		})
	}
}

// sourceChipApp is the SDKs of the system on a machine that also has installs of the source, a source that a profile of the person
// names by its id, and what has the machine find one more of them.
func sourceChipApp(t *testing.T, reduced bool, source string, n int) (*testApp, func()) {
	t.Helper()
	ta := machineApp(t, testsupport.SystemRunner())
	ta.openFound()
	ta.findsMore(source, n)
	chip := fmt.Sprintf("%s %d", source, n)
	ta.until("the chip of the source", func() bool { return ta.said(chip) })
	ta.reveal(kit.RoleButton, chip)
	if !reduced {
		ta.withMotion()
	}
	return ta, func() { ta.findsMore(source, 1) }
}

// The name of a source of a profile of the person may hold digits, as the ids "jdk8" and "jdk21" do. The kit takes the count of a
// label to be the one number of it that writes it, so that the number of a source rolls where its name writes other digits ("jdk21 8"),
// and is a line of words where the name writes the count too ("jdk8 8"), until the count is one that the label writes once.
func TestTheChipOfASourceWithDigitsInItsNameRollsItsNumberUnlessTheNameWritesItToo(t *testing.T) {
	t.Run("digits other than the count", func(t *testing.T) {
		countedControl{
			name: "the chip of the source jdk21", role: kit.RoleButton,
			reach:  func(t *testing.T, reduced bool) (*testApp, func()) { return sourceChipApp(t, reduced, "jdk21", 8) },
			before: "jdk21 8", after: "jdk21 9", from: "8", to: "9",
		}.check(t)
	})
	t.Run("digits of the count", func(t *testing.T) {
		ta, change := sourceChipApp(t, true, "jdk8", 8)
		chip := countedControl{name: "the chip of the source jdk8", role: kit.RoleButton}
		chip.says(t, ta, "jdk8 8", "")
		change()
		ta.until("the ninth install", func() bool { return ta.said("jdk8 9") })
		ta.settle()
		chip.says(t, ta, "jdk8 9", "9")
	})
}

// The global versions that are asked for and are not installed, which the row of the notice of them counts: two, and three where another is.
const (
	globalsMissingTwo   = "maven -> N/A (9.9.9 in global scope, not installed)\nnodejs -> N/A (99.0.0 in global scope, not installed)\n"
	globalsMissingThree = globalsMissingTwo + "mvn2 -> N/A (1.0.0 in global scope, not installed)\n"
)

// changeBox is where the pixels of the window differ between two pictures of it inside r, with a pixel around it, and how many do: the
// smallest rectangle that holds them, empty where none does.
func changeBox(before, after image.Image, r mui.Rect) (box image.Rectangle, changed int) {
	bounds := after.Bounds()
	for y := max(int(r.Y)-1, bounds.Min.Y); y < min(int(r.Y+r.H)+2, bounds.Max.Y); y++ {
		for x := max(int(r.X)-1, bounds.Min.X); x < min(int(r.X+r.W)+2, bounds.Max.X); x++ {
			if before.At(x, y) != after.At(x, y) {
				changed++
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return box, changed
}

// changedIn is how many pixels of the window differ between two pictures of it inside r, with a pixel around it.
func changedIn(before, after image.Image, r mui.Rect) int {
	_, changed := changeBox(before, after, r)
	return changed
}

// The digits of the number in the title of the first group of the page of the notices, which no row moves as the number changes, roll
// in the place of the title over several frames where the springs move, and are in their place in the first frame where the desktop
// asks for less motion: the pixels inside the rectangle of the title change in that many frames.
func TestTheDigitsInTheTitleOfTheGroupOfTheNewNoticesRollInPlace(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		t.Run(whichMotion(reduced), func(t *testing.T) {
			ta := noticesPageApp(t, reduced)
			ta.noticesKnown()
			ta.tester.Advance(snackBarGoes)
			c := countedControl{name: "the title of the group of the notices that are new", role: kit.RoleText}
			c.says(t, ta, "New · 8", "8")
			title, _ := c.node(ta, "New · 8")
			rect := title.Rect
			last := ta.tester.Image()
			ta.app.model().Notices.Read(ta.noticeTitled(noticeSystem).ID)
			changed := 0
			for range 45 {
				ta.runMain()
				ta.tester.Frame()
				now := ta.tester.Image()
				if changedIn(last, now, rect) > 0 {
					changed++
				}
				last = now
			}
			c.says(t, ta, "New · 7", "7")
			switch {
			case reduced && changed != 1:
				t.Errorf("the title changed in %d frames where the desktop asks for less motion, want the one that shows the number", changed)
			case !reduced && changed < 3:
				t.Errorf("the digits of the title changed in %d frames, and they should roll over several", changed)
			}
		})
	}
}

// The number in the title of a group of the notices, in the title of the row of a notice, and in the chip of a source of the SDKs of the
// system rolls as it changes, as that of a button does: the title and the chip are the one text that they say whole, and the number that
// rolls in it is its Counted.
func TestTheNumbersOfTheTitlesOfTheGroupsAndTheRowsAndTheChipsRollAsTheyChange(t *testing.T) {
	// The health of vfox without the findings that threeGroups resolves, and without that of Gradle, which is new: it is resolved.
	withGradleResolved := func(message string) bool {
		return strings.HasPrefix(message, "flutter@3.47.7-x64 has changed") || strings.HasPrefix(message, "flutter@3.44.9-x64 was installed before") ||
			strings.HasPrefix(message, "gradle@8.14.3 has changed")
	}
	for _, c := range []countedControl{
		{
			// Marking a notice that is new moves it into the group of those that were read: the title of each says one less and one more.
			name: "the title of the group of the notices that are new", role: kit.RoleText, clock: 1,
			reach: func(t *testing.T, reduced bool) (*testApp, func()) {
				ta := noticesPageApp(t, reduced)
				return ta, func() { ta.app.model().Notices.Read(ta.noticeTitled(noticeSystem).ID) }
			},
			before: "New · 8", after: "New · 7", from: "8", to: "7",
		},
		{
			name: "the title of the group of the notices that were read", role: kit.RoleText, clock: 1,
			reach: func(t *testing.T, reduced bool) (*testApp, func()) {
				ta := noticesPageApp(t, reduced)
				return ta, func() { ta.app.model().Notices.Read(ta.noticeTitled(noticeSystem).ID) }
			},
			before: "Read · 2", after: "Read · 3", from: "2", to: "3",
		},
		{
			// The group is folded under its title, which the button that opens it names: the title is the one text of it.
			name: "the title of the group of the notices that are resolved", role: kit.RoleText, clock: 1,
			reach: func(t *testing.T, reduced bool) (*testApp, func()) {
				ta := noticesPageApp(t, reduced)
				return ta, func() {
					ta.runner.On("doctor --json", doctorWithout(t, withGradleResolved))
					<-ta.app.model().RefreshDoctor()
					ta.app.model().Notices.Refresh()
				}
			},
			before: "Resolved · 2", after: "Resolved · 3", from: "2", to: "3",
		},
		{
			// A notice that was read and that the health report no longer finds leaves the row of the overview that says that nothing is new, which
			// counts one fewer.
			name: "the row that says that nothing is new while what was read still needs attention", role: kit.RoleListItem,
			reach: func(t *testing.T, reduced bool) (*testApp, func()) {
				ta := officialNoticesApp(t, 1280)
				ta.app.model().Notices.ReadAll()
				ta.settle()
				if !reduced {
					ta.withMotion()
				}
				return ta, func() {
					// The health is checked again and the window is followed as the report comes: a settled window would have rolled already.
					ta.runner.On("doctor --json", doctorWithout(t, func(message string) bool { return strings.HasPrefix(message, "gradle@8.14.3 has changed") }))
					ta.app.model().RefreshDoctor()
				}
			},
			before: "Nothing new. 12 notices that you marked as read still need attention.", after: "Nothing new. 11 notices that you marked as read still need attention.", from: "12", to: "11",
		},
		{
			// The scan finds one SDK fewer, which the row of the SDKs that vfox does not manage, among what needs attention, says.
			name: "the row that counts the SDKs of the system", role: kit.RoleListItem,
			reach: func(t *testing.T, reduced bool) (*testApp, func()) {
				runner := testsupport.SystemRunner()
				ta := systemApp(t, runner)
				ta.until("what the plugins find", func() bool { return ta.text(noticeSystem) })
				if !reduced {
					ta.withMotion()
				}
				return ta, func() {
					runner.On("link --detect golang", core.ProcessOutput{Stdout: "No new golang installations found.\n"})
					ta.app.model().System.Rescan()
				}
			},
			before: noticeSystem, after: "4 SDKs not managed by vfox", from: "5", to: "4",
		},
		{
			// A project that misses nothing is added: the row that folds the projects that are ready counts one more.
			name: "the row that folds the projects that are ready", role: kit.RoleListItem,
			reach: func(t *testing.T, reduced bool) (*testApp, func()) {
				ta := livingApp(t, reduced, livingProjects...)
				ta.button("Projects")
				ta.settle()
				return ta, func() {
					if _, err := ta.app.model().Projects.Add(namedProject(t, "zeta", toolsReady)); err != nil {
						t.Fatal(err)
					}
				}
			},
			before: "3 ready", after: "4 ready", from: "3", to: "4",
		},
		{
			// A third global version is asked for and is not installed.
			name: "the row that counts the global versions that are not installed", role: kit.RoleListItem,
			reach: func(t *testing.T, reduced bool) (*testApp, func()) {
				runner := testsupport.FixtureRunner().On("current", core.ProcessOutput{Stdout: globalsMissingTwo})
				ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
				ta.start()
				ta.until("the notice", func() bool { return ta.text("2 global versions are not installed") })
				if !reduced {
					ta.withMotion()
				}
				return ta, func() {
					runner.On("current", core.ProcessOutput{Stdout: globalsMissingThree})
					ta.app.model().Installed.Load()
				}
			},
			before: "2 global versions are not installed", after: "3 global versions are not installed", from: "2", to: "3",
		},
		{
			// The scan finds one install of SDKMAN! fewer.
			name: "the chip of a source of the SDKs of the system", role: kit.RoleButton,
			reach: func(t *testing.T, reduced bool) (*testApp, func()) {
				ta := machineApp(t, testsupport.SystemRunner())
				ta.openFound()
				ta.reveal(kit.RoleButton, "SDKMAN! 7")
				if !reduced {
					ta.withMotion()
				}
				return ta, func() { ta.findsFewer(without("sdkman", 1)) }
			},
			before: "SDKMAN! 7", after: "SDKMAN! 6", from: "7", to: "6",
		},
	} {
		t.Run(c.name, c.check)
	}
}

// groupRowApp is the page of the projects with the group web, which holds members folders and keeps versions, and the project alpha,
// which is in no group, so that the page lists the projects and the group under them: the row of the group is what the page says of it.
// The folders of the members are those of no project, which the row does not look at. Its springs move unless reduced says that the
// desktop asks for less motion.
func groupRowApp(t *testing.T, reduced bool, members int, versions map[string]string) (*testApp, []string) {
	t.Helper()
	ta, model, _ := groupApp(t, []string{"alpha"})
	if err := model.CreateGroup("web"); err != nil {
		t.Fatal(err)
	}
	folders := make([]string, members)
	for i := range folders {
		folders[i] = fmt.Sprintf("/work/p%02d", i+1)
		if _, err := model.AddToGroup("web", folders[i]); err != nil {
			t.Fatal(err)
		}
	}
	if err := model.SetGroupVersions("web", versions); err != nil {
		t.Fatal(err)
	}
	ta.button("Projects")
	ta.settle()
	if !reduced {
		ta.withMotion()
	}
	return ta, folders
}

// The number of the projects in the subtitle of the row of a group rolls as projects join the group and leave it, as the number in a title
// does (ListItemSpec.SubtitleCount): the subtitle is the one text that it says whole, and the number that rolls in it is the Counted of that
// text. The versions that the group keeps come after the count in the same line and have digits of their own, which are no count
// whatever they are: a group of two projects and of twenty-two that keep Node.js 22.21.0, and of three that keep a plugin that is called
// python3, say lines whose number is found by its place at the beginning and not by its digits.
func TestTheNumberInTheSubtitleOfTheRowOfAGroupRollsAsProjectsJoinAndLeave(t *testing.T) {
	nodejs := map[string]string{"nodejs": "22.21.0"}
	// The last of the members leaves the group, as the menu of its project has it do (`Leave group web`), or another project joins it.
	reach := func(members int, versions map[string]string, language settings.LanguagePreference, joins bool) func(*testing.T, bool) (*testApp, func()) {
		return func(t *testing.T, reduced bool) (*testApp, func()) {
			ta, folders := groupRowApp(t, reduced, members, versions)
			if language != "" {
				ta.inLanguage(language)
				ta.settle()
			}
			return ta, func() {
				var err error
				if model := ta.app.model(); joins {
					_, err = model.AddToGroup("web", "/work/joins")
				} else {
					_, err = model.RemoveFromGroup(folders[len(folders)-1])
				}
				if err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	for _, c := range []countedControl{
		{
			name: "two projects, that keep a version with a 2 in it", role: kit.RoleText, reach: reach(2, nodejs, "", false),
			before: "2 projects · nodejs 22.21.0", after: "1 project · nodejs 22.21.0", from: "2", to: "1",
		},
		{
			// The count is the major version that the group keeps, and only the count rolls.
			name: "twenty-two projects, that keep a version of the same number, one leaves", role: kit.RoleText, reach: reach(22, nodejs, "", false),
			before: "22 projects · nodejs 22.21.0", after: "21 projects · nodejs 22.21.0", from: "22", to: "21",
		},
		{
			name: "twenty-one projects, that keep a version of the number that another makes, which joins", role: kit.RoleText, reach: reach(21, nodejs, "", true),
			before: "21 projects · nodejs 22.21.0", after: "22 projects · nodejs 22.21.0", from: "21", to: "22",
		},
		{
			// The name of the plugin ends in the count, and the version begins with it: the first of the three 3 is the count.
			name: "three projects, that keep a plugin that is called python3", role: kit.RoleText,
			reach:  reach(3, map[string]string{"python3": "3.12.1"}, "", false),
			before: "3 projects · python3 3.12.1", after: "2 projects · python3 3.12.1", from: "3", to: "2",
		},
		{
			name: "no project, which one joins", role: kit.RoleText, reach: reach(0, nil, "", true),
			before: "0 projects", after: "1 project", from: "0", to: "1",
		},
		{
			// The language writes the count first as well, with a space before the word that counts, and its own separator of a list.
			name: "two projects, in Chinese", role: kit.RoleText,
			reach:  reach(2, map[string]string{"nodejs": "22.21.0", "maven": "3.9.16"}, settings.LanguageSimplifiedChinese, false),
			before: "2 个项目 · maven 3.9.16、nodejs 22.21.0", after: "1 个项目 · maven 3.9.16、nodejs 22.21.0", from: "2", to: "1",
		},
	} {
		t.Run(c.name, c.check)
	}
}

// The digits of the count in a subtitle that has a version beside it, whose digits are the count's as well (`22 projects · nodejs 22.21.0`),
// roll in the place of the count: over the frames of the roll the pixels that change are those of the digit that changes, and none of the
// version, which is on the same line and to the right of it; where the desktop asks for less motion they change in the one frame.
func TestTheDigitsOfTheCountInTheSubtitleOfAGroupRollInPlaceAndThoseOfItsVersionStay(t *testing.T) {
	const before, after = "22 projects · nodejs 22.21.0", "21 projects · nodejs 22.21.0"
	for _, reduced := range []bool{false, true} {
		t.Run(whichMotion(reduced), func(t *testing.T) {
			ta, folders := groupRowApp(t, reduced, 22, map[string]string{"nodejs": "22.21.0"})
			ta.noticesKnown()
			ta.tester.Advance(snackBarGoes)
			c := countedControl{name: "the subtitle of a group of 22 projects", role: kit.RoleText}
			c.says(t, ta, before, "22")
			subtitle, _ := c.node(ta, before)
			rect := subtitle.Rect
			// A line of the subtitle is 20 dp high: the version is on the line of the count, so that the columns of the digit that rolls are
			// the count's alone.
			if rect.H > 24 {
				t.Fatalf("the subtitle %q is %.0f dp high, and goes on more than one line", before, rect.H)
			}
			first := ta.tester.Image()
			last, frames, rolled := first, 0, image.Rectangle{}
			if _, err := ta.app.model().RemoveFromGroup(folders[len(folders)-1]); err != nil {
				t.Fatal(err)
			}
			for range 45 {
				ta.runMain()
				ta.tester.Frame()
				now := ta.tester.Image()
				if box, changed := changeBox(last, now, rect); changed > 0 {
					frames++
					rolled = rolled.Union(box)
				}
				last = now
			}
			c.says(t, ta, after, "21")
			// What differs between the two pictures at rest is the digit of the units, whose place is that of the digit that it was.
			digit, _ := changeBox(first, last, rect)
			switch {
			case digit.Empty():
				t.Fatalf("the picture of the subtitle did not change")
			case digit.Dx() > 12:
				t.Fatalf("the digit that changes is %d px wide, and the text that follows it moves with it: the subtitle is not the plain one where it rests", digit.Dx())
			}
			if rolled.Min.X < digit.Min.X-3 || rolled.Max.X > digit.Max.X+3 {
				t.Errorf("the pixels that changed as the number rolled are in x %d..%d, and the digit that changes is in x %d..%d: the digits of the version move too",
					rolled.Min.X, rolled.Max.X, digit.Min.X, digit.Max.X)
			}
			switch {
			case reduced && frames != 1:
				t.Errorf("the subtitle changed in %d frames where the desktop asks for less motion, want the one that shows the number", frames)
			case !reduced && frames < 3:
				t.Errorf("the digit of the count changed in %d frames, and it should roll over several", frames)
			}
		})
	}
}

// The title of the group of the notices that are resolved, which a button folds and opens, stands beside its controls as the title of a
// group does in a row that the page makes (kit.InRow): as wide as its words, with the note and the button after it at their gaps, and
// not at the end of the row as the title of a page is; it is the heading that the title of every group is, named by the whole of it.
func TestTheTitleOfTheGroupOfTheResolvedNoticesStaysBesideTheButtonThatFoldsIt(t *testing.T) {
	for _, width := range []int{1280, 720} {
		for _, open := range []bool{false, true} {
			t.Run(fmt.Sprintf("%d dp, open %v", width, open), func(t *testing.T) {
				ta := officialNoticesApp(t, width)
				ta.threeGroups()
				ta.openNotices()
				ta.noticesKnown()
				const title = "Resolved · 2"
				if open {
					ta.reveal(kit.RoleButton, title)
					ta.button(title)
					ta.settle()
				}
				ta.reveal(kit.RoleButton, title)
				var heading *kit.Node
				for _, n := range ta.nodes() {
					if n.Role == kit.RoleText && n.Text == title && n.Visible() {
						heading = n
					}
				}
				folds, ok := ta.find(kit.RoleButton, title)
				if heading == nil || !ok {
					t.Fatalf("no title %q with the button that folds the group (on screen %q)", title, ta.texts())
				}
				if !heading.Heading || heading.Counted != "2" {
					t.Errorf("the title is a heading %v that rolls the number %q, want a heading that rolls 2", heading.Heading, heading.Counted)
				}
				end, gap := heading.Rect.X+heading.Rect.W, folds.Rect.X-(heading.Rect.X+heading.Rect.W)
				if gap < 0 {
					t.Errorf("the title ends at %.0f, and the button that folds the group begins at %.0f: they overlap", end, folds.Rect.X)
				}
				// What is between them is the note that says how a notice gets into the group, and the gaps around it: less than the button is
				// wide. The title that is the width of the row would have the button at its end.
				if gap > folds.Rect.W {
					t.Errorf("the button is %.0f dp from the end of the title, where the note and its gaps are less than %.0f: the title takes the room of the row", gap, folds.Rect.W)
				}
				// The title has none of the padding that the title of a page has (24 dp above it and 8 below), which the row that holds it has
				// already: with it, it would stand lower than the button, whose middle is that of the row.
				if middle := func(n *kit.Node) float32 { return n.Rect.Y + n.Rect.H/2 }; middle(heading)-middle(folds) > 1 || middle(folds)-middle(heading) > 1 {
					t.Errorf("the title is at y %.0f and the button at y %.0f: they are not on the same line", middle(heading), middle(folds))
				}
			})
		}
	}
}
