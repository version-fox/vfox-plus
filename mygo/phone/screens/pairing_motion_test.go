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

package screens

// The motion of the pairing screens (docs/en/dev/design-system.md#phone-app): what the form holds comes in one item after another,
// the preview of the camera opens from the button that asked for it, the code that was read flies into the field, a pairing that
// worked draws its check, and a card that a finger holds takes the shape of a held one. Each is a spring of the kit, which moves
// by a pose and draws no layer of a size that a screen would feel, and asks for no frame once it is in its place. The tests step
// the clock 16 ms at a time and read where things are.

import (
	"image/color"
	"math"
	"slices"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// pairForm items, as the first screen shows them, by the text that each of them has: the lead, the field (its label), the ways to get
// a link (the first of them) and the button that connects.
var pairFormTexts = []string{
	i18n.TextIn(i18n.English, "phonePairLead"),
	i18n.TextIn(i18n.English, "phonePairLinkLabel"),
	i18n.TextIn(i18n.English, "phonePairPaste"),
	i18n.TextIn(i18n.English, "phoneConnect"),
}

// topOf is where the text starts down the window, in dp, as it shows: moved by the pose that its item comes in with.
func topOf(t *testing.T, tt *ui.Tester, text string) float32 {
	t.Helper()
	box, ok := tt.Find(text)
	if !ok {
		t.Fatalf("the frame does not show %q; it shows %q", text, tt.Texts())
	}
	return box.Y
}

func TestTheFormOfThePairingComesInOneItemAfterAnother(t *testing.T) {
	root := newRoot(t)
	tt := newTester(t, root, 360, 800)
	layers := tt.Stats().Layers
	start := make([]float32, len(pairFormTexts))
	for i, text := range pairFormTexts {
		start[i] = topOf(t, tt, text)
	}
	// reached[i] is the first frame in which item i is a quarter of its rise on its way.
	reached := make([]int, len(pairFormTexts))
	var path [][]float32
	for frame := 1; frame <= 90; frame++ {
		tt.Advance(16 * time.Millisecond)
		now := make([]float32, len(pairFormTexts))
		for i, text := range pairFormTexts {
			now[i] = topOf(t, tt, text)
		}
		path = append(path, now)
	}
	tt.Advance(2 * time.Second)
	rest := make([]float32, len(pairFormTexts))
	for i, text := range pairFormTexts {
		rest[i] = topOf(t, tt, text)
		if got := start[i] - rest[i]; math.Abs(float64(got-kit.StaggerRise)) > 0.5 {
			t.Errorf("%q starts %.1f dp below its place, want %d", text, got, kit.StaggerRise)
		}
		for frame, now := range path {
			if reached[i] == 0 && start[i]-now[i] > kit.StaggerRise*3/4-0.01 && now[i]-rest[i] < kit.StaggerRise/4 {
				reached[i] = frame + 1
			}
		}
	}
	t.Logf("frames at which each item is a quarter of its rise on its way: %v", reached)
	for i := 1; i < len(reached); i++ {
		if reached[i] < reached[i-1] {
			t.Errorf("%q is on its way in the frame %d, before %q in %d: the items come in out of order", pairFormTexts[i], reached[i], pairFormTexts[i-1], reached[i-1])
		}
	}
	if span := reached[len(reached)-1] - reached[0]; span < 2 {
		t.Errorf("the first and the last item are on their way %d frames apart: they come in together", span)
	}
	// Each item, once past the start, goes toward its place, bar the little that a spring goes past it.
	for i, text := range pairFormTexts {
		for frame, now := range path {
			if off := now[i] - rest[i]; off > kit.StaggerRise+0.5 || off < -1.5 {
				t.Errorf("%q is %.1f dp from its place in frame %d, outside the way of its rise from %d", text, off, frame, kit.StaggerRise)
			}
		}
	}
	if tt.Animating() || tt.FrameRequested() {
		t.Errorf("the form is in its place and the window still asks for frames (animating %v, frame requested %v)", tt.Animating(), tt.FrameRequested())
	}
	frames := tt.Stats().Frames
	tt.Advance(2 * time.Second)
	if got := tt.Stats().Frames - frames; got != 0 {
		t.Errorf("%d frames were drawn once the form was in its place", got)
	}
	// An item fades on a layer of its own while it comes in, and none of them stays.
	if got := tt.Stats().Layers - layers; got > len(pairFormTexts) {
		t.Errorf("the form made %d layers, more than one for each of its %d items", got, len(pairFormTexts))
	}
}

func TestTheFormOfThePairingIsInItsPlaceAtOnceWhereTheSystemAsksForLessMotion(t *testing.T) {
	root := newRoot(t)
	tt := newTesterWith(t, root, 360, 800, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	start := make([]float32, len(pairFormTexts))
	for i, text := range pairFormTexts {
		start[i] = topOf(t, tt, text)
	}
	tt.Frame()
	if tt.Animating() || tt.FrameRequested() {
		t.Errorf("the window asks for frames where nothing moves (animating %v, frame requested %v)", tt.Animating(), tt.FrameRequested())
	}
	tt.Advance(2 * time.Second)
	for i, text := range pairFormTexts {
		if rest := topOf(t, tt, text); math.Abs(float64(start[i]-rest)) > 0.01 {
			t.Errorf("%q is at %.1f in the first frame, and at %.1f at rest: it moved where nothing moves", text, start[i], rest)
		}
	}
}

// pairedTo opens the dialog of the pairing of the phone with the computer fd, which the field names, taps Trust and pair, and returns
// once the screens show the tabs: the dialog is still open then, and the clock has gone on only as far as the frames that it took.
func pairedTo(t *testing.T, root *Root, tt *ui.Tester, fd *pairDesktop) {
	t.Helper()
	root.OpenURL(fd.deepLink())
	pairWaitFor(t, tt, "Trust and pair")
	if err := tt.Click("Trust and pair"); err != nil {
		t.Fatalf("Click(Trust and pair): %v", err)
	}
	// The call runs in the background: the frames that wait for it are drawn only once it has answered, so that the clock does not
	// go on while it is made.
	deadline := time.Now().Add(5 * time.Second)
	for root.Service().Status().Session != app.Paired {
		if time.Now().After(deadline) {
			t.Fatalf("the phone does not pair; the frame shows %q", tt.Texts())
		}
		time.Sleep(2 * time.Millisecond)
	}
	for range 20 {
		tt.Frame()
		if hasText(tt, "Overview") {
			return
		}
	}
	t.Fatalf("the tabs do not show once the phone is paired; the frame shows %q", tt.Texts())
}

// near reports whether a pixel is of a colour, within a few levels of each channel: the content of a dialog that changes fades in,
// and its colours are a little off what they come to.
func near(p color.RGBA, c s.Color) bool {
	diff := func(a, b uint8) bool { return math.Abs(float64(a)-float64(b)) < 8 }
	return diff(p.R, c.R) && diff(p.G, c.G) && diff(p.B, c.B)
}

// checkPixels counts the pixels of the picture of the window that are of the disc of the check and of its mark, in the colours that
// the theme gives them.
func checkPixels(root *Root, tt *ui.Tester) (disc, mark int) {
	th := kit.NewTheme(seedColor, false, false, 1)
	cs := (kit.Ctx{Env: root.env}).Colors()
	discColour, markColour := cs.Primary.In(th), cs.OnPrimary.In(th)
	img := tt.Image()
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			p := img.RGBAAt(x, y)
			switch {
			case near(p, discColour):
				disc++
			case near(p, markColour):
				mark++
			}
		}
	}
	return disc, mark
}

