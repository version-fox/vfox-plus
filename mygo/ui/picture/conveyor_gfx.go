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

package picture

// What the conveyor draws with: the soft solids of camera.go, in forms that make no object of their own in a frame (their paths
// are the scratch of the state of the conveyor, their points arrays of a fixed size), with the materials of the scene on them:
// a face can fade from light to dark as paper, brushed metal and glaze do, and the soft shadows of what stands on the floor are
// nested shapes, which cost no blur.

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// roundedPolyInto is roundedPolygon into path, which it resets: the path of the polygon of pts with its corners rounded by r dp.
func roundedPolyInto(path *ui.Path, pts []point, r float32) *ui.Path {
	path.Reset()
	n := len(pts)
	for i := range n {
		a, b, c := pts[(i+n-1)%n], pts[i], pts[(i+1)%n]
		l1 := float32(math.Hypot(float64(a.x-b.x), float64(a.y-b.y)))
		l2 := float32(math.Hypot(float64(c.x-b.x), float64(c.y-b.y)))
		t1, t2 := min(r/max(l1, 0.01), 0.45), min(r/max(l2, 0.01), 0.45)
		p1 := point{b.x + (a.x-b.x)*t1, b.y + (a.y-b.y)*t1}
		p2 := point{b.x + (c.x-b.x)*t2, b.y + (c.y-b.y)*t2}
		if i == 0 {
			path.MoveTo(p1.x, p1.y)
		} else {
			path.LineTo(p1.x, p1.y)
		}
		path.QuadTo(b.x, b.y, p2.x, p2.y)
	}
	path.Close()
	return path
}

// poly fills the polygon of pts, its corners rounded by r dp.
func (s *conveyorPainter) poly(col style.Color, r float32, pts []point) {
	if col.A == 0 || len(pts) < 3 {
		return
	}
	s.p.FillPath(roundedPolyInto(&s.st.path, pts, r), col)
}

// polyFade fills the polygon of pts with a colour that fades from top to bottom of its bounds.
func (s *conveyorPainter) polyFade(top, bottom style.Color, r float32, pts []point) {
	if (top.A == 0 && bottom.A == 0) || len(pts) < 3 {
		return
	}
	s.p.FillPathGradient(roundedPolyInto(&s.st.path, pts, r), ui.LinearGradient{From: top, To: bottom, Angle: 180})
}

// quad is the parallelogram that has a corner at a, a side to b and a side to d.
func quad(a, b, d point) [4]point {
	return [4]point{a, b, {b.x + d.x - a.x, b.y + d.y - a.y}, d}
}

// face fills the face of a solid whose corners are a, b and d, and c, which follows from them: a parallelogram, with its corners
// rounded by r dp. Where the large things are drawn without masks it is a rectangle that is sheared and turned into place.
func (s *conveyorPainter) face(col style.Color, r float32, a, b, d point) {
	s.faceFade(col, col, r, a, b, d)
}

// faceFade is face in a colour that fades from the side ad of the face to the side bc, which is top to bottom where the face
// stands: the light of its material.
func (s *conveyorPainter) faceFade(top, bottom style.Color, r float32, a, b, d point) {
	if top.A == 0 && bottom.A == 0 {
		return
	}
	// A face that is narrow takes no gradient: it shows none, and costs more with it.
	if top != bottom && math.Hypot(float64(d.x-a.x), float64(d.y-a.y)) < 14 {
		top = mix(top, bottom, 0.5)
		bottom = top
	}
	if maskless(s.p) {
		u, v := point{b.x - a.x, b.y - a.y}, point{d.x - a.x, d.y - a.y}
		w, h := float32(math.Hypot(float64(u.x), float64(u.y))), float32(math.Hypot(float64(v.x), float64(v.y)))
		if w < 0.01 || h < 0.01 {
			return
		}
		m, ok := affine(a, float64(u.x/w), float64(u.y/w), float64(v.x/h), float64(v.y/h))
		if !ok {
			return
		}
		r = min(r, w/2, h/2)
		s.p.Transform(m.Around(0, 0), func() {
			if top == bottom {
				s.p.Fill(ui.Rect{W: w, H: h}, top, r)
				return
			}
			s.p.FillGradient(ui.Rect{W: w, H: h}, ui.LinearGradient{From: top, To: bottom, Angle: 180}, r)
		})
		return
	}
	pts := quad(a, b, d)
	if top == bottom {
		s.poly(top, r, pts[:])
		return
	}
	s.polyFade(top, bottom, r, pts[:])
}

