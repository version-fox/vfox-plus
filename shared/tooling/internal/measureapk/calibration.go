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

// What the preview of the camera of the emulator shows of the picture that it is given.
//
// It is not the picture. The first run of --check-live-scan on the emulator of CI gave the camera a picture of 1280 by 960 pixels
// with the code in its middle, and the preview, which is 995 by 735 pixels on a screen of 1080 by 2400, showed a part of it that was
// zoomed in: about 718 by 530 pixels of the picture, from the left edge of it, with its middle row in the middle of the preview
// (a pixel of the picture was 1.385 pixels of the screen). The code, which is 540 pixels wide with its quiet zone and at 370 from the
// left, was cut at the right edge of the preview, and nothing read it. Why the emulator shows that part (and whether it does for every
// size of a picture and every version of the emulator) is not something that the tool can know, so it measures it:
//
//   - the emulator is given a picture that says, in the colour of each of its pixels, which pixel it is: the red is x/5 and the
//     green y/4 (a gradient on each axis), and the blue is 128 everywhere, which is how the pixels of the picture are told from
//     those of the screen over it (the buttons, the line, the frame of the viewfinder), whose blue is another;
//   - the preview is photographed, and the pixels of it that have the blue of the picture are each a measurement: the screen
//     position X, Y and the pixel x, y of the picture that its red and green say. The plane through each coordinate is found by least
//     squares, with the measurements that are far from it taken out and the plane found again, until the same ones are left: a
//     button whose blue is 128 by chance is an outlier, not part of the picture;
//   - what the planes say is a map from the screen to the picture. It is accepted if it is a scale and a shift (the axes may be
//     exchanged or turned over: the code of a QR is read in any of those), if the colours are near it, and if it holds over most of
//     the preview. The part of the picture that the preview shows is what the map makes of the rectangle of the preview, the
//     window, and the code is drawn in the middle of it (qrpicture.go).
//
// Nothing of the numbers above is in the code: they are what one run measured, and the tool measures them again on each try, and
// writes them in its log.

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"slices"
	"strings"
)

const (
	// The calibration picture is the colour of the position of each pixel: its red is x/gradientRedStep, its green y/gradientGreenStep
	// (so that the 1280 by 960 pixels of the picture fit the 256 levels of a channel, 5 and 4 pixels a level), and its blue is
	// gradientBlue.
	gradientRedStep   = 5
	gradientGreenStep = 4
	gradientBlue      = 128
	// blueSlack is how far the blue of a pixel of the preview may be from gradientBlue for the pixel to be taken for one of the
	// picture. The camera passes the picture through YUV 4:2:0, which moves a colour by a few levels, and more where the red and the
	// green are far from each other.
	blueSlack = 14
	// sampleStep is the distance, in pixels of the screen, between the pixels of the preview that are looked at.
	sampleStep = 3
	// minSamples is the fewest pixels of the preview that have the blue of the picture for the preview to show it at all: it is
	// the share of the pixels that are looked at, and never fewer than minSampleCount.
	minSamples     = 0.02
	minSampleCount = 100
	// minFitShare is the share of the pixels that are looked at that the plane has to fit: the buttons, the line and the frame of
	// the viewfinder are over a fifth of the preview, and the corners of the rounded box that it is in are not the picture.
	minFitShare = 0.25
	// minSpread is how much of the width and of the height of the preview the pixels that fit have to be spread over: a plane through
	// a patch says what is far from it badly.
	minSpread = 0.5
	// minTrim and trimSpreads are how far, in pixels of the picture, a measurement may be from the plane to be kept: this much, or
	// this many spreads (standard deviations, taken from the median of the distances) of the measurements that are kept, whichever
	// is more. The red and the green move a level for 5 and 4 pixels, which the quantization alone makes 1.5 pixels of.
	minTrim    = 14.0
	trimSpread = 3.0
	// maxRMS is how far, in pixels of the picture, the colours of the measurements that are kept may be from the plane on average:
	// 8 levels of red and green. A camera that gives other colours than it was given (a gamma, a range of 16 to 235 taken for 0 to
	// 255, a matrix of the chroma that is not the one that made it) is far from it, and its map is not to be trusted.
	maxRMS = 40.0
	// maxTilt is how far, as a share of the scale, an axis of the map may be turned from an axis of the screen. The code is read in
	// any rotation, but the window of a turned picture is not a rectangle of it.
	maxTilt = 0.04
	// maxSkew is how far the two scales of the map may differ: the preview does not stretch the picture.
	maxSkew = 0.06
	// minScale and maxScale are the least and the most screen pixels that a pixel of the picture may be.
	minScale, maxScale = 0.3, 4.0
	// minWindowWidth and minWindowHeight are the fewest pixels of the picture that the preview may show: a code of 45 modules does not
	// fit what is smaller.
	minWindowWidth, minWindowHeight = 160, 120
	// blackLevel is the brightest channel of a pixel that is black on the screen: the preview shows black before the camera gives
	// its first frame, and the pixels of the code are black (0 to 3 on the emulator of CI, where the dark of the line over the preview is
	// 34, 26, 20).
	blackLevel = 24
)

