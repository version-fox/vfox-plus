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

// The contexts that the pages show one of at a time, such as the environments that
// vfox runs in: an item of the list that chooses one, which is also the strip that
// names the chosen one where there is no navigation rail (see NavSwitcher).

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Health is how a context is doing, which colours and marks its state.
type Health int

// The healths of a context.
const (
	// HealthUnknown has no mark: nothing asked yet.
	HealthUnknown Health = iota
	// HealthGood works.
	HealthGood
	// HealthWarning works, with a limit that the user should know of, such as a
	// vfox that is only read from.
	HealthWarning
	// HealthError does not work.
	HealthError
	// HealthOff does not run.
	HealthOff
)

// ContextSpec describes an item of a context.
type ContextSpec struct {
	// ID identifies the item among those of its group, and names it for the automation of the end-to-end tests.
	ID any
	// Icon is the icon of the kind of the context.
	Icon string
	// Title is its name.
	Title string
	// About says what it is, such as the image of a container, and State how it is;
	// either may be empty.
	About, State string
	// Health marks the context and colours its state.
	Health Health
	// Current marks the badge of the context that the pages show.
	Current bool
	// Selected highlights the item, in the list that chooses a context.
	Selected bool
	// Trailing builds what is at the end, such as a button that starts it, once, as the item is made.
	Trailing func()
	// Below builds what is under the item, across its width, such as a button that
	// updates what it names (ListItemSpec.Below), once, as the item is made.
	Below func()
	// OnClick runs when the user chooses the item.
	OnClick func()
	// Position is where the item sits in its list.
	Position Position
}

// ContextValue is what ContextItem takes: a ContextSpec, which it reads once, or a function giving one, which it follows.
type ContextValue interface {
	ContextSpec | func() ContextSpec
}

// ContextItem is a context: its badge, its name, what it is and how it is.
func ContextItem[C ContextValue](k Ctx, spec C) ui.Element {
	c := follow[ContextSpec](spec)
	cs := k.Colors()
	return ListItem(k, func() ListItemSpec {
		sp := c()
		var named []string
		for _, part := range []string{sp.Title, sp.State} {
			if part != "" {
				named = append(named, part)
			}
		}
		item := ListItemSpec{
			ID: sp.ID, Position: sp.Position, Title: sp.Title, Name: strings.Join(named, ", "), Selected: sp.Selected,
			Trailing: sp.Trailing, Below: sp.Below, OnClick: sp.OnClick,
			Leading: func(func() Color) { contextBadge(k, c) },
		}
		if sp.About != "" || sp.State != "" {
			item.SubtitleWidget = func(foreground func() Color) {
				ui.Column().Children(func() {
					ui.Show(func() bool { return c().About != "" }, func() {
						Label(k, func() string { return c().About }, Type(BodySmall), foreground, Lines(2), Breakable())
					})
					ui.Show(func() bool { return c().State != "" }, func() {
						style := Type(BodyMedium)
						ui.Row().Style(s.Gap(4)).Children(func() {
							ui.Show(func() bool { return c().Health == HealthWarning }, func() {
								Icon(k, "warning", style.Line-2, cs.Error, 0).Style(s.Margin(1, 0, 0, 0))
							})
							Label(k, func() string { return c().State }, style, func() Color {
								if c().Health == HealthError {
									return cs.Error
								}
								return cs.OnSurfaceVariant
							}, Lines(3), Breakable()).Style(s.Grow(1), s.Shrink(1))
						})
					})
				})
			}
		}
		return item
	})
}

// contextBadge is the icon of a context on a round surface, which stands out for the
// one that the pages show.
func contextBadge(k Ctx, c func() ContextSpec) {
	cs := k.Colors()
	current := func() bool { return c().Current }
	ui.Box().Style(s.Width(40), s.Height(40), s.NoShrink(true), s.Radius(20), s.Align(s.Center), s.Justify(s.Center),
		s.Background(func() s.Color {
			if current() {
				return cs.PrimaryContainer.In(k.Env.theme.Get())
			}
			return cs.SurfaceContainerHighest.In(k.Env.theme.Get())
		})).Children(func() {
		Icon(k, func() string { return c().Icon }, 24, func() Color {
			if current() {
				return cs.OnPrimaryContainer
			}
			return cs.OnSurfaceVariant
		}, 0)
	})
}
