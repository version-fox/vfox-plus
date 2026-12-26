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

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// Corner radii of the Material 3 shape scale, in dp
// (docs/en/dev/design-system.md#corner-radius-scale).
const (
	CornerNone          float32 = 0
	CornerExtraSmall    float32 = 4
	CornerSmall         float32 = 8
	CornerMedium        float32 = 12
	CornerLarge         float32 = 16
	CornerLargeInc      float32 = 20
	CornerExtraLarge    float32 = 28
	CornerExtraLargeInc float32 = 32
	// CornerFull is a radius so large that the corners are semicircles.
	CornerFull float32 = 9999
)

// Radii are the four corner radii of a rounded rectangle, in dp: top left, top
// right, bottom right and bottom left, as mygo takes them.
type Radii [4]float32

// Uniform is the same radius for the four corners.
func Uniform(r float32) Radii { return Radii{r, r, r, r} }

// fit shrinks the radii so that they fit a rectangle of the size, as CSS does.
func (r Radii) fit(w, h float32) Radii {
	f := float32(1)
	scale := func(sum, side float32) {
		if sum > side && sum > 0 {
			f = min(f, side/sum)
		}
	}
	scale(r[0]+r[1], w)
	scale(r[3]+r[2], w)
	scale(r[0]+r[3], h)
	scale(r[1]+r[2], h)
	return Radii{r[0] * f, r[1] * f, r[2] * f, r[3] * f}
}

func (r Radii) uniform() (float32, bool) { return r[0], r[0] == r[1] && r[1] == r[2] && r[2] == r[3] }

// Attr is the attribute of the corners.
func (r Radii) Attr() s.Attr { return s.Radius(r[0], r[1], r[2], r[3]) }

// kappa is the control point distance that makes a cubic curve approximate a
// quarter of a circle.
const kappa = 0.5522847498

// roundedRect is the path of a rectangle with rounded corners.
func roundedRect(r ui.Rect, radii Radii) *ui.Path {
	radii = radii.fit(r.W, r.H)
	x0, y0, x1, y1 := r.X, r.Y, r.X+r.W, r.Y+r.H
	tl, tr, br, bl := radii[0], radii[1], radii[2], radii[3]
	var p ui.Path
	p.MoveTo(x0+tl, y0)
	p.LineTo(x1-tr, y0)
	p.CubeTo(x1-tr+kappa*tr, y0, x1, y0+tr-kappa*tr, x1, y0+tr)
	p.LineTo(x1, y1-br)
	p.CubeTo(x1, y1-br+kappa*br, x1-br+kappa*br, y1, x1-br, y1)
	p.LineTo(x0+bl, y1)
	p.CubeTo(x0+bl-kappa*bl, y1, x0, y1-bl+kappa*bl, x0, y1-bl)
	p.LineTo(x0, y0+tl)
	p.CubeTo(x0, y0+tl-kappa*tl, x0+tl-kappa*tl, y0, x0+tl, y0)
	p.Close()
	return &p
}

// fillRRect fills a rounded rectangle with corners that may differ.
func fillRRect(p *ui.Painter, r ui.Rect, radii Radii, col s.Color) {
	if col.A == 0 || r.W <= 0 || r.H <= 0 {
		return
	}
	if radius, ok := radii.uniform(); ok {
		p.Fill(r, col, min(radius, min(r.W, r.H)/2))
		return
	}
	p.FillPath(roundedRect(r, radii), col)
}

// strokeRRect draws the outline of a rounded rectangle inside the rectangle.
func strokeRRect(p *ui.Painter, r ui.Rect, radii Radii, width float32, col s.Color) {
	if col.A == 0 || r.W <= 0 || r.H <= 0 || width <= 0 {
		return
	}
	if radius, ok := radii.uniform(); ok {
		p.Border(r, col, width, min(radius, min(r.W, r.H)/2))
		return
	}
	// The stroke of a path is centred on it: inset the path by half the width.
	half := width / 2
	inner := ui.Rect{X: r.X + half, Y: r.Y + half, W: r.W - width, H: r.H - width}
	shrunk := Radii{max(0, radii[0]-half), max(0, radii[1]-half), max(0, radii[2]-half), max(0, radii[3]-half)}
	p.StrokePath(roundedRect(inner, shrunk), width, col)
}