func TestAPairingThatWorkedDrawsItsCheckAndThenClosesTheDialog(t *testing.T) {
	fd := newPairDesktop(t)
	root := newRoot(t)
	tt := newTester(t, root, 360, 800)
	pairedTo(t, root, tt, fd)
	title := i18n.TextIn(i18n.English, "phonePairConfirmTitle")
	// The dialog is open as the tabs show, and draws its check: the disc of it pops in, and the mark is drawn in it, from its start
	// to its end. Only the pixels of the dialog are counted: those of the picture under it have other colours, until it is gone.
	var discs, marks []int
	closed := -1
	for frame := 0; frame < 150; frame++ {
		if !hasText(tt, title) {
			closed = frame
			break
		}
		disc, mark := checkPixels(root, tt)
		discs, marks = append(discs, disc), append(marks, mark)
		tt.Frame()
	}
	if closed < 0 {
		t.Fatalf("the dialog is still open after %d frames; the frame shows %q", len(discs), tt.Texts())
	}
	most, final := 0, discs[len(discs)-1]
	for _, disc := range discs {
		most = max(most, disc)
	}
	if final < 1500 {
		t.Fatalf("the disc of the check is %d pixels as the dialog goes: it was not drawn (%v)", final, discs)
	}
	if float64(most) < float64(final)*1.1 {
		t.Errorf("the disc is at most %d pixels and %d at rest: the spring does not overshoot", most, final)
	}
	first, whole := -1, -1
	for i, mark := range marks {
		if first < 0 && mark > 0 {
			first = i
		}
		if whole < 0 && mark >= marks[len(marks)-1]-3 {
			whole = i
		}
	}
	if first < 0 || marks[len(marks)-1] < 100 {
		t.Fatalf("the check mark is not drawn (%v)", marks)
	}
	if first == 0 || discs[first-1] == 0 {
		t.Errorf("the mark is drawn in the frame %d, with no disc before it: it comes after the disc (%v)", first, discs)
	}
	if marks[first]*10 > marks[len(marks)-1]*6 {
		t.Errorf("the mark has %d pixels in its first frame and %d at the end: it is not drawn from its start", marks[first], marks[len(marks)-1])
	}
	// It is drawn from its start to its end, and grows with the disc as the spring takes the disc past its size and back, which shows as
	// a few pixels more than it has at rest, and no more.
	for i := first; i < len(marks); i++ {
		if marks[i] > marks[len(marks)-1]*115/100 {
			t.Errorf("the mark has %d pixels in frame %d and %d at rest: it is larger than the spring takes the disc to", marks[i], i, marks[len(marks)-1])
		}
	}
	// Once whole the mark rests for a moment, and then the dialog closes.
	if rested := len(marks) - 1 - whole; rested < 8 {
		t.Errorf("the dialog closes %d frames after the mark is whole, which is not a moment (%v)", rested, marks)
	}
	if root.App().Screen() != app.ScreenTabs {
		t.Errorf("the screen is not the tabs after the phone paired")
	}
	tt.Advance(2 * time.Second)
	if tt.Animating() || tt.FrameRequested() {
		t.Errorf("the dialog is gone and the window still asks for frames (animating %v, frame requested %v)", tt.Animating(), tt.FrameRequested())
	}
}

