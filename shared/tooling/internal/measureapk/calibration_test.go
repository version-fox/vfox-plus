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

package measureapk

// The tests of the measure of the window that the preview shows (calibration.go). The screenshots are made here: a screen of 1080 by
// 2400 pixels, as the emulator of CI has, with the preview of the camera at the place that its dump gives, showing the picture that the
// camera is given through the map that a test chooses (the one that the first run measured, and others), with what the app draws over
// it (the line, the buttons, the frame of the viewfinder), the corners of the box that it is in, and the noise of the colours that the
// camera adds.

import (
	"errors"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"
	"testing"
)

// ciPreview is where the preview is on the screen of the emulator of CI: the bounds of its TextureView in the dump of the first run.
var ciPreview = image.Rect(42, 832, 1037, 1567)

const (
	screenWidth  = 1080
	screenHeight = 2400
)

// emulatedScreen is what the screen shows, as the emulator makes it: the preview at rect shows the picture from the pixel origin of it,
// zoomed in by scale, with a map of its own for a picture that is turned.
type emulatedScreen struct {
	rect image.Rectangle
	// origin is the pixel of the picture that is at the top left corner of the preview, and scale how many pixels of the screen a pixel of
	// the picture is.
	origin image.Point
	scale  float64
	// swapped has the axes of the picture on the other axes of the screen (with mirrored too, the picture is turned by a quarter), and
	// mirrored the horizontal one turned over.
	swapped, mirrored bool
	// noise is the levels that the colours of the picture move by, up and down, as the camera moves them; seed is the noise of it.
	noise int
	seed  uint32
	// black is a preview that shows nothing yet, as a texture before its first frame, and patch the part of the preview that shows the
	// picture, the rest being black.
	black bool
	patch image.Rectangle
	// overlays has the app draw over the preview, and gain and cross change the colours (a camera that does not give the colours that it
	// was given): the red is multiplied by gain, and moved by cross of the green.
	overlays    bool
	gain, cross float64
}

// next is a number of the noise, from -noise to noise.
func (e *emulatedScreen) next() int {
	e.seed = e.seed*1664525 + 1013904223
	return int(e.seed>>16)%(2*e.noise+1) - e.noise
}

func clamp(v int) uint8 { return uint8(max(0, min(255, v))) }

// render is the screenshot of the screen, with the picture in the preview.
func (e *emulatedScreen) render(picture image.Image) *image.NRGBA {
	screen := image.NewNRGBA(image.Rect(0, 0, screenWidth, screenHeight))
	draw.Draw(screen, screen.Bounds(), image.NewUniform(color.NRGBA{R: 253, G: 247, B: 255, A: 255}), image.Point{}, draw.Src)
	// The box that the preview is in has the rounded corners, and the colour of a container where the preview does not reach.
	container := color.NRGBA{R: 230, G: 224, B: 233, A: 255}
	draw.Draw(screen, e.rect, image.NewUniform(container), image.Point{}, draw.Src)
	const radius = 73
	for y := e.rect.Min.Y; y < e.rect.Max.Y; y++ {
		for x := e.rect.Min.X; x < e.rect.Max.X; x++ {
			if cx, cy := cornerDistance(e.rect, x, y, radius); cx*cx+cy*cy > radius*radius {
				continue
			}
			c := color.NRGBA{A: 255}
			if !e.black && (e.patch.Empty() || image.Pt(x, y).In(e.patch)) {
				c = e.pictureAt(picture, x, y)
			}
			screen.SetNRGBA(x, y, c)
		}
	}
	if e.overlays {
		fill := func(r image.Rectangle, c color.NRGBA) {
			draw.Draw(screen, r, image.NewUniform(c), image.Point{}, draw.Src)
		}
		// The line, the two buttons (one of them has a blue of 128 by chance), and the frame of the viewfinder with its outline.
		fill(image.Rect(295, 1351, 784, 1403), color.NRGBA{R: 236, G: 230, B: 240, A: 255})
		fill(image.Rect(63, 1440, 796, 1545), color.NRGBA{R: 232, G: 222, B: 214, A: 255})
		fill(image.Rect(817, 1440, 1016, 1545), color.NRGBA{R: 200, G: 100, B: 128, A: 255})
		frame := image.Rect(303, 895, 775, 1367)
		outline := color.NRGBA{R: 141, G: 110, B: 128, A: 255}
		fill(image.Rect(frame.Min.X, frame.Min.Y, frame.Max.X, frame.Min.Y+8), outline)
		fill(image.Rect(frame.Min.X, frame.Max.Y-8, frame.Max.X, frame.Max.Y), outline)
		fill(image.Rect(frame.Min.X, frame.Min.Y, frame.Min.X+8, frame.Max.Y), outline)
		fill(image.Rect(frame.Max.X-8, frame.Min.Y, frame.Max.X, frame.Max.Y), outline)
	}
	return screen
}

