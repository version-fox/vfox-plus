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

// The lanes of the rhythm (rhythm.go): the lane of glass in the middle of the stage, where the piece plays, with its lamp, its ladders
// of lights, its pads and the conductor above them; and the short lanes at its sides, one for each removal that ended and each that
// waits. A lane is a channel strip of a mixing desk: what each shows is what the application knows of its removal, which is the
// plugin, the version and how it stands.

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// The largest sizes that the conductor takes of the atlas of the toolkit: the mask of its shape in dp, and its initial in pixels.
const (
	conductorMask  = 64
	conductorGlyph = 80
)

// storyOf is how a task of that status stands.
func storyOf(status string) rhythmStory {
	switch status {
	case scene.StatusRunning:
		return storyRun
	case scene.StatusSucceeded:
		return storyDone
	case scene.StatusFailed:
		return storyFail
	case scene.StatusCancelled:
		return storyCancel
	}
	return storyQueued
}

// storyIcon is the icon that a story has: what runs is the removal, and the rest says how it ended or that it waits.
func storyIcon(story rhythmStory) string {
	switch story {
	case storyDone:
		return "check"
	case storyFail:
		return "error"
	case storyCancel:
		return "cancel"
	case storyRun:
		return "uninstall"
	}
	return "queued"
}

// panelColour is the colour of the glass of a lane.
func (h *hall) panelColour() style.Color {
	cs := h.cs
	return mix(cs.SurfaceContainerHigh, cs.SurfaceContainerHighest, 0.35)
}

// lanes draws the short lanes, and then the lane that plays.
func (h *hall) lanes() {
	g, st := &h.g, &h.st
	f := h.f
	pipe := f.spec.Pipeline
	skipEnded, skipQueue := 0, 0
	if pipe.Current == nil && len(pipe.Ended) > 0 {
		skipEnded = 1
	}
	if !f.has && st.story == storyQueued {
		skipQueue = 1
	}
	if shows(kindCards) {
		ended, queue := pipe.Ended[min(skipEnded, len(pipe.Ended)):], pipe.Queue[min(skipQueue, len(pipe.Queue)):]
		for j := 0; j < min(len(ended), g.sides); j++ {
			h.card(g.cardAt(0, j), ended[j], 0, j)
		}
		for j := 0; j < min(len(queue), g.sides); j++ {
			h.card(g.cardAt(1, j), queue[j], 1, j)
		}
	}
	h.mainLane()
}

// glassLane draws the glass of a lane: its shadow, its panel, the tint of its light and its rim, lit as glow says (0 to 1) in tone; a
// lane that is tinted by its story takes tint of tone (0 to 1) more.
func (h *hall) glassLane(box ui.Rect, radius float32, tone style.Color, glow, tint float32) {
	cs, p := h.cs, h.p
	// A shadow that offset shapes make, as the speakers have.
	p.Fill(ui.Rect{X: box.X - 1, Y: box.Y + 4, W: box.W + 2, H: box.H}, black.Alpha(0.08), radius+1)
	p.Fill(ui.Rect{X: box.X, Y: box.Y + 2, W: box.W, H: box.H}, black.Alpha(0.09), radius)
	p.Fill(box, h.panelColour(), radius)
	if a := tint + 0.14*glow; a > 0.01 {
		p.Fill(box, tone.Alpha(min(a, 0.5)), radius)
	}
	if glow > 0.01 {
		p.Border(ui.Rect{X: box.X - 4, Y: box.Y - 4, W: box.W + 8, H: box.H + 8}, tone.Alpha(0.12*glow), 4, radius+4)
		p.Border(ui.Rect{X: box.X - 2, Y: box.Y - 2, W: box.W + 4, H: box.H + 4}, tone.Alpha(0.38*glow), 3, radius+2)
	}
	p.Fill(ui.Rect{X: box.X + radius*0.6, Y: box.Y + 2.5, W: box.W - radius*1.2, H: 1.6}, white.Alpha(0.2), 0.8)
	p.Border(box, mix(cs.OutlineVariant, tone, 0.2+0.7*glow).Alpha(0.6+0.35*glow), 1.2, radius)
}

// lamp draws the lamp of a lane at c: a disc in the colour of its story that burns as it says (0 to 1), with the icon of the story.
func (h *hall) lamp(c point, radius float32, story rhythmStory, tone style.Color, burn float32) {
	if !shows(kindLamps) {
		return
	}
	cs, p := h.cs, h.p
	disc := func(r float32, col style.Color) {
		p.Fill(ui.Rect{X: c.x - r, Y: c.y - r, W: 2 * r, H: 2 * r}, col, r)
	}
	if burn > 0.05 {
		disc(radius+4, tone.Alpha(0.2*burn))
	}
	disc(radius, mix(cs.SurfaceContainerHighest, tone, 0.25+0.75*burn))
	h.storyGlyph(story, c.x, c.y, radius*1.3, mix(cs.OnSurfaceVariant, cs.OnPrimary, burn))
}

