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
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// sectioned is a window with a line above and a line below a section of two lines, which is there while open says so, shown
// where the section asks for the room that it takes to collapse in and out (CollapseRoom), or does not.
type sectioned struct {
	env    *Env
	tester *ui.Tester
	open   *ui.Signal[bool]
}

// newSectioned makes the window, with the section open where open is true when it is made, in a theme that moves what it moves, or,
// where reduced says so, that moves nothing.
func newSectioned(t *testing.T, open, room, reduced bool) *sectioned {
	t.Helper()
	loadTestIcons(t)
	env := NewEnv(NewTheme(testSeed, false, reduced, 1))
	env.Reg.CollectText = true
	c := &sectioned{env: env, open: ui.NewSignal(open)}
	c.tester = newTester(t, env, func(k Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			Label(k, "head", Type(BodyLarge), k.Colors().OnSurface)
			ui.Show(c.open.Get, func() {
				section := ui.Column()
				if room {
					section.Style(CollapseRoom(k))
				}
				section.Children(func() {
					Label(k, "body one", Type(BodyLarge), k.Colors().OnSurface)
					Label(k, "body two", Type(BodyLarge), k.Colors().OnSurface)
				})
			})
			Label(k, "foot", Type(BodyLarge), k.Colors().OnSurface)
		})
	}, 400, 600, motionOptions(false))
	c.tester.Frame()
	c.tester.Advance(time.Second)
	return c
}

// top is where a line is, in dp from the top of the window, or -1 where the window has none.
func (c *sectioned) top(text string) float32 {
	for _, n := range c.env.Reg.Snapshot(c.tester.Frame) {
		if n.Role == RoleText && n.Text == text {
			return n.Rect.Y
		}
	}
	return -1
}

// steps are where a line is in each of the frames that the spring takes to come to rest, and where it ends.
func (c *sectioned) steps(text string) (path []float32, end float32) {
	for range 40 {
		c.tester.Advance(16 * time.Millisecond)
		path = append(path, c.top(text))
	}
	c.tester.Advance(2 * time.Second)
	return path, c.top(text)
}

// A section that comes grows in on a spring, and the line after it follows it a step at a time to its place; and it collapses out the
// same way as it goes. Neither makes a layer (docs/en/dev/memory.md#motion-and-memory), and once it is at rest the window asks for no
// more frames.
func TestAPartThatComesAndGoesGrowsAndCollapsesOnASpringAndMakesNoLayer(t *testing.T) {
	c := newSectioned(t, false, true, false)
	closed := c.top("foot")
	layers := c.tester.Stats().Layers
	c.open.Set(true)
	path, open := c.steps("foot")
	if open <= closed+10 {
		t.Fatalf("the line after the section is at %.1f, from %.1f: it did not follow it", open, closed)
	}
	between := 0
	for i, y := range path {
		if y < closed-0.5 || y > open+0.5 {
			t.Errorf("frame %d: the line is at %.1f, outside its way from %.1f to %.1f", i, y, closed, open)
		}
		if y > closed+0.5 && y < open-0.5 {
			between++
		}
		if i > 0 && y < path[i-1]-0.5 {
			t.Errorf("frame %d: the line went back, from %.1f to %.1f", i, path[i-1], y)
		}
	}
	if between < 2 {
		t.Errorf("the line was seen between its places in %d frames only: %.1f", between, path)
	}
	if got := c.top("body one"); got < closed-0.5 || got > closed+0.5 {
		t.Errorf("the section starts at %.1f once open, where the line after it was at %.1f", got, closed)
	}
	if got := c.tester.Stats().Layers - layers; got != 0 {
		t.Errorf("the section made %d layers as it came, and none may be made", got)
	}

	// It collapses out as it goes, and is gone once it came to rest.
	c.open.Set(false)
	path, end := c.steps("foot")
	if end < closed-0.5 || end > closed+0.5 {
		t.Errorf("the line after the section is at %.1f once it went, from %.1f", end, closed)
	}
	between = 0
	for i, y := range path {
		if y > open+0.5 || y < closed-0.5 {
			t.Errorf("frame %d: the line is at %.1f, outside its way from %.1f to %.1f", i, y, open, closed)
		}
		if y > closed+0.5 && y < open-0.5 {
			between++
		}
		if i > 0 && y > path[i-1]+0.5 {
			t.Errorf("frame %d: the line went back, from %.1f to %.1f", i, path[i-1], y)
		}
	}
	if between < 2 {
		t.Errorf("the line was seen between its places in %d frames only as the section went: %.1f", between, path)
	}
	if c.top("body one") >= 0 {
		t.Error("the section is still there once it came to rest")
	}
	if got := c.tester.Stats().Layers - layers; got != 0 {
		t.Errorf("the section made %d layers as it came and went, and none may be made", got)
	}
	if c.tester.Animating() || c.tester.FrameRequested() {
		t.Errorf("the section is gone and the window still asks for frames (animating %v, frame requested %v)", c.tester.Animating(), c.tester.FrameRequested())
	}
	frames := c.tester.Stats().Frames
	c.tester.Advance(time.Second)
	if got := c.tester.Stats().Frames - frames; got != 0 {
		t.Errorf("%d frames were drawn after the section was gone", got)
	}
}

// What the window is made with does not move: the page that has it arrives as a whole.
func TestAPartThatTheWindowIsMadeWithIsInPlace(t *testing.T) {
	c := newSectioned(t, true, true, false)
	first, layers := c.top("foot"), c.tester.Stats().Layers
	c.tester.Frame()
	if c.tester.Animating() || c.tester.FrameRequested() {
		t.Error("a section that the window was made with moves")
	}
	if got := c.top("foot"); got != first || first < 50 {
		t.Errorf("the line after the section is at %.1f, from %.1f", got, first)
	}
	if got := c.tester.Stats().Layers - layers; got != 0 {
		t.Errorf("%d layers were made", got)
	}
}

// Where the theme moves nothing, or the part did not ask for the room to collapse, it comes and goes at once.
func TestAPartComesAndGoesAtOnceWhereNothingMovesOrNothingIsAskedFor(t *testing.T) {
	for name, make := range map[string]func() *sectioned{
		"a theme that moves nothing": func() *sectioned { return newSectioned(t, false, true, true) },
		"a part that did not ask":    func() *sectioned { return newSectioned(t, false, false, false) },
	} {
		c := make()
		closed := c.top("foot")
		c.open.Set(true)
		c.tester.Advance(16 * time.Millisecond)
		first := c.top("foot")
		_, open := c.steps("foot")
		if first <= closed+10 || first < open-0.5 || first > open+0.5 {
			t.Errorf("%s: the line after the section is at %.1f after one frame, from %.1f, where it ends at %.1f", name, first, closed, open)
		}
		c.open.Set(false)
		c.tester.Advance(16 * time.Millisecond)
		if got := c.top("body one"); got >= 0 {
			t.Errorf("%s: the section is still there after one frame of its going", name)
		}
		if got := c.top("foot"); got < closed-0.5 || got > closed+0.5 {
			t.Errorf("%s: the line after the section is at %.1f after one frame of its going, want %.1f", name, got, closed)
		}
	}
}
