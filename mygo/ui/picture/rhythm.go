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

// The rhythm, the picture of the removal of a version (the family of the uninstalls): a stage where a piece of music plays and ends.
// The piece is the removal, and it is played on a lane of glass in the middle of the stage, with the plugin conducting above its
// lights; the removals that ended stand to its left as short lanes, the newest nearest, and those that wait stand to its right, the
// next one nearest. Behind them a skyline of bars dances, a rig of lamps sweeps its beams across the width of the stage, curtains
// hang at its sides and speakers breathe at its ends.
//
// The picture is honest: it knows the plugin, the version, how the removal stands, the last line that vfox said and its error, and
// nothing of how far it has come. So while the removal runs it plays a steady groove, which does not pretend to a progress: the bars
// rise and fall, the pads light in a pattern, notes drift up and the baton beats. When it ends, the music ends, in a way that tells
// how it ended and is not the groove played backwards:
//
//   - it succeeded: a last chord, the bars sink one after another each on its own spring, the lamps go out from the sides in, the
//     curtains draw, the notes thin to one, and the lane is left empty with a rest mark in the glow of the lamp that stays;
//   - it failed: a sour note, the bars stick where they were and then slump with a few of them stuck high, the lane flickers in the
//     colour of the error and stays lit in it, and the conductor stops in the middle of a beat and lets the baton fall;
//   - it was cancelled: the music pauses, the bars and the beams hold in the air and then relax, and the lane is left grey with a
//     pause mark;
//   - it waits: the lane holds its breath, and its light swells and fades slowly.
//
// The picture is awake on touch (docs/en/dev/design-system.md#awake-on-touch). What moves by itself, the bars, the lamps, the sway of
// the conductor and the curtains, moves by the phase of the clock and by as much as its energy lets it, so that it lies at its middle
// at rest: a composition that depends on how the removal ended and on nothing that touched it. What ends by itself, the end of the
// piece, a note that rises, the sparks that a hit throws and the waves that the entrance of the picture, the pointer and a press send
// along the pads, follows the time of its own and is over within the tail of the clock (the end of a piece within 1.5 s).

import (
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
)

const (
	// noteFall is how long the host keeps asking for frames for a line that vfox said, and noteBurst how long the hit that it makes
	// lasts: the same in the web interface (NOTE_FALL and NOTE_BURST of activity-model.ts), and both over within the tail of the clock
	// of the picture, which is no less than two seconds.
	noteFall  = 900 * time.Millisecond
	noteBurst = 300 * time.Millisecond
	// A note rises every noteEvery while a removal runs, and noteQuickly is what two lines of vfox are at the least apart to be two notes.
	noteEvery   = 650 * time.Millisecond
	noteQuickly = 320 * time.Millisecond
	// noteLife is how long a note of the groove takes to rise and fade: no longer than noteFall and noteBurst together.
	noteLife = noteFall + noteBurst
	// heldNotes is how many notes of what vfox said are kept.
	heldNotes = 8
)

// note is a line that vfox said, which strikes the main lane as it is said, or a note of the groove.
type note struct {
	lane int
	born time.Time
}

// addNote is notes with n, without those that are over, and at most heldNotes.
func addNote(notes []note, n note) []note {
	notes = slices.DeleteFunc(slices.Clone(notes), func(old note) bool { return n.born.Sub(old.born) >= noteFall+noteBurst })
	// A line and its progress in one go are one note.
	if len(notes) > 0 && n.born.Sub(notes[len(notes)-1].born) < noteQuickly/2 {
		return notes
	}
	notes = append(notes, n)
	return notes[max(len(notes)-heldNotes, 0):]
}

// rhythmStory is how the piece that the picture shows stands.
type rhythmStory int

// The stories of the rhythm: nothing to show, a removal that waits, one that runs, and how one ended.
const (
	storyIdle rhythmStory = iota
	storyQueued
	storyRun
	storyDone
	storyFail
	storyCancel
)

// stageGeometry is where the parts of the stage stand in a frame.
type stageGeometry struct {
	// head and foot are the top of the stage under the header and its floor, high how tall it is, and cx the middle of the picture.
	head, foot, high, cx float32
	// curtain is how wide each curtain is, and speaker how wide each speaker is, none where there is no room for it.
	curtain, speaker float32
	// main is the lane of the piece that plays, and cardW, cardH and gap are the size of the short lanes at its sides and the room
	// between them; sides is how many there are at each side.
	main         ui.Rect
	cardW, cardH float32
	gap          float32
	sides        int
	// maxBar is how tall the bars of the skyline rise at the most, and bars how many there are, pitch apart.
	maxBar, pitch float32
	bars          int
	// lamps is how many lamps the rig has, and rigY where its truss hangs.
	lamps int
	rigY  float32
}