// line draws a straight line of width w from a to b, with round ends, as segment does but without a closure: a bar, turned into
// place.
func (s *conveyorPainter) line(a, b point, w float32, col style.Color) {
	if col.A == 0 || a == b {
		return
	}
	dx, dy := float64(b.x-a.x), float64(b.y-a.y)
	// A line that is level or upright is a fill, which costs the processor a fraction of what a turned one does.
	switch {
	case a.y == b.y:
		s.p.Fill(ui.Rect{X: min(a.x, b.x) - w/2, Y: a.y - w/2, W: float32(math.Abs(dx)) + w, H: w}, col, w/2)
		return
	case a.x == b.x:
		s.p.Fill(ui.Rect{X: a.x - w/2, Y: min(a.y, b.y) - w/2, W: w, H: float32(math.Abs(dy)) + w}, col, w/2)
		return
	}
	length := float32(math.Hypot(dx, dy))
	m := ui.Rotation(float32(math.Atan2(dy, dx) * 180 / math.Pi)).Then(ui.Translation(a.x, a.y))
	s.p.Transform(m.Around(0, 0), func() {
		s.p.Fill(ui.Rect{X: -w / 2, Y: -w / 2, W: length + w, H: w}, col, w/2)
	})
}

// bar fills the bar of width w that goes from a to b, with square ends, turned into place: it takes no mask, and, with no caps, it
// shows no joint where a string of bars is of a colour that is not opaque.
func (s *conveyorPainter) bar(a, b point, w float32, col style.Color) {
	dx, dy := float64(b.x-a.x), float64(b.y-a.y)
	length := float32(math.Hypot(dx, dy))
	if col.A == 0 || length < 0.01 {
		return
	}
	m := ui.Rotation(float32(math.Atan2(dy, dx) * 180 / math.Pi)).Then(ui.Translation(a.x, a.y))
	s.p.Transform(m.Around(0, 0), func() { s.p.Fill(ui.Rect{Y: -w / 2, W: length, H: w}, col, 0) })
}

// stroke draws the polyline pts in width w: as a path where the large things are paths, and as bars where they take no masks,
// where a line that changes in each frame would be a mask of its own in each.
func (s *conveyorPainter) stroke(pts [][2]float32, w float32, col style.Color) {
	if col.A == 0 || len(pts) < 2 {
		return
	}
	if !maskless(s.p) {
		s.p.StrokePolyline(pts, w, col)
		return
	}
	for i := 1; i < len(pts); i++ {
		s.bar(point{pts[i-1][0], pts[i-1][1]}, point{pts[i][0], pts[i][1]}, w, col)
	}
}

// slices fills the quad that has the top edge a to b and the bottom edge d to c, in a colour that goes from top at its top to bottom
// at its bottom, as n bands that are parallelograms: a light that widens as it falls, drawn where the large things take no masks.
func (s *conveyorPainter) slices(a, b, c, d point, top, bottom style.Color, n int) {
	lerp := func(p, q point, t float32) point { return point{p.x + (q.x-p.x)*t, p.y + (q.y-p.y)*t} }
	for i := range n {
		t0, t1 := float32(i)/float32(n), float32(i+1)/float32(n)
		l0, l1, r0, r1 := lerp(a, d, t0), lerp(a, d, t1), lerp(b, c, t0), lerp(b, c, t1)
		// A band is the parallelogram that has the width of the quad at its middle and the mean slant of its two sides, and a
		// little more than its height, so that no seam shows between two.
		slant := point{((l1.x - l0.x) + (r1.x - r0.x)) / 2, ((l1.y - l0.y) + (r1.y - r0.y)) / 2}
		slant = point{slant.x * 1.04, slant.y*1.04 + 0.4}
		tm := (t0 + t1) / 2
		lm, rm := lerp(a, d, tm), lerp(b, c, tm)
		from := point{lm.x - slant.x/2, lm.y - slant.y/2}
		s.face(mix(top, bottom, tm), 0, from, point{rm.x - slant.x/2, rm.y - slant.y/2}, point{from.x + slant.x, from.y + slant.y})
	}
}