// calibrationPicture is the picture of the gradient, as a PNG: the colour of each pixel is the position of it, as the documentation of
// this file says.
func calibrationPicture() ([]byte, error) {
	picture := image.NewRGBA(image.Rect(0, 0, cameraWidth, cameraHeight))
	for y := range cameraHeight {
		for x := range cameraWidth {
			picture.SetRGBA(x, y, color.RGBA{R: uint8(x / gradientRedStep), G: uint8(y / gradientGreenStep), B: gradientBlue, A: 0xff})
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, picture); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// errNoGradient is the error of a preview that shows no pixel of the picture yet, or too few of them to say anything: the camera has
// not given its first frame, or the screen shows something else. The camera is given more time.
var errNoGradient = errors.New("the preview shows none of the gradient")

// cameraView is what the preview shows of the picture that the camera is given, as measured: the rectangle of the preview on the screen,
// the map between the screen and the picture, and the part of the picture that is in the preview.
type cameraView struct {
	// preview is the rectangle of the preview on the screen, in pixels.
	preview image.Rectangle
	// to is the map from the screen to the picture: x = to[0][0]*X + to[0][1]*Y + to[0][2], and y likewise with to[1].
	to [2][3]float64
	// from is the map back, from the picture to the screen.
	from [2][3]float64
	// window is the part of the picture that the preview shows, in pixels of the picture, as far as the picture goes.
	window image.Rectangle
	// scale is how many pixels of the screen a pixel of the picture is. swapped says that the horizontal axis of the picture is the
	// vertical one of the screen, and mirror that the picture is seen in a mirror (a turn by a quarter has the first alone, and
	// an exchange of the axes has both).
	scale            float64
	swapped, mirror  bool
	rms              float64
	looked, fitted   int
	spreadX, spreadY float64
}

// screenOf is where the pixel x, y of the picture is on the screen.
func (v cameraView) screenOf(x, y float64) (float64, float64) {
	return v.from[0][0]*x + v.from[0][1]*y + v.from[0][2], v.from[1][0]*x + v.from[1][1]*y + v.from[1][2]
}

// screenRect is where the rectangle of the picture is on the screen, as the smallest rectangle that holds it.
func (v cameraView) screenRect(r image.Rectangle) image.Rectangle {
	x0, y0 := math.Inf(1), math.Inf(1)
	x1, y1 := math.Inf(-1), math.Inf(-1)
	for _, corner := range [][2]int{{r.Min.X, r.Min.Y}, {r.Max.X, r.Min.Y}, {r.Min.X, r.Max.Y}, {r.Max.X, r.Max.Y}} {
		x, y := v.screenOf(float64(corner[0]), float64(corner[1]))
		x0, y0, x1, y1 = math.Min(x0, x), math.Min(y0, y), math.Max(x1, x), math.Max(y1, y)
	}
	return image.Rect(int(math.Round(x0)), int(math.Round(y0)), int(math.Round(x1)), int(math.Round(y1)))
}

// String says what the view is, for the log: the part of the picture that the preview shows, and how big a pixel of it is.
func (v cameraView) String() string {
	var notes []string
	if v.swapped {
		notes = append(notes, "the axes of the picture are the other way round on the screen")
	}
	if v.mirror {
		notes = append(notes, "the picture is seen in a mirror")
	}
	extra := ""
	if len(notes) > 0 {
		extra = ", " + strings.Join(notes, ", ")
	}
	return fmt.Sprintf("the preview, %dx%d at %d,%d on the screen, shows x from %d to %d and y from %d to %d of the picture, where a pixel of it is %.3f pixels of the screen%s (%d of %d pixels looked at fit the gradient, %.1f pixels of the picture off it on average)",
		v.preview.Dx(), v.preview.Dy(), v.preview.Min.X, v.preview.Min.Y, v.window.Min.X, v.window.Max.X, v.window.Min.Y, v.window.Max.Y, v.scale, extra,
		v.fitted, v.looked, v.rms)
}

// measurement is a pixel of the preview that has the blue of the picture: its place on the screen, and the place in the picture that its
// red and green say.
type measurement struct{ screenX, screenY, pictureX, pictureY float64 }

// plane is t = a*(X-cx) + b*(Y-cy) + c, the plane that goes through the measurements of one coordinate of the picture.
type plane struct{ a, b, c, cx, cy float64 }

func (p plane) at(x, y float64) float64 { return p.a*(x-p.cx) + p.b*(y-p.cy) + p.c }

// shift is the plane as t = a*X + b*Y + d.
func (p plane) shift() float64 { return p.c - p.a*p.cx - p.b*p.cy }

// solve3 solves the three equations in three unknowns of m (each row is the three coefficients and the right side), by Gaussian
// elimination with a pivot. It reports false where they have no one solution.
func solve3(m [3][4]float64) ([3]float64, bool) {
	for col := range 3 {
		pivot := col
		for row := col + 1; row < 3; row++ {
			if math.Abs(m[row][col]) > math.Abs(m[pivot][col]) {
				pivot = row
			}
		}
		if math.Abs(m[pivot][col]) < 1e-9 {
			return [3]float64{}, false
		}
		m[col], m[pivot] = m[pivot], m[col]
		for row := range 3 {
			if row == col {
				continue
			}
			factor := m[row][col] / m[col][col]
			for k := col; k < 4; k++ {
				m[row][k] -= factor * m[col][k]
			}
		}
	}
	return [3]float64{m[0][3] / m[0][0], m[1][3] / m[1][1], m[2][3] / m[2][2]}, true
}

// fitPlane is the plane of least squares through the measurements of the indexes, for the coordinate that target picks. The positions
// are taken from the centre cx, cy, which keeps the equations well conditioned.
func fitPlane(all []measurement, indexes []int, cx, cy float64, target func(measurement) float64) (plane, bool) {
	var suu, suv, svv, su, sv, sut, svt, st, n float64
	for _, i := range indexes {
		u, v, t := all[i].screenX-cx, all[i].screenY-cy, target(all[i])
		suu, suv, svv, su, sv = suu+u*u, suv+u*v, svv+v*v, su+u, sv+v
		sut, svt, st, n = sut+u*t, svt+v*t, st+t, n+1
	}
	solution, ok := solve3([3][4]float64{{suu, suv, su, sut}, {suv, svv, sv, svt}, {su, sv, n, st}})
	if !ok {
		return plane{}, false
	}
	return plane{a: solution[0], b: solution[1], c: solution[2], cx: cx, cy: cy}, true
}

// median is the middle of the values, which it sorts.
func median(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	slices.Sort(values)
	return values[len(values)/2]
}

// measurementsOf takes the pixels of the preview that have the blue of the picture, one in sampleStep each way, and says how many pixels it
// looked at.
func measurementsOf(img image.Image, preview image.Rectangle) (found []measurement, looked int) {
	for y := preview.Min.Y; y < preview.Max.Y; y += sampleStep {
		for x := preview.Min.X; x < preview.Max.X; x += sampleStep {
			looked++
			r, g, b, a := img.At(x, y).RGBA()
			if a != 0xffff || math.Abs(float64(b>>8)-gradientBlue) > blueSlack {
				continue
			}
			// The red and the green are the middle of the run of pixels that has the level.
			found = append(found, measurement{float64(x), float64(y), float64(r>>8)*gradientRedStep + (gradientRedStep-1)/2.0,
				float64(g>>8)*gradientGreenStep + (gradientGreenStep-1)/2.0})
		}
	}
	return found, looked
}

// viewOf measures how the preview of the screenshot img, which is at preview, shows the picture of calibrationPicture. It fails with
// errNoGradient where the preview shows none of it yet, and says what is wrong where it shows something that is not a view of the
// picture that holds: the colours are not those of the picture, or the preview shows it turned by an angle, or a part of it.
func viewOf(img image.Image, preview image.Rectangle) (cameraView, error) {
	preview = preview.Intersect(img.Bounds())
	if preview.Dx() < 100 || preview.Dy() < 100 {
		return cameraView{}, fmt.Errorf("the preview is %d by %d pixels on the screen of %d by %d: there is nothing to measure", preview.Dx(), preview.Dy(),
			img.Bounds().Dx(), img.Bounds().Dy())
	}
	found, looked := measurementsOf(img, preview)
	if len(found) < max(minSampleCount, int(minSamples*float64(looked))) {
		return cameraView{}, fmt.Errorf("%w: %d of the %d pixels looked at in it have the blue of the picture (%d, give or take %d)", errNoGradient, len(found),
			looked, gradientBlue, blueSlack)
	}
	cx, cy := float64(preview.Min.X+preview.Max.X)/2, float64(preview.Min.Y+preview.Max.Y)/2
	pictureX := func(m measurement) float64 { return m.pictureX }
	pictureY := func(m measurement) float64 { return m.pictureY }
	kept := make([]int, len(found))
	for i := range kept {
		kept[i] = i
	}
	var px, py plane
	residuals := make([]float64, len(found))
	for range 12 {
		var okX, okY bool
		if px, okX = fitPlane(found, kept, cx, cy, pictureX); !okX {
			return cameraView{}, errors.New("the pixels of the preview that have the blue of the picture are on a line: no plane goes through them")
		}
		if py, okY = fitPlane(found, kept, cx, cy, pictureY); !okY {
			return cameraView{}, errors.New("the pixels of the preview that have the blue of the picture are on a line: no plane goes through them")
		}
		for i, m := range found {
			residuals[i] = math.Max(math.Abs(m.pictureX-px.at(m.screenX, m.screenY)), math.Abs(m.pictureY-py.at(m.screenX, m.screenY)))
		}
		near := make([]float64, 0, len(kept))
		for _, i := range kept {
			near = append(near, residuals[i])
		}
		limit := math.Max(trimSpread*1.4826*median(near), minTrim)
		next := kept[:0:0]
		for i := range found {
			if residuals[i] <= limit {
				next = append(next, i)
			}
		}
		if len(next) < 3 {
			return cameraView{}, fmt.Errorf("the pixels of the preview that have the blue of the picture do not lie on a plane: %d of %d are within %.0f pixels of the picture of the best one",
				len(next), len(found), limit)
		}
		same := slices.Equal(next, kept)
		kept = next
		if same {
			break
		}
	}
	view := cameraView{preview: preview, looked: looked, fitted: len(kept)}
	var sum float64
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, i := range kept {
		m := found[i]
		dx, dy := m.pictureX-px.at(m.screenX, m.screenY), m.pictureY-py.at(m.screenX, m.screenY)
		sum += dx*dx + dy*dy
		minX, minY, maxX, maxY = math.Min(minX, m.screenX), math.Min(minY, m.screenY), math.Max(maxX, m.screenX), math.Max(maxY, m.screenY)
	}
	view.rms = math.Sqrt(sum / float64(2*len(kept)))
	view.spreadX, view.spreadY = (maxX-minX)/float64(preview.Dx()), (maxY-minY)/float64(preview.Dy())
	if share := float64(len(kept)) / float64(looked); share < minFitShare {
		return view, fmt.Errorf("only %d of the %d pixels looked at in the preview (%.0f%%) fit the gradient, where %.0f%% are wanted: it shows something else than the picture",
			len(kept), looked, 100*share, 100*minFitShare)
	}
	if view.rms > maxRMS {
		return view, fmt.Errorf("the colours of the preview are %.1f pixels of the picture (%.1f levels) off the gradient on average, where %.0f are allowed: the camera does not give the colours that it was given",
			view.rms, view.rms/gradientRedStep, maxRMS)
	}
	if view.spreadX < minSpread || view.spreadY < minSpread {
		return view, fmt.Errorf("the pixels that fit the gradient cover %.0f%% of the width and %.0f%% of the height of the preview, where %.0f%% of each are wanted",
			100*view.spreadX, 100*view.spreadY, 100*minSpread)
	}
	view.to = [2][3]float64{{px.a, px.b, px.shift()}, {py.a, py.b, py.shift()}}
	// The map has to be a scale and a shift, with the axes of the picture on those of the screen, or turned a quarter.
	det := view.to[0][0]*view.to[1][1] - view.to[0][1]*view.to[1][0]
	unit := math.Sqrt(math.Abs(det))
	if unit < 1e-6 {
		return view, fmt.Errorf("the preview shows the same colour everywhere (the map has no scale: %v)", view.to)
	}
	abs := math.Abs
	near := func(a, b float64) bool { return abs(a-b) <= maxSkew*b }
	straight := near(abs(view.to[0][0]), unit) && near(abs(view.to[1][1]), unit) && abs(view.to[0][1]) <= maxTilt*unit && abs(view.to[1][0]) <= maxTilt*unit
	swapped := near(abs(view.to[0][1]), unit) && near(abs(view.to[1][0]), unit) && abs(view.to[0][0]) <= maxTilt*unit && abs(view.to[1][1]) <= maxTilt*unit
	if !straight && !swapped {
		return view, fmt.Errorf("the preview does not show the picture in a scale and a shift: the map from the screen to the picture is x=%.3f*X%+.3f*Y%+.1f, y=%.3f*X%+.3f*Y%+.1f",
			view.to[0][0], view.to[0][1], view.to[0][2], view.to[1][0], view.to[1][1], view.to[1][2])
	}
	view.swapped = swapped
	view.mirror = det < 0
	view.scale = 1 / unit
	if view.scale < minScale || view.scale > maxScale {
		return view, fmt.Errorf("a pixel of the picture is %.3f pixels of the screen, which is not within %.1f and %.1f", view.scale, minScale, maxScale)
	}
	// The map back, from the picture to the screen.
	inverse := [2][2]float64{{view.to[1][1] / det, -view.to[0][1] / det}, {-view.to[1][0] / det, view.to[0][0] / det}}
	view.from = [2][3]float64{
		{inverse[0][0], inverse[0][1], -(inverse[0][0]*view.to[0][2] + inverse[0][1]*view.to[1][2])},
		{inverse[1][0], inverse[1][1], -(inverse[1][0]*view.to[0][2] + inverse[1][1]*view.to[1][2])},
	}
	// The window is what the corners of the preview are in the picture, as far as the picture goes.
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, corner := range [][2]int{{preview.Min.X, preview.Min.Y}, {preview.Max.X, preview.Min.Y}, {preview.Min.X, preview.Max.Y}, {preview.Max.X, preview.Max.Y}} {
		x := view.to[0][0]*float64(corner[0]) + view.to[0][1]*float64(corner[1]) + view.to[0][2]
		y := view.to[1][0]*float64(corner[0]) + view.to[1][1]*float64(corner[1]) + view.to[1][2]
		x0, y0, x1, y1 = math.Min(x0, x), math.Min(y0, y), math.Max(x1, x), math.Max(y1, y)
	}
	view.window = image.Rect(int(math.Floor(x0)), int(math.Floor(y0)), int(math.Ceil(x1)), int(math.Ceil(y1))).Intersect(image.Rect(0, 0, cameraWidth, cameraHeight))
	if view.window.Dx() < minWindowWidth || view.window.Dy() < minWindowHeight {
		return view, fmt.Errorf("the preview shows %d by %d pixels of the picture, where a code needs a window of %d by %d at least", view.window.Dx(), view.window.Dy(),
			minWindowWidth, minWindowHeight)
	}
	return view, nil
}

// previewOf is the rectangle of the preview of the camera on a screen: the view of the camera that is not the whole screen, the
// biggest of them (the app draws on a surface that covers the screen, and the preview is a texture in a box of it).
func previewOf(shot screen) (image.Rectangle, bool) {
	if len(shot.elements) == 0 {
		return image.Rectangle{}, false
	}
	whole := shot.elements[0].rect()
	var best image.Rectangle
	for _, e := range shot.elements {
		if e.class != "android.view.TextureView" && e.class != "android.view.SurfaceView" {
			continue
		}
		if r := e.rect(); !r.Empty() && r != whole && r.Dx()*r.Dy() > best.Dx()*best.Dy() {
			best = r
		}
	}
	return best, !best.Empty()
}

// classesOf lists the classes of the elements of a screen, each with how many there are and the bounds of the first, for the error of a
// screen that has no preview: what the dump has instead.
func classesOf(shot screen) string {
	var order []string
	first := map[string]element{}
	count := map[string]int{}
	for _, e := range shot.elements {
		if e.class == "" {
			continue
		}
		if count[e.class]++; count[e.class] == 1 {
			order = append(order, e.class)
			first[e.class] = e
		}
	}
	var out []string
	for _, class := range order {
		out = append(out, fmt.Sprintf("%s x%d (the first %v)", class, count[class], first[class].rect()))
	}
	if len(out) == 0 {
		return "no element with a class"
	}
	return strings.Join(out, ", ")
}

// pictureShown says whether the preview shows a picture rather than the black that a texture has before the first frame of the camera.
// It looks at the strip along the top of the preview, between the corners of its rounded box and above the frame and the line that the
// app draws over it, which the picture of the code (white) and the gradient (blue 128) both light.
func pictureShown(img image.Image, preview image.Rectangle) bool {
	preview = preview.Intersect(img.Bounds())
	strip := image.Rect(preview.Min.X+preview.Dx()/10, preview.Min.Y+4, preview.Max.X-preview.Dx()/10, preview.Min.Y+min(48, preview.Dy()/10))
	if strip.Empty() {
		return false
	}
	lit, total := 0, 0
	for y := strip.Min.Y; y < strip.Max.Y; y += 2 {
		for x := strip.Min.X; x < strip.Max.X; x += 4 {
			total++
			r, g, b, _ := img.At(x, y).RGBA()
			if max(r>>8, g>>8, b>>8) > blackLevel {
				lit++
			}
		}
	}
	return total > 0 && 2*lit > total
}

// blackBounds is the smallest rectangle that holds the black pixels of the preview that are not under one of the covered rectangles
// (the line and the buttons of the app are over the preview), and how many of them there are: the code that the camera shows, as the
// screenshot has it.
func blackBounds(img image.Image, preview image.Rectangle, covered []image.Rectangle) (bounds image.Rectangle, count int) {
	preview = preview.Intersect(img.Bounds())
	for y := preview.Min.Y; y < preview.Max.Y; y += 2 {
	pixels:
		for x := preview.Min.X; x < preview.Max.X; x += 2 {
			r, g, b, _ := img.At(x, y).RGBA()
			if max(r>>8, g>>8, b>>8) > blackLevel {
				continue
			}
			for _, c := range covered {
				if image.Pt(x, y).In(c) {
					continue pixels
				}
			}
			count++
			if bounds.Empty() {
				bounds = image.Rect(x, y, x+1, y+1)
			} else {
				bounds = bounds.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return bounds, count
}