// cardAt is the box of short lane j (the nearest to the main lane is 0) at the side side (0 is the left).
func (g *stageGeometry) cardAt(side, j int) ui.Rect {
	step := g.cardW + g.gap
	x := g.main.X - g.gap - g.cardW - float32(j)*step
	if side == 1 {
		x = g.main.X + g.main.W + g.gap + float32(j)*step
	}
	return ui.Rect{X: x, Y: g.foot - 3 - g.cardH, W: g.cardW, H: g.cardH}
}

// laneParts is where the parts of the main lane stand: the lamp, the conductor, the ladder of lights and the pads.
type laneParts struct {
	lamp                  point
	lampR                 float32
	conductor             point
	size                  float32
	ladder                ui.Rect
	pads                  [padCount]ui.Rect
	segments              int
	segH, segGap, segHigh float32
}

// stageState is what a frame of the rhythm knows beyond its geometry: how the piece stands, how long ago it ended, how awake the
// stage is, where the pointer is and what has just been hit.
type stageState struct {
	m *rhythmMemory
	// story is how the piece stands; main is the parcel that plays, which is the first that waits where nothing plays or ended, and
	// has says that there is one.
	story rhythmStory
	main  scene.Parcel
	has   bool
	// te is how long ago the piece ended, in seconds, and ts how long ago it began, which are an hour where it was long ago or the
	// picture shows no motion; tb is how long ago the picture appeared.
	te, ts, tb float32
	// energy and phase are those of the clock, live is the energy of the groove, which a piece that failed or was cancelled stops at once
	// (whatever touches the picture is still felt), and frozen is the phase at which the piece ended, where it stops what it stops.
	energy, live float32
	phase        float64
	frozen       float64
	// run, done, fail and cancel are how far the stage has gone into each state, on their own springs, and lit how brightly the stage
	// burns: as much as it runs, and as much as it is touched.
	run, done, fail, cancel, lit float32
	// px, py and near are where the pointer is, and how much it counts: as awake as the picture is while it is over it; look is
	// where it is across the stage, from -1 to 1.
	px, py, near, look float32
	// hits are the blows that landed lately, and dip, flash and beat what each pad, light and the conductor answers them.
	hits       []rhythmHit
	dip, flash [padCount]float32
	beat       float32
	// notes are those that rise by themselves.
	notes []note
	// idle is the colour of a stage that has nothing to do.
	idle style.Color
}

// hall is the scene of one frame of the rhythm: the painting, where the parts of the stage stand, what the frame knows and what it
// reuses. What it draws is a method of it, which the other pictures, whose methods are those of the painting, cannot be taken for.
type hall struct {
	*painting
	g  stageGeometry
	st stageState
	sc *rhythmScratch
	// lane is where the parts of the main lane stand.
	lane laneParts
}

// rhythm draws the rhythm.
func (s *painting) rhythm() {
	m := memoryOf(s.f.wake)
	h := hall{painting: s, sc: &m.scratch}
	h.g = s.stageGeometry()
	h.lane = h.laneParts()
	h.st = s.stageState(&h.g, &h.lane, m)
	h.backdrop()
	h.rig()
	h.curtains()
	h.speakers()
	h.lanes()
	// The motes and the notes pass behind the conductor, which they never cover, and the sparks fly in front of everything.
	h.air()
	h.conduct()
	h.floor()
	h.sparks()
	h.header()
}

// clampf is v held between lo and hi.
func clampf(v, lo, hi float32) float32 { return min(max(v, lo), hi) }