// rotFill fills box, turned by angle radians about its middle, its corners rounded by radius: a shape that takes no mask.
func (s *conveyorPainter) rotFill(box ui.Rect, angle float64, radius float32, col style.Color) {
	if col.A == 0 || box.W <= 0 || box.H <= 0 {
		return
	}
	s.rect, s.rectRadius, s.rectColour = box, radius, col
	m := ui.Rotation(float32(math.Mod(angle, twoPi) * 180 / math.Pi))
	s.p.Transform(m.Around(box.X+box.W/2, box.Y+box.H/2), s.boxRun)
}

// star fills a star of size dp across at at, with a point at each corner of squares squares, turned a part of a quarter turn from one
// another, the first at angle: the teeth of a gear, in rounded squares that take no mask.
func (s *conveyorPainter) star(at point, size float32, squares int, angle float64, round float32, col style.Color) {
	side := size * 0.78
	box := ui.Rect{X: at.x - side/2, Y: at.y - side/2, W: side, H: side}
	for k := range squares {
		s.rotFill(box, angle+float64(k)*math.Pi/2/float64(squares), side*round, col)
	}
}

// fillBox is what rotFill draws in the plane that it turned.
func (s *conveyorPainter) fillBox() { s.p.Fill(s.rect, s.rectColour, s.rectRadius) }

// hull8 is the convex hull of the eight corners of a box, in out, which it returns cut to its length: the outline of a solid.
func hull8(all *[8]point, out *[16]point) []point {
	sorted := *all
	for i := 1; i < len(sorted); i++ {
		for j := i; j > 0 && (sorted[j].x < sorted[j-1].x || sorted[j].x == sorted[j-1].x && sorted[j].y < sorted[j-1].y); j-- {
			sorted[j], sorted[j-1] = sorted[j-1], sorted[j]
		}
	}
	cross := func(o, a, b point) float32 { return (a.x-o.x)*(b.y-o.y) - (a.y-o.y)*(b.x-o.x) }
	n := 0
	for _, q := range sorted {
		for n > 1 && cross(out[n-2], out[n-1], q) <= 0 {
			n--
		}
		out[n] = q
		n++
	}
	lower := n + 1
	for i := len(sorted) - 2; i >= 0; i-- {
		q := sorted[i]
		for n >= lower && cross(out[n-2], out[n-1], q) <= 0 {
			n--
		}
		out[n] = q
		n++
	}
	return out[:n-1]
}

