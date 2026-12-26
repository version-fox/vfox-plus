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

// The motion of the pages of the plugins, awake as they are touched (docs/en/dev/design-system.md#awake-on-touch): the rows of a list
// that comes to a page settle in one after another, from the side that the page comes from; a mark that was not there is stamped on, and
// the button that sets a version in use is filled across as it is pressed (Wipe). They are the desktop's and the phone's alike, made of the
// primitives of the kit and of the springs of its scheme, on the numbers that the web interface has (mygo/web/src/toolchain-motion.ts,
// which a test holds to these). Each runs for as long as its spring moves and asks for no frame after: with less motion (Theme.Still)
// nothing is made, and what comes is in its place at once.

import (
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// The numbers of the motion of the pages of the plugins, which the web interface has too.
const (
	// ArrivalWindow is how long after the first row of a list was made another may still be made and come in with it: what a page
	// makes in one pass, as it is shown, settles in one after another, and a row that is made later (one that is scrolled to, or
	// that a change adds) is in its place at once, so that the layers that a fade makes are made as the page is shown, and not again.
	ArrivalWindow = 200 * time.Millisecond
	// SideFrom is how far to the side of its place a row starts, in dp: the rows of the versions come from the end, where the page of
	// the plugin comes from, and a page that is gone back to has them come from the start.
	SideFrom = 24
	// StampFrom is the size that a mark that is stamped on starts from, as a ratio of its own: it settles at its size on the fast
	// spatial spring, which goes past it a little, as a stamp is pressed.
	StampFrom = 0.5
	// CheckWindow is how long after the progress of an installation went the check that comes is stamped on: the version is listed as
	// installed a moment after its work ends, and a check that comes much later is not the work's.
	CheckWindow = 5 * time.Second
)

// arrives says that the rows of a list come in on their turns (Arrival.Hold). It is true but for a test that tells what the arrival costs,
// which draws the same page with and without it.
var arrives = true

// SetArrival tells whether the rows of the lists come in on their turns, and returns what puts it back: for the tests that tell what the
// arrival costs, which draw a page with it and without it, as the pages draw without it where the desktop asks for less motion.
func SetArrival(on bool) (restore func()) {
	was := arrives
	arrives = on
	return func() { arrives = was }
}

// Arrival numbers the rows of a list that come in together, in the order that they are made in, which is the order of the list: the
// first of them (kit.StaggerMax of them at the most) settles in first, kit.StaggerStep before the next. A page has one, which the rows
// that it is made of ask for their turn. A list that is made as it scrolls (ui.List) makes the rows in view in one pass, and the rest
// as it is scrolled to: only the first are part of the arrival.
type Arrival struct {
	// Heavy says that the rows are as large as a part of the page, a card that is as wide as the page and as high as three rows. A
	// window that the processor draws (kit.Env.Software) draws every pixel of what moves in each frame, which the rows of a page of
	// them take more than the budget of a frame for; they are in their places at once there, as the groups of the settings are
	// (docs/en/dev/design-system.md#awake-on-touch), and come in where a GPU draws the window.
	Heavy bool
	// Wide says that the rows are as wide as the page, such as those of the details of a plugin and of the notices: a window that the
	// processor draws has them come in by an offset, which lays them out where they come from, as it does what is large (kit.MoveBy), and not
	// by a pose, which it paints point by point over all of each row in each frame.
	Wide bool

	key   any
	made  int
	first time.Time
}

// Next is the index of the row that is made now among those that come in together, and whether it comes in with the page. key says
// which of the lists of the page the row is in (the versions, the options): a row of another one than the one before starts the arrival
// over, so that the rows of a tab that is shown come in as those of the page did.
func (a *Arrival) Next(key any) (index int, with bool) {
	now := ui.Current().Now()
	if a.made == 0 || a.key != key {
		a.key, a.made, a.first = key, 0, now
	}
	a.made++
	return a.made - 1, now.Sub(a.first) <= ArrivalWindow
}

// Open tells whether the page is still arriving: no row of it was made yet, or the first was made ArrivalWindow ago or less. What is
// made after that is a change of the page and not part of its arrival, as a mark that a version gets by being used (Stamp).
func (a *Arrival) Open() bool {
	return a.made == 0 || ui.Current().Now().Sub(a.first) <= ArrivalWindow
}

// Hold makes the column that holds a row that comes in on its turn, and builds the row in it. side says where the row comes from, 1 for
// the end and -1 for the start (SideFrom dp from its place); 0 has it rise from below, as the rows of the kit's entrance do
// (kit.StaggerRise). The row is in its place from the start where it is one of those that come after the eighth, where it comes after
// the page was shown, and where the theme or the desktop asks for less motion.
func (a *Arrival) Hold(k kit.Ctx, key any, side float32, build func()) ui.Element {
	index, with := a.Next(key)
	delay, takes := kit.StaggerDelay(index)
	if !arrives || !with || !takes || (a.Heavy && k.Env.Software.Peek()) {
		return ui.Column().Children(build)
	}
	return slide(k, side, delay, a.Wide, build)
}

// Rise is the motion of a row that the kit makes from its item (kit.ListItemSpec.Parts), which comes in on its turn as one of Hold does:
// it rises kit.StaggerRise dp into its place, kit.StaggerDelay after the first of the rows that come in together, on the default spatial
// spring, as a pose and no more (kit.Rise). It is for a list that the kit builds from its items as a whole (kit.ListGroup), which the
// rows cannot be held one by one in, as those of the notices that collapse out of a group and grow into another (kit.CollapseRows).
// Nothing for a row that comes after the page was shown, or after the eighth, or where the theme or the desktop asks for less motion.
func (a *Arrival) Rise(k kit.Ctx, key any) []kit.Part {
	index, with := a.Next(key)
	if !arrives || !with || (a.Heavy && k.Env.Software.Peek()) {
		return nil
	}
	return []kit.Part{kit.Rise(k, index)}
}

// Group is kit.ListGroup with the rows coming in on their turns (Hold): the items that items gives, which it follows, each in the row of
// its ID (ListItemSpec.ID, which every item of the group has), the corners that its place in the group gives it, and the rows of a group 2
// dp apart. A row that an item brings after the group was shown is in its place at once, and so is one after the eighth. side and key are
// those of Hold.
//
// The items are asked for once for each change of what they read, however many rows read them, as kit.ListGroup does (a memo of the
// function), and each row finds its item by the place of its ID. A row that called the function itself made the work of a change as many
// times as there are rows: 40 200 items for the 200 versions that a page lists at first, 360 600 for 600.
func (a *Arrival) Group(k kit.Ctx, key any, side float32, items func() []kit.ListItemSpec) ui.Element {
	list := ui.NewMemoFunc(items, nil)
	ids := ui.NewMemoFunc(func() []any {
		items := list.Get()
		ids := make([]any, len(items))
		for i, item := range items {
			ids[i] = item.ID
		}
		return ids
	}, func(a, b []any) bool { return slices.Equal(a, b) })
	// Where each ID is in the list, so that a row finds its item at once: the first of the items that have the same ID, as a search would.
	places := ui.NewMemoFunc(func() map[any]int {
		ids := ids.Get()
		places := make(map[any]int, len(ids))
		for i, id := range ids {
			if _, taken := places[id]; !taken {
				places[id] = i
			}
		}
		return places
	}, nil)
	return ui.Column().Style(s.Gap(2)).Children(func() {
		ui.For(ids.Get, func(id any) any { return id }, func(id any) {
			// A row that goes may read the list once more, without its item: it keeps the item that it had.
			var last kit.ListItemSpec
			a.Hold(k, key, side, func() {
				kit.ListItem(k, func() kit.ListItemSpec {
					items := list.Get()
					if i, ok := places.Get()[id]; ok && i < len(items) {
						last = items[i]
						last.Position = kit.PositionOf(i, len(items))
					}
					return last
				})
			})
		})
	})
}

// Slide makes the column that holds what build makes, and has it come into its place on the default spatial spring, delay after the
// frame that shows it: from side * SideFrom dp off its place, or, for 0, from kit.StaggerRise dp below it. It moves what it holds by
// its pose, and makes no layer: a row as wide as a page, faded, is a layer as large as the row, in each frame of the entrance
// (docs/en/dev/memory.md#motion-and-memory). Where the theme or the desktop asks for less motion it is in its place at once.
func Slide(k kit.Ctx, side float32, delay time.Duration, build func()) ui.Element {
	return slide(k, side, delay, false, build)
}

// slide is Slide that moves what it holds as what is large is moved (kit.MoveBy) where wide says that it is as wide as a page.
func slide(k kit.Ctx, side float32, delay time.Duration, wide bool, build func()) ui.Element {
	holder := ui.Column()
	theme := ui.Untrack(k.Env.Theme)
	if theme.Still(ui.Untrack(ui.Current().Preferences).ReduceMotion) {
		return holder.Children(build)
	}
	across, rise := float32(side*SideFrom), float32(0)
	if side == 0 {
		rise = kit.StaggerRise
	}
	x, y := ui.NewAnimated(across, theme.Motion.DefaultSpatial.RiseAnim()), ui.NewAnimated(rise, theme.Motion.DefaultSpatial.RiseAnim())
	switch {
	case !wide:
		holder.Style(ui.LivePose(ui.AnimatedPose{X: x, Y: y}))
	case side == 0:
		kit.MoveBy(k, holder, nil, y)
	default:
		kit.MoveBy(k, holder, x, nil)
	}
	// It sets off in the frame after the one that shows it where it starts.
	ui.OnFrame(func(ui.Frame) bool {
		spatial := theme.Motion.DefaultSpatial.RiseAnim()
		spatial.Delay = delay
		x.Animate(0, spatial)
		y.Animate(0, spatial)
		return false
	})
	return holder.Children(build)
}

// Stamp makes the box that holds a mark that was not there and is stamped on: it starts StampFrom of its size and transparent, and
// settles at its size on the fast spatial spring, which goes past it a little, while it fades in on the fast effects spring, which does
// not. It builds the mark in the box. Give it to a mark that comes after the page was shown (Arrival.Open), as a version becomes the
// one in use: a mark that the page is made with is in its place, as the page arrives as a whole. Where the theme or the desktop asks
// for less motion it is in its place at once.
func Stamp(k kit.Ctx, build func()) ui.Element {
	box := ui.Row().Style(s.Align(s.Center))
	theme := ui.Untrack(k.Env.Theme)
	if theme.Still(ui.Untrack(ui.Current().Preferences).ReduceMotion) {
		return box.Children(build)
	}
	size := ui.NewAnimated(StampFrom, theme.Motion.FastSpatial.Anim())
	fade := ui.NewAnimated(0, theme.Motion.FastEffects.Anim())
	box.Style(ui.LivePose(ui.AnimatedPose{Scale: size}), ui.LiveOpacity(fade))
	ui.OnFrame(func(ui.Frame) bool {
		size.Animate(1, theme.Motion.FastSpatial.Anim())
		fade.Animate(1, theme.Motion.FastEffects.Anim())
		return false
	})
	return box.Children(build)
}

// Wipe is the fill that crosses a button as it is pressed: a pill of the colour of what the press makes, with its mark, that is shown
// from the start of the button to its end on the default effects spring, which does not overshoot (a clip that went past the button
// would show nothing more). The press is made and the button goes after the fill has crossed, which Holding tells: a row that swaps
// the button for what shows the work follows it, and the fill is the last that the button shows. It costs nothing at rest: the fill is
// made as it plays, and is shown by a clip at the time of the paint, which moves no layout and makes no layer.
type Wipe struct {
	k       kit.Ctx
	reveal  *ui.Animated
	playing *ui.Signal[bool]
	// loop ends the wipe once the fill has crossed the button. It is made with the wipe, where the row that holds the button is made, and
	// goes with the row, as the spring does: a loop that a press made in its handler is owned by nothing, and where the row went while the
	// fill crossed the button it asked for a frame in every refresh of the window, for ever, as the spring that it waits for went with the
	// row and never came to rest.
	loop *ui.FrameLoop
}

// NewWipe makes the wipe of one button, in the scope that is made now: the row of the button.
func NewWipe(k kit.Ctx) *Wipe {
	w := &Wipe{k: k, reveal: ui.NewAnimated(0, ui.Animation{}), playing: ui.NewSignal(false)}
	w.loop = ui.OnFrame(w.step)
	return w
}

// step is what the loop does in each frame: nothing while the wipe does not play (the loop ends in the first frame that it runs in, and
// Play starts it again), and, once the fill has crossed the button, the end of the wipe.
func (w *Wipe) step(ui.Frame) bool {
	if !w.playing.Peek() {
		return false
	}
	if !w.reveal.Settled() {
		return true
	}
	w.playing.Set(false)
	w.reveal.Jump(0)
	return false
}

// Over makes the box that holds what build makes, with the fill over it while the wipe plays: the fill is ground, with the mark
// (an icon of the icons of the application) on it in onGround, and is shown as far as the wipe has come.
func (w *Wipe) Over(build func(), ground, onGround kit.Color, mark string) ui.Element {
	box := ui.Row().Style(s.Align(s.Center))
	return box.Children(func() {
		build()
		ui.Show(w.playing.Get, func() {
			ui.Row().Style(s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0), s.Align(s.Center), s.Justify(s.Center),
				s.Radius(kit.CornerFull), w.k.Background(ground),
				s.ClipInset(w.inset)).Children(func() {
				kit.Icon(w.k, mark, 24, onGround, 0)
			})
		})
	})
}

// WipeEdge is the radius of the edge that leads the fill, in dp: half of the height of a button.
const WipeEdge = 20

// inset is how much of the fill is still cut off at its end, as the wipe has come. It is what the paint asks in each frame, and makes
// of the spring and of nothing else, so that a frame of the wipe allocates nothing of its own.
func (w *Wipe) inset() s.Inset {
	return s.Inset{Right: 100 * (1 - min(max(w.reveal.Get(), 0), 1)), Percent: true, Radius: WipeEdge}
}

// Play starts the wipe, and tells whether it did: where the theme or the desktop asks for less motion nothing is shown, and the one
// who pressed goes on at once. A wipe that plays is not started again.
func (w *Wipe) Play() bool {
	theme := ui.Untrack(w.k.Env.Theme)
	if theme.Still(ui.Untrack(ui.Current().Preferences).ReduceMotion) || w.playing.Peek() {
		return false
	}
	w.reveal.Jump(0)
	w.playing.Set(true)
	w.reveal.Animate(1, theme.Motion.DefaultEffects.Anim())
	w.loop.Start()
	return true
}

// Holding follows whether the wipe plays, which a row that swaps the button for what shows the work waits for.
func (w *Wipe) Holding() bool { return w.playing.Get() }
