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

package screens

// The overview and the page of the notices are awake on touch (docs/en/dev/design-system.md#awake-on-touch), on the numbers of the
// desktop and of the web interface (mygo/ui/overview_motion.go, mygo/web/src/overview.ts): the page settles in part by part as it is
// shown, what is marked collapses out and what follows it goes after it, the view of what is in use gives way to the other one on a
// spring, the refresh button turns while it works and comes to rest with an overshoot, and the mark of what has nothing to do
// breathes while a finger touches it. All of it is made of the primitives of the kit (Entrance, CollapseRoom, Awake, BreathPath) and
// of the springs of its scheme; none of it asks for a frame once it has settled, and none of it makes a layer that the phone could
// not afford (the phone draws no transition, Theme.Transitions).

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// arrivalWindow is how long after the first part of a page was made a part may still be made and come in with it: what a page makes
// as it is shown, and what its data brings while it is awake for its entrance (kit.EntranceBurst), settles in one after another, in
// the order of the page, and what comes later (a section that a slow answer brings, a row that a change adds) is not part of the arrival
// of the page: it grows in where it is a row of a list (kit.CollapseRoom), and is otherwise in its place at once.
const arrivalWindow = kit.EntranceBurst

// arrivals numbers the parts of a page that come in together, in the order that they are made in, which is the order of the page: the
// first of them (kit.StaggerMax of them at the most) settles in first, kit.StaggerStep before the next. A page has one, which the
// parts that it is made of ask for their turn.
type arrivals struct {
	made  int
	first time.Time
}

// next is the index of the part that is made now among those that come in together, and whether it comes in with the page.
func (n *arrivals) next() (int, bool) {
	now := ui.Current().Now()
	if n.made == 0 {
		n.first = now
	}
	n.made++
	return n.made - 1, now.Sub(n.first) <= arrivalWindow
}

// rise has the element, the next part of its page, come in on its turn (kit.RiseIn): it rises into its place on the default spatial
// spring, kit.StaggerStep after the part before it, and is in its place at once where the theme or the system asks for less motion,
// where it is one of those that come after the eighth, and where it comes after the page was shown. None of the parts fades: each is as
// wide as the page, or as large as a picture, and a fade would draw it into a layer as large as it for as long as it fades, and leave the
// toolkit's scratch image of that size behind (docs/en/dev/memory.md#motion-and-memory); the pictures of the overview are awake as
// they come, and move as they please. The element may not have a pose of its own: what holds a control is given it, and not the control.
func (n *arrivals) rise(k kit.Ctx, el ui.Element) ui.Element {
	index, with := n.next()
	if !with {
		return el
	}
	return kit.RiseIn(k, el, index)
}

// block holds what build makes in a column that comes in on its turn, rising (rise), for what is large or has a pose of its own, such
// as a picture.
func (n *arrivals) block(k kit.Ctx, build func()) ui.Element { //nolint:unparam // It gives the column back, as rise gives the element.
	return n.rise(k, ui.Column().Children(build))
}

// listKey is the key of a row of a list that comes in on its turn: the ID of its item, and how many items before it have that ID,
// which tells apart items of one ID; an item without an ID is kept by its place. An item that starts or stops reacting to the finger
// has another row, as kit.ListItem reacts or not as it is made (what kit.ListGroup does).
type listKey struct {
	id     any
	index  int
	reacts bool
}

// listKeysOf are the keys of the rows of the items.
func listKeysOf(items []kit.ListItemSpec) []listKey {
	keys := make([]listKey, len(items))
	seen := map[any]int{}
	for i, item := range items {
		reacts := item.OnClick != nil
		if item.ID == nil || item.ID == "" {
			keys[i] = listKey{index: -1 - i, reacts: reacts}
			continue
		}
		keys[i] = listKey{id: item.ID, index: seen[item.ID], reacts: reacts}
		seen[item.ID]++
	}
	return keys
}