// outlineBox fills the outline of a box in an opaque colour where the large things are drawn without masks, as outline (in
// camera.go) does, in forms of a fixed size.
func (s *conveyorPainter) outlineBox(middle point, sides [3]point, r float32, col style.Color) {
	type side struct {
		v          point
		angle, len float64
	}
	var kept [3]side
	n := 0
	for _, v := range sides {
		if v.y < 0 || v.y == 0 && v.x < 0 {
			v = point{-v.x, -v.y}
		}
		if length := math.Hypot(float64(v.x), float64(v.y)); length > 0.01 {
			kept[n] = side{v, math.Atan2(float64(v.y), float64(v.x)), length}
			n++
		}
	}
	if n < 2 {
		return
	}
	ks := kept[:n]
	for i := 1; i < len(ks); i++ {
		for j := i; j > 0 && ks[j].angle < ks[j-1].angle; j-- {
			ks[j], ks[j-1] = ks[j-1], ks[j]
		}
	}
	var turns, cuts [3]float64
	turn, cut := turns[:len(ks)], cuts[:len(ks)]
	for i := range ks[:len(ks)-1] {
		turn[i] = ks[i+1].angle - ks[i].angle
	}
	last := len(ks) - 1
	turn[last] = math.Pi - (ks[last].angle - ks[0].angle)
	radius := float64(r)
	for i := range ks {
		cut[i] = math.Tan(turn[(i+last)%len(ks)]/2) + math.Tan(turn[i]/2)
		if cut[i] > 0 {
			radius = min(radius, 0.9*ks[i].len/cut[i])
		}
	}
	corner := middle
	var inner [3]point
	for i := range ks {
		k := float32(1 - radius*cut[i]/ks[i].len)
		inner[i] = point{ks[i].v.x * k, ks[i].v.y * k}
		corner = point{corner.x - inner[i].x/2, corner.y - inner[i].y/2}
	}
	add := func(a, b point) point { return point{a.x + b.x, a.y + b.y} }
	if n == 2 {
		s.parallelogram(col, corner, inner[0], inner[1])
	} else {
		second := add(corner, inner[1])
		s.parallelogram(col, corner, inner[0], inner[1])
		s.parallelogram(col, second, inner[0], inner[2])
		s.parallelogram(col, corner, inner[1], inner[2])
		s.line(second, corner, 1.5, col)
		s.line(second, add(second, inner[0]), 1.5, col)
		s.line(second, add(second, inner[2]), 1.5, col)
	}
	if width := float32(2 * radius); width >= 0.5 {
		at := corner
		for _, sign := range [2]float32{1, -1} {
			for _, v := range inner[:n] {
				next := point{at.x + sign*v.x, at.y + sign*v.y}
				s.line(at, next, width, col)
				at = next
			}
		}
	}
}

// parallelogram fills the parallelogram that has a corner at o and the sides u and v from there, as a rectangle that is sheared and
// turned into place.
func (s *conveyorPainter) parallelogram(col style.Color, o, u, v point) {
	w, h := float32(math.Hypot(float64(u.x), float64(u.y))), float32(math.Hypot(float64(v.x), float64(v.y)))
	if col.A == 0 || w < 0.01 || h < 0.01 {
		return
	}
	m, ok := affine(o, float64(u.x/w), float64(u.y/w), float64(v.x/h), float64(v.y/h))
	if !ok {
		return
	}
	s.p.Transform(m.Around(0, 0), func() { s.p.Fill(ui.Rect{W: w, H: h}, col, 0) })
}

// gloss is what makes a face a material: how much lighter its top is than its colour and how much darker its bottom is, from 0
// (a flat face) to 1.
type gloss struct{ up, down float32 }

// slab is a box of the world, as solid is, with the material of its faces: the faces of a solid are flat, those of a slab fade.
type slab struct {
	solid
	// front fades the faces that stand, and top the face that lies.
	front, top gloss
}

