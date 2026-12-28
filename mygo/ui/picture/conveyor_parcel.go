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

// The parcel with the version that installs, and what its stations do to it: it leans and stretches as it starts and stops, is
// pressed by the stamp and thrown by a press of the pointer, fills with its download, opens its four flaps on springs of their
// own while it unpacks and goes into the bin where it failed. The signs of the stations, the sparks and rings that its stages
// make, and the bursts of its end are drawn here as well.

import (
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// A press of the pointer on the picture throws the parcel up, and the ring that it makes goes out and fades in pressTime.
const (
	pressHop  = 0.3
	pressTime = 0.9
)

// prepare makes the numbers of the frame, which the parts of the conveyor share: what the clock says, where the pointer is and what
// it did, and the pose of the parcel.
func (s *conveyorPainter) prepare() {
	f, st := s.f, s.st
	motion := &s.theme.Motion
	n := &st.n
	e := float64(f.energy)
	if f.still {
		e = 0
	}
	*n = cvNums{e: e, ph: f.phase, shown: f.has && f.gone <= 0.98, hit: -1, stamp: -1, beam: -1, tPress: 1e3, since: 1e3, tEnded: 1e3, age: 1e3}
	// A room that has a clock comes in as it is first drawn (the entrance: its lamps are lit one after the other, its signs pop and
	// its machines settle); one that has none, or none that moves, is in place, and so is one whose clock has stopped asking for
	// frames: the frame that the clock calls the last is the composition, whatever the entrance had left to do.
	if f.wake != nil && !f.still && f.awake {
		if st.born.IsZero() {
			st.born = s.now
		}
		n.age = max(s.now.Sub(st.born).Seconds(), 0)
	}
	if !f.since.IsZero() {
		n.since = max(s.now.Sub(f.since).Seconds(), 0)
	}
	if !f.ended.IsZero() {
		n.tEnded = max(s.now.Sub(f.ended).Seconds(), 0)
	}
	// The pointer: how near it is, and where it looks. The gaze goes to the pointer on a spring of its own, and follows it where it
	// is not over the picture, so that it does not have to come from far when it is.
	// With less motion the pointer moves nothing: the picture is the composition of its stage, whatever touches it.
	held := f.wake != nil && f.wake.Held(kit.TouchPointer) && !f.still
	look := &st.look
	target := point{s.r.X + s.r.W/2, s.r.Y + s.r.H/2}
	if look.set {
		target = point{s.r.X + look.x, s.r.Y + look.y}
	}
	n.attn = float64(st.ease(vAttention, kit.Flag(held), motion.DefaultEffects))
	n.pres = float64(st.ease(vPresence, kit.Flag(held && look.set), motion.DefaultEffects))
	// Where the events of the element are not told to the conveyor, a press is seen as the picture paints, and rings at the parcel.
	if pressed := s.p.Pressed(); pressed != st.wasPressed {
		st.wasPressed = pressed
		if pressed && !look.set {
			at := s.cam.at(float64(f.x)*s.lay.k, beltY, 0)
			look.pressedAt, look.pressX, look.pressY = s.now, at.x-s.r.X, at.y-s.r.Y
		}
	}
	if n.pres < 0.002 {
		st.put(vGazeX, target.x)
		st.put(vGazeY, target.y)
	}
	n.gaze = point{st.ease(vGazeX, target.x, motion.DefaultSpatial), st.ease(vGazeY, target.y, motion.DefaultSpatial)}
	if !look.pressedAt.IsZero() && !f.still {
		n.tPress = max(s.now.Sub(look.pressedAt).Seconds(), 0)
	}
	n.drive = st.turnGears(s.now, n.e)
	// The pose of the parcel. Where it is, f.x, is where it is at the distances of the composition: the room that is wider has
	// the places further apart, and the parcel, which goes from one to the next, goes as much further.
	n.x = float64(f.x) * s.lay.k
	if f.failed && !f.still {
		if shaken := elapsed(s.now, f.ended); shaken < shakeTime {
			t := float64(shaken) / float64(time.Second)
			n.x += math.Sin(t*48) * 0.07 * (1 - float64(shaken)/float64(shakeTime))
		}
	}
	n.slide = s.binSlide()
	n.y = beltY - 0.06 - 0.81*n.slide
	n.z = binZ * n.slide
	lean := float64(min(max((float32(stationX[min(f.station, 3)])-f.x)*-0.06, -0.12), 0.12))
	if f.failed || f.done {
		lean = 0
	}
	// A mass that trails the parcel on a bouncy spring: the parcel leans away from where it goes and wobbles as it comes to rest. It
	// does so at the distances of the composition, whatever they are stretched to: a parcel that goes further goes as fast.
	lag := float64(st.ease(vLag, f.x, motion.FastSpatial))
	at := n.x / s.lay.k
	jelly := min(max((lag-at)*0.55, -0.2), 0.2)
	stretch := min(math.Abs(lag-at)*0.34, 0.14)
	n.lean = min(max(lean+jelly, -0.24), 0.24)
	n.w, n.d = parcelW*(1+stretch), parcelD*(1-0.3*stretch)
	sy := (1 - 0.84*float64(f.gone)) * (1 - 0.6*stretch)
	if f.station == 2 && f.running {
		u := fract(n.ph / stampPeriod)
		n.stamp = u
		if u >= stampHit {
			n.hit = (u - stampHit) * stampPeriod
		}
		if u < 0.4 {
			n.beam = u / 0.4
		}
		if n.e <= 0 {
			n.stamp, n.hit, n.beam = -1, -1, -1
		}
	}
	// The press of the stamp squeezes it, and it springs back, a little taller, before it settles.
	if n.hit >= 0 {
		k := impulse(motion.DefaultSpatial, n.hit)
		sy *= 1 - 0.16*k
		n.w *= 1 + 0.06*k
	}
	// A press of the pointer throws it up, and it squashes as it lands.
	if n.tPress < 3 {
		k := impulse(motion.FastSpatial, n.tPress)
		n.hop = pressHop * max(k, 0)
		sy *= 1 + 0.1*min(k, 0)
	}
	n.h = parcelH * sy
	n.y += n.hop
	n.cheer, n.sad = float64(f.tile), float64(f.errored)
	// The end of an installation changes the light of the room and shakes it, as far as the picture is awake: the light swells where
	// a version landed, and its lamps go out three times where one failed, as the room is jolted.
	if !f.still && !f.ended.IsZero() {
		switch {
		case f.done:
			n.flash = roomSwell(motion, n.tEnded-0.04)
		case f.failed:
			n.dip = roomFlicker(motion, n.tEnded)
			jx, jy := roomJolt(n.tEnded)
			amp := 6 + 4*s.wide()
			n.jolt = point{float32(jx * amp), float32(jy * amp)}
		}
	}
}

// wide is how wide the picture is, from 0 at the width of a phone to 1 at that of a desktop window: what the larger things of the
// room (the confetti, the shake) grow with.
func (s *conveyorPainter) wide() float64 { return clamp01((float64(s.r.W) - 360) / 920) }

// parcel draws the parcel with the version that installs: its download fills it, it opens while it unpacks, and it goes into the
// bin where it failed.
func (s *conveyorPainter) parcel() {
	f, cs, cam := s.f, s.cs, s.cam
	n := &s.st.n
	if !n.shown {
		return
	}
	x, y, z, w, h, d, lean := n.x, n.y, n.z, n.w, n.h, n.d, n.lean
	background, _ := kit.AvatarColorsIn(cs, f.parcel.Sdk)
	_ = background
	base := mix(cs.PrimaryFixedDim, cs.ErrorContainer, f.errored)
	fill := float64(f.fill)
	full := 0.0
	if fill > 0.995 {
		full = 0.82
	}
	empty := mix(cs.SurfaceContainerHighest, cs.SurfaceContainer, 0.4)
	body := mix(empty, base, float32(smooth(fill)*0.18+full)+f.errored)
	if f.gone > 0 {
		body = body.Alpha(1 - f.gone)
	}
	open := f.lid > 0.01
	// Its shadow on the belt, which shrinks and softens as it is thrown up.
	air := float32(min(n.hop/pressHop, 1))
	if n.slide < 0.5 {
		s.soft(cam.ground(x, 0.2, z, w*0.52*float64(1-0.2*air), d*0.55), black.Alpha(0.34*(1-air*0.5)*(1-f.gone)), 5+5*air, 4)
	}
	s.slab(slab{solid: solid{x: x, y: y, z: z, w: w, h: h, d: d, colour: body, radius: 9, lean: lean, open: open}, front: gloss{0.1, 0.12}, top: gloss{0.12, 0}})
	front, left := z-d/2, x-w/2
	// The tape over the top, and the edge of light on its corners.
	if !open {
		ts := 0.13
		a, b := cam.at(x-ts+lean, y+h, front), cam.at(x+ts+lean, y+h, front)
		s.face(mix(body, white, 0.3).Alpha(0.75*(float32(body.A)/255)), 2, a, b, cam.at(x-ts+lean, y+h, front+d))
	}
	s.line(cam.at(left+0.05, y+h-0.02, front), cam.at(x+w/2-0.05, y+h-0.02, front), 1.4, white.Alpha(0.32*(1-f.gone)))
	// What is on its face: the tank of its download, its ribs and its label, in the plane of the face.
	if h > 0.35 {
		s.onFace(cam.at(left+lean, y+h, front), cam.at(left+w+lean, y+h, front), cam.at(left, y, front), w*100, h*100)
	}
	if open {
		s.flaps(x, y, z, w, h, d, base)
	}
}

// onFace has the face of the parcel drawn: its top left corner at o, its top right at r and its bottom left at b, in a plane of
// fw by fh units, which the card, the tank and the ribs are drawn in.
func (s *conveyorPainter) onFace(o, r, b point, fw, fh float64) {
	m, ok := affine(o, float64(r.x-o.x)/fw, float64(r.y-o.y)/fw, float64(b.x-o.x)/fh, float64(b.y-o.y)/fh)
	if !ok {
		return
	}
	s.faceSize = faceBox{fw: float32(fw), fh: float32(fh)}
	s.p.Transform(m.Around(0, 0), s.faceRun)
}

// faceBox is the size of the face that is being drawn.
type faceBox struct{ fw, fh float32 }

// parcelFace is what the face of the parcel shows: the tank that its download fills, and the label of what it holds.
func (s *conveyorPainter) parcelFace() {
	f, cs, p := s.f, s.cs, s.p
	fw, fh := s.faceSize.fw, s.faceSize.fh
	n := &s.st.n
	base := mix(cs.PrimaryFixedDim, cs.ErrorContainer, f.errored)
	fill := float64(f.fill)
	// The tank: a window in the side of the box that the liquid of the download rises in.
	tank := ui.Rect{X: 8, Y: 8, W: fw - 16, H: fh - 16}
	if fill > 0.002 && !f.failed {
		p.Fill(tank, black.Alpha(0.1), 7)
		level := tank.H * float32(1-min(fill, 1))
		amplitude := float32(3.2 * clamp01(fill*6) * clamp01((1-fill)*6))
		if f.still {
			amplitude = 0
		}
		amplitude *= float32(n.e)
		s.liquid(tank, level, amplitude, base)
	} else {
		// The ribs of a container.
		for u := float32(18); u < fw-8; u += 26 {
			p.Fill(ui.Rect{X: u, Y: 6, W: 4, H: fh - 12}, black.Alpha(0.08), 0)
		}
	}
	if fh < 60 {
		return
	}
	// The label, with the avatar of the plugin and a code of bars under it.
	card := ui.Rect{X: fw/2 - 34, Y: fh/2 - 32, W: 68, H: 64}
	p.Shadow(card, 12, 0, 3, 8, 0, black.Alpha(0.2))
	p.FillGradient(card, ui.LinearGradient{From: cs.Surface, To: mix(cs.Surface, cs.SurfaceContainerHigh, 0.7), Angle: 180}, 12)
	ax, ay := card.X+card.W/2, card.Y+card.H/2-5
	background, foreground := kit.AvatarColorsIn(cs, f.parcel.Sdk)
	// The tile is as large as the atlas of a phone takes in a mask beside those of the signs and of the helper: a mask taller than
	// about 110 px, in a frame with those, makes it grow to the next size, which it keeps (conveyor_memory_test.go).
	s.shape(kit.DecorativeShape(f.parcel.Sdk).Cubics, point{ax, ay}, avatarSize, 0, background)
	label(p, kit.Initial(f.parcel.Sdk), ax, ay, avatarSize*(kit.InitialScale(f.parcel.Sdk)+0.08), 800, foreground)
	bar := card.X + 10
	for i := range 14 {
		w := float32(1 + 1.8*hash01(i+f.parcel.Task, 61))
		p.Fill(ui.Rect{X: bar, Y: card.Y + card.H - 13, W: w, H: 7}, cs.OnSurfaceVariant.Alpha(0.55), 0)
		bar += w + 1.5
		if bar > card.X+card.W-10 {
			break
		}
	}
}

// liquid fills r below level, from its top, with a wave of the amplitude along its surface: in strips, each with its own height,
// which take no mask of the glyph atlas, with a light edge on the surface of the wave.
func (s *conveyorPainter) liquid(r ui.Rect, level, amplitude float32, colour style.Color) {
	p := s.p
	n := &s.st.n
	const strips = 32
	step := r.W / strips
	light := mix(colour, white, 0.35)
	deep := shade(colour, 0.16)
	for i := range strips {
		u := (float32(i) + 0.5) * step
		wave := float32(math.Sin(float64(u)*0.09+n.ph*6)) * amplitude
		top := r.Y + level + wave
		radius := float32(0)
		if i == 0 || i == strips-1 {
			radius = 5
		}
		box := ui.Rect{X: r.X + float32(i)*step, Y: top, W: step + 0.6, H: r.Y + r.H - top}
		if box.H <= 0 {
			continue
		}
		p.Fill(box, colour, radius)
		p.Fill(ui.Rect{X: box.X, Y: top, W: box.W, H: min(2.2, box.H)}, light.Alpha(0.85), 0)
		if box.H > 14 {
			p.Fill(ui.Rect{X: box.X, Y: box.Y + box.H - 8, W: box.W, H: 8}, deep.Alpha(0.6), 0)
		}
	}
}

// flaps are the four flaps of the box, each on a spring of its own: they open from the lid of the spring that the station sets,
// the back and front ones the wider and the left and right ones the narrower, each a little further or nearer than the others.
func (s *conveyorPainter) flaps(x, y, z, w, h, d float64, base style.Color) {
	cam, f := s.cam, s.f
	n := &s.st.n
	left, right, front, back := x-w/2, x+w/2, z-d/2, z+d/2
	top := y + h
	lean := n.lean
	lid := float64(f.lid)
	alpha := 1 - float64(f.gone)
	inside := shade(base, 0.45)
	s.face(inside.Alpha(float32(alpha)), 6, cam.at(left+0.06+lean, top-0.02, back-0.06), cam.at(right-0.06+lean, top-0.02, back-0.06), cam.at(left+0.06+lean, top-0.02, front+0.06))
	sn := func(a float64) (float64, float64) { return math.Sin(a), math.Cos(a) }
	angles := [4]float64{1.95 * lid * 0.97, 1.78 * lid * 1.04, 1.9 * lid * 1.06, 1.84 * lid * 0.94}
	for k := range 4 {
		sine, cosine := sn(angles[k])
		var a, b, c [3]float64
		length := d / 2
		switch k {
		case 0: // back, hinged at the back, opens away from the viewer
			a, b = [3]float64{left + lean, top, back}, [3]float64{right + lean, top, back}
			c = [3]float64{left + lean, top + sine*length, back - cosine*length}
		case 1: // front, hinged at the front, opens towards the viewer
			a, b = [3]float64{left + lean, top, front}, [3]float64{right + lean, top, front}
			c = [3]float64{left + lean, top + sine*length, front + cosine*length}
		case 2: // left
			length = w * 0.22
			a, b = [3]float64{left + lean, top, front}, [3]float64{left + lean, top, back}
			c = [3]float64{left + lean + cosine*length, top + sine*length, front}
		default: // right
			length = w * 0.22
			a, b = [3]float64{right + lean, top, front}, [3]float64{right + lean, top, back}
			c = [3]float64{right + lean - cosine*length, top + sine*length, front}
		}
		shadeK := float32(-0.16)
		if angles[k] > 1.57 {
			shadeK = 0.2
		}
		if k == 2 || k == 3 {
			shadeK += 0.08
		}
		colour := shade(base, shadeK).Alpha(float32(alpha))
		pa, pb, pd := cam.at(a[0], a[1], a[2]), cam.at(b[0], b[1], b[2]), cam.at(c[0], c[1], c[2])
		s.faceFade(shade(colour, -0.1), shade(colour, 0.06), 5, pa, pb, pd)
	}
}

// name writes what the parcel holds under it.
func (s *conveyorPainter) name() {
	f, cs, cam, p := s.f, s.cs, s.cam, s.p
	n := &s.st.n
	if !f.has || f.gone > 0.5 {
		return
	}
	at := cam.at(n.x, -0.2-0.5*n.slide, binZ*n.slide-0.72)
	background := mix(cs.PrimaryContainer, cs.ErrorContainer, f.errored)
	foreground := mix(cs.OnPrimaryContainer, cs.OnErrorContainer, f.errored)
	chip(p, f.parcel.Sdk+" "+f.parcel.Version, at.x, at.y+8*f.text, 12*f.text, background.Alpha(1-2*f.gone), foreground.Alpha(1-2*f.gone), s.r.X, s.r.X+s.r.W)
}

// cubes are what the parcel unpacks, which fly to the shelf, each on its own arc and with a glint that follows it.
func (s *conveyorPainter) cubes() {
	f, cs, cam := s.f, s.cs, s.cam
	if f.still || !f.has || !f.running && !f.done || f.station < 3 || f.tile > 0.99 {
		return
	}
	colours := [4]style.Color{cs.TertiaryContainer, cs.SecondaryContainer, cs.PrimaryContainer, cs.PrimaryFixedDim}
	for k := range 4 {
		flight := elapsed(s.now, f.since) - cubeDelay - time.Duration(k)*cubeEvery
		if f.done {
			flight = elapsed(s.now, f.ended)
		}
		if flight < 0 {
			continue
		}
		u := clamp01(float64(flight) / float64(cubeFlight))
		from := s.lay.station(3)
		tx, ty := s.lay.shelf()-0.24+float64(k%2)*0.48, 1.05+float64(k/2)*0.22
		x := from + (tx-from)*smooth(u)
		y := 1.1 + (ty-1.1)*u + math.Sin(math.Pi*u)*1.1
		a := float32(1 - f.tile)
		s.slab(slab{solid: solid{x: x, y: y, z: -0.05, w: 0.42, h: 0.2, d: 0.46, colour: colours[k].Alpha(a), radius: 7}, front: gloss{0.16, 0.12}, top: gloss{0.14, 0}})
		trail := cam.at(x-0.2*(tx-from)/3, y-0.05, -0.05)
		s.glow(trail, 12, colours[k].Alpha(0.5*a*float32(math.Sin(math.Pi*u))))
	}
}

// The signs of the stations are shapes that morph: a circle turns into a cookie while its stage runs, a sun once it is over and a
// soft burst where it failed. The outlines at the two ends of a morph are made once, and a sign at rest is drawn from them: the
// same outline in frame after frame is a mask that the atlas of the toolkit keeps, which is what a sign at rest should be. Between
// the ends the outline is made in the frame (morphAt), which is a mask of that frame only: steps that were made once would
// each be kept, and a morph through twenty of them, in four signs, fills the atlas.
type morphed struct {
	morph *shapes.Morph
	ends  [2][]shapes.Cubic
}

func newMorphed(from, to *shapes.Polygon) morphed {
	m := shapes.NewMorph(from, to)
	return morphed{morph: m, ends: [2][]shapes.Cubic{m.AsCubics(0), m.AsCubics(1)}}
}

// at is the outline of the morph t of the way from its start to its end.
func (m morphed) at(t float64) []shapes.Cubic {
	switch {
	case t <= 0.002:
		return m.ends[0]
	case t >= 0.998:
		return m.ends[1]
	}
	return m.morph.AsCubics(t)
}

var stationMorphs = sync.OnceValue(func() (all [3]morphed) {
	for i, end := range [3]*shapes.Polygon{shapes.ShapeCookie9, shapes.ShapeSunny, shapes.ShapeSoftBurst} {
		all[i] = newMorphed(shapes.ShapeCircle, end)
	}
	return all
})

func morphAt(i int, t float32) []shapes.Cubic {
	return stationMorphs()[i].at(float64(min(max(t, 0), 1)))
}

// avatarSize is the size, in units of the face, of the tile of the plugin on the label of the parcel, and signSize the size, in dp,
// that a sign of a station grows to at most: the sizes of the masks of the shapes, which a phone keeps in an atlas of a size that
// grows with them.
const (
	avatarSize = 36
	signSize   = 40
)

// badges are the stations' signs: a circle that turns into a cookie while its stage runs, a sun once it is over and a soft burst
// where it failed, with the name of the stage over it. A sign leans towards the pointer, each on its own spring, and what the
// stage does lights its rim.
func (s *conveyorPainter) badges() {
	f, cs, cam, p := s.f, s.cs, s.cam, s.p
	n := &s.st.n
	motion := &s.theme.Motion
	for i := range 4 {
		on, over, bad := f.on[i], f.over[i], f.bad[i]
		at := cam.at(s.lay.station(i)+badgeDX, headY, -0.04)
		// A sign pops into its size as the room comes in, each a little after the one before, and overshoots it: on a transform, as
		// a sign that grows through its size would take a mask of the glyph atlas for each size on the way, which the atlas keeps.
		pop := entry(motion.FastSpatial, n.age, 0.18+0.1*float64(i))
		grow := float32(0.5 + 0.5*pop)
		size := min(max(cam.scale*0.76, 28), signSize) * (1 + 0.12*on + 0.08*bad)
		// It leans towards the pointer, as far as the pointer is near it.
		near := float32(0)
		if n.pres > 0 {
			near = float32(n.pres) * min(max(1-float32(math.Hypot(float64(n.gaze.x-at.x), float64(n.gaze.y-at.y)))/(cam.scale*2.4), 0), 1)
		}
		lean := s.st.ease(vLean0+i, min(max((n.gaze.x-at.x)*0.09, -7), 7)*near, motion.FastSpatial)
		at.x += lean
		at.y -= 2.5 * float32(math.Abs(float64(lean))) / 7
		if at.x < s.r.X+size*0.2 || at.x > s.r.X+s.r.W-size*0.2 {
			continue
		}
		cubics := morphAt(0, on)
		rotation := 0.0
		switch {
		case bad > 0.01:
			cubics = morphAt(2, bad)
		case over > 0.01:
			cubics = morphAt(1, over)
		default:
			rotation = float64(on) * n.ph * 0.9
		}
		background, foreground := s.stageColours(i)
		half := size * grow * 0.45
		p.Shadow(ui.Rect{X: at.x - half, Y: at.y - half, W: 2 * half, H: 2 * half}, half, 0, 3, 8, 0, black.Alpha(0.2))
		s.shapeXf(cubics, at, size, rotation, grow, grow, mix(background, white, 0.2), shade(background, 0.1))
		s.iconTurned(s.stageIcon(i), at, size*0.56, grow, foreground)
		if i == 1 && on > 0.05 && !f.failed {
			s.ring(at, size*0.72*grow, float64(f.fill), on)
		}
		words := f.spec.Words
		text := words.Names[i]
		switch {
		case bad > 0.5:
			text = words.Failed
		case i == 1 && on > 0.5 && f.parcel.Progress != nil && words.Percent != nil:
			text += " " + words.Percent(int(math.Round(float64(f.fill)*100)))
		}
		appear := float32(min(pop, 1))
		chip(p, text, at.x, at.y-size*0.72-12*f.text-6*on, 11*f.text,
			mix(mix(mix(cs.SurfaceContainer, cs.PrimaryContainer, on), cs.TertiaryContainer, over), cs.ErrorContainer, bad).Alpha(appear),
			mix(mix(mix(cs.OnSurfaceVariant, cs.OnPrimaryContainer, on), cs.OnTertiaryContainer, over), cs.OnErrorContainer, bad).Alpha(appear),
			s.r.X, s.r.X+s.r.W)
	}
}

// ring is the wavy ring of the download around at: without masks, bars of one colour over the ground (activity.go draws the ring of
// the other pictures, and takes a path of its own).
func (s *conveyorPainter) ring(at point, radius float32, progress float64, alpha float32) {
	if !detail("ring") {
		return
	}
	cs := s.cs
	n := &s.st.n
	colour := mix(cs.SurfaceContainerLow, cs.Primary, min(alpha, 1))
	// The track that the progress runs along, a faint circle of its own.
	pts := s.st.line[:0]
	for i := 0; i <= trackSteps; i++ {
		a := float64(i) / trackSteps * twoPi
		pts = append(pts, [2]float32{at.x + float32(float64(radius)*math.Cos(a)), at.y + float32(float64(radius)*math.Sin(a))})
	}
	s.st.line = pts[:0]
	s.stroke(pts, 3, mix(cs.SurfaceContainerLow, cs.OutlineVariant, 0.45*min(alpha, 1)))
	steps := max(2, int(96*progress))
	wave := 1.3 * clamp01(progress*8) * clamp01((1-progress)*8) * n.e
	pts = s.st.line[:0]
	for i := range steps + 1 {
		a := -math.Pi/2 + float64(i)/float64(steps)*progress*math.Pi*2
		r := float64(radius) + math.Sin(a*11-n.ph*9)*wave
		pts = append(pts, [2]float32{at.x + float32(r*math.Cos(a)), at.y + float32(r*math.Sin(a))})
	}
	s.st.line = pts[:0]
	if len(pts) >= 2 {
		s.stroke(pts, 3.5, colour)
		// A bead of light at the head of the progress.
		head := pts[len(pts)-1]
		s.dot(point{head[0], head[1]}, 2.4, mix(colour, white, 0.5))
	}
}

// trackSteps is how many segments the faint track of the ring of the download has.
const trackSteps = 40

// effects are what the stages and the touch make: the ring and the sparks of the stamp, the ripple of a press, the smoke of the
// bin, and what the end of an installation makes of the room (conveyor_end.go): its light, the confetti of the shelf, the sparks of
// a station that jammed.
func (s *conveyorPainter) effects() {
	s.roomLight()
	s.strike()
	s.ripple()
	s.smoke()
	s.alarm()
	s.confetti()
}

// strike is what the stamp makes as it strikes the parcel: a ring that goes out over the belt and sparks that fly from under it.
func (s *conveyorPainter) strike() {
	if !detail("strike") {
		return
	}
	cs, cam := s.cs, s.cam
	n := &s.st.n
	if n.hit < 0 || n.hit > 0.7 {
		return
	}
	x := s.lay.station(2)
	t := n.hit
	// The ring on the belt: it goes out and fades, flatter than a circle as the belt is seen.
	k := float64(ramp(t, 0, 0.55))
	at := cam.at(x, 0.2, 0)
	s.flatRing(at, float32(0.35+1.5*k)*cam.scale*0.55, 2.6*float32(1-k), cs.Primary.Alpha(0.55*float32(1-k)))
	// Eight sparks, each thrown at its own angle and speed, and drawn back by their weight.
	top := cam.at(x, n.y+n.h, -n.d/2)
	for i := range 8 {
		angle := math.Pi*(0.1+0.8*hash01(i, 71)) + math.Pi
		speed := 0.9 + 1.5*hash01(i, 72)
		life := 0.32 + 0.3*hash01(i, 73)
		if t > life {
			continue
		}
		dx := math.Cos(angle) * speed * t
		dy := -math.Sin(angle)*speed*t + 2.6*t*t
		at := point{top.x + float32(dx)*cam.scale*0.5, top.y + float32(dy)*cam.scale*0.5}
		fade := float32(1 - t/life)
		s.dot(at, 1.5+1.4*fade, mix(cs.PrimaryFixedDim, white, 0.5).Alpha(fade))
		s.glow(at, 8, cs.PrimaryFixedDim.Alpha(0.5*fade))
	}
}

// flatRing draws a ring of radius r on the floor of the world, as a circle that is seen from above at an angle: flatter than it
// is wide, in a stroke of width w, without masks.
func (s *conveyorPainter) flatRing(at point, r, w float32, col style.Color) {
	if col.A == 0 || r <= 0 || w <= 0 {
		return
	}
	k := float32(s.cam.sinP)
	box := ui.Rect{X: at.x - r, Y: at.y - r*k, W: 2 * r, H: 2 * r * k}
	steps := 28
	pts := s.st.line[:0]
	for i := 0; i <= steps; i++ {
		a := float64(i) / float64(steps) * twoPi
		pts = append(pts, [2]float32{box.X + box.W/2 + float32(math.Cos(a))*box.W/2, box.Y + box.H/2 + float32(math.Sin(a))*box.H/2})
	}
	s.st.line = pts[:0]
	s.stroke(pts, w, col)
}

// ripple is the ring that a press of the pointer makes on the floor, where it pressed.
func (s *conveyorPainter) ripple() {
	if !detail("ripple") {
		return
	}
	cs := s.cs
	n := &s.st.n
	if n.tPress >= pressTime || s.f.still {
		return
	}
	k := float64(ramp(n.tPress, 0, pressTime))
	at := point{s.r.X + s.st.look.pressX, s.r.Y + s.st.look.pressY}
	fade := float32(1 - k)
	s.flatRing(at, float32(10+90*k), 2.4*fade+0.4, mix(cs.Primary, white, 0.2).Alpha(0.5*fade))
	s.flatRing(at, float32(4+55*k), 1.6*fade+0.3, cs.PrimaryFixedDim.Alpha(0.45*fade))
	s.glow(at, 26*float32(1-k), cs.PrimaryFixedDim.Alpha(0.4*fade))
}

// smoke is what rises from the bin where a parcel has gone into it: puffs that drift up and spread, each on its own beat.
func (s *conveyorPainter) smoke() {
	if !detail("smoke") {
		return
	}
	f, cs, cam := s.f, s.cs, s.cam
	n := &s.st.n
	if !f.failed || n.slide < 0.9 || n.e <= 0.01 {
		return
	}
	x := s.lay.station(min(f.station, 3))
	for i := range 5 {
		u := fract(n.ph*0.38 + float64(i)*0.2 + 0.07)
		sway := swing(n.ph, 0.3, hash01(i, 81)) * 0.14 * u
		at := cam.at(x+(hash01(i, 82)-0.5)*0.7+sway, -0.1+0.95*u, binZ)
		size := cam.scale * float32(0.08+0.2*u)
		a := float32(n.e) * 0.3 * min(1, 5*float32(u)) * (1 - float32(u))
		s.dot(at, size, mix(cs.OnErrorContainer, cs.SurfaceContainerHighest, 0.5).Alpha(a))
	}
}

// stageColours are the colours of the sign of stage i by what it did.
func (s *conveyorPainter) stageColours(i int) (background, foreground style.Color) {
	return s.painting.stageColours(i)
}

// stageIcon is the icon of the sign of stage i.
func (s *conveyorPainter) stageIcon(i int) string { return s.painting.stageIcon(i) }