// cornerDistance is how far the pixel x, y is, along each axis, from the centre of the circle of the corner of the rectangle that
// it is in the square of the radius of, or zero where it is not in one.
func cornerDistance(r image.Rectangle, x, y, radius int) (dx, dy int) {
	switch {
	case x < r.Min.X+radius:
		dx = r.Min.X + radius - x
	case x >= r.Max.X-radius:
		dx = x - (r.Max.X - radius - 1)
	}
	switch {
	case y < r.Min.Y+radius:
		dy = r.Min.Y + radius - y
	case y >= r.Max.Y-radius:
		dy = y - (r.Max.Y - radius - 1)
	}
	if dx == 0 || dy == 0 {
		return 0, 0
	}
	return dx, dy
}

// pictureAt is the colour that the preview shows at the pixel x, y of the screen, black where the picture does not reach.
func (e *emulatedScreen) pictureAt(picture image.Image, x, y int) color.NRGBA {
	u, v := float64(x-e.rect.Min.X)/e.scale, float64(y-e.rect.Min.Y)/e.scale
	if e.mirrored {
		u = float64(e.rect.Dx()-1-(x-e.rect.Min.X)) / e.scale
	}
	if e.swapped {
		u, v = v, u
	}
	px, py := e.origin.X+int(u), e.origin.Y+int(v)
	if !image.Pt(px, py).In(picture.Bounds()) {
		return color.NRGBA{A: 255}
	}
	r, g, b, _ := picture.At(px, py).RGBA()
	red, green, blue := int(r>>8), int(g>>8), int(b>>8)
	if e.gain != 0 {
		red = int(float64(red)*e.gain + e.cross*float64(green-128))
	}
	if e.noise > 0 {
		red, green, blue = red+e.next(), green+e.next(), blue+e.next()
	}
	return color.NRGBA{R: clamp(red), G: clamp(green), B: clamp(blue), A: 255}
}

// gradient is the picture of the calibration, as a picture.
func gradient(t *testing.T) image.Image {
	t.Helper()
	data, err := calibrationPicture()
	if err != nil {
		t.Fatal(err)
	}
	return decoded(t, data)
}

// near says whether got is within tolerance pixels of want, on each side.
func nearRect(got, want image.Rectangle, tolerance int) bool {
	return absInt(got.Min.X-want.Min.X) <= tolerance && absInt(got.Min.Y-want.Min.Y) <= tolerance &&
		absInt(got.Max.X-want.Max.X) <= tolerance && absInt(got.Max.Y-want.Max.Y) <= tolerance
}

// windowOf is the part of the picture that the screen shows in the preview, as the screen was made.
func (e *emulatedScreen) windowOf() image.Rectangle {
	w, h := float64(e.rect.Dx())/e.scale, float64(e.rect.Dy())/e.scale
	if e.swapped {
		w, h = h, w
	}
	return image.Rect(e.origin.X, e.origin.Y, e.origin.X+int(math.Round(w)), e.origin.Y+int(math.Round(h))).Intersect(image.Rect(0, 0, cameraWidth, cameraHeight))
}

