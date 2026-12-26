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
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A dialog keeps dialogEdge dp from the edges of the window, and has dialogPadding dp of padding.
const (
	dialogEdge    = 24
	dialogPadding = 24
)

// DialogContentWidth is the width in dp that the content of a dialog has, the dialog being at most maxWidth wide (560 when that
// is 0): a window leaves it less when it is narrow. What a dialog holds that has to know its room, a group of segments, is told it.
// It reads the size of the window, which a binding that calls it follows.
func DialogContentWidth(_ Ctx, maxWidth float32) float32 {
	if maxWidth == 0 {
		maxWidth = 560
	}
	width, _ := dialogRoom()
	return min(maxWidth, width-2*dialogEdge) - 2*dialogPadding
}

// dialogRoom is the width and the height in dp of the part of the window that nothing of the system covers, such as the bars, the
// cutout and the keyboard of a phone, which a dialog keeps clear of. A binding that calls it follows them.
func dialogRoom() (width, height float32) {
	c := ui.Current()
	size, safe := c.Size().Get(), c.SafeArea().Get()
	return size.Width - safe.Left - safe.Right, size.Height - safe.Top - safe.Bottom
}

// DialogSpec describes a Material 3 dialog: a modal surface with an icon, a title,
// content and actions. It grows on a spring, from the control that opened it, and fades in.
type DialogSpec struct {
	// Icon is shown above the title, if any.
	Icon string
	// IconError draws the icon in the colour of errors instead of the secondary
	// colour, for destructive actions.
	IconError bool
	// Title is the headline.
	Title string
	// TitleFunc, where it is set, gives the headline in place of Title, and the dialog follows it: a title in the language of
	// the window, which says itself again as the language changes while the dialog is open.
	TitleFunc func() string
	// Content builds the body of the dialog, once, as the dialog opens.
	Content func()
	// Actions build the buttons at the bottom, from the left, once, as the dialog opens.
	Actions []func()
	// MaxWidth is the widest the dialog gets, in dp; 560 by default.
	MaxWidth float32
	// Tall makes the dialog as high as the window allows, with the content taking
	// the space between the title and the actions: for content that scrolls.
	Tall bool
	// Headless leaves out the icon, the headline and the padding of the dialog, whose title only names it: for content that
	// says by itself what it is, such as the command palette, and scrolls what it holds by itself.
	Headless bool
	// OnClose runs once the dialog begins to close, however it is closed: by one
	// of its buttons, Escape, the key back or a press beside it. What the dialog
	// waits for then comes too late.
	OnClose func()
	// Live, when it is set, gives what of the head and the foot of the dialog changes with
	// its state, which the dialog follows, in place of Icon and IconError: as the dialog of
	// a pairing that shows a failure, or that waits for its answer with no buttons.
	Live func() DialogLive
}

// DialogLive is what of a dialog follows its state (DialogSpec.Live): the icon above the
// title, whether it is in the colour of errors, and whether the actions are hidden.
type DialogLive struct {
	Icon      string
	IconError bool
	NoActions bool
}

// titleOf is the headline of the dialog, as a function that a binding follows.
func (d DialogSpec) titleOf() func() string {
	if d.TitleFunc != nil {
		return d.TitleFunc
	}
	title := d.Title
	return func() string { return title }
}

// dialogEntry is a dialog that is open, or that goes.
type dialogEntry struct {
	id    string
	build func(k Ctx, close func()) DialogSpec
	// open is true until the dialog begins to close, and closed says that what follows its close has begun.
	open    *ui.Signal[bool]
	closed  bool
	onClose func()
	// pop is how the panel comes and goes, which the row of the dialog makes: it outlives the panel, which shrinks as it
	// goes.
	pop *pop
	// opener is the control whose click opened the dialog, which the panel grows from and goes back into (pop); hasOpener says
	// that there is one: a dialog that a timer or a task opens has none.
	opener    ui.Element
	hasOpener bool
}

