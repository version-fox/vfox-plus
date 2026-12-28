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

// The page of the SDKs of the system and the page of the notices are awake as they are touched (docs/en/dev/design-system.md#awake-on-touch),
// as the pages of the plugins are: the parts that a page is made of settle in one after another as it is shown (pages.Arrival), the first
// eight of them, from kit.StaggerRise dp below their places, and the others are where they are; with less motion nothing moves, and none
// of it asks for a frame once it has settled. The tests step the clock 16 ms at a time, as those of the pages of the plugins do, and read
// where the parts are as the box that they are drawn in has them.

import (
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// systemMoving is the application against a vfox whose plugins find SDKs of the system, with its springs moving, in a window of the size
// of a screen, once the plugins have looked: the page of the SDKs of the system is made from what they found as it is shown.
func systemMoving(t *testing.T, preferences mui.Preferences) *testApp {
	t.Helper()
	ta := newTestApp(t, testsupport.SystemRunner(), 1280, 800, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.tester.SetPreferences(preferences)
	ta.until("what the plugins find", func() bool {
		return ta.text("5 SDKs not managed by vfox") && !ta.app.model().System.Snapshot().Scanning
	})
	// The rows of the overview are in their places, where the button that opens the page is pressed.
	ta.tester.Advance(3 * time.Second)
	return ta
}

// systemParts are the texts that show the parts of the page of the SDKs of the system that come in on their turns, in the order of the page: the
// filter and the title of the group of what is ready to link, the title of each SDK with its installs, and the plugins that cannot look.
var systemParts = []string{"Ready to link", "flutter", "golang", "java", "nodejs", "Plugins that cannot look"}

// systemTitle is the title of the page, which the shell moves in with the page, and which the parts are measured from.
const systemTitle = "SDKs on this computer"

// staysAt says that the part was at its place in each frame: it does not come in, as the parts after the eighth do not.
func staysAt(t *testing.T, row string, path []float32, rest float32) {
	t.Helper()
	for i, at := range path {
		if math.Abs(float64(at-rest)) > 0.01 {
			t.Errorf("%s is %.2f dp from its place in frame %d: it moved where nothing moves (%.1f)", row, at-rest, i, path)
			return
		}
	}
}

func TestThePartsOfThePageOfTheSystemSettleInOneAfterAnother(t *testing.T) {
	ta := systemMoving(t, mui.Preferences{TextScale: 1})
	// The parts are as large as the cards of the registry, which a window that the processor draws has in their places at once.
	pressedOnAGPU(t, ta, kit.RoleButton, "View")
	shownWithin(t, ta, append(systemParts, systemTitle)...)
	layers := ta.tester.Stats().Layers
	paths, rest := arrivalPaths(t, ta, systemParts, systemTitle, rowY, 30)
	checkStagger(t, systemParts, paths, rest, kit.StaggerRise)
	if made := ta.tester.Stats().Layers - layers; made != 0 {
		t.Errorf("%d layers were made as the parts came in: they move by their pose, which draws none", made)
	}
	quiet(t, ta, "the page of the SDKs of the system")
}

func TestThePageOfTheSystemIsInItsPlaceAtOnceWhereTheProcessorDrawsTheWindow(t *testing.T) {
	ta := systemMoving(t, mui.Preferences{TextScale: 1})
	if !ta.app.env.Software.Peek() {
		t.Fatal("the tester is drawn by the processor, and the environment follows it")
	}
	pressed(t, ta, kit.RoleButton, "View")
	shownWithin(t, ta, append(systemParts, systemTitle)...)
	paths, rest := arrivalPaths(t, ta, systemParts, systemTitle, rowY, 30)
	for _, part := range systemParts {
		staysAt(t, part, paths[part], rest[part])
	}
	quiet(t, ta, "the page of the SDKs of the system, drawn by the processor")
}

func TestThePageOfTheSystemIsInItsPlaceAtOnceWhereTheSystemAsksForLessMotion(t *testing.T) {
	ta := systemMoving(t, mui.Preferences{TextScale: 1, ReduceMotion: true})
	pressedOnAGPU(t, ta, kit.RoleButton, "View")
	shownWithin(t, ta, append(systemParts, systemTitle)...)
	paths, rest := arrivalPaths(t, ta, systemParts, systemTitle, rowY, 30)
	for _, part := range systemParts {
		staysAt(t, part, paths[part], rest[part])
	}
	quiet(t, ta, "the page of the SDKs of the system, where nothing moves")
}

// The look of a plugin that ends after the page was shown lists its SDK where it comes, in its place at once: what a page adds as it
// changes is not part of its arrival, and the layers that the entrance of a part is seen in are made as the page is shown, not again.
func TestAnSDKThatThePageOfTheSystemListsAfterItWasShownIsInItsPlaceAtOnce(t *testing.T) {
	runner := testsupport.SystemRunner()
	// The plugin of nodejs looks for longer than the parts of a page take to come in, and than the page is looked at for.
	runner.SlowDown("link --detect nodejs", 1200*time.Millisecond)
	ta := newTestApp(t, runner, 1280, 800, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.tester.SetPreferences(mui.Preferences{TextScale: 1})
	// The overview lists what the plugins find once they have all looked: the page is opened from the toolchain, while one looks.
	ta.button("Toolchain")
	ta.tester.Advance(3 * time.Second)
	pressedOnAGPU(t, ta, kit.RoleButton, systemTitle)
	shownWithin(t, ta, systemTitle, "golang")
	if _, there := ta.tester.Find("nodejs"); there {
		t.Fatal("the plugin of nodejs has looked: the page was shown while it looks")
	}
	// The parts that the quick plugins found came in on their turns; the one that the slow plugin finds comes after the page was shown.
	ta.tester.Advance(time.Second)
	// The window is a GPU's in every frame that is drawn until the SDK is listed (the window says again in each frame that it paints that
	// the processor draws it, and the SDK is made in a frame that it is not painted yet): a part is in its place from the start where the
	// processor draws the window, which would hide that the SDK is not one that comes in.
	for range 1000 {
		ta.app.env.Software.Set(false)
		ta.runMain()
		ta.tester.Frame()
		if _, there := ta.tester.Find("nodejs"); there {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	if _, there := ta.tester.Find("nodejs"); !there {
		t.Fatalf("the plugin of nodejs did not list its SDK: %q", ta.texts())
	}
	anchor, _ := ta.tester.Find(systemTitle)
	var path []float32
	for range 30 {
		box, there := ta.tester.Find("nodejs")
		if !there {
			t.Fatalf("the frame does not show nodejs: %q", ta.texts())
		}
		path = append(path, box.Y-anchor.Y)
		ta.tester.Advance(16 * time.Millisecond)
	}
	ta.tester.Advance(2 * time.Second)
	box, _ := ta.tester.Find("nodejs")
	staysAt(t, "nodejs", path, box.Y-anchor.Y)
}

// pageOfTheSystemCase is the touch that brings the page of the SDKs of the system in, in a window that a GPU draws, and the page of the
// notices in a window of 1280 by 800 dp, as a budget measures them.
func systemPageCases() []pageCase {
	return []pageCase{
		{"the page of the SDKs of the system comes in", func(t *testing.T) *testApp {
			return systemMoving(t, mui.Preferences{TextScale: 1})
		}, func(ta *testApp) { pressedOnAGPU(ta.t, ta, kit.RoleButton, "View") }, false, true},
		{"the page of the notices comes in", func(t *testing.T) *testApp {
			ta := noticesMoving(t)
			ta.threeGroups()
			ta.tester.SetPreferences(mui.Preferences{TextScale: 1})
			ta.reveal(kit.RoleButton, "All notices")
			return ta
		}, func(ta *testApp) { pressed(ta.t, ta, kit.RoleButton, "All notices") }, false, false},
	}
}

// noticesMoving is the application on the machine of every official plugin, with its springs moving, in a window of 1280 by 800 dp: the
// page of the notices is made from the twelve that are new as it is shown.
func noticesMoving(t *testing.T) *testApp {
	t.Helper()
	preferences := settings.DefaultSettings()
	preferences.Projects = officialFolders(t)
	ta := newTestAppOn(t, "linux", testsupport.OfficialRunner(), 1280, 800, settings.NewMemorySettingsStore(preferences))
	ta.start()
	ta.officialReady()
	return ta
}

// noticeParts are the texts of the first parts of the page of the notices in its three groups: the title of the group of the new, and the
// seven rows under it that come in on their turns; the one after them (noticeAfter) is in its place from the start.
var noticeParts = []string{
	"New · 8", "polyglot-monorepo: 3 versions are missing", "gradle@8.14.3 changed", "java@21.0.12.1+1-tem is shadowed on PATH",
	"nodejs@18.20.8 has a broken alias", "python@3.16.0a2 is half installed", "rust has no plugin", "5 SDKs not managed by vfox",
}

const (
	noticeAfter = "flutter@system changed"
	noticeTitle = "Notices"
)

func TestTheGroupsAndTheNoticesOfThePageOfTheNoticesSettleInOneAfterAnother(t *testing.T) {
	ta := noticesMoving(t)
	ta.threeGroups()
	ta.tester.SetPreferences(mui.Preferences{TextScale: 1})
	ta.reveal(kit.RoleButton, "All notices")
	pressed(t, ta, kit.RoleButton, "All notices")
	rows := append(slices.Clone(noticeParts), noticeAfter)
	shownWithin(t, ta, append(rows, noticeTitle)...)
	layers := ta.tester.Stats().Layers
	paths, rest := arrivalPaths(t, ta, rows, noticeTitle, rowY, 30)
	// The first eight rise from kit.StaggerRise dp below their places, one after another, and the ninth is where it is.
	checkStagger(t, noticeParts, paths, rest, kit.StaggerRise)
	staysAt(t, noticeAfter, paths[noticeAfter], rest[noticeAfter])
	if made := ta.tester.Stats().Layers - layers; made != 0 {
		t.Errorf("%d layers were made as the notices came in: they move by their pose, which draws none", made)
	}
	quiet(t, ta, "the page of the notices")
}

func TestThePageOfTheNoticesIsInItsPlaceAtOnceWhereTheSystemAsksForLessMotion(t *testing.T) {
	ta := noticesMoving(t)
	ta.threeGroups()
	ta.tester.SetPreferences(mui.Preferences{TextScale: 1, ReduceMotion: true})
	ta.reveal(kit.RoleButton, "All notices")
	pressed(t, ta, kit.RoleButton, "All notices")
	rows := append(slices.Clone(noticeParts), noticeAfter)
	shownWithin(t, ta, append(rows, noticeTitle)...)
	paths, rest := arrivalPaths(t, ta, rows, noticeTitle, rowY, 30)
	for _, row := range rows {
		staysAt(t, row, paths[row], rest[row])
	}
	quiet(t, ta, "the page of the notices, where nothing moves")
}

// A notice that is marked takes its place in another group: it is made after the page was shown, and is there at once, as the rows that the
// list makes as it is scrolled to are. The page has few parts, the number that come in on their turns (kit.StaggerMax) not being reached by
// them: one that is made late would be one of them, were it not for the window that the arrival is open for (pages.ArrivalWindow).
func TestANoticeThatTakesItsPlaceInAnotherGroupIsThereAtOnce(t *testing.T) {
	ta := noticesMoving(t)
	// The findings that the health check leaves out are resolved, and only that of gradle is new beside the two notices that are not
	// findings: the page is made of a few parts.
	ta.checkHealthAgain(doctorWithout(t, func(message string) bool { return !strings.Contains(message, "gradle@8.14.3") }))
	ta.tester.SetPreferences(mui.Preferences{TextScale: 1})
	ta.reveal(kit.RoleButton, "All notices")
	pressed(t, ta, kit.RoleButton, "All notices")
	shownWithin(t, ta, noticeTitle, noticeParts[2])
	ta.tester.Advance(3 * time.Second)
	pressed(t, ta, kit.RoleButton, "Mark gradle@8.14.3 changed as read")
	// The row is in the group of what was read, under its title, as one that was read before it is: it is not seen coming in from below
	// its place by the distance that the rows of the page start at.
	var path []float32
	for range 40 {
		ta.tester.Advance(16 * time.Millisecond)
		anchor, titled := ta.tester.Find("Read · 1")
		box, there := ta.tester.Find("gradle@8.14.3 changed")
		if titled && there {
			path = append(path, box.Y-anchor.Y)
		}
	}
	if len(path) < 10 {
		t.Fatalf("the notice and the title of its group were seen together in %d frames: %q", len(path), ta.texts())
	}
	staysAt(t, "gradle@8.14.3 changed", path, path[len(path)-1])
}