func TestCalibrationPictureIsTheColourOfItsPlace(t *testing.T) {
	img := gradient(t)
	if b := img.Bounds(); b.Dx() != cameraWidth || b.Dy() != cameraHeight {
		t.Fatalf("the picture is %v, want %d by %d", b, cameraWidth, cameraHeight)
	}
	for _, p := range [][2]int{{0, 0}, {4, 3}, {5, 4}, {640, 480}, {1279, 959}, {1000, 100}} {
		r, g, b, a := img.At(p[0], p[1]).RGBA()
		if int(r>>8) != p[0]/gradientRedStep || int(g>>8) != p[1]/gradientGreenStep || b>>8 != gradientBlue || a != 0xffff {
			t.Errorf("the pixel at %v is %d %d %d, want %d %d %d", p, r>>8, g>>8, b>>8, p[0]/gradientRedStep, p[1]/gradientGreenStep, gradientBlue)
		}
	}
}

// TestViewOfFindsTheWindowThatTheFirstRunMeasured is the preview of the emulator of CI, as the first run photographed it: 718 by 530
// pixels of the picture, from its left edge and the row 214, a pixel of it 1.385 pixels of the screen, with the line, the buttons and the
// frame of the viewfinder over it.
func TestViewOfFindsTheWindowThatTheFirstRunMeasured(t *testing.T) {
	e := &emulatedScreen{rect: ciPreview, origin: image.Pt(1, 214), scale: 1.385, overlays: true}
	view, err := viewOf(e.render(gradient(t)), ciPreview)
	if err != nil {
		t.Fatal(err)
	}
	if want := e.windowOf(); !nearRect(view.window, want, 3) {
		t.Errorf("the window is %v, want %v", view.window, want)
	}
	if math.Abs(view.scale-1.385) > 0.01 {
		t.Errorf("a pixel of the picture is %.3f pixels of the screen, want 1.385", view.scale)
	}
	if view.swapped || view.mirror {
		t.Errorf("the view is turned: swapped %v, mirrored %v", view.swapped, view.mirror)
	}
	// The map goes both ways: the corner of the window that is the top left corner of the preview.
	if x, y := view.screenOf(1, 214); math.Abs(x-42) > 4 || math.Abs(y-832) > 4 {
		t.Errorf("the pixel 1, 214 of the picture is at %.1f, %.1f of the screen, want 42, 832", x, y)
	}
	// What the line and the buttons cover, and the corners, are not the picture: a fifth of the preview or less is left out.
	if view.fitted*100 < view.looked*60 {
		t.Errorf("%d of %d pixels fit the gradient: the buttons and the corners are not over 40%% of the preview", view.fitted, view.looked)
	}
	if rect := view.screenRect(view.window); !nearRect(rect, ciPreview, 6) {
		t.Errorf("the window is at %v of the screen, want the preview %v", rect, ciPreview)
	}
	if text := view.String(); !strings.Contains(text, "shows x from") || !strings.Contains(text, "1.385 pixels of the screen") {
		t.Errorf("view.String() = %q", text)
	}
}

func TestViewOfFindsTheWindowWhereverItIsAndHoweverZoomed(t *testing.T) {
	for _, tc := range []struct {
		name   string
		rect   image.Rectangle
		origin image.Point
		scale  float64
	}{
		{"the window of the first run", ciPreview, image.Pt(1, 214), 1.385},
		{"the middle of the picture", ciPreview, image.Pt(281, 211), 1.385},
		{"not zoomed", ciPreview, image.Pt(100, 100), 1.0},
		{"zoomed in twice", ciPreview, image.Pt(400, 300), 2.2},
		{"the whole picture, a little smaller", image.Rect(42, 832, 1037, 1567), image.Pt(0, 0), 0.8},
		{"a preview that is a square", image.Rect(100, 700, 900, 1500), image.Pt(300, 100), 1.6},
		{"the corner of the picture", ciPreview, image.Pt(560, 420), 1.385},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := &emulatedScreen{rect: tc.rect, origin: tc.origin, scale: tc.scale, overlays: true, noise: 3, seed: 7}
			view, err := viewOf(e.render(gradient(t)), tc.rect)
			if err != nil {
				t.Fatal(err)
			}
			if want := e.windowOf(); !nearRect(view.window, want, 4) {
				t.Errorf("the window is %v, want %v", view.window, want)
			}
			if math.Abs(view.scale-tc.scale) > 0.02*tc.scale {
				t.Errorf("a pixel of the picture is %.3f pixels of the screen, want %.3f", view.scale, tc.scale)
			}
		})
	}
}

