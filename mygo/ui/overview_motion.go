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

package ui

// The overview and the page of the notices are awake on touch (docs/en/dev/design-system.md#awake-on-touch): the page settles in
// part by part as it is shown, what is marked collapses out and what follows it goes after it, the view of what is in use gives way
// to the other one on a spring, the refresh button turns while it works and comes to rest with an overshoot, and the mark of what
// has nothing to do breathes while it is touched. All of it is made of the primitives of the kit (Entrance, CollapseRoom, Awake,
// BreathPath) and of the springs of its scheme, which the phone app and the web interface use on the same numbers; none of it asks
// for a frame once it has settled.

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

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
	now := mui.Current().Now()
	if n.made == 0 {
		n.first = now
	}
	n.made++
	return n.made - 1, now.Sub(n.first) <= arrivalWindow
}

// rise has the element, the next part of its page, come in on its turn (kit.RiseIn): it rises into its place on the default spatial
// spring, kit.StaggerStep after the part before it, and is in its place at once where the theme or the desktop asks for less motion,
// where it is one of those that come after the eighth, and where it comes after the page was shown. None of the parts fades: each is as
// wide as the page, or as large as a picture, and a fade would draw it into a layer as large as it for as long as it fades, and leave the
// toolkit's scratch image of that size behind (docs/en/dev/memory.md#motion-and-memory); the pictures of the overview are awake as
// they come, and move as they please. The element may not have a pose of its own: what holds a control is given it, and not the control.
func (n *arrivals) rise(k kit.Ctx, el mui.Element) mui.Element {
	index, with := n.next()
	if !with {
		return el
	}
	return kit.RiseIn(k, el, index)
}

// block holds what build makes in a column that comes in on its turn, rising (rise), for what is large or has a pose of its own, such
// as a picture.
func (n *arrivals) block(k kit.Ctx, build func()) mui.Element { //nolint:unparam // It gives the column back, as rise gives the element.
	return n.rise(k, mui.Column().Children(build))
}

