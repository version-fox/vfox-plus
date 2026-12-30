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

// Package picture draws the pictures of the overview with the painter of the
// toolkit: the conveyor of the installations and the map of an environment, soft
// solids and shapes of Material 3 Expressive in a view that can be turned
// (docs/en/dev/design-system.md#pictures).
package picture

import (
	"math"
	"runtime"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// point is a point of the window, in dp.
type point struct{ x, y float32 }

// camera looks at a world whose y points up and whose z points away, turned by
// yaw around the vertical and seen from above by pitch, without perspective: a
// unit of the world is scale dp, and its origin is at (cx, cy) of the window.
type camera struct {
	scale      float32
	cx, cy     float32
	sinY, cosY float64
	sinP, cosP float64
	// light says that the map is drawn with fewer shapes that are turned (atlas.light):
	// the pools of the ground are polygons in rows.
	light bool
}

func newCamera(yaw, pitch float64, scale float32) camera {
	c := camera{scale: scale}
	c.sinY, c.cosY = math.Sincos(yaw)
	c.sinP, c.cosP = math.Sincos(pitch)
	return c
}

// measure is the width and the height of span, set on one line as write paints it.
func measure(p *ui.Painter, span ui.Span) (w, h float32) {
	l := p.ShapeText(span.Text, span.Style, 0)
	return l.Width, l.Height
}

// write paints span on one line, its top left corner at (x, y), in col: the layout that measure measures, so that a
// text centred by its size is in the middle. Painter.RichText lays the text out again, over the style of the theme and
// without the scale of the window, in mygo 1.0 in a line that can be a pixel of the window higher, with its baseline as
// much lower: the words of the map sat below the middle of their pills and of their grounds.
func write(p *ui.Painter, span ui.Span, x, y float32, col style.Color) {
	// The origin is on a whole device pixel. A glyph is rasterized, which allocates, for each position within a pixel that it
	// is drawn at, and unhinted text has four: text that swings or follows the pointer would rasterize its glyphs anew as it
	// moves, where from a whole pixel each glyph of a string has one position wherever the string is.
	if s := p.Scale(); s > 0 {
		x = float32(math.Round(float64(x*s))) / s
	}
	p.Text(p.ShapeText(span.Text, span.Style, 0), x, y, col)
}

// raw is the point of the view of (x, y, z), in units, with its depth: the
// farther, the greater.
func (c camera) raw(x, y, z float64) (float64, float64, float64) {
	x1 := x*c.cosY + z*c.sinY
	z1 := -x*c.sinY + z*c.cosY
	return x1, -(y*c.cosP + z1*c.sinP), z1*c.cosP - y*c.sinP
}

// at is the point of the window of (x, y, z) of the world.
func (c camera) at(x, y, z float64) point {
	u, v, _ := c.raw(x, y, z)
	return point{c.cx + float32(u)*c.scale, c.cy + float32(v)*c.scale}
}

func (c camera) depth(x, y, z float64) float64 {
	_, _, d := c.raw(x, y, z)
	return d
}

// sees reports whether a face with the normal (nx, ny, nz) is turned to the
// viewer.
func (c camera) sees(nx, ny, nz float64) bool {
	z1 := -nx*c.sinY + nz*c.cosY
	return z1*c.cosP-ny*c.sinP < -1e-4
}

// mix is the colour between a and b, with t from 0 (a) to 1 (b). The colours here are made by the constructors of
// style, which mark them set: a style attribute ignores a style.Color literal, which a painter does not, so a literal
// would draw here and show nothing as an element's background. The alpha survives the constructor's float exactly.
func mix(a, b style.Color, t float32) style.Color {
	t = min(max(t, 0), 1)
	lerp := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*t + 0.5) }
	return style.RGBA(lerp(a.R, b.R), lerp(a.G, b.G), lerp(a.B, b.B), float32(lerp(a.A, b.A))/255)
}

var (
	black = style.RGB(0, 0, 0)
	white = style.RGB(255, 255, 255)
)

// shade darkens a colour by k, and lightens it by -k.
func shade(c style.Color, k float32) style.Color {
	if k > 0 {
		return mix(c, style.RGBA(0, 0, 0, float32(c.A)/255), k)
	}
	return mix(c, style.RGBA(255, 255, 255, float32(c.A)/255), -k)
}

