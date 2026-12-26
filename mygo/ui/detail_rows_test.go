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
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// rowsBeyond is how many rows mygo's list makes beyond each edge of what shows, for assistive technology to read (ui.ListElement.Overscan).
const rowsBeyond = 2

// rowsMade are the rows of the versions installed that are made, as the registry of the window has them, and those of them that it drew, from
// the top of the window down.
func rowsMade(ta *testApp) (made, shown []*kit.Node) {
	for _, n := range ta.nodes() {
		if n.Role == kit.RoleListItem && strings.HasPrefix(n.Name, "24.") {
			made = append(made, n)
			if n.Visible() {
				shown = append(shown, n)
			}
		}
	}
	slices.SortFunc(shown, func(a, b *kit.Node) int { return cmp.Compare(a.Rect.Y, b.Rect.Y) })
	return made, shown
}

// rowsNumber is the N of the version 24.N.0 that the row of the name is of.
func rowsNumber(t *testing.T, name string) int {
	t.Helper()
	fields := strings.Split(name, ".")
	n, err := strconv.Atoi(fields[1])
	if len(fields) < 3 || err != nil {
		t.Fatalf("%q is no row of a version 24.N.0", name)
	}
	return n
}

// rowsFollow fails where the rows that are shown do not follow each other down the page: each the version before the one above it, and
// under it, the hairline between them.
func rowsFollow(t *testing.T, shown []*kit.Node) {
	t.Helper()
	for i := 1; i < len(shown); i++ {
		above, below := shown[i-1], shown[i]
		if gap := below.Rect.Y - above.Rect.Y - above.Rect.H; gap < 0 || gap > 4 {
			t.Errorf("%q is %g dp under %q, at %v and %v", below.Name, gap, above.Name, below.Rect, above.Rect)
		}
		if rowsNumber(t, below.Name) != rowsNumber(t, above.Name)-1 {
			t.Errorf("%q follows %q", below.Name, above.Name)
		}
	}
}

// rowsFocused is what has the focus, as assistive technology reads it.
func rowsFocused(ta *testApp) mui.AccessInfo {
	for _, n := range ta.tester.AccessAll() {
		if n.Focused {
			return n
		}
	}
	return mui.AccessInfo{}
}

// Only the rows of the versions near what shows are made, and rowsBeyond of them past each edge of it, wherever the page is scrolled to, and
// they follow each other down it: a plugin may have hundreds of versions, whose rows cost too much to hold.
func TestOnlyTheRowsNearWhatShowsOfTheVersionsInstalledAreMade(t *testing.T) {
	ta := placeOpen(t, 800, true, 200)
	scroll := ta.app.pages.detail.scroll
	// At the start of the page there is nothing above the versions that show, at its end nothing under them.
	for _, place := range []struct {
		at    float32
		edges int
	}{{0, 1}, {5000, 2}, {100000, 1}} {
		scroll.ScrollTo(0, place.at)
		ta.settle()
		made, shown := rowsMade(ta)
		if len(shown) < 6 {
			t.Fatalf("at %g: %d rows show, too few to tell (%q)", place.at, len(shown), ta.texts())
		}
		if beyond := len(made) - len(shown); beyond != place.edges*rowsBeyond {
			t.Errorf("at %g: %d rows are made, of which %d show: %d past what shows, want %d past each of its edges that has rows", place.at,
				len(made), len(shown), beyond, rowsBeyond)
		}
		rowsFollow(t, shown)
		// A page that rests asks for no frame: the rows are made as it is scrolled, and not looked after in each frame.
		ta.tester.Advance(2 * time.Second)
		drawn := ta.tester.Stats().Frames
		ta.tester.Advance(2 * time.Second)
		if got := ta.tester.Stats().Frames - drawn; got != 0 {
			t.Errorf("at %g: the page draws %d frames in two seconds of rest", place.at, got)
		}
	}
	// The end of the versions is the end of the page: the last version of all shows there.
	_, shown := rowsMade(ta)
	if got := rowsNumber(t, shown[len(shown)-1].Name); got != 1 {
		t.Errorf("the page ends at %q, not at the last version", shown[len(shown)-1].Name)
	}
}

