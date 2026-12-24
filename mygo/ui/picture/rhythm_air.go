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

// What is in the air of the stage of the rhythm (rhythm.go), in front of the lanes: the motes that drift in the light, the notes that
// rise from the pads as the groove plays and thin to one as the piece ends well, and what a hit throws where it lands on a pad.

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// moteCount is how many motes drift in the light of the stage.
const moteCount = 18

// air draws the motes and the notes.
func (h *hall) air() {
	h.motes()
	h.notes()
}

// motes are the specks that drift in the light: each stands where it was seeded and drifts around it by as much as the groove is
// playing, so that they stand still at rest.
func (h *hall) motes() {
	if !shows(kindMotes) {
		return
	}
	g, st := &h.g, &h.st
	cs, p, r := h.cs, h.p, h.r
	for i := range moteCount {
		m := newRhythmMote(i, st.phase, st.live, r.X+g.curtain, r.W-2*g.curtain, g.head, g.high)
		col := cs.Primary
		if i%3 == 0 {
			col = cs.Tertiary
		}
		col = mix(st.idle, mix(col, h.mainTone(), 0.5), st.lit)
		p.Fill(ui.Rect{X: m.x + m.dx - m.size/2, Y: m.y + m.dy - m.size/2, W: m.size, H: m.size}, col.Alpha(0.2+0.4*st.live*m.twinkle), m.size/2)
	}
}

// notes are the notes that rise from the pads as the groove plays: a pair every so often, which drift up through the lane and fade as
// they near the rig. As the piece ends well no new note comes, those that rose go on and fade, and one soft note is left by the rest.
// As it is cancelled they hold in the air, and fade.
func (h *hall) notes() {
	if !shows(kindNotes) {
		return
	}
	g, st, l := &h.g, &h.st, &h.lane
	f, cs, p := h.f, h.cs, h.p
	for _, n := range st.notes {
		age := h.now.Sub(n.born)
		if !f.still && (age < 0 || age >= noteLife) {
			continue
		}
		t := float32(age.Seconds())
		fade := float32(1)
		if st.story == storyCancel {
			t = min(t, float32(f.ended.Sub(n.born).Seconds()))
			fade = 1 - unitOf((st.te-0.3)/0.9)
		}
		rise, seen := rhythmRise(t, float32(noteLife.Seconds()))
		seed := rhythmHash(uint32(n.born.UnixMilli()), uint32(n.lane)) //nolint:gosec // A seed wraps.
		if f.still {
			// With less motion the notes stand where they stood, whatever the moment: a note is born at a time that depends on the frame,
			// so its place comes from its lane.
			seed = rhythmHash(0x5711, uint32(n.lane)) //nolint:gosec // A lane is one of three.
		}
		x := g.main.X + 26 + rhythmUnit(seed, 1)*(g.main.W-52) + 6*turns(float64(rise)*1.3+float64(rhythmUnit(seed, 2)))
		y0, y1 := l.pads[0].Y-6, g.head+20
		col := h.barTone(0.25 + 0.5*rhythmUnit(seed, 3))
		if n.lane == 1 {
			col = mix(col, cs.Tertiary, 0.6)
		}
		h.glyph(point{x, y0 - rise*(y0-y1)}, col, seen*fade)
	}
	if st.story == storyDone {
		// The one soft note that the end leaves, by the rest.
		vis := unitOf(rhythmStep(afterglowSpec, st.te-0.9))
		at := point{g.main.X + g.main.W*0.74, l.ladder.Y + 16 + 2*st.live*turns(st.phase*0.4)}
		h.glyph(at, cs.Tertiary, 0.6*vis)
	}
	_ = p
}

