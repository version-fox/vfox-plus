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

package kit

import (
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Position is where an item sits in a segmented list: the outer corners of the
// list are rounded more than the corners between items.
type Position int

// The positions of items of a segmented list.
const (
	PosSingle Position = iota
	PosFirst
	PosMiddle
	PosLast
)

// PositionOf is the position of the item with the index in a list of count
// items.
func PositionOf(index, count int) Position {
	switch {
	case count <= 1:
		return PosSingle
	case index == 0:
		return PosFirst
	case index == count-1:
		return PosLast
	default:
		return PosMiddle
	}
}

// Tone is how loud an item of a list is: the colour roles that carry it. A list that has items that are wrong tells them
// from the others by it. A warning is no tone: the tertiary container of the scheme is green in most of them, and a row that
// is green says that all is well; a warning has its badge (Severity) and the weight of its title.
type Tone int

// The tones of the items of a list.
const (
	// ToneNeutral is an item of the list, as the others.
	ToneNeutral Tone = iota
	// ToneError is an item that asks to be put right: the error container.
	ToneError
)

// Ground is the colour of an item of the tone, which what stands on it, such as the ring of the badge of an avatar, takes.
func (t Tone) Ground() Color {
	if t == ToneError {
		return scheme.ErrorContainer
	}
	return scheme.Item
}

// ListItemSpec describes an item of a segmented list
// (docs/en/dev/design-system.md#shape): 20 dp outer and 4 dp inner corners, the inner
// ones growing to 12 dp while the item is hovered, pressed or selected.
//
// The builders (Leading, TitleWidget, SubtitleWidget, Trailing, Below) build their part once, as it is made; the item makes
// its parts anew, with the builders of the spec then, when the parts that it has change: a builder that appears or goes, a
// title or a subtitle that appears or goes, its style, Wrap. What a builder shows that changes, it binds.
type ListItemSpec struct {
	// ID identifies the item among those of its group (ListGroup), which keeps its row while the ID stays, and names it for
	// the automation of the end-to-end tests.
	ID any
	// Leading builds what is shown before the text. foreground gives the colour of the content of the item, which follows
	// its state (Selected, Tone): what Leading makes takes it as its colour, as a function (Ink), and follows it.
	Leading func(foreground func() Color)
	// Title is the first line, in the body large style; TitleWidget replaces it
	// when set, in the colour of the content as Leading is. Where a widget builds the title, Title is what it stands for: the whole text,
	// which names the item and which the census reads, and which the room of the text is measured by (textBasis), so that the widget takes
	// the room that the plain title would.
	Title       string
	TitleStyle  *TextStyle
	TitleWidget func(foreground func() Color)
	// TitleCount is the number that the Title says, where it says one that changes while the item is watched (`12 more queued`): the title
	// is drawn as one paragraph that has its number in it, which rolls as the count changes, with the separators of its groups of digits
	// where the language writes them (SplitNumber). It wraps as a plain title does, at its words, goes on as many lines as it needs, and is
	// the same picture as the plain title where it rests. The title stays the whole text, whatever the roll: it names the item, the census
	// reads it as the one text of the title, with the number that it rolls as its Node.Counted, and assistive technology reads it once, as
	// it reads a plain title; and the room that the text asks of its line is that of the whole text. A Title that says no number is a
	// plain title, whatever the count is, and so is one that writes the count in more than one number (`jdk21 (21)` for 21). Whether the item has a count is read as its text is made, and again as the title or the subtitle
	// come or go; the number follows TitleCount, and the title is not made again as it changes, which would end its roll. A TitleWidget
	// replaces the title and its count. It is nil for a title that says no number that changes.
	TitleCount func() int
	// Subtitle is the second line, in the body medium style; SubtitleWidget
	// replaces it when set, in the secondary colour of the content.
	Subtitle       string
	SubtitleLines  int
	SubtitleWidget func(foreground func() Color)
	// SubtitleCount is the number that the Subtitle says, where it says one that changes while the item is watched (`12 projects · nodejs 22.21.0`):
	// the subtitle is drawn as one paragraph that has its number in it, which rolls as the count changes, with what TitleCount has: the separators
	// of its groups of digits where the language writes them, the wrap at its words, the same picture as the plain subtitle where it rests, the
	// whole text as the one text of the census with the number that it rolls as its Node.Counted, the room that the text asks of its line, the
	// cut at SubtitleLines with an ellipsis, and a number that is in its place at once where nothing moves. The subtitle is not made again as the
	// number changes, which would end its roll, and whether the item has a count is read as its text is made, and again as the title or the
	// subtitle come or go.
	//
	// The subtitle says its count first, and the words after it may have numbers of their own: the number is found as a line that says its count
	// first has it (leadingNumber). Where one number of the text writes the count, it is that one; where several do (`22 projects · nodejs 22`)
	// it is the one that begins the text, and a text that has several and does not begin with one of them (`nodejs 22 · 22 projects`) cannot
	// say which is the count, and is the plain subtitle. A version is no count whatever its digits are: the `2` and the `22` of
	// `nodejs 22.21.0` are parts of a number that goes on. A Subtitle that says no number is the plain subtitle, whatever the count is. A
	// SubtitleWidget replaces the subtitle and its count. It is nil for a subtitle that says no number that changes.
	//
	// The number is one box, and the two ways that a subtitle with it is not the plain one are where a cut at SubtitleLines falls: a cut that
	// goes through the number shows it whole or not at all, where the plain subtitle shows the digits that the line has the room for before
	// its ellipsis, and the ellipsis of a subtitle that is cut at one line may come a letter after that of the plain subtitle. The subtitle of a
	// group of projects says its count first, in the first line, and is neither.
	SubtitleCount func() int
	// Trailing builds what is shown after the text: as the item is made, and again only as the title, the subtitle or their
	// widgets come or go, so that the focus on its controls stays as the item wraps or what is below it changes. Leave it
	// nil where there is nothing to show: what it builds has a box of its own, which takes its space beside the text.
	Trailing func()
	// Below builds what is under the leading content, the text and the trailing
	// content, across the width of the item, such as a command with the button that
	// copies it.
	Below func()
	// OnClick makes the item react to the pointer. Whether the item is one that reacts is read as it is made: an item made
	// with an OnClick that its spec takes away later shows no state and does nothing while it has none.
	OnClick func()
	// Unavailable keeps the item from being pressed for now, as one whose switch is being saved or cannot be flipped: it
	// stays the row that it is, with what is in it and the focus that it has, and out of the Tab order, which taking
	// OnClick away would not.
	Unavailable bool
	// Selected highlights the item.
	Selected bool
	// Tone makes the item as loud as what it is about is: the error container for what is wrong.
	Tone Tone
	// AutoFocus gives the item the keyboard focus as it first shows, where it reacts to the pointer.
	AutoFocus bool
	// Position is where the item sits in its list; a group sets it.
	Position Position
	// Padding is the padding of the content in dp, as CSS takes it (top, right,
	// bottom, left); 12 and 16 by default.
	Padding []float32
	// Wrap moves the trailing content below the text, for narrow items.
	Wrap bool
	// Name names the item for assistive technology; the title by default.
	Name string
	// Tip is what a tooltip says while the pointer rests on the item or the keyboard is on it: the detail that is there for those
	// who look for it, and does not take a line of every row.
	Tip string
	// Parts builds the motions of the whole row, once, as the row is made (the builders above are called then too): its pulse
	// (NewPulse), its rise (Rise), whatever of the primitives of motion moves an element. The row takes them as one pose
	// (Pose), which restyles and lays out nothing and draws no layer. A motion that follows a value is made here, in the scope
	// of the row, and not in the function that gives the spec, which runs again. Leave it nil for a row that does not move.
	Parts func() []Part
}

// ListItemValue is what ListItem takes: a ListItemSpec, which it reads once, or a function giving one, which it follows.
type ListItemValue interface {
	ListItemSpec | func() ListItemSpec
}

// sidePadding is the padding in dp at the left and at the right of an item, from a padding as CSS takes it: top, right,
// bottom and left, or the first two, or the first three, or the first alone.
func sidePadding(pad []float32) (left, right float32) {
	switch len(pad) {
	case 1:
		return pad[0], pad[0]
	case 4:
		return pad[3], pad[1]
	default:
		return pad[1], pad[1]
	}
}

// pad is the padding of the item, as CSS takes it: 12 and 16 by default.
func (it ListItemSpec) pad() []float32 {
	if len(it.Padding) == 0 {
		return []float32{12, 16}
	}
	return it.Padding
}

// padding is the padding of the item.
func (it ListItemSpec) padding() s.Edges { return s.Pad(it.pad()...) }

// itemShape is what parts an item has, which it makes anew as they change.
type itemShape struct {
	leading, title, titleWidget, titleCount, subtitle, subtitleWidget, subtitleCount, trailing bool
	titleStyle                                                                                 TextStyle
	subtitleLines                                                                              int
}

// leadingShape is what the leading of the item is made anew with: whether there is one, and what the item says, as it may
// say how the item stands.
func (it ListItemSpec) leadingShape() itemShape {
	shape := it.textShape()
	shape.leading, shape.titleCount, shape.subtitleCount = it.Leading != nil, false, false
	return shape
}

// textShape is what the text of the item is made anew with.
func (it ListItemSpec) textShape() itemShape {
	style := Type(BodyLarge)
	if it.TitleStyle != nil {
		style = *it.TitleStyle
	}
	return itemShape{
		title: it.Title != "", titleWidget: it.TitleWidget != nil, titleCount: it.TitleCount != nil, subtitle: it.Subtitle != "",
		subtitleWidget: it.SubtitleWidget != nil, subtitleCount: it.SubtitleCount != nil, titleStyle: style, subtitleLines: it.SubtitleLines,
	}
}

// trailingShape is what the controls at the end of the item are made anew with: whether there are any, and what the item
// says, not how it looks or is laid out.
func (it ListItemSpec) trailingShape() itemShape {
	shape := it.textShape()
	shape.trailing, shape.titleStyle, shape.subtitleLines, shape.titleCount, shape.subtitleCount = it.Trailing != nil, TextStyle{}, 0, false, false
	return shape
}

// colors are the colours of the item: its container, its text, its second line and its icons.
func (it ListItemSpec) colors() (background, foreground, secondary, iconColor Color) {
	cs := &scheme
	background, foreground = cs.Item, cs.OnSurface
	secondary, iconColor = cs.OnSurfaceVariant, cs.OnSurfaceVariant
	switch {
	case it.Selected:
		background, foreground = cs.SecondaryContainer, cs.OnSecondaryContainer
		secondary, iconColor = cs.OnSecondaryContainer, cs.OnSecondaryContainer
	case it.Tone == ToneError:
		background, foreground = cs.ErrorContainer, cs.OnErrorContainer
		secondary, iconColor = cs.OnErrorContainer, cs.OnErrorContainer
	}
	return background, foreground, secondary, iconColor
}

// ListItem is an item of a segmented list.
func ListItem[L ListItemValue](k Ctx, spec L) ui.Element { return listItem(k, spec, listOptions{}) }

// listItem is ListItem, which, where rows says so, grows in as it comes and collapses out as it goes (CollapseRows) and glides to
// the place that the layout gives it (ReorderRows).
func listItem[L ListItemValue](k Ctx, spec L, rows listOptions) ui.Element {
	it := follow[ListItemSpec](spec)
	first := peek(it)
	env := k.Env
	interactive := first.OnClick != nil
	name := func() string {
		if n := it().Name; n != "" {
			return n
		}
		return it().Title
	}
	// The widgets in the item are said to be in it by its title; the name that
	// assistive technology reads may say more, as the status of a task does.
	scope := func() string {
		if t := it().Title; t != "" {
			return t
		}
		return name()
	}
	var (
		el ui.Element
		in *interaction
		en *entry
	)
	if interactive {
		el, in, en = press(k, pressSpec{
			id: first.ID, role: RoleListItem, name: name,
			selected:    func() bool { return it().Selected },
			inert:       func() bool { return it().OnClick == nil },
			onClick:     func() func() { return peek(it).OnClick },
			unavailable: func() bool { return it().Unavailable },
			tooltip:     func() string { return it().Tip },
		})
		if changes[ListItemSpec](spec) {
			ui.Effect(func() { el.TabStop(!it().Unavailable) })
		} else if first.Unavailable {
			el.TabStop(false)
		}
		if first.AutoFocus {
			el.AutoFocus()
		}
		// A button takes what is inside it as its name, and shows assistive technology none of it: an item that holds
		// controls is an item of a list that can be pressed, which shows them.
		if first.Trailing != nil {
			el.Role(ui.RoleListItem)
		}
	} else {
		el = ui.Row()
		if hasKey(first.ID) {
			el.Key(first.ID)
		}
		en = k.register(el, Node{Role: RoleListItem}, liveNode{name: name, selected: func() bool { return it().Selected }})
		tooltipOf(k, el, func() string { return it().Tip })
	}
	if en != nil {
		en.node.PadLeft, en.node.PadRight = sidePadding(first.pad())
		en.live.position = func() Position { return it().Position }
		en.live.holds = scope
		en.opens = scopeOf{holds: scope}
	}
	// Screen readers say which items are chosen.
	el.AccessSelected(func() bool { return it().Selected })
	active := k.Animate(func() float32 {
		return Flag(interactive && (in.hovering() || in.pressing()) || it().Selected)
	}, FastSpatial)
	radii := func() Radii {
		const outer = CornerLargeInc
		inner := min(max(Lerp(CornerExtraSmall, CornerMedium, active.Get()), 0), outer)
		top, bottom := inner, inner
		switch it().Position {
		case PosFirst:
			top = outer
		case PosLast:
			bottom = outer
		case PosSingle:
			top, bottom = outer, outer
		}
		return Radii{top, top, bottom, bottom}
	}
	colour := func(pick func(background, foreground, secondary, icon Color) Color) func() Color {
		return func() Color { return pick(it().colors()) }
	}
	background := colour(func(b, _, _, _ Color) Color { return b })
	foreground := colour(func(_, f, _, _ Color) Color { return f })
	secondary := colour(func(_, _, sc, _ Color) Color { return sc })
	iconColor := colour(func(_, _, _, i Color) Color { return i })
	resolved := func(c func() Color) func() s.Color { return func() s.Color { return c().In(env.theme.Get()) } }
	el.Style(s.Padding(func() s.Edges { return it().padding() }), s.Gap(16), s.Background(resolved(background)),
		s.TextColor(resolved(foreground)), radiiAttr(radii))
	if rows.collapse || rows.reorder {
		el.Style(rowMotion(env, rows))
	}
	// The motions of the whole row (its pulse, its rise) are one pose of it, made once with the row.
	if first.Parts != nil {
		Pose(el, first.Parts()...)
	}
	if interactive {
		paintPress(k, el, en, in, radii, resolved(foreground))
	} else {
		paints(k, el, en, nil, nil)
	}
	// What a page builds as the text of an item is held to the width of the text, as the strings are: a word of it that is longer
	// than the room breaks there (Breakable), and does not make the box that holds it as wide as the word.
	built := func(build func(func() Color), col func() Color) {
		ui.Column().Style(s.MinWidth(0), s.MaxWidth(s.Percent(100))).Children(func() { build(col) })
	}
	// The leading, the text and the controls at the end are each made as their own parts change, and the layout, which wraps
	// and holds what is below, changes without making any of them again: the focus on a control of the item stays on it.
	text := func() ui.Element {
		// The text may be narrower than its longest word: its least width is not that of the word, or a name that is longer than
		// the room would stick out of the item. Under the control it is a box in a column, which is as wide as the word unless it is
		// held to the width of the column.
		column := ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.MaxWidth(s.Percent(100)), s.Align(s.Start))
		return column.Children(func() {
			ui.DynamicOn(func() itemShape { return it().textShape() }, func(shape itemShape) {
				spec := peek(it)
				switch {
				case shape.titleWidget:
					built(spec.TitleWidget, foreground)
				case shape.title:
					title := func() string { return it().Title }
					plain := func() { Label(k, title, shape.titleStyle, foreground, Breakable()) }
					if !shape.titleCount {
						plain()
						break
					}
					// A title that says its number rolls it, in a paragraph that follows the title and the count and is not made again as
					// the number changes; a title that says none is the plain title. The paragraph is held to the width of the text, as a
					// plain title is, so that its words wrap where the room ends. It is the one text of the title for the census and for
					// what assistive technology reads.
					count := func() int {
						if n := it().TitleCount; n != nil {
							return n()
						}
						return -1
					}
					ui.Show(func() bool { _, _, ok := SplitAtNumber(title(), count()); return ok }, func() {
						counted(k, title, count, shape.titleStyle, foreground, 0, lineText).Style(s.MinWidth(0), s.MaxWidth(s.Percent(100)))
					}, plain)
				}
				switch {
				case shape.subtitleWidget:
					built(spec.SubtitleWidget, secondary)
				case shape.subtitle:
					subtitle := func() string { return it().Subtitle }
					plain := func() { Label(k, subtitle, Type(BodyMedium), secondary, Lines(shape.subtitleLines), Breakable()) }
					if !shape.subtitleCount {
						plain()
						break
					}
					// A subtitle that says its number rolls it, as a title does, in a paragraph that is cut where the plain subtitle is cut: the
					// number is the one that the subtitle says first (leadingNumber), and a subtitle that says none, or that does not say which, is
					// the plain subtitle.
					count := func() int {
						if n := it().SubtitleCount; n != nil {
							return n()
						}
						return -1
					}
					ui.Show(func() bool { _, _, _, ok := splitNumberBy(subtitle(), count(), leadingNumber); return ok }, func() {
						counted(k, subtitle, count, Type(BodyMedium), secondary, shape.subtitleLines, lineSubtitle).Style(s.MinWidth(0), s.MaxWidth(s.Percent(100)))
					}, plain)
				}
			})
		})
	}
	// The control at the end sits beside the text while there is room for both, the text having its own room,
	// textBasis, to be read in; when there is not, it goes under the text, at its start. The room is what the text
	// and the control need, so it follows the language, the font and the text scale, where a width at which the item
	// is told to wrap would be the one of a text of 100 %. An item that wraps gives the text the whole of the first line.
	body := func() {
		ui.Row().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Wrap(true), s.Gap(16), s.GapY(8), s.Align(s.Center)).Children(func() {
			text().Style(s.Basis(func() s.Length {
				switch spec := it(); {
				case spec.Trailing == nil:
					return s.Auto
				case spec.Wrap:
					return s.Percent(100)
				default:
					return s.Px(textBasis(k, spec))
				}
			}))
			ui.DynamicOn(func() itemShape { return it().trailingShape() }, func(shape itemShape) {
				if shape.trailing {
					// Beside the text the controls stand side by side. An item that wraps holds them in a column that is as wide as
					// the item at the most, so that a long label of a button goes on more lines. It is the same box either way: the
					// controls are not made again, and keep the focus.
					ui.Column().Style(s.Shrink(1), s.MinWidth(0), s.MaxWidth(s.Percent(100)), s.Dynamic(func() s.Attr {
						if it().Wrap {
							return s.Direction(s.Vertical)
						}
						return s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(16), s.GapY(8), s.Align(s.Center))
					})).Children(peek(it).Trailing)
				}
			})
		})
	}
	return el.Children(func() {
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Gap(16), s.Align(s.Center)).Children(func() {
				ui.DynamicOn(func() itemShape { return it().leadingShape() }, func(shape itemShape) {
					if shape.leading {
						peek(it).Leading(iconColor)
					}
				})
				body()
			})
			ui.Show(func() bool { return it().Below != nil }, func() { peek(it).Below() })
		})
	})
}