// listKey is the key of a row of a list that comes in on its turn: the ID of its item, and how many items before it have that ID,
// which tells apart items of one ID; an item without an ID is kept by its place. An item that starts or stops reacting to the pointer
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
// comes later grows in, as the rows of a list do, and rises into its place; a row that goes collapses out, and those after it follow.
// Each row is held by a column that has its pose and its room: what holds a control is given the pose, as a pressed row has a pose of
// its own.
func arrivingList(k kit.Ctx, in *arrivals, items func() []kit.ListItemSpec) mui.Element {
	keys := mui.NewMemoFunc(func() []listKey { return listKeysOf(items()) }, sameListKeys)
	// Where each key is in the list, so that a row finds its item at once.
	places := mui.NewMemoFunc(func() map[listKey]int {
		places := make(map[listKey]int, len(keys.Get()))
		for i, key := range keys.Get() {
			places[key] = i
		}
		return places
	}, nil)
	return mui.Column().Style(s.Gap(2)).Children(func() {
		mui.For(keys.Get, func(key listKey) listKey { return key }, func(key listKey) {
			// A row that goes may read the list once more, without its item: it keeps the item that it had.
			last := kit.ListItemSpec{}
			holder := mui.Column().Style(kit.CollapseRoom(k))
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
// or the list, and the page shows the one that was chosen as it would show the other. The desktop draws no transition, whose layers
// and whose compositing of the whole window cost the memory and the time that the pages are kept within (docs/en/dev/memory.md): the
// views that arrive are moved by a pose, and so is this. The view that the page is made with is in place from the first frame: the
// page that holds it arrives as a whole. Where the theme or the desktop asks for less motion the views change at once.
func switchView[V comparable](k kit.Ctx, view func() V, build func(V)) {
	shown := false
	mui.DynamicOn(view, func(v V) {
		holder := mui.Column()
		came := shown
		shown = true
		if theme := mui.Untrack(k.Theme); came && !theme.Still(mui.Untrack(mui.Current().Preferences).ReduceMotion) {
			rise := mui.NewAnimated(viewRise, theme.Motion.DefaultSpatial.RiseAnim())
			holder.Style(mui.LivePose(func() s.Transform { return s.Transform{Y: rise.Get()} }))
			// It sets off in the frame after the one that shows it where it starts.
			mui.OnFrame(func(mui.Frame) bool {
				rise.Set(0)
				return false
			})
		}
		holder.Children(func() { build(v) })
	})
}

// The refresh button turns while its work runs, a turn each spinPeriod, and, as the work ends, it comes to rest upright on the fast
// spatial spring, which overshoots a little, taking the speed that it had: it turns on for at least spinLead degrees, which a
// spring that started at rest and near its end would not show. The web interface and the phone app turn it on the same numbers.
const (
	spinPeriod = time.Second
	spinLead   = 45
	// spinTurns is how many turns the work may take before the icon stops turning of itself: two minutes.
	spinTurns = 120
)

// iconTurn is the angle in degrees of an icon that turns while the work that working says runs: it turns on from where it was, a
// turn each spinPeriod, and comes to rest upright, on the fast spatial spring with the speed that it had, as the work ends. Where
// the theme or the desktop asks for less motion it does not turn. It asks for frames while it turns and while it settles, and not
// after.
func iconTurn(k kit.Ctx, working func() bool) *mui.Animated {
	turn := mui.NewAnimated(0, mui.Animation{})
	turning := false
	mui.Watch(working, func(on, _ bool) {
		theme := mui.Untrack(k.Theme)
		still := theme.Still(mui.Untrack(mui.Current().Preferences).ReduceMotion)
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
			turn.Animate(from+360*spinTurns, mui.Animation{Duration: spinTurns * spinPeriod, Ease: mui.Linear})
		default:
			turning = false
			// The next whole turn that is at least spinLead degrees on, which the spring reaches with the speed of the turn.
			target := float32(math.Ceil(float64(turn.Peek()+spinLead)/360) * 360)
			turn.Animate(target, theme.Motion.FastSpatial.Anim())
		}
	})
	return turn
}

// overviewRefresh is the icon button that loads again what the overview shows. It is inert and its icon turns while loading says that
// the work runs, and the icon comes to rest upright, with an overshoot, as it ends (iconTurn).
func (a *App) overviewRefresh(k kit.Ctx, id string, loading func() bool, refresh func()) mui.Element {
	turn := iconTurn(k, loading)
	return kit.IconButton(k, func() kit.IconButtonSpec {
		return kit.IconButtonSpec{
			ID: id, Icon: "refresh", Tooltip: a.T("actionRefresh"), Disabled: loading(), OnClick: refresh, Rotation: turn.Get(),
		}
	})
}

// The sizes in dp of the marks of what has nothing to do: that of a section, as high as the line of its title, and the badge of a page
// that is empty, as large as that of the messages of the kit (kit.StatusMessage), with the icons that they have.
const (
	calmMarkSize  = 32
	calmMarkIcon  = 16
	calmBadgeSize = 112
	calmBadgeIcon = 48
)

// calmMark is the small picture of what has nothing to do: a shape with a mark on it, which breathes while it is touched and rests as
// the shape that was drawn (docs/en/dev/design-system.md#awake-on-touch). It is awake as it comes in (an entrance burst), while the
// pointer is over it or moves over it, and for the tail after that, and asks for no frame at all once the tail is over; with less
// motion, and while the window is hidden or has lost the focus, it never moves. It says nothing in words: what it stands for is the
// name of what holds it.
func calmMark(k kit.Ctx, name string, size, iconSize float32, shape *shapes.Polygon, icon string, ground, ink kit.Color) mui.Element {
	c := mui.Current()
	wake := k.NewAwake(kit.AwakeSpec{Tail: kit.DesktopTail})
	// Its breath is ahead of the clock by what its name makes it, so that marks side by side are not in step.
	offset := kit.BreathPhase(kit.StableHash(name))
	var outline mui.Path
	box := mui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center))
	// The pointer touches the clock as it comes and as it moves over the mark, and paints it again where it rested.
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
	mui.Effect(func() {
		wake.Pause(!active.Get() || hidden.Get(), c.Now())
		box.Repaint()
	})
	box.Draw(func(p *mui.Painter, r mui.Rect) {
		pulse := wake.Tick(p, mui.Untrack(k.Theme).Still(p.ReduceMotion()))
		col := k.Now(ground)
		if col.A == 0 || r.W <= 0 || r.H <= 0 {
			return
		}
		p.FillPath(kit.BreathPath(&outline, shape.Cubics, r, 0, float64(pulse.Energy), pulse.Phase+offset), col)
	})
	// The theme, the scheme and the scale are what the drawing follows: it is painted again as they change.
	mui.Effect(func() {
		k.Theme()
		box.Repaint()
	})
	return box.Children(func() { kit.Icon(k, icon, iconSize, ink, 1) })
}

// calmStatus is the message of a page that has nothing to list, as kit.StatusMessage makes it, with the small picture that is awake on
// touch (calmMark) for its badge: a large shape with the icon of the page on it, and its title under it.
func (a *App) calmStatus(k kit.Ctx, name, icon string, shape *shapes.Polygon, title func() string) mui.Element {
	cs := k.Colors()
	return mui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(32)).Children(func() {
		// As wide as the room, and no wider: a title may be longer than it, and breaks.
		mui.Column().Style(s.Width(s.Fill), s.MaxWidth(504), s.MinWidth(0), s.Align(s.Center), s.Gap(8)).Children(func() {
			calmMark(k, name, calmBadgeSize, calmBadgeIcon, shape, icon, cs.SecondaryContainer, cs.OnSecondaryContainer).Style(s.Margin(0, 0, 16, 0))
			kit.Label(k, title, kit.Emph(kit.TitleLarge), cs.OnSurface, kit.Centered(), kit.Breakable())
		})
	})
}
