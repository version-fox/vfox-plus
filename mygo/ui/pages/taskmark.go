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

package pages

// The mark of a task (docs/en/dev/design-system.md#the-tasks-and-the-dock): a disc that leads its row and its dock, which says how the task stands without
// a word, in a face of its own for each state:
//
//   - waiting: a hollow hourglass on a quiet disc, and nothing moves;
//   - running: the shape of the stage that the installation is at, turning in a ring that fills as the download comes, which morphs into the shape of the next stage
//     as the stage changes;
//   - succeeded: the disc turns to the colour of the primary as the check draws itself, and two rings of light and a few motes go out of it;
//   - failed: the disc turns to the colour of the error, and shakes once, a few swings that die out;
//   - cancelled: a slashed circle on a quiet disc.
//
// It is awake on touch, as the wave and the stages are: a mark that is touched breathes and its glyph sways, a task that runs holds it awake, and the
// things that happen to it, the ring of light and the shake, are the first frames after the task changed. A mark that is made in its state, as
// the row of a task that ended long ago is, shows it at rest: the check drawn, no ring.

import (
	"math"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// MarkSpec says what the mark of a task shows.
type MarkSpec struct {
	// Status is how the task stands, Stage the stage that an installation said it reached, and Progress how far its download has come, from 0 to 1,
	// negative where the task does not say.
	Status   Status
	Stage    string
	Progress float64
}

// MarkValue is what TaskMark takes: a MarkSpec, which it reads once, or a function giving one, which it follows.
type MarkValue interface {
	MarkSpec | func() MarkSpec
}

// stageIndex is the shape that the mark of a task at stage has: the shape of the first stage before the task has said any.
func stageIndex(stage string) int {
	switch stage {
	case StageDownload:
		return 1
	case StageVerify:
		return 2
	case StageUnpack, StageDone:
		return 3
	}
	return 0
}

var (
	morphsOnce   sync.Once
	fittedStages [StageCount]*shapes.Polygon
	stageMorphs  [StageCount][StageCount]*shapes.Morph
)

// morphs prepares the morphs between the shapes of the stages, once.
func morphs() *[StageCount][StageCount]*shapes.Morph {
	morphsOnce.Do(func() {
		for i, shape := range stageShapes {
			fittedStages[i] = shape.FitToCircle()
		}
		for i := range fittedStages {
			for j := range fittedStages {
				if i != j {
					stageMorphs[i][j] = shapes.NewMorph(fittedStages[i], fittedStages[j])
				}
			}
		}
	})
	return &stageMorphs
}

// eventRate is how many frames a second the mark asks for while something happens to its task: a swing of the shake lasts a tenth of a second.
const eventRate = 60

// mark is the state of the mark of one task.
type mark struct {
	k      kit.Ctx
	spec   func() MarkSpec
	region *region
	tk     ticker
	// status is how the task stood in the last frame; changed is the time that it began to, none for a mark that was made so, which is at rest in it.
	status  Status
	seen    bool
	changed time.Time
	// stage is the shape that the mark has, and from the one that it morphs from; morph is how far it has come, on its spring.
	stage, from int
	morph       sprung
	// eventful says that a spring of the faces or of the morph moved in the last frame: what happens to the task, not the ring that follows its download.
	eventful bool
	// The faces of the disc: how much of each shows, on a spring, and how far the download is.
	queue, run, ok, bad, cancel, ring sprung
	// turn is how far the shape has turned, in radians, and was the clock that it was stepped to.
	turn, was float64
	// path, glyph and arc keep their room between frames, and stops those of the gradients.
	path, glyph, arc ui.Path
	stops            [4]ui.GradientStop
}

// TaskMark is the mark of a task, size dp square, which follows spec, and which the touches of its row wake. The rings of light that go out of it
// go beyond its box.
func TaskMark[V MarkValue](k kit.Ctx, spec V, size float32, touches *Touches) ui.Element {
	get := valueOf[MarkSpec](spec)
	el := ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true))
	m := &mark{k: k, spec: get}
	m.region = touches.part(el, 0)
	status := func() Status { return get().Status }
	ui.Effect(func() { m.region.hold(kit.TouchState, status() == Running) })
	ui.Watch(status, func(Status, Status) { m.region.poke(kit.TouchState) })
	ui.Effect(func() {
		get()
		k.Theme()
		ui.Current().Preferences()
		el.Repaint()
	})
	kit.Draws(k, el, "", nil, m.draw)
	return el
}