// ShowDialog opens a dialog. id identifies it: a dialog with the id that is already open is left as it is. build is the
// view of the dialog: it runs once, as the dialog opens, with a function that closes the dialog, and returns what the
// dialog is: what its content and its actions show that changes, they bind, and the signals that it makes (a draft, an
// error) are the dialog's own, which go with it. The window shows the dialogs (Env.Window). It is called on the main
// thread, as signals are written.
func (e *Env) ShowDialog(id string, build func(k Ctx, close func()) DialogSpec) {
	for _, d := range e.dialogs.Peek() {
		if d.id == id && d.open.Peek() {
			return
		}
	}
	d := &dialogEntry{id: id, build: build, open: ui.NewSignal(true)}
	// A dialog that a click opens grows from the control that was clicked.
	d.opener, d.hasOpener = e.opener()
	e.dialogs.Set(append(slices.Clone(e.dialogs.Peek()), d))
}

// HasDialog reports whether a dialog is open, which a binding follows.
func (e *Env) HasDialog() bool {
	for _, d := range e.dialogs.Get() {
		if d.open.Get() {
			return true
		}
	}
	return false
}

// dismiss begins to close the dialog, unless it is closing: what it does as it closes runs, and it goes once it has faded
// out.
func (e *Env) dismiss(d *dialogEntry) {
	if !d.open.Peek() {
		return
	}
	d.open.Set(false)
	e.closed(d)
}

// closed is what follows the close of a dialog, by dismiss or by the window (Escape, a press beside it): what it does as it
// closes, and its going once it has faded out.
func (e *Env) closed(d *dialogEntry) {
	if d.closed {
		return
	}
	d.closed = true
	if d.pop != nil {
		d.pop.out()
	}
	if d.onClose != nil {
		d.onClose()
	}
	gone := func() {
		e.dialogs.Set(slices.DeleteFunc(slices.Clone(e.dialogs.Peek()), func(o *dialogEntry) bool { return o == d }))
	}
	theme := e.theme.Peek()
	if theme.ReducedMotion || e.ctx == nil {
		gone()
		return
	}
	e.ctx.After(max(theme.Motion.DefaultSpatial.SettleTime(), theme.Motion.DefaultEffects.SettleTime()), gone)
}

// dialogsView shows the dialogs that are open, above everything else.
func (e *Env) dialogsView() {
	k := Ctx{Env: e}
	ui.For(e.dialogs.Get, func(d *dialogEntry) *dialogEntry { return d }, func(d *dialogEntry) {
		// Escape and a press on the scrim close the dialog, as its buttons do.
		ui.Watch(d.open.Get, func(open, was bool) {
			if was && !open {
				e.closed(d)
			}
		})
		d.pop = newPop(k, popDialog, DefaultSpatial, true)
		if d.hasOpener {
			d.pop.growsFrom(d.opener)
		}
		d.view(k)
	})
}

