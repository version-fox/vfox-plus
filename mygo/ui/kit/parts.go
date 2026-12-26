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
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// Pane is a rounded surface that a page sits on: 28 dp corners, the content
// clipped to them, in the colour of the panes of the theme (Layers), the surface
// container low by default.
func Pane(k Ctx, content func()) ui.Element {
	return PaneColor(k, scheme.Pane, content)
}

// PaneColor is a pane of a colour other than the surface container low.
func PaneColor(k Ctx, col Color, content func()) ui.Element {
	return ui.Column().Style(s.Radius(CornerExtraLarge), k.Background(col), s.Overflow(s.Clip)).Children(content)
}

// CardSpec describes a card.
type CardSpec struct {
	// ID names the card for the automation of the end-to-end tests (Element.Key), as it is made.
	ID string
	// Color is the colour of the card.
	Color Color
	// Radius is the corner radius in dp.
	Radius float32
	// OnClick makes the card react to the pointer. Whether the card is one that reacts is read as it is made.
	OnClick func()
	// Content is the foreground colour, for the state layer and the text.
	Content Color
	// Name names the card for assistive technology.
	Name string
	// Children builds what the card holds, once, as the card is made.
	Children func()
}

// CardValue is what Card takes: a CardSpec, which it reads once, or a function giving one, which it follows.
type CardValue interface {
	CardSpec | func() CardSpec
}

// Card is a surface with rounded corners that may be clicked.
func Card[C CardValue](k Ctx, spec C) ui.Element {
	cd := follow[CardSpec](spec)
	first := peek(cd)
	env := k.Env
	background := func() s.Color { return cd().Color.In(env.theme.Get()) }
	content := func() s.Color { return cd().Content.In(env.theme.Get()) }
	radius := func() float32 { return cd().Radius }
	if first.OnClick == nil {
		el := ui.Column().Style(s.Radius(radius), s.Background(background), s.Overflow(s.Clip), s.TextColor(content))
		if hasKey(first.ID) {
			el.Key(first.ID)
		}
		el.Label(func() string { return cd().Name })
		return el.Children(first.Children)
	}
	el, in, en := press(k, pressSpec{
		id: first.ID, role: RoleButton,
		name:    func() string { return cd().Name },
		inert:   func() bool { return cd().OnClick == nil },
		onClick: func() func() { return peek(cd).OnClick },
	})
	el.Style(s.Radius(radius), s.Background(background), s.Overflow(s.Clip), s.TextColor(content), s.Align(s.Stretch), s.Justify(s.Start))
	// A button takes what is inside it as its name, and shows assistive technology none of it: a card that can be pressed
	// is a group that can be pressed, which shows what it holds, such as the buttons of the dock of the tasks.
	el.Role(ui.RoleGroup)
	paintPress(k, el, en, in, func() Radii { return Uniform(radius()) }, content)
	// A card holds a column of content: the button of mygo is a row.
	return el.Children(func() {
		ui.Column().Style(s.Grow(1), s.Shrink(1)).Children(first.Children)
	})
}

// PageHeader is the header of a page: a title, a line under it, and actions at
// the end. The title and the line are strings, or functions, signals or memos of them, which it follows; an empty line
// shows nothing.
func PageHeader[T, U Text](k Ctx, title T, subtitle U, leading func(), actions ...func()) ui.Element {
	cs := k.Colors()
	style := Emph(HeadlineMedium)
	heading, line := textOf(title), textOf(subtitle)
	// The title is what the actions give way to: it keeps the width that it needs, and the actions go under it when
	// there is no room for both on a line. A title that is wider than the page goes on more lines.
	room := func() float32 {
		w, _ := k.Measure(heading(), style, k.TextScale(), 0)
		return w
	}
	return ui.Row().Style(s.Padding(24, 16, 16, 24), s.Gap(8), s.GapY(8), s.Wrap(true)).Children(func() {
		if leading != nil {
			leading()
		}
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.Basis(room), s.MinWidth(0), s.Gap(4)).Children(func() {
			Label(k, heading, style, cs.OnSurface, Breakable()).Role(ui.RoleHeading).Level(1)
			ui.Show(func() bool { return line() != "" }, func() {
				Label(k, line, Type(BodyMedium), cs.OnSurfaceVariant, Lines(2))
			})
		})
		more := k.Env.PageActions
		ui.Show(func() bool { return len(actions) > 0 || more != nil && k.Env.Compact.Get() }, func() {
			ui.Row().Style(s.Gap(8), s.Wrap(true), s.Justify(s.End), s.Margin(0, 0, 0, 8)).Children(func() {
				for _, action := range actions {
					action()
				}
				if more != nil {
					more(k)
				}
			})
		})
	})
}