func TestViewOfFindsAPictureThatIsTurnedByAQuarterOrOver(t *testing.T) {
	for _, tc := range []struct {
		name                       string
		swapped, mirrored          bool
		wantSwapped, wantMirrorSet bool
	}{
		{"the axes exchanged", true, false, true, true},
		{"turned over", false, true, false, true},
		{"turned by a quarter", true, true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := &emulatedScreen{rect: ciPreview, origin: image.Pt(100, 50), scale: 1.2, swapped: tc.swapped, mirrored: tc.mirrored, overlays: true, noise: 2, seed: 3}
			view, err := viewOf(e.render(gradient(t)), ciPreview)
			if err != nil {
				t.Fatal(err)
			}
			// The window is the same part of the picture, turned or not: the axes of the screen show it the other way round, or its
			// pixels from the right.
			if want := e.windowOf(); !nearRect(view.window, want, 4) {
				t.Errorf("the window is %v, want %v", view.window, want)
			}
			if view.swapped != tc.wantSwapped || view.mirror != tc.wantMirrorSet {
				t.Errorf("swapped = %v and mirror = %v, want %v and %v", view.swapped, view.mirror, tc.wantSwapped, tc.wantMirrorSet)
			}
			if math.Abs(view.scale-1.2) > 0.03 {
				t.Errorf("a pixel of the picture is %.3f pixels of the screen, want 1.2", view.scale)
			}
		})
	}
}

func TestViewOfWaitsForAPictureWhereThePreviewIsBlackOrShowsAnotherOne(t *testing.T) {
	// The texture is black before the first frame of the camera.
	black := &emulatedScreen{rect: ciPreview, origin: image.Pt(1, 214), scale: 1.385, black: true}
	if _, err := viewOf(black.render(gradient(t)), ciPreview); !errors.Is(err, errNoGradient) {
		t.Errorf("a preview that is black: err = %v, want the gradient that is not there yet", err)
	}
	// A picture of the code, which is white and black, has no blue of the gradient.
	matrix, err := codeModules(computerCode)
	if err != nil {
		t.Fatal(err)
	}
	data, _, _, err := cameraPictureIn(matrix, measuredWindow, 0.60)
	if err != nil {
		t.Fatal(err)
	}
	other := &emulatedScreen{rect: ciPreview, origin: image.Pt(1, 214), scale: 1.385}
	if _, err := viewOf(other.render(decoded(t, data)), ciPreview); !errors.Is(err, errNoGradient) {
		t.Errorf("a preview of the picture of the code: err = %v, want the gradient that is not there", err)
	}
	// The buttons and the frame that happen to have the blue of the picture (the ones of these screens do) are not a view of it.
	black.overlays, other.overlays = true, true
	for _, e := range []*emulatedScreen{black, other} {
		picture := image.Image(gradient(t))
		if e == other {
			picture = decoded(t, data)
		}
		if _, err := viewOf(e.render(picture), ciPreview); err == nil {
			t.Error("viewOf took the overlays of a preview that shows no gradient for a view of it")
		}
	}
}

