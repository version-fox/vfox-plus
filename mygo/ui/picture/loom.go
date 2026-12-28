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

// The loom is the picture of the plugins of vfox (scene.FamilyPlugins), as a warp-weighted loom seen from the front: the plugins
// are woven into a cloth that hangs from a beam, a stripe for each of them. A plugin that is added is woven in (the shuttle runs to
// and fro with its trail of fresh weft, the beater strikes at each turn), one that is removed comes undone (the stripe frays, its
// fibres fall, its places close in a seam), one that is updated is woven over with the new colour (a sweep of it over the old), and
// all of them at once are gone over stripe by stripe (a shimmer that passes from one to the next). What became of a task stays in
// the cloth: a stripe that is whole where it succeeded, snapped where it failed, cut short where it was cancelled.
//
// Under the cloth the warp that is not woven hangs loose, in bundles tied to the weights (the shapes of Material 3), and the
// beater lies across it; the tasks that wait have their places there, hollow, and their spools are in the line under the picture.
// A lamp throws a shaft of light over the cloth, with lint in it, and a sheen passes over it.
//
// It draws only what the application knows of a task: its operation, the plugin that it works on (the name of its stripe, and its
// colour), how it stands (the story of the stripe) and that vfox said a line (a bead on the thread, never the line). Of how far a
// task has come it knows nothing, and the picture does not say: what runs weaves, unravels or sweeps to and fro for as long as it
// runs, and what ends shows what became of it. The older stripes of the cloth are the cloth: of no plugin, with no name.
//
// What moves moves by the clock of the picture (kit.Awake), as far as its energy lets it, so that the loom at rest is the loom
// that was drawn; the parts that the pointer, a press or a change of state move have each a spring of their own (loomState). The
// loom is made of upright and level fills only: a turned fill costs the software renderer forty times what an upright one does,
// and a path that moves takes a new mask of the glyph atlas at every place it passes.

