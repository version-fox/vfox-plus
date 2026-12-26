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

// The lists of projects are awake when they are touched (docs/en/dev/design-system.md#awake-on-touch), in the desktop application and
// in the phone app alike:
//
//   - the rows of a list that was just shown come in one after the other (kit.Entrance); a row that comes later grows in where it
//     belongs, the rows after it make room, and a project that was added drops into its place from the button that adds it; a row
//     that goes collapses, and the rows after it follow the room that closes (Rows);
//   - the tile of a project breathes while the pointer, the finger or the keyboard is on its row, and for the tail after, and
//     turns a little while its row is pressed; the tile of a project that misses tools shakes once, as that is first shown, and
//     rests (Rows.Tile);
//   - at rest nothing runs: no timer, no frame, no layer.
//
// Every spring is a spring of the motion scheme (kit.Expressive); the clock of the breath is kit.Awake. The web interface does the same
// with mygo/web/src/project-motion.ts, on the numbers below.

import (
	"math"
	"slices"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// The numbers of the motion of the tile of a project and of the row of a project that was added.
const (
	// TileLeanScale is how much larger a tile is while the pointer or the keyboard is on its row, on the fast spatial spring, as a share
	// of its size: it rises by LiftRise too, and its shadow grows (kit.Lifting). The breath comes over it, and is only where the clock of
	// the tile is awake: the swell of a breath is a wave, which may be at its trough as the pointer comes, and the tile always answers.
	TileLeanScale = 0.04
	// TilePressScale is how large a tile that is pressed is, as a share of its size: it sinks by 8 %.
	TilePressScale = 0.92
	// TilePressTurn is how far a tile that is pressed turns, in degrees.
	TilePressTurn = 12
	// ShakeReach is how far a tile that shakes is pulled to the side by the first kick, in dp, and ShakeTurn how far it turns, in degrees.
	ShakeReach = 4
	ShakeTurn  = 6
	// ShakeStep is how long each kick of the shake lasts before the next one.
	ShakeStep = 70 * time.Millisecond
	// DropScale is how large a row that drops in from the button is as it leaves it, as a share of its size.
	DropScale = 0.6
	// DropRise is how far below its place a row rises as it comes in where there is no button to leave: in dp.
	DropRise = 12
)

// ShakeKicks are the targets of the shake, in shares of ShakeReach and ShakeTurn, one for each ShakeStep: the tile is pulled to one
// side, to the other, back a little less each time, and comes to rest at 0. Each is a new target of the fast spatial spring, which
// alone overshoots too little (9 %) to be seen shake.
var ShakeKicks = [...]float32{1, -0.8, 0.5, -0.25, 0}

// RowsSpec says how a list of rows moves.
type RowsSpec struct {
	// Tail is how long the tiles of the rows keep moving after the last touch: kit.DesktopTail by default, kit.PhoneTail for a finger.
	Tail time.Duration
	// Drop gives where the control was that the row of the item with the ID leaves, as it drops into its place (the button that adds a
	// project), in the window, and whether there is one: it is asked as a row is made that comes after the list was shown, and where
	// the control was when it was pressed is what it says, for the control may be gone by then, as the button of a suggestion is when
	// its folder is added. A row that comes where there is none rises into its place.
	Drop func(id any) (ui.Rect, bool)
}

// Rows is a list of rows, in the manner of kit.ListGroup, whose rows move as they come, go and change places, and whose tiles are
// alive. Make one for each list, as the page that shows the list is made, and give its tiles to the items of the list (Tile).
type Rows struct {
	k    kit.Ctx
	spec RowsSpec
	// shown says that a frame was drawn since the list was made: the rows made after it come in on their own.
	shown bool
	hosts map[any]*host
}

// host is what a row holds for its tile: where the pointer is, and how far the row is in the list.
type host struct {
	wrap    ui.Element
	hovered *ui.Signal[bool]
	index   int
	late    bool
	// life is the clock and the springs of the tile of the row, once it has one.
	life *life
}

// NewRows makes the list of a page.
func NewRows(k kit.Ctx, spec RowsSpec) *Rows {
	if spec.Tail <= 0 {
		spec.Tail = kit.DesktopTail
	}
	return &Rows{k: k, spec: spec, hosts: map[any]*host{}}
}

// still says that nothing moves: the theme moves nothing, or the desktop or the phone asks for less motion.
func still(k kit.Ctx) bool {
	return ui.Untrack(k.Theme).Still(ui.Untrack(ui.Current().Preferences).ReduceMotion)
}

// rowKey is the key of a row: the ID of its item, and how many items before it have that ID, which tells apart items of one ID; an
// item without an ID is keyed by its place. An item that starts or stops reacting to the pointer (OnClick) has another row, as
// kit.ListItem reacts or not as it is made.
type rowKey struct {
	id     any
	index  int
	reacts bool
}

// hasKey tells whether an ID identifies something: nil and the empty string do not.
func hasKey(id any) bool {
	if text, ok := id.(string); ok {
		return text != ""
	}
	return id != nil
}

// keysOf are the keys of the rows of items.
func keysOf(items []kit.ListItemSpec) []rowKey {
	keys := make([]rowKey, len(items))
	seen := map[any]int{}
	for i, item := range items {
		reacts := item.OnClick != nil
		if !hasKey(item.ID) {
			keys[i] = rowKey{index: -1 - i, reacts: reacts}
			continue
		}
		keys[i] = rowKey{id: item.ID, index: seen[item.ID], reacts: reacts}
		seen[item.ID]++
	}
	return keys
}

// List lists what items gives, which it follows, as kit.ListGroup does: an item keeps its row while its ID does, and the rows of
// the IDs that went go.
//
// The rows that the list is made with come in one after the other (kit.Entrance); the page that has them arrives as a whole. A row
// that comes later grows in where it belongs and a row that goes collapses out, on the default spatial spring, the rows after it
// following the room. A row that comes later drops from the control that adds it (RowsSpec.Drop). With less motion the rows come and go
// at once.
func (r *Rows) List(items func() []kit.ListItemSpec) ui.Element {
	keys := ui.NewMemoFunc(func() []rowKey { return keysOf(items()) }, slices.Equal[[]rowKey])
	places := ui.NewMemoFunc(func() map[rowKey]int {
		places := make(map[rowKey]int, len(keys.Get()))
		for i, key := range keys.Get() {
			places[key] = i
		}
		return places
	}, nil)
	// A frame later the list is shown: the rows that are made after it come in on their own.
	ui.OnFrame(func(ui.Frame) bool {
		r.shown = true
		return false
	})
	return ui.Column().Style(s.Gap(2)).Children(func() {
		ui.For(keys.Get, func(key rowKey) rowKey { return key }, func(key rowKey) { r.row(key, items, places) })
	})
}

// moves is the style of a row that grows in as it comes and collapses out as it goes, as the rows of kit.CollapseRows do: the room
// that it takes follows the default spatial spring, and the rows after it follow the room, which the layout moves them with. They do
// not glide as well (kit.ReorderRows): a row that glides to the place that the layout has given it lags behind the room that closes
// ahead of it, and is under what comes after the list for a moment. No layer is made. With less motion it is at its end at once.
func (r *Rows) moves() s.Attr {
	k := r.k
	return s.Dynamic(func() s.Attr {
		theme := k.Theme()
		if theme.ReducedMotion {
			return s.Of(s.Enter(s.Collapse(true)), s.Exit(s.Collapse(true)), ui.Animate(nil))
		}
		moves := ui.Animate(&ui.Transition{Pose: true, Animation: theme.Motion.DefaultSpatial.Anim()})
		return s.Of(s.Enter(s.Collapse(true)), s.Exit(s.Collapse(true)), moves)
	})
}

// row makes the row of the item with the key: the row of kit.ListItem in a box of its own, which carries the motion of the row and
// is a group, whose states the tile of the row follows.
func (r *Rows) row(key rowKey, items func() []kit.ListItemSpec, places *ui.Memo[map[rowKey]int]) {
	k := r.k
	index := ui.Untrack(func() int { return places.Get()[key] })
	h := &host{hovered: ui.NewSignal(false), index: index, late: r.shown}
	wrap := ui.Column().Style(r.moves()).Group()
	h.wrap = wrap
	if key.index == 0 && hasKey(key.id) {
		r.hosts[key.id] = h
		ui.OnCleanup(func() {
			if r.hosts[key.id] == h {
				delete(r.hosts, key.id)
			}
		})
	}
	wrap.OnHover(func(in bool) { h.hovered.Set(in) })
	var last kit.ListItemSpec
	wrap.Children(func() {
		kit.ListItem(k, func() kit.ListItemSpec {
			list := items()
			if i, ok := places.Get()[key]; ok && i < len(list) {
				last = list[i]
				last.Position = kit.PositionOf(i, len(list))
			}
			return last
		})
	})
	if !h.late {
		r.rise(wrap, index)
		return
	}
	r.drop(wrap, key.id)
}

// rise has a row that the list is made with come in on its turn: StaggerRise dp below its place, it sets off in the frame after the
// one that shows it, StaggerDelay after the first row, and settles in its place on the default spatial spring, as kit.Entrance has the
// items of a group come in. It is that without the fade: a row that fades has to be drawn in a layer, a new one in each frame while
// it fades (14 for a row of a list, measured), which the desktop does without (docs/en/dev/memory.md#motion-and-memory). The rows of
// a list are as large as its page between them, and move as what is that large does (kit.MoveBy): by a pose where a GPU draws the
// window, and by their offset where the processor does, which paints a pose point by point over all that it moves, up to the last
// hundredth of a dp of the tail of the spring. The rows after the eighth, and all of them with less motion, are in their places from
// the start.
func (r *Rows) rise(wrap ui.Element, index int) {
	delay, takes := kit.StaggerDelay(index)
	if !takes || still(r.k) {
		return
	}
	theme := ui.Untrack(r.k.Theme)
	y := ui.NewAnimated(kit.StaggerRise, ui.Smooth)
	kit.MoveBy(r.k, wrap, nil, y)
	ui.OnFrame(func(ui.Frame) bool {
		up := theme.Motion.DefaultSpatial.RiseAnim()
		up.Delay = delay
		y.Animate(0, up)
		return false
	})
}

// drop has a row that came after the list was shown leave the control that adds it and drop into its place: it is as small as it
// grows from, at the control, and goes to its place on the default spatial spring, growing as it goes (which overshoots a little, so
// that it settles). Where there is no control it rises from below. With less motion it is in its place.
func (r *Rows) drop(wrap ui.Element, id any) {
	k := r.k
	if still(k) {
		return
	}
	theme := ui.Untrack(k.Theme)
	// The control that the row leaves is the one that is said as the row is made: what adds it says so, and the next row that comes
	// without one rises from below.
	var from ui.Rect
	leaves := false
	if r.spec.Drop != nil {
		from, leaves = r.spec.Drop(id)
		leaves = leaves && from.W > 0
	}
	x, y := ui.NewAnimated(0, ui.Smooth), ui.NewAnimated(DropRise, ui.Smooth)
	scale := ui.NewAnimated(DropScale, ui.Smooth)
	// The row is laid out a frame after it is made, and where the control and its place are is known then: the frame that lays it
	// out draws nothing of it (an opacity of 0 is no paint, and of 1 no layer), and the next one has it at the control.
	veil := ui.NewAnimated(0, ui.Smooth)
	// The room that the row takes grows from nothing and clips it, so that it needs no fade, which would draw it in a layer.
	wrap.Style(ui.LivePose(ui.AnimatedPose{X: x, Y: y, Scale: scale}), ui.LiveOpacity(veil))
	frames := 0
	ui.OnFrame(func(ui.Frame) bool {
		frames++
		to := wrap.LayoutBounds()
		if to.W <= 0 && frames < 4 {
			return true
		}
		veil.Jump(1)
		up, grow := theme.Motion.DefaultSpatial.RiseAnim(), theme.Motion.DefaultSpatial.Anim()
		if leaves && to.W > 0 {
			// The row grows to its height as it comes: it leaves the control for the middle of where it ends.
			x.Jump(from.X + from.W/2 - (to.X + to.W/2))
			y.Jump(from.Y + from.H/2 - (to.Y + dropHeight/2))
		}
		x.Animate(0, up)
		y.Animate(0, up)
		scale.Animate(1, grow)
		return false
	})
}

// dropHeight is the height of a row of a list of projects as it ends, in dp, which the drop aims at while the row grows to it.
const dropHeight = 64

// dropExpiry is how long a place that a button was pressed at is kept for the row that it adds: the computer answers in less, and a
// row that comes later is not the one that the button added.
const dropExpiry = 20 * time.Second

// DropPlaces remembers where the buttons were that added the rows that are being added, as they were pressed, by the ID of the row that
// the item makes: what adds the item says so (From) before the row is made, and the row takes the place as it is made (Take, which
// RowsSpec.Drop is), which the button may have left by then (the button of a suggested folder goes with its row). A row that comes
// without one, as the project that an undo puts back does, rises from below. The zero DropPlaces is ready to use.
type DropPlaces struct{ places sync.Map }

// dropPlace is where a button was, and when.
type dropPlace struct {
	at   ui.Rect
	when time.Time
}

// From says that the row of the item with the ID drops from where button is now.
func (d *DropPlaces) From(id string, button ui.Element) {
	if at := button.Bounds(); at.W > 0 {
		d.places.Store(id, dropPlace{at, time.Now()})
	}
}

// Take is where the row of the item with the ID drops from, and whether it does. A place is taken once.
func (d *DropPlaces) Take(id any) (ui.Rect, bool) {
	key, ok := id.(string)
	if !ok {
		return ui.Rect{}, false
	}
	found, ok := d.places.LoadAndDelete(key)
	if !ok {
		return ui.Rect{}, false
	}
	place := found.(dropPlace)
	return place.at, time.Since(place.when) < dropExpiry
}

// Forget drops the place of the row of the item with the ID, as the item goes.
func (d *DropPlaces) Forget(id string) { d.places.Delete(id) }

// TileSpec describes the tile of a project.
type TileSpec struct {
	// Name is the name of the project, whose first letters the tile shows and whose hash picks its colours.
	Name string
	// Size is the side of the tile, in dp.
	Size float32
	// Status puts the badge of a severity on the tile, in a ring of the colour that it stands on, Ground.
	Status kit.Severity
	Ground kit.Color
	// Missing says that the project misses tools, which a binding follows: its tile shakes once as that begins, and as it is first
	// shown.
	Missing func() bool
}

// Tile is the tile of a project in the row of the item with the ID: the first letters of its name (core.ProjectMonogram) on a
// rounded square, in one of the colour pairs of the avatars (kit.AvatarColors), alive. It breathes (kit.Breath) while the pointer or
// the keyboard is on the row and for the tail after, rises on its shadow, turns while the row is pressed and shakes where the project
// misses tools. Give it to the Leading of the item. Where no row of the list has the ID it follows the pointer over itself.
func (r *Rows) Tile(id any, spec TileSpec) ui.Element {
	return newTile(r.k, spec, r.spec.Tail, r.hosts[id])
}

// Tile is the tile of a project that is in no row of a list: it follows the pointer over itself.
func Tile(k kit.Ctx, spec TileSpec) ui.Element { return newTile(k, spec, kit.DesktopTail, nil) }

// TileTail is Tile for the phone, whose finger covers what it touches.
func TileTail(k kit.Ctx, spec TileSpec, tail time.Duration) ui.Element {
	return newTile(k, spec, tail, nil)
}

// life is the clock and the springs of the tile of a project.
type life struct {
	k kit.Ctx
	c *ui.Context
	// wake is the clock of the breath, and loop what steps it in each frame while the tile is awake or shakes.
	wake *kit.Awake
	loop *ui.FrameLoop
	// seed puts the breath of the tile ahead of the clock by what its name makes it, so that tiles side by side are not in step.
	seed float64
	// swell and drift are the breath: the ratio of the size and the turn in degrees. x and turn are the shake, in dp and degrees. lean
	// follows whether the row is touched, from 0 to 1.
	swell, drift, x, turn, lean *ui.Animated
	shake                       shaking
	// pulse is what the clock said in the last frame.
	pulse kit.Pulse
}

// shaking is the sequence of kicks of a shake, which the loop sends.
type shaking struct {
	on bool
	// t is how long the shake has run: negative while it waits for the first kick.
	t time.Duration
	// at is the kick that was sent last, -1 for none.
	at int
}

// touch wakes the tile.
func (l *life) touch(kind kit.Touch) {
	l.wake.Poke(kind, l.c.Now())
	l.loop.Start()
}

// kick starts a shake that waits before the first kick.
func (l *life) kick(wait time.Duration) {
	l.shake = shaking{on: true, t: -wait, at: -1}
	l.loop.Start()
}

// frame steps the clock and the shake to the frame, and says whether the tile asks for another one.
func (l *life) frame(f ui.Frame) bool {
	if still(l.k) {
		l.swell.Jump(1)
		l.drift.Jump(0)
		l.shake.on = false
		l.x.Jump(0)
		l.turn.Jump(0)
		return false
	}
	if l.wake.Paused() {
		// A window that is hidden or has lost the focus asks for no frame: the tile goes on from where it was when it is back.
		return false
	}
	pulse := l.wake.Advance(f.Now, false)
	l.pulse = pulse
	scale, turn := kit.Breath(float64(pulse.Energy), pulse.Phase+l.seed)
	l.swell.Jump(float32(scale))
	l.drift.Jump(float32(turn * 180 / math.Pi))
	l.stepShake(f.Delta)
	awake := pulse.Awake || l.shake.on
	if awake {
		// The application trims the memory that the frames left once it rests (Env.Painting).
		l.k.Env.PaintsAgain()
	}
	return awake
}

// stepShake sends the kick that the shake is at, as a new target of the fast spatial spring.
func (l *life) stepShake(delta time.Duration) {
	sh := &l.shake
	if !sh.on {
		return
	}
	sh.t += delta
	if sh.t < 0 {
		return
	}
	at := int(sh.t / ShakeStep)
	if at == sh.at {
		return
	}
	sh.at = at
	kick := float32(0)
	if at < len(ShakeKicks) {
		kick = ShakeKicks[at]
	}
	anim := ui.Untrack(l.k.Theme).Motion.FastSpatial.Anim()
	l.x.Animate(kick*ShakeReach, anim)
	l.turn.Animate(kick*ShakeTurn, anim)
	if at >= len(ShakeKicks)-1 {
		sh.on = false
	}
}

// newTile makes the tile of spec in the row of h, which is nil where there is none.
func newTile(k kit.Ctx, spec TileSpec, tail time.Duration, h *host) ui.Element {
	size := spec.Size
	if size <= 0 {
		size = 40
	}
	background, foreground := kit.AvatarColors(spec.Name)
	tile := ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Radius(size*0.3), k.Background(background),
		s.Align(s.Center), s.Justify(s.Center))
	kit.Badge(k, tile, spec.Status, size, spec.Ground)
	tile.Children(func() {
		style := kit.Emph(kit.TitleMedium).WithSize(kit.ScaleSize(size * 0.36)).WithWeight(700)
		kit.Line(k, core.ProjectMonogram(spec.Name), style, foreground, kit.InitialText())
	})
	if still(k) {
		return tile
	}
	c := ui.Current()
	l := &life{
		k: k, c: c, wake: k.NewAwake(kit.AwakeSpec{Tail: tail, Entrance: kit.AvatarEntrance}),
		seed:  kit.BreathPhase(kit.StableHash(spec.Name)),
		swell: ui.NewAnimated(1, ui.Smooth), drift: ui.NewAnimated(0, ui.Smooth), x: ui.NewAnimated(0, ui.Smooth), turn: ui.NewAnimated(0, ui.Smooth),
		shake: shaking{at: -1},
	}
	// A frame steps the clock while the tile is awake, and the first one starts its entrance; at rest it stays stopped.
	l.loop = ui.OnFrame(l.frame)
	if h != nil {
		h.life = l
	}
	theme := ui.Untrack(k.Theme)
	// Where the pointer is: over the row that holds the tile, or over the tile itself.
	var over func() bool
	if h != nil {
		over = h.hovered.Get
	} else {
		hovered := ui.NewSignal(false)
		tile.OnHover(func(in bool) { hovered.Set(in) })
		over = hovered.Get
	}
	// What touches the row wakes the tile: the pointer as it comes onto it, the keyboard as it takes the focus.
	ui.Effect(func() {
		touched := over()
		if h != nil && h.wrap.FocusWithin() {
			l.touch(kit.TouchKey)
		}
		if touched {
			l.touch(kit.TouchPointer)
		}
	})
	// A window that is hidden or has lost the focus stops it at once, and it goes on from where it was when the window is back.
	active, hidden := c.WindowActive(), c.WindowHidden()
	ui.Effect(func() {
		paused := !active.Get() || hidden.Get()
		l.wake.Pause(paused, c.Now())
		if !paused {
			l.loop.Start()
		}
	})
	// The tile leans out of its row while it is touched, as a card that is picked up does (kit.Lifting): it rises and its shadow grows.
	l.lean = k.Animate(func() float32 { return kit.Flag(over()) }, kit.FastSpatial)
	lift := kit.NewLift(k, over)
	tile.Style(
		lift.Shadow(k, 0),
		s.GroupPressed(s.Of(s.Scale(TilePressScale), s.Rotate(TilePressTurn))),
		ui.Animate(&ui.Transition{Pose: true, Animation: theme.Motion.FastSpatial.Anim()}),
		ui.LivePose(func() s.Transform {
			lean := l.lean.Get()
			return s.Transform{
				X: l.x.Get(), Y: -kit.LiftRise * lean, Scale: l.swell.Get() * (1 + TileLeanScale*lean), Rotate: l.drift.Get() + l.turn.Get(),
			}
		}),
	)
	if spec.Missing != nil {
		wait := kit.Expressive.DefaultSpatial.SettleTime()
		if h != nil {
			delay, _ := kit.StaggerDelay(h.index)
			wait += delay
		}
		if ui.Untrack(spec.Missing) {
			l.kick(wait)
		}
		ui.Watch(spec.Missing, func(now, was bool) {
			if now && !was {
				l.kick(wait)
			}
		})
	}
	return tile
}