// turned draws what draw draws under the transform t, around (x, y): the bars, the faces
// and the ellipses of the ground that the pictures turn, shear or scale into place. A
// shape that is transformed costs the processor many times as much as one that stands,
// which is why the map draws fewer of them while it turns (atlas.light), and why the tests
// count them (turnedHook, which a test sets, is told of each).
//
// It is a function and not a variable that holds one: a call through a variable cannot be seen through, so that the function
// that a caller gives it (the closure of a bar, which is called for every short bar of the map) was made on the heap, 583 of the
// 1,480 objects that a frame of the crowded map allocates, and now it stays on the stack, as the painter calls it directly
// (ui.Painter.Transform keeps nothing of it).
func turned(p *ui.Painter, t ui.Matrix, x, y float32, draw func()) {
	if turnedHook != nil {
		turnedHook()
	}
	p.Transform(t.Around(x, y), draw)
}

// turnedHook is told of each shape that turned draws, where a test wants them counted; it is nil in the application.
var turnedHook func()

// A path takes a mask of the whole box around it in the glyph atlas of the
// toolkit, which grows with the masks and keeps what it grew to: the faces of the
// conveyor grew it to 4096 × 4096 on a phone, 16 MB of the application and as much
// of the textures of the GPU. On phones and on a GPU the large things of the
// pictures are therefore rectangles that are turned and sheared into place, and
// bars, which take no mask. On the processor of a computer, which draws the mask
// of a path that stays once and a turned rectangle in every frame, they are paths
// (docs/en/dev/memory.md#motion-and-memory).

// phone reports whether the application runs on a phone, whose renderer keeps the
// glyph atlas as a texture even where it draws on the processor, as an emulator
// does.
const phone = runtime.GOOS == "android" || runtime.GOOS == "ios"

// maskless reports whether a frame draws the large things of the pictures without
// masks.
var maskless = func(p *ui.Painter) bool { return phone || p.Accelerated() }

// affine is the transform that takes (1, 0) to u, (0, 1) to v and the origin to
// o: a scale, then a shear, then a turn. There is none where u and v are on one
// line.
func affine(o point, ux, uy, vx, vy float64) (ui.Matrix, bool) {
	sx := math.Hypot(ux, uy)
	if sx < 1e-6 {
		return ui.Identity, false
	}
	theta := math.Atan2(uy, ux)
	sin, cos := math.Sincos(theta)
	k := cos*vx + sin*vy
	sy := -sin*vx + cos*vy
	if math.Abs(sy) < 1e-6 {
		return ui.Identity, false
	}
	return ui.Scaling(float32(sx), float32(sy)).
		Then(ui.Skewing(float32(math.Atan(k/sy)*180/math.Pi), 0)).
		Then(ui.Rotation(float32(theta * 180 / math.Pi))).
		Then(ui.Translation(o.x, o.y)), true
}

// segment draws a straight line of width w from a to b, with round ends. The
// Line of the painter draws only upright and level lines, and a path would take
// a mask of the glyph atlas at each place a moving line passes, so the line is a
// bar that is turned into place.
func segment(p *ui.Painter, a, b point, w float32, col style.Color) {
	if col.A == 0 || a == b {
		return
	}
	bar(p, a, b, w, col)
}

// bar draws the bar of segment, whatever its colour and its length are.
func bar(p *ui.Painter, a, b point, w float32, col style.Color) {
	dx, dy := float64(b.x-a.x), float64(b.y-a.y)
	length := float32(math.Hypot(dx, dy))
	turn := ui.Rotation(float32(math.Atan2(dy, dx) * 180 / math.Pi)).Then(ui.Translation(a.x, a.y))
	turned(p, turn, 0, 0, func() {
		p.Fill(ui.Rect{X: -w / 2, Y: -w / 2, W: length + w, H: w}, col, w/2)
	})
}

// solid is a box of the world: its centre on the ground (x, z), its bottom y,
// its width, height and depth.
type solid struct {
	x, y, z, w, h, d float64
	colour           style.Color
	// radius rounds the corners, in dp at a scale of 60.
	radius float32
	// lean shears the top along x, as what starts and stops leans.
	lean float64
	// open leaves the top out.
	open bool
}