func TestViewOfRefusesWhatIsNotAViewOfThePicture(t *testing.T) {
	// A camera that does not give the colours that it was given: the red is a fifth less than it was, and moves with the green.
	for _, tc := range []struct {
		name   string
		e      emulatedScreen
		wanted string
	}{
		{"a red that is a fifth less", emulatedScreen{gain: 0.8}, "scale and a shift"},
		{"a red that moves with the green", emulatedScreen{gain: 1, cross: 0.5}, "scale and a shift"},
		{"colours that are noise", emulatedScreen{noise: 90}, ""},
		{"a patch of the picture and black around it", emulatedScreen{patch: image.Rect(300, 1000, 560, 1260)}, "fit the gradient"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := tc.e
			e.rect, e.origin, e.scale, e.overlays, e.seed = ciPreview, image.Pt(1, 214), 1.385, true, 11
			_, err := viewOf(e.render(gradient(t)), ciPreview)
			if err == nil {
				t.Fatal("viewOf took it for a view of the picture")
			}
			if errors.Is(err, errNoGradient) && tc.wanted != "" {
				t.Fatalf("err = %v: it says that there is no picture, where there is one that is not the one that was given", err)
			}
			if !strings.Contains(err.Error(), tc.wanted) {
				t.Errorf("err = %v, want one that says %q", err, tc.wanted)
			}
		})
	}
}

func TestViewOfRefusesAPreviewThatIsTooSmallOrTooZoomed(t *testing.T) {
	if _, err := viewOf(image.NewNRGBA(image.Rect(0, 0, screenWidth, screenHeight)), image.Rect(10, 10, 60, 60)); err == nil || !strings.Contains(err.Error(), "nothing to measure") {
		t.Errorf("a preview of 50 by 50: err = %v", err)
	}
	// Zoomed in so far that the preview shows 100 by 74 pixels of the picture, where a code of 45 modules needs 160 by 120 at least.
	e := &emulatedScreen{rect: ciPreview, origin: image.Pt(400, 300), scale: 10, overlays: true}
	if _, err := viewOf(e.render(gradient(t)), ciPreview); err == nil || !strings.Contains(err.Error(), "not within") {
		t.Errorf("a preview that is zoomed in by 10: err = %v, want the scale that is out of bounds", err)
	}
	// A window of 255 by 188 pixels of the picture is enough for a code, one of 133 by 100 is not.
	e = &emulatedScreen{rect: ciPreview, origin: image.Pt(400, 300), scale: 3.9, overlays: true}
	if view, err := viewOf(e.render(gradient(t)), ciPreview); err != nil || view.window.Dx() < 250 {
		t.Errorf("a preview that shows %v: view = %v, err = %v", e.windowOf(), view.window, err)
	}
	small := image.Rect(100, 700, 500, 1000)
	e = &emulatedScreen{rect: small, origin: image.Pt(400, 300), scale: 3, overlays: false}
	if _, err := viewOf(e.render(gradient(t)), small); err == nil || !strings.Contains(err.Error(), "window of 160 by 120") {
		t.Errorf("a window of %v: err = %v, want the window that is too small", e.windowOf(), err)
	}
}

func TestPictureShownTellsABlackPreviewFromOneThatHasAPicture(t *testing.T) {
	picture := gradient(t)
	for _, tc := range []struct {
		name string
		e    emulatedScreen
		want bool
	}{
		{"the gradient", emulatedScreen{origin: image.Pt(1, 214), scale: 1.385}, true},
		{"the gradient with the overlays", emulatedScreen{origin: image.Pt(1, 214), scale: 1.385, overlays: true}, true},
		{"black, before the first frame", emulatedScreen{origin: image.Pt(1, 214), scale: 1.385, black: true, overlays: true}, false},
	} {
		e := tc.e
		e.rect = ciPreview
		if got := pictureShown(e.render(picture), ciPreview); got != tc.want {
			t.Errorf("%s: pictureShown = %v, want %v", tc.name, got, tc.want)
		}
	}
	white := image.NewNRGBA(image.Rect(0, 0, cameraWidth, cameraHeight))
	draw.Draw(white, white.Bounds(), image.White, image.Point{}, draw.Src)
	e := &emulatedScreen{rect: ciPreview, origin: image.Pt(1, 214), scale: 1.385}
	if !pictureShown(e.render(white), ciPreview) {
		t.Error("pictureShown of a white picture is false")
	}
	if pictureShown(image.NewNRGBA(image.Rect(0, 0, 10, 10)), image.Rect(0, 0, 10, 10)) {
		t.Error("pictureShown of a preview that is too small to look at is true")
	}
}

