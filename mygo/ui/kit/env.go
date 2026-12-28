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
	"sync/atomic"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Ctx is what the components of a window are made with: the environment of the window. A component takes it first, as
// kit.Button(k, spec) does; it is a small value, which the pages pass on.
type Ctx struct {
	// Env is shared by all widgets of the window.
	Env *Env
	// Scope is what the application keeps of the part of the window that the components are made in, such as the page
	// that they are on, for its own components to read: the application sets it, and passes it on with the Ctx; kit reads
	// none. The components of a dialog and of a snack bar are made with a Ctx of no scope, as they are of the window.
	Scope any
}

// Colors is the colour scheme as its roles, which the components draw in the colours of the theme of the window: a page
// gives the roles, and reads no theme. It may be read anywhere, in a view's body too.
func (k Ctx) Colors() *Scheme { return &scheme }

// Theme is the theme of the window, which it reads like a signal: in a binding, a memo or an effect it is followed, and in
// a view's body it is read once, which Tester.Untracked reports.
func (k Ctx) Theme() *Theme { return k.Env.theme.Get() }

// TextScale is how many times larger than usual the theme sets text, which a binding follows as it follows Theme, but for a flow of colours,
// whose theme is another one in each of its frames and whose size of text is the same: the binding runs again as the size changes.
func (k Ctx) TextScale() float32 {
	if scale := k.Env.scale; scale != nil {
		return scale.Get()
	}
	return k.Env.theme.Get().TextScale
}

// Color is the colour of c in the theme of the window, as a function that a binding calls, which then follows the theme:
// for a style of a page of its own, s.Background(k.Color(cs.Pane)).
func (k Ctx) Color(c Color) func() s.Color {
	env := k.Env
	return func() s.Color { return c.In(env.theme.Get()) }
}

// Now is the colour of c in the theme of the window as it is now, read once: for a handler, or a Draw, which follows
// nothing (an Effect that reads Ctx.Theme repaints it).
func (k Ctx) Now(c Color) s.Color { return c.In(k.Env.theme.Peek()) }

// Background is the colour of the background, which follows the theme of the window.
func (k Ctx) Background(c Color) s.Attr { return s.Background(k.Color(c)) }

// TextColor is the colour of the text, which follows the theme of the window.
func (k Ctx) TextColor(c Color) s.Attr { return s.TextColor(k.Color(c)) }

// BorderColor is the colour of the border, which follows the theme of the window.
func (k Ctx) BorderColor(c Color) s.Attr { return s.BorderColor(k.Color(c)) }

// Look is a style that follows the theme of the window: look makes it from the theme, again each time the theme changes, as
// s.Dynamic does. A component styles itself so, in the colours and on the springs of the theme.
func (k Ctx) Look(look func(t *Theme) s.Attr) s.Attr {
	env := k.Env
	return s.Dynamic(func() s.Attr { return look(env.theme.Get()) })
}

// Row is a row of mygo, which centres its children vertically.
func Row(Ctx) ui.Element { return ui.Row() }

// Column is a column of mygo, which stretches its children to its width.
func Column(Ctx) ui.Element { return ui.Column() }

// Box is a column of mygo.
func Box(Ctx) ui.Element { return ui.Box() }

// Spacer takes the free space of its row or column.
func Spacer(Ctx) ui.Element { return ui.Spacer() }

// Gap is an empty space of the given width and height in dp.
func Gap(_ Ctx, width, height float32) ui.Element {
	return ui.Box().Style(s.Width(width), s.Height(height), s.NoShrink(true))
}

