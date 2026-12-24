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
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TextFieldSpec describes a Material 3 filled text field, with a label that
// floats above the text, helper and error text, and optional icons.
type TextFieldSpec struct {
	// ID names the field for the automation of the end-to-end tests (Element.Key), as it is made.
	ID string
	// Label floats above the text once the field has the focus or a text.
	Label string
	// Hint is shown in an empty field that has no label, or that has the focus.
	Hint string
	// Helper is shown below the field.
	Helper string
	// Error is shown below the field instead of the helper, and makes the field
	// the colour of errors.
	Error string
	// Text is where the field keeps its text, a signal of the page that reads it when the user asks to save, and may set
	// it. Without it, the field keeps the text itself and follows Value. It is read as the field is made.
	Text *ui.Signal[string]
	// Value is the text to show when Text is nil. The field keeps what the user
	// types until the value changes.
	Value string
	// OnChange runs with the text whenever the user changes it.
	OnChange func(text string)
	// OnSubmit runs with the text when the user presses Enter.
	OnSubmit func(text string)
	// OnBlur runs with the text when the field loses the focus, also when it goes
	// with the focus: with its page, and with its window (see Env.Leave).
	OnBlur func(text string)
	// LeadingIcon is an icon before the text.
	LeadingIcon string
	// Trailing builds what is at the end of the field, such as an icon button, once, as the field is made.
	Trailing func()
	// Ready is given the input once, as the field is made, for what hands the keyboard focus to it, as a button of the
	// field that goes with what it does.
	Ready func(input ui.Element)
	// Lines is the number of lines the field shows at least; 1 for a field with
	// a single line. It is read as the field is made, as MaxLines, Monospace, Dense, AutoFocus and Keyboard are.
	Lines int
	// MaxLines is the number of lines the field grows to before it scrolls.
	MaxLines int
	// Monospace draws the text in the monospaced font.
	Monospace bool
	// Password masks the text in the field, and in what the census reads of it.
	Password bool
	// Dense makes the field lower.
	Dense bool
	// Disabled makes the field inert.
	Disabled bool
	// AutoFocus gives the field the focus when it first appears.
	AutoFocus bool
	// Keyboard is the layout of the on-screen keyboard of a phone or a tablet, the one for text by default: a field that holds an
	// address or a number says so. Desktops type as they do, and ignore it.
	Keyboard ui.KeyboardKind
}

// TextFieldValue is what TextField takes: a TextFieldSpec, which it reads once, or a function giving one, which it follows.
type TextFieldValue interface {
	TextFieldSpec | func() TextFieldSpec
}

// floatTop is how far in dp from the top of the field the label is drawn when it floats.
const floatTop = 8

// fieldLook is how the field is laid out, which follows its spec, its width and the text scale.
type fieldLook struct {
	height  float32
	padding s.Edges
	// labelLines is how many lines the label takes when it floats, and restLines when it rests.
	labelLines, restLines int
}

