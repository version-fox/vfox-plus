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

package pages_test

// The list that Arrival.Group makes of the items that a page gives (docs/en/dev/design-system.md#the-plugins-in-motion) asks the page for
// them once for each change of what they read, however many rows the list has, as kit.ListGroup does, which it stands in for where the
// rows come in on their turns. A row that asked for the whole list by itself made the work of a change as many times as the list has
// rows: 40 200 items for the 200 versions that a page of the plugins lists at first, and 360 600 for 600 of them.

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// groupBuilt makes a group of n rows in a window and returns how many items the page was asked to make while the window made it, and how
// many after one change of what the items read, with the window. The page counts its items: each is made by the function that
// Arrival.Group follows.
func groupBuilt(t *testing.T, n int) (first, changed int, tt *ui.Tester) {
	t.Helper()
	made := 0
	round := ui.NewSignal(0)
	var arrival pages.Arrival
	tt, _ = window(t, false, func(k kit.Ctx) {
		ui.ScrollView().Children(func() {
			arrival.Group(k, "rows", 0, func() []kit.ListItemSpec {
				at := round.Get()
				items := make([]kit.ListItemSpec, n)
				for i := range items {
					made++
					items[i] = kit.ListItemSpec{ID: i, Title: fmt.Sprintf("row %d of round %d", i, at)}
				}
				return items
			})
		})
	})
	tt.Advance(time.Second)
	first, made = made, 0
	round.Set(1)
	tt.Advance(time.Second)
	return first, made, tt
}

// The work of a group, as it is made and as something that its items read changes, is that of one list of n items, and grows with n and
// no faster: 50, 200 and 600 rows ask for 50, 200 and 600 items (at most twice that, which leaves room for a change that asks for the
// list twice), where a row that asked for the list by itself made them n * n.
func TestTheItemsOfAGroupAreAskedForOnceForEachChangeWhateverTheNumberOfRows(t *testing.T) {
	counts := map[int]int{}
	for _, n := range []int{50, 200, 600} {
		first, changed, tt := groupBuilt(t, n)
		t.Logf("%d rows: %d items asked for as the group was made, %d after one change", n, first, changed)
		if first < n || changed < n {
			t.Errorf("%d rows: %d items were asked for as the group was made and %d after a change, fewer than the rows", n, first, changed)
		}
		if limit := 2 * n; first > limit || changed > limit {
			t.Errorf("%d rows: %d items were asked for as the group was made and %d after a change, over the %d that a list of that many rows takes",
				n, first, changed, limit)
		}
		counts[n] = changed
		// The rows show the items of the change: following the list once for all of them leaves them as alive as each following it was.
		if want := "row 0 of round 1"; !shows(tt, want) {
			t.Errorf("%d rows: the first row does not show %q after the change: %s", n, want, showing(tt))
		}
	}
	// The rows grow 12 times from 50 to 600, and the items that a change asks for with them, a little over that at the most.
	if limit := 12 * 3 / 2 * counts[50]; counts[600] > limit {
		t.Errorf("600 rows ask for %d items after a change and 50 rows for %d: the work grows faster than the rows do (over %d)", counts[600], counts[50], limit)
	}
}

// A row follows its item by the ID that the item has, as the rows of kit.ListGroup do: the rows are those of the items that there are,
// in the order that the items give, whichever came or went and whatever place each had before.
func TestTheRowsOfAGroupAreThoseOfItsItemsInTheirOrder(t *testing.T) {
	steps := [][]string{{"alpha", "beta", "gamma"}, {"gamma", "alpha"}, {"delta", "gamma", "beta", "alpha"}}
	step := ui.NewSignal(0)
	var arrival pages.Arrival
	tt, _ := window(t, false, func(k kit.Ctx) {
		ui.ScrollView().Children(func() {
			arrival.Group(k, "rows", 0, func() []kit.ListItemSpec {
				names := steps[step.Get()]
				items := make([]kit.ListItemSpec, len(names))
				for i, name := range names {
					items[i] = kit.ListItemSpec{ID: name, Title: name}
				}
				return items
			})
		})
	})
	tt.Advance(time.Second)
	for at, want := range steps {
		step.Set(at)
		tt.Advance(time.Second)
		for _, name := range []string{"alpha", "beta", "gamma", "delta"} {
			if _, found := tt.Find(name); found != slices.Contains(want, name) {
				t.Errorf("step %d: the window shows the row of %q: %v, want %v (it shows %s)", at, name, found, !found, showing(tt))
			}
		}
		var tops []float32
		for _, name := range want {
			box, ok := tt.Find(name)
			if !ok {
				t.Fatalf("step %d: no row shows %q: %s", at, name, showing(tt))
			}
			tops = append(tops, box.Y)
		}
		for i := 1; i < len(tops); i++ {
			if tops[i] <= tops[i-1] {
				t.Errorf("step %d: %q is not under %q (%.1f and %.1f from the top)", at, want[i], want[i-1], tops[i], tops[i-1])
			}
		}
	}
}
