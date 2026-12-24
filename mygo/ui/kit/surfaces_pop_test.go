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
	"math"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// popping is a window whose button opens a dialog, and whose other button opens a menu with an entry that opens one, as a GPU
// draws it, with the springs of a person's desktop (or of one that moves nothing, where reduced says so).
type popping struct {
	*tested
}

// newPopping makes the window: "Remove" opens a dialog, and "More" a menu whose entry "Delete" opens another.
func newPopping(t *testing.T, reduced bool) *popping {
	t.Helper()
	onGPU(t)
	// The log is of this window only: a pop of an earlier test is not one that this test reads, and is not kept alive by the log.
	poppedLog = nil
	t.Cleanup(func() { poppedLog = nil })
	env := testEnv(t, false)
	env.SetTheme(NewTheme(testSeed, false, reduced, 1))
	tester := newTester(t, env, func(k Ctx) {
		ui.Column().Style(s.Padding(24), s.Gap(24)).Children(func() {
			ui.Row().Style(s.Gap(24)).Children(func() {
				Button(k, ButtonSpec{ID: "remove", Label: "Remove", Kind: TonalButton, OnClick: func() {
					env.ShowDialog("question", func(k Ctx, closeDialog func()) DialogSpec {
						return DialogSpec{Title: "Remove the version?", Actions: []func(){func() {
							Button(k, ButtonSpec{ID: "cancel", Label: "Cancel", Kind: TextButton, OnClick: closeDialog})
						}}}
					})
				}})
				IconButton(k, IconButtonSpec{ID: "more", Icon: "more", Tooltip: "More", Menu: []MenuItem{
					{Label: "Rename"}, {Label: "Delete", OnClick: func() {
						env.ShowDialog("delete", func(k Ctx, closeDialog func()) DialogSpec {
							return DialogSpec{Title: "Delete the version?", Actions: []func(){func() {
								Button(k, ButtonSpec{ID: "keep", Label: "Keep", Kind: TextButton, OnClick: closeDialog})
							}}}
						})
					}}, {Label: "Copy"},
				}})
			})
		})
	}, 800, 600, motionOptions(reduced))
	h := &tested{t: t, env: env, tester: tester}
	tester.Frame()
	tester.Advance(time.Second)
	return &popping{h}
}

// The elements that pop in the windows of the tests, in the order that they were made, for the tests to read how much of its box
// each shows (pop.shows).
var poppedLog []*pop

func init() { popped = func(p *pop) { poppedLog = append(poppedLog, p) } }

// latestPop is the last element of the kind of role that popped (a dialog or a menu), or nil.
func latestPop(role Role) *pop {
	kind := popDialog
	if role == RoleMenu {
		kind = popMenu
	}
	for i := len(poppedLog) - 1; i >= 0; i-- {
		if poppedLog[i].kind == kind {
			return poppedLog[i]
		}
	}
	return nil
}

// windowOf is what shows of the dialog in the window, cut as paint cuts it by its clip, which the tree that assistive technology reads
// tells while the dialog is not going: the part of its box that a window on it leaves in sight. It is empty where none of it shows.
func (h *tested) windowOf() (ui.Rect, bool) {
	for _, r := range []ui.AccessRole{ui.RoleDialog, ui.RoleAlertDialog} {
		if info, ok := h.tester.AccessByRole(r, ""); ok {
			return info.Bounds, true
		}
	}
	return ui.Rect{}, false
}

// seen is how a panel of the role shows: how much of its box the window shows, the box that the layout gave it, where its box is as
// it is moved, and whether it is there.
func (h *popping) seen(role Role) (share float32, laid, posed ui.Rect, ok bool) {
	for _, n := range h.nodes() {
		if n.Role == role && n.Visible() {
			p := latestPop(role)
			if p == nil {
				return 0, ui.Rect{}, ui.Rect{}, false
			}
			return p.shows(), n.El.LayoutBounds(), n.El.Bounds(), true
		}
	}
	return 0, ui.Rect{}, ui.Rect{}, false
}

// centre is the middle of a box.
func centre(r ui.Rect) (float32, float32) { return r.X + r.W/2, r.Y + r.H/2 }

