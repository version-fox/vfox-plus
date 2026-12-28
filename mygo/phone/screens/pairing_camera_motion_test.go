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

// The motion of the camera of the pairing (docs/en/dev/design-system.md#phone-app): its preview opens out of the button of the photo,
// goes back into it, and the code that it reads pops out of its frame and flies into the field of the link. The tests step the clock
// 16 ms at a time and read where the preview, its buttons and the disc of the code are in each frame.

import (
	"math"
	"net/url"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
)

// confirmTitle is the title of the dialog that asks to trust the computer, which shows as soon as the dialog opens, before the probe
// of the computer has answered.
var confirmTitle = i18n.TextIn(i18n.English, "phonePairConfirmTitle")

// aimText is what the preview of the camera says while it waits for a code: where it is, is where the preview is.
var aimText = i18n.TextIn(i18n.English, "phonePairAim")

// previewTop is where the top of the preview of the camera is, in dp, as it shows: the stub of the preview that the tests give the
// window is the first thing in it, at its top left corner.
func previewTop(t *testing.T, tt *ui.Tester) (x, y float32) {
	t.Helper()
	box, ok := tt.Find(countedPreview)
	if !ok {
		t.Fatalf("the frame does not show the preview of the camera; it shows %q", tt.Texts())
	}
	return box.X, box.Y
}

// closedTop is where the line under the buttons is, as the page shows it with no preview, which says how much room the preview takes.
func howToPairY(t *testing.T, tt *ui.Tester) float32 {
	return topOf(t, tt, i18n.TextIn(i18n.English, "phonePairHow"))
}

// photoOpened opens the camera of a window that holds the first screen of a phone that is not paired, at the given size, and returns
// where the lines were before it opened: the top of the button of the photo (the top of its label, which is in its middle) and the
// line that is under the buttons.
type photoOpened struct {
	root       *Root
	tt         *ui.Tester
	cameras    *countedCameras
	photoY     float32
	photoX     float32
	closedLine float32
}

func openingPhoto(t *testing.T, width float32, opts ui.TesterOptions) *photoOpened {
	t.Helper()
	root := newRoot(t)
	cameras := countCameras(root)
	tt := newTesterWith(t, root, width, 900, opts)
	settle(tt)
	box, ok := tt.Find("Photo")
	if !ok {
		t.Fatalf("the first screen has no Photo; it shows %q", tt.Texts())
	}
	o := &photoOpened{root: root, tt: tt, cameras: cameras, photoX: box.X + box.W/2, photoY: box.Y + box.H/2, closedLine: howToPairY(t, tt)}
	if err := tt.Click("Photo"); err != nil {
		t.Fatalf("Click(Photo): %v", err)
	}
	return o
}

func TestThePreviewOfTheCameraOpensOutOfTheButtonOfThePhoto(t *testing.T) {
	o := openingPhoto(t, 360, ui.TesterOptions{})
	tt := o.tt
	layers := tt.Stats().Layers
	// The first frame that shows it: it is at the button, narrow, with no room yet, and the line under the buttons has begun to go.
	_, startY := previewTop(t, tt)
	var tops, lines []float32
	for range 60 {
		tt.Frame()
		_, y := previewTop(t, tt)
		tops, lines = append(tops, y), append(lines, howToPairY(t, tt))
	}
	tt.Advance(2 * time.Second)
	_, restY := previewTop(t, tt)
	openLine := howToPairY(t, tt)
	// The tap and the first frame that shows the preview move the clock 32 ms on, which the spring has used: the preview is a few dp
	// down from the top of the button, and no more.
	if top := o.photoY - 20; startY < top-1 || startY > top+30 {
		t.Errorf("the preview starts at %.1f dp, which is not at the top of the button of the photo (%.1f)", startY, top)
	}
	if restY-startY < 60 {
		t.Errorf("the preview moves %.1f dp, from %.1f to %.1f: it does not open out of the button above its place", restY-startY, startY, restY)
	}
	// It sinks into its place, and the line under the buttons goes down with the room that it takes: both on their way every frame, and
	// neither more than a spring goes past its end.
	between := 0
	for i := range tops {
		if tops[i] < startY-0.5 || tops[i] > restY+4 {
			t.Errorf("frame %d: the preview is at %.1f dp, outside %.1f to %.1f", i, tops[i], startY, restY)
		}
		if i > 0 && tops[i] < tops[i-1]-0.5 {
			t.Errorf("frame %d: the preview went back up, from %.1f to %.1f", i, tops[i-1], tops[i])
		}
		if lines[i] < o.closedLine-0.5 || lines[i] > openLine+4 {
			t.Errorf("frame %d: the line under the buttons is at %.1f dp, outside %.1f to %.1f", i, lines[i], o.closedLine, openLine)
		}
		if i > 0 && lines[i] < lines[i-1]-0.5 {
			t.Errorf("frame %d: the line under the buttons went back up, from %.1f to %.1f", i, lines[i-1], lines[i])
		}
		if i > 0 && lines[i]-lines[i-1] > 60 {
			t.Errorf("frame %d: the line under the buttons jumps %.1f dp in one frame", i, lines[i]-lines[i-1])
		}
		if lines[i] > o.closedLine+20 && lines[i] < openLine-20 {
			between++
		}
	}
	if between < 4 {
		t.Errorf("the room of the preview was seen between its two sizes in %d frames only (%.0f)", between, lines)
	}
	if room := openLine - o.closedLine; room < pairPreviewHeight || room > pairPreviewHeight+pairGap+1 {
		t.Errorf("the preview takes %.1f dp of room, want its height %d and the space around it", room, pairPreviewHeight)
	}
	// It makes no layer, and asks for nothing once it is open.
	if got := tt.Stats().Layers - layers; got != 0 {
		t.Errorf("the opening of the preview made %d layers, and it makes none", got)
	}
	if tt.Animating() || tt.FrameRequested() {
		t.Errorf("the preview is open and the window still asks for frames (animating %v, frame requested %v)", tt.Animating(), tt.FrameRequested())
	}
	frames := tt.Stats().Frames
	tt.Advance(3 * time.Second)
	if got := tt.Stats().Frames - frames; got != 0 {
		t.Errorf("%d frames were drawn after the preview was open", got)
	}
}