// ladderSegments is how many of the segments of a ladder of n are lit at level (0 to 1), and how far up its cap floats.
func ladderSegments(level float32, n int) float32 { return clampf(level, 0, 1) * float32(n) }

// ladder draws a column of lights: n segments from the bottom of box, as many lit as the level says, in the colours of the stage, with
// the cap above them that floats, and a dim light where one is off. flick dims the lit ones, as a failing light does.
func (h *hall) ladder(box ui.Rect, n int, segH, gap, level, capAt, flick float32) {
	cs, p := h.cs, h.p
	lit := ladderSegments(level, n)
	off := mix(h.panelColour(), cs.OutlineVariant, 0.35)
	for k := range n {
		y := box.Y + box.H - float32(k+1)*segH - float32(k)*gap
		q := float32(k) / float32(max(n-1, 1))
		seg := ui.Rect{X: box.X, Y: y, W: box.W, H: segH}
		switch {
		case float32(k) < lit-1 || (float32(k) < lit && lit-float32(k) >= 0.5):
			tone := h.barTone(q)
			p.Fill(seg, mix(tone, white, 0.12*q).Alpha(min(1, 0.55+0.45*flick)), 1.8)
		case float32(k) < lit:
			// The segment that the level is in the middle of is dimmer.
			p.Fill(seg, h.barTone(q).Alpha(0.45*flick), 1.8)
		case shows(kindCaps) && float32(k) == float32(int(lit+capAt)):
			p.Fill(seg, mix(h.barTone(q), cs.OnSurface, 0.3).Alpha(0.75*min(flick+0.3, 1)), 1.8)
		default:
			p.Fill(seg, off, 1.8)
		}
	}
}

// columnLevel is how far up column col of the ladders of the main lane stands, from 0 to 1, and how far up its cap floats, as the
// story says: the groove dances it; a piece that ended well sinks it, one by one, a piece that failed holds it for a moment and
// then lets it fall to where it sticks, and one that was cancelled holds and relaxes.
func (h *hall) columnLevel(col int) (level, capAt float32) {
	st := &h.st
	seed := uint32(0xA0 + col) //nolint:gosec // A column is one of two.
	level = rhythmLevel(seed, st.phase, st.live)
	capAt = rhythmCap(seed, st.phase, st.live)
	switch st.story {
	case storyDone:
		level *= 1 - unitOf(rhythmStep(sinkSpring, st.te-0.14-0.12*float32(col)))
	case storyFail:
		held := rhythmLevel(seed, st.frozen, 1)
		level = held + (0.6+0.12*float32(col)-held)*rhythmStep(sinkSpring, st.te-0.5)
		capAt = 1
	case storyCancel:
		held := rhythmLevel(seed, st.frozen, 1)
		level = held + (0.34-held)*rhythmStep(settleSpring, st.te-0.45)
		capAt = 1
	case storyQueued, storyIdle:
		level = 0
		capAt = 0
	}
	return level, capAt
}

// mainLane draws the lane that plays: its glass, its lamp, the two ladders of lights, the pads, and the staff with its rest mark where
// the piece is silent.
func (h *hall) mainLane() {
	g, st, l := &h.g, &h.st, &h.lane
	cs, p, f := h.cs, h.p, h.f
	box := g.main
	tone := h.mainTone()
	flick := float32(1)
	if st.story == storyFail {
		flick = rhythmFlicker(st.te, 0x1A9E)
	}
	glow := st.run*0.7 + st.fail*0.8*flick + 0.35*st.lit + 0.3*st.near*rhythmBump(st.px-g.cx, g.main.W*0.9)
	if st.story == storyQueued {
		glow = 0.15 + 0.2*(0.5+0.5*st.energy*turns(st.phase*0.25))
	}
	h.glassLane(box, 18, tone, min(glow, 1.2), 0.03)
	h.lamp(l.lamp, 10, st.story, tone, min(0.35+0.65*max(st.run, st.fail*flick, st.done, 0.5*st.cancel), 1))
	// The two ladders of lights.
	colW := (l.ladder.W - 8) / 2
	if shows(kindLadders) {
		for col := range 2 {
			level, capAt := h.columnLevel(col)
			h.ladder(ui.Rect{X: l.ladder.X + float32(col)*(colW+8), Y: l.ladder.Y, W: colW, H: l.ladder.H}, l.segments, l.segH, l.segGap, level, capAt, flick)
		}
	}
	h.rest(l.ladder)
	h.pads(tone, flick)
	_ = cs
	_ = p
	_ = f
}