import (
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

const (
	// threadPitch is how far in dp the threads of the warp stand apart in the cloth, and rowHeight the height of a stripe.
	threadPitch = 4
	rowHeight   = 26
	// nameColumn is the room of the names of the stripes beside the cloth, where the picture is wide.
	nameColumn = 104
	// beamHeight is the height of the beam, loomMaxRows how many stripes the cloth has at the most, minLoose the least length of the
	// loose warp under it, which has the places of those that wait in it, maxGhosts how many of them have one, and ghostHeight the
	// height of such a place.
	beamHeight  = 12
	loomMaxRows = 8
	minLoose    = 44
	maxGhosts   = 3
	ghostHeight = 14
	// cordLength is the length of the cords of the weights and weightSize their size.
	cordLength = 8
	weightSize = 26
	// passRate is how many times a second the shuttle crosses the cloth while it weaves, and the beater strikes at the end of each.
	passRate = 0.72
	// What a part is kicked with, which is the speed that its spring is given: the weights are thrown up by a success (cheerKick, in dp
	// a second: some 6 dp at the highest), the beater is struck by a press (strikeKick) and drops where a task fails (recoilKick), both
	// in the units of the spring of the beater, which are 3.5 dp each, and the weights near a press are thrown away from it
	// (throwKick, in radians a second: some 0.3 radian at the farthest). Each is what takes its part as far as it is seen.
	cheerKick  = 300
	strikeKick = 45
	recoilKick = 55
	throwKick  = 10
	// fallDrop is how far in dp the weight that a failure lets go of hangs lower, and fallKick how fast it swings as it drops.
	fallDrop = 6
	fallKick = 9
	// glowHold is how long in seconds a success lights the cloth before the light goes, and dimHold how long a failure darkens it.
	glowHold = 0.32
	dimHold  = 0.3
)

// The springs of the light of the loom, which are effects springs of their own: the light of a success comes and goes in about half a
// second (0.4 to 0.5 s above a third of its peak), and the bead that a line of vfox sends along the thread takes about a second to
// reach the shuttle.
var (
	glowSpring  = kit.Spring{Damping: 1, Stiffness: 100}
	pulseSpring = kit.Spring{Damping: 1, Stiffness: 24}
)

// loomOp is what a task does to its plugin, which is the story of its stripe.
type loomOp uint8

const (
	opAdd loomOp = iota
	opRemove
	opUpdate
	opUpdateAll
)

// loomOpOf is the operation that a parcel names: the others are adds (an installation, which no parcel of this family is, and the
// operation of one that is not named).
func loomOpOf(operation string) loomOp {
	switch operation {
	case "removePlugin":
		return opRemove
	case "updatePlugin":
		return opUpdate
	case "updateAllPlugins":
		return opUpdateAll
	}
	return opAdd
}

// loomRow is a stripe of the cloth: a task, what it does and how it stands, and the colours of its threads; or, with no task, the
// cloth that was woven before.
type loomRow struct {
	parcel scene.Parcel
	known  bool
	shown  bool
	op     loomOp
	// h is how high the stripe is, as a share of a whole one: a stripe that is woven is slim, and one that was taken out a seam.
	h float32
	// The colours: the weft, with its light and its shade, and the paler tone of what was there before.
	tone, light, dark, pale style.Color
}

// loomInk are the colours of the loom in one frame, mixed from the roles of the theme once.
type loomInk struct {
	ground, hollow                       style.Color
	wood, woodLight, woodDark            style.Color
	warp, warpAlt                        style.Color
	lamp                                 style.Color
	bright                               bool
	stripe                               [5]style.Color
	motif                                [3]style.Color
	thread, shadow                       style.Color
	weightFill, weightLight, weightShade [4]style.Color
}

// loomScene is one frame of the loom: where everything is and where each part that moves has come to.
type loomScene struct {
	s  *painting
	st *loomState
	f  *frame
	p  *ui.Painter
	cs *kit.Palette
	r  ui.Rect
	// t scales the text, e is the energy of the picture and phase its clock.
	t, e  float32
	phase float64

	named    bool
	cols     int
	x0, xEnd float32
	cw       float32
	beamY    float32
	hangY    float32
	fellY    float32
	floorY   float32
	tieY     float32
	beaterY  float32
	rowsN    int
	ghosts   int
	rows     [loomMaxRows]loomRow
	weights  int
	lampX    float32
	shake    float32
	grow     float32
	ink      loomInk
	op       loomOp
	pos, dir float32

	// The pointer: where its light is, how much it is there, how hard it presses and where, and how long ago.
	presence, press float32
	gazeX, gazeY    float32
	pressX          float32
	pressAge        float64
	// beat is how far the beater is struck, cheer how far the weights are thrown up by a success, fly how far the shuttle has left
	// its place, glow and dim the light of a success and the wash of a failure, stamp how far the error is stamped, fall how far the
	// weight that was let go of has dropped, and pulse how far the bead has come back from the shuttle.
	beat, cheer, fly, glow, dim, stamp, fall, pulse float32
}

// loom draws the loom.
func (s *painting) loom() {
	f := s.f
	st := loomStateOf(f.wake)
	st.begin(s.now, f.still, f.energy <= 0)
	sc := loomScene{s: s, st: st, f: f, p: s.p, cs: s.cs, r: s.r, t: f.text, e: f.energy, phase: f.phase, pos: st.pos, dir: st.dir}
	sc.lay()
	sc.paint()
	sc.touch()
	sc.cloth()
	sc.beam()
	sc.looseWarp()
	sc.hollows()
	sc.beater()
	sc.weightRow()
	sc.shuttle()
	sc.shaft()
	sc.sheen()
	sc.wave()
	sc.washes()
	sc.motes()
	sc.light()
	sc.footer()
	sc.celebrate()
	// The springs that have not come to rest ask for the frames of the screen, as those of the picture do, while the clock is awake: a
	// picture at rest, or paused with its window, asks for none.
	if st.moving && f.awake {
		s.p.RepaintNext()
	}
}

// lay works out where the parts are, and which stripes the cloth has.
func (sc *loomScene) lay() {
	f, r, t := sc.f, sc.r, sc.t
	top, bottom := float32(12), (labelRoom+20)*t
	left := float32(16)
	sc.named = r.W >= narrowPicture
	if sc.named {
		left += nameColumn * t
	}
	sc.cols = max(int((r.W-left-16)/threadPitch), 16)
	sc.cw = float32(sc.cols) * threadPitch
	sc.x0 = r.X + left + (r.W-left-16-sc.cw)/2
	sc.xEnd = sc.x0 + sc.cw
	sc.beamY = r.Y + top
	sc.hangY = sc.beamY + beamHeight - 3
	sc.floorY = r.Y + r.H - bottom + 6
	sc.tieY = sc.floorY - weightSize - cordLength
	// A picture that is too low for the loose warp keeps two stripes at the least, the one that is woven and the one before it, and
	// lets the weights hang over the cloth.
	sc.rowsN = min(max(int((sc.tieY-sc.hangY-minLoose)/rowHeight), 2), loomMaxRows)
	sc.fellY = sc.hangY + float32(sc.rowsN)*rowHeight
	sc.beaterY = sc.fellY + 7
	sc.ghosts = min(len(f.spec.Pipeline.Queue), maxGhosts)
	sc.weights = min(max(int(math.Round(float64(sc.cw)/84)), 3), maxWeights)
	// The stripe that is new grows from nothing, on a spring that overshoots.
	st := sc.st
	if f.has && (!st.seenTask || f.parcel.Task != st.task) {
		if st.seenTask && !f.still {
			st.put(lRow, 0)
		}
		st.task, st.seenTask, st.line = f.parcel.Task, true, f.parcel.Line
	}
	sc.collect()
	sc.op = opAdd
	if f.has {
		sc.op = loomOpOf(f.parcel.Operation)
	}
}

// collect puts the stripes of the cloth in sc.rows: the task that is shown last, the three that ended before it above it, the
// newest next to it, and the cloth that was woven before above them.
func (sc *loomScene) collect() {
	f := sc.f
	n := sc.rowsN
	for i := range sc.rows {
		sc.rows[i] = loomRow{}
	}
	if f.has {
		at := n - 2
		for _, parcel := range f.spec.Pipeline.Ended {
			if parcel.Task != f.parcel.Task && at >= 0 {
				sc.rows[at].parcel, sc.rows[at].known = parcel, true
				at--
			}
		}
		sc.rows[n-1].parcel, sc.rows[n-1].known, sc.rows[n-1].shown = f.parcel, true, true
	}
	for i := range n {
		sc.ready(i)
	}
}

// ready works out what a stripe is, how high it is and the colours of its threads.
func (sc *loomScene) ready(i int) {
	cs := sc.cs
	rw := &sc.rows[i]
	rw.h = 1
	if !rw.known {
		return
	}
	parcel := rw.parcel
	rw.op = loomOpOf(parcel.Operation)
	rw.h = loomHeight(rw.op, parcel.Status)
	accent := rowColour(cs, parcel)
	ground := cs.SurfaceContainerHighest
	// The stripes of what ended are a little paler than the one that is woven.
	body := float32(0.82)
	if rw.shown {
		body = 1
	}
	rw.tone = mix(ground, accent, 0.86*body)
	rw.light = mix(rw.tone, white, 0.32)
	rw.dark = shade(rw.tone, 0.24)
	rw.pale = mix(ground, accent, 0.36*body)
}

// loomHeight is how high the stripe of a task is, as a share of a whole one, by what it does and how it stands: the stripe that is
// woven is slim, and beaten to its height as it is done; a stripe that was taken out is a seam; one that waits has no body, only its
// place.
func loomHeight(op loomOp, status string) float32 {
	switch status {
	case scene.StatusQueued:
		return 0
	case scene.StatusRunning:
		if op == opRemove || op == opUpdate {
			return 1
		}
		return 0.72
	case scene.StatusSucceeded:
		if op == opRemove {
			return 0.25
		}
	case scene.StatusFailed, scene.StatusCancelled:
		if op == opAdd || op == opUpdateAll {
			return 0.72
		}
	}
	return 1
}

// paint mixes the colours of the frame.
func (sc *loomScene) paint() {
	cs, ink := sc.cs, &sc.ink
	ink.ground = cs.SurfaceContainerLow
	ink.hollow = mix(ink.ground, cs.OnSurface, 0.05)
	ink.wood = mix(cs.SurfaceContainerHighest, cs.Secondary, 0.64)
	ink.woodLight = shade(ink.wood, -0.24)
	ink.woodDark = shade(ink.wood, 0.3)
	ink.warp = mix(ink.ground, cs.OnSurfaceVariant, 0.5)
	ink.warpAlt = mix(ink.ground, cs.OnSurfaceVariant, 0.34)
	g := ink.ground
	ink.bright = 0.2126*float32(g.R)+0.7152*float32(g.G)+0.0722*float32(g.B) > 150
	ink.lamp = cs.PrimaryContainer
	// The cloth that was woven before: five tones, each a little of a role of the theme in the surface that holds the cloth, so that
	// the stripes of no task are soft and no plugin's.
	base := mix(cs.SurfaceContainerHighest, cs.OnSurfaceVariant, 0.1)
	ink.stripe = [5]style.Color{
		mix(base, cs.Secondary, 0.34), mix(base, cs.Tertiary, 0.3), mix(base, cs.OnSurfaceVariant, 0.26),
		mix(base, cs.Primary, 0.3), mix(base, cs.Secondary, 0.22),
	}
	ink.motif = [3]style.Color{mix(base, cs.Primary, 0.62), mix(base, cs.Secondary, 0.62), mix(base, cs.Tertiary, 0.62)}
	// The light and the shade that the threads have where the cloth is lit, and where it is not.
	ink.thread, ink.shadow = white, black
	for i := range ink.weightFill {
		var tone style.Color
		switch i {
		case 0:
			tone = cs.Primary
		case 1:
			tone = cs.Tertiary
		case 2:
			tone = cs.Secondary
		default:
			tone = cs.PrimaryFixedDim
		}
		ink.weightFill[i] = mix(tone, ink.ground, 0.08)
		ink.weightLight[i] = mix(tone, white, 0.45)
		ink.weightShade[i] = shade(tone, 0.28)
	}
}

// touch moves the springs of the parts that the pointer, a press or a change of state move, and works out what the parts that move
// by the clock are doing.
func (sc *loomScene) touch() {
	f, st, p := sc.f, sc.st, sc.p
	motion := &sc.s.theme.Motion
	look := &st.look
	hovered, pressed := p.Hovered(), p.Pressed()
	over := hovered
	// Where the pointer is: what the events say, or, where they do not reach the loom, a breeze that passes along the loose warp.
	target := point{look.x + sc.r.X, look.y + sc.r.Y}
	if !look.set {
		target = point{sc.x0 + sc.cw*(0.5+0.4*float32(math.Sin(f.phase*0.55))), (sc.fellY + sc.tieY) / 2}
	}
	still := f.energy <= 0 || f.still
	if still {
		over, pressed = false, false
	}
	if over && st.presenceOff {
		// A pointer that comes over the loom starts where it is, not where it last was.
		st.v[lGazeX], st.v[lGazeY] = loomSpring{x: target.x}, loomSpring{x: target.y}
	}
	st.presenceOff = !over
	sc.presence = st.ease(lPresence, kit.Flag(over), motion.FastEffects)
	sc.gazeX = st.ease(lGazeX, target.x, motion.DefaultSpatial)
	sc.gazeY = st.ease(lGazeY, target.y, motion.DefaultSpatial)
	// A press that the events did not tell (a window that has no pointer events for the loom): the painter sees it. The first frame
	// of a touch has no energy yet, and is one that a press waits out.
	down := (pressed || look.pressed) && !still
	if down && !st.pressing {
		if !look.pressed {
			look.pressPhase, look.pressX, look.pressY, look.seen = f.phase, sc.gazeX-sc.r.X, sc.gazeY-sc.r.Y, true
		}
		st.pushed(sc)
	}
	st.pressing = down
	sc.press = st.ease(lPress, kit.Flag(down), motion.FastSpatial)
	sc.pressX = look.pressX + sc.r.X
	sc.pressAge = 99
	if look.seen {
		sc.pressAge = max(f.phase-look.pressPhase, 0)
	}
	// What the clock moves: the shuttle crosses the cloth to and fro while a task runs, and the beater strikes at each turn of it; it
	// idles while the picture is awake and nothing runs.
	e := sc.e
	beat := float32(0)
	switch {
	case f.running:
		beat = float32(int(math.Floor(f.phase*passRate)) & 1)
		sc.sweep()
	case e > 0:
		beat = 0.3 + 0.25*loomSine(f.phase, 0.19, 0.4)
	}
	sc.beat = st.ease(lBeat, beat*e, motion.FastSpatial)
	sc.fly = st.ease(lFly, kit.Flag(f.running), motion.FastSpatial)
	since := elapsed(sc.s.now, f.ended)
	// The row that is new grows to its height on a spring that overshoots, and one that changes (a task that ends) goes to the height
	// of what became of it, so that a success beats the stripe to its width.
	sc.grow = st.ease(lRow, sc.rows[sc.rowsN-1].h, motion.FastSpatial)
	// A success throws the weights up and lets them fall back, and lights the cloth for a moment on a spring of its own; a failure
	// drops the beater, darkens the cloth, stamps the error where the stripe broke, and lets one weight go.
	if f.done && !st.done && since < 500*time.Millisecond {
		st.kick(lCheer, cheerKick)
	}
	if f.failed && !st.failed && since < 500*time.Millisecond {
		st.kick(lBeat, -recoilKick)
		st.kick(lWeight0+sc.fallen(), fallKick)
	}
	st.done, st.failed = f.done, f.failed
	sc.cheer = st.ease(lCheer, 0, motion.DefaultSpatial)
	sc.glow = st.ease(lGlow, kit.Flag(f.done && !f.still && since.Seconds() < glowHold), glowSpring)
	sc.dim = st.ease(lDim, kit.Flag(f.failed && !f.still && since.Seconds() < dimHold), glowSpring)
	sc.stamp = st.ease(lStamp, kit.Flag(f.failed), motion.FastSpatial)
	sc.fall = st.ease(lFall, kit.Flag(f.failed)*fallDrop, motion.FastSpatial)
	// A line that vfox says is a bead on the thread, which runs to the shuttle.
	if f.running && f.has && f.parcel.Line != st.line {
		st.line = f.parcel.Line
		if !f.still {
			st.put(lPulse, 1)
		}
	}
	sc.pulse = st.ease(lPulse, 0, pulseSpring)
	// A failure shakes the cloth for a moment: a motion of its own that ends by itself (painting.moving asks for its frames).
	if f.failed && !f.still {
		if s := since.Seconds(); s < 0.6 {
			sc.shake = float32(math.Exp(-s*7) * math.Cos(s*38) * 3)
		}
	}
}

// sweep works out where the shuttle is along the stripe that is woven, from 0 at its start to 1 at its end, and which way it goes:
// it crosses to and fro by the clock, slowing as it turns.
func (sc *loomScene) sweep() {
	u := sc.phase * passRate
	pass := math.Floor(u)
	pos := loomSmooth(float32(u - pass))
	sc.dir = 1
	if int(pass)&1 == 1 {
		pos, sc.dir = 1-pos, -1
	}
	sc.pos = pos
	sc.st.pos, sc.st.dir = sc.pos, sc.dir
}

// fallen is the number of the weight that a failure lets go of: the one in the middle.
func (sc *loomScene) fallen() int { return sc.weights / 2 }

// pushed is a press at the pointer: the weights near it swing away from it, and the beater is struck.
func (st *loomState) pushed(sc *loomScene) {
	for i := range sc.weights {
		wx := sc.weightX(i)
		d := wx - sc.gazeX
		st.kick(lWeight0+i, throwKick*float32(math.Copysign(1, float64(d)))*loomBell(float32(math.Abs(float64(d))), 260))
	}
	st.kick(lBeat, strikeKick)
}

// weightX is where the weight i hangs, the middle of the threads that it holds.
func (sc *loomScene) weightX(i int) float32 {
	return sc.x0 + sc.cw*(float32(i)+0.5)/float32(sc.weights)
}