// GroupHeader is the title of a group of a page. A title is copy and not data: it goes on as many lines as it needs, and is not
// cut by an ellipsis. Its options say how the title is made (TitleCount) and where it stands (InRow).
func GroupHeader[T Text](k Ctx, title T, trailing func(), options ...GroupOption) ui.Element {
	var o groupOptions
	for _, option := range options {
		option(&o)
	}
	cs := k.Colors()
	style := Type(TitleSmall)
	row := ui.Row().Style(s.Padding(24, 4, 8, 16))
	if o.inRow {
		// The room of the title is that of its words, which the row that holds it shares with what is beside it, and the page has the padding: the title
		// does not grow to push what follows it to the end, and gives way to it, down to a word that it breaks, rather than be the width that it needs.
		row.Style(s.Padding(0), s.Grow(0), s.Shrink(1), s.MinWidth(0))
	}
	return row.Children(func() {
		plain := func() {
			Label(k, title, style, cs.Primary, Breakable(), Heading()).Style(s.Grow(1), s.Shrink(1)).Role(ui.RoleHeading).Level(2)
		}
		if o.count == nil {
			plain()
		} else {
			// A title that says its number rolls it, in a paragraph that follows the title and the count and is not made again as the
			// number changes; a title that says none is the plain title. It is the heading that the plain title is: of the same role and
			// level, named by the whole title, and one text for the census, the title of a group, whose text is the whole title.
			say := textOf(title)
			ui.Show(func() bool { _, _, ok := SplitAtNumber(say(), o.count()); return ok }, func() {
				counted(k, say, o.count, style, func() Color { return cs.Primary }, 0, lineHeading).
					Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.MaxWidth(s.Percent(100))).Role(ui.RoleHeading).Level(2)
			}, plain)
		}
		if trailing != nil {
			trailing()
		}
	})
}

// GroupOption changes how GroupHeader makes the title of a group.
type GroupOption func(*groupOptions)

type groupOptions struct {
	count func() int
	inRow bool
}

// TitleCount says that the title of a group says a number that changes while it is watched (`New · 12`, `Versions (1,234)`), which rolls as it
// changes, as the number in the label of a button does (ButtonSpec.Count): the title is the whole line as it is said for the count that is
// now, and the number is cut out of it (SplitNumber), with the separators of its groups of digits where the language writes them. The title
// stays the heading that a group has, named by the whole title and read by the census as the one text that it is (the number that it rolls is
// its Node.Counted), wraps as a plain title does and is the same picture where it rests, and a title that says no number, as `New` does for
// none, or that writes the count in more than one number (`jdk21 (21)` for 21), is the plain title. Whether the title has a count is read as the header is made; the number follows count, and the title is not made
// again as it changes, which would end its roll.
func TitleCount(count func() int) GroupOption { return func(o *groupOptions) { o.count = count } }

// InRow says that the title stands in a row that the page makes, with controls beside it (a button that folds the group, a note that says how a notice gets into it), and not
// as the title of a page does, in a row of its own that is as wide as the page: it has no padding, which the row of the page has, it is as wide as its words need and no wider,
// so that what is beside it stays beside it and does not go to the end of the row, and it gives way to what is beside it where the room is short, going on more lines. It is
// the title that the options make otherwise (TitleCount) in every other way: the heading of the same role and level, named by the whole title, with the number that it
// rolls, wrapping at its words.
func InRow() GroupOption { return func(o *groupOptions) { o.inRow = true } }

