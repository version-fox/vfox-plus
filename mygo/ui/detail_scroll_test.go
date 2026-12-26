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
	"fmt"
	"math"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// oldestUsed is the application in a window of 1000 by 700 dp with the details of nodejs open on the versions of list, the oldest of which,
// 24.1.0, is the one in use. The buttons of a row are under its text in a window that narrow, and the row of the version in use has none: the
// rows are of two heights, and the taller ones are the most. Where reduced is true the desktop asks for less motion.
func oldestUsed(t *testing.T, list string, reduced bool) *testApp {
	t.Helper()
	runner := testsupport.FixtureRunner()
	runner.On("list", core.ProcessOutput{Stdout: list})
	runner.On("current", core.ProcessOutput{Stdout: "nodejs -> 24.1.0\n"})
	ta := newTestApp(t, runner, 1000, 700, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	if !reduced {
		ta.tester.SetPreferences(mui.Preferences{TextScale: 1})
	}
	ta.button("Toolchain")
	ta.tester.Advance(2 * time.Second)
	ta.item("nodejs")
	ta.tester.Advance(2 * time.Second)
	return ta
}

// topVersion is the row of a version that is highest in the window, of those drawn.
func topVersion(t *testing.T, ta *testApp) *kit.Node {
	t.Helper()
	_, rows := rowsMade(ta)
	if len(rows) == 0 {
		t.Fatalf("no version shows (%q)", ta.texts())
	}
	return rows[0]
}

// atEnd scrolls the details to their end, where the version in use, which is the oldest, is the last row.
func atEnd(t *testing.T, ta *testApp) {
	t.Helper()
	ta.app.pages.detail.scroll.ScrollTo(0, math.MaxFloat32)
	ta.tester.Advance(2 * time.Second)
	_, rows := rowsMade(ta)
	if len(rows) == 0 || rows[len(rows)-1].Name != "24.1.0, Global" {
		t.Fatalf("the end of the page does not show the version in use (%q)", ta.texts())
	}
	heights := map[float32]bool{}
	for _, row := range rows {
		heights[row.Rect.H] = true
	}
	if len(heights) < 2 {
		t.Fatalf("the rows that show are all as high, %v: the test is of rows of two heights", heights)
	}
}

// wheelAt is a point over the details, at which the wheel is turned.
var wheelAt = mui.Point{X: 600, Y: 400}

// Scrolling up from the end shows newer versions at each step, at the pace of the wheel, and none of the frames is without rows: what was
// measured of the rows above must not send the page back to where it came from, whatever the heights of the rows turn out to be.
func TestScrollingUpFromTheEndOfTheVersionsNeverGoesBack(t *testing.T) {
	ta := oldestUsed(t, placeVersionsOf(200), true)
	atEnd(t, ta)
	start := topVersion(t, ta)
	last := rowsNumber(t, start.Name)
	for step := range 40 {
		// The wheel moves the content down.
		ta.tester.Scroll(wheelAt, 0, -300)
		for range 4 {
			ta.tester.Frame()
			_, rows := rowsMade(ta)
			if len(rows) < 4 {
				t.Fatalf("step %d: %d rows show in a frame (%q)", step, len(rows), ta.texts())
			}
		}
		ta.settle()
		row := topVersion(t, ta)
		now := rowsNumber(t, row.Name)
		if now < last || step > 2 && now == last {
			t.Fatalf("step %d: the top of the window went from 24.%d.0 to %s", step, last, row.Name)
		}
		last = now
	}
	// 40 steps of 300 dp are 12 000 dp, more than 100 rows of about 100 dp.
	if first := rowsNumber(t, start.Name); last < first+100 {
		t.Errorf("the page came from 24.%d.0 to 24.%d.0 in 40 turns of the wheel", first, last)
	}
}

// Each turn of a wheel that glides moves the page by all of it, with the desktop's motion on: nothing that the page does about the rows as they
// are measured takes the wheel from the person in the middle of the glide.
func TestTheWheelTravelsTheWholeOfATurnUpFromTheEndOfTheVersions(t *testing.T) {
	ta := oldestUsed(t, placeVersionsOf(200), false)
	atEnd(t, ta)
	for step := range 20 {
		_, rows := rowsMade(ta)
		row := rows[1]
		ta.tester.Wheel(wheelAt, 0, -300, false, 0)
		ta.tester.Advance(time.Second)
		_, after := rowsMade(ta)
		moved := float32(0)
		found := false
		for _, other := range after {
			if other.Name == row.Name {
				moved, found = other.Rect.Y-row.Rect.Y, true
			}
		}
		if !found || moved < 299 || moved > 301 {
			t.Fatalf("step %d: %q moved by %g dp of 300 (found %v; now %q)", step, row.Name, moved, found, after[0].Name)
		}
	}
}

// The versions are where they were left when the page is shown again, and when the page of the versions to download comes back: the rows that
// are made anew are not taken to be as high as they were before they are measured.
func TestTheVersionsAreWhereTheyWereLeftWhenTheirPageIsShownAgain(t *testing.T) {
	for _, trip := range []struct {
		what            string
		reduced         bool
		leave, comeBack func(ta *testApp, d *detailState)
	}{
		{
			what:     "the settings",
			reduced:  true,
			leave:    func(ta *testApp, _ *detailState) { ta.button("Settings") },
			comeBack: func(ta *testApp, _ *detailState) { ta.button("Toolchain") },
		},
		{
			what:     "the versions to download",
			reduced:  true,
			leave:    func(ta *testApp, d *detailState) { ta.app.browse(d) },
			comeBack: func(ta *testApp, d *detailState) { ta.app.showTab(d, tabInstalled) },
		},
		{
			what:     "the options",
			reduced:  true,
			leave:    func(ta *testApp, d *detailState) { ta.app.showTab(d, tabOptions) },
			comeBack: func(ta *testApp, d *detailState) { ta.app.showTab(d, tabInstalled) },
		},
		{
			what:     "the options, with motion",
			leave:    func(ta *testApp, d *detailState) { ta.app.showTab(d, tabOptions) },
			comeBack: func(ta *testApp, d *detailState) { ta.app.showTab(d, tabInstalled) },
		},
	} {
		t.Run(trip.what, func(t *testing.T) {
			// Every fifth row is taller, by the line of its names: the page cannot tell a row's height before it has measured it.
			ta := oldestUsed(t, rowsTagged(200), trip.reduced)
			d := ta.app.pages.detail
			// Deep in the page, where the rows above have been scrolled past and measured.
			for range 30 {
				ta.tester.Scroll(wheelAt, 0, 300)
				ta.settle()
			}
			before := topVersion(t, ta)
			trip.leave(ta, d)
			ta.tester.Advance(2 * time.Second)
			trip.comeBack(ta, d)
			ta.tester.Advance(2 * time.Second)
			after := topVersion(t, ta)
			if after.Name != before.Name || after.Rect.Y < before.Rect.Y-1 || after.Rect.Y > before.Rect.Y+1 {
				t.Errorf("after %s the top of the window shows %q at %g, and showed %q at %g", trip.what, after.Name, after.Rect.Y, before.Name,
					before.Rect.Y)
			}
		})
	}
}

// The versions stay rows of the tab, or of the list of the details, as they came to be shown, while one is installed or removed: rows that moved
// from the one to the other would all be made anew, and where they are many, at a different place.
func TestTheVersionsStayWhereTheyAreMadeAsOneIsInstalledOrRemoved(t *testing.T) {
	for _, change := range []struct {
		from, to int
		// all says that all of the versions are made, as the tab makes them.
		all bool
	}{{versionsInTheTab, versionsInTheTab + 1, true}, {versionsInTheTab + 1, versionsInTheTab, false}} {
		t.Run(fmt.Sprintf("%d to %d", change.from, change.to), func(t *testing.T) {
			ta := placeOpen(t, 800, true, change.from)
			check := func(when string, count int) {
				made, _ := rowsMade(ta)
				if all := len(made) == count; all != change.all {
					t.Errorf("%s: %d of %d rows are made", when, len(made), count)
				}
			}
			check("at first", change.from)
			ta.runner.On("list", core.ProcessOutput{Stdout: placeVersionsOf(change.to)})
			ta.app.refresh()
			ta.until("the version to come or go", func() bool {
				_, ok := ta.find(kit.RoleButton, fmt.Sprintf("Versions (%d)", change.to))
				return ok
			})
			ta.settle()
			check("after the change", change.to)
			// Shown anew, the number of the versions tells how they are made.
			ta.app.showTab(ta.app.pages.detail, tabOptions)
			ta.settle()
			ta.app.showTab(ta.app.pages.detail, tabInstalled)
			ta.settle()
			made, _ := rowsMade(ta)
			if all := len(made) == change.to; all != (change.to <= versionsInTheTab) {
				t.Errorf("shown anew: %d of %d rows are made", len(made), change.to)
			}
		})
	}
}