// Env is the environment of a window: what its widgets share. The application makes one for its window (NewEnv), gives it
// its theme (SetTheme), and makes the window with it (Window), in the view of its window, which runs once.
type Env struct {
	// Reg lists the widgets and the texts of the window for the census of its screens (see Registry): only tests ask it.
	Reg *Registry
	// Compact says that the window is narrow, which the navigation shows as a bar at the bottom and which snack bars keep
	// above. The application sets it as the size of the window changes.
	Compact *ui.Signal[bool]
	// SnackbarRoom is the height in dp of what the window shows at its bottom that snack bars keep above besides the
	// navigation bar, such as the dock of the tasks of the phone; 0 where there is nothing more.
	SnackbarRoom *ui.Signal[float32]
	// Dock is the height in dp that the task dock takes at the bottom of the pages, which snack bars keep above; 0 without
	// one.
	Dock *ui.Signal[float32]
	// Software says that the window is drawn by the CPU, which draws every pixel of what scales again in each frame: the
	// transitions that scale (dialogs, menus) then only fade, to keep up with the display. The window tells it as it paints
	// (Window).
	Software *ui.Signal[bool]
	// PageActions, when it is set, builds what the header of every page ends with, besides its own actions, such as the
	// button of the command palette in a narrow window.
	PageActions func(k Ctx)
	// Painting is told each time the window paints a frame, for the application to know that frames are still drawn,
	// such as the water of a map or a loading indicator; nil where nothing asks.
	Painting func()

	// theme is the theme that the window shows: the one that was chosen, or, while the colours of the window flow to it (see
	// themeflow.go), a copy of it in the colours between the two.
	theme *ui.Signal[*Theme]
	// target is the theme that the application chose last (SetTheme, SetThemes); chosen says that it chose one.
	target *ui.Signal[*Theme]
	chosen bool
	// flow is the flow of the colours of the window to the chosen theme, nil while no window is made; painted says that the window
	// painted a frame, which a theme that is chosen before it does not flow from.
	flow    *themeFlow
	painted atomic.Bool
	// pair holds the themes of a window that follows the appearance of the system (SetThemes), and is empty for one whose
	// theme the application chooses (SetTheme).
	pair *ui.Signal[themePair]
	// ctx is the context of the window that Window made, nil before and after.
	ctx *ui.Context
	// scale is the size of the text of theme, which Window makes of it for what follows the size alone (Ctx.TextScale) and not to be worked
	// out again as the colours flow, and which is the window's own, nil before and after it.
	scale *ui.Memo[float32]
	// typing holds the number of the input of a text field or a search bar that has the keyboard, 0 where none has it
	// (Typing), and inputs counts the inputs that were numbered.
	typing *ui.Signal[int]
	inputs int
	// editing is the text field that has the focus, and what it does when it loses it; nil where none has it, or where the
	// one that has it does nothing then.
	editing *editing
	dialogs *ui.Signal[[]*dialogEntry]
	// snacks are the snack bars that show, by the ID of their toast, snackOrder the IDs in the order that they came in, and
	// pending those asked for before the window was made.
	snacks     map[string]Snack
	snackOrder []string
	pending    []Snack
	snackCount int
}

// NewEnv creates the environment of a window, in a theme.
func NewEnv(theme *Theme) *Env {
	return &Env{
		Reg: &Registry{}, theme: ui.NewSignal(theme), target: ui.NewSignal(theme), pair: ui.NewSignal(themePair{}),
		Compact: ui.NewSignal(false), SnackbarRoom: ui.NewSignal[float32](0), Dock: ui.NewSignal[float32](0),
		Software: ui.NewSignal(false),
		dialogs:  ui.NewSignalFunc[[]*dialogEntry](nil, nil),
		typing:   ui.NewSignal(0),
		snacks:   map[string]Snack{},
	}
}

// holdInput has the input of a text field or of a search bar say when it has the keyboard (Typing).
func (e *Env) holdInput(input ui.Element) {
	e.inputs++
	id := e.inputs
	input.FocusBind(e.typing, id)
	// mygo takes the signal back to zero as the field that has the keyboard goes only where it is the last one bound to go:
	// where a page goes with several fields, as a shortcut leaves it, the signal would keep saying that one is typed into,
	// for as long as the window lasts. Once the field has gone, it is taken back here.
	c := ui.Current()
	ui.OnCleanup(func() {
		c.Post(func() {
			if e.typing.Peek() == id {
				e.typing.Set(0)
			}
		})
	})
}