func TestAPairingThatWorkedClosesTheDialogAtOnceWhereTheSystemAsksForLessMotion(t *testing.T) {
	fd := newPairDesktop(t)
	root := newRoot(t)
	tt := newTesterWith(t, root, 360, 800, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	pairedTo(t, root, tt, fd)
	title := i18n.TextIn(i18n.English, "phonePairConfirmTitle")
	for range 3 {
		if disc, mark := checkPixels(root, tt); (disc != 0 || mark != 0) && hasText(tt, title) {
			t.Fatalf("the check is drawn where nothing moves (disc %d, mark %d)", disc, mark)
		}
		tt.Frame()
	}
	if hasText(tt, title) {
		t.Errorf("the dialog is still open three frames after the phone paired, where nothing moves; the frame shows %q", tt.Texts())
	}
}

// The check is drawn in the box that it has, where the window shows it, and makes no layer of its own: the disc and the mark are
// paths of the box. It asks for frames while it is drawn, and for none once it is whole.
func TestTheCheckOfAPairingMakesNoLayerAndLeavesNothingMoving(t *testing.T) {
	root := newRoot(t)
	done := 0
	tt := newPartTester(t, root, func(k kit.Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			pairCheck(k, func() { done++ })
		})
	})
	layers := tt.Stats().Layers
	moved := false
	for range 120 {
		tt.Frame()
		moved = moved || tt.Animating()
		if moved && !tt.Animating() {
			break
		}
	}
	if !moved {
		t.Errorf("the window asked for no frames while the check was drawn")
	}
	if tt.Animating() || tt.FrameRequested() {
		t.Errorf("the check is whole and the window still asks for frames (animating %v, frame requested %v)", tt.Animating(), tt.FrameRequested())
	}
	if got := tt.Stats().Layers - layers; got != 0 {
		t.Errorf("the check made %d layers, and none may be made", got)
	}
	if done != 0 {
		t.Errorf("the check says it is done %d times before it rested for a moment", done)
	}
	tt.Advance(pairCheckHold + 100*time.Millisecond)
	if done != 1 {
		t.Errorf("the check says it is done %d times after it rested, want once", done)
	}
	frames := tt.Stats().Frames
	tt.Advance(3 * time.Second)
	if got := tt.Stats().Frames - frames; got != 0 {
		t.Errorf("%d frames were drawn after the check was whole", got)
	}
	if done != 1 {
		t.Errorf("the check says it is done %d times, want once", done)
	}
}