// Tab goes through every version, one control after another, and the page shows each as it comes to it: the rows ahead are made before Tab
// reaches them, and the page is scrolled to them.
func TestTabGoesThroughEveryVersionInstalledAndShowsIt(t *testing.T) {
	const count = 30
	ta := placeOpen(t, 360, true, count)
	pressed(t, ta, kit.RoleButton, fmt.Sprintf("Versions (%d)", count))
	ta.settle()
	var reached []string
	for step := 0; len(reached) < count && step < 4*count; step++ {
		ta.tester.Key(0, mui.KeyTab)
		ta.settle()
		focus := rowsFocused(ta)
		if more, ok := strings.CutPrefix(focus.Name, "More actions for "); ok {
			reached = append(reached, more)
		}
		if strings.HasPrefix(focus.Name, "Use") || strings.HasPrefix(focus.Name, "More") {
			// What shows of the control is all of it: the smallest is 40 dp high.
			if b := focus.Bounds; b.H < 39.5 || b.Y < 0 || b.Y+b.H > 360.5 {
				t.Errorf("step %d: the focus is on %q, of which %v shows", step, focus.Name, b)
			}
		}
	}
	var want []string
	for i := count; i >= 1; i-- {
		want = append(want, fmt.Sprintf("24.%d.0", i))
	}
	if !slices.Equal(reached, want) {
		t.Errorf("Tab went through %v, want %v", reached, want)
	}
}

// The row with the focus stays made as the page is scrolled away from it, and Tab goes on from it to the rows after it, which the page is
// scrolled back to.
func TestTheVersionWithTheFocusStaysAsThePageScrollsAwayFromIt(t *testing.T) {
	ta := placeOpen(t, 600, true, 200)
	pressed(t, ta, kit.RoleButton, "Versions (200)")
	ta.settle()
	for range 10 {
		ta.tester.Key(0, mui.KeyTab)
		if rowsFocused(ta).Name == "More actions for 24.200.0" {
			break
		}
	}
	if name := rowsFocused(ta).Name; name != "More actions for 24.200.0" {
		t.Fatalf("Tab came to %q, not to the first version", name)
	}
	ta.app.pages.detail.scroll.ScrollTo(0, 8000)
	ta.settle()
	if name := rowsFocused(ta).Name; name != "More actions for 24.200.0" {
		t.Fatalf("the focus is on %q once the page scrolled away from the version that had it", name)
	}
	for _, want := range []string{"Use", "More ways to use this version", "More actions for 24.199.0"} {
		ta.tester.Key(0, mui.KeyTab)
		ta.settle()
		focus := rowsFocused(ta)
		if focus.Name != want || focus.Bounds.H < 39.5 {
			t.Errorf("Tab came to %q, of which %v shows, want the whole of %q", focus.Name, focus.Bounds, want)
		}
	}
}

// rowsTagged is what vfox list says of nodejs where count versions of it are installed, of which every fifth is linked and named in several
// ways, which its row says in tags that take a line of their own.
func rowsTagged(count int) string {
	var list strings.Builder
	list.WriteString("All installed sdk versions\n└─┬nodejs\n")
	for i := count; i >= 1; i-- {
		mark := "├"
		if i == 1 {
			mark = "└"
		}
		tags := ""
		if i%5 == 0 {
			tags = fmt.Sprintf(" (linked → /opt/node/24.%d) [alias: production-server, staging-server, nightly-build, release-candidate, "+
				"long-term-support, development-machine]", i)
		}
		fmt.Fprintf(&list, "  %s──24.%d.0%s\n", mark, i, tags)
	}
	return list.String()
}