// draw draws a frame of the mark.
func (m *mark) draw(p *ui.Painter, r ui.Rect) {
	spec := ui.Untrack(m.spec)
	theme := ui.Untrack(m.k.Theme)
	still := theme.Still(p.ReduceMotion())
	now := p.Now()
	cs := m.k.Colors()

	// What happened to the task, and how long ago: a task that was made in its state has nothing that happened.
	if !m.seen {
		m.seen, m.status = true, spec.Status
		m.stage, m.from = stageIndex(spec.Stage), stageIndex(spec.Stage)
		m.morph = sprung{x: 1, set: true}
	} else if spec.Status != m.status {
		m.status, m.changed = spec.Status, now
	}
	since := 1e6
	if !m.changed.IsZero() && !still {
		since = now.Sub(m.changed).Seconds()
	}
	// What happens to the task is smoother than what goes on while it runs: the frames that it takes, and those of a spring that moves, come at the rate of the
	// display. The window honours the first rate that a drawing asks for in a frame, so it is asked before the clock asks for its own.
	if since < RingSpan+RingDelay || m.eventful {
		p.AnimationFrameRate(eventRate)
	}
	pulse := m.region.wake.Tick(p, still)
	m.tk.begin(now, still)
	if now := stageIndex(spec.Stage); now != m.stage {
		m.from, m.stage = m.stage, now
		m.morph = sprung{x: 0, set: true}
	}
	morphed := m.tk.to(&m.morph, 1, kit.Expressive.FastSpatial)

	queue := m.tk.to(&m.queue, kit.Flag(spec.Status == Queued), kit.Expressive.DefaultEffects)
	run := m.tk.to(&m.run, kit.Flag(spec.Status == Running), kit.Expressive.DefaultEffects)
	ok := m.tk.to(&m.ok, kit.Flag(spec.Status == Succeeded), kit.Expressive.DefaultEffects)
	bad := m.tk.to(&m.bad, kit.Flag(spec.Status == Failed), kit.Expressive.DefaultEffects)
	cancel := m.tk.to(&m.cancel, kit.Flag(spec.Status == Cancelled), kit.Expressive.DefaultEffects)
	m.eventful = m.tk.moving
	ringTarget := float32(0)
	if spec.Progress >= 0 {
		ringTarget = float32(unit(spec.Progress))
	}
	filled := m.tk.to(&m.ring, ringTarget, kit.Expressive.DefaultSpatial)
	energy := float64(pulse.Energy)
	if still {
		m.turn, m.was = 0, pulse.Phase
	} else {
		m.turn += (pulse.Phase - m.was) * 1.1
		m.was = pulse.Phase
	}
	if m.tk.moving && !pulse.Awake {
		m.region.wake.Ask(p)
	}

	disc := mixColor(cs.SurfaceContainerHighest.In(theme), cs.PrimaryContainer.In(theme), run)
	disc = mixColor(disc, cs.Primary.In(theme), ok)
	disc = mixColor(disc, cs.ErrorContainer.In(theme), bad)
	shadow := cs.Shadow.In(theme)

	side := min(r.W, r.H)
	radius := side / 2 * float32(MarkPop(since))
	dx := float32(0)
	if spec.Status == Failed && since < 1 {
		dx = ShakeReachOf * float32(ShakeAt(since))
	}
	cx, cy := r.X+r.W/2+dx, r.Y+r.H/2
	box := ui.Rect{X: cx - radius, Y: cy - radius, W: 2 * radius, H: 2 * radius}

	// The light that goes out of a task that succeeded, under the disc: a glow, then two rings that set off one after the other, and the motes.
	if since < RingSpan+RingDelay {
		switch spec.Status {
		case Succeeded:
			m.light(p, cx, cy, radius, since, cs.Primary.In(theme), cs.Tertiary.In(theme))
		case Failed:
			m.flash(p, cx, cy, radius, since, cs.Error.In(theme))
		}
	}

	raised := min(ok+bad+0.6*run, 1)
	p.Shadow(box, radius, 0, 1.2, 2.6, 0, shadow.Alpha(0.24*raised))
	p.Fill(box, disc, radius)
	// The light on the upper edge of the disc: two soft fills, one inside the other, which a frame allocates nothing for.
	if raised > 0.01 {
		light := s.RGBA(255, 255, 255, 0.11*raised)
		p.Fill(ui.Rect{X: cx - radius*0.74, Y: cy - radius*0.9, W: radius * 1.1, H: radius * 0.78}, light, radius*0.38)
		p.Fill(ui.Rect{X: cx - radius*0.6, Y: cy - radius*0.8, W: radius * 0.72, H: radius * 0.46}, light, radius*0.23)
	}

	swayed := 0.1 * energy * math.Sin(2*math.Pi*pulse.Phase*0.6)
	if queue > 0.01 {
		m.hourglass(p, cx, cy, radius, swayed, cs.OnSurfaceVariant.In(theme).Alpha(queue))
	}
	if cancel > 0.01 {
		m.slashed(p, cx, cy, radius, cs.OnSurfaceVariant.In(theme).Alpha(cancel))
	}
	if run > 0.01 {
		m.running(p, cx, cy, radius, morphed, filled, spec.Progress >= 0, energy, pulse.Phase, cs.Primary.In(theme).Alpha(run))
	}
	if ok > 0.01 {
		m.check(p, cx, cy, radius, CheckDrawn(since), cs.OnPrimary.In(theme).Alpha(ok))
	}
	if bad > 0.01 {
		m.exclamation(p, cx, cy, radius, cs.OnErrorContainer.In(theme).Alpha(bad))
	}
}