// textRoom is the width in ems of the title of an item that a control beside it leaves to the text at the least.
const textRoom = 6

// textBasis is the width in dp that the text of the item asks for before a control may sit beside it: the width of its
// longest line when that is less than textRoom ems, and textRoom ems otherwise, and never less than its longest word (the
// control goes under the text before the word is broken). A text that is built by a widget asks for what the text that it stands
// for asks for (Title, Subtitle), as the plain text does, so that the widget takes the room of the text and the control beside it is
// where it would be beside the text; where the item says no text for the widget it asks for textRoom ems, and the page that builds
// it says when the control goes under it (ListItemSpec.Wrap). A binding that calls it follows the text scale.
func textBasis(k Ctx, it ListItemSpec) float32 {
	style := Type(BodyLarge)
	if it.TitleStyle != nil {
		style = *it.TitleStyle
	}
	scale := k.TextScale()
	room := textRoom * style.Size * scale
	if it.TitleWidget != nil && it.Title == "" || it.SubtitleWidget != nil && it.Subtitle == "" {
		return room
	}
	natural, word := float32(0), float32(0)
	for _, line := range []struct {
		text  string
		style TextStyle
	}{{it.Title, style}, {it.Subtitle, Type(BodyMedium)}} {
		if line.text == "" {
			continue
		}
		width, _ := k.Measure(line.text, line.style, scale, 0)
		natural = max(natural, width)
		if width > room {
			// Only a line that is longer than the room may hold a word that is.
			longest, _ := k.Measure(longestWord(line.text), line.style, scale, 0)
			word = max(word, longest)
		}
	}
	return max(min(room, natural), word)
}