func TestBlackBoundsFindsTheCodeAndLeavesWhatTheAppDrawsOverIt(t *testing.T) {
	screen := image.NewNRGBA(image.Rect(0, 0, screenWidth, screenHeight))
	draw.Draw(screen, screen.Bounds(), image.White, image.Point{}, draw.Src)
	black := func(r image.Rectangle) { draw.Draw(screen, r, image.Black, image.Point{}, draw.Src) }
	black(image.Rect(400, 1000, 420, 1020))
	black(image.Rect(700, 1300, 710, 1380))
	// Black under the line is the text of the line, not the code; black outside the preview is not in it.
	black(image.Rect(400, 1360, 500, 1380))
	black(image.Rect(10, 10, 30, 30))
	got, count := blackBounds(screen, ciPreview, []image.Rectangle{image.Rect(295, 1351, 784, 1403)})
	if want := image.Rect(400, 1000, 710, 1351); !nearRect(got, want, 2) {
		t.Errorf("blackBounds = %v (%d pixels), want about %v", got, count, want)
	}
	if _, count := blackBounds(screen, image.Rect(100, 100, 300, 300), nil); count != 0 {
		t.Errorf("%d black pixels in a part of the screen that has none", count)
	}
}

// ciCameraScreen is the dump of the screen of the first run while the camera was on: the views of it that are not text, with the labels
// of the line and of the buttons that the app draws over the preview.
const ciCameraScreen = `<?xml version='1.0' encoding='UTF-8' standalone='yes' ?>
<hierarchy rotation="0">
  <node text="" class="android.widget.FrameLayout" clickable="false" bounds="[0,0][1080,2400]">
    <node text="" class="android.view.SurfaceView" clickable="false" bounds="[0,0][1080,2400]" />
    <node text="This phone" class="android.view.View" clickable="false" bounds="[63,190][1037,285]" />
    <node text="Point the camera at the code." class="android.view.View" clickable="false" bounds="[295,1351][784,1403]" />
    <node text="Take the photo" class="android.widget.Button" clickable="true" bounds="[63,1440][796,1545]" />
    <node text="Cancel" class="android.widget.Button" clickable="true" bounds="[817,1440][1016,1545]" />
    <node text="" class="android.widget.FrameLayout" clickable="false" bounds="[42,832][1037,1567]">
      <node text="" class="android.widget.FrameLayout" clickable="false" bounds="[42,832][1037,1567]">
        <node text="" class="android.view.TextureView" clickable="false" bounds="[42,832][1037,1567]" />
      </node>
    </node>
  </node>
</hierarchy>
`

func TestPreviewOfFindsTheTextureThatIsNotTheWholeScreen(t *testing.T) {
	shot := mustParse(t, ciCameraScreen)
	got, ok := previewOf(shot)
	if !ok || got != ciPreview {
		t.Errorf("previewOf = %v, %v, want %v", got, ok, ciPreview)
	}
	// A screen with the surface of the app alone has no preview, and says what it has.
	without := mustParse(t, strings.Replace(ciCameraScreen, `<node text="" class="android.view.TextureView" clickable="false" bounds="[42,832][1037,1567]" />`, "", 1))
	if r, ok := previewOf(without); ok {
		t.Errorf("previewOf of a screen with no texture = %v", r)
	}
	if text := classesOf(without); !strings.Contains(text, "android.view.SurfaceView x1") || !strings.Contains(text, "android.widget.FrameLayout x3") {
		t.Errorf("classesOf = %q", text)
	}
	if text := classesOf(screen{}); text != "no element with a class" {
		t.Errorf("classesOf of nothing = %q", text)
	}
	if _, ok := previewOf(screen{}); ok {
		t.Error("previewOf of nothing found a preview")
	}
}