// view makes a dialog.
func (d *dialogEntry) view(k Ctx) {
	env := k.Env
	cs := k.Colors()
	closeDialog := func() { env.dismiss(d) }
	ui.DialogBase(d.open, func(backdrop, panel ui.Element) {
		spec := d.build(k, closeDialog)
		d.onClose = spec.OnClose
		title := spec.titleOf()
		maxWidth := spec.MaxWidth
		if maxWidth == 0 {
			maxWidth = 560
		}
		width := func() float32 {
			roomWidth, _ := dialogRoom()
			return min(maxWidth, roomWidth-2*dialogEdge)
		}
		height := func() float32 {
			_, roomHeight := dialogRoom()
			return roomHeight - 2*dialogEdge
		}
		// The scrim covers the whole window, and the dialog stands in the part of it that nothing of the system covers.
		safe := ui.Current().SafeArea()
		backdrop.Style(s.Padding(func() s.Edges {
			in := safe.Get()
			return s.Pad(in.Top, in.Right, in.Bottom, in.Left)
		}), k.Background(cs.Scrim.Alpha(0.32)))
		// mygo fades the backdrop as the panel comes and goes (DialogBase), by its opacity, which draws it, and the panel in it, into a layer as
		// large as the window in each frame of it. Where the processor draws the window, that layer costs more than the rest of the frame: the
		// scrim comes and goes by its colour instead, which is no layer, and the panel fades on its own.
		if env.Software.Peek() {
			backdrop.Style(s.Dynamic(func() s.Attr {
				t := env.theme.Get()
				clear, whole := s.Background(cs.Scrim.Alpha(0).In(t)), s.Opacity(1)
				return s.Of(s.Enter(clear, whole), s.Exit(clear, whole), transition(t, SlowEffects, ui.Transition{Colors: true}))
			}))
		}
		padding := float32(dialogPadding)
		if spec.Headless {
			padding = 0
			panel.Style(s.Width(width), s.Overflow(s.Clip))
			// Its content takes the keys in a field of its own, which keeps the keyboard while the pointer presses what is
			// beside it: the panel is found under the pointer for that, which one that only holds what is in it is not.
			panel.OnHover(func(bool) {}).KeepFocus()
		}
		panel.Label(title).Style(
			s.MinWidth(func() float32 { return min(width(), 280) }), s.MaxWidth(width), s.Padding(padding), s.Radius(CornerExtraLarge),
			k.Background(cs.SurfaceContainerHigh), s.MaxHeight(height), s.Gap(0), k.Elevation(3),
		)
		if spec.Tall {
			panel.Style(s.Height(height))
		}
		d.pop.in(panel, 0)
		// The panel is a dialog for the census, and what it holds is in it.
		en := k.register(panel, Node{Role: RoleDialog, Name: ui.Untrack(title), Enabled: true, Modal: true}, liveNode{})
		if en != nil {
			en.opens = scopeOf{name: "dialog", modal: true}
		}
		paints(k, panel, en, func(*ui.Painter, ui.Rect) { env.PaintsAgain() }, nil)
		// The back button of a mouse closes the dialog, as Escape does, which the dialog takes by itself. A press of back on
		// Android comes as both keys, and closes it once. The shortcut is made inside the dialog: while a dialog is modal, those
		// of the page behind it wait.
		ui.Shortcut(0, ui.KeyBack, closeDialog)
		if spec.Headless {
			spec.Content()
			return
		}
		live := spec.Live
		if live == nil {
			fixed := DialogLive{Icon: spec.Icon, IconError: spec.IconError}
			live = func() DialogLive { return fixed }
		}
		// A dialog that follows its state has the place of an icon whatever it shows.
		centred := spec.Icon != "" || spec.Live != nil
		if centred {
			iconColor := func() Color {
				if live().IconError {
					return cs.Error
				}
				return cs.Secondary
			}
			Icon(k, func() string { return live().Icon }, 24, iconColor, 0).Style(s.AlignSelf(s.Center), s.Margin(0, 0, 16, 0))
		}
		var centring []LabelOption
		if centred {
			centring = append(centring, Centered())
		}
		Label(k, title, Type(HeadlineSmall), cs.OnSurface, centring...).Role(ui.RoleHeading).Level(2)
		if spec.Content != nil {
			if spec.Tall {
				ui.Column().Style(s.Margin(16, 0, 0, 0), s.Grow(1), s.Shrink(1)).Children(spec.Content)
			} else {
				// The content scrolls where the window has not the room for it, and the title and the actions stay where a
				// person can reach them: a window of 480 dp, the least that the application opens in, is shorter than the
				// dialogs of the mirrors and of the pairing.
				ui.ScrollView().Style(s.Margin(16, 0, 0, 0), s.Shrink(1)).Children(func() {
					ui.Column().Children(spec.Content)
				})
			}
		}
		if len(spec.Actions) > 0 {
			ui.Show(func() bool { return !live().NoActions }, func() {
				row := ui.Row().Style(s.Justify(s.End), s.Wrap(true), s.Gap(8), s.GapY(8), s.Margin(24, 0, 0, 0))
				// Where the actions are is what the census asks of a dialog: they are in it, and in the window.
				paints(k, row, k.register(row, Node{Role: RoleActions, Name: ui.Untrack(title), Enabled: true, Modal: true}, liveNode{}), nil, nil)
				row.Children(func() {
					for _, action := range spec.Actions {
						action()
					}
				})
			})
		}
	})
}