// TextField is a Material 3 filled text field.
func TextField[F TextFieldValue](k Ctx, spec F) ui.Element {
	f := follow[TextFieldSpec](spec)
	first := peek(f)
	env := k.Env
	cs := k.Colors()
	outer := ui.Column().Style(s.Gap(4))
	if hasKey(first.ID) {
		outer.Key(first.ID)
	}
	text := first.Text
	if text == nil {
		// The field keeps what the user types until the value changes.
		text = ui.NewSignal(first.Value)
		if changes[TextFieldSpec](spec) {
			ui.Watch(func() string { return f().Value }, func(v, _ string) { text.Set(v) })
		}
	}
	lines := max(1, first.Lines)
	maxLines := max(lines, first.MaxLines)
	single := lines == 1 && maxLines == 1
	style := Type(BodyLarge)
	if first.Monospace || first.Dense {
		style = Type(BodyMedium)
	}
	hasLabel := func() bool { return f().Label != "" && !first.Dense }
	hasError := func() bool { return f().Error != "" }
	focused := ui.NewSignal(false)
	// lineWidth is the width in dp that the layout gives the line of the field and its label, 0 before it is laid out.
	var input ui.Element
	lineWidth := ui.NewSignal[float32](0)
	look := ui.NewMemo(func() fieldLook {
		scale := k.TextScale()
		l := fieldLook{height: 56, padding: s.Pad(0, 16)}
		// The label is copy, and goes on as many lines as it needs in the room of the line of the field: a text that is wider than any font
		// makes a label wider than the field at 200 % ("Project directory" wants 252 dp of the 232 that the dialog that uses a version in a
		// project has), and a label that is cut is not read. The room is that which the layout gave the line, as the field is laid out
		// by its parent.
		labelLines := func(label TextStyle) int {
			width := lineWidth.Get()
			if width <= 0 {
				return 1
			}
			natural, _ := k.Measure(f().Label, label, scale, 0)
			if natural <= width {
				return 1
			}
			return max(1, int(math.Ceil(float64(natural/width))))
		}
		l.labelLines, l.restLines = 1, 1
		if hasLabel() {
			l.labelLines, l.restLines = labelLines(Type(BodySmall)), labelLines(Type(BodyLarge))
		}
		// The label floats over the line, which it is a little over, by 2 dp at 100 %: the room above the line is that of the label, which
		// is as high as its text is, and not a fixed 22 dp, in which the label of a text of 200 % was drawn over the line.
		smallLine := Type(BodySmall).Line * scale
		switch {
		case first.Dense:
			l.height = 48
			l.padding = s.Pad(12, 16)
		case hasLabel() && single:
			top := 6 + smallLine*float32(l.labelLines)
			l.padding = s.Pad(top, 16, 10, 16)
			// The field is as high as its label and its line need, which is 56 dp at 100 %.
			l.height = max(l.height, top+style.Line*scale+10)
			// The label at rest is set larger, and may take more lines than the floating one.
			l.height = max(l.height, Type(BodyLarge).Line*scale*float32(l.restLines)+12)
		case hasLabel():
			l.padding = s.Pad(8+smallLine*float32(l.labelLines), 16, 8, 16)
		case !single:
			l.padding = s.Pad(16, 16)
		}
		return l
	})
	raised := func() bool { return focused.Get() || text.Get() != "" }
	labelProgress := k.Animate(func() float32 { return Flag(raised() && hasLabel()) }, FastSpatial)
	focusProgress := k.Animate(func() float32 { return Flag(focused.Get()) }, FastEffects)
	// The outline draws itself from the middle of the field out to its ends, and is a little thicker than it will be as it
	// arrives: on the fast spatial spring, which gives a little, while its colour comes on the effects spring, which does not.
	outlineSweep := k.Animate(func() float32 { return Flag(focused.Get()) }, FastSpatial)
	colors := func() (container, content, label Color) {
		container, content, label = cs.SurfaceContainerHighest, cs.OnSurface, cs.OnSurfaceVariant
		if f().Disabled {
			container = cs.OnSurface.Alpha(0.04)
			content = cs.OnSurface.Alpha(0.38)
			label = content
		}
		switch {
		case hasError():
			label = cs.Error
		case focused.Get():
			label = cs.Primary
		}
		return container, content, label
	}
	resolved := func(pick func(container, content, label Color) Color) func() s.Color {
		return func() s.Color { return pick(colors()).In(env.theme.Get()) }
	}
	name := func() string { return firstNonEmpty(f().Label, f().Hint) }
	// What the field does when it loses the focus, as it does or as it goes with it.
	var ed *editing
	leave := func() {
		if ed != nil {
			left := ed
			ed = nil
			env.left(left)
		}
	}
	ui.OnCleanup(leave)
	outer.Children(func() {
		// The box is made inside the column, where it is.
		box := ui.Row().Style(s.Align(s.Center), s.Gap(12), s.Radius(CornerMedium),
			s.Padding(func() s.Edges { return look.Get().padding }),
			s.Background(resolved(func(c, _, _ Color) Color { return c })), s.TextColor(resolved(func(_, c, _ Color) Color { return c })),
			s.FontSize(func() float32 { return style.Size * k.TextScale() }), s.FixedLineHeight(func() float32 { return style.Line * k.TextScale() }))
		if single {
			box.Style(s.Height(func() float32 { return look.Get().height }))
		} else {
			box.Style(s.MinHeight(func() float32 { return look.Get().height }))
		}
		en := k.register(box, Node{Role: RoleTextField}, liveNode{
			name: name, enabled: func() bool { return !f().Disabled },
			text: func() string { return fieldText(f().Password, text.Get()) },
		})
		// The outline: none at rest, 2 dp when focused, the error colour when
		// there is an error.
		paints(k, box, en, nil, func(p *ui.Painter, r ui.Rect) {
			radii := Uniform(CornerMedium)
			t := env.theme.Peek()
			switch progress := focusProgress.Peek(); {
			case ui.Untrack(hasError) && focused.Peek():
				strokeRRect(p, r, radii, 2, cs.Error.In(t))
			case ui.Untrack(hasError):
				strokeRRect(p, r, radii, 1, cs.Error.In(t))
			case progress > 0.002:
				// From the middle out: the part of the outline in a band that grows from the middle of the field is drawn.
				sweep := outlineSweep.Peek()
				half := r.W / 2 * min(max(sweep, 0), 1)
				width := 2 * min(max(sweep, 0), OutlineOvershoot)
				p.Clip(ui.Rect{X: r.X + r.W/2 - half, Y: r.Y - 1, W: 2 * half, H: r.H + 2}, 0, func() {
					strokeRRect(p, r, radii, width, cs.Primary.In(t).Alpha(progress))
				})
			}
		})
		ui.Effect(func() {
			hasError()
			focused.Get()
			focusProgress.Get()
			outlineSweep.Get()
			env.theme.Get()
			box.Repaint()
		})
		// A press anywhere in the field focuses the text, which only covers a part of the field. The label and the room around
		// the line take no focus, and a press on them leaves none, as it does on anything that takes none: the text takes it once
		// the press has moved it, as a click on the field did before mygo 1.0. A button at the end of the field that took the
		// focus keeps it.
		box.OnPressInside(func() {
			if !box.FocusWithin() && !peek(f).Disabled {
				input.Focus()
			}
		})
		box.Children(func() {
			if first.LeadingIcon != "" {
				Icon(k, first.LeadingIcon, 24, cs.OnSurfaceVariant, 0)
			}
			// The line of text and the label are in the room that the icons before and after them leave: the label is as wide as the
			// line, where it rests, too, and not as wide as the field, under the button at its end.
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.AlignSelf(s.Stretch), s.Justify(s.Center)).Children(func() {
				hint := func() string {
					if spec := f(); spec.Hint != "" && (!hasLabel() || focused.Get()) {
						return spec.Hint
					}
					return ""
				}
				if single {
					in := ui.TextInputBase(text).Placeholder(hint).Password(func() bool { return f().Password }).
						Capitalize(ui.CapitalizeNone).Autocorrect(false).Keyboard(first.Keyboard).
						ReadOnly(func() bool { return f().Disabled })
					in.OnSubmit(func() {
						if submit := peek(f).OnSubmit; submit != nil && !peek(f).Disabled {
							submit(text.Peek())
						}
					})
					in.OnChange(func() {
						if change := peek(f).OnChange; change != nil {
							change(text.Peek())
						}
					})
					input = in.Element
				} else {
					in := ui.TextAreaBase(text).Lines(lines, maxLines).Placeholder(hint).
						Capitalize(ui.CapitalizeNone).Autocorrect(false).Keyboard(first.Keyboard).
						ReadOnly(func() bool { return f().Disabled })
					in.OnChange(func() {
						if change := peek(f).OnChange; change != nil {
							change(text.Peek())
						}
					})
					input = in.Element
				}
				size := input.Size()
				ui.Watch(func() float32 { return size.Get().Width }, func(w, _ float32) { lineWidth.Set(w) })
				env.holdInput(input)
				if first.Ready != nil {
					first.Ready(input)
				}
				// A field that has the focus keeps it while it is unavailable, as a button does (press), and is read only.
				input.Label(name).Disabled(func() bool { return f().Disabled && !input.Focused() }).
					AccessDisabled(func() bool { return f().Disabled }).Style(s.MinWidth(0))
				if first.Monospace {
					input.Style(s.Font(MonoFamilies))
				}
				if first.AutoFocus {
					input.AutoFocus()
				}
				input.OnFocus(func(in bool) {
					focused.Set(in)
					switch {
					case in:
						// A field that goes with the focus, with its page or its window, does what it does when it is left
						// as it goes (Env.Leave).
						ed = &editing{blur: func() {
							if blur := peek(f).OnBlur; blur != nil {
								blur(text.Peek())
							}
						}}
						env.edit(ed)
					default:
						leave()
					}
				})
				// The line of text is what the label must stay clear of, and the census asks where it is. A field that is empty
				// has no text for the label to be drawn over, and the hint is the text that the line shows in its place.
				line := k.register(input, Node{Role: RoleInput}, liveNode{
					name: name, enabled: func() bool { return !f().Disabled },
					text: func() string {
						if shown := fieldText(f().Password, text.Get()); shown != "" {
							return shown
						}
						return hint()
					},
				})
				paints(k, input, line, nil, nil)
				ui.Show(hasLabel, func() {
					// The floating label. It is placed from the top of the field, and this room begins below the padding of it; at rest it is
					// centred, and both go on as many lines as they need, which the room of the field leaves.
					floatingLabel(k, func() string { return f().Label }, func() Color {
						_, _, label := colors()
						return label
					}, labelProgress, look)
				})
			})
			if first.Trailing != nil {
				first.Trailing()
			}
		})
		ui.Show(func() bool { return firstNonEmpty(f().Error, f().Helper) != "" }, func() {
			Label(k, func() string { return firstNonEmpty(f().Error, f().Helper) }, Type(BodySmall), func() Color {
				if hasError() {
					return cs.Error
				}
				return cs.OnSurfaceVariant
			}).Style(s.Margin(0, 16, 0, 16))
		})
	})
	return outer
}