// stageGeometry is where the parts of the stage stand in this frame.
func (s *painting) stageGeometry() stageGeometry {
	f, r := s.f, s.r
	var g stageGeometry
	top, bottom := (labelRoom+22)*f.text, labelRoom*f.text+10
	g.head, g.foot = r.Y+top, r.Y+r.H-bottom
	g.high = max(g.foot-g.head, 1)
	g.cx = r.X + r.W/2
	g.curtain = clampf(r.W*0.045, 12, 54)
	mainW := clampf(r.W*0.17, 128, 212)
	g.cardW = clampf(r.W*0.07, 46, 84)
	g.gap = clampf(r.W*0.01, 6, 12)
	laneTop := g.head + 24
	g.main = ui.Rect{X: g.cx - mainW/2, Y: laneTop, W: mainW, H: max(g.foot-3-laneTop, 40)}
	g.cardH = clampf(g.main.H*0.46, 70, 118)
	half := (r.W - mainW) / 2
	if r.W >= 1000 {
		g.speaker = 88
	}
	g.sides = min(max(int((half-g.curtain-g.gap-g.speaker-12)/(g.cardW+g.gap)), 1), 3)
	g.maxBar = g.high * 0.74
	g.pitch = clampf(r.W/88, 9, 14)
	g.bars = max(int((r.W-8)/g.pitch), 8)
	g.lamps = min(max(int(math.Round(float64(r.W/150)))|1, 3), 9)
	g.rigY = g.head + 5
	return g
}

// laneParts is where the parts of the main lane stand.
func (h *hall) laneParts() laneParts {
	g := &h.g
	var l laneParts
	box := g.main
	l.lampR = 8
	l.lamp = point{box.X + 16, box.Y + 16}
	l.size = clampf(box.H*0.27, 40, 58)
	l.conductor = point{box.X + box.W/2, box.Y + 10 + l.size/2}
	padH := clampf(box.H*0.14, 22, 30)
	padW := (box.W - 24 - float32(padCount-1)*6) / padCount
	padTop := box.Y + box.H - 10 - padH
	for i := range padCount {
		l.pads[i] = ui.Rect{X: box.X + 12 + float32(i)*(padW+6), Y: padTop, W: padW, H: padH}
	}
	top := box.Y + 10 + l.size + 12
	l.ladder = ui.Rect{X: box.X + 14, Y: top, W: box.W - 28, H: max(padTop-10-top, 8)}
	l.segGap, l.segH = 2, 5
	l.segments = max(int((l.ladder.H+l.segGap)/(l.segH+l.segGap)), 3)
	l.segHigh = float32(l.segments)*(l.segH+l.segGap) - l.segGap
	return l
}

// mainOf is the parcel that plays and how it stands: the one that runs or ended last (Pipeline.Shown), or else the first that waits.
func (s *painting) mainOf() (scene.Parcel, rhythmStory, bool) {
	f := s.f
	if f.has {
		switch f.parcel.Status {
		case scene.StatusRunning:
			return f.parcel, storyRun, true
		case scene.StatusSucceeded:
			return f.parcel, storyDone, true
		case scene.StatusFailed:
			return f.parcel, storyFail, true
		case scene.StatusCancelled:
			return f.parcel, storyCancel, true
		}
		return f.parcel, storyQueued, true
	}
	if q := f.spec.Pipeline.Queue; len(q) > 0 {
		return q[0], storyQueued, true
	}
	return scene.Parcel{}, storyIdle, false
}