// away is how far apart two points are.
func away(x0, y0, x1, y1 float32) float32 { return float32(math.Hypot(float64(x1-x0), float64(y1-y0))) }

// path samples the panel of the role in each of the frames of the next n milliseconds: how much of its width it shows (at most 1: the
// window that shows it reaches past its box when it shows all of it), and how far the middle of its box, which the window is centred
// on, is from the point.
func (h *popping) path(role Role, n int, x, y float32) (scales, distances []float32) {
	for range n / 16 {
		h.tester.Advance(16 * time.Millisecond)
		share, _, posed, ok := h.seen(role)
		if !ok {
			break
		}
		cx, cy := centre(posed)
		scales = append(scales, share)
		distances = append(distances, away(cx, cy, x, y))
	}
	return scales, distances
}

// A dialog that a click opens grows from the box of the control that was clicked, and goes back into it: it is a window on the dialog,
// centred on it, that goes from the size of the control to the size of the dialog while the dialog goes from the centre of the control to
// its own place, each on the default spatial spring, and once it has gone the window asks for no frame. The words keep their size: nothing
// is scaled (a scale makes the toolkit rasterize each text at every size that it passes through).
func TestADialogGrowsFromTheControlThatOpenedItAndGoesBackIntoIt(t *testing.T) {
	h := newPopping(t, false)
	button := h.rectOf(RoleButton, "Remove")
	bx, by := centre(button)
	if err := h.tester.Click("Remove"); err != nil {
		t.Fatal(err)
	}
	h.tester.Frame()
	scales, distances := h.path(RoleDialog, 800, bx, by)
	if len(scales) < 40 {
		t.Fatalf("the dialog was seen in %d frames only", len(scales))
	}
	share, laid, posed, _ := h.seen(RoleDialog)
	wx, wy := centre(laid)
	travel := away(bx, by, wx, wy)
	if travel < 100 {
		t.Fatalf("the dialog is %.0f dp from the button: the test has nothing to show", travel)
	}
	// It starts at the control: small, and nearer to it than to its own place.
	if scales[0] > 0.5 || distances[0] > travel/2 {
		t.Errorf("the dialog shows %.2f of its width and is %.0f dp from the button, a frame after it came, where its place is %.0f dp from it", scales[0], distances[0], travel)
	}
	// It grows on its way, without going back, and never past its box.
	for i, sc := range scales {
		if i > 0 && sc < scales[i-1]-0.002 {
			t.Errorf("frame %d: the dialog shrank from %.3f to %.3f as it came", i, scales[i-1], sc)
		}
		if sc > 1.0001 {
			t.Errorf("frame %d: the dialog shows %.3f of its width, past its box", i, sc)
		}
	}
	if share != 1 || posed != laid {
		t.Errorf("the dialog rests at %v, showing %.3f of its box, where the layout puts it, %v", posed, share, laid)
	}
	if h.tester.Animating() {
		t.Error("the window still animates once the dialog came to rest")
	}

	// It goes back into the control, and is gone once it has.
	h.tester.Key(0, ui.KeyEscape)
	h.tester.Frame()
	// It is drawn while it fades out, which is a few frames, and shrinks into the control as it does.
	scales, distances = h.path(RoleDialog, 400, bx, by)
	if len(scales) < 3 || scales[len(scales)-1] > 0.5 || distances[len(distances)-1] > travel/2 {
		t.Errorf("the dialog goes back into the button in %v, at %v from it", scales, distances)
	}
	// It goes on a spring that gives a little, so that it is a hair under the size of the control, and back to it, as it arrives.
	for i := 1; i < len(scales); i++ {
		if scales[i] > scales[i-1]+0.01 {
			t.Errorf("frame %d: the dialog grew from %.3f to %.3f as it went", i, scales[i-1], scales[i])
		}
	}
	h.tester.Advance(time.Second)
	if _, _, _, ok := h.seen(RoleDialog); ok {
		t.Error("the dialog is drawn once it has gone")
	}
	// The pointer that clicked the button woke its breath, which has its tail to go; once that is over nothing asks for a frame.
	h.tester.Advance(DesktopTail + AwakeGrace + time.Second)
	frames := h.tester.Stats().Frames
	h.tester.Advance(time.Second)
	if got := h.tester.Stats().Frames - frames; got != 0 || h.tester.FrameRequested() {
		t.Errorf("%d frames were drawn after the dialog went (requested %v)", got, h.tester.FrameRequested())
	}
}

