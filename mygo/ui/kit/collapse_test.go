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

package kit

import (
	"strconv"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// collapsing is a window with a segmented list of three rows, "row 1" to "row 3", whose rows are the IDs that the signal holds.
type collapsing struct {
	env    *Env
	tester *ui.Tester
	ids    *ui.Signal[[]int]
}

// newCollapsing makes the window: its list collapses its rows as they go where collapse says so, in a theme that moves what it
// moves, or, where reduced says so, that moves nothing.
func newCollapsing(t *testing.T, collapse, reduced bool) *collapsing {
	t.Helper()
	loadTestIcons(t)
	env := NewEnv(NewTheme(testSeed, false, reduced, 1))
	env.Reg.CollectText = true
	c := &collapsing{env: env, ids: ui.NewSignalFunc([]int{1, 2, 3}, func(a, b []int) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i] != b[i] {
				return false
			}
		}
		return true
	})}
	var options []ListOption
	if collapse {
		options = append(options, CollapseRows())
	}
	c.tester = newTester(t, env, func(k Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ListGroup(k, func() []ListItemSpec {
				var items []ListItemSpec
				for _, id := range c.ids.Get() {
					items = append(items, ListItemSpec{ID: id, Title: "row " + strconv.Itoa(id)})
				}
				return items
			}, options...)
		})
	}, 400, 600, motionOptions(false))
	c.tester.Frame()
	c.tester.Advance(time.Second)
	return c
}

// top is where the title of a row is, in dp from the top of the window, or -1 where the window has none.
func (c *collapsing) top(title string) float32 {
	for _, n := range c.env.Reg.Snapshot(c.tester.Frame) {
		if n.Role == RoleText && n.Text == title {
			return n.Rect.Y
		}
	}
	return -1
}

// steps are where the title of a row is in each of the frames that the spring takes to come to rest, and where it ends.
func (c *collapsing) steps(title string) (path []float32, end float32) {
	for range 40 {
		c.tester.Advance(16 * time.Millisecond)
		path = append(path, c.top(title))
	}
	c.tester.Advance(2 * time.Second)
	return path, c.top(title)
}

// A row that is taken out of a list collapses on a spring, and the rows after it follow, where the list asks for it
// (CollapseRows): the row after it is not at its place at once but comes there in steps, each less than the one before it near the
// end, without going past it. It makes no layer, which the layers of the transitions of the theme do, and that cost the memory
// that the desktop does without them for (docs/en/dev/memory.md#motion-and-memory).
func TestARowThatGoesCollapsesOnASpringAndMakesNoLayer(t *testing.T) {
	c := newCollapsing(t, true, false)
	start := c.top("row 3")
	layers := c.tester.Stats().Layers
	c.ids.Set([]int{1, 3})
	path, end := c.steps("row 3")
	if end >= start || end < 0 {
		t.Fatalf("the row after the one that went is at %.1f, from %.1f: it did not follow", end, start)
	}
	moving := 0
	for i, y := range path {
		if y > start+0.5 || y < end-0.5 {
			t.Errorf("frame %d: the row is at %.1f, outside its way from %.1f to %.1f", i, y, start, end)
		}
		if y > end+0.5 && y < start-0.5 {
			moving++
		}
		if i > 0 && y > path[i-1]+0.5 {
			t.Errorf("frame %d: the row went back, from %.1f to %.1f", i, path[i-1], y)
		}
	}
	if moving < 2 {
		t.Errorf("the row after the one that went was seen between its places in %d frames: %.1f", moving, path)
	}
	if got := c.tester.Stats().Layers - layers; got != 0 {
		t.Errorf("the collapse made %d layers, and none may be made", got)
	}
	if c.top("row 2") >= 0 {
		t.Error("the row that went is still there once it came to rest")
	}
	// And it grows in as it comes back, the same way.
	c.ids.Set([]int{1, 2, 3})
	path, back := c.steps("row 3")
	if back < start-0.5 || back > start+0.5 {
		t.Errorf("the row is at %.1f once the other came back, from %.1f", back, start)
	}
	if path[0] >= start-0.5 || path[0] <= end+0.5 {
		t.Errorf("the row after the one that came is not on its way in the first frame: %.1f", path)
	}
	if got := c.tester.Stats().Layers - layers; got != 0 {
		t.Errorf("growing in made %d layers", got)
	}
}

// Where the theme moves nothing the row is gone at once, and a list that did not ask for it does not collapse its rows.
func TestARowGoesAtOnceWhereNothingMovesOrNothingIsAskedFor(t *testing.T) {
	for name, c := range map[string]*collapsing{
		"a theme that moves nothing": newCollapsing(t, true, true),
		"a list that did not ask":    newCollapsing(t, false, false),
	} {
		c.ids.Set([]int{1, 3})
		c.tester.Advance(16 * time.Millisecond)
		first := c.top("row 3")
		_, end := c.steps("row 3")
		if first < 0 || first > end+0.5 || first < end-0.5 {
			t.Errorf("%s: the row after the one that went is at %.1f after one frame, where it ends at %.1f", name, first, end)
		}
	}
}