// What shows stays where it is as rows above it turn out taller than they were taken to be: a page that was scrolled deep at once scrolls
// back through rows that it never measured, a little at a time or more than the rows made beyond what shows.
func TestTheVersionsStayWhereTheyAreAsTallerRowsAboveThemAreMeasured(t *testing.T) {
	runner := testsupport.FixtureRunner()
	runner.On("list", core.ProcessOutput{Stdout: rowsTagged(200)})
	ta := newTestApp(t, runner, 800, 800, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.button("Toolchain")
	ta.settle()
	ta.item("nodejs")
	ta.settle()
	ta.app.pages.detail.scroll.ScrollTo(0, 9500)
	ta.settle()
	_, shown := rowsMade(ta)
	heights := map[float32]bool{}
	for _, n := range shown {
		heights[n.Rect.H] = true
	}
	if len(heights) < 2 {
		t.Fatalf("the rows that show are all as high, %v: the test is of rows that differ", heights)
	}
	for step := range 30 {
		_, shown := rowsMade(ta)
		row := shown[1]
		// The wheel moves the content down.
		by := float32(100 + 200*(step%2))
		ta.tester.Scroll(mui.Point{X: 500, Y: 500}, 0, -by)
		ta.settle()
		_, after := rowsMade(ta)
		at := slices.IndexFunc(after, func(n *kit.Node) bool { return n.Name == row.Name })
		if at < 0 {
			t.Fatalf("step %d: %q is gone", step, row.Name)
		}
		if got := after[at].Rect.Y - row.Rect.Y; got < by-0.5 || got > by+0.5 {
			t.Errorf("step %d: %q moved by %g dp as the page was scrolled by %g", step, row.Name, got, by)
		}
		rowsFollow(t, after)
	}
}

// The rows of the versions follow each other down the page after one is taken away and as the text of the desktop grows, whether the
// tab holds them or they are rows of the list.
func TestTheRowsOfTheVersionsFollowEachOtherAsTheyChange(t *testing.T) {
	for _, count := range []int{versionsInTheTab, 30} {
		t.Run(fmt.Sprintf("%d versions", count), func(t *testing.T) {
			ta := placeOpen(t, 800, true, count)
			scroll := ta.app.pages.detail.scroll
			before := scroll.MaxY()
			gone := fmt.Sprintf("24.%d.0", count-2)
			list := strings.Replace(placeVersionsOf(count), "  ├──"+gone+"\n", "", 1)
			ta.runner.On("list", core.ProcessOutput{Stdout: list})
			ta.app.refresh()
			ta.until("the version to go", func() bool {
				made, _ := rowsMade(ta)
				return !slices.ContainsFunc(made, func(n *kit.Node) bool { return n.Name == gone })
			})
			ta.settle()
			_, shown := rowsMade(ta)
			for i := 1; i < len(shown); i++ {
				above, below := shown[i-1], shown[i]
				if gap := below.Rect.Y - above.Rect.Y - above.Rect.H; gap < 0 || gap > 4 {
					t.Errorf("%q is %g dp under %q once %s is gone", below.Name, gap, above.Name, gone)
				}
			}
			// The height of a page whose list makes only the rows near what shows is estimated beyond them.
			if got := before - scroll.MaxY(); count <= versionsInTheTab && (got < 72 || got > 76) {
				t.Errorf("the page is %g dp shorter with one version less", got)
			}
			ta.tester.SetPreferences(mui.Preferences{ReduceMotion: true, TextScale: 1.5})
			ta.settle()
			_, shown = rowsMade(ta)
			if len(shown) == 0 || shown[0].Rect.H <= 74 {
				t.Fatalf("the rows are not taller at 150 %%: %d shown", len(shown))
			}
			for i := 1; i < len(shown); i++ {
				above, below := shown[i-1], shown[i]
				if gap := below.Rect.Y - above.Rect.Y - above.Rect.H; gap < 0 || gap > 6 {
					t.Errorf("%q is %g dp under %q at 150 %%", below.Name, gap, above.Name)
				}
			}
		})
	}
}

// Assistive technology is told which of how many versions installed each row is, where the rows are those of the tab and where they are rows of the
// list of the details, whose own count is of every row of the page, and is told anew as one is removed.
func TestEachVersionInstalledSaysItsPlaceAmongThem(t *testing.T) {
	for _, count := range []int{12, 200} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			ta := placeOpen(t, 800, true, count)
			check := func(missing, size int) {
				t.Helper()
				said := 0
				for _, n := range ta.tester.AccessAll() {
					// An item is named by what is in it; the row of the tab, an item of the list of the details too, holds every version.
					if n.Role != mui.RoleListItem || !strings.HasPrefix(n.Name, "24.") || strings.Count(n.Name, "More actions for") != 1 {
						continue
					}
					said++
					number := rowsNumber(t, n.Name)
					// The newest is first, and a number above the missing one is one place later than without it.
					pos := count - number + 1
					if missing > number {
						pos--
					}
					if n.PosInSet != pos || n.SetSize != size {
						t.Errorf("%q says it is %d of %d, want %d of %d", n.Name, n.PosInSet, n.SetSize, pos, size)
					}
				}
				if said == 0 {
					t.Fatalf("no row of a version is read (%q)", ta.texts())
				}
			}
			check(0, count)
			list := strings.Replace(placeVersionsOf(count), "  ├──24."+fmt.Sprint(count-1)+".0\n", "", 1)
			ta.runner.On("list", core.ProcessOutput{Stdout: list})
			ta.app.refresh()
			ta.until("the version to go", func() bool {
				_, ok := ta.find(kit.RoleButton, fmt.Sprintf("Versions (%d)", count-1))
				return ok
			})
			ta.settle()
			check(count-1, count-1)
		})
	}
}