// floatingLabel draws the label of a field at progress from 0, at rest in the middle of the field in the size of its
// line, to 1, small above the line. look says how high the field is, the padding above the room that the label is placed
// in, and how many lines the label takes when it floats and when it rests.
//
// On the way it is the label at rest, drawn smaller by a transform and moved so that it ends where the floating one is.
// A size of its own in every frame would be a font of its own in every frame, whose glyphs the text engine and the
// libraries that draw them keep: a few fields focused left several MB of them behind (docs/en/dev/memory.md).
func floatingLabel(k Ctx, text func() string, color func() Color, progress *ui.Animated, look *ui.Memo[fieldLook]) {
	big, small := Type(BodyLarge), Type(BodySmall)
	type shape struct {
		floating bool
		lines    int
	}
	ui.DynamicOn(func() shape {
		l := look.Get()
		if progress.Get() == 1 {
			return shape{floating: true, lines: l.labelLines}
		}
		return shape{lines: l.restLines}
	}, func(sh shape) {
		style := big
		if sh.floating {
			style = small
		}
		place := func() (y, shrink float32) {
			l, p, scale := look.Get(), progress.Get(), k.TextScale()
			if sh.floating {
				return floatTop - l.padding.Top, 1
			}
			taken := float32(l.restLines)
			ratio := small.Size / big.Size
			centred := (l.height - big.Line*scale*taken) / 2
			end := floatTop - (big.Line*ratio-small.Line)*scale*taken/2
			return Lerp(centred, end, p) - l.padding.Top, Lerp(1, ratio, p)
		}
		Label(k, text, style, color, Lines(sh.lines), Breakable()).
			Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(func() float32 {
				y, _ := place()
				return y
			})).PassThrough(true).
			Style(ui.LivePose(func() s.Transform {
				_, shrink := place()
				if shrink == 1 {
					return s.Transform{}
				}
				return s.Transform{Scale: shrink, OriginX: s.Frac(0), OriginY: s.Frac(0)}
			}))
	})
}

