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

// The stages of an installation (docs/en/dev/design-system.md#the-tasks-and-the-dock): a row of the shapes of Material 3 Expressive, one for each stage that
// vfox says it reaches (resolve, download, verify, unpack), which fill in turn. Each is a ghost of its shape until the installation comes to it; then
// the shape grows into the ghost on a spring that overshoots, so that it pops, and the shapes of a row that fills at once, as on a task that ended, set off one
// after the other (StageStep). The shape that the installation is at breathes, and a shape of a row that is touched sways, each on a clock of its own. The
// stage where a task failed is the colour of the failure.
//
// It says nothing in words: the text of the row says what the task does, and the stages are what a person sees at a glance.

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// A row that jumps by this much of a stage or more, as one does as its installation says the next stage, fills in turn and at the rate of the display for turnedFor;
// a download that fills a shape as it comes is smooth at the rate of the awake regions.
const (
	jump      = 0.4
	turnedFor = StageStep*StageCount + 400*time.Millisecond
)

// stageShapes are the shapes of the stages, in the order of the stages.
var stageShapes = [StageCount]*shapes.Polygon{shapes.ShapeCookie6, shapes.ShapeSunny, shapes.ShapePentagon, shapes.ShapeClover4}

// The metrics of the row of the stages, in dp: the side of a shape and the room between two.
const (
	StageSize = 14.0
	StageGap  = 6.0
	// StagesWidth is the width of the row, and StagesHeight its height, which has room for the shape that overshoots.
	StagesWidth  = StageCount*StageSize + (StageCount-1)*StageGap
	StagesHeight = 18.0
)

// StagesSpec says what the row of the stages of an installation shows.
type StagesSpec struct {
	// Stage is the stage that vfox said the installation reached, and Progress how far its download has come, from 0 to 1, negative where it does not say.
	Stage    string
	Progress float64
	// Status is how the task stands.
	Status Status
}

// StagesValue is what TaskStages takes: a StagesSpec, which it reads once, or a function giving one, which it follows.
type StagesValue interface {
	StagesSpec | func() StagesSpec
}

// stages is the state of the row of the stages of one task.
type stages struct {
	k      kit.Ctx
	spec   func() StagesSpec
	region *region
	tk     ticker
	// fill is how full each shape is, on its spring, and held what it aims at while it waits for the shape before it.
	fill [StageCount]sprung
	held [StageCount]float32
	// reach is where the row aims at, and changed when it began to; turned is when it last jumped by more than a stage, which fills the shapes in turn.
	reach   float64
	changed time.Time
	turned  time.Time
	path    ui.Path
	shade   ui.Path
}

// TaskStages is the row of the stages of an installation, StagesWidth by StagesHeight dp. It follows spec, and what touches touches wakes it with the other parts
// of its row.
func TaskStages[V StagesValue](k kit.Ctx, spec V, touches *Touches) ui.Element {
	get := valueOf[StagesSpec](spec)
	el := ui.Box().Style(s.Width(StagesWidth), s.Height(StagesHeight), s.NoShrink(true))
	st := &stages{k: k, spec: get, reach: -1}
	st.region = touches.part(el, 0)
	ui.Effect(func() {
		st.region.hold(kit.TouchState, get().Status == Running)
	})
	ui.Watch(func() float64 { return reachOf(get()) }, func(float64, float64) { st.region.poke(kit.TouchState) })
	ui.Effect(func() {
		get()
		k.Theme()
		ui.Current().Preferences()
		el.Repaint()
	})
	kit.Draws(k, el, "", nil, st.draw)
	return el
}

// reachOf is how far along the row the task has come: what it filled at its end, if it ended.
func reachOf(spec StagesSpec) float64 {
	switch spec.Status {
	case Succeeded:
		return StageCount
	case Queued:
		return 0
	}
	return StageReach(spec.Stage, spec.Progress)
}

