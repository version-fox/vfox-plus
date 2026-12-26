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

// folded is a window with a line above and a line below a Collapsible of two lines, which is open where open says so.
type folded struct {
	env    *Env
	tester *ui.Tester
	open   *ui.Signal[bool]
}

// newFolded makes the window, with the section open where open is true when it is made, in a theme that moves what it moves, or,
// where reduced says so, that moves nothing.
func newFolded(t *testing.T, open, reduced bool) *folded {
	t.Helper()
	loadTestIcons(t)
	env := NewEnv(NewTheme(testSeed, false, reduced, 1))
	env.Reg.CollectText = true
	c := &folded{env: env, open: ui.NewSignal(open)}
	c.tester = newTester(t, env, func(k Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			Label(k, "head", Type(BodyLarge), k.Colors().OnSurface)
			Collapsible(k, "details", c.open.Get, func() {
				Label(k, "body one", Type(BodyLarge), k.Colors().OnSurface)
				Label(k, "body two", Type(BodyLarge), k.Colors().OnSurface)
			})
			Label(k, "foot", Type(BodyLarge), k.Colors().OnSurface)
		})
	}, 400, 600, motionOptions(false))
	c.tester.Frame()
	c.tester.Advance(time.Second)
	return c
}

// top is where a line is, in dp from the top of the window, or -1 where the window has none.
func (c *folded) top(text string) float32 {
	for _, n := range c.env.Reg.Snapshot(c.tester.Frame) {
		if n.Role == RoleText && n.Text == text {
			return n.Rect.Y
		}
	}
	return -1
}

// steps are where a line is in each of the frames that the spring takes to come to rest, and where it ends.
func (c *folded) steps(text string) (path []float32, end float32) {
	for range 40 {
		c.tester.Advance(16 * time.Millisecond)
		path = append(path, c.top(text))
	}
	c.tester.Advance(2 * time.Second)
	return path, c.top(text)
}

// A Collapsible opens and closes on the default spatial spring: the line after it follows the room that it takes a step at a time,
// between its two places, and never back. It makes no layer (docs/en/dev/memory.md#motion-and-memory), and once it is at rest the
// window asks for no more frames.
func TestACollapsibleOpensAndClosesOnASpringAndMakesNoLayer(t *testing.T) {
	c := newFolded(t, false, false)
	shut := c.top("foot")
	layers := c.tester.Stats().Layers
	c.open.Set(true)
	path, open := c.steps("foot")
	if open <= shut+10 {
		t.Fatalf("the line after the section is at %.1f, from %.1f: it did not follow it", open, shut)
	}
	between := 0
	for i, y := range path {
		if y < shut-0.5 || y > open+0.5 {
			t.Errorf("frame %d: the line is at %.1f, outside its way from %.1f to %.1f", i, y, shut, open)
		}
		if y > shut+0.5 && y < open-0.5 {
			between++
		}
		if i > 0 && y < path[i-1]-0.5 {
			t.Errorf("frame %d: the line went back, from %.1f to %.1f", i, path[i-1], y)
		}
	}
	if between < 3 {
		t.Errorf("the line was seen between its places in %d frames only: %.1f", between, path)
	}
	if got := c.top("body one"); got < shut-0.5 || got > shut+0.5 {
		t.Errorf("the section starts at %.1f once open, where the line after it was at %.1f", got, shut)
	}
	if got := c.tester.Stats().Layers - layers; got != 0 {
		t.Errorf("the section made %d layers as it opened, and none may be made", got)
	}

	c.open.Set(false)
	path, end := c.steps("foot")
	if end < shut-0.5 || end > shut+0.5 {
		t.Errorf("the line after the section is at %.1f once it shut, from %.1f", end, shut)
	}
	between = 0
	for i, y := range path {
		if y > open+0.5 || y < shut-0.5 {
			t.Errorf("frame %d: the line is at %.1f, outside its way from %.1f to %.1f", i, y, open, shut)
		}
		if y > shut+0.5 && y < open-0.5 {
			between++
		}
		if i > 0 && y > path[i-1]+0.5 {
			t.Errorf("frame %d: the line went back, from %.1f to %.1f", i, path[i-1], y)
		}
	}
	if between < 3 {
		t.Errorf("the line was seen between its places in %d frames only as the section shut: %.1f", between, path)
	}
	if c.top("body one") >= 0 {
		t.Error("the section is still there once it came to rest")
	}
	if got := c.tester.Stats().Layers - layers; got != 0 {
		t.Errorf("the section made %d layers as it opened and shut, and none may be made", got)
	}
	if c.tester.Animating() || c.tester.FrameRequested() {
		t.Errorf("the section is shut and the window still asks for frames (animating %v, frame requested %v)", c.tester.Animating(), c.tester.FrameRequested())
	}
	frames := c.tester.Stats().Frames
	c.tester.Advance(time.Second)
	if got := c.tester.Stats().Frames - frames; got != 0 {
		t.Errorf("%d frames were drawn after the section shut", got)
	}
}

// A section that is open as the window is made is in its place from the first frame, and asks for no frame.
func TestACollapsibleThatIsOpenAsTheWindowIsMadeIsInPlace(t *testing.T) {
	c := newFolded(t, true, false)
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

// Where the theme moves nothing, or the desktop asks for less motion, a section is open or shut within the frame that says so.
func TestACollapsibleOpensAndClosesAtOnceWhereNothingMoves(t *testing.T) {
	c := newFolded(t, false, true)
	shut := c.top("foot")
	c.open.Set(true)
	c.tester.Advance(16 * time.Millisecond)
	first := c.top("foot")
	_, open := c.steps("foot")
	if first <= shut+10 || first < open-0.5 || first > open+0.5 {
		t.Errorf("the line after the section is at %.1f after one frame, from %.1f, where it ends at %.1f", first, shut, open)
	}
	c.open.Set(false)
	c.tester.Advance(16 * time.Millisecond)
	if c.top("body one") >= 0 {
		t.Error("the section is still there after one frame of its shutting")
	}
	if got := c.top("foot"); got < shut-0.5 || got > shut+0.5 {
		t.Errorf("the line after the section is at %.1f after one frame of its shutting, want %.1f", got, shut)
	}
}