// glyph draws a note at c: its head, its stem and its flag, with a faint glow around it, as clear as alpha says.
func (h *hall) glyph(c point, col style.Color, alpha float32) {
	if alpha < 0.02 {
		return
	}
	p := h.p
	p.Fill(ui.Rect{X: c.x - 11, Y: c.y - 11, W: 22, H: 22}, col.Alpha(0.14*alpha), 11)
	p.Fill(ui.Rect{X: c.x - 5, Y: c.y - 3.5, W: 10, H: 7}, col.Alpha(alpha), 3.5)
	p.Fill(ui.Rect{X: c.x + 3.4, Y: c.y - 18, W: 1.9, H: 15.5}, col.Alpha(alpha), 0.9)
	p.Fill(ui.Rect{X: c.x + 3.4, Y: c.y - 18, W: 7, H: 3}, col.Alpha(alpha*0.9), 1.5)
}

// sparks are what a hit throws where it lands on a pad: a ring that spreads over the pad, a flash of the shape of a burst, and sparks
// that fly up and fall back, each its own from the seed of the hit.
func (h *hall) sparks() {
	if !shows(kindSparks) {
		return
	}
	st, l := &h.st, &h.lane
	f, cs, p := h.f, h.cs, h.p
	for _, hit := range st.hits {
		if !hit.sparks {
			continue
		}
		pad := l.pads[hit.pad]
		x, y, t := pad.X+pad.W/2, pad.Y, hit.since
		colour := cs.Primary
		if hit.pad != 0 && hit.strength < 0.8 {
			colour = cs.Tertiary
		}
		colour = mix(mix(colour, cs.Error, st.fail), cs.Outline, st.cancel)
		// The splash on the pad.
		if k := t / 0.2; k < 1 {
			w := pad.W * (0.55 + 0.7*k)
			p.Fill(ui.Rect{X: x - w/2, Y: y - 4, W: w, H: 4}, colour.Alpha(1-k), 2)
		}
		// The ring, which spreads over the pad as a ring over a floor does.
		if k := t / 0.45; k < 1 {
			reach := (8 + 30*rhythmOut(k)) * (0.7 + 0.3*hit.strength)
			fade := (1 - k) * (1 - k)
			p.Border(ui.Rect{X: x - reach, Y: y - reach*0.45, W: 2 * reach, H: reach * 0.9}, colour.Alpha(0.9*fade), 2.5, reach*0.45)
		}
		// The flash of the burst: a sparkle of two bars that cross, which grow and fade, and a glow where they cross. (A star of squares
		// that turn costs by the pixel of the box that holds them, and a press throws four.)
		if k := t / 0.38; k < 1 && !f.still {
			glow := colour
			if h.theme.Dark {
				glow = mix(colour, white, 0.4)
			}
			h.flash(point{float32(math.Round(float64(x))), float32(math.Round(float64(y - 8)))}, rhythmOut(t/0.3), glow, 0.55*(1-k)*(1-k))
		}
		for j := range rhythmSparks(hit.strength) {
			dx, dy, size, fade, ok := rhythmSpark(hit.seed, j, hit.strength, t)
			if !ok {
				continue
			}
			col := colour
			if j%3 == 0 {
				col = cs.Tertiary
			}
			p.Fill(ui.Rect{X: x + dx - size/2, Y: y + dy - size/2, W: size, H: size}, col.Alpha(fade), size/2)
		}
	}
}

// flash is the flash of a hit at c: a sparkle of two bars that cross, grown from half of their size by how far out says (0 to 1), with a
// glow where they cross, in col as clear as alpha says.
func (h *hall) flash(c point, out float32, col style.Color, alpha float32) {
	p := h.p
	long := 8 + 20*out
	thick := 3 + 2*out
	reach := 7 + 6*out
	p.Fill(ui.Rect{X: c.x - reach, Y: c.y - reach, W: 2 * reach, H: 2 * reach}, col.Alpha(alpha*0.5), reach)
	p.Fill(ui.Rect{X: c.x - long, Y: c.y - thick/2, W: 2 * long, H: thick}, col.Alpha(alpha), thick/2)
	p.Fill(ui.Rect{X: c.x - thick/2, Y: c.y - long, W: thick, H: 2 * long}, col.Alpha(alpha), thick/2)
}