// SectionHeader is the title of a section of a page, larger than the title of a group (GroupHeader): in the emphasized
// title style of Material 3 Expressive and the colour of the text, so that a page of several sections, such as the overview,
// reads as made of them and the eye finds the one that it looks for. It is copy, as the title of a group is: it goes on as
// many lines as it needs, and is not cut by an ellipsis.
//
// A header whose controls are many can have them go under its title where there is no room for both on a line, as the header of a
// page does (WrapTrailing), rather than the title being what gives way, down to a word broken in two.
func SectionHeader[T Text](k Ctx, title T, trailing func(), options ...HeaderOption) ui.Element {
	var o headerOptions
	for _, option := range options {
		option(&o)
	}
	cs := k.Colors()
	style := Emph(TitleLarge)
	row := ui.Row().Style(s.Padding(28, 4, 12, 16), s.Gap(8), s.Align(s.Center))
	if o.wrap {
		row.Style(s.Wrap(true), s.GapY(4))
	}
	return row.Children(func() {
		heading := Label(k, title, style, cs.OnSurface, Breakable(), Heading()).Style(s.Grow(1), s.Shrink(1)).Role(ui.RoleHeading).Level(2)
		if o.beside != nil {
			// What stands beside the title leaves the room to the space after it, so that the controls stay at the end.
			heading.Style(s.Grow(0))
		}
		if o.wrap {
			// The title is what the controls give way to: it keeps the width that it needs, and they go under it when there is no
			// room for both on a line.
			said := textOf(title)
			heading.Style(s.MinWidth(0), s.Basis(func() float32 {
				w, _ := k.Measure(said(), style, k.TextScale(), 0)
				return w
			}))
		}
		if o.beside != nil {
			o.beside()
			ui.Box().Style(s.Grow(1))
		}
		if trailing != nil {
			trailing()
		}
	})
}

// HeaderOption changes how SectionHeader is laid out.
type HeaderOption func(*headerOptions)

type headerOptions struct {
	wrap   bool
	beside func()
}

// Beside puts a small mark right after the title of a section, such as the check of a section that has nothing to do: the layout
// says it, and no sentence has to. The controls stay at the end of the header.
func Beside(mark func()) HeaderOption { return func(o *headerOptions) { o.beside = mark } }

// WrapTrailing has the controls at the end of the header go under its title, at the start of the next line, where the line has no room
// for the title at the width that it needs and for them: the title is then never made narrower than its words.
func WrapTrailing() HeaderOption { return func(o *headerOptions) { o.wrap = true } }

// ContentWidth limits the width of a page and centres it at the top.
func ContentWidth(_ Ctx, maxWidth float32, content func()) ui.Element {
	return ui.Column().Style(s.MaxWidth(maxWidth), s.Width(s.Fill), s.AlignSelf(s.Center)).Children(content)
}

// StatusSpec describes the centred message of an empty, failed or unavailable
// view: an icon on a large shape, a title, an explanation and actions.
type StatusSpec struct {
	// Icon is the icon.
	Icon string
	// Shape is the polygon the icon sits on; the cookie with nine sides by
	// default. It is read as the message is made.
	Shape *shapes.Polygon
	// IsError uses the colours of errors.
	IsError bool
	// Title says what the message is about.
	Title string
	// Body explains it.
	Body string
	// Extra, when set, builds what follows the body, such as a command to copy,
	// across the width of the message, once, as the message is made.
	Extra func()
	// Actions build the buttons that resolve it, once, as the message is made, each making one element into the row of them, which
	// wraps and is centred. They come in one after another, each on a turn of its own (StatusMessage), and each is held in a box of
	// its own that is as large as it is. The box is laid out in the row as the action would be, whatever the action asks for itself
	// (a margin, a size, to shrink or not, to be aligned apart), but for one thing: what it asks of the room that is left on its line
	// (to grow, or a width that fills the row) is asked of its box, which takes the room that the action needs and no more. An action
	// that makes nothing leaves an empty box, which takes a gap in the row.
	Actions []func()
	// NoActions leaves the row of the actions out while it is true. It is followed, unlike Actions, so that a message that is made before there
	// is anything for them to do, such as before a name to install was typed, gives them all the same and says so. Actions that come after the
	// message was made come at once, and do not wait for the parts that are in their places already.
	NoActions bool
}