// Typing reports whether a text field or a search bar has the keyboard, which a binding follows: the keys that type are
// then its own, and no shortcuts.
func (e *Env) Typing() bool { return e.typing.Get() != 0 }

// Theme is the theme of the window, read like a signal (Ctx.Theme): the one that it shows, which is the one that was chosen
// (Chosen) once the colours have flowed to it, and, while they flow, a copy of it in the colours between the two.
func (e *Env) Theme() *Theme { return e.theme.Get() }

// Chosen is the theme that the application chose last (SetTheme, SetThemes), or the one that the environment was made with
// where it chose none, read like a signal. The theme of the window (Theme) is the same pointer wherever the colours do not
// flow to it, which they do not as the window takes it at once (see SetTheme).
func (e *Env) Chosen() *Theme { return e.target.Get() }

// SetTheme gives the window another theme: the components take its springs and its size of text where they are, and keep
// what they show, and its colours flow from those that the window shows to the new ones, on the slow spring of effects, as
// those of the web interface do: Theme is a copy of the new theme in the colours between the two (blended in OKLab, as
// Palette.Mix does) until the flow has arrived, and then the new theme itself, the same pointer. There is no flow, and no frame
// asked for, where the window has painted none, where this is the first theme that is chosen, where the theme moves nothing
// (Theme.Still), where the desktop asks for less motion, or where the colours are those that the window shows: the window has
// the new theme at once. A theme that is chosen as another one flows takes the colours on from where they are. It is called
// on the main thread, as signals are written: in a handler, a Watch's apply, or what is posted to it. The window then has this
// theme whatever the appearance of the system is, as the desktop, whose settings choose between light and dark, has it.
func (e *Env) SetTheme(t *Theme) {
	e.pair.Set(themePair{})
	e.choose(t)
}

// themePair is a light theme and a dark one, of a window that follows the appearance of the system.
type themePair struct{ light, dark *Theme }

// SetThemes has the window follow the appearance of the system, as the phone does: it is in light while the system is light,
// and in dark while it is dark, and the theme of the environment (Theme) is the one that it is in, which its colours flow to
// as the system changes its appearance, as they do for SetTheme. It is called on the main thread, as SetTheme is, again when
// what the themes depend on changes, as the size of text; light and dark must not be nil.
func (e *Env) SetThemes(light, dark *Theme) {
	e.pair.Set(themePair{light: light, dark: dark})
	// Until the window says which it is in, the theme stays of the same appearance, which the chosen theme has at once, as the
	// theme that is shown does.
	if e.target.Peek().Dark {
		e.choose(dark)
	} else {
		e.choose(light)
	}
}

// Window makes the window of the environment: content, which makes the pages, and over it the dialogs (ShowDialog) and the
// snack bars (ShowSnackbar). The view of the application's window calls it once. It keeps the theme of mygo's own widgets in
// step with the theme of the environment (Theme.UI), tells whether the processor draws the window (Software), and tells
// Painting of each frame that it paints.
func (e *Env) Window(content func()) {
	c := ui.Current()
	e.ctx = c
	e.scale = ui.NewMemo(func() float32 { return e.theme.Get().TextScale })
	ui.OnCleanup(func() {
		if e.ctx == c {
			// A window that is closed while the colours flow takes nothing of the flow along: the environment keeps the theme that was chosen, not
			// one half way to it, which a window that is made on the environment would otherwise show until another theme was chosen.
			e.endFlow()
			e.theme.Set(e.target.Peek())
			e.ctx, e.flow, e.scale = nil, nil, nil
			e.painted.Store(false)
		}
	})
	e.followTheme(c)
	software := e.Software
	// The root paints in each frame that paints anything of the pages, as what is inside it changed.
	c.Root().Draw(func(p *ui.Painter, _ ui.Rect) {
		if cpu := !accelerated(p); cpu != software.Peek() {
			c.Post(func() { software.Set(cpu) })
		}
		// The window shows its theme from the first frame on, which a theme that is chosen from then on flows from. Painting may be
		// done off the main thread.
		e.painted.Store(true)
		e.PaintsAgain()
	})
	content()
	e.dialogsView()
	e.snackbarsView()
}