func (s *conveyorPainter) slab(b slab) {
	c, p := s.cam, s.p
	xs := [2]float64{b.x - b.w/2, b.x + b.w/2}
	ys := [2]float64{b.y, b.y + b.h}
	zs := [2]float64{b.z - b.d/2, b.z + b.d/2}
	var q [2][2][2]point
	var all [8]point
	n := 0
	for i := range 2 {
		for j := range 2 {
			lean := 0.0
			if j == 1 {
				lean = b.lean
			}
			for k := range 2 {
				q[i][j][k] = c.at(xs[i]+lean, ys[j], zs[k])
				all[n] = q[i][j][k]
				n++
			}
		}
	}
	radius := b.radius * c.scale / 60
	// A box that is thin shows little of its faces: its outline in the colour of its front, and the light on its top.
	if thin := min(b.h, b.d, b.w); float32(thin)*c.scale < 12 && !maskless(p) {
		var buf [16]point
		s.poly(shade(b.colour, 0.06), radius, hull8(&all, &buf))
		if c.sees(0, 1, 0) && !b.open {
			s.face(shade(b.colour, -0.16-b.top.up), radius*0.7, q[0][1][1], q[1][1][1], q[0][1][0])
		}
		return
	}
	if under := shade(b.colour, 0.2); under.A == 255 && maskless(p) {
		middle := c.at(b.x+b.lean/2, b.y+b.h/2, b.z)
		side := func(x, y, z float64) point {
			end := c.at(b.x+b.lean/2+x, b.y+b.h/2+y, b.z+z)
			return point{end.x - middle.x, end.y - middle.y}
		}
		s.outlineBox(middle, [3]point{side(b.w, 0, 0), side(b.lean, b.h, 0), side(0, 0, b.d)}, radius, under)
	} else {
		var buf [16]point
		s.poly(under, radius, hull8(&all, &buf))
	}
	type faceOf struct {
		nx, ny, nz float64
		a, b, d    point
		shade      float32
	}
	faces := [5]faceOf{
		{0, 0, -1, q[0][1][0], q[1][1][0], q[0][0][0], 0},
		{0, 0, 1, q[1][1][1], q[0][1][1], q[1][0][1], 0},
		{-1, 0, 0, q[0][1][1], q[0][1][0], q[0][0][1], 0.14},
		{1, 0, 0, q[1][1][0], q[1][1][1], q[1][0][0], 0.14},
		{0, 1, 0, q[0][1][1], q[1][1][1], q[0][1][0], -0.22},
	}
	for _, f := range faces {
		if f.ny == 1 && b.open || !c.sees(f.nx, f.ny, f.nz) {
			continue
		}
		look := b.front
		if f.ny == 1 {
			look = b.top
		}
		base := shade(b.colour, f.shade)
		if look == (gloss{}) {
			s.face(base, radius*0.7, f.a, f.b, f.d)
			continue
		}
		s.faceFade(shade(base, -look.up), shade(base, look.down), radius*0.7, f.a, f.b, f.d)
	}
}

// ground is the rectangle of the screen around an ellipse of the floor of the world, rx by rz units, centred at (x, y, z): the
// ellipse as the view takes it, in the shape of its bounds.
func (c camera) ground(x, y, z, rx, rz float64) ui.Rect {
	at := c.at(x, y, z)
	ex := math.Hypot(rx*c.cosY, rz*c.sinY) * float64(c.scale)
	ey := math.Hypot(rx*c.sinY, rz*c.cosY) * c.sinP * float64(c.scale)
	return ui.Rect{X: at.x - float32(ex), Y: at.y - float32(ey), W: float32(2 * ex), H: float32(2 * ey)}
}

// soft fills r with a pill that fades out towards its edge, in layers of the colour, each smaller than the one before and none
// blurred: a soft shadow that costs a fill for each layer. grow is how far, in dp, the outermost layer goes beyond r.
func (s *conveyorPainter) soft(r ui.Rect, col style.Color, grow float32, layers int) {
	if col.A == 0 || r.W <= 0 || r.H <= 0 {
		return
	}
	if col.R == 0 && col.G == 0 && col.B == 0 && !s.theme.Dark {
		// A shadow on a light room is darker than on a dark one, which hides it.
		col = col.Alpha(1.5)
	}
	each := float32(1) - float32(math.Pow(float64(1-float32(col.A)/255), 1/float64(layers)))
	for i := range layers {
		k := grow * (1 - float32(i)/float32(layers))
		box := ui.Rect{X: r.X - k, Y: r.Y - k*0.6, W: r.W + 2*k, H: r.H + 1.2*k}
		s.p.Fill(box, col.Alpha(each), min(box.W, box.H)/2)
	}
}