// failedAt is the shape that a task that failed failed at: the stage that it was at, which is never past the last shape.
func failedAt(reach float64) int { return min(int(reach), StageCount-1) }

// draw draws a frame of the row.
func (st *stages) draw(p *ui.Painter, r ui.Rect) {
	spec := ui.Untrack(st.spec)
	theme := ui.Untrack(st.k.Theme)
	still := theme.Still(p.ReduceMotion())
	now := p.Now()
	// The shapes that fill, and a row that is filling in turn, come at the rate of the display: the window honours the first rate that a drawing asks for in a
	// frame, so it is asked before the clock asks for its own.
	if now.Sub(st.turned) < turnedFor {
		p.AnimationFrameRate(eventRate)
	}
	pulse := st.region.wake.Tick(p, still)
	st.tk.begin(now, still)
	cs := st.k.Colors()

	reach := reachOf(spec)
	if reach != st.reach {
		// Each shape keeps aiming at where it was until its turn comes.
		for i := range st.held {
			st.held[i] = float32(StageFill(i, max(st.reach, 0)))
		}
		if st.reach >= 0 && math.Abs(reach-st.reach) >= jump {
			st.turned = now
		}
		st.reach, st.changed = reach, now
	}
	since := now.Sub(st.changed)
	turn := StageStep * StageCount
	if since < turn && !still {
		st.tk.moving = true
	}
	failed := spec.Status == Failed
	active := -1
	if spec.Status == Running && reach < StageCount {
		active = int(reach)
	}

	done, ghost, bad := cs.Primary.In(theme), cs.OutlineVariant.In(theme), cs.Error.In(theme)
	shadow := cs.Shadow.In(theme)
	glint := s.RGBA(255, 255, 255, 0.4)
	cy := r.Y + r.H/2
	energy := float64(pulse.Energy)
	for i := range StageCount {
		target := float32(StageFill(i, reach))
		if since < time.Duration(i)*StageStep && !still {
			target = st.held[i]
		}
		fill := st.tk.to(&st.fill[i], target, kit.Expressive.FastSpatial)
		box := ui.Rect{X: r.X + float32(i)*(StageSize+StageGap), Y: cy - StageSize/2, W: StageSize, H: StageSize}
		cubics := stageShapes[i].Cubics
		// The shape sways while the row is touched, each on a clock of its own.
		sway := 0.14 * energy * math.Sin(2*math.Pi*(pulse.Phase*0.55+float64(i)*0.29))
		p.FillPath(kit.AppendShape(&st.path, cubics, box, sway, 1), ghost.Alpha(0.5))
		if fill <= 0.01 {
			continue
		}
		colour := done
		if failed && i == failedAt(reach) {
			colour, fill = bad, 1
		}
		// A shape that has begun to fill is already a shape: it grows from a third of its size.
		scale := 0.3 + 0.7*float64(fill)
		turnBy := sway
		if i == active && !still {
			// The stage that the installation is at breathes.
			breath, drift := kit.Breath(energy, pulse.Phase+float64(i)*0.7)
			scale, turnBy = scale*breath, sway+drift
		}
		lowered := ui.Rect{X: box.X, Y: box.Y + 1.1, W: box.W, H: box.H}
		p.FillPath(kit.AppendShape(&st.shade, cubics, lowered, turnBy, scale), shadow.Alpha(0.2*min(fill, 1)))
		p.FillPath(kit.AppendShape(&st.path, cubics, box, turnBy, scale), colour)
		// The light on its upper edge.
		if fill > 0.3 {
			side := box.W * 0.3 * min(fill, 1)
			p.Fill(ui.Rect{X: box.X + box.W*0.5 - side*1.25, Y: box.Y + box.H*0.5 - side*1.5, W: side, H: side * 0.75}, glint.Alpha(min(fill, 1)), side*0.3)
		}
	}
	if st.tk.moving && !pulse.Awake {
		st.region.wake.Ask(p)
	}
}