// onFace draws in the coordinates of a face: its top left corner at origin,
// with u the vector of the world of its width and v of its height, a unit of the
// world being 100 units.
func (c camera) onFace(p *ui.Painter, origin, u, v [3]float64, draw func()) {
	o := c.at(origin[0], origin[1], origin[2])
	right := c.at(origin[0]+u[0], origin[1]+u[1], origin[2]+u[2])
	down := c.at(origin[0]+v[0], origin[1]+v[1], origin[2]+v[2])
	ux, uy := float64(right.x-o.x)/100, float64(right.y-o.y)/100
	vx, vy := float64(down.x-o.x)/100, float64(down.y-o.y)/100
	if transform, ok := affine(o, ux, uy, vx, vy); ok {
		turned(p, transform, 0, 0, draw)
	}
}

// label draws a line of text centred at (x, y), in the family of the interface.
func label(p *ui.Painter, text string, x, y, size float32, weight int, col style.Color) {
	span := ui.Span{Text: text, Style: style.Of(style.Font(kit.UIFamilies), style.FontSize(size), style.FontWeight(style.Weight(weight)))}
	w, h := measure(p, span)
	write(p, span, x-w/2, y-h/2, col)
}

// fitted is text cut so that, size high in weight, it is at most room wide, such
// as a long version on a shelf, or to its first characters where there is no room
// at all.
func fitted(p *ui.Painter, text string, size float32, weight int, room float32) string {
	shown := text
	for runes := len([]rune(text)); runes > 4; runes-- {
		if w, _ := measure(p, ui.Span{Text: shown, Style: style.Of(style.Font(kit.UIFamilies), style.FontSize(size), style.FontWeight(style.Weight(weight)))}); w <= room-4 {
			break
		}
		shown = shorten(text, runes-1)
	}
	return shown
}

// chip draws a pill with a text centred at (x, y), held between left and right;
// none where x is not between them, as what it names does not show.
func chip(p *ui.Painter, text string, x, y, size float32, background, foreground style.Color, left, right float32) {
	if x < left || x > right {
		return
	}
	span := ui.Span{Text: text, Style: style.Of(style.Font(kit.UIFamilies), style.FontSize(size), style.FontWeight(600))}
	w, h := measure(p, span)
	width, height := w+size*1.6, max(h, size*2.1)
	x = min(max(x-width/2, left+4), right-width-4)
	p.Fill(ui.Rect{X: x, Y: y - height/2, W: width, H: height}, background, height/2)
	write(p, span, x+(width-w)/2, y-h/2, foreground)
}

// icon draws an icon of the interface centred at (x, y).
func icon(p *ui.Painter, name string, x, y, size float32, col style.Color) {
	if svg := kit.IconSVG(name, true); svg != nil && size > 0 {
		p.Icon(svg, ui.Rect{X: x - size/2, Y: y - size/2, W: size, H: size}, col)
	}
}

// shapeAt fills a shape of the library of Material 3 centred at (x, y), turned
// by rotation radians as it is drawn, so that its mask is the same however it
// turns: what turns or grows through a transform takes no new masks of the glyph
// atlas, which grows with them and keeps what it grew to
// (docs/en/dev/memory.md#motion-and-memory).
func shapeAt(p *ui.Painter, cubics []shapes.Cubic, x, y, size float32, rotation float64, col style.Color) {
	if col.A == 0 || size <= 0 {
		return
	}
	fill := func() {
		p.FillPath(kit.ShapePath(cubics, ui.Rect{X: x - size/2, Y: y - size/2, W: size, H: size}, 0), col)
	}
	if rotation == 0 {
		fill()
		return
	}
	turned(p, ui.Rotation(float32(math.Mod(rotation, 2*math.Pi)*180/math.Pi)), x, y, fill)
}

// scaled draws what draw draws around c scaled by k.
func scaled(p *ui.Painter, c point, k float32, draw func()) {
	switch {
	case k <= 0:
	case k == 1:
		draw()
	default:
		turned(p, ui.Scaling(k, k), c.x, c.y, draw)
	}
}