// Where the three buttons are side by side the preview comes from the width of the button of the photo, as well as from its place: it
// is narrow at the start, around the middle of the button, and widens to the width of the page as it opens.
func TestThePreviewOfTheCameraWidensFromTheWidthOfTheButtonOfThePhoto(t *testing.T) {
	o := openingPhoto(t, 720, ui.TesterOptions{})
	tt := o.tt
	startX, _ := previewTop(t, tt)
	var lefts []float32
	for range 60 {
		tt.Frame()
		x, _ := previewTop(t, tt)
		lefts = append(lefts, x)
	}
	tt.Advance(2 * time.Second)
	restX, _ := previewTop(t, tt)
	// The left edge of the preview starts well inside the page, near the left edge of the button of the photo, and goes out to the
	// margin as it widens.
	if restX != pairMargin {
		t.Errorf("the preview rests at %.1f dp from the left, want the margin %d", restX, pairMargin)
	}
	if startX-restX < 100 {
		t.Errorf("the preview starts %.1f dp from where its left edge rests: it does not widen from the width of the button", startX-restX)
	}
	if startX > o.photoX {
		t.Errorf("the preview starts at %.1f dp, to the right of the middle of the button of the photo (%.1f)", startX, o.photoX)
	}
	// It goes out to the margin, a little past it as the spring does, and comes back: it goes in only after it was out most.
	out := 0
	for i := range lefts {
		if lefts[i] < lefts[out] {
			out = i
		}
	}
	for i := 1; i <= out; i++ {
		if lefts[i] > lefts[i-1]+0.5 {
			t.Errorf("frame %d: the left edge of the preview went in, from %.1f to %.1f, before it was out most", i, lefts[i-1], lefts[i])
		}
	}
	if past := restX - lefts[out]; past < 0 || past > 6 {
		t.Errorf("the left edge of the preview goes %.1f dp past the margin, want from 0 to 6: a spring that goes a little past its end", past)
	}
}

