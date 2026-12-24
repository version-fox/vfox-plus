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

// What one loom remembers between its frames (loom.go draws it): the springs of the parts that have a motion of their own, where
// the pointer is and when it pressed, the paths of its shapes and the texts that it has laid out. A frame of the loom allocates
// next to nothing, because what it draws with is kept here, and everything that is not a spring is worked out afresh from the
// clock of the picture (kit.Awake): the loom at rest is the loom that was drawn, whatever touched it.

import (
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"weak"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// maxWeights is how many weights hang under the cloth at the most.
const maxWeights = 12

// loomSpring is a value on its spring: where it is and how fast it goes.
type loomSpring struct{ x, v float32 }

// The springs of the loom, by number. Each belongs to one part, so that the parts move apart from one another: the pointer's light
// and its lean, the press, the beater, the shuttle that leaves its place, the height of the stripe that is woven, the cheer of a
// success and the light that it brings, the wash of a failure, the stamp that it leaves and the weight that falls, the bead that a
// line of vfox sends along the thread, and the weights.
const (
	lPresence = iota
	lGazeX
	lGazeY
	lPress
	lBeat
	lFly
	lRow
	lCheer
	lGlow
	lDim
	lStamp
	lFall
	lPulse
	lWeight0
	lCount = lWeight0 + maxWeights
)

// loomLook is where the pointer is and what it did, as the events of the element tell the loom (watchLoom).
type loomLook struct {
	// x and y are where the pointer was last over the picture, in dp from its top left corner; set says that it was. Whether it is
	// still over it is the painter's to say (Painter.Hovered): an element has one handler of the hover, which the clock of the picture
	// has.
	x, y float32
	set  bool
	// pressed says that it presses the picture, pressPhase is the phase of the clock of the picture when it last did, and pressX and
	// pressY where; pressed is also set by a press that the painter sees where the events do not reach (Painter.Pressed).
	pressed        bool
	pressPhase     float64
	pressX, pressY float32
	// seen says that pressPhase is the phase of a press.
	seen bool
}

// loomState is what one loom remembers: see the top of the file.
type loomState struct {
	look loomLook
	v    [lCount]loomSpring
	// dt is how many seconds this frame steps the springs by, last the time of the frame before, still that nothing moves (less
	// motion), resting that the picture is at rest (its energy is 0) and moving that a spring has not come to rest. fresh is the set
	// of the springs that were set going in this frame, by put or kick: a picture at rest takes all the others to their targets at
	// once, so that the last frame that it draws is the same whatever touched it (the picture that falls asleep has its energy at 0
	// in that frame, and no frame follows it), and asks for no frame for them; but what is set going in the first frame of a touch,
	// which has no energy yet, goes on.
	dt             float64
	last           time.Time
	still, resting bool
	moving         bool
	fresh          uint32
	// task is the task that was shown last, whose stripe grows when another takes its place; failed and done say what became of it,
	// so that a change to a success or a failure is seen once; line is the last line of vfox that was seen of it.
	task         int
	seenTask     bool
	failed, done bool
	line         string
	// pos and dir are where the shuttle was last along the stripe that it wove, and which way it went: where it leaves from when its
	// task ends.
	pos, dir float32
	// presenceOff says that the pointer was not over the loom in the last frame, and pressing that it pressed it.
	presenceOff, pressing bool
	// drawn is the set of the kinds of detail that the last frame drew (the loomDetail constants): what a test counts.
	drawn uint32
	// The things that are drawn in every frame, which are kept: the paths of the shapes of the weights and of the plugins whose
	// shuttle has been drawn, centred on the origin of their transform, so that what swings takes no new mask of the atlas; the
	// texts, laid out once; and the strings that are built from what the parcel is, which are built when it changes.
	shapePaths [len(loomShapes)]ui.Path
	sdkPaths   map[string]*ui.Path
	texts      loomTexts
	names      map[string]string
	foot       loomFoot
	chip       loomChip
}

// The shapes that the loom keeps as paths, by their place in loomShapes: the weights hang in this order, and the celebration throws the
// same shapes, from the paths that are kept, so that a piece of it makes no new path in a frame.
const (
	shapeCookie6 = iota
	shapePentagon
	shapeClover4
	shapeGem
	shapeCookie9
	shapeSunny
	shapeCookie4
)

// loomShapes are the shapes of the weights, in the order that they hang.
var loomShapes = [...][]shapes.Cubic{
	shapeCookie6: shapes.ShapeCookie6.Cubics, shapePentagon: shapes.ShapePentagon.Cubics, shapeClover4: shapes.ShapeClover4.Cubics,
	shapeGem: shapes.ShapeGem.Cubics, shapeCookie9: shapes.ShapeCookie9.Cubics, shapeSunny: shapes.ShapeSunny.Cubics,
	shapeCookie4: shapes.ShapeCookie4.Cubics,
}

var (
	loomStates   = map[weak.Pointer[kit.Awake]]*loomState{}
	loomStatesMu sync.Mutex
)

// loomStateOf is the state of the loom whose clock is wake: made at the first frame, and let go of with the clock. A loom that has
// no clock, as a frame that a test draws, has a state of its own for that frame.
func loomStateOf(wake *kit.Awake) *loomState {
	if wake == nil {
		return newLoomState()
	}
	key := weak.Make(wake)
	loomStatesMu.Lock()
	defer loomStatesMu.Unlock()
	if st, ok := loomStates[key]; ok {
		return st
	}
	st := newLoomState()
	loomStates[key] = st
	runtime.AddCleanup(wake, func(key weak.Pointer[kit.Awake]) {
		loomStatesMu.Lock()
		delete(loomStates, key)
		loomStatesMu.Unlock()
	}, key)
	return st
}

func newLoomState() *loomState {
	st := &loomState{names: map[string]string{}, sdkPaths: map[string]*ui.Path{}, dir: 1}
	st.v[lRow].x = 1
	for i, cubics := range loomShapes {
		kit.AppendShape(&st.shapePaths[i], cubics, ui.Rect{X: -weightSize / 2, Y: -weightSize / 2, W: weightSize, H: weightSize}, 0, 1)
	}
	return st
}

// watchLoom has the pointer that moves over el, and that presses it, tell the loom of the picture whose clock is wake where it is
// and when it pressed (loomStateOf): the light follows it, the threads near it lean away from it and the weights towards it, and
// a press makes the beater strike and a ripple go through the threads. It is called once, as the picture of a loom is built, and
// adds to what the element does with the pointer already (the clock). now is the time of the window. Without it the loom still
// answers the pointer that is over it, and a press, as a breeze that passes (Painter.Hovered and Painter.Pressed), but cannot tell
// where.
func watchLoom(el ui.Element, wake *kit.Awake, now func() time.Time) {
	st := loomStateOf(wake)
	el.OnPointerMove(func(x, y float32) {
		st.look.x, st.look.y, st.look.set = x, y, true
	})
	el.OnPointer(func(ev ui.PointerEvent) {
		st.look.x, st.look.y, st.look.set = ev.X, ev.Y, true
		switch {
		case ev.Kind == ui.PointerPress && ev.Button == 0:
			st.look.pressed, st.look.seen = true, true
			st.look.pressPhase, st.look.pressX, st.look.pressY = wake.Phase(now()), ev.X, ev.Y
			wake.Poke(kit.TouchPointer, now())
			el.Repaint()
		case ev.Kind == ui.PointerRelease || ev.Kind == ui.PointerCancel:
			st.look.pressed = false
			el.Repaint()
		}
	})
}

// begin starts a frame of the loom at now: its springs move as far as the time since the last frame takes them (as springs.begin
// does for those of the picture), or go to their targets at once where nothing moves (still) or the picture is at rest (resting,
// where its energy is 0: the loom at rest is the loom that was drawn, whatever touched it).
func (st *loomState) begin(now time.Time, still, resting bool) {
	st.dt = 0
	if !st.last.IsZero() {
		step := longestStep
		if !st.moving {
			step = firstStep
		}
		st.dt = min(max(now.Sub(st.last), 0), step).Seconds()
	}
	st.last, st.still, st.resting, st.moving, st.drawn, st.fresh = now, still, resting, false, 0, 0
	// The ripple of a press that is over does not stay where the clock stopped; one that is held, whose frame is the first of the
	// touch, is kept.
	if resting && !st.look.pressed {
		st.look.seen = false
	}
}

// ease moves spring i towards target on sp, and says where it is.
func (st *loomState) ease(i int, target float32, sp kit.Spring) float32 {
	v := &st.v[i]
	if st.still || (st.resting && st.fresh&(1<<i) == 0) {
		v.x, v.v = target, 0
		return target
	}
	if v.x == target && v.v == 0 {
		return target
	}
	var rests bool
	v.x, v.v, rests = sp.Step(v.x, v.v, target, st.dt)
	if !rests {
		st.moving = true
	}
	return v.x
}

// put sets spring i going from x, at rest, towards a target that is not x.
func (st *loomState) put(i int, x float32) {
	st.v[i] = loomSpring{x: x}
	st.fresh |= 1 << i
}

// kick gives spring i a push of speed v, which it then comes back from on its own spring.
func (st *loomState) kick(i int, v float32) {
	st.v[i].v += v
	st.fresh |= 1 << i
}

// loomDetail are the kinds of small detail that the loom draws, which a test counts and leaves out, one at a time (loomOff): each
// is in the picture, and the ones that move do so on a phase of their own while the picture is awake. The loom at rest draws those
// that do not move.
type loomDetail uint

const (
	detailWood     loomDetail = iota // the grain and the pegs of the beam
	detailTexture                    // the threads of the cloth: the warp that runs through it, the picks of the weft, the slubs
	detailFolds                      // the folds that the cloth hangs in, which lean with the pointer
	detailSheen                      // the sweep of light across the cloth
	detailShaft                      // the shaft of the lamp
	detailMotes                      // the lint in the shaft
	detailSway                       // the loose warp, swaying
	detailBeater                     // the beater that swings, strikes and settles
	detailWeights                    // the weights that swing, each on a phase of its own
	detailFray                       // the loose ends, fraying where a stripe broke, was cut or comes undone
	detailSpools                     // the spools of those that wait
	detailTrail                      // the thread that trails the shuttle, and the weft that it has just laid
	detailShed                       // the heddle: alternate threads of the warp shifted where the shuttle weaves
	detailLight                      // the pointer's light
	detailRipple                     // the ripple of a press
	detailSelvedge                   // the selvedge of the cloth
	detailTie                        // the bands that tie the warp to the weights
	detailLease                      // the lease rod that the threads of the loose warp cross
	detailBadge                      // the tab of the operation at the start of a stripe
	detailSeam                       // the stitches where a stripe was taken out and the cloth closed
	detailFibres                     // the fibres that fall from a stripe that comes undone
	detailPulse                      // the bead that a line of vfox sends along the thread
	detailSweep                      // the new colour that sweeps over the old, where a plugin is updated
	detailShimmer                    // the light that passes over each stripe in turn, where all of them are updated
	detailTwinkle                    // the glints on a stripe that was updated
	detailGlow                       // the light that a success brings to the cloth
	detailWash                       // the wash of the colour of the error that a failure brings
	detailMotif                      // the patterns woven into the cloth that was woven before
	detailHem                        // the hem under the beam, where the cloth is stitched to it
	detailEmblem                     // the plugin woven faintly into a cloth with no task in it
	detailCount
)

// loomOff is the kinds of detail that the loom leaves out: none, but in a test.
var loomOff atomic.Uint32

// loomDrawn says whether the loom draws the kind of detail k.
func loomDrawn(k loomDetail) bool { return loomOff.Load()&(1<<k) == 0 }

// has says whether the loom draws the kind of detail k, and notes that this frame does.
func (sc *loomScene) has(k loomDetail) bool {
	if !loomDrawn(k) {
		return false
	}
	sc.st.drawn |= 1 << k
	return true
}

// loomFoot is what the line under the picture says, which is built again only where what it is made of changes.
type loomFoot struct {
	task                         int
	operation, sdk, status, word string
	text                         string
	ok                           bool
}

// loomChip is what the chip of those that wait says, built again only where how many wait, or the language, changes.
type loomChip struct {
	count int
	lang  string
	text  string
}

// loomTexts are the texts of the loom laid out once: for each size and weight their style, so that a frame builds none, and the
// widths of the lines that were measured.
type loomTexts struct {
	spans  map[loomFace]style.Attr
	widths map[loomLine][2]float32
}

// loomFace is a size and a weight of the font of the interface.
type loomFace struct {
	size   float32
	weight int
}

// loomLine is a line of text in a face.
type loomLine struct {
	text string
	face loomFace
}

// span is the span of text in face, with the style of the face made once.
func (t *loomTexts) span(text string, face loomFace) ui.Span {
	if t.spans == nil {
		t.spans = map[loomFace]style.Attr{}
	}
	attr, ok := t.spans[face]
	if !ok {
		attr = style.Of(style.Font(kit.UIFamilies), style.FontSize(face.size), style.FontWeight(style.Weight(face.weight)))
		t.spans[face] = attr
	}
	return ui.Span{Text: text, Style: attr}
}

// measure is the width and the height of text in face, remembered. The remembered lines are dropped when they would pile up.
func (t *loomTexts) measure(p *ui.Painter, text string, face loomFace) (w, h float32) {
	if t.widths == nil || len(t.widths) > 96 {
		t.widths = map[loomLine][2]float32{}
	}
	key := loomLine{text, face}
	if m, ok := t.widths[key]; ok {
		return m[0], m[1]
	}
	w, h = measure(p, t.span(text, face))
	t.widths[key] = [2]float32{w, h}
	return w, h
}

// loomSaid is told each text that the loom writes, where a test reads them: the texts of a picture are drawn with the painter, and
// are no widgets that a window lists.
var loomSaid func(text string)

// write writes text in face with its top left corner at (x, y).
func (t *loomTexts) write(p *ui.Painter, text string, face loomFace, x, y float32, col style.Color) {
	if loomSaid != nil {
		loomSaid(text)
	}
	write(p, t.span(text, face), x, y, col)
}

// sdkPath is the path of the shape of a plugin, 13 dp wide around the origin of its transform, made once.
func (st *loomState) sdkPath(sdk string) *ui.Path {
	if path, ok := st.sdkPaths[sdk]; ok {
		return path
	}
	if len(st.sdkPaths) > 32 {
		clear(st.sdkPaths)
	}
	path := &ui.Path{}
	kit.AppendShape(path, kit.DecorativeShape(sdk).Cubics, ui.Rect{X: -6.5, Y: -6.5, W: 13, H: 13}, 0, 1)
	st.sdkPaths[sdk] = path
	return path
}

// nameOf is the name of a stripe, which is cut to fit its column: built when the stripe first shows it, then kept.
func (st *loomState) nameOf(sdk string) string {
	if name, ok := st.names[sdk]; ok {
		return name
	}
	if len(st.names) > 64 {
		clear(st.names)
	}
	name := shorten(sdk, 16)
	st.names[sdk] = name
	return name
}

// loomSine is sin(2π·phase·hz + offset), which is where a thing that sways by the clock of the picture is.
func loomSine(phase, hz, offset float64) float32 {
	return float32(math.Sin(2*math.Pi*phase*hz + offset))
}

// loomHash is a number from 0 to 1 that i and salt make, the same in every frame and in the web interface: what each of the many
// threads has of its own (its strength, its place, its length).
func loomHash(i int, salt uint32) float32 {
	x := uint32(i)*2654435761 ^ salt*2246822519 //nolint:gosec // i is a small index, and a hash wraps whatever it is.
	x ^= x >> 16
	x *= 0x7feb352d
	x ^= x >> 15
	x *= 0x846ca68b
	x ^= x >> 16
	return float32(x>>8) / (1 << 24)
}

// loomBell is a bump that is 1 at 0 and 0 from radius on, smooth between.
func loomBell(d, radius float32) float32 {
	if d >= radius {
		return 0
	}
	k := 1 - (d/radius)*(d/radius)
	return k * k
}

// loomRect is the rectangle at (x, y), w by h.
func loomRect(x, y, w, h float32) ui.Rect { return ui.Rect{X: x, Y: y, W: w, H: h} }

// clamp32 is v held between low and high.
func clamp32(v, low, high float32) float32 { return min(max(v, low), high) }

// loomSmooth is the smooth step of u, held between 0 and 1.
func loomSmooth(u float32) float32 {
	u = clamp32(u, 0, 1)
	return u * u * (3 - 2*u)
}