// rest draws the staff in box with the mark of what the piece is: the half rest of one that ended well, the whole rest of one that waits
// or is not there, the pause of one that was cancelled.
func (h *hall) rest(box ui.Rect) {
	if !shows(kindRest) {
		return
	}
	st := &h.st
	cs, p := h.cs, h.p
	var vis float32
	switch st.story {
	case storyDone:
		vis = unitOf(rhythmStep(afterglowSpec, st.te-0.75))
	case storyCancel:
		vis = unitOf(rhythmStep(afterglowSpec, st.te-0.5))
	case storyQueued:
		vis = 0.7 + 0.3*st.energy*turns(st.phase*0.25)
	case storyIdle:
		vis = 1
	}
	if vis < 0.01 {
		return
	}
	space := min((box.H-6)/4, 7)
	top := box.Y + (box.H-4*space)/2
	cx := box.X + box.W/2
	line := cs.OnSurfaceVariant.Alpha(0.34 * vis)
	for k := range 5 {
		p.Fill(ui.Rect{X: box.X + 2, Y: top + float32(k)*space, W: box.W - 4, H: 1}, line, 0)
	}
	mark := mix(cs.OnSurfaceVariant, h.mainTone(), 0.5).Alpha(0.9 * vis)
	switch st.story {
	case storyDone:
		// The half rest sits on the middle line.
		p.Fill(ui.Rect{X: cx - 9, Y: top + 2*space - 4.6, W: 18, H: 4.6}, mark, 1.2)
	case storyCancel:
		// The pause: two bars.
		p.Fill(ui.Rect{X: cx - 8, Y: top + space*0.4, W: 5.5, H: space * 3.2}, mark, 2)
		p.Fill(ui.Rect{X: cx + 2.5, Y: top + space*0.4, W: 5.5, H: space * 3.2}, mark, 2)
	default:
		// The whole rest hangs from the line above the middle one.
		p.Fill(ui.Rect{X: cx - 9, Y: top + space + 1, W: 18, H: 4.6}, mark, 1.2)
	}
	if st.story == storyDone {
		// The double bar of the end, in the lane.
		x := box.X + box.W - 1
		p.Fill(ui.Rect{X: x - 5.5, Y: top, W: 1.5, H: 4 * space}, mark, 0)
		p.Fill(ui.Rect{X: x - 2.5, Y: top, W: 3, H: 4 * space}, mark, 1)
	}
}

// pads draws the four pads at the foot of the main lane: keys that light in a pattern as the groove plays, go down as a hit lands on
// them or a press holds them, past where they stood as they come back, and shine in the colour of the story.
func (h *hall) pads(tone style.Color, flick float32) {
	if !shows(kindPads) {
		return
	}
	st, l := &h.st, &h.lane
	cs, p := h.cs, h.p
	for i, pad := range l.pads {
		d := st.dip[i]
		lit := rhythmPad(st.phase, st.live, i)*0.9*st.run + 0.55*st.flash[i]
		width, height := pad.W*(1+0.05*d), (pad.H-3)*(1-0.1*d)
		face := ui.Rect{X: pad.X + (pad.W-width)/2, Y: pad.Y + (pad.H - 3 - height) + 3*min(d, 1), W: width, H: height}
		side := ui.Rect{X: pad.X, Y: pad.Y + 3, W: pad.W, H: pad.H - 3}
		glow := mix(h.panelColour(), tone, min(lit, 1)*flick)
		background := mix(cs.SurfaceContainerHighest, cs.SurfaceContainer, 0.2)
		background = mix(background, tone, min(0.16*st.lit+0.84*min(lit, 1), 1)*flick)
		if st.story == storyDone {
			background = mix(background, cs.TertiaryContainer, 0.6*st.done*(1-min(lit, 1)))
		}
		if lit > 0.05 {
			p.Fill(ui.Rect{X: side.X - 3, Y: side.Y - 3, W: side.W + 6, H: side.H + 6}, tone.Alpha(min(0.3*lit, 0.4)), 10)
		}
		p.Fill(side, shade(glow, 0.3), 9)
		p.Fill(face, background, 9)
		p.Fill(ui.Rect{X: face.X + 4, Y: face.Y + 2, W: max(face.W-8, 1), H: max(face.H*0.28, 3)}, white.Alpha(0.16+0.1*lit), 5)
	}
}