// lastComputerWindow is the window of a phone that must pair again, which shows the card of the last computer, at 480 by 900 dp.
func lastComputerWindow(t *testing.T, opts ui.TesterOptions) (*Root, *ui.Tester, *pairDesktop) {
	t.Helper()
	fd := newPairDesktop(t)
	root := pairSavedRoot(t, fd.server.URL, fd.certificate, false)
	tt := newTesterWith(t, root, 480, 900, opts)
	settle(tt)
	if !hasText(tt, i18n.TextIn(i18n.English, "phonePairLastComputer")) {
		t.Fatalf("the window shows no card of the last computer: %q", tt.Texts())
	}
	return root, tt, fd
}

// The card of the last computer takes the shape of a held one while a finger is on it, and springs back as the finger lifts: its
// content comes in toward its middle (it is scaled by holdScale around it), on the fast spatial spring, with no layer; and a hold of
// half a second is a long press, which copies the address of the computer.
func TestTheCardOfTheLastComputerTakesTheShapeOfAHeldOneWhileAFingerHoldsIt(t *testing.T) {
	_, tt, fd := lastComputerWindow(t, ui.TesterOptions{})
	title := i18n.TextIn(i18n.English, "phonePairLastComputer")
	rest, _ := tt.Find(title)
	layers := tt.Stats().Layers
	middle := ui.Point{X: rest.X + rest.W/2, Y: rest.Y + rest.H/2}
	tt.FingerDown(middle)
	var widths []float32
	for range 14 {
		tt.Frame()
		box, _ := tt.Find(title)
		widths = append(widths, box.W)
	}
	held, _ := tt.Find(title)
	// The text is that of a card that is scaled by 0.97 around its middle, which is to the right of the text: it shrinks and moves in.
	if want := rest.W * holdScale; math.Abs(float64(held.W-want)) > 0.6 {
		t.Errorf("the title is %.2f dp wide while held, want %.2f (%.2f at rest scaled by %.2f)", held.W, want, rest.W, holdScale)
	}
	if held.X <= rest.X+1 {
		t.Errorf("the title is at %.2f dp from the left while held, at %.2f at rest: it did not come in toward the middle of the card", held.X, rest.X)
	}
	// It goes there by a spring: through the sizes between, and a little past on the way, which the fast spatial spring does.
	between := 0
	for _, w := range widths {
		if w < rest.W-0.15 && w > held.W+0.15 {
			between++
		}
	}
	if between < 2 {
		t.Errorf("the title was seen between its two widths in %d frames only (%.2f)", between, widths)
	}
	if got := tt.Stats().Layers - layers; got != 0 {
		t.Errorf("the hold made %d layers, and it makes none", got)
	}
	// Half a second of the hold is a long press: the address of the computer is copied, and said, and the card springs back to its size
	// as it does, a little past it, while the finger is still down.
	var after []float32
	for range 40 {
		tt.Frame()
		box, _ := tt.Find(title)
		after = append(after, box.W)
	}
	if got := tt.Clipboard(); got != fd.server.URL {
		t.Errorf("the long press copied %q, want the address %q", got, fd.server.URL)
	}
	if !hasText(tt, "Copied.") {
		t.Errorf("the long press did not say that it copied: %q", tt.Texts())
	}
	if widest := slices.Max(after); widest <= rest.W {
		t.Errorf("the card goes back to its size and no further (%.2f at most, %.2f at rest): the fast spatial spring goes a little past", widest, rest.W)
	}
	tt.Advance(2 * time.Second)
	if end, _ := tt.Find(title); math.Abs(float64(end.W-rest.W)) > 0.05 || math.Abs(float64(end.X-rest.X)) > 0.05 {
		t.Errorf("the title is %.2f wide at %.2f after the long press, want %.2f at %.2f", end.W, end.X, rest.W, rest.X)
	}
	tt.FingerUp(middle)
	tt.Advance(3 * time.Second)
	frames := tt.Stats().Frames
	tt.Advance(3 * time.Second)
	if got := tt.Stats().Frames - frames; got != 0 {
		t.Errorf("%d frames were drawn after the finger lifted and the card was in its place", got)
	}
}