// light is what goes out of a mark that succeeded: a glow, two rings that follow one another and six motes, each on a delay of its own.
func (m *mark) light(p *ui.Painter, cx, cy, radius float32, since float64, primary, tertiary s.Color) {
	for i, later := range [2]bool{false, true} {
		reach, alpha := RingAt(since, later)
		if alpha <= 0.01 {
			continue
		}
		outer := radius * float32(reach) * 1.12
		peak := float32(alpha) * (0.62 - 0.22*float32(i))
		m.stops[0] = ui.GradientStop{Color: primary.Alpha(0), At: 0}
		m.stops[1] = ui.GradientStop{Color: primary.Alpha(0), At: 0.7}
		m.stops[2] = ui.GradientStop{Color: primary.Alpha(peak), At: 0.9}
		m.stops[3] = ui.GradientStop{Color: primary.Alpha(0), At: 1}
		p.FillRadialGradient(ui.Rect{X: cx - outer, Y: cy - outer, W: 2 * outer, H: 2 * outer},
			ui.RadialGradient{Stops: m.stops[:], Radius: outer}, outer)
	}
	for i := range 6 {
		t := since - 0.03*float64(i)
		if t <= 0 || t >= RingSpan {
			continue
		}
		way := kit.Expressive.SlowSpatial.Position(t)
		angle := float64(i)*math.Pi/3 + 0.35
		distance := float64(radius) * (1.1 + 0.9*way*(0.82+0.12*float64(i%3)))
		size := float32(1.9 * (1 - way))
		colour := primary
		if i%2 == 1 {
			colour = tertiary
		}
		x, y := cx+float32(distance*math.Cos(angle)), cy+float32(distance*math.Sin(angle))
		p.Fill(ui.Rect{X: x - size, Y: y - size, W: 2 * size, H: 2 * size}, colour.Alpha(float32(1-way)), size)
	}
}

// flash is the red glow of a task that failed, which goes dim as its mark shakes.
func (m *mark) flash(p *ui.Painter, cx, cy, radius float32, since float64, red s.Color) {
	reach, alpha := RingAt(since, false)
	if alpha <= 0.01 {
		return
	}
	outer := radius * float32(reach) * 1.05
	m.stops[0] = ui.GradientStop{Color: red.Alpha(0.42 * float32(alpha)), At: 0}
	m.stops[1] = ui.GradientStop{Color: red.Alpha(0), At: 1}
	p.FillRadialGradient(ui.Rect{X: cx - outer, Y: cy - outer, W: 2 * outer, H: 2 * outer},
		ui.RadialGradient{Stops: m.stops[:2], Radius: outer}, outer)
}