// Nothing that a dialog or a menu holds is scaled as it grows: the toolkit rasterizes text that a scale draws larger or smaller at each
// size that it passes through, and keeps a font for each (a dialog that grew from a button, from 0.3 of its size, would pass through
// fifteen sizes of each of its texts, where it passed through three from 0.8). The panel and its words are at their size in every frame,
// and it is a window on the panel that grows.
func TestADialogAndAMenuScaleNothingAsTheyGrow(t *testing.T) {
	for _, c := range []struct {
		name, open, word string
		role             Role
	}{
		{"dialog", "Remove", "Remove the version?", RoleDialog},
		{"menu", "More", "Rename", RoleMenuItem},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newPopping(t, false)
			if err := h.tester.Click(c.open); err != nil {
				t.Fatal(err)
			}
			scaled, seen, grew := 0, 0, false
			for range 40 {
				var share float32 = 1
				if p := latestPop(map[Role]Role{RoleDialog: RoleDialog, RoleMenuItem: RoleMenu}[c.role]); p != nil {
					share = p.shows()
				}
				for _, n := range h.nodes() {
					if (n.Role == c.role || n.Text == c.word || n.Name == c.word) && n.Visible() {
						seen++
						if got := scaleOf(n.El); math.Abs(got-1) > 0.001 {
							scaled++
							t.Errorf("a frame in which it shows %.2f of its width: %q is shown at %.3f of its size", share, c.word, got)
						}
						break
					}
				}
				grew = grew || share < 0.9
			}
			if seen < 30 || !grew {
				t.Errorf("the %s was seen in %d of 40 frames, and was a window on its box in some: %v", c.name, seen, grew)
			}
			if scaled > 0 {
				t.Errorf("%d frames scaled what the %s holds", scaled, c.name)
			}
		})
	}
}

// What a dialog or a menu shows while it grows is a window on it, and the pixels of its box that lie outside the window show what is
// behind it: the page under the scrim. The pixel at the middle of its right edge is the first that the window leaves out, and the one at
// its middle is in the window for the most of the way. The window closes the same way, the engine closing it as the dialog goes.
func TestTheWindowOfADialogCutsWhatIsOutsideItAsItComesAndAsItGoes(t *testing.T) {
	h := newPopping(t, false)
	remove, more := h.rectOf(RoleButton, "Remove"), h.rectOf(RoleButton, "More")
	// behind is the page as the scrim darkens it, which the corner of the window shows in each frame, and gap is how far from that
	// the pixel at (x, y) is; ok is false where the pixel is not one to read: off the picture, or at a button, which the scrim covers
	// as the dialog does, but which is not the page.
	behind := func() (gap func(x, y float32) (float32, bool)) {
		img := h.tester.Image()
		b := img.Bounds()
		ground := pixelAt(img, b.Max.X-2, b.Max.Y-2)
		return func(x, y float32) (float32, bool) {
			for _, r := range []ui.Rect{remove, more} {
				if x > r.X-12 && x < r.X+r.W+12 && y > r.Y-12 && y < r.Y+r.H+12 {
					return 0, false
				}
			}
			if int(x) < 0 || int(y) < 0 || int(x) >= b.Max.X || int(y) >= b.Max.Y {
				return 0, false
			}
			return colourGap(pixelAt(img, int(x), int(y)), ground), true
		}
	}
	// edge and middle are the pixels to read, from where the box of the dialog is in the frame.
	read := func() (edge, middle float32, ok bool) {
		p := latestPop(RoleDialog)
		box := p.panel.Bounds()
		gap := behind()
		e, okEdge := gap(box.X+box.W-2, box.Y+box.H/2)
		m, okMiddle := gap(box.X+box.W/2, box.Y+box.H/2)
		return e, m, okEdge && okMiddle
	}

	if err := h.tester.Click("Remove"); err != nil {
		t.Fatal(err)
	}
	coming := 0
	for i := 0; i < 6; i++ {
		h.tester.Frame()
		edge, middle, ok := read()
		share := latestPop(RoleDialog).shows()
		if !ok || i < 2 {
			continue
		}
		coming++
		if share < 0.7 && edge > 3 {
			t.Errorf("frame %d: the dialog shows %.2f of its width, and the pixel at the middle of its right edge, outside the window, is %.0f from what is behind it", i+1, share, edge)
		}
		if i >= 3 && middle < 6 {
			t.Errorf("frame %d: the dialog shows nothing at its middle (%.0f from what is behind it)", i+1, middle)
		}
	}
	if coming < 2 {
		t.Fatalf("the test read %d frames of the dialog coming: it has nothing to show", coming)
	}
	h.tester.Advance(time.Second)
	if edge, _, ok := read(); !ok || edge < 15 {
		t.Fatalf("the dialog at rest is %.0f from what is behind it at its right edge (read %v): the test cannot tell it from the page", edge, ok)
	}

	h.tester.Key(0, ui.KeyEscape)
	going := 0
	for i := 0; i < 6; i++ {
		h.tester.Frame()
		edge, middle, ok := read()
		if !ok || i < 2 || i > 3 {
			continue
		}
		going++
		if edge > 3 {
			t.Errorf("frame %d of its going: the pixel at the middle of the right edge of the dialog, outside the window that closes, is %.0f from what is behind it", i+1, edge)
		}
		if middle < 6 {
			t.Errorf("frame %d of its going: the dialog shows nothing at its middle (%.0f from what is behind it)", i+1, middle)
		}
	}
	if going < 2 {
		t.Fatalf("the test read %d frames of the dialog going: it has nothing to show", going)
	}
}