// accelerated reports whether a GPU paints the window (Software). The processor paints the windows of the tests, whose
// tests of what scales say that a GPU paints them.
var accelerated = (*ui.Painter).Accelerated

// followTheme keeps the theme of mygo's own widgets in the window of c in step with the theme that the application chose
// (SetTheme), or the two between which mygo chooses as the appearance of the system changes (SetThemes), whose choice the
// theme of the environment then follows; and shows the colours that flow to the chosen theme (themeflow.go).
func (e *Env) followTheme(c *ui.Context) {
	e.flow = &themeFlow{progress: ui.NewAnimated(1, ui.Smooth)}
	// The widgets of mygo follow the chosen theme, and not the one that is shown: they take it once as a flow starts, where the
	// shown theme changes in each of its frames, which would make mygo resolve its styles again in each of them.
	ui.Watch(func() themeChoice {
		if pair := e.pair.Get(); pair.light != nil {
			return themeChoice{pair: pair}
		}
		return themeChoice{one: e.target.Get()}
	}, func(themeChoice, themeChoice) { e.applyTheme(c) })
	ui.Watch(func() *Theme {
		pair := e.pair.Get()
		switch {
		case pair.light == nil:
			return nil
		case c.Theme().Dark:
			return pair.dark
		}
		return pair.light
	}, func(t, _ *Theme) {
		if t != nil {
			e.choose(t)
		}
	})
	ui.Watch(e.flow.progress.Get, func(progress, _ float32) { e.step(progress) })
	// How much the window moves follows the theme too.
	ui.Watch(func() ui.MotionSetting { return e.theme.Get().Setting }, func(setting, _ ui.MotionSetting) { c.SetMotion(setting) })
}

// themeChoice is the theme that a window is in, or the two that it chooses between.
type themeChoice struct {
	one  *Theme
	pair themePair
}

// scaled returns the scale that what grows as it comes starts from, a dialog or a menu (pop) or a view of a transition: from
// on a window that a GPU draws, and 1, the size itself, where the CPU draws it (Software). A binding that calls it follows
// Software.
func (e *Env) scaled(from float32) float32 {
	if e.Software.Get() {
		return 1
	}
	return from
}

// PaintsAgain tells the application that a frame is painted (Env.Painting).
func (e *Env) PaintsAgain() {
	if e.Painting != nil {
		e.Painting()
	}
}

// editing is a text field that has the focus.
type editing struct {
	// blur is what the field does when it loses the focus, with its text then (TextFieldSpec.OnBlur); done says that it ran.
	blur func()
	done bool
}

// run runs what the field does when it is left, once.
func (ed *editing) run() {
	if !ed.done {
		ed.done = true
		ed.blur()
	}
}

// edit makes ed the field that has the focus.
func (e *Env) edit(ed *editing) { e.editing = ed }

// left runs what ed does when it is left: it lost the focus, or it went with it, with its page.
func (e *Env) left(ed *editing) {
	if e.editing == ed {
		e.editing = nil
	}
	ed.run()
}

// Leave takes the focus from the text field that has it, for what it does then
// (TextFieldSpec.OnBlur), which runs once, with its text: a field saves what the
// person typed when it is left. The application calls it before its window goes,
// which takes the field with it.
func (e *Env) Leave() {
	if ed := e.editing; ed != nil {
		e.left(ed)
	}
}