// StatusValue is what StatusMessage takes: a StatusSpec, which it reads once, or a function giving one, which it follows.
type StatusValue interface {
	StatusSpec | func() StatusSpec
}

// StatusMessage is the message of an empty, failed or unavailable view, in the
// middle of the space.
//
// Its parts come in one after the other as it is made, as those of the state of the web interface do (`stateBlock` of
// mygo/web/src/ui.ts): the badge, the title, the body, what follows it and the actions each rise into their place (Rise), a turn
// after the part before it, and a part that is not there takes no turn, so that a message without a body leaves no gap. Each of the
// actions is a part of its own, which the web interface has as one, so that the ways out of a message come in one after another as
// the items of a group do: a message with a body and three actions has its parts on the turns 0 (the badge), 1 (the title), 2 (the
// body), and 3, 4 and 5 (the actions); one with no body and four actions has the badge on 0, the title on 1 and the actions on 2, 3, 4
// and 5. The turns count from 0 and the first StaggerMax of them take part: a part on a later turn is in its place from the start.
// It is the entrance of each part, so that a message that is shown while its page is shown rises, and one that is shown with its page
// rises with it. A rise is a pose, which makes no layer and asks for frames only while it moves; where the theme or the desktop asks
// for less motion every part is in its place in the first frame. The text, and what assistive technology reads of it, are what they
// would be without it.
func StatusMessage[M StatusValue](k Ctx, spec M) ui.Element {
	m := follow[StatusSpec](spec)
	first := peek(m)
	cs := k.Colors()
	shape := first.Shape
	if shape == nil {
		shape = shapes.ShapeCookie9
	}
	colors := func() (background, foreground Color) {
		if m().IsError {
			return cs.ErrorContainer, cs.OnErrorContainer
		}
		return cs.SecondaryContainer, cs.OnSecondaryContainer
	}
	// The turns are counted over the parts that there are as the message is made: the badge, the title, the body where it says
	// anything, what follows it where it is given, and then one for each of the actions. A body that comes after the message was
	// made, or again after it went, comes by itself and does not wait for the parts that are in their places already (bodyTurn is
	// taken back once it is made).
	turns := 0
	next := func() int {
		turns++
		return turns - 1
	}
	badgeTurn, titleTurn := next(), next()
	bodyTurn, extraTurn := 0, 0
	if first.Body != "" {
		bodyTurn = next()
	}
	if first.Extra != nil {
		extraTurn = next()
	}
	// The first action takes the turn that is next, and each of the others the turn after the action before it. Actions that are left out as
	// the message is made come without a turn, as a body that comes later does.
	actionsTurn := turns
	if first.NoActions {
		actionsTurn = 0
	}
	return ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(32)).Children(func() {
		// As wide as the room, and no wider: a name or a path in the message may be longer than it, and breaks.
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(504), s.MinWidth(0), s.Align(s.Center), s.Gap(8)).Children(func() {
			badge := ui.Box().Style(s.Width(112), s.Height(112), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Margin(0, 0, 16, 0))
			// The badge is drawn in each frame in which it rises, in the box that it has: its path is made once (shapeFill).
			var fill shapeFill
			badge.Draw(func(p *ui.Painter, r ui.Rect) {
				b, _ := peek2(colors)
				fill.draw(p, shape.Cubics, r, k.Now(b))
			})
			if changes[StatusSpec](spec) {
				ui.Effect(func() {
					colors()
					badge.Repaint()
				})
			}
			badge.Children(func() {
				Icon(k, func() string { return m().Icon }, 48, func() Color {
					_, f := colors()
					return f
				}, 1)
			})
			RiseIn(k, badge, badgeTurn)
			RiseIn(k, Label(k, func() string { return m().Title }, Emph(TitleLarge), cs.OnSurface, Centered(), Breakable()), titleTurn)
			ui.Show(func() bool { return m().Body != "" }, func() {
				RiseIn(k, Label(k, func() string { return m().Body }, Type(BodyMedium), cs.OnSurfaceVariant, Centered(), Breakable()), bodyTurn)
				bodyTurn = 0
			})
			if first.Extra != nil {
				RiseIn(k, ui.Column().Style(s.AlignSelf(s.Stretch), s.MinWidth(0), s.Gap(8), s.Margin(8, 0, 0, 0)).Children(first.Extra), extraTurn)
			}
			if len(first.Actions) > 0 {
				ui.Show(func() bool { return !m().NoActions }, func() {
					turn := actionsTurn
					actionsTurn = 0
					ui.Row().Style(s.Gap(8), s.Wrap(true), s.Justify(s.Center), s.Margin(16, 0, 0, 0)).Children(func() {
						for i, action := range first.Actions {
							// Each action comes in on a turn of its own, one after the other, and past the eighth turn it is in its place
							// from the start. It is held in a box of its own, and it is the box that rises: the box is as large as the
							// action is and is laid out in the row as the action would be, and a button keeps the live pose that its press
							// gives it, which an element has one of.
							RiseIn(k, ui.Row().Children(action), turn+i)
						}
					})
				})
			}
		})
	})
}