// stageState is what the frame knows: how the piece stands and how long ago it began and ended, the pointer and the hits.
func (s *painting) stageState(g *stageGeometry, l *laneParts, m *rhythmMemory) stageState {
	f, p, cs := s.f, s.p, s.cs
	sc := &m.scratch
	entered, pressed := m.step(s.now, p.Hovered(), p.Pressed(), f.still)
	st := stageState{m: m, energy: f.energy, phase: f.phase, idle: mix(cs.SurfaceContainerHighest, cs.OnSurfaceVariant, 0.45)}
	st.main, st.story, st.has = s.mainOf()
	const long = 3600
	st.te, st.ts, st.tb = long, long, long
	if !f.still {
		st.te = float32(elapsed(s.now, f.ended).Seconds())
		st.ts = float32(elapsed(s.now, f.since).Seconds())
		if !m.born.IsZero() {
			st.tb = float32(s.now.Sub(m.born).Seconds())
		}
	}
	st.frozen = m.frozenPhase(f.ended, f.phase)
	if f.still {
		st.frozen = 0
	}
	// How far the stage has gone into the state of the piece: the colours and the lights of a state come in on springs of effects.
	switch st.story {
	case storyRun:
		st.run = unitOf(rhythmStep(hitSpring, st.ts))
	case storyDone:
		st.done = unitOf(rhythmStep(toneSpring, st.te))
	case storyFail:
		st.fail = unitOf(rhythmStep(lampSpring, st.te))
	case storyCancel:
		st.cancel = unitOf(rhythmStep(toneSpring, st.te))
	}
	// The groove is that of the removal that plays, as much of it as the picture is awake; that of one that waits is a share of it, and
	// the groove of a piece that failed or was cancelled stops at once.
	share := float32(1)
	if st.story == storyQueued || st.story == storyIdle {
		share = waitingGroove
	}
	st.live = st.energy * m.groove(share, s.now, f.still)
	if st.story == storyFail || st.story == storyCancel {
		st.live *= 1 - unitOf(rhythmStep(lampSpring, st.te))
	}
	var burn float32
	switch st.story {
	case storyRun:
		burn = st.run
	case storyDone, storyFail, storyCancel:
		burn = 1 - max(st.done, st.fail, st.cancel)
	}
	st.lit = max(burn, 0.7*st.energy)
	if m.seen && !f.still {
		st.px, st.py, st.near = s.r.X+m.px, s.r.Y+m.py, st.energy
		st.look = clampf((st.px-g.cx)/(s.r.W/2), -1, 1) * st.near
	}
	if entered || pressed {
		pad := padCount / 2
		if m.seen {
			pad = padNear(l, st.px)
		}
		if entered {
			m.overPad = pad
		}
		if pressed {
			m.pressPad = pad
		}
	}
	st.notes = s.ambient(sc.notes[:0], st.story)
	if f.still {
		return st
	}
	hits := sc.hits[:0]
	for _, n := range f.notes {
		hits = s.landed(hits, n, 1)
	}
	hits = rhythmWave(hits, s.now, m.born, padCount/2, entranceStep, entranceStrength, false, 0xE17A)
	hits = rhythmWave(hits, s.now, m.overAt, m.overPad, hoverStep, hoverStrength, false, 0x0FE2)
	hits = rhythmWave(hits, s.now, m.pressedAt, m.pressPad, pressStep, pressStrength, true, 0x9E55)
	if st.story == storyDone {
		hits = rhythmWave(hits, s.now, f.ended, 0, successStep, successStrength, false, 0xD0AE)
	}
	if st.story == storyFail && !f.ended.IsZero() {
		// The beat stutters: three blows on the last pad, each weaker than the one before.
		for i, strength := range [...]float32{0.9, 0.6, 0.35} {
			at := f.ended.Add(time.Duration(i) * 170 * time.Millisecond)
			if since := s.now.Sub(at); since >= 0 && since < hitTime && len(hits) < rhythmMaxHits {
				hits = append(hits, newRhythmHit(padCount-1, float32(since.Seconds()), strength, rhythmHash(0xFA11, uint32(i)), false)) //nolint:gosec // i is 0 to 2.
			}
		}
	}
	st.hits = hits
	for _, hit := range hits {
		st.dip[hit.pad] += hit.dip
		st.flash[hit.pad] += hit.flash
		st.beat += hit.beat * 0.6
	}
	// A press that is held has every pad down, and the conductor crouch.
	for i := range padCount {
		st.dip[i] = clampf(st.dip[i]+0.6*m.down, -0.35, 1.3)
		st.flash[i] = clampf(st.flash[i], 0, 1.5)
	}
	st.beat = clampf(st.beat-0.12*m.down, -0.3, 1.3)
	return st
}

// padNear is the pad that stands nearest to x.
func padNear(l *laneParts, x float32) int {
	best, far := 0, float32(math.MaxFloat32)
	for i, pad := range l.pads {
		if d := float32(math.Abs(float64(x - (pad.X + pad.W/2)))); d < far {
			best, far = i, d
		}
	}
	return best
}

// landed adds to hits the hit of a line that vfox said lately, on a pad that its moment picks.
func (s *painting) landed(hits []rhythmHit, n note, strength float32) []rhythmHit {
	since := s.now.Sub(n.born)
	if since < 0 || since >= hitTime || len(hits) >= rhythmMaxHits {
		return hits
	}
	seed := rhythmSeedOf(n)
	return append(hits, newRhythmHit(int(seed%padCount), float32(since.Seconds()), strength, seed, true))
}

