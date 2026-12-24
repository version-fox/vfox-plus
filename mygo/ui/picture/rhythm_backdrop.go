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

// What stands behind and around the lanes of the rhythm (rhythm.go): the wall with the light that it holds, the staff, the skyline of
// bars, the rig of lamps with its beams, the curtains and the speakers, and the floor. None of it says anything of the removal that
// the picture does not know: it is the stage, and what moves on it moves with the music that plays and ends with it.

import (
	"math"
	"sync/atomic"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// rhythmKind is a kind of detail of the stage: a test has the picture leave one out to see that it shows.
type rhythmKind uint32

// The kinds of detail of the rhythm, in the order of their bits (RhythmKinds of the tests names them).
const (
	kindWash rhythmKind = 1 << iota
	kindAfterglow
	kindStaff
	kindSkyline
	kindCaps
	kindReflections
	kindTruss
	kindBeams
	kindPools
	kindCurtains
	kindSpeakers
	kindCards
	kindLadders
	kindPads
	kindLamps
	kindConductor
	kindBaton
	kindRest
	kindNotes
	kindMotes
	kindSparks
	kindFootlights
	kindLeds
)

// rhythmOff is the kinds of detail that the picture leaves out, which only a test sets.
var rhythmOff atomic.Uint32

// shows says that the picture draws the kind of detail k.
func shows(k rhythmKind) bool { return rhythmOff.Load()&uint32(k) == 0 }

// backdrop draws the floor, the wall with its light, the staff and the skyline.
func (h *hall) backdrop() {
	g := &h.g
	cs, p, r := h.cs, h.p, h.r
	p.Fill(ui.Rect{X: r.X, Y: g.foot, W: r.W, H: max(r.Y+r.H-g.foot, 0)}, cs.SurfaceContainer, 0)
	h.wall()
	h.wash()
	h.staff()
	h.skyline()
	h.footlights()
}

// wall is the back of the stage between the curtains, a little deeper than the room around it so that the lights that it holds show:
// darker than the room where it is light, and darker still where it is dark.
func (h *hall) wall() {
	if !shows(kindWash) {
		return
	}
	g, cs, r := &h.g, h.cs, h.r
	deep := cs.SurfaceContainerHigh
	if h.theme.Dark {
		deep = cs.SurfaceContainerLowest
	}
	top := g.head - 4
	h.p.Fill(ui.Rect{X: r.X + g.curtain*0.5, Y: top, W: r.W - g.curtain, H: g.foot - top}, mix(cs.SurfaceContainerLow, deep, 0.55), 0)
}

// wash is the light that the wall holds behind the lanes: a pool of the colour of the piece around the main lane, that burns as the
// stage does, and, once the piece ended well, an afterglow that comes up in the colour of its end and stays. It is nested soft shapes,
// as a glow is drawn without a gradient, which is dear; each is a fill of the whole of its area, so that they are the dearest thing
// that the picture draws, and there are as few of them as make a glow that does not show its steps.
func (h *hall) wash() {
	g, st := &h.g, &h.st
	p := h.p
	m := g.main
	dark := h.theme.Dark
	tone := h.mainTone()
	var a float32
	if shows(kindWash) {
		a = 0.026 + 0.034*(0.35*st.lit+0.65*st.run)
	}
	if shows(kindAfterglow) && st.story == storyDone {
		a += 0.045 * unitOf(rhythmStep(afterglowSpec, st.te-0.35))
	}
	if dark {
		a *= 1.4
	}
	if a < 0.004 {
		return
	}
	for k := range washRings {
		grow := 16 + float32(k)*washStep
		box := ui.Rect{X: m.X - grow*1.8, Y: m.Y - grow*0.5, W: m.W + 2*grow*1.8, H: m.H + grow*0.9}
		p.Fill(box, tone.Alpha(a), min(box.W, box.H)/2)
	}
}

// The rings of the wash: how many there are, and how far each grows from the one inside it, in dp.
const (
	washRings = 6
	washStep  = 25
)

// footlights is the row of small lights along the front of the stage: they chase one another as the groove plays, go out as the piece
// ends well, burn red and steady as it fails, and are dim where it waits.
func (h *hall) footlights() {
	if !shows(kindFootlights) {
		return
	}
	g, st := &h.g, &h.st
	cs, p, r := h.cs, h.p, h.r
	left, right := h.staffRoom()
	pitch := float32(15)
	n := max(int((right-left)/pitch), 4)
	for i := range n {
		x := left + (float32(i)+0.5)*(right-left)/float32(n)
		u := float32(i) / float32(max(n-1, 1))
		wave := 0.5 + 0.5*turns(st.phase*1.3-float64(i)*0.06)
		level := unitOf(0.3 + 0.7*st.live*wave)
		if st.story == storyFail {
			level = 0.55
		}
		tone := h.barTone(u)
		lit := st.lit
		if st.story == storyFail {
			lit = st.fail
		}
		col := mix(cs.OutlineVariant, tone, unitOf(level*lit))
		if level*lit > 0.4 {
			p.Fill(ui.Rect{X: x - 5, Y: g.foot - 8, W: 10, H: 10}, tone.Alpha(0.18*level*lit), 5)
		}
		p.Fill(ui.Rect{X: x - 2.2, Y: g.foot - 5.2, W: 4.4, H: 4.4}, col, 2.2)
	}
	_ = r
}

// staffRoom is where the staff stands: between the speakers, and above the short lanes.
func (h *hall) staffRoom() (left, right float32) {
	g, r := &h.g, h.r
	return r.X + g.curtain + g.speaker + 10, r.X + r.W - g.curtain - g.speaker - 10
}

// staff is the five lines of the score across the stage, behind the lanes, with the line that ends a measure at its end, which is the
// double bar of the end of a piece once it ended well.
func (h *hall) staff() {
	if !shows(kindStaff) {
		return
	}
	g, st := &h.g, &h.st
	cs, p := h.cs, h.p
	left, right := h.staffRoom()
	top := g.foot - 3 - g.cardH - 64
	line := cs.OutlineVariant.Alpha(0.5)
	if h.theme.Dark {
		line = cs.Outline.Alpha(0.38)
	}
	for k := range 5 {
		p.Fill(ui.Rect{X: left, Y: top + float32(k)*8, W: right - left, H: 1}, line, 0)
	}
	// The bar that ends the measure, and the thick one that makes it the end where the piece ended well.
	p.Fill(ui.Rect{X: right - 1, Y: top, W: 1.5, H: 33}, cs.Outline.Alpha(0.55), 0)
	if st.done > 0.01 {
		p.Fill(ui.Rect{X: right - 6.5, Y: top, W: 3.5, H: 33}, cs.Tertiary.Alpha(0.7*st.done), 1)
	}
}

// barKick is how far the bar at x is kicked, in parts of the tallest bar: by the hits on the pads, which are heard across the lanes,
// and lifted toward the pointer.
func (h *hall) barKick(x float32) float32 {
	g, st := &h.g, &h.st
	var kick float32
	for _, hit := range st.hits {
		pad := h.lane.pads[hit.pad]
		kick += hit.bar * rhythmBump(x-(pad.X+pad.W/2), g.main.W/2+110)
	}
	return 0.34*kick + 0.3*st.near*rhythmBump(x-st.px, 64)
}

// barHeight is how tall bar b stands at x, in parts of the tallest: it dances while the removal runs, and its end moves each bar
// by itself. A piece that ended well gives a last chord and each bar sinks on its spring, after its time, to a calm arch; one that
// failed sticks where it was for a moment, kicks the bars that stick, and slumps with those bars stuck high; one that was cancelled
// holds, and relaxes. At rest each is where the end left it, whatever the phase was that the clock stopped at.
func (h *hall) barHeight(b *rhythmBar, x float32) float32 {
	st := &h.st
	live := b.live(st.phase, st.live)
	dance := live - b.run
	v := live
	switch st.story {
	case storyDone:
		sink := rhythmStep(sinkSpring, st.te-b.delay)
		v = live + (b.calm+0.18*dance-live)*sink
		v += 0.42 * barBlow.at(st.te-0.05*float32(math.Abs(float64(2*b.u-1))))
	case storyFail:
		held := b.run + b.amp*b.wave(st.frozen)
		slump := rhythmStep(sinkSpring, st.te-0.55-0.25*b.u)
		v = held + (b.stuck-held)*slump
		if b.jam {
			v += 0.34 * barBlow.at(st.te-0.02)
		}
	case storyCancel:
		held := b.run + b.amp*b.wave(st.frozen)
		relax := rhythmStep(settleSpring, st.te-0.45)
		v = held + (b.paused+0.18*dance-held)*relax
	}
	v *= unitOf(rhythmStep(hitSpring, st.tb-0.12*b.u))
	return max(v+h.barKick(x), 0)
}

// skyline is the row of bars across the stage: each has a height of its own, its cap that floats above it and its reflection in the
// floor.
func (h *hall) skyline() {
	if !shows(kindSkyline) {
		return
	}
	g, st := &h.g, &h.st
	cs, p, r := h.cs, h.p, h.r
	width := g.pitch * 0.56
	x0 := r.X + (r.W-float32(g.bars)*g.pitch)/2
	for i := range g.bars {
		x := x0 + (float32(i)+0.5)*g.pitch
		bar := newRhythmBar(i, g.bars)
		height := clampf(h.barHeight(&bar, x)*g.maxBar, 2, g.maxBar*1.12)
		tone := h.barTone(bar.u)
		alpha := 0.42 + 0.2*st.energy + 0.1*st.lit
		if h.theme.Dark {
			alpha += 0.08
		}
		p.Fill(ui.Rect{X: x - width/2, Y: g.foot - height, W: width, H: height}, tone.Alpha(alpha), width/2)
		// The lit top of the bar.
		p.Fill(ui.Rect{X: x - width/2, Y: g.foot - height, W: width, H: min(max(height*0.3, 5), height)}, mix(tone, white, 0.3).Alpha(0.5*alpha), width/2)
		if shows(kindCaps) {
			gap := bar.gap(st.phase, st.live)
			p.Fill(ui.Rect{X: x - width/2, Y: g.foot - height - gap - 3, W: width, H: 3}, mix(tone, cs.OnSurface, 0.25).Alpha(0.7), 1.5)
		}
		if shows(kindReflections) {
			p.Fill(ui.Rect{X: x - width/2, Y: g.foot + 2, W: width, H: min(height*0.3, 16)}, tone.Alpha(0.1), width/2)
		}
	}
}

// lampLevel is how brightly lamp i of the rig burns, from 0 to 1: it burns as the groove plays, breathing a little; as the piece ends
// well the lamps go out one after another from the sides in, and the middle one stays, dim; as it fails they flicker and then burn
// steadily, the middle one the more, in the colour of the error; as it is cancelled they dim, and hold; where the removal waits only
// the middle one burns, and swells and fades slowly.
func (h *hall) lampLevel(i int) float32 {
	g, st := &h.g, &h.st
	n := g.lamps
	centre := i == n/2
	run := rhythmLamp(i, st.phase, st.live)
	switch st.story {
	case storyRun:
		return run * st.run
	case storyDone:
		rank := float32(min(i, n-1-i))
		out := unitOf(rhythmStep(lampSpring, st.te-0.3-0.14*rank))
		keep := float32(0)
		if centre {
			keep = 0.6
		}
		return run*(1-out) + keep*out
	case storyFail:
		seed := uint32(i) + 0x51C //nolint:gosec // A lamp is one of a few.
		settle := unitOf(rhythmStep(lampSpring, st.te-0.9))
		steady := float32(0.16)
		if centre {
			steady = 0.7
		}
		return rhythmFlicker(st.te, seed)*run*(1-settle) + steady*settle
	case storyCancel:
		return run * (1 - 0.7*st.cancel)
	}
	if centre {
		return 0.3 + 0.1*st.energy*turns(st.phase*0.25)
	}
	return 0.05
}

// rig is the truss across the stage with the lamps that hang from it, each throwing a beam that sweeps as the groove plays and holds
// where it was as the piece is cancelled, and the pool that it makes on the floor.
func (h *hall) rig() {
	g, st := &h.g, &h.st
	cs, p, r := h.cs, h.p, h.r
	n := g.lamps
	truss := mix(cs.OutlineVariant, cs.OnSurfaceVariant, 0.3)
	if shows(kindTruss) {
		p.Fill(ui.Rect{X: r.X + g.curtain*0.6, Y: g.rigY, W: r.W - g.curtain*1.2, H: 3.5}, truss.Alpha(0.85), 1.75)
	}
	if shows(kindLeds) {
		// The small lights along the truss chase one another, and go out with the lamps.
		left, right := r.X+g.curtain*0.6+8, r.X+r.W-g.curtain*0.6-8
		count := max(int((right-left)/10), 6)
		for i := range count {
			u := float32(i) / float32(count-1)
			x := left + u*(right-left)
			wave := 0.5 + 0.5*turns(st.phase*1.1-float64(u)*3)
			level := unitOf(0.25 + 0.75*st.live*wave)
			col := mix(cs.OutlineVariant, h.barTone(u), unitOf(level*st.lit))
			p.Fill(ui.Rect{X: x - 1.4, Y: g.rigY + 0.35, W: 2.8, H: 2.8}, col, 1.4)
		}
	}
	for i := range n {
		x := r.X + r.W*float32(i+1)/float32(n+1)
		y := g.rigY + 14
		level := h.lampLevel(i)
		phase, live := st.phase, st.live
		if st.story == storyCancel || st.story == storyFail {
			// They hold where they were as the piece stopped, and then relax to where the lamps stand at rest.
			phase, live = st.frozen, 1-unitOf(rhythmStep(settleSpring, st.te-0.6))
		}
		aim := rhythmAim(i, n, phase, live)
		u := float32(i) / float32(max(n-1, 1))
		tone := h.barTone(u)
		if st.story == storyDone {
			tone = mix(tone, cs.Tertiary, 0.6)
		}
		if shows(kindBeams) && level > 0.02 {
			h.beam(x, y, aim, level, tone)
		}
		if shows(kindTruss) {
			// The clamp, the body of the lamp and its lens.
			p.Fill(ui.Rect{X: x - 1.5, Y: g.rigY + 3, W: 3, H: 5}, truss.Alpha(0.85), 1)
			body := mix(cs.OutlineVariant, cs.SurfaceContainerHighest, 0.3)
			p.Fill(ui.Rect{X: x - 8, Y: y - 6, W: 16, H: 11}, body, 4)
			p.Border(ui.Rect{X: x - 8, Y: y - 6, W: 16, H: 11}, cs.Outline.Alpha(0.5), 1, 4)
			lens := mix(cs.OutlineVariant, tone, unitOf(level))
			if level > 0.05 {
				halo := 8 + 4*level
				p.Fill(ui.Rect{X: x - halo, Y: y + 1 - halo, W: 2 * halo, H: 2 * halo}, tone.Alpha(0.2*min(level, 1)), halo)
			}
			p.Fill(ui.Rect{X: x - 4, Y: y - 2, W: 8, H: 6}, mix(lens, white, 0.35*min(level, 1)), 3)
		}
	}
}

// beamCones are the three cones that make a beam, one inside the other: how wide each is at the lamp and how much wider it grows
// for each dp that it falls, and how much of the light of the lamp it holds. The core is narrow and bright, and the haze around it wide
// and faint.
var beamCones = [...]struct{ w, spread, k float32 }{{5, 0.05, 1}, {14, 0.15, 0.55}, {28, 0.3, 0.34}}

// beamSlice is how tall a slice of a beam is, in dp.
const beamSlice = 6

// beam draws the beam of the lamp at (x, y), aimed aim radians from the upright with level of its light, in tone: the three cones of
// beamCones, each a stack of upright slices that lean with the aim and widen as they fall, brightest by the lamp and fading toward the
// floor, where the beam makes a pool. A turned shape would be one op for each cone but costs by the pixel of its bounds, and nine
// beams of it cost most of a frame; the slices cost a few hundred small fills, which are cheap.
func (h *hall) beam(x, y, aim, level float32, tone style.Color) {
	g := &h.g
	p := h.p
	length := g.foot - y
	lean := float32(math.Tan(float64(aim)))
	a := 0.3 * min(level, 1.2)
	if h.theme.Dark {
		a = 0.34 * min(level, 1.2)
		tone = mix(tone, white, 0.25)
	}
	slices := max(int(length/beamSlice), 1)
	step := length / float32(slices)
	for _, cone := range beamCones {
		for k := range slices {
			d := (float32(k) + 0.5) * step
			w := cone.w + d*cone.spread
			fall := 1 - 0.6*d/length
			p.Fill(ui.Rect{X: x + d*lean - w/2, Y: y + float32(k)*step, W: w, H: step}, tone.Alpha(a*cone.k*fall), 0)
		}
	}
	if shows(kindPools) {
		foot := x + length*lean
		wide := 34 + length*beamCones[2].spread
		p.Fill(ui.Rect{X: foot - wide/2, Y: g.foot - 4, W: wide, H: 10}, tone.Alpha(0.2*min(level, 1)), 5)
		p.Fill(ui.Rect{X: foot - wide/4, Y: g.foot - 2, W: wide / 2, H: 6}, tone.Alpha(0.2*min(level, 1)), 3)
	}
}

// curtains are the two curtains at the sides of the stage: folds that sway as the music plays, that draw a little as the piece ends well
// (so that the stage looks closed on it) and shake as it fails.
func (h *hall) curtains() {
	if !shows(kindCurtains) {
		return
	}
	g, st := &h.g, &h.st
	cs, p, r := h.cs, h.p, h.r
	closing := float32(0)
	shake := float32(0)
	switch st.story {
	case storyDone:
		closing = 0.55 * rhythmStep(settleSpring, st.te-0.5)
	case storyFail:
		// The shake is over within two seconds, and is none after it.
		if st.te < 2 {
			shake = float32(math.Exp(float64(-5*st.te))) * turns(float64(11*st.te))
		}
	}
	base := mix(cs.SurfaceContainerHighest, cs.PrimaryContainer, 0.5)
	top := g.head - 4
	height := g.foot - top
	for side := range 2 {
		width := g.curtain * (1 + closing)
		pleats := max(int(width/9), 2)
		x := r.X
		if side == 1 {
			x = r.X + r.W - width
		}
		cursor := x
		for k := range pleats {
			wide := width / float32(pleats) * (1 + 0.14*rhythmFold(st.phase, st.live, k, side) + 0.22*shake)
			if k == pleats-1 {
				wide = max(x+width-cursor, 1)
			}
			col := shade(base, 0.06)
			if k%2 == 1 {
				col = shade(base, -0.05)
			}
			p.Fill(ui.Rect{X: cursor, Y: top, W: wide + 0.5, H: height}, col, 0)
			// The light of the fold, along one of its edges.
			p.Fill(ui.Rect{X: cursor, Y: top, W: 1.2, H: height}, white.Alpha(0.14), 0)
			cursor += wide
		}
		// The valance, which the curtains hang from.
		p.Fill(ui.Rect{X: x - 1, Y: top, W: width + 2, H: 7}, shade(base, 0.2), 3)
	}
}

// speakers are the two stacks at the ends of the stage, where there is room for them: a cabinet with a tweeter that shivers and a
// woofer that pumps with the beat, a ring that spreads from each cone as it pumps, and a light that shows how the stage is. They
// breathe as the groove plays, rattle as the piece fails and then lie still, and lie still at rest.
func (h *hall) speakers() {
	g, st := &h.g, &h.st
	cs, p, r := h.cs, h.p, h.r
	if !shows(kindSpeakers) || g.speaker < 56 {
		return
	}
	width := g.speaker
	height := min(g.high*0.8, 180)
	top := g.foot - 8 - height
	pump := rhythmPump(st.phase, st.live)
	kick := max(st.beat, 0)
	tone := h.barTone(0.5)
	// The rattle of a failure is over within three seconds, and is none after it.
	rattle := float32(0)
	if st.story == storyFail && st.te < 3 {
		rattle = 2.2 * float32(math.Exp(float64(-3*st.te)))
	}
	for side := range 2 {
		x := r.X + g.curtain*0.7
		if side == 1 {
			x = r.X + r.W - g.curtain*0.7 - width
		}
		cab := ui.Rect{X: x, Y: top, W: width, H: height}
		// A shadow that a stack of offset shapes makes: the blur of a real one is the dearest thing that a picture can draw.
		p.Fill(ui.Rect{X: cab.X - 2, Y: cab.Y + 4, W: cab.W + 4, H: cab.H + 2}, black.Alpha(0.07), 16)
		p.Fill(ui.Rect{X: cab.X - 1, Y: cab.Y + 2, W: cab.W + 2, H: cab.H + 1}, black.Alpha(0.08), 15)
		p.Fill(cab, cs.SurfaceContainerHigh, 14)
		p.Fill(ui.Rect{X: x + 8, Y: top + 3, W: width - 16, H: 3}, white.Alpha(0.14), 1.5)
		p.Border(cab, cs.OutlineVariant.Alpha(0.7), 1, 14)
		light := ui.Rect{X: x + width/2 - 2.5, Y: top + 12, W: 5, H: 5}
		p.Fill(ui.Rect{X: light.X - 3, Y: light.Y - 3, W: 11, H: 11}, tone.Alpha(0.25*st.lit), 5.5)
		p.Fill(light, mix(cs.OutlineVariant, tone, st.lit), 2.5)
		shiver := rhythmShiver(st.phase, st.live, side) + rattle*turns(float64(23*st.te))
		h.cone(point{x + width/2 + shiver, top + height*0.28}, width*0.18, 1+0.03*pump+0.04*kick, 0.5*pump, tone, st.lit)
		h.cone(point{x + width/2, top + height*0.68}, width*0.37, 1+0.07*pump+0.1*kick, pump, tone, st.lit)
		// The grille between them.
		for k := range 3 {
			p.Fill(ui.Rect{X: x + 14, Y: top + height*0.45 + float32(k)*4, W: width - 28, H: 1.4}, cs.OutlineVariant.Alpha(0.55), 0.7)
		}
	}
}

// cone draws a speaker cone of radius dp at c, whose cone is grown by grow, with a ring around it that spreads by pulse, in tone as
// lit as it says: the rim, the surround, the cone and its dust cap.
func (h *hall) cone(c point, radius, grow, pulse float32, tone style.Color, lit float32) {
	cs, p := h.cs, h.p
	disc := func(k float32, col style.Color) {
		reach := radius * k
		p.Fill(ui.Rect{X: c.x - reach, Y: c.y - reach, W: 2 * reach, H: 2 * reach}, col, reach)
	}
	if pulse > 0.04 {
		reach := radius * (1.04 + 0.2*pulse)
		p.Border(ui.Rect{X: c.x - reach, Y: c.y - reach, W: 2 * reach, H: 2 * reach}, tone.Alpha(0.45*pulse), 1.5, reach)
	}
	p.Border(ui.Rect{X: c.x - radius, Y: c.y - radius, W: 2 * radius, H: 2 * radius}, cs.Outline.Alpha(0.55), 2, radius)
	disc(0.86, cs.SurfaceContainerHighest)
	disc(0.66*grow, mix(cs.SurfaceContainerHighest, cs.OnSurfaceVariant, 0.3))
	disc(0.3*grow, mix(cs.OnSurfaceVariant, tone, lit).Alpha(0.7))
}

// floor is the line of the floor under the lanes, which the lights of the stage reach.
func (h *hall) floor() {
	g := &h.g
	h.p.Fill(ui.Rect{X: h.r.X, Y: g.foot - 0.5, W: h.r.W, H: 1}, h.cs.OutlineVariant.Alpha(0.6), 0)
}