// LoadingMessage is a loading indicator in the middle of the space, with a line
// of text under it.
func LoadingMessage[T, U Text](k Ctx, label T, accessibleLabel U) ui.Element {
	cs := k.Colors()
	line, name := textOf(label), textOf(accessibleLabel)
	return ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(32)).Children(func() {
		ui.Column().Style(s.Align(s.Center), s.Gap(16)).Children(func() {
			LoadingIndicator(k, func() LoadingSpec {
				return LoadingSpec{ID: "loading-message", Size: 64, Contained: true, Label: name()}
			})
			ui.Show(func() bool { return line() != "" }, func() {
				Label(k, line, Type(BodyMedium), cs.OnSurfaceVariant, Centered())
			})
		})
	})
}

// Panel is a filled surface whose top and bottom corners are rounded
// differently, such as the output of a task, which hangs under its list item.
func Panel(k Ctx, col Color, top, bottom float32, content func()) ui.Element {
	return ui.Column().Style(k.Background(col), s.Radius(top, top, bottom, bottom)).Children(content)
}

// LoadingRows is what a list shows while it loads: the wavy progress that has no end, over the rows that will be there, as
// blocks of the shape of a row, so that the page does not jump when they arrive. It says nothing in words: the progress is
// named for assistive technology.
func LoadingRows[T Text](k Ctx, accessibleLabel T) ui.Element {
	cs := k.Colors()
	name := textOf(accessibleLabel)
	const rows = 3
	return ui.Column().Style(s.Width(s.Fill), s.Padding(16, 24), s.Gap(16)).Children(func() {
		WavyProgress(k, func() WavySpec { return WavySpec{ID: "loading-rows", Indeterminate: true, Label: name()} }).
			Style(s.Width(s.Fill))
		ui.Column().Style(s.Gap(2)).Children(func() {
			for i := range rows {
				radii := Radii{CornerExtraSmall, CornerExtraSmall, CornerExtraSmall, CornerExtraSmall}
				switch i {
				case 0:
					radii = Radii{CornerLargeInc, CornerLargeInc, CornerExtraSmall, CornerExtraSmall}
				case rows - 1:
					radii = Radii{CornerExtraSmall, CornerExtraSmall, CornerLargeInc, CornerLargeInc}
				}
				ui.Row().Style(k.Background(cs.SurfaceContainer), radii.Attr(), s.Padding(12, 16), s.Gap(16), s.Align(s.Center)).Children(func() {
					ui.Box().Style(s.Width(40), s.Height(40), s.NoShrink(true), s.Radius(20), k.Background(cs.SurfaceContainerHighest))
					ui.Column().Style(s.Grow(1), s.Gap(8)).Children(func() {
						ui.Box().Style(s.Width(s.Percent(40)), s.Height(12), s.Radius(6), k.Background(cs.SurfaceContainerHighest))
						ui.Box().Style(s.Width(s.Percent(65)), s.Height(10), s.Radius(5), k.Background(cs.SurfaceContainerHighest))
					})
				})
			}
		})
	})
}