// DrawFocusRing draws the ring that shows the keyboard focus around a rectangle
// with corners of radii: 3 dp wide, 2 dp out of it.
func DrawFocusRing(p *ui.Painter, r ui.Rect, radii Radii, col s.Color) {
	const offset, width = 2, 3
	grown := ui.Rect{X: r.X - offset, Y: r.Y - offset, W: r.W + 2*offset, H: r.H + 2*offset}
	fit := radii.fit(r.W, r.H)
	strokeRRect(p, grown, Radii{fit[0] + offset, fit[1] + offset, fit[2] + offset, fit[3] + offset}, width, col)
}

// The ring that shows the keyboard focus is mygo's, which follows the corners of the element that has the focus, in the
// colour of the focus of the theme of mygo (Theme.UI): focusRingWidth dp wide and focusRingOffset dp out of the element, as
// DrawFocusRing draws one around a part of a widget.
const (
	focusRingWidth  = 3
	focusRingOffset = 2
)

// Elevation is the shadow of a surface at a level of the Material 3 elevation scale (0 to 5), as the two lights of the
// specification cast it: a sharp shadow under the edge, and a soft one around, in the colour of the shadows of the theme.
func (k Ctx) Elevation(level int) s.Attr {
	if level <= 0 {
		return s.Of()
	}
	env := k.Env
	l := float32(level)
	return s.Shadow(func() []s.BoxShadow {
		shadow := env.theme.Get().Colors.Shadow
		return []s.BoxShadow{
			{Y: l, Blur: l * 2, Color: shadow.Alpha(0.30)},
			{Y: l * 0.5, Blur: l, Color: shadow.Alpha(0.15)},
		}
	})
}

// ShapePath is the path of a shape of the shape library, in a square: the
// shape fills the unit square of the polygon, which is put at the centre of the
// rectangle with the length of its shorter side and turned by rotation radians.
func ShapePath(cubics []shapes.Cubic, r ui.Rect, rotation float64) *ui.Path {
	side := min(r.W, r.H)
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	sin, cos := math.Sincos(rotation)
	at := func(x, y float64) (float32, float32) {
		x, y = (x-0.5)*float64(side), (y-0.5)*float64(side)
		return cx + float32(x*cos-y*sin), cy + float32(x*sin+y*cos)
	}
	var p ui.Path
	for i, cubic := range cubics {
		if i == 0 {
			p.MoveTo(at(cubic[0], cubic[1]))
		}
		x1, y1 := at(cubic[2], cubic[3])
		x2, y2 := at(cubic[4], cubic[5])
		x3, y3 := at(cubic[6], cubic[7])
		p.CubeTo(x1, y1, x2, y2, x3, y3)
	}
	p.Close()
	return &p
}

// fillShape fills a shape of the shape library inside a rectangle.
func fillShape(p *ui.Painter, cubics []shapes.Cubic, r ui.Rect, rotation float64, col s.Color) {
	if col.A == 0 || r.W <= 0 || r.H <= 0 {
		return
	}
	p.FillPath(ShapePath(cubics, r, rotation), col)
}

// shapeFill fills a shape of the shape library that is drawn again and again in the same box, as in each frame of a motion that moves
// what the shape is on (a rise is a pose, which leaves the box where layout put it, and draws it again in each frame): the path of the
// shape is made as it is first drawn in a box and used again in the frames after it, and made again only where the box is another,
// which a resize or a scroll gives. A path is flattened as it is filled and is not kept by the painter, so that one path may be filled
// in any number of frames. It is what fillShape does, with the path of the box kept.
type shapeFill struct {
	path *ui.Path
	box  ui.Rect
}

// draw fills cubics inside r, upright, in col.
func (f *shapeFill) draw(p *ui.Painter, cubics []shapes.Cubic, r ui.Rect, col s.Color) {
	if col.A == 0 || r.W <= 0 || r.H <= 0 {
		return
	}
	if f.path == nil || f.box != r {
		f.path, f.box = ShapePath(cubics, r, 0), r
	}
	p.FillPath(f.path, col)
}

// Shape is a box of a size that draws a shape of the shape library in a colour of the scheme,
// with what the child builds on top of it, centred.
func Shape(k Ctx, polygon *shapes.Polygon, size float32, col Color, child func()) ui.Element {
	return ShapeRotated(k, polygon.Cubics, size, col, 0, child)
}

// ShapeRotated is Shape for the outline of a polygon or of a morph (its
// cubics), turned by rotation radians.
func ShapeRotated(k Ctx, cubics []shapes.Cubic, size float32, col Color, rotation float64, child func()) ui.Element {
	box := ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center))
	// The colour is that of the theme as the shape paints: a change of the theme paints the window again (Theme.UI).
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		fillShape(p, cubics, r, rotation, k.Now(col))
	})
	if child != nil {
		box.Children(child)
	}
	return box
}