// dot fills a disc of radius r at p.
func (s *conveyorPainter) dot(at point, r float32, col style.Color) {
	if col.A == 0 || r <= 0 {
		return
	}
	s.p.Fill(ui.Rect{X: at.x - r, Y: at.y - r, W: 2 * r, H: 2 * r}, col, r)
}

// glow lights the air around at with a halo of the colour, radius dp wide: a shadow without an offset around a point.
func (s *conveyorPainter) glow(at point, radius float32, col style.Color) {
	if col.A == 0 || radius <= 0 {
		return
	}
	// The shadow is painted outside the box only: the middle that it leaves takes the colour at the strength that it has at the edge.
	s.p.Fill(ui.Rect{X: at.x - radius*0.18, Y: at.y - radius*0.18, W: radius * 0.36, H: radius * 0.36}, col.Alpha(0.6), radius*0.18)
	s.p.Shadow(ui.Rect{X: at.x - radius*0.18, Y: at.y - radius*0.18, W: radius * 0.36, H: radius * 0.36}, radius*0.18, 0, 0, radius*0.8, radius*0.12, col)
}

// shape fills a shape of the library of Material 3, size dp wide and centred at at, turned by rotation radians as it is drawn, so
// that its mask is the same however it turns: it draws with the path that the state of the conveyor keeps.
func (s *conveyorPainter) shape(cubics []shapes.Cubic, at point, size float32, rotation float64, col style.Color) {
	s.shapeXf(cubics, at, size, rotation, 1, 1, col, col)
}

// shapeXf is shape, scaled by sx across and sy down before it is turned, and in a colour that fades from top to bottom of it where
// the two differ.
func (s *conveyorPainter) shapeXf(cubics []shapes.Cubic, at point, size float32, rotation float64, sx, sy float32, top, bottom style.Color) {
	if (top.A == 0 && bottom.A == 0) || size <= 0 {
		return
	}
	// The path is made at the origin, at a size of a whole number of dp, and a transform grows it, turns it and puts it in its place:
	// a path that moves or grows is a mask of the atlas of its own in each frame, and one that a transform moves is the same mask.
	base := max(float32(math.Round(float64(size))), 1)
	kit.AppendShape(&s.st.scrap, cubics, ui.Rect{W: base, H: base}, 0, 1)
	s.top, s.bot = top, bottom
	k := size / base
	m := ui.Translation(-base/2, -base/2).Then(ui.Scaling(sx*k, sy*k)).
		Then(ui.Rotation(float32(math.Mod(rotation, twoPi) * 180 / math.Pi))).Then(ui.Translation(at.x, at.y))
	s.p.Transform(m.Around(0, 0), s.shapeRun)
}

// iconTurned draws the icon name centred at at, size dp across at its full size, grown by scale about at: the icon is the mask of
// its full size (an icon takes a mask of the glyph atlas for each size that it is drawn at), and a transform shrinks it into the size
// that it has on its way in. Where it is at its size there is no transform, and no closure.
func (s *conveyorPainter) iconTurned(name string, at point, size, scale float32, col style.Color) {
	if scale > 0.999 && scale < 1.001 {
		icon(s.p, name, at.x, at.y, size, col)
		return
	}
	if scale <= 0.01 {
		return
	}
	s.iconName, s.iconAt, s.iconSize, s.iconColour = name, at, size, col
	s.p.Transform(ui.Scaling(scale, scale).Around(at.x, at.y), s.iconRun)
}

// fillIcon is what iconRun runs: the icon that iconTurned set, at its full size.
func (s *conveyorPainter) fillIcon() {
	icon(s.p, s.iconName, s.iconAt.x, s.iconAt.y, s.iconSize, s.iconColour)
}

// fillScrap fills the shape that is in the scratch path, in the colours that shapeXf set.
func (s *conveyorPainter) fillScrap() {
	if s.top == s.bot {
		s.p.FillPath(&s.st.scrap, s.top)
		return
	}
	s.p.FillPathGradient(&s.st.scrap, ui.LinearGradient{From: s.top, To: s.bot, Angle: 180})
}