// card draws a short lane: a removal that ended (at the left) or waits (at the right), with its lamp, its ladder, its version and its
// plugin. It comes in rising from the floor, and lights as the pointer is near it.
func (h *hall) card(box ui.Rect, parcel scene.Parcel, side, j int) {
	g, st := &h.g, &h.st
	cs, p, f := h.cs, h.p, h.f
	story := storyOf(parcel.Status)
	tone := h.tone(story)
	// A card comes in one after another from the middle, and the ones that were already there are where they were.
	rise := 1 - unitOf(rhythmStep(hitSpring, st.tb-0.08-0.06*float32(j)-0.04*float32(side)))
	box.Y += 14 * rise
	near := st.near * rhythmBump(st.px-(box.X+box.W/2), box.W*1.2)
	glow := 0.2*boolf(story == storyFail) + 0.9*near
	tint := float32(0.1)
	switch story {
	case storyDone:
		tint = 0.2
	case storyFail:
		tint = 0.22
	}
	if story == storyQueued {
		glow += 0.12 + 0.12*(0.5+0.5*st.energy*turns(st.phase*0.25+0.2*float64(j)))
	}
	h.glassLane(box, 14, tone, glow, tint)
	lampAt := point{box.X + box.W/2, box.Y + 15}
	burn := float32(0.7)
	if story == storyQueued {
		burn = 0.35
	}
	h.lamp(lampAt, 8, story, tone, burn)
	// The ladder: a done lane is dark, a failed one is stuck high in the colour of the error, a cancelled one is held low, and one that
	// waits holds its breath in its lowest light.
	segH, gap := float32(5), float32(2)
	area := ui.Rect{X: box.X + 10, Y: box.Y + 30, W: box.W - 20, H: box.H - 30 - 34}
	n := max(int((area.H+gap)/(segH+gap)), 3)
	var level float32
	switch story {
	case storyFail:
		level = 0.62
	case storyCancel:
		level = 0.34
	case storyQueued:
		level = (0.5 + 0.5*(0.5+0.5*st.energy*turns(st.phase*0.25+0.2*float64(j)))) / float32(n)
	case storyDone:
		level = 0.5 / float32(n)
	}
	if shows(kindLadders) {
		// A card lights its segments in its own colour, not those of the stage.
		off := mix(h.panelColour(), cs.OutlineVariant, 0.35)
		lit := level * float32(n)
		for k := range n {
			y := area.Y + area.H - float32(k+1)*segH - float32(k)*gap
			seg := ui.Rect{X: area.X, Y: y, W: area.W, H: segH}
			switch {
			case float32(k) < lit:
				col := tone
				if story == storyDone {
					col = cs.Tertiary
				}
				p.Fill(seg, mix(col, white, 0.1).Alpha(0.9), 1.8)
			default:
				p.Fill(seg, off, 1.8)
			}
		}
	}
	// What it is: the version above the plugin.
	ink := cs.OnSurface
	size := 11 * f.text
	version := h.fit(parcel.Version, size, 700, box.W-8)
	h.label(version.text, box.X+box.W/2, box.Y+box.H-24*f.text/1.3, version.size, 700, ink)
	sdk := h.fit(parcel.Sdk, size*0.9, 500, box.W-8)
	h.label(sdk.text, box.X+box.W/2, box.Y+box.H-11*f.text/1.3, sdk.size, 500, cs.OnSurfaceVariant)
	_ = g
}

