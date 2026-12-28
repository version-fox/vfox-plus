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

// The wave of a task (docs/en/dev/design-system.md#the-tasks-and-the-dock): a wavy line whose amplitude and speed follow how far the task has
// come. It is flat where the work begins, swells half way and lies straight again as the work ends (WaveAmplitudeOf), and it runs faster as the
// end comes nearer (WaveSpeedOf). It has depth: a soft shadow under the line and a thin light on its upper edge; a bead that rides the wave at its
// head, in a glow of its own, and small motes of light that leave the bead one after the other and drift back along the line, each on a clock of
// its own.
//
// It is awake on touch. A task that runs holds it awake (kit.TouchState), so that it moves for as long as it runs, at the rate of the awake regions
// (kit.AwakeRate); a task that waits, that ended or that failed is still after the tail that its touch gives it, and draws no frame at all. With less motion
// the line is still, in the shape of its progress.

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// TaskWaveWidth is how wide the row of the stages and the wave is in a row of the list of the tasks, in dp, where its room does not say.
const TaskWaveWidth = 360

// WaveSpec says what the wave of a task shows.
type WaveSpec struct {
	// ID names the wave for the automation of the end-to-end tests (Element.Key), as it is made.
	ID string
	// Label names it for assistive technology: the task that it is the progress of.
	Label string
	// Status is how the task stands, and Progress how far its download has come, from 0 to 1, negative where the task does not say.
	Status   Status
	Progress float64
}

// WaveValue is what TaskWave takes: a WaveSpec, which it reads once, or a function giving one, which it follows.
type WaveValue interface {
	WaveSpec | func() WaveSpec
}

// The motes that leave the bead: how far each drifts back along the line, in dp, at what pace (the share of the clock of the wave) and how far
// into its way it is as the clock begins.
var motes = [...]struct{ reach, pace, seed float64 }{
	{46, 0.31, 0.00}, {62, 0.23, 0.37}, {78, 0.17, 0.64}, {54, 0.27, 0.86},
}

// wave is the state of the wave of one task: what it draws between frames.
type wave struct {
	k      kit.Ctx
	spec   func() WaveSpec
	region *region
	tk     ticker
	// head is how far the line is covered, from 0 to 1, share the share of the amplitude that it has, bad how much of it is the colour of a failure and
	// glow how bright the light of the bead is: each is on a spring.
	head, share, bad, glow sprung
	// offset is how many wavelengths the wave has run, and was the clock that it was stepped to.
	offset, was float64
	// path is the line, and under and over its shadow and its light: they keep their room between frames, which allocate nothing.
	path, under, over ui.Path
}

// TaskWave is the wave of a task that waits, runs or ended, as wide as its parent leaves it. It follows spec, and what touches touches wakes it with the other
// parts of its row.
func TaskWave[W WaveValue](k kit.Ctx, spec W, touches *Touches) ui.Element {
	get := valueOf[WaveSpec](spec)
	first := ui.Untrack(get)
	el := ui.Box().Style(s.Height(WaveHeight), s.NoShrink(true), s.MinWidth(48))
	if first.ID != "" {
		el.Key(first.ID)
	}
	el.Label(func() string { return get().Label })
	el.Role(ui.RoleProgress)
	ui.Effect(func() {
		if progress := get().Progress; progress >= 0 {
			el.Range(0, 1, min(progress, 1))
		} else {
			el.Range(0, 1, -1.0)
		}
	})
	w := &wave{k: k, spec: get, region: touches.part(el, 0), head: sprung{set: true}, share: sprung{set: true}}
	w.watch(el)
	kit.Draws(k, el, kit.RoleText, func() string { return get().Label }, w.draw)
	return el
}

// watch has what the task does touch the wave: a task that runs holds it awake, and a change of how it stands touches it for a moment.
func (w *wave) watch(el ui.Element) {
	status := func() Status { return w.spec().Status }
	ui.Effect(func() {
		w.region.hold(kit.TouchState, status() == Running)
	})
	ui.Watch(status, func(Status, Status) { w.region.poke(kit.TouchState) })
	// A change of how far the task has come, of the colours or of the preferences paints it again.
	ui.Effect(func() {
		w.spec()
		w.k.Theme()
		ui.Current().Preferences()
		el.Repaint()
	})
}