// The preview that is turned off goes back into the button of the photo at once: the room that it took goes with it.
func TestThePreviewOfTheCameraGoesBackIntoTheButtonAsItIsTurnedOff(t *testing.T) {
	o := openingPhoto(t, 360, ui.TesterOptions{})
	tt := o.tt
	tt.Advance(2 * time.Second)
	openLine := howToPairY(t, tt)
	if err := tt.Click(i18n.TextIn(i18n.English, "actionCancel")); err != nil {
		t.Fatalf("Click(Cancel): %v", err)
	}
	var lines []float32
	for range 60 {
		lines = append(lines, howToPairY(t, tt))
		tt.Frame()
	}
	// It waits for nothing: there is no code that pops out of its frame, and the frames that it takes to be seen to go are those of the tap.
	held := 0
	for held < len(lines) && lines[held] > openLine-1 {
		held++
	}
	if held > 2 {
		t.Errorf("the preview waits %d frames before it goes, want at most 2 where no code was read (%.0f)", held, lines[:12])
	}
	for i := held + 1; i < len(lines); i++ {
		if lines[i] > lines[i-1]+0.5 {
			t.Errorf("frame %d: the line under the buttons went down again, from %.1f to %.1f", i, lines[i-1], lines[i])
		}
	}
	if last := lines[len(lines)-1]; math.Abs(float64(last-o.closedLine)) > 0.5 {
		t.Errorf("the line under the buttons ends at %.1f dp, want %.1f where there is no preview", last, o.closedLine)
	}
	if hasText(tt, countedPreview) || hasText(tt, aimText) {
		t.Errorf("the preview is gone from the layout and still shows: %q", tt.Texts())
	}
	if tt.Animating() || tt.FrameRequested() {
		t.Errorf("the preview is gone and the window still asks for frames (animating %v, frame requested %v)", tt.Animating(), tt.FrameRequested())
	}
	frames := tt.Stats().Frames
	tt.Advance(3 * time.Second)
	if got := tt.Stats().Frames - frames; got != 0 {
		t.Errorf("%d frames were drawn after the preview was gone", got)
	}
}

// The preview waits for the code that was read, which pops out of its frame, for the 100 ms of pairOpeningHold, and goes as it flies.
func TestThePreviewOfTheCameraWaitsForTheCodeThatPopsOutOfItsFrame(t *testing.T) {
	fd := newPairDesktop(t)
	root := newRoot(t)
	cameras := countCameras(root)
	tt := newTester(t, root, 360, 900)
	settle(tt)
	clickText(t, tt, "Photo")
	tt.Advance(2 * time.Second)
	openLine := howToPairY(t, tt)
	cameras.scan(t, fd.server.URL+"/auth/connect/"+pairTestToken)
	var lines []float32
	for range 40 {
		lines = append(lines, howToPairY(t, tt))
		tt.Frame()
	}
	held := 0
	for held < len(lines) && lines[held] > openLine-1 {
		held++
	}
	if held < 3 || held > 8 {
		t.Errorf("the preview waits %d frames for the code to pop out of its frame, want from 3 to 8 (%.0f)", held, lines[:14])
	}
	if last := lines[len(lines)-1]; last > openLine-60 {
		t.Errorf("the line under the buttons is at %.1f dp 40 frames after the code was read, from %.1f: the preview does not go", last, openLine)
	}
}

