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

// The choice of what a plugin's search lists, which the web offers as "Choose": a
// button that names the choice in use, and a chooser that searches the choices. The
// choice is kept by the computer, and every interface of it shares it.

import (
	"context"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// availChoiceButton is the button above the versions that names the search choice of
// the plugin, and opens the chooser. Its label is the name of the choice that the
// plugin lists now, or its value when the profile does not name it. profile gives the
// profile, which has a search, and which the button follows, and picked the choice that
// the person made, which shows until the computer says it.
func (r *Root) availChoiceButton(k kit.Ctx, name string, profile func() *remote.Profile, picked *ui.Signal[asked[string]]) {
	env := k.Env
	kit.Button(k, func() kit.ButtonSpec {
		p := profile()
		said := availSearchValue(p)
		value := chosenValue(picked, said)
		label := value
		var search remote.ProfileSearch
		if p != nil && p.Search != nil {
			search = *p.Search
			if choice, ok := availChoiceOf(p.Search, value); ok {
				label = choice.Name.In(availChinese())
			}
		}
		return kit.ButtonSpec{
			ID:    "choose",
			Kind:  kit.TonalButton,
			Label: label,
			Icon:  "registry",
			OnClick: func() {
				r.availOpenChooser(env, name, search, value, func(to string) { asking(picked, said, to) },
					func(took uint64, err error) { answered(picked, took, err) })
			},
		}
	})
}

// availOpenChooser opens the chooser of the search choice of the plugin name: its
// choices, which the search narrows, and the one that the person picks. The computer
// keeps the choice, and picked shows it at once, so that the list of the choice before
// goes; then tells, on the main thread, how that ended, and the reading of the clock of the
// computer after it (see answered).
func (r *Root) availOpenChooser(
	env *kit.Env, name string, search remote.ProfileSearch, current string, picked func(string), then func(took uint64, err error),
) {
	r.showDialog(env, "availChooser", func(c kit.Ctx, close func()) kit.DialogSpec {
		query := ui.NewSignal("")
		rows := func() []remote.Choice {
			q := strings.ToLower(availTrim(query.Get()))
			var rows []remote.Choice
			for _, choice := range search.Choices {
				if availChoiceMatches(choice, q) {
					rows = append(rows, choice)
				}
			}
			return rows
		}
		// The chooser opens on the choice in use, or on the first one: the dialog would give
		// its first control, the search, the focus, and a phone would raise its keyboard over
		// the list. Only the list that it shows first takes the focus.
		listed := false
		return kit.DialogSpec{
			Icon:      "registry",
			TitleFunc: func() string { return search.Label.In(availChinese()) },
			Tall:      true,
			Content: func() {
				// The list and its search take the width of the dialog, which otherwise
				// fits its widest choice, and the hint of the search is cut short.
				ui.Column().Style(s.Width(func() float32 { return kit.DialogContentWidth(c, 0) }), s.Grow(1), s.Shrink(1), s.Gap(12)).Children(func() {
					kit.SearchBar(c, func() kit.SearchBarSpec {
						return kit.SearchBarSpec{
							ID:           "query",
							Hint:         tr("searchChooseHint"),
							Text:         query,
							ClearTooltip: tr("phoneClearSearch"),
						}
					})
					ui.Show(func() bool { return len(rows()) == 0 }, func() {
						kit.StatusMessage(c, func() kit.StatusSpec { return kit.StatusSpec{Icon: "notFound", Title: tr("searchChooseEmpty")} })
					}, func() {
						ui.ScrollView().Style(s.Grow(1), s.Shrink(1)).Children(func() {
							ui.Column().Children(func() {
								kit.ListGroup(c, func() []kit.ListItemSpec {
									shown := rows()
									focus := -1
									if !listed {
										listed = true
										focus = max(slices.IndexFunc(shown, func(choice remote.Choice) bool { return choice.Value == current }), 0)
									}
									items := make([]kit.ListItemSpec, 0, len(shown))
									for i, choice := range shown {
										item := r.availChoiceItem(c, search, current, choice, func(to string) {
											close()
											picked(to)
											r.Do(func(ctx context.Context) error {
												err := r.Service().SetSearch(ctx, name, to)
												took := r.Service().ProfileTook(name)
												r.later(func() { then(took, err) })
												return err
											}, "")
										})
										item.AutoFocus = i == focus
										items = append(items, item)
									}
									return items
								})
							})
						})
					})
				})
			},
			Actions: []func(){func() {
				kit.Button(c, func() kit.ButtonSpec {
					return kit.ButtonSpec{ID: "close", Kind: kit.TextButton, Label: tr("actionClose"), OnClick: close}
				})
			}},
		}
	})
}

// availChoiceItem is the row of one choice in the chooser: its name, its maker and its
// value, a check on the choice in use, and the tag of the default. pick takes the choice,
// which closes the chooser and saves it on the computer.
func (r *Root) availChoiceItem(
	c kit.Ctx, search remote.ProfileSearch, current string, choice remote.Choice, pick func(string),
) kit.ListItemSpec {
	value := choice.Value
	chosen := value == current
	maker := choice.Maker.In(availChinese())
	item := kit.ListItemSpec{
		ID:       value,
		Title:    choice.Name.In(availChinese()),
		Selected: chosen,
		// The maker, then the value of the choice, which is the identifier that a search names.
		SubtitleWidget: func(foreground func() kit.Color) {
			ui.Row().Style(s.Wrap(true), s.Gap(8), s.GapY(2), s.Align(s.Center)).Children(func() {
				if maker != "" {
					kit.Label(c, maker, kit.Type(kit.BodyMedium), foreground, kit.Breakable())
				}
				kit.Label(c, value, kit.Type(kit.BodyMedium), foreground, kit.Monospace(), kit.Breakable())
			})
		},
		Leading: func(foreground func() kit.Color) {
			if chosen {
				kit.Icon(c, "check", 24, foreground, 0)
			} else {
				kit.Gap(c, 24, 24)
			}
		},
		OnClick: func() { pick(value) },
	}
	if value == search.Default {
		item.Trailing = func() {
			kit.Tag(c, func() kit.TagSpec { return kit.TagSpec{Label: tr("searchChoiceDefault")} })
		}
	}
	return item
}