// draw draws a frame of the wave.
func (w *wave) draw(p *ui.Painter, r ui.Rect) {
	spec := ui.Untrack(w.spec)
	theme := ui.Untrack(w.k.Theme)
	still := theme.Still(p.ReduceMotion())
	now := p.Now()
	pulse := w.region.wake.Tick(p, still)
	w.tk.begin(now, still)
	cs := w.k.Colors()

	running := spec.Status == Running
	known := spec.Progress >= 0
	progress := spec.Progress
	if spec.Status == Succeeded {
		progress = 1
	}
	// Where the line is covered to, how high its waves are, and how much of it is the colour of a failure.
	covered, share, bad := float32(0), float32(0), float32(0)
	switch spec.Status {
	case Running, Failed, Cancelled:
		if known {
			covered = float32(unit(progress))
		}
		share = float32(WaveAmplitudeOf(progress))
		if running {
			share = max(share, WaveFloor)
		} else {
			share *= 0.5
		}
	case Succeeded:
		covered = 1
	}
	if spec.Status == Failed {
		bad = 1
	}
	head := w.tk.to(&w.head, covered, kit.Expressive.DefaultSpatial)
	amplitude := w.tk.to(&w.share, share, kit.Expressive.DefaultEffects)
	failure := w.tk.to(&w.bad, bad, kit.Expressive.DefaultEffects)
	light := w.tk.to(&w.glow, kit.Flag(running), kit.Expressive.SlowEffects)
	energy := float64(pulse.Energy)

	// The wave runs along the line with the clock of the region, as fast as the progress says: the offset adds up what the clock moved since the last frame.
	if still {
		w.offset, w.was = 0, pulse.Phase
	} else {
		w.offset += (pulse.Phase - w.was) * WaveSpeedOf(progress)
		w.was = pulse.Phase
	}
	w.offset -= math.Floor(w.offset)
	if w.tk.moving && !pulse.Awake {
		// A spring that has not come to rest asks for the frames that it needs.
		w.region.wake.Ask(p)
	}

	primary := mixColor(cs.Primary.In(theme), cs.Error.In(theme), failure)
	track := mixColor(cs.SecondaryContainer.In(theme), cs.ErrorContainer.In(theme), failure)
	shadow := cs.Shadow.In(theme)
	glint := s.RGBA(255, 255, 255, 0.34)
	if theme.Dark {
		glint = s.RGBA(255, 255, 255, 0.22)
	}

	const stroke, round = float32(WaveStroke), float32(WaveStroke) / 2
	width := r.W
	cy := r.Y + r.H/2
	height := float32(WaveAmplitude) * amplitude * float32(1+0.25*energy)

	from, to := float32(0), width*head
	if running && !known {
		// Work that does not say how far it has come is a stretch of wave that sweeps the line to and fro, and swells and dies at its ends.
		centre := 0.5 + 0.34*math.Sin(2*math.Pi*pulse.Phase*0.2)
		from, to = width*float32(centre-0.18), width*float32(centre+0.18)
		if still {
			from, to = width*0.32, width*0.68
		}
	}
	has := to-from > round

	// The track that the wave has yet to cover, and the stop at its end. The stretch of wave of work that does not say how far it has come has
	// track on both its sides.
	if spec.Status != Succeeded {
		if running && !known && from-WaveGap > stroke {
			p.Fill(ui.Rect{X: r.X, Y: cy - round, W: from - WaveGap, H: stroke}, track, round)
		}
		after := to + WaveGap
		if !has {
			after = 0
		}
		if width-after > stroke {
			p.Fill(ui.Rect{X: r.X + after, Y: cy - round, W: width - after, H: stroke}, track, round)
		}
		p.Fill(ui.Rect{X: r.X + width - round - 1, Y: cy - 1, W: 2, H: 2}, primary, 1)
	}
	if !has {
		return
	}

	// The line, with the shadow under it and the light on its upper edge, which are the same line a little lower and higher.
	phase := float32(w.offset * 2 * math.Pi)
	begin, end := from+round, max(from+round, to-round)
	w.path.Reset()
	w.under.Reset()
	w.over.Reset()
	const step = 2
	const lower, upper = 1.5, -0.95
	for x := begin; ; x += step {
		x = min(x, end)
		y := cy + wavy(height, x, begin, end, running && !known, phase)
		if x == begin {
			w.path.MoveTo(r.X+x, y)
			w.under.MoveTo(r.X+x, y+lower)
			w.over.MoveTo(r.X+x, y+upper)
		} else {
			w.path.LineTo(r.X+x, y)
			w.under.LineTo(r.X+x, y+lower)
			w.over.LineTo(r.X+x, y+upper)
		}
		if x >= end {
			break
		}
	}
	if end == begin {
		w.path.LineTo(r.X+end+0.01, cy)
		w.under.LineTo(r.X+end+0.01, cy+lower)
		w.over.LineTo(r.X+end+0.01, cy+upper)
	}
	p.StrokePath(&w.under, stroke+1, shadow.Alpha(0.09+0.07*float32(energy)))
	p.StrokePath(&w.path, stroke, primary)
	if amplitude > 0.02 || energy > 0.02 {
		p.StrokePath(&w.over, 1.1, glint)
	}

	// The motes leave the bead one after the other, and drift back along the line, rising a little and going dim, each on a clock of its own.
	if !still && light > 0.01 && energy > 0.02 {
		for _, mote := range motes {
			u := mote.seed + pulse.Phase*mote.pace
			u -= math.Floor(u)
			x := to - round - float32(u*mote.reach)
			if x < from+round {
				continue
			}
			rise := float32(4 * u * (1 - u) * 5)
			y := cy + wavy(height, x, begin, end, running && !known, phase) - rise - 1
			size := float32(1.3 + 1.1*(1-u))
			alpha := float32(math.Pow(1-u, 1.4)) * 0.85 * float32(energy) * light
			p.Fill(ui.Rect{X: r.X + x - size, Y: y - size, W: 2 * size, H: 2 * size}, primary.Alpha(alpha), size)
		}
	}

	// The bead that rides the wave at its head, in its light: a glow, which a shadow of no offset is, and the bead on a shadow of its own.
	if light > 0.01 {
		hx := r.X + to - round
		hy := cy + wavy(height, to-round, begin, end, running && !known, phase)
		glow := float32(WaveGlow + WaveGlowSwell*energy)
		bead := float32(4.2 + 0.8*energy)
		box := ui.Rect{X: hx - bead, Y: hy - bead, W: 2 * bead, H: 2 * bead}
		p.Shadow(box, bead, 0, 0, 2*glow, 0, primary.Alpha(0.5*light))
		p.Fill(ui.Rect{X: hx - bead - 1, Y: hy - bead + 0.6, W: 2*bead + 2, H: 2*bead + 2}, shadow.Alpha(0.18*light), bead+1)
		p.Fill(box, primary, bead)
		p.Fill(ui.Rect{X: hx - bead*0.5, Y: hy - bead*0.62, W: bead * 0.7, H: bead * 0.5}, glint, bead*0.25)
	}
}

// wavy is how far from the middle of the line the wave is at x: a sine of the wavelength of the wave, run along by phase. A wave that has no fixed
// length (work that does not say how far it has come) dies out at both its ends.
func wavy(height, x, begin, end float32, taper bool, phase float32) float32 {
	y := height * float32(math.Sin(float64(2*math.Pi*x/WaveLength-phase)))
	if !taper || end <= begin {
		return y
	}
	u := (x - begin) / (end - begin)
	return y * float32(math.Sin(math.Pi*float64(min(max(u, 0), 1))))
}