// longestWord is the word of the text that has the most characters, a word being what spaces and line breaks leave.
func longestWord(text string) string {
	longest := ""
	for _, word := range strings.Fields(text) {
		if utf8.RuneCountInString(word) > utf8.RuneCountInString(longest) {
			longest = word
		}
	}
	return longest
}

// ListItems is what ListGroup takes: the specs of its items, which it reads once, or a function giving them, which it
// follows.
type ListItems interface {
	[]ListItemSpec | func() []ListItemSpec
}

// rowKey is the key of a row of a group: the ID of its item, and how many items before it have that ID, which tells apart
// items of one ID; an item without an ID is keyed by its place. An item that starts or stops reacting to the pointer
// (OnClick) has another row, as a ListItem reacts or not as it is made.
type rowKey struct {
	id     any
	index  int
	reacts bool
}

// keysOf are the keys of the rows of the items.
func keysOf(items []ListItemSpec) []rowKey {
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

// ListOption changes how ListGroup draws its rows.
type ListOption func(*listOptions)

type listOptions struct{ collapse, reorder bool }

// CollapseRows has the rows of a group that come after it was shown grow in, and those that go collapse out, on the default
// spatial spring, the rows after them following: a row that is taken out of a list does not vanish, and the list does not jump. It
// clips the row to the room that it takes, which is no layer (the theme draws no transitions, Theme.Transitions, whose layers
// cost memory: docs/en/dev/memory.md#motion-and-memory; a test holds this to none), and where the theme moves nothing
// (Theme.ReducedMotion), or the desktop asks for less motion, the rows come and go at once. The rows that the group is made with
// do not move: the page that has it arrives as a whole.
func CollapseRows() ListOption { return func(o *listOptions) { o.collapse = true } }

// ReorderRows has the rows of a group that the layout moves, as another row comes or goes or the items are put in another order,
// glide to their new places on the default spatial spring and not jump there (Reorder). It names only the position, so it moves
// no row that stays, makes no layer, and goes with CollapseRows: the rows that come and go collapse and grow, and those after
// them glide.
func ReorderRows() ListOption { return func(o *listOptions) { o.reorder = true } }

// rowCollapse is the style of a row that grows in as it comes and collapses out as it goes: the room that it takes follows the
// spring, and nothing else of it is animated (a Pose transition names the one thing that moves, which nothing but the coming
// and the going changes).
func rowCollapse(env *Env) s.Attr { return rowMotion(env, listOptions{collapse: true}) }

// rowMotion is the style of a row that moves as the group asks: the room that it takes (collapse) and its place (reorder),
// on the default spatial spring, each only where it is asked for.
func rowMotion(env *Env, rows listOptions) s.Attr {
	return s.Dynamic(func() s.Attr {
		moves := transition(env.theme.Get(), DefaultSpatial, ui.Transition{Pose: rows.collapse, Position: rows.reorder})
		if !rows.collapse {
			return moves
		}
		return s.Of(s.Enter(s.Collapse(true)), s.Exit(s.Collapse(true)), moves)
	})
}

// ListGroup lays out items as a segmented list: the first and the last have
// rounded outer corners, and the items are 2 dp apart. Given a function, it follows the items: an item keeps its row while
// its ID does (ListItemSpec.ID), which follows its spec, rows are made for new IDs, and the rows of IDs that went go. An item
// without an ID is kept by its place.
func ListGroup[L ListItems](k Ctx, items L, options ...ListOption) ui.Element {
	var o listOptions
	for _, option := range options {
		option(&o)
	}
	get := follow[[]ListItemSpec](items)
	keys := ui.NewMemoFunc(func() []rowKey { return keysOf(get()) }, func(a, b []rowKey) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i] != b[i] {
				return false
			}
		}
		return true
	})
	// Where each key is in the list, so that a row finds its item at once.
	places := ui.NewMemoFunc(func() map[rowKey]int {
		places := make(map[rowKey]int, len(keys.Get()))
		for i, key := range keys.Get() {
			places[key] = i
		}
		return places
	}, nil)
	return ui.Column().Style(s.Gap(2)).Children(func() {
		ui.For(keys.Get, func(key rowKey) rowKey { return key }, func(key rowKey) {
			// A row that goes may read the list once more, without its item: it keeps the item that it had.
			last := ListItemSpec{}
			listItem(k, func() ListItemSpec {
				list := get()
				if i, ok := places.Get()[key]; ok && i < len(list) {
					last = list[i]
					last.Position = PositionOf(i, len(list))
				}
				return last
			}, o)
		})
	})
}