// The address of the computer is copied by a button as well as by the long press, which a person who does not know of the press, and one
// who cannot hold a finger down, would not find: the button has a name and a role for assistive technology, is as large as a finger needs,
// and says that it copied, as the long press does.
func TestTheAddressOfTheLastComputerIsCopiedByAButtonToo(t *testing.T) {
	_, tt, fd := lastComputerWindow(t, ui.TesterOptions{})
	info, ok := tt.AccessByRole(ui.RoleButton, "Copy")
	if !ok || info.Disabled {
		t.Fatalf("the card of the last computer has no enabled button named Copy; the frame shows %q", tt.Texts())
	}
	if info.Bounds.W < 48 || info.Bounds.H < 48 {
		t.Errorf("the button is %.0f by %.0f dp, which is less than a finger needs (48)", info.Bounds.W, info.Bounds.H)
	}
	if got := tt.Clipboard(); got != "" {
		t.Fatalf("the clipboard holds %q before anything was copied", got)
	}
	if err := tt.Click("Copy"); err != nil {
		t.Fatalf("Click(Copy): %v", err)
	}
	pairWaitFor(t, tt, "Copied.")
	if got := tt.Clipboard(); got != fd.server.URL {
		t.Errorf("the button copied %q, want the address %q", got, fd.server.URL)
	}
}

// At the narrowest window and the largest text the button stays inside the card and the window, and the address wraps in the room that
// is left, none of it cut off.
func TestTheAddressOfTheLastComputerAndItsButtonFitTheNarrowestWindow(t *testing.T) {
	fd := newPairDesktop(t)
	root := pairSavedRoot(t, fd.server.URL, fd.certificate, false)
	root.env.Reg.CollectText = true
	window := narrowestWindow
	tt := newTesterWith(t, root, float32(window.width), float32(window.height), ui.TesterOptions{
		Preferences: ui.Preferences{TextScale: window.scale, ReduceMotion: true},
	})
	settle(tt)
	if _, ok := tt.AccessByRole(ui.RoleButton, "Copy"); !ok {
		t.Fatalf("the card of the last computer has no button named Copy; the frame shows %q", tt.Texts())
	}
	census := kit.TakeCensus(nodes(root, tt), ui.Rect{W: float32(window.width), H: float32(window.height)}, tt.Image())
	if census.Overflow {
		t.Errorf("something of the card is outside the window: %q", census.Overflowing)
	}
	if len(census.Cut) > 0 {
		t.Errorf("the card cuts text off at large text: %q", census.Cut)
	}
}

