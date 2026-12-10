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

// Package kit is the Material 3 Expressive toolkit of the mygo user interface:
// the theme, the springs, and the components of docs/en/dev/design-system.md, built
// on the elements of mygo's package ui.
//
// mygo gives widgets without a look (buttons, switches, text inputs, popovers,
// dialogs, tooltips, toasts) and flexbox layout; this package gives them the
// look: colours from the Material colour utilities, shapes that morph on
// interaction, state layers, and springs.
//
// # A view runs once
//
// A view of mygo runs once, as its part of the window appears, and what it shows
// changes where it is bound: a property given a function, a signal, a memo or what
// a store selects follows it, and only what reads what changed runs again. The
// components are made so too. Each is a function of a Ctx that makes its elements
// where it is called, and returns the outermost one, which the caller may style
// further. A component takes what it shows in one of two ways:
//
//   - a value, as a ButtonSpec, which it reads once, as it is made: for what
//     does not change;
//   - a function that returns one, which it follows as a whole, as mygo's
//     properties follow theirs: what the function reads (a signal, a Select of a
//     store) changes the component where it is. It is not made again, and keeps
//     its focus, its hover and its state.
//
// A text (Text) is a string, or a function, a signal or a memo of one, and a
// colour (Ink) a Color, or a function of one; a list (ListGroup) is a slice of
// items, or a function of one. In a spec, what builds a part of the component
// (Leading, Trailing, Content, Actions and the others) runs once, as that part
// appears, and binds what it shows itself; what reacts (OnClick, OnChange,
// OnBlur and the others) is that of the spec as it is when it runs. A spec that
// says how the component is made (an ID, Lines, Monospace, whether an item reacts
// to the pointer) is read as it is made: each field says so.
//
//	saving := ui.NewSignal(false)
//	kit.Button(k, func() kit.ButtonSpec {
//		return kit.ButtonSpec{ID: "save", Label: "Save", Disabled: saving.Get(), OnClick: save}
//	})
//
// What the body of a view reads, rather than such a function, it shows as it was
// then, for good: ui.Tester.Untracked tells where.
//
// # The window
//
// Ctx carries the environment of the window (Env), which its components share:
// its theme, its dialogs and its snack bars, the registry of the census, and what
// the application tells them of the window (Compact, Dock, SnackbarRoom), which it
// sets from a handler or a ui.Watch. The view of the window calls Env.Window once,
// around its pages, which shows the dialogs and the snack bars over them and gives
// mygo the theme:
//
//	env := kit.NewEnv(kit.NewTheme(seed, dark, false, 1))
//	view := func() {
//		env.Window(func() { pages(kit.Ctx{Env: env}) })
//	}
//
// Env.SetTheme changes the theme of the window (another scheme, dark, less
// motion, another size of text), which what reads it follows. The colours of the
// components are roles of the scheme (Color), which Ctx.Colors gives: the theme
// resolves them. Ctx.Background, Ctx.TextColor and Ctx.BorderColor are the
// attributes that follow it, Ctx.Color a function of one for a property, and Fixed
// a colour of the application's own. A Draw follows nothing: it reads the colour of
// the theme as it is (Ctx.Now), and an Effect that reads what the drawing depends
// on, the theme among it, paints it again (ui.Element.Repaint). Ctx.Animate moves
// a value on a spring of the motion scheme (FastSpatial and the others), which
// jumps where the theme reduces motion.
//
// # Lists
//
// ListGroup keeps the row of each item while the ID of the item stays: an item
// that changes changes its row, and one that comes or goes adds or takes away its
// own row only. A list of the items of a store reads the store in its function:
//
//	tools := st.Field(func(m *Model) *[]Tool { return &m.Tools })
//	kit.ListGroup(k, func() []kit.ListItemSpec {
//		var items []kit.ListItemSpec
//		for _, tool := range tools.Get() {
//			items = append(items, kit.ListItemSpec{
//				ID: tool.Name, Title: tool.Name, Subtitle: tool.Version,
//				OnClick: func() { open(tool.Name) },
//			})
//		}
//		return items
//	})
//
// What parts an item has (what is before and after its text, a title or a widget
// in its place) is made again where it changes, and an item that starts or stops
// reacting to the pointer has another row. What those parts show, they bind: a part
// that shows the state of the item reads it in a function too, and takes the colour
// of the content of the item as a function, which follows its state. How an item
// is laid out (Wrap, what is below it) changes without making its controls again,
// which keep the focus.
//
// An item that has nothing to show at its end leaves Trailing nil: what Trailing
// builds has a box of its own, with its space beside the text. Measuring that box
// instead does not work, as the sizes that the layout gives back (ui.Element.Size)
// do not come all at once: a row reads its width while a child of it still reads
// 0, and a style that follows both lays out once more, which left the output of a
// task half open.
//
// # Fields, dialogs and snack bars
//
// A text field keeps its text in a signal of the page (TextFieldSpec.Text), which
// the page reads to save it. OnBlur runs once as the field loses the focus, and
// also as it goes with the focus, with its page or its window: Env.Leave runs it
// for the field that is edited, before what changes the page or closes the window.
//
//	name := ui.NewSignal(host.Name)
//	kit.TextField(k, kit.TextFieldSpec{ID: "name", Label: "Name", Text: name,
//		OnBlur: func(text string) { rename(host.ID, text) }})
//
// Env.ShowDialog opens a dialog, whose view runs once, as it opens, with a
// function that closes it: what the dialog keeps (a draft, an error) are signals
// that it makes, which go with it. Env.ShowSnackbar shows a snack bar. Both are
// called on the main thread, as signals are written: in a handler, or in what is
// posted to it.
//
//	env.ShowDialog("remove", func(k kit.Ctx, close func()) kit.DialogSpec {
//		return kit.DialogSpec{
//			Title: "Remove " + name + "?",
//			Actions: []func(){
//				func() { kit.Button(k, kit.ButtonSpec{Label: "Cancel", Kind: kit.TextButton, OnClick: close}) },
//				func() {
//					kit.Button(k, kit.ButtonSpec{Label: "Remove", OnClick: func() {
//						close()
//						remove(name)
//						env.ShowSnackbar(kit.Snack{Text: "Removed " + name})
//					}})
//				},
//			},
//		}
//	})
//
// A switch shows a setting, and the application changes the setting as the switch
// is flipped:
//
//	tray := settings.Select(func(s *Settings) bool { return s.Tray })
//	kit.Switch(k, func() kit.SwitchSpec {
//		return kit.SwitchSpec{ID: "tray", Label: "Show in the tray", On: tray.Get(),
//			OnChange: func(on bool) { settings.Update(func(s *Settings) { s.Tray = on }) }}
//	})
//
// # The census
//
// The tests of the interface find the widgets as a person does, by their names
// (ui.Tester), and the census measures what the pages show: with
// Registry.CollectText set before the window makes its view, the components say
// what they are, and Registry.Snapshot paints a frame and gives the nodes of the
// window as it shows them, which TakeCensus holds to the budgets of the design.
package kit