// pivot is where a menu hangs from its anchor: the middle of what the two share along an axis, and the end of the menu that faces the
// anchor where they share nothing.
func TestAMenuHangsFromTheMiddleOfWhatItSharesWithItsAnchor(t *testing.T) {
	menu := ui.Rect{X: 100, Y: 100, W: 200, H: 120}
	for _, c := range []struct {
		name         string
		anchor       ui.Rect
		wantX, wantY float32
	}{
		{"a button at the start, above", ui.Rect{X: 100, Y: 60, W: 40, H: 40}, 0.1, 0},
		{"a button at the end, above", ui.Rect{X: 260, Y: 60, W: 40, H: 40}, 0.9, 0},
		{"a wide anchor, above", ui.Rect{X: 100, Y: 60, W: 200, H: 40}, 0.5, 0},
		{"a button that starts before the menu", ui.Rect{X: 60, Y: 60, W: 80, H: 40}, 0.1, 0},
		{"a menu above its anchor", ui.Rect{X: 100, Y: 220, W: 40, H: 40}, 0.1, 1},
		{"an anchor to its left", ui.Rect{X: 20, Y: 120, W: 40, H: 40}, 0, 1.0 / 3},
		{"an anchor to its right", ui.Rect{X: 340, Y: 120, W: 40, H: 40}, 1, 1.0 / 3},
	} {
		x, y := pivot(c.anchor, menu)
		if math.Abs(float64(x-c.wantX)) > 0.001 || math.Abs(float64(y-c.wantY)) > 0.001 {
			t.Errorf("%s: the menu hangs from (%.3f, %.3f), where (%.3f, %.3f) is the middle of what it shares with its anchor", c.name, x, y, c.wantX, c.wantY)
		}
	}
}

// A menu that grows does so from where its box meets its anchor, which it tells once it is laid out: under the button at its start, near
// the start of the menu.
func TestAMenuGrowsFromWhereItMeetsItsAnchor(t *testing.T) {
	h := newPopping(t, false)
	anchor := h.rectOf(RoleButton, "More")
	if err := h.tester.Click("More"); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		h.tester.Frame()
	}
	p := latestPop(RoleMenu)
	room := p.panel.LayoutBounds()
	wantX, wantY := pivot(anchor, room)
	if math.Abs(float64(p.originX-wantX)) > 1e-3 || math.Abs(float64(p.originY-wantY)) > 1e-3 {
		t.Errorf("the menu grows from (%.3f, %.3f) of its box, where it meets its anchor at (%.3f, %.3f)", p.originX, p.originY, wantX, wantY)
	}
	if p.originX <= 0 || p.originX >= 0.5 || p.originY != 0 {
		t.Errorf("a menu under a button at its start hangs from near its start, at the top: (%.3f, %.3f)", p.originX, p.originY)
	}
}