// touchLight is the light of the pointer over the picture: a soft glow where it is, which lights what is near it, as far as the
// pointer is over the picture.
func (s *conveyorPainter) touchLight() {
	if !detail("touch") {
		return
	}
	n := &s.st.n
	if n.pres < 0.01 {
		if n.attn > 0.01 {
			s.glow(s.cam.at(n.x, beltY+0.5, 0), 80, s.warm().Alpha(0.14*float32(n.attn)))
		}
		return
	}
	s.glow(n.gaze, 54, s.warm().Alpha(0.2*float32(n.pres)))
}

// vband fills r with a colour that goes from top at its top edge to bottom at its bottom edge, in bands of one colour that are a level
// of the colour apart, which is what a gradient of 8 bits shows, and which costs the processor a fill of one colour for each band,
// not a colour for each pixel.
func (s *conveyorPainter) vband(r ui.Rect, top, bottom style.Color) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	apart := max(absDiff(top.R, bottom.R), absDiff(top.G, bottom.G), absDiff(top.B, bottom.B), absDiff(top.A, bottom.A))
	steps := min(max(int(apart), 1), int(r.H/2)+1)
	steps = min(steps, 40)
	for i := range steps {
		y0 := r.Y + r.H*float32(i)/float32(steps)
		y1 := r.Y + r.H*float32(i+1)/float32(steps)
		if i < steps-1 {
			y1 += 0.5
		}
		s.p.Fill(ui.Rect{X: r.X, Y: y0, W: r.W, H: y1 - y0}, mix(top, bottom, (float32(i)+0.5)/float32(steps)), 0)
	}
}

func absDiff(a, b uint8) uint8 {
	if a > b {
		return a - b
	}
	return b - a
}

// column draws a box that stands upright, such as a post or a leg, with fills that take no mask: its outline as a rounded rectangle,
// a line of light along its left and a shade over the side that it shows. It is slab for a box whose faces are too narrow to show
// more, in three fills instead of four paths.
func (s *conveyorPainter) column(b slab) {
	c, p := s.cam, s.p
	xs := [2]float64{b.x - b.w/2, b.x + b.w/2}
	zs := [2]float64{b.z - b.d/2, b.z + b.d/2}
	left, right := float32(math.Inf(1)), float32(math.Inf(-1))
	bottom, top := float32(math.Inf(-1)), float32(math.Inf(1))
	for _, x := range xs {
		for _, z := range zs {
			low, high := c.at(x, b.y, z), c.at(x, b.y+b.h, z)
			left, right = min(left, low.x), max(right, low.x)
			bottom, top = max(bottom, low.y), min(top, high.y)
		}
	}
	r := ui.Rect{X: left, Y: top, W: right - left, H: bottom - top}
	radius := min(b.radius*c.scale/60, r.W/2)
	p.Fill(r, b.colour, radius)
	if b.front == (gloss{}) {
		return
	}
	// The side that the view shows, which is the left or the right face, takes the shade.
	frontLeft, frontRight := c.at(xs[0], b.y, zs[0]).x, c.at(xs[1], b.y, zs[0]).x
	inset := radius * 0.6
	if frontRight-frontLeft < r.W {
		// The front face is narrower than the box: the rest is the side.
		var side ui.Rect
		if c.sinY < 0 {
			side = ui.Rect{X: left, Y: top + inset, W: frontLeft - left, H: r.H - 2*inset}
		} else {
			side = ui.Rect{X: frontRight, Y: top + inset, W: right - frontRight, H: r.H - 2*inset}
		}
		p.Fill(side, black.Alpha(0.2*b.front.down*2), 0)
	}
	p.Fill(ui.Rect{X: frontLeft + 1, Y: top + inset, W: min(1.6, r.W/4), H: r.H - 2*inset}, white.Alpha(0.5*b.front.up*2), 0)
}