// sameListKeys tells whether two lists of keys are the same.
func sameListKeys(a, b []listKey) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// arrivingList is the segmented list of the items that a function gives, as kit.ListGroup with CollapseRows makes it, whose rows come
// in on their turn: those that the page is made with settle in one after another, the first kit.StaggerMax of them, and a row that
// comes later grows in, as the rows of a list do; a row that goes collapses out, and those after it follow. Each row is held by a
// column that has its pose and its room: what holds a control is given the pose, as a pressed row has a pose of its own.
func arrivingList(k kit.Ctx, in *arrivals, items func() []kit.ListItemSpec) ui.Element {
	keys := ui.NewMemoFunc(func() []listKey { return listKeysOf(items()) }, sameListKeys)
	// Where each key is in the list, so that a row finds its item at once.
	places := ui.NewMemoFunc(func() map[listKey]int {
		places := make(map[listKey]int, len(keys.Get()))
		for i, key := range keys.Get() {
			places[key] = i
		}
		return places
	}, nil)
	return ui.Column().Style(s.Gap(2)).Children(func() {
		ui.For(keys.Get, func(key listKey) listKey { return key }, func(key listKey) {
			// A row that goes may read the list once more, without its item: it keeps the item that it had.
			last := kit.ListItemSpec{}
			holder := ui.Column().Style(kit.CollapseRoom(k))
			holder.Children(func() {
				kit.ListItem(k, func() kit.ListItemSpec {
					list := items()
					if i, ok := places.Get()[key]; ok && i < len(list) {
						last = list[i]
						last.Position = kit.PositionOf(i, len(list))
					}
					return last
				})
			})
			in.rise(k, holder)
		})
	})
}

// viewRise is how far in dp below its place a view that is chosen sets off, as the views of the kit that arrive do (kit.SwitchView).
const viewRise = 24

// switchView shows what build makes for the view that view gives, which it follows, and brings the view that is chosen into its
// place on the default spatial spring, rising from viewRise dp below it, where the old one has gone at once: what is in use is the map
// or the list, and the page shows the one that was chosen as it would show the other. The phone draws no transition, whose layers and
// whose compositing of the whole window cost the memory and the time that the pages are kept within (docs/en/dev/memory.md): the
// views that arrive are moved by a pose, and so is this. The view that the page is made with is in place from the first frame: the
// page that holds it arrives as a whole. Where the theme or the system asks for less motion the views change at once.
func switchView[V comparable](k kit.Ctx, view func() V, build func(V)) {
	shown := false
	ui.DynamicOn(view, func(v V) {
		holder := ui.Column()
		came := shown
		shown = true
		if theme := ui.Untrack(k.Theme); came && !theme.Still(ui.Untrack(ui.Current().Preferences).ReduceMotion) {
			rise := ui.NewAnimated(viewRise, theme.Motion.DefaultSpatial.RiseAnim())
			holder.Style(ui.LivePose(func() s.Transform { return s.Transform{Y: rise.Get()} }))
			// It sets off in the frame after the one that shows it where it starts.
			ui.OnFrame(func(ui.Frame) bool {
				rise.Set(0)
				return false
			})
		}
		holder.Children(func() { build(v) })
	})
}

// The refresh button turns while its work runs, a turn each spinPeriod, and, as the work ends, it comes to rest upright on the fast
// spatial spring, which overshoots a little, taking the speed that it had: it turns on for at least spinLead degrees, which a spring
// that started at rest and near its end would not show. The desktop and the web interface turn it on the same numbers.
const (
	spinPeriod = time.Second
	spinLead   = 45
	// spinTurns is how many turns the work may take before the icon stops turning of itself: two minutes.
	spinTurns = 120
)

// iconTurn is the angle in degrees of an icon that turns while the work that working says runs: it turns on from where it was, a
// turn each spinPeriod, and comes to rest upright, on the fast spatial spring with the speed that it had, as the work ends. Where
// the theme or the system asks for less motion it does not turn. It asks for frames while it turns and while it settles, and not
// after.
func iconTurn(k kit.Ctx, working func() bool) *ui.Animated {
	turn := ui.NewAnimated(0, ui.Animation{})
	turning := false
	ui.Watch(working, func(on, _ bool) {
		theme := ui.Untrack(k.Theme)
		still := theme.Still(ui.Untrack(ui.Current().Preferences).ReduceMotion)
		switch {
		case on == turning:
		case still:
			turning = on
			turn.Jump(0)
		case on:
			turning = true
			// It turns on from where it was, a long way: the work ends long before.
			from := float32(math.Mod(float64(turn.Peek()), 360))
			turn.Jump(from)
			turn.Animate(from+360*spinTurns, ui.Animation{Duration: spinTurns * spinPeriod, Ease: ui.Linear})
		default:
			turning = false
			// The next whole turn that is at least spinLead degrees on, which the spring reaches with the speed of the turn.
			target := float32(math.Ceil(float64(turn.Peek()+spinLead)/360) * 360)
			turn.Animate(target, theme.Motion.FastSpatial.Anim())
		}
	})
	return turn
}