// fieldText is what the census reads of a field: a password's value must
// never appear in tests, screenshots or the text collected there.
func fieldText(password bool, text string) string {
	if password && text != "" {
		return "••••"
	}
	return text
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// SearchBarSpec describes a search bar.
type SearchBarSpec struct {
	// ID names the bar for the automation of the end-to-end tests (Element.Key), as it is made.
	ID string
	// Hint is shown while the bar is empty.
	Hint string
	// Text is where the bar keeps its text, a signal of the page; without it the bar keeps the text
	// itself and follows Value. It is read as the bar is made.
	Text *ui.Signal[string]
	// Value is the text to show when Text is nil.
	Value string
	// OnChange runs with the text whenever the user changes it, and when the button clears it.
	OnChange func(text string)
	// ClearTooltip names the clear button.
	ClearTooltip string
	// Ready is given the input once, as the bar is made, for what hands the keyboard focus to it.
	Ready func(input ui.Element)
}

// SearchBarValue is what SearchBar takes: a SearchBarSpec, which it reads once, or a function giving one, which it follows.
type SearchBarValue interface {
	SearchBarSpec | func() SearchBarSpec
}

// SearchBar is a Material 3 search bar: a pill with a search icon, the text and a
// button that clears it.
func SearchBar[B SearchBarValue](k Ctx, spec B) ui.Element {
	b := follow[SearchBarSpec](spec)
	first := peek(b)
	env := k.Env
	cs := k.Colors()
	text := first.Text
	if text == nil {
		text = ui.NewSignal(first.Value)
		if changes[SearchBarSpec](spec) {
			ui.Watch(func() string { return b().Value }, func(v, _ string) { text.Set(v) })
		}
	}
	focused := ui.NewSignal(false)
	focusProgress := k.Animate(func() float32 { return Flag(focused.Get()) }, FastEffects)
	style := Type(BodyLarge)
	box := ui.Row().Style(s.Align(s.Center), s.Height(56), s.Padding(0, 4, 0, 16), s.Gap(16), s.Radius(CornerFull),
		k.Background(cs.SurfaceContainerHigh), k.TextColor(cs.OnSurface),
		s.FontSize(func() float32 { return style.Size * k.TextScale() }), s.FixedLineHeight(func() float32 { return style.Line * k.TextScale() }))
	if hasKey(first.ID) {
		box.Key(first.ID)
	}
	en := k.register(box, Node{Role: RoleTextField, Enabled: true}, liveNode{name: func() string { return b().Hint }, text: text.Get})
	paints(k, box, en, nil, func(p *ui.Painter, r ui.Rect) {
		progress := focusProgress.Peek()
		strokeRRect(p, r, Uniform(r.H/2), 2*progress, cs.Primary.In(env.theme.Peek()).Alpha(progress))
	})
	ui.Effect(func() {
		focusProgress.Get()
		env.theme.Get()
		box.Repaint()
	})
	var input ui.Element
	// A press anywhere in the bar focuses the text, as one in a text field does (TextField).
	box.OnPressInside(func() {
		if !box.FocusWithin() {
			input.Focus()
		}
	})
	change := func(v string) {
		if onChange := peek(b).OnChange; onChange != nil {
			onChange(v)
		}
	}
	return box.Children(func() {
		Icon(k, "search", 24, cs.OnSurfaceVariant, 0)
		in := ui.TextInputBase(text).Placeholder(func() string { return b().Hint }).Capitalize(ui.CapitalizeNone).Autocorrect(false)
		in.OnChange(func() { change(text.Peek()) })
		input = in.Element
		input.Label(func() string { return b().Hint }).Style(s.Grow(1), s.Shrink(1)).OnFocus(func(on bool) { focused.Set(on) })
		env.holdInput(input)
		if first.Ready != nil {
			first.Ready(input)
		}
		ui.Show(func() bool { return text.Get() != "" }, func() {
			// The button acts on the text of the field, which keeps the focus, and a phone
			// its keyboard.
			IconButton(k, func() IconButtonSpec {
				return IconButtonSpec{
					ID: "clear", Icon: "close", Tooltip: b().ClearTooltip,
					OnClick: func() {
						// The button goes with the text: where the keyboard is on it, it goes to the field first. A press
						// leaves it where it is, so that a phone whose keyboard is away does not bring it back.
						if box.FocusWithin() {
							input.Focus()
						}
						text.Set("")
						change("")
					},
				}
			}).KeepFocus()
		})
	})
}
