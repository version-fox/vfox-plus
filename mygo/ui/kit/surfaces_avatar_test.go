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

// avatared is a window with one avatar of 80 dp, in the colours of its name, whose frames the tests count.
type avatared struct {
	*tested
	at ui.Rect
}

// newAvatared makes the window of 300 by 200 dp, and draws its first frame: the avatar is at the start of its entrance.
func newAvatared(t *testing.T, reduced bool) *avatared {
	t.Helper()
	env := testEnv(t, false)
	env.SetTheme(NewTheme(testSeed, false, reduced, 1))
	tester := newTester(t, env, func(k Ctx) {
		ui.Column().Style(s.Padding(60), s.Align(s.Start)).Children(func() {
			Avatar(k, AvatarSpec{Name: "java", Size: 80})
		})
	}, 300, 200, motionOptions(reduced))
	h := &tested{t: t, env: env, tester: tester}
	return &avatared{tested: h, at: ui.Rect{X: 60, Y: 60, W: 80, H: 80}}
}

// area is how many pixels around the avatar are of the colour of its shape: its size, as it is drawn.
func (h *avatared) area() int {
	background, _ := AvatarColors("java")
	want := h.env.theme.Peek().Colors.role(background.role)
	img := h.tester.Image()
	n := 0
	for y := int(h.at.Y) - 8; y < int(h.at.Y+h.at.H)+8; y++ {
		for x := int(h.at.X) - 8; x < int(h.at.X+h.at.W)+8; x++ {
			if colourGap(pixelAt(img, x, y), want) <= 24 {
				n++
			}
		}
	}
	return n
}

// frames is how many frames the window draws in the time, and whether it asks for one after it.
func (h *avatared) frames(d time.Duration) (drawn int, asks bool) {
	before := h.tester.Stats().Frames
	h.tester.Advance(d)
	return h.tester.Stats().Frames - before, h.tester.FrameRequested()
}

// An avatar breathes as it comes: its shape swells by a few per cent while the entrance lasts, at the most BreathScale of its size
// on each side, and settles, once the tail is over, as the shape that was drawn, with nothing asking for a frame.
func TestAnAvatarBreathesAsItComesAndRestsAsTheShapeThatWasDrawn(t *testing.T) {
	h := newAvatared(t, false)
	h.tester.Frame()
	var areas []int
	for range 40 {
		h.tester.Advance(16 * time.Millisecond)
		areas = append(areas, h.area())
	}
	h.tester.Advance(AvatarEntrance + DesktopTail + 2*time.Second)
	rest := h.area()
	if rest < 3000 {
		t.Fatalf("the shape of the avatar is %d pixels", rest)
	}
	most, least := 0, rest
	for _, a := range areas {
		most, least = max(most, a), min(least, a)
	}
	swell := float64(most) / float64(rest)
	// The size is that of a side: the area grows by the square of what a side does, 1.06 squared at the most.
	if swell < 1.01 || swell > 1.14 {
		t.Errorf("the avatar swells to %.3f of its area at the most, where a side grows by %.2f at the most (%v, at rest %d)", swell, BreathScale, areas, rest)
	}
	if float64(least)/float64(rest) < 0.995 {
		t.Errorf("the avatar shrinks to %d pixels of the %d that it has at rest: it never gets smaller", least, rest)
	}
	if n, asks := h.frames(2 * time.Second); n != 0 || asks {
		t.Errorf("%d frames were drawn two seconds after the tail was over (requested %v)", n, asks)
	}
	// The pointer moving over it wakes it, and it rests again after the tail.
	h.tester.MoveTo(ui.Point{X: 100, Y: 100})
	h.tester.Advance(100 * time.Millisecond)
	if n, _ := h.frames(200 * time.Millisecond); n < 4 {
		t.Errorf("the avatar does not wake as the pointer comes over it: %d frames in 200 ms", n)
	}
	h.tester.Advance(DesktopTail + AwakeGrace + 2*time.Second)
	if n, asks := h.frames(time.Second); n != 0 || asks {
		t.Errorf("%d frames were drawn after the tail of the pointer on the avatar (requested %v)", n, asks)
	}
}

// A window that loses the focus stops what is awake in it at once: nothing asks for a frame, and it goes on from where it was when
// the window is back, to rest after its tail.
func TestAnAvatarStopsAtOnceInAWindowThatLosesTheFocus(t *testing.T) {
	h := newAvatared(t, false)
	h.tester.Frame()
	h.tester.Advance(150 * time.Millisecond)
	if n, _ := h.frames(200 * time.Millisecond); n < 4 {
		t.Fatalf("the avatar is not awake as it comes: %d frames in 200 ms", n)
	}
	h.tester.SetWindowActive(false)
	h.tester.Advance(16 * time.Millisecond)
	if n, asks := h.frames(time.Second); n > 1 || asks {
		t.Errorf("%d frames were drawn in the second after the window lost the focus (requested %v)", n, asks)
	}
	h.tester.SetWindowActive(true)
	h.tester.Advance(AvatarEntrance + DesktopTail + 2*time.Second)
	rest := h.area()
	if got := h.area(); got != rest {
		t.Errorf("the avatar is %d pixels, then %d", rest, got)
	}
	if n, asks := h.frames(time.Second); n != 0 || asks {
		t.Errorf("%d frames were drawn once the window had the focus again and the tail was over (requested %v)", n, asks)
	}
}

// Where the desktop asks for less motion the avatar does not breathe and asks for no frame.
func TestAnAvatarDoesNotBreatheWhereNothingMoves(t *testing.T) {
	h := newAvatared(t, true)
	h.tester.Frame()
	// The shape turns where the pointer is over it, at once, which is not the breath: the size is held from there.
	h.tester.MoveTo(ui.Point{X: 100, Y: 100})
	h.tester.Advance(100 * time.Millisecond)
	first := h.area()
	for range 20 {
		h.tester.Advance(16 * time.Millisecond)
		if got := h.area(); got != first {
			t.Fatalf("the avatar is %d pixels where it was %d, where nothing moves", got, first)
		}
	}
	if n, asks := h.frames(time.Second); n != 0 || asks {
		t.Errorf("%d frames were drawn where nothing moves (requested %v)", n, asks)
	}
}