// ambient adds to dst the notes of the groove, a pair every so often since the removal began, which rise for noteLife: those that were
// born before it ended go on rising after it, as they fade. With less motion, a few where they are.
func (s *painting) ambient(dst []note, story rhythmStory) []note {
	f := s.f
	limit := s.now
	if story != storyRun {
		if f.ended.IsZero() || story == storyQueued || story == storyIdle || f.still {
			return dst
		}
		limit = f.ended
	}
	if f.still {
		for i := range 3 {
			dst = append(dst, note{lane: i, born: s.now.Add(-noteFall * time.Duration(i+1) / 4)})
		}
		return dst
	}
	since := f.since
	if since.IsZero() {
		since = time.Unix(0, 0)
	}
	age := s.now.Sub(since)
	for k := max(int((age-noteLife)/noteEvery), 0); time.Duration(k)*noteEvery <= limit.Sub(since) && len(dst)+1 < cap(dst); k++ {
		born := since.Add(time.Duration(k) * noteEvery)
		dst = append(dst, note{lane: 0, born: born})
		if second := born.Add(noteEvery / 3); !second.After(limit) {
			dst = append(dst, note{lane: 1, born: second})
		}
	}
	return dst
}

// unitOf is v held between 0 and 1.
func unitOf(v float32) float32 { return min(max(v, 0), 1) }

// tone is the colour that a story burns in.
func (h *hall) tone(story rhythmStory) style.Color {
	cs := h.cs
	switch story {
	case storyRun:
		return cs.Primary
	case storyDone:
		return cs.Tertiary
	case storyFail:
		return cs.Error
	}
	return mix(cs.OnSurfaceVariant, cs.Outline, 0.4)
}

// mainTone is the colour that the main lane burns in: that of the removal that runs, moving to that of its end as it ends.
func (h *hall) mainTone() style.Color {
	st := &h.st
	cs := h.cs
	run := cs.Primary
	switch st.story {
	case storyDone:
		return mix(run, cs.Tertiary, st.done)
	case storyFail:
		return mix(run, cs.Error, st.fail)
	case storyCancel:
		return mix(run, h.tone(storyCancel), st.cancel)
	case storyQueued, storyIdle:
		return mix(h.tone(storyQueued), run, 0.25)
	}
	return run
}

// barTone is the colour of the bar at u of the way across the stage: grey while nothing runs, from the primary colour to the tertiary
// one across the stage while it does and as the picture is touched, tertiary once the piece ended well, red once it failed and grey once
// it was cancelled.
func (h *hall) barTone(u float32) style.Color {
	st := &h.st
	cs := h.cs
	tone := mix(st.idle, mix(cs.Primary, cs.Tertiary, 0.15+0.7*u), st.lit)
	tone = mix(tone, mix(cs.Tertiary, cs.Primary, 0.1+0.3*u), st.done)
	tone = mix(tone, cs.Error, st.fail)
	return mix(tone, st.idle, st.cancel)
}

// header writes what the piece is: the plugin and its version at the left and how it stands at the right, with the chip of those that
// wait, and what vfox said under the stage.
func (h *hall) header() {
	f, cs, r := h.f, h.cs, h.r
	st := &h.st
	top := (labelRoom + 22) * f.text
	if !st.has {
		h.chip(r.X+r.W-12, r.Y+top/2+2)
		return
	}
	var big string
	if st.story != storyIdle {
		big = f.spec.Status.Of(st.main.Status)
	}
	col := cs.OnSurfaceVariant
	switch st.story {
	case storyRun:
		col = cs.Primary
	case storyFail:
		col = cs.Error
	case storyDone:
		col = cs.Tertiary
	}
	h.say(big, r.X+r.W-14, r.Y+top/2+2, 17, 800, col, 1, r.X+8, r.X+r.W-8)
	// The chip of those that wait is right of the middle, or, where the name of the parcel needs the room, beside the status at the end.
	bigWidth, _ := measure(h.p, h.span(big, 17*f.text, 800, false))
	name := st.main.Sdk + " " + st.main.Version
	nameWidth, _ := measure(h.p, h.span(name, 12*f.text, 700, false))
	at := r.X + r.W/2 + min(r.W*0.18, 90)
	if r.X+14+nameWidth > h.beside(at) {
		at = r.X + r.W - 14 - bigWidth - 10
	}
	h.say(name, r.X+14, r.Y+top/2+2, 12, 700, cs.OnSurface, 0, r.X+14, h.beside(at))
	said := st.main.Line
	if st.story == storyFail && st.main.Error != "" {
		said = st.main.Error
	}
	if said != "" {
		h.mono(said, r.X+r.W/2, r.Y+r.H-labelRoom*f.text/2-4, cs.OnSurfaceVariant)
	}
	h.chip(at, r.Y+top/2+2)
}