// The sizes in dp of the marks of what has nothing to do: the leading mark of the row that says that nothing needs attention, as
// large as the avatars of the rows, and the badge of a page that is empty, as large as that of the messages of the kit
// (kit.StatusMessage), with the icons that they have.
const (
	calmMarkSize  = 40
	calmMarkIcon  = 24
	calmBadgeSize = 112
	calmBadgeIcon = 48
)

// calmMark is the small picture of what has nothing to do: a shape with a mark on it, which breathes while a finger touches it and
// rests as the shape that was drawn (docs/en/dev/design-system.md#awake-on-touch). It is awake as it comes in (an entrance burst), while
// a finger is on it or moves over it, and for the tail after that, and asks for no frame at all once the tail is over; with less
// motion, and while the window is hidden or has lost the focus, it never moves. It says nothing in words: what it stands for is the
// name of what holds it.
func calmMark(k kit.Ctx, name string, size, iconSize float32, shape *shapes.Polygon, icon string, ground, ink kit.Color) ui.Element {
	c := ui.Current()
	wake := k.NewAwake(kit.AwakeSpec{Tail: kit.PhoneTail})
	// Its breath is ahead of the clock by what its name makes it, so that marks side by side are not in step.
	offset := kit.BreathPhase(kit.StableHash(name))
	var outline ui.Path
	box := ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center))
	// The finger touches the clock as it comes and as it moves over the mark, and paints it again where it rested.
	touch := func(kind kit.Touch) {
		rested := !wake.Awake(c.Now())
		wake.Poke(kind, c.Now())
		if rested {
			box.Repaint()
		}
	}
	box.OnHover(func(in bool) {
		if in {
			touch(kit.TouchPointer)
		}
	}).OnPointerMove(func(float32, float32) { touch(kit.TouchPointer) })
	// A window that is hidden or has lost the focus stops it at once, and it goes on from where it was when the window is back.
	active, hidden := c.WindowActive(), c.WindowHidden()
	ui.Effect(func() {
		wake.Pause(!active.Get() || hidden.Get(), c.Now())
		box.Repaint()
	})
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		pulse := wake.Tick(p, ui.Untrack(k.Theme).Still(p.ReduceMotion()))
		col := k.Now(ground)
		if col.A == 0 || r.W <= 0 || r.H <= 0 {
			return
		}
		p.FillPath(kit.BreathPath(&outline, shape.Cubics, r, 0, float64(pulse.Energy), pulse.Phase+offset), col)
	})
	// The theme, the scheme and the scale are what the drawing follows: it is painted again as they change.
	ui.Effect(func() {
		k.Theme()
		box.Repaint()
	})
	return box.Children(func() { kit.Icon(k, icon, iconSize, ink, 1) })
}

// calmStatus is the message of a page that has nothing to list, as kit.StatusMessage makes it, with the small picture that is awake on
// touch (calmMark) for its badge: a large shape with the icon of the page on it, its title under it, and the sentence that explains it.
func calmStatus(k kit.Ctx, name, icon string, shape *shapes.Polygon, title, body func() string) ui.Element { //nolint:unparam // It gives the column back, as kit.StatusMessage does.
	cs := k.Colors()
	return ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(32)).Children(func() {
		// As wide as the room, and no wider: a title may be longer than it, and breaks.
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(504), s.MinWidth(0), s.Align(s.Center), s.Gap(8)).Children(func() {
			calmMark(k, name, calmBadgeSize, calmBadgeIcon, shape, icon, cs.SecondaryContainer, cs.OnSecondaryContainer).Style(s.Margin(0, 0, 16, 0))
			kit.Label(k, title, kit.Emph(kit.TitleLarge), cs.OnSurface, kit.Centered(), kit.Breakable())
			ui.Show(func() bool { return body() != "" }, func() {
				kit.Label(k, body, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Centered(), kit.Breakable())
			})
		})
	})
}

// calmStatusView is statusView (pages.go) for the message of a page that has nothing to list: it fills the page, and scrolls where the
// text is large enough for the message to be taller than it.
func calmStatusView(k kit.Ctx, name, icon string, shape *shapes.Polygon, title, body func() string) {
	ui.DynamicOn(func() bool { return k.TextScale() <= largeText }, func(small bool) {
		if small {
			calmStatus(k, name, icon, shape, title, body)
			return
		}
		ui.ScrollView().Style(s.Grow(1), s.Shrink(1)).Children(func() {
			calmStatus(k, name, icon, shape, title, body)
		})
	})
}