// boolf is 1 for true and 0 for false.
func boolf(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

// conduct draws the conductor above the ladders of the main lane: the shape of the plugin in its colours with its initial, which
// sways with the beat, leans toward the pointer, swells as a hit lands, bows as the piece ends well, stops in the middle of a beat and
// slumps as it fails and sets its baton down as it is cancelled; and the baton, which beats with a trail behind it.
func (h *hall) conduct() {
	g, st, l, sc := &h.g, &h.st, &h.lane, h.sc
	f, cs, p := h.f, h.cs, h.p
	if !shows(kindConductor) {
		return
	}
	size := float32(math.Round(float64(l.size)))
	if size < 28 {
		return
	}
	cubics, background, foreground, initial := shapes.ShapeCookie9.Cubics, cs.PrimaryContainer, cs.OnPrimaryContainer, ""
	opacity := float32(0.55)
	if st.has && st.main.Sdk != "" {
		cubics = kit.DecorativeShape(st.main.Sdk).Cubics
		background, foreground = kit.AvatarColorsIn(cs, st.main.Sdk)
		initial = kit.Initial(st.main.Sdk)
		opacity = 1
		if st.story == storyQueued {
			opacity = 0.8
		}
	}
	turn, grow, bob := rhythmPose(st.phase, st.live, st.look, st.beat)
	baton := rhythmBaton(st.phase, st.live)
	switch st.story {
	case storyDone:
		// The bow at the last chord, and the baton that comes down.
		grow -= 0.1 * beatBlow.at(st.te)
		baton += (batonDone - baton) * rhythmStep(settleSpring, st.te-0.2)
	case storyFail:
		// It stops in the middle of the beat, and then the shape slumps and the baton falls.
		held := rhythmBaton(st.frozen, 1)
		fall := rhythmStep(settleSpring, st.te-0.5)
		baton = held + (batonFail-held)*fall
		turn += 0.22 * fall
		bob += 5 * fall
	case storyCancel:
		held := rhythmBaton(st.frozen, 1)
		baton = held + (batonCancel-held)*rhythmStep(settleSpring, st.te-0.45)
		opacity *= 1 - 0.12*st.cancel
	case storyQueued, storyIdle:
		baton = batonWaits
	}
	home := point{float32(math.Round(float64(l.conductor.x))), float32(math.Round(float64(l.conductor.y)))}
	home.y += bob
	small := min(size, conductorMask)
	matrix := ui.Rotation(turn * 180 / math.Pi).Then(ui.Scaling(grow*size/small, grow*size/small))
	box := ui.Rect{X: home.x - small/2, Y: home.y - small/2, W: small, H: small}
	// A ring around the plugin in the colour of the piece, which swells as the beat lands.
	ring := size/2 + 5 + 3*max(st.beat, 0)
	tone := h.mainTone()
	p.Border(ui.Rect{X: home.x - ring, Y: home.y - ring, W: 2 * ring, H: 2 * ring}, tone.Alpha(0.15+0.4*max(st.run, st.fail)+0.25*max(st.beat, 0)), 2, ring)
	transformed(p, matrix, home.x, home.y, func() {
		p.FillPath(kit.AppendShape(&sc.path, cubics, box, 0, 1), background.Alpha(opacity))
	})
	if initial != "" {
		h.label(initial, home.x, home.y, min(size*(kit.InitialScale(st.main.Sdk)+0.03), conductorGlyph/max(p.Scale(), 1)), 800, foreground.Alpha(opacity))
	}
	h.baton(point{home.x + size*0.66, home.y + size*0.2}, size*0.95, baton, tone)
	_ = g
	_ = f
}

// Where the baton rests, in radians from the upright (positive to the right): up and a little out where the piece waits, out and a
// little down where it ended well or was cancelled, and dropped where it failed.
const (
	batonWaits  = 0.35
	batonDone   = 1.35
	batonCancel = 1.25
	batonFail   = 2.0
)

// baton draws the baton held at hand, length long, at angle radians from the upright: a chain of dots, thicker at the hand than at the
// tip, with the tip that shines and the places that the tip was a moment ago, as the clock beats it. (A turned bar would cost by the pixel
// of the box that turns it, which is the whole of the room that the baton sweeps.)
func (h *hall) baton(hand point, length, angle float32, tone style.Color) {
	if !shows(kindBaton) {
		return
	}
	st := &h.st
	cs, p := h.cs, h.p
	stick := mix(cs.OnSurface, tone, 0.35)
	sin, cos := float32(math.Sin(float64(angle))), float32(math.Cos(float64(angle)))
	if st.story == storyRun || st.energy*st.live > 0.05 {
		for k := 3; k >= 1; k-- {
			back := rhythmBaton(st.phase-0.045*float64(k), st.live)
			c := point{hand.x + length*float32(math.Sin(float64(back))), hand.y - length*float32(math.Cos(float64(back)))}
			p.Fill(ui.Rect{X: c.x - 3.5, Y: c.y - 3.5, W: 7, H: 7}, tone.Alpha(0.15*float32(4-k)*st.live), 3.5)
		}
	}
	steps := max(int(length/1.5), 3)
	for k := range steps + 1 {
		d := length * float32(k) / float32(steps)
		size := 3.6 - 1.4*d/length
		p.Fill(ui.Rect{X: hand.x + d*sin - size/2, Y: hand.y - d*cos - size/2, W: size, H: size}, stick.Alpha(0.95), size/2)
	}
	p.Fill(ui.Rect{X: hand.x + length*sin - 3.2, Y: hand.y - length*cos - 3.2, W: 6.4, H: 6.4}, mix(tone, white, 0.35), 3.2)
}