// hourglass draws the glyph of a task that waits: an hourglass, which sways while the mark is touched.
func (m *mark) hourglass(p *ui.Painter, cx, cy, radius float32, sway float64, colour s.Color) {
	sin, cos := math.Sincos(sway)
	u := radius * 0.36
	at := func(x, y float32) (float32, float32) {
		return cx + (x*float32(cos)-y*float32(sin))*u, cy + (x*float32(sin)+y*float32(cos))*u
	}
	m.glyph.Reset()
	points := [...][2]float32{{-0.62, -1}, {0.62, -1}, {0.12, 0}, {0.62, 1}, {-0.62, 1}, {-0.12, 0}}
	for i, pt := range points {
		x, y := at(pt[0], pt[1])
		if i == 0 {
			m.glyph.MoveTo(x, y)
		} else {
			m.glyph.LineTo(x, y)
		}
	}
	m.glyph.Close()
	p.StrokePath(&m.glyph, 1.7, colour)
}

// slashed draws the glyph of a task that was cancelled: a circle with a slash.
func (m *mark) slashed(p *ui.Painter, cx, cy, radius float32, colour s.Color) {
	r := radius * 0.42
	m.glyph.Reset()
	m.glyph.Circle(cx, cy, r)
	m.glyph.MoveTo(cx-r*0.7, cy+r*0.7)
	m.glyph.LineTo(cx+r*0.7, cy-r*0.7)
	p.StrokePath(&m.glyph, 1.7, colour)
}

// check draws the check of a task that succeeded, as much of it as drawn says.
func (m *mark) check(p *ui.Painter, cx, cy, radius float32, drawn float64, colour s.Color) {
	if drawn <= 0 {
		return
	}
	u := radius
	m.glyph.Reset()
	m.glyph.MoveTo(cx-0.36*u, cy+0.02*u)
	m.glyph.LineTo(cx-0.12*u, cy+0.27*u)
	m.glyph.LineTo(cx+0.38*u, cy-0.25*u)
	m.glyph.Trim(0, float32(drawn))
	p.StrokePath(&m.glyph, 2.5, colour)
}

// exclamation draws the glyph of a task that failed: an exclamation mark.
func (m *mark) exclamation(p *ui.Painter, cx, cy, radius float32, colour s.Color) {
	u := radius
	m.glyph.Reset()
	m.glyph.MoveTo(cx, cy-0.42*u)
	m.glyph.LineTo(cx, cy+0.08*u)
	p.StrokePath(&m.glyph, 2.5, colour)
	dot := float32(1.4)
	p.Fill(ui.Rect{X: cx - dot, Y: cy + 0.4*u - dot, W: 2 * dot, H: 2 * dot}, colour, dot)
}

// running draws the face of a task that runs: the ring that fills as the download comes, or a stretch of it that turns where it does not say how far it
// has come, and in it the shape of the stage, turning, breathing and morphing into the next.
func (m *mark) running(p *ui.Painter, cx, cy, radius, morphed, filled float32, known bool, energy, phase float64, colour s.Color) {
	ring := radius - 2.2
	const step = math.Pi / 36
	from, sweep := -math.Pi/2, 2*math.Pi*float64(filled)
	if !known {
		from, sweep = -math.Pi/2+m.turn*1.3, math.Pi*0.62
	}
	m.arc.Reset()
	if sweep > 0.02 {
		for a := 0.0; ; a += step {
			a = math.Min(a, sweep)
			x, y := cx+ring*float32(math.Cos(from+a)), cy+ring*float32(math.Sin(from+a))
			if a == 0 {
				m.arc.MoveTo(x, y)
			} else {
				m.arc.LineTo(x, y)
			}
			if a >= sweep {
				break
			}
		}
		p.StrokePath(&m.arc, 2.2, colour)
	}
	scale, drift := kit.Breath(energy, phase)
	side := radius * 1.02
	box := ui.Rect{X: cx - side/2, Y: cy - side/2, W: side, H: side}
	table := morphs()
	cubics := fittedStages[m.stage].Cubics
	if m.from != m.stage && morphed < 0.999 {
		cubics = table[m.from][m.stage].AsCubics(math.Min(1, math.Max(0, float64(morphed))))
	}
	p.FillPath(kit.AppendShape(&m.path, cubics, box, m.turn+drift, scale), colour)
}