// A hold that ends before it is a long press lets the card spring back to its size, a little past it, and copies nothing.
func TestTheCardOfTheLastComputerSpringsBackWhenTheFingerLifts(t *testing.T) {
	_, tt, _ := lastComputerWindow(t, ui.TesterOptions{})
	title := i18n.TextIn(i18n.English, "phonePairLastComputer")
	rest, _ := tt.Find(title)
	middle := ui.Point{X: rest.X + rest.W/2, Y: rest.Y + rest.H/2}
	tt.FingerDown(middle)
	for range 14 {
		tt.Frame()
	}
	tt.FingerUp(middle)
	var back []float32
	for range 30 {
		tt.Frame()
		box, _ := tt.Find(title)
		back = append(back, box.W)
	}
	if widest := slices.Max(back); widest <= rest.W {
		t.Errorf("the card goes back to its size and no further (%.2f at most, %.2f at rest)", widest, rest.W)
	}
	if end, _ := tt.Find(title); end.W != rest.W {
		t.Errorf("the title is %.3f wide at the end, want %.3f", end.W, rest.W)
	}
	if got := tt.Clipboard(); got != "" {
		t.Errorf("a hold that was not a long press copied %q", got)
	}
}

// cardCorner finds the top left corner of the card of the last computer in the picture of the window, from the box of its title, which
// is as wide as the card: the left edge of the box is the left edge of the card, and the top edge is where the surface of the card,
// which the column in from the left edge has, ends. It says whether the pixel that is d dp in from the corner, along the diagonal, is
// the surface: it is where the corner is square or round, as a corner of radius r has it in only when d is more than 0.29 r.
func cardCorner(t *testing.T, root *Root, tt *ui.Tester, title string, d int) bool {
	t.Helper()
	th := kit.NewTheme(seedColor, false, false, 1)
	surface := (kit.Ctx{Env: root.env}).Colors().SurfaceContainerHigh.In(th)
	box, ok := tt.Find(title)
	if !ok {
		t.Fatalf("the frame does not show %q; it shows %q", title, tt.Texts())
	}
	img := tt.Image()
	same := func(x, y int) bool { return near(img.RGBAAt(x, y), surface) }
	x, top := int(math.Round(float64(box.X))), int(box.Y)
	for top > 0 && same(x+100, top-1) {
		top--
	}
	return same(x+d, top+d)
}

// The corners of the card go from their radius to the largest one while a finger holds it: a corner that is round at rest by 16 dp
// has the pixel 6 dp in along its diagonal, and one that is round by 28 has not; they come back as the finger lifts.
func TestTheCornersOfTheCardOfTheLastComputerRoundOffWhileAFingerHoldsIt(t *testing.T) {
	root, tt, _ := lastComputerWindow(t, ui.TesterOptions{})
	title := i18n.TextIn(i18n.English, "phonePairLastComputer")
	rest, _ := tt.Find(title)
	middle := ui.Point{X: rest.X + rest.W/2, Y: rest.Y + rest.H/2}
	if filled := cardCorner(t, root, tt, title, 6); !filled {
		t.Fatalf("the corner of the card at rest has no surface 6 dp in along its diagonal: it is rounder than 16 dp, or the card was not found")
	}
	tt.FingerDown(middle)
	for range 14 {
		tt.Frame()
	}
	if filled := cardCorner(t, root, tt, title, 6); filled {
		t.Errorf("the corner of the card while held has surface 6 dp in along its diagonal: it is not rounded to 28 dp")
	}
	tt.FingerUp(middle)
	tt.Advance(2 * time.Second)
	if filled := cardCorner(t, root, tt, title, 6); !filled {
		t.Errorf("the corner of the card has not gone back to its radius after the finger lifted")
	}
}

// Where the system asks for less motion the card keeps its shape while it is held, and the long press does what it did.
func TestTheCardOfTheLastComputerKeepsItsShapeWhereTheSystemAsksForLessMotion(t *testing.T) {
	_, tt, fd := lastComputerWindow(t, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	title := i18n.TextIn(i18n.English, "phonePairLastComputer")
	rest, _ := tt.Find(title)
	middle := ui.Point{X: rest.X + rest.W/2, Y: rest.Y + rest.H/2}
	tt.FingerDown(middle)
	for range 6 {
		tt.Frame()
	}
	if held, _ := tt.Find(title); held != rest {
		t.Errorf("the title moved to %+v from %+v while held, where nothing may move", held, rest)
	}
	tt.Advance(600 * time.Millisecond)
	tt.FingerUp(middle)
	if got := tt.Clipboard(); got != fd.server.URL {
		t.Errorf("the long press copied %q, want the address %q", got, fd.server.URL)
	}
}