// A dialog that an entry of a menu opens grows from the anchor of the menu, which stays, and not from the entry, which goes with
// the menu.
func TestADialogThatAMenuEntryOpensGrowsFromTheAnchorOfTheMenu(t *testing.T) {
	h := newPopping(t, false)
	anchor := h.rectOf(RoleButton, "More")
	ax, ay := centre(anchor)
	if err := h.tester.Click("More"); err != nil {
		t.Fatal(err)
	}
	h.tester.Advance(time.Second)
	entry := h.rectOf(RoleMenuItem, "Delete")
	ex, ey := centre(entry)
	if err := h.tester.Click("Delete"); err != nil {
		t.Fatal(err)
	}
	// The first frame in which the dialog is drawn is the one in which it has just set off.
	var first ui.Rect
	for range 8 {
		h.tester.Frame()
		if _, _, posed, ok := h.seen(RoleDialog); ok {
			first = posed
			break
		}
	}
	if first.W == 0 {
		t.Fatal("the dialog is not on screen")
	}
	cx, cy := centre(first)
	if near, other := away(cx, cy, ax, ay), away(cx, cy, ex, ey); near > other {
		t.Errorf("the dialog is %.0f dp from the anchor of the menu and %.0f from its entry as it comes: it grows from the anchor", near, other)
	}
}

// A dialog that nothing opened by a click, as a timer or a task opens one, grows from a window of DialogFrom of its width about its own
// centre, and stays on it.
func TestADialogThatNoClickOpenedGrowsAboutItsCentre(t *testing.T) {
	h := newPopping(t, false)
	h.env.ShowDialog("timer", func(k Ctx, closeDialog func()) DialogSpec {
		return DialogSpec{Title: "Time is up", Actions: []func(){func() {
			Button(k, ButtonSpec{ID: "ok", Label: "OK", Kind: TextButton, OnClick: closeDialog})
		}}}
	})
	h.tester.Frame()
	h.tester.Frame()
	share, laid, posed, ok := h.seen(RoleDialog)
	if !ok {
		t.Fatal("the dialog is not on screen")
	}
	if posed != laid {
		t.Errorf("the dialog is at %v as it comes, where the layout puts it at %v: it grows about its centre", posed, laid)
	}
	if share < DialogFrom || share > 0.97 {
		t.Errorf("the dialog shows %.3f of its width as it comes, from %.1f", share, DialogFrom)
	}
	// The window that the clip makes is where the tree that assistive technology reads says: centred on the dialog, as wide as that.
	if window, ok := h.windowOf(); !ok || away(window.X+window.W/2, window.Y+window.H/2, laid.X+laid.W/2, laid.Y+laid.H/2) > 0.5 ||
		math.Abs(float64(window.W/laid.W-share)) > 0.01 {
		t.Errorf("the dialog shows %v of its box %v, where it shows %.3f of its width (drawn %v)", window, laid, share, ok)
	}
}

// Where the theme moves nothing the dialog is at its place at once, as it was.
func TestADialogOpenedByAClickIsAtItsPlaceAtOnceWhereNothingMoves(t *testing.T) {
	h := newPopping(t, true)
	if err := h.tester.Click("Remove"); err != nil {
		t.Fatal(err)
	}
	h.tester.Frame()
	h.tester.Frame()
	share, laid, posed, ok := h.seen(RoleDialog)
	if !ok || posed != laid || share != 1 {
		t.Errorf("the dialog is at %v showing %.3f of its box, where the layout puts it at %v (drawn %v)", posed, share, laid, ok)
	}
	if h.tester.Animating() {
		t.Error("the window animates where the theme moves nothing")
	}
}
