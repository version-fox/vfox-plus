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

// The cloth of the loom (loom.go): the stripes with their threads, the folds that it hangs in, its edges, and what became of each
// task in its stripe. The cloth is one piece that spans the width of the picture: the warp runs through it from the beam, and a
// thread of the weft crosses it at every pick, with light on the one and shade under the other, so that it reads as cloth and not as
// a chart; the folds are strips of light and shade a few dp wide, in three pieces each so that they lean with the pointer.

import (
	"math"

	"github.com/egoist/mygo/style"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// The places of the end of what failed and of what was cancelled in a stripe, as shares of its length, by what the task does: where
// the thread broke, and where it was cut. They are the places of a picture and say nothing of how far a task had come.
var (
	snapAt = [4]float32{0.56, 0.4, 0.62, 0.5}
	cutAt  = [4]float32{0.44, 0.55, 0.36, 0.5}
)

// snapGap is how wide in dp the break of a stripe is.
const snapGap = 34

// rowY is where the cell of stripe i begins.
func (sc *loomScene) rowY(i int) float32 { return sc.hangY + float32(i)*rowHeight }

// heightOf is how high stripe i is, as a share of a whole one: that of the stripe that is shown is on its spring.
func (sc *loomScene) heightOf(i int) float32 {
	if sc.rows[i].shown {
		return clamp32(sc.grow, 0, 1.2)
	}
	return sc.rows[i].h
}

// shakeOf is how far the failure of a task shakes its stripe.
func (sc *loomScene) shakeOf(rw *loomRow) float32 {
	if rw.shown {
		return sc.shake
	}
	return 0
}

// cloth draws the cloth: the stripes, the threads that it is woven of, the folds, the edges, and the stories of the stripes.
func (sc *loomScene) cloth() {
	sc.p.Fill(loomRect(sc.x0, sc.hangY, sc.cw, sc.fellY-sc.hangY), sc.ink.hollow, 0)
	for i := range sc.rowsN {
		sc.body(i)
	}
	sc.emblem()
	sc.texture()
	sc.folds()
	sc.hem()
	sc.selvedge()
	for i := range sc.rowsN {
		sc.story(i)
	}
	for i := range sc.rowsN {
		sc.tab(i)
	}
}

// body weaves the body of stripe i: the cloth of no task in a tone of its own; of a task, its colour, whole, or as far as its end
// says, with the weft that the shuttle has laid just now where it runs.
func (sc *loomScene) body(i int) {
	p, ink := sc.p, &sc.ink
	rw := &sc.rows[i]
	y0 := sc.rowY(i)
	if !rw.known {
		p.Fill(loomRect(sc.x0, y0+1, sc.cw, rowHeight-2), ink.stripe[i%len(ink.stripe)], 0)
		p.Fill(loomRect(sc.x0, y0+1, sc.cw, 1.4), white.Alpha(0.14), 0)
		p.Fill(loomRect(sc.x0, y0+rowHeight-2.4, sc.cw, 1.4), black.Alpha(0.1), 0)
		sc.motif(i, y0)
		return
	}
	bh := (rowHeight - 2) * sc.heightOf(i)
	if bh < 1 {
		return
	}
	top := y0 + rowHeight/2 - bh/2
	shake := sc.shakeOf(rw)
	x, w := sc.x0+shake, sc.cw
	radius := min(3, bh/2)
	switch rw.parcel.Status {
	case scene.StatusRunning:
		sc.laying(rw, top, bh)
		return
	case scene.StatusFailed:
		at := w * snapAt[rw.op]
		sc.whole(rw, x, top, at, bh, radius)
		slot := loomRect(x+at+snapGap, top, w-at-snapGap, bh)
		p.Fill(slot, mix(ink.ground, sc.cs.Error, 0.1), radius)
		p.Border(slot, sc.cs.Error.Alpha(0.38), 1, radius)
		return
	case scene.StatusCancelled:
		at := w * cutAt[rw.op]
		sc.whole(rw, x, top, at, bh, radius)
		slot := loomRect(x+at+8, top, w-at-8, bh)
		p.Fill(slot, ink.hollow, radius)
		p.Border(slot, sc.cs.OutlineVariant.Alpha(0.5), 1, radius)
		return
	case scene.StatusQueued:
		return
	}
	sc.whole(rw, x, top, w, bh, radius)
}

// motif weaves a pattern into stripe i of the cloth that was woven before, by its place: pinstripes, a checker, dots, a zigzag and a
// plain one with two lines. They are of the cloth, and of no plugin.
func (sc *loomScene) motif(i int, y0 float32) {
	if !sc.has(detailMotif) {
		return
	}
	p, ink := sc.p, &sc.ink
	tone := ink.stripe[i%len(ink.stripe)]
	dark, light := shade(tone, 0.14), mix(tone, white, 0.45)
	x0, cw := sc.x0, sc.cw
	switch i % 5 {
	case 0:
		for k := 0; float32(k)*10 < cw-8; k++ {
			p.Fill(loomRect(x0+5+float32(k)*10, y0+5, 1.8, rowHeight-10), ink.motif[k%3], 0)
		}
	case 1:
		for k := range int(cw / 6) {
			y := y0 + 7
			if k&1 == 1 {
				y += 6
			}
			p.Fill(loomRect(x0+float32(k)*6, y, 6, 6), dark, 0)
		}
	case 2:
		for k := 0; float32(k)*14 < cw-12; k++ {
			p.Fill(loomRect(x0+7+float32(k)*14, y0+rowHeight/2-2.4, 4.8, 4.8), light, 2.4)
		}
	case 3:
		for k := range int(cw / 8) {
			rise := float32(k % 8)
			if rise > 4 {
				rise = 8 - rise
			}
			p.Fill(loomRect(x0+float32(k)*8, y0+6+rise*2.6, 8, 3), dark, 0)
		}
	default:
		p.Fill(loomRect(x0, y0+rowHeight/3-0.8, cw, 1.6), dark, 0)
		p.Fill(loomRect(x0, y0+2*rowHeight/3-0.8, cw, 1.6), light, 0)
	}
}

// whole weaves a piece of a stripe, w long from x, in the colour of its task, with the light along its upper edge and the shade along
// its lower: the ribbon of three colours where all the plugins are updated.
func (sc *loomScene) whole(rw *loomRow, x, top, w, bh, radius float32) {
	p := sc.p
	if rw.op == opUpdateAll && rw.parcel.Status == scene.StatusSucceeded {
		sc.ribbon(x, top, w, bh)
	} else {
		p.Fill(loomRect(x, top, w, bh), rw.tone, radius)
	}
	if bh > 4 {
		p.Fill(loomRect(x+radius/2, top, w-radius, 1.6), rw.light.Alpha(0.6), 0)
		p.Fill(loomRect(x+radius/2, top+bh-1.8, w-radius, 1.8), rw.dark.Alpha(0.5), 0)
	}
}

// ribbon weaves a piece of three colours, in turn, which is what a stripe of all the plugins is.
func (sc *loomScene) ribbon(x, top, w, bh float32) {
	cs := sc.cs
	tones := [3]style.Color{cs.Primary, cs.Secondary, cs.Tertiary}
	ground := cs.SurfaceContainerHighest
	const piece = 36
	for k := 0; float32(k)*piece < w; k++ {
		at := float32(k) * piece
		sc.p.Fill(loomRect(x+at, top, min(piece, w-at)+0.6, bh), mix(ground, tones[k%3], 0.8), 0)
	}
}

// laying weaves the stripe that a task is working on, which says no more than that it works: a task that adds or updates all lays
// weft with the shuttle, which leaves a trail of it that fades behind (the cloth is bare where it is not); one that removes lets the
// stripe come undone, with holes that open and close in it; one that updates sweeps the new colour over the old.
func (sc *loomScene) laying(rw *loomRow, top, bh float32) {
	p, e := sc.p, sc.e
	x, w := sc.x0+sc.shake, sc.cw
	radius := min(3, bh/2)
	switch rw.op {
	case opRemove:
		sc.whole(rw, x, top, w, bh, radius)
		// The holes, which open as the stripe comes undone: a bare piece of warp, each on a phase of its own.
		if !sc.has(detailFray) {
			return
		}
		for k := range 11 {
			hx := x + (0.04+0.9*loomHash(k, 31))*w
			open := clamp32(0.5+0.9*loomSine(sc.phase, 0.21+0.04*float64(k%4), float64(k)*2.1), 0, 1) * e
			p.Fill(loomRect(hx, top, 6+14*loomHash(k, 32), bh), sc.ink.hollow.Alpha(open), 0)
		}
	case opUpdate:
		p.Fill(loomRect(x, top, w, bh), rw.pale, radius)
		if !sc.has(detailSweep) {
			return
		}
		// The new colour, in a band that sweeps over the old and begins again: its edge is soft, in steps.
		band := w * 0.3
		head := x + (w+band)*float32(math.Mod(sc.phase*0.36, 1))
		for k, share := range [4]float32{1, 0.75, 0.5, 0.25} {
			left, right := max(head-band*share, x), min(head, x+w)
			if right > left {
				p.Fill(loomRect(left, top, right-left, bh), rw.tone.Alpha(0.34+0.07*float32(k)), 0)
			}
		}
	default:
		p.Fill(loomRect(x, top, w, bh), rw.pale, radius)
		// The threads of the warp that are not woven over yet, in the colour that the weft will be.
		for c := 0; c < sc.cols; c += 2 {
			p.Fill(loomRect(x+float32(c)*threadPitch+1, top+1, 1.2, bh-2), rw.tone.Alpha(0.32), 0)
		}
		if !sc.has(detailTrail) {
			return
		}
		// The weft that the shuttle has laid, behind it, which fades with the distance: in the colours of all the plugins where they
		// are all updated.
		head := x + sc.pos*w
		const pieces = 14
		reach := w * 0.4
		cs := sc.cs
		tones := [3]style.Color{cs.Primary, cs.Secondary, cs.Tertiary}
		for k := range pieces {
			u0, u1 := float32(k)/pieces, float32(k+1)/pieces
			left, right := head-sc.dir*reach*u1, head-sc.dir*reach*u0
			if left > right {
				left, right = right, left
			}
			left, right = max(left, x), min(right, x+w)
			if right <= left {
				continue
			}
			tone := rw.tone
			if rw.op == opUpdateAll {
				tone = mix(cs.SurfaceContainerHighest, tones[k%3], 0.95)
			}
			a := 0.95 * float32(math.Pow(float64(1-u0), 1.4))
			p.Fill(loomRect(left, top, right-left, bh), tone.Alpha(a), 0)
			p.Fill(loomRect(left, top, right-left, 1.4), rw.light.Alpha(a*0.6), 0)
		}
	}
}

// texture weaves the threads into the cloth: the warp that runs through it, light and dark in turn and each of a strength of its
// own, the picks of the weft across every stripe, as a light thread over a dark one, and the slubs, the short places where a thread
// is thicker, which keep the weave from reading as a grid.
func (sc *loomScene) texture() {
	if !sc.has(detailTexture) {
		return
	}
	p, ink := sc.p, &sc.ink
	top, height := sc.hangY, sc.fellY-sc.hangY
	light, dark := float32(0.17), float32(0.12)
	if !ink.bright {
		light, dark = 0.1, 0.17
	}
	for c := range sc.cols {
		x := sc.x0 + float32(c)*threadPitch
		h := loomHash(c, 11)
		if h > 0.88 {
			// A thread that is finer than the rest, which the light does not catch.
			continue
		}
		k := 0.3 + 0.7*h/0.88
		if c&1 == 0 {
			p.Fill(loomRect(x+0.6, top, 1.3, height), ink.thread.Alpha(light*k), 0)
		} else {
			p.Fill(loomRect(x+1.9, top, 1.3, height), ink.shadow.Alpha(dark*k), 0)
		}
	}
	for i := range sc.rowsN {
		rw := &sc.rows[i]
		y0, span := sc.rowY(i), float32(rowHeight)
		if rw.known {
			bh := (rowHeight - 2) * sc.heightOf(i)
			y0, span = y0+rowHeight/2-bh/2, bh
			if bh < 8 {
				continue
			}
		}
		for k := 1; k <= 3; k++ {
			y := y0 + float32(k)*span/4 + (loomHash(i*3+k, 12)-0.5)*1.4
			a := 0.6 + 0.4*loomHash(i*3+k, 13)
			p.Fill(loomRect(sc.x0, y-0.9, sc.cw, 0.9), ink.thread.Alpha(light*0.8*a), 0)
			p.Fill(loomRect(sc.x0, y, sc.cw, 0.9), ink.shadow.Alpha(dark*0.7*a), 0)
		}
	}
	for k := range 90 {
		x := sc.x0 + loomHash(k, 21)*(sc.cw-24)
		y := top + loomHash(k, 22)*(height-2)
		col := ink.thread.Alpha(light * 1.5)
		if k&1 == 1 {
			col = ink.shadow.Alpha(dark * 1.6)
		}
		if k%5 == 4 {
			// A slub that runs up the cloth, along a thread of the warp.
			p.Fill(loomRect(x, y, 1.2, 4+9*loomHash(k, 24)), col, 0.6)
			continue
		}
		p.Fill(loomRect(x, y, 5+16*loomHash(k, 23), 1.2), col, 0.6)
	}
}

// loomDrape is how much light a fold of the cloth throws at u, from 0 at its left edge to 1 at its right, from -1 (in shade) to 1: two
// waves, whose crests the lamp, which is on the right, lights.
func loomDrape(u float32) float32 {
	return 0.7*float32(math.Sin(2*math.Pi*float64(3.1*u+0.15))) + 0.3*float32(math.Sin(2*math.Pi*float64(7.3*u+0.6)))
}

// folds are the folds that the cloth hangs in: strips of light and shade down it, each in three pieces that lean at their lower
// ends as the loose warp does, so that the cloth bends with the pointer and the breeze.
func (sc *loomScene) folds() {
	if !sc.has(detailFolds) {
		return
	}
	p, ink := sc.p, &sc.ink
	const strip = 5
	n := int(sc.cw / strip)
	h := (sc.fellY - sc.hangY) / 3
	light, dark := float32(0.11), float32(0.07)
	if !ink.bright {
		light, dark = 0.06, 0.15
	}
	for j := range n {
		x := sc.x0 + float32(j)*strip
		l := loomDrape((float32(j) + 0.5) / float32(n))
		if l > -0.06 && l < 0.06 {
			continue
		}
		col, a := ink.thread, light*l
		if l < 0 {
			col, a = ink.shadow, -dark*l
		}
		lean := sc.sway(j/18, x) * 0.16
		for seg := range 3 {
			k := float32(seg) / 2
			p.Fill(loomRect(x+lean*k*k, sc.hangY+float32(seg)*h, strip+0.5, h+0.5), col.Alpha(a*(0.8+0.2*k)), 0)
		}
	}
}

// emblem is the label that is stitched to a cloth with no task in it, the cloth of the plugins with none of them yet: a patch of the
// surface, with the plugin on it and its stitches round it.
func (sc *loomScene) emblem() {
	if sc.f.has || !sc.has(detailEmblem) {
		return
	}
	p, cs := sc.p, sc.cs
	cx, cy := sc.x0+sc.cw/2, (sc.hangY+sc.fellY)/2
	const w, h = 96, 66
	box := loomRect(cx-w/2, cy-h/2, w, h)
	p.Shadow(box, 12, 0, 3, 8, 0, black.Alpha(0.22))
	p.Fill(box, cs.SurfaceContainerHigh, 12)
	stitch := cs.Outline.Alpha(0.7)
	for k := 0; k < 8; k++ {
		x := box.X + 9 + float32(k)*10
		p.Fill(loomRect(x, box.Y+5, 6, 1.4), stitch, 0.7)
		p.Fill(loomRect(x, box.Y+h-6.4, 6, 1.4), stitch, 0.7)
	}
	for k := 0; k < 5; k++ {
		y := box.Y + 10 + float32(k)*10
		p.Fill(loomRect(box.X+5, y, 1.4, 6), stitch, 0.7)
		p.Fill(loomRect(box.X+w-6.4, y, 1.4, 6), stitch, 0.7)
	}
	icon(p, "plugins", cx, cy, 34, cs.Primary)
}

// hem is the hem under the beam, where the cloth is stitched to it: a band of the dark of the wood, with the stitches along it.
func (sc *loomScene) hem() {
	if !sc.has(detailHem) {
		return
	}
	p, ink := sc.p, &sc.ink
	p.Fill(loomRect(sc.x0, sc.hangY, sc.cw, 5), ink.woodDark.Alpha(0.34), 0)
	for k := 0; float32(k)*9 < sc.cw-8; k++ {
		p.Fill(loomRect(sc.x0+4+float32(k)*9, sc.hangY+1.6, 4.5, 1.4), ink.thread.Alpha(0.45), 0.7)
	}
}

// selvedge is the edge of the cloth, on both sides: a border woven closer, in light and dark dashes, with a loop of the weft at the
// end of each stripe that is whole.
func (sc *loomScene) selvedge() {
	if !sc.has(detailSelvedge) {
		return
	}
	p, ink := sc.p, &sc.ink
	top, h := sc.hangY, sc.fellY-sc.hangY
	edge := ink.woodDark.Alpha(0.5)
	const border = 3.5
	p.Fill(loomRect(sc.x0-border, top, 1.4, h), edge, 0)
	p.Fill(loomRect(sc.xEnd+border-1.4, top, 1.4, h), edge, 0)
	for k := 0; float32(k)*5 < h; k++ {
		y := top + float32(k)*5
		col := ink.thread.Alpha(0.2)
		if k&1 == 1 {
			col = ink.shadow.Alpha(0.2)
		}
		p.Fill(loomRect(sc.x0-border+1.4, y, border-1.4, 5), col, 0)
		p.Fill(loomRect(sc.xEnd, y, border-1.4, 5), col, 0)
	}
	for i := range sc.rowsN {
		rw := &sc.rows[i]
		bh := (rowHeight - 2) * sc.heightOf(i)
		if !rw.known || bh < 6 {
			continue
		}
		yc := sc.rowY(i) + rowHeight/2
		p.Fill(loomRect(sc.x0-border-1.6, yc-bh/3, 3.5, bh*2/3), rw.dark, 1.75)
		if rw.parcel.Status == scene.StatusSucceeded || rw.parcel.Status == scene.StatusRunning && rw.op == opRemove {
			p.Fill(loomRect(sc.xEnd+border-1.9, yc-bh/3, 3.5, bh*2/3), rw.dark, 1.75)
		}
	}
}

// story draws what a task is doing, or did, in its stripe, and the light that passes over every stripe where all the plugins are
// updated.
func (sc *loomScene) story(i int) {
	rw := &sc.rows[i]
	if sc.f.running && sc.rows[sc.rowsN-1].op == opUpdateAll {
		sc.shimmer(i)
	}
	if !rw.known {
		return
	}
	switch rw.parcel.Status {
	case scene.StatusRunning:
		if rw.op == opRemove {
			sc.unravel(i, rw)
		}
	case scene.StatusFailed:
		sc.snapped(i, rw)
	case scene.StatusCancelled:
		sc.cut(i, rw)
	case scene.StatusSucceeded:
		sc.finished(i, rw)
	case scene.StatusQueued:
		sc.waiting(i, rw)
	}
}

// shimmer is the light that passes over the stripes one after the other, from the first to the last and again, where all the
// plugins are updated: no stripe is named by it, and none is counted.
func (sc *loomScene) shimmer(i int) {
	if !sc.has(detailShimmer) {
		return
	}
	p := sc.p
	head := float32(math.Mod(sc.phase*0.3, 1))*float32(sc.rowsN+2) - 1
	lit := loomBell(float32(math.Abs(float64(float32(i)-head))), 1.6) * sc.e
	if lit < 0.02 {
		return
	}
	y0 := sc.rowY(i)
	p.Fill(loomRect(sc.x0, y0+1, sc.cw, rowHeight-2), white.Alpha(0.22*lit), 0)
	// A glint that runs along the stripe that is lit.
	at := sc.x0 + sc.cw*float32(math.Mod(sc.phase*0.9+float64(i)*0.23, 1))
	p.Fill(loomRect(at-14, y0+1, 28, rowHeight-2), white.Alpha(0.3*lit), 0)
	p.Fill(loomRect(at-5, y0+1, 10, rowHeight-2), white.Alpha(0.3*lit), 0)
}

// unravel is a stripe that comes undone: the ends of the weft hang loose from its lower edge and sway, and fibres fall from it, each
// on its own path, which leave the cloth and fade.
func (sc *loomScene) unravel(i int, rw *loomRow) {
	p, e := sc.p, sc.e
	bh := (rowHeight - 2) * sc.heightOf(i)
	yb := sc.rowY(i) + rowHeight/2 + bh/2
	if sc.has(detailFray) {
		for c := 0; c < sc.cols; c += 3 {
			n := 3 + 11*loomHash(c, 41)*(0.6+0.4*loomSine(sc.phase, 0.3, float64(c)))
			sway := loomSine(sc.phase, 0.5+0.2*float64(loomHash(c, 42)), float64(c)) * 1.6 * e
			p.Fill(loomRect(sc.x0+float32(c)*threadPitch+sway*0.4+sc.shake, yb-1, 1.1, n), rw.tone, 0.55)
		}
	}
	if !sc.has(detailFibres) || e <= 0 {
		return
	}
	fall := sc.tieY - yb
	for k := range 24 {
		u := float32(math.Mod(sc.phase*0.42+float64(loomHash(k, 51)), 1))
		x := sc.x0 + loomHash(k, 52)*sc.cw + 7*float32(math.Sin(float64(u)*6+float64(k)))*e
		a := (1 - u) * 0.85 * e
		p.Fill(loomRect(x, yb+u*fall*0.7, 1.2, 4+4*loomHash(k, 53)), rw.light.Alpha(a), 0.6)
	}
}

// snapped is where a stripe broke: the end of the weft frays, a thread hangs from the break with a knot at its end, and the marker
// of the error is in the gap, which grows on the spring of the failure.
func (sc *loomScene) snapped(i int, rw *loomRow) {
	p, cs, e := sc.p, sc.cs, sc.e
	bh := (rowHeight - 2) * sc.heightOf(i)
	yc := sc.rowY(i) + rowHeight/2
	x := sc.x0 + sc.cw*snapAt[rw.op] + sc.shakeOf(rw)
	if sc.has(detailFray) {
		// The wisps of the end of the weft, which stir as the picture is awake.
		for k := range 3 {
			sway := loomSine(sc.phase, 0.9+0.2*float64(k), float64(k)*1.7) * 1.6 * e
			p.Fill(loomRect(x-2.5+float32(k)*2.2+sway, yc+bh/2-1, 1.1, 6+float32(k)*2.5), rw.light, 0.55)
		}
		// The thread that snapped hangs below the stripe, with its knot.
		hang := loomSine(sc.phase, 0.6, 0.6) * 1.8 * e
		p.Fill(loomRect(x+3+hang*0.4, yc+bh/2, 1.3, 8), rw.tone, 0.65)
		p.Fill(loomRect(x+3+hang, yc+bh/2+8, 1.3, 7), rw.tone, 0.65)
		p.Fill(loomRect(x+1.8+hang, yc+bh/2+14, 4, 4), rw.dark, 2)
	}
	if scale := min(max(sc.stamp, 0), 1.3); scale > 0.02 && rw.shown {
		size := rowHeight * 1.5 * scale
		shapeAt(p, shapes.ShapeSoftBurst.Cubics, x+snapGap/2, yc, size, 0, cs.Error)
		icon(p, "error", x+snapGap/2, yc, size*0.6, cs.OnError)
	} else if !rw.shown {
		shapeAt(p, shapes.ShapeSoftBurst.Cubics, x+snapGap/2, yc, rowHeight*0.95, 0, cs.Error)
		icon(p, "error", x+snapGap/2, yc, rowHeight*0.57, cs.OnError)
	}
}

// cut is where a stripe was cut: its end is slanted, as a pair of scissors leaves it, with the ends of the weft on both sides
// frayed, and the thread that the shuttle was weaving with hangs loose, with its knot.
func (sc *loomScene) cut(i int, rw *loomRow) {
	p, e := sc.p, sc.e
	bh := (rowHeight - 2) * sc.heightOf(i)
	yc := sc.rowY(i) + rowHeight/2
	x := sc.x0 + sc.cw*cutAt[rw.op]
	top := yc - bh/2
	if !sc.has(detailFray) {
		return
	}
	// The slant, in steps of the ground over the end of the stripe.
	for k := range 4 {
		p.Fill(loomRect(x-7+float32(k)*2.2, top+float32(k)*bh/4-0.2, 9, bh/4+0.4), sc.ink.hollow, 0)
	}
	for k := range 2 {
		sway := loomSine(sc.phase, 0.8+0.25*float64(k), float64(k)*2.1) * 1.4 * e
		p.Fill(loomRect(x-2.5+float32(k)*2+sway, yc+bh/2-2, 1.1, 5+float32(k)*2.4), rw.light, 0.55)
	}
	hang := loomSine(sc.phase, 0.5, 1.2) * 1.5 * e
	p.Fill(loomRect(x+5+hang*0.4, yc+bh/2-1, 1.2, 9), rw.tone, 0.6)
	p.Fill(loomRect(x+4+hang, yc+bh/2+8, 3.6, 3.6), rw.dark, 1.8)
}

// finished is what a task that succeeded leaves of its stripe: a seam where a plugin was taken out, the cloth closed over it in
// stitches; the glints of the new thread where one was updated.
func (sc *loomScene) finished(i int, rw *loomRow) {
	p, e := sc.p, sc.e
	yc := sc.rowY(i) + rowHeight/2
	switch rw.op {
	case opRemove:
		if !sc.has(detailSeam) {
			return
		}
		bh := (rowHeight - 2) * sc.heightOf(i)
		if bh > 12 {
			return
		}
		// The cloth puckers either side of the seam, and the stitches cross it.
		p.Fill(loomRect(sc.x0, yc-bh/2-2.2, sc.cw, 2.2), black.Alpha(0.1), 0)
		p.Fill(loomRect(sc.x0, yc+bh/2, sc.cw, 2), white.Alpha(0.3), 0)
		for k := 0; float32(k)*13 < sc.cw-8; k++ {
			p.Fill(loomRect(sc.x0+6+float32(k)*13, yc-1, 7, 2), rw.light, 1)
		}
	case opUpdate, opUpdateAll:
		if !sc.has(detailTwinkle) {
			return
		}
		for k := range 5 {
			x := sc.x0 + (0.12+0.78*loomHash(k, 61))*sc.cw
			y := yc + (loomHash(k, 62)-0.5)*8
			a := 0.55 + 0.45*e*loomSine(sc.phase, 0.5+0.17*float64(k), float64(k)*1.9)
			size := 4 + 4*loomHash(k, 63)
			p.Fill(loomRect(x-size, y-0.6, size*2, 1.2), white.Alpha(a*0.9), 0.6)
			p.Fill(loomRect(x-0.6, y-size, 1.2, size*2), white.Alpha(a*0.9), 0.6)
		}
	}
}

// waiting is the place of a task that is shown and has not begun: a hollow stripe, with the knot of its plugin where the weft will
// begin.
func (sc *loomScene) waiting(i int, rw *loomRow) {
	p, cs, ink := sc.p, sc.cs, &sc.ink
	top := sc.rowY(i) + 2
	box := loomRect(sc.x0+0.5, top, sc.cw-1, rowHeight-4)
	p.Fill(box, ink.hollow, 5)
	p.Border(box, cs.OutlineVariant.Alpha(0.55), 1, 5)
	accent := accentOf(cs, rw.parcel.Sdk)
	p.Fill(loomRect(sc.x0+3, top+3, 10, rowHeight-10), mix(ink.ground, accent, 0.5), 3.5)
}

// tab is the tab of the operation at the start of a stripe, and the name of the plugin beside the cloth where the picture is wide.
func (sc *loomScene) tab(i int) {
	rw := &sc.rows[i]
	if !rw.known {
		return
	}
	p, cs, st := sc.p, sc.cs, sc.st
	bh := (rowHeight - 2) * sc.heightOf(i)
	yc := sc.rowY(i) + rowHeight/2
	if bh >= 8 && sc.has(detailBadge) {
		size := min(bh-3, 20)
		x := sc.x0 + 5 + sc.shakeOf(rw)
		p.Fill(loomRect(x, yc-size/2, size, size), rw.dark, size/2.6)
		icon(p, loomIcon(rw.op), x+size/2, yc, size*0.68, mix(rw.light, white, 0.7))
	}
	if sc.named && rw.parcel.Sdk != "" {
		col, weight := cs.OnSurfaceVariant, 500
		if rw.shown {
			col, weight = cs.OnSurface, 700
		}
		a := min(max(sc.heightOf(i), 0), 1)
		if rw.op == opRemove && rw.parcel.Status == scene.StatusSucceeded {
			a = 0.55
		}
		sc.write(st.nameOf(rw.parcel.Sdk), loomFace{10.5 * sc.t, weight}, sc.x0-12, yc, 1, col.Alpha(a), sc.r.X+8, sc.r.X+sc.r.W-8)
	}
}

// loomIcon is the icon of what a task does to a plugin.
func loomIcon(op loomOp) string {
	switch op {
	case opRemove:
		return "removePlugin"
	case opUpdate:
		return "update"
	case opUpdateAll:
		return "refresh"
	}
	return "add"
}

// write writes text in face with its middle at the height y and its x where align (0 starts there, 0.5 is centred, 1 ends there)
// puts it, kept between left and right and cut to fit, as painting.textWithin does, without laying the line out again for each frame.
func (sc *loomScene) write(text string, face loomFace, x, y, align float32, col style.Color, left, right float32) {
	w, h := sc.st.texts.measure(sc.p, text, face)
	for w > right-left && len([]rune(text)) > 4 {
		text = shorten(text, len([]rune(text))-2)
		w, h = sc.st.texts.measure(sc.p, text, face)
	}
	x = max(min(x-w*align, right-w), left)
	sc.st.texts.write(sc.p, text, face, x, y-h/2, col)
}