// Where the system asks for less motion the preview is in its place with its first frame, and goes with the frame of the tap.
func TestThePreviewOfTheCameraComesAndGoesAtOnceWhereTheSystemAsksForLessMotion(t *testing.T) {
	o := openingPhoto(t, 360, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt := o.tt
	_, first := previewTop(t, tt)
	line := howToPairY(t, tt)
	tt.Advance(2 * time.Second)
	_, rest := previewTop(t, tt)
	if first != rest || line != howToPairY(t, tt) {
		t.Errorf("the preview moved where nothing may: from %.1f to %.1f dp, the line under the buttons from %.1f to %.1f", first, rest, line, howToPairY(t, tt))
	}
	if err := tt.Click(i18n.TextIn(i18n.English, "actionCancel")); err != nil {
		t.Fatalf("Click(Cancel): %v", err)
	}
	if hasText(tt, countedPreview) || math.Abs(float64(howToPairY(t, tt)-o.closedLine)) > 0.5 {
		t.Errorf("the preview is not gone with the frame of the tap: the page shows %q, the line is at %.1f, want %.1f", tt.Texts(), howToPairY(t, tt), o.closedLine)
	}
}

// scanning opens the camera of a window that holds the first screen of a phone that is not paired, at the given size, and reads the code
// of a pairing link with it: the window is one frame after the camera read it, which is where the code is as it is read.
type scanning struct {
	tt       *ui.Tester
	root     *Root
	reading  *pairReading
	link     string
	from, to ui.Point
}

func scanningCode(t *testing.T, opts ui.TesterOptions) *scanning {
	t.Helper()
	// The window is a phone 360 dp wide.
	const width = 360
	fd := newPairDesktop(t)
	root := newRoot(t)
	cameras := countCameras(root)
	tt := newTesterWith(t, root, width, 800, opts)
	settle(tt)
	clickText(t, tt, "Photo")
	reading := root.camera
	if reading == nil {
		t.Fatalf("the screen has no camera open; it shows %q", tt.Texts())
	}
	frame, field := reading.frame.Bounds(), reading.field.Bounds()
	sc := &scanning{
		tt: tt, root: root, reading: reading, link: fd.server.URL + "/auth/connect/" + pairTestToken,
		from: ui.Point{X: frame.X + frame.W/2, Y: frame.Y + frame.H/2}, to: ui.Point{X: field.X + flightIconX, Y: field.Y + flightIconY},
	}
	cameras.scan(t, sc.link)
	return sc
}

// disc is where the middle of the disc of the code is, in dp, and how wide it shows (it grows and shrinks by a pose): ok is false while
// there is no disc, before the frame after the scan shows it.
func (sc *scanning) disc() (x, y, w float32, ok bool) {
	flight := sc.reading.flying.Peek()
	if flight == nil {
		return 0, 0, 0, false
	}
	box := flight.disc.Bounds()
	if box.W <= 0 {
		return 0, 0, 0, false
	}
	return box.X + box.W/2, box.Y + box.H/2, box.W, true
}

func dist(ax, ay, bx, by float32) float32 { return float32(math.Hypot(float64(ax-bx), float64(ay-by))) }

// The code that the camera reads pops out of its frame, goes along a way that bends to the field of the link, and lands in it, where
// the link is put in the field and the dialog that asks to trust the computer opens: not before.
func TestTheCodeThatWasReadFliesFromItsFrameIntoTheField(t *testing.T) {
	sc := scanningCode(t, ui.TesterOptions{})
	tt := sc.tt
	layers := tt.Stats().Layers
	type sighting struct{ x, y, w float32 }
	var path []sighting
	landed, asked := -1, -1
	for frame := 0; frame < 90 && asked < 0; frame++ {
		if x, y, w, ok := sc.disc(); ok {
			path = append(path, sighting{x, y, w})
		}
		if landed < 0 && sc.root.linkText.Peek() != "" {
			landed = frame
		}
		if hasText(tt, confirmTitle) {
			asked = frame
		}
		if landed < 0 && tt.Stats().Layers != layers {
			t.Errorf("frame %d: the flight made %d layers before it landed, and it makes none", frame, tt.Stats().Layers-layers)
		}
		tt.Frame()
	}
	if len(path) < 10 {
		t.Fatalf("the disc was seen in %d frames only: it does not fly", len(path))
	}
	if landed < 0 || asked < 0 {
		t.Fatalf("the link landed in frame %d and the dialog opened in frame %d: both must happen", landed, asked)
	}
	// It pops out of the frame: its first sightings are at the middle of the frame, and small.
	first := path[0]
	if dist(first.x, first.y, sc.from.X, sc.from.Y) > 6 {
		t.Errorf("the disc starts at (%.1f, %.1f), %.1f dp from the middle of the frame (%.1f, %.1f)", first.x, first.y,
			dist(first.x, first.y, sc.from.X, sc.from.Y), sc.from.X, sc.from.Y)
	}
	if first.w > flightDisc*0.6 {
		t.Errorf("the disc is %.1f dp wide in its first frame: it does not pop from nothing", first.w)
	}
	// The pop goes past its size and comes back (the fast spatial spring overshoots), before the disc has gone far.
	widest, at := float32(0), 0
	for i, s := range path {
		if s.w > widest {
			widest, at = s.w, i
		}
	}
	if widest < flightDisc*1.05 {
		t.Errorf("the disc is at most %.1f dp wide, want more than %d: the pop does not overshoot", widest, flightDisc)
	}
	if gone := dist(path[at].x, path[at].y, sc.from.X, sc.from.Y); gone > 0.35*dist(sc.from.X, sc.from.Y, sc.to.X, sc.to.Y) {
		t.Errorf("the disc has gone %.1f dp when it is widest: the pop is over the field, and not at the frame", gone)
	}
	// It goes to the field, nearer in every frame, along a way that bends: away from the straight line between its ends by most
	// of flightBow in the middle.
	line := dist(sc.from.X, sc.from.Y, sc.to.X, sc.to.Y)
	nearest, bent := float32(math.Inf(1)), float32(0)
	for i, s := range path {
		d := dist(s.x, s.y, sc.to.X, sc.to.Y)
		if i > at && d > nearest+1 {
			t.Errorf("sighting %d: the disc is %.1f dp from the field, farther than %.1f before it: it went back", i, d, nearest)
		}
		nearest = min(nearest, d)
		// Distance from the straight line, which is the line from `from` to `to`.
		cross := float64((sc.to.X-sc.from.X)*(sc.from.Y-s.y)-(sc.from.X-s.x)*(sc.to.Y-sc.from.Y)) / float64(line)
		bent = max(bent, float32(math.Abs(cross)))
	}
	if bent < flightBow/2 {
		t.Errorf("the way of the disc is at most %.1f dp from the straight line, want a bend of about %d", bent, flightBow)
	}
	// It lands in the icon of the field, smaller than it began, and the link is put in the field as it does.
	last := path[len(path)-1]
	// The disc is taken away as it is a twentieth of its way from the icon: it is a speck by then.
	if d := dist(last.x, last.y, sc.to.X, sc.to.Y); d > line*0.06 {
		t.Errorf("the disc ends %.1f dp from the icon of the field (%.1f, %.1f), at (%.1f, %.1f)", d, sc.to.X, sc.to.Y, last.x, last.y)
	}
	if last.w > flightDisc*flightLeft*1.2 {
		t.Errorf("the disc is %.1f dp wide as it lands, want %.1f at most: it shrinks on its way", last.w, flightDisc*flightLeft*1.2)
	}
	if sc.root.linkText.Peek() != sc.link {
		t.Errorf("the field holds %q, want the link that was read", sc.root.linkText.Peek())
	}
	// The whole of it takes the time of a few springs, and the dialog follows the landing at once.
	if ms := landed * 16; ms < 180 || ms > 500 {
		t.Errorf("the code lands %d ms after it was read, want from 180 to 500", ms)
	}
	if asked-landed > 6 {
		t.Errorf("the dialog opens %d frames after the code landed, want it at once", asked-landed)
	}
}

// Nothing of the flight stays: the disc is taken away once it has landed, and the window rests where the dialog does.
func TestTheDiscOfTheCodeIsGoneOnceItLanded(t *testing.T) {
	sc := scanningCode(t, ui.TesterOptions{})
	tt := sc.tt
	tt.Advance(3 * time.Second)
	if sc.reading.flying.Peek() != nil {
		t.Errorf("a flight is still there three seconds after the code was read")
	}
	if _, _, _, ok := sc.disc(); ok {
		t.Errorf("the disc still shows three seconds after the code was read")
	}
	if !hasText(tt, confirmTitle) {
		t.Errorf("the dialog that asks to trust the computer is not open: %q", tt.Texts())
	}
}

// Where the system asks for less motion nothing flies: the link is in the field, and the dialog open, with the frame that read the code.
func TestTheCodeThatWasReadIsInTheFieldAtOnceWhereTheSystemAsksForLessMotion(t *testing.T) {
	sc := scanningCode(t, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	if sc.reading.flying.Peek() != nil {
		t.Errorf("the code flies where the system asks for less motion")
	}
	if sc.root.linkText.Peek() != sc.link {
		t.Errorf("the field holds %q as the code was read, want the link", sc.root.linkText.Peek())
	}
	pairWaitFor(t, sc.tt, "Trust and pair")
}

// A picture of the code, which has no frame to fly from, puts the link in the field at once, as it did.
func TestTheCodeOfAPictureHasNoFrameToFlyFromAndIsInTheFieldAtOnce(t *testing.T) {
	reading := idleReading()
	reading.moves = func() bool { return true }
	if flight := reading.flightOf(func() {}); flight != nil {
		t.Errorf("a reading with no frame and no field has a flight: %+v", flight)
	}
	reading.moves = nil
	if flight := reading.flightOf(func() {}); flight != nil {
		t.Errorf("a reading that does not know whether the window moves has a flight: %+v", flight)
	}
}

// A link that the dialog was asked about while the code flew, as a deep link does, is the last word: the code that was read lands
// without putting its link over the other.
func TestALinkThatCameWhileTheCodeFlewIsTheLastWord(t *testing.T) {
	sc := scanningCode(t, ui.TesterOptions{})
	tt := sc.tt
	for range 3 {
		tt.Frame()
	}
	if sc.reading.flying.Peek() == nil {
		t.Fatalf("the code does not fly three frames after it was read")
	}
	other := sc.link[:len(sc.link)-1] + "x"
	sc.root.OpenURL("vfoxplus://pair?link=" + url.QueryEscape(other))
	tt.Advance(3 * time.Second)
	if got := sc.root.linkText.Peek(); got != other {
		t.Errorf("the field holds %q, want the link of the deep link %q", got, other)
	}
}
