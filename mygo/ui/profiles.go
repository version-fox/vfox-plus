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

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/installs"
	"github.com/version-fox/vfox-plus/mygo/core/profile"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// What a plugin offers beyond the list of its versions (docs/en/dev/ui-spec.md):
// the choice of what a search lists, the filter chips that suit its notes, the
// installation by name, and the options tab with its downloads, version files,
// names and notes. The knowledge is in the profiles of core/profile.

// text is a text of a profile in the language of the application. A binding that calls it follows the language.
func (a *App) text(t profile.Text) string { return t.For(a.lang.Get().LanguageTag()) }

// partsLine is what a version name says besides the version: the distribution
// and the flavours, which the profile of the plugin takes out of the name.
func (a *App) partsLine(parts profile.Parts) string {
	var words []string
	if parts.Source.EN != "" {
		words = append(words, a.text(parts.Source))
	}
	return strings.Join(append(words, parts.Flavors...), " · ")
}

// availableActions is the row above the versions to download: the choice of what
// a search lists, where the plugin has one, and the way to name a version that
// the list does not show.
func (a *App) availableActions(k kit.Ctx, d *detailState) {
	search := func() *profile.Search {
		if view := d.view.Get(); view.HasProfile {
			return view.Profile.Search
		}
		return nil
	}
	mui.Row().Style(s.Wrap(true), s.Gap(gapS), s.GapY(gapS), s.Align(s.Center), s.Margin(0, gapXL, gapS, gapXL)).Children(func() {
		mui.Show(func() bool { return search() != nil }, func() {
			kit.Button(k, func() kit.ButtonSpec {
				current := profile.Choice{}
				if choices := search(); choices != nil {
					current, _ = choices.Choice(d.view.Get().Search)
				}
				label := ""
				if choices := search(); choices != nil {
					label = a.T("availableChoiceButton", "what", a.text(choices.Label), "choice", a.text(current.Name))
				}
				return kit.ButtonSpec{
					ID: "choose-search", Kind: kit.TonalButton, Icon: "registry", Label: label, OnClick: func() { a.chooseSearch(d) },
				}
			}).Style(s.Shrink(1))
		})
	})
}

// detectedSection lists the SDKs on the machine that vfox can link: those that
// the plugin finds, where it can look, and those that the profiles find where
// other tools install them.
func (a *App) detectedSection(k kit.Ctx, d *detailState) {
	em := a.mirror.env(d.model)
	// What the plugin can do is known once its files are.
	looks := func() bool { return d.view.Get().Files.Has && em.vfox.Get().Availability == state.VfoxReady }
	a.lookForOtherInstalls(d, looks)
	canDetect := func() bool { return d.view.Get().CanDetect }
	mui.Watch(func() bool {
		detected := d.view.Get().Detected
		return looks() && canDetect() && !detected.Has && detected.Err == nil && !detected.Loading
	}, func(load, _ bool) {
		if load {
			d.controller.Detected.EnsureLoaded()
		}
	})
	others := func() []foundSDK { return a.otherInstalls(d) }
	mui.Show(func() bool { return looks() && (canDetect() || len(others()) > 0) }, func() {
		mui.Column().Style(s.Padding(0, gapXL, 0, gapXL)).Children(func() {
			kit.GroupHeader(k, func() string { return a.T("detectTitle") }, func() {
				kit.IconButton(k, func() kit.IconButtonSpec {
					return kit.IconButtonSpec{
						ID: "detect-again", Icon: "refresh", Tooltip: a.T("actionRefresh"),
						Disabled: canDetect() && d.view.Get().Detected.Loading,
						OnClick: func() {
							if d.controller.CanDetect() {
								d.controller.Detected.Load()
							}
							d.model.System.RescanInstalls()
						},
					}
				})
			})
			mui.Show(canDetect, func() { a.detectedList(k, d, nil, func() bool { return len(others()) > 0 }) })
			a.otherList(k, d, others, nil)
			a.skippedList(k, d)
		})
	})
}

// lookForOtherInstalls has the places that other tools install SDKs in looked in while what calls it lists what they hold
// for the plugin of d: once the plugin can look (looks), and again whenever what was found there goes or is out of date, as
// when another configuration of vfox answers. Each change of what is known of the SDKs of the system asks while something is
// wanted (state.SystemSDKs.Wanted, which counts the places too), and the look starts only what is wanted of them. A view is
// made once: a look that it asked for as it was made alone left it without them once what was found went.
func (a *App) lookForOtherInstalls(d *detailState, looks func() bool) {
	em := a.mirror.env(d.model)
	mui.WatchFunc(func() bool { return looks() && em.system.Get().Wanted }, func(wanted, _ bool) {
		if wanted {
			d.model.System.EnsureInstalls()
		}
	}, nil)
}

// otherInstalls are the installs besides those of vfox of the plugin that it does
// not find itself, which a binding follows.
func (a *App) otherInstalls(d *detailState) []foundSDK {
	var others []foundSDK
	for _, sdk := range a.mirror.env(d.model).system.Get().Outside {
		if sdk.Plugin != d.name || !sdk.Added {
			continue
		}
		for _, install := range sdk.Installs {
			if !install.Detected {
				others = append(others, foundSDK{plugin: sdk.Plugin, added: true, install: install})
			}
		}
	}
	return others
}

// otherList lists installs that the plugin does not find itself, each with what
// links it; chosen runs after one was.
func (a *App) otherList(k kit.Ctx, d *detailState, others func() []foundSDK, chosen func()) {
	mui.Show(func() bool { return len(others()) > 0 }, func() {
		kit.GroupHeader(k, func() string { return a.T("systemByOtherTools") }, nil)
		kit.ListGroup(k, func() []kit.ListItemSpec {
			list := others()
			items := make([]kit.ListItemSpec, len(list))
			for i, f := range list {
				items[i] = a.installItem(k, d.model, f, nil, false, chosen)
			}
			return items
		})
	})
}

// detectedList is what the plugin found: each can be linked; chosen runs after
// one was. Where others were found besides, it says nothing of finding nothing.
func (a *App) detectedList(k kit.Ctx, d *detailState, chosen func(), others func() bool) {
	cs := k.Colors()
	type shape int
	const (
		looking shape = iota
		failed
		silent
		none
		found
	)
	mui.DynamicOn(func() shape {
		detected := d.view.Get().Detected
		switch {
		case !detected.Has && detected.Err == nil:
			return looking
		case !detected.Has:
			return failed
		case len(detected.Value) == 0 && others():
			return silent
		case len(detected.Value) == 0:
			return none
		}
		return found
	}, func(now shape) {
		switch now {
		case looking:
			mui.Row().Style(s.Gap(gapM), s.Align(s.Center), s.Padding(gapS, gapL)).Children(func() {
				kit.LoadingIndicator(k, func() kit.LoadingSpec {
					return kit.LoadingSpec{ID: "detecting", Size: 32, Label: a.T("detectLoading")}
				})
				kit.Label(k, func() string { return a.T("detectLoading") }, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant).
					Style(s.Grow(1), s.Shrink(1))
			})
		case failed:
			kit.Label(k, func() string { return a.vfoxDetectError(d.view.Get().Detected.Err) }, kit.Type(kit.BodyMedium), cs.Error,
				kit.Breakable()).Style(s.Padding(gapS, gapL))
		case none:
			mui.Row().Style(s.Wrap(true), s.Gap(gapM), s.GapY(gapS), s.Align(s.Center), s.Padding(gapS, gapL)).Children(func() {
				kit.Label(k, func() string { return a.T("detectNone") }, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant)
				// The dialog that links one offers the folder with its actions.
				if chosen == nil {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID: "detect-folder", Kind: kit.TextButton, Icon: "folder", Label: a.T("detectChooseFolder"),
							Disabled: a.readOnly(d.model),
							OnClick:  func() { a.askLinkPath(d.name) },
						}
					})
				}
			})
		case found:
			kit.ListGroup(k, func() []kit.ListItemSpec {
				list := d.view.Get().Detected.Value
				items := make([]kit.ListItemSpec, len(list))
				for i, install := range list {
					subtitle := install.Path
					if install.Note != "" {
						subtitle += " · " + install.Note
					}
					// A row is keyed by the folder of its install: two installs may have one version.
					link := func() {
						if chosen != nil {
							chosen()
						}
						// The row stays while its folder is found, whatever the plugin says of it since.
						found := install
						if i := slices.IndexFunc(d.view.Peek().Detected.Value, func(each vfox.DetectedInstall) bool { return each.Path == install.Path }); i >= 0 {
							found = d.view.Peek().Detected.Value[i]
						}
						a.linkOne(d.model, detectedSDK(d.name, found))
					}
					// The whole row links, as its button does: no icon of its own, which every row would have.
					items[i] = kit.ListItemSpec{
						ID: "found:" + install.Path, Title: install.Version, Subtitle: subtitle, SubtitleLines: 4,
						Leading: func(func() kit.Color) { avatar(k, d.name, 40) }, Wrap: a.itemWraps(),
						OnClick: link, Unavailable: a.readOnly(d.model),
						Name: a.T("detectLink") + " " + install.Version + ", " + subtitle,
						Trailing: func() {
							kit.Button(k, func() kit.ButtonSpec {
								return kit.ButtonSpec{
									ID: "link:" + install.Path, Kind: kit.TonalButton, Icon: "link", Label: a.T("detectLink"),
									Disabled: a.readOnly(d.model), OnClick: link,
								}
							})
						},
					}
				}
				return items
			})
		}
	})
}

// detectedSDK is what the plugin that is added as name found.
func detectedSDK(name string, install vfox.DetectedInstall) foundSDK {
	return foundSDK{plugin: name, added: true, install: state.OutsideInstall{
		Version: install.Version, Name: install.Version, Path: install.Path, Sources: []string{installs.SourcePlugin},
		Detected: true, Note: install.Note,
	}}
}

// skippedList lists what the plugin finds and vfox leaves out, with why.
func (a *App) skippedList(k kit.Ctx, d *detailState) {
	skipped := func() []vfox.SkippedInstall { return d.view.Get().Skipped }
	mui.Show(func() bool { return len(skipped()) > 0 }, func() {
		kit.GroupHeader(k, func() string { return a.T("systemSkipped") }, nil)
		kit.ListGroup(k, func() []kit.ListItemSpec {
			list := skipped()
			items := make([]kit.ListItemSpec, len(list))
			for i, each := range list {
				items[i] = a.skippedItem(k, d.name, each)
			}
			return items
		})
	})
}

// askLinkExisting links an SDK that is on the machine already: one that the
// plugin finds, or the folder that the person chooses, which is all that there is
// for a plugin that cannot look.
func (a *App) askLinkExisting(d *detailState) {
	if d.model.Vfox.Availability() != state.VfoxReady || !d.controller.CanDetect() && len(mui.Untrack(func() []foundSDK { return a.otherInstalls(d) })) == 0 {
		a.askLinkPath(d.name)
		return
	}
	if d.controller.CanDetect() {
		d.controller.Detected.Load()
	}
	a.env.ShowDialog("link-existing", func(k kit.Ctx, closeDialog func()) kit.DialogSpec {
		others := func() []foundSDK { return a.otherInstalls(d) }
		em := a.mirror.env(d.model)
		return kit.DialogSpec{
			Icon: "link", TitleFunc: func() string { return a.T("linkExistingTitle", "name", d.name) }, MaxWidth: 560,
			Content: func() {
				// It lists what the places of the other tools hold, which may have gone since the page looked in them,
				// such as when another configuration of vfox answered as it opened.
				a.lookForOtherInstalls(d, func() bool { return em.vfox.Get().Availability == state.VfoxReady })
				mui.Show(func() bool { return d.view.Get().CanDetect }, func() {
					a.detectedList(k, d, closeDialog, func() bool { return len(others()) > 0 })
				})
				a.otherList(k, d, others, closeDialog)
				a.skippedList(k, d)
				// The folder of an install that the plugin did not find is the last of
				// the choices, where a window that is short scrolls to it.
				mui.Row().Style(s.Margin(gapM, 0, 0, 0)).Children(func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "choose-folder", Kind: kit.TextButton, Icon: "folder", Label: a.T("detectChooseFolder"), OnClick: func() {
							closeDialog()
							a.askLinkPath(d.name)
						}}
					})
				})
			},
			Actions: []func(){
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "cancel", Kind: kit.TextButton, Label: a.T("actionCancel"), OnClick: closeDialog}
					})
				},
			},
		}
	})
}

// facetChip is a chip of the row of the facets: the label of a group, a value of it, or the button that clears them.
type facetChip struct {
	group, value string
	label        bool
}

// facetRow shows the filter chips of the listed versions: the channels of Flutter,
// LTS and JavaFX, the architectures. A chip narrows the list; the chips of one
// group are alternatives, and the groups narrow each other.
func (a *App) facetRow(k kit.Ctx, d *detailState) {
	cs := k.Colors()
	controller := d.controller
	chips := func() []facetChip {
		var list []facetChip
		for _, group := range d.view.Get().Groups {
			list = append(list, facetChip{group: group.ID, label: true})
			for _, chip := range group.Chips {
				list = append(list, facetChip{group: group.ID, value: chip.Value})
			}
		}
		return list
	}
	groupLabel := func(id string) string {
		for _, group := range d.view.Get().Groups {
			if group.ID == id {
				return a.text(group.Label)
			}
		}
		return ""
	}
	mui.Show(func() bool { return len(d.view.Get().Groups) > 0 }, func() {
		mui.Row().Style(s.Wrap(true), s.Gap(gapS), s.GapY(gapS), s.Align(s.Center), s.Margin(0, gapXL, gapM, gapXL)).Children(func() {
			mui.For(chips, func(chip facetChip) facetChip { return chip }, func(chip facetChip) {
				if chip.label {
					kit.Label(k, func() string { return groupLabel(chip.group) }, kit.Type(kit.LabelLarge), cs.OnSurfaceVariant).
						Style(s.Margin(0, gapXS, 0, 0))
					return
				}
				kit.FilterChip(k, func() kit.ChipSpec {
					return kit.ChipSpec{
						ID: "facet:" + chip.group + ":" + chip.value, Label: chip.value, Selected: d.view.Get().Selection.Has(chip.group, chip.value),
						OnClick: func() { controller.ToggleFacet(chip.group, chip.value) },
					}
				})
			})
			mui.Show(func() bool { return !d.view.Get().Selection.Empty() }, func() {
				kit.Button(k, func() kit.ButtonSpec {
					return kit.ButtonSpec{
						ID: "clear-facets", Kind: kit.TextButton, Label: a.T("availableClearFilters"), OnClick: controller.ClearFacets,
					}
				})
			})
		})
	})
}

// chooseSearch lets the user choose what a search lists, such as the
// distribution of Java, from a list that a field filters; the popular choices
// come first.
func (a *App) chooseSearch(d *detailState) {
	controller := d.controller
	known, hasKnown := controller.Profile()
	search := known.Search
	if !hasKnown || search == nil {
		return
	}
	a.env.ShowDialog("choose-search", func(k kit.Ctx, closeDialog func()) kit.DialogSpec {
		query := mui.NewSignal("")
		visible := mui.NewMemoFunc(func() []profile.Choice {
			var visible []profile.Choice
			for _, choice := range search.Choices {
				if choice.Matches(query.Get()) {
					visible = append(visible, choice)
				}
			}
			return visible
		}, nil)
		values := func() []string {
			list := make([]string, 0, len(visible.Get()))
			for _, choice := range visible.Get() {
				list = append(list, choice.Value)
			}
			return list
		}
		return kit.DialogSpec{
			Icon: "registry", TitleFunc: func() string { return a.text(search.Label) }, MaxWidth: 560, Tall: true,
			Content: func() {
				kit.TextField(k, func() kit.TextFieldSpec {
					return kit.TextFieldSpec{
						ID: "query", Hint: a.T("searchChooseHint"), LeadingIcon: "search", Dense: true, AutoFocus: true, Text: query,
					}
				}).Style(s.Margin(0, 0, gapM, 0))
				mui.Show(func() bool { return len(visible.Get()) == 0 }, func() {
					kit.StatusMessage(k, func() kit.StatusSpec { return kit.StatusSpec{Icon: "notFound", Title: a.T("searchChooseEmpty")} }).
						Style(s.Grow(1))
				}, func() {
					// The choices are few: they are a column that scrolls, which is as wide as they are, and the dialog with it, as
					// with mygo 0.11. A List of mygo 1.0 gives what holds it no width of its own, and the dialog was at its least.
					mui.ScrollView().Style(s.Grow(1), s.Shrink(1)).Children(func() {
						mui.Column().Children(func() {
							mui.For(values, func(value string) string { return value }, func(value string) {
								choice := func() profile.Choice {
									for _, choice := range search.Choices {
										if choice.Value == value {
											return choice
										}
									}
									return profile.Choice{Value: value}
								}
								selected := func() bool { return value == d.view.Get().Search }
								kit.ListItem(k, func() kit.ListItemSpec {
									now := choice()
									details := []string{a.text(now.Maker), now.Value}
									if a.text(now.Maker) == "" {
										details = details[1:]
									}
									list := values()
									item := kit.ListItemSpec{
										ID: "choice:" + value, Title: a.text(now.Name), Subtitle: strings.Join(details, " · "),
										Position: kit.PositionOf(indexOf(list, value), len(list)), Selected: selected(),
										Leading: func(foreground func() kit.Color) {
											mui.Show(selected, func() { kit.Icon(k, "check", 24, foreground, 0) }, func() { kit.Gap(k, 24, 0) })
										},
										OnClick: func() {
											closeDialog()
											a.applySearch(d, value)
										},
									}
									if value == search.Default {
										item.Trailing = func() {
											kit.Tag(k, func() kit.TagSpec { return kit.TagSpec{Label: a.T("searchChoiceDefault")} })
										}
									}
									return item
								}).Style(s.Margin(0, 0, hairline, 0))
							})
						})
					})
				})
			},
			Actions: []func(){func() {
				kit.Button(k, func() kit.ButtonSpec {
					return kit.ButtonSpec{ID: "close", Kind: kit.TextButton, Label: a.T("actionClose"), OnClick: closeDialog}
				})
			}},
		}
	})
}

// applySearch makes the choice the search of the plugin, and lists it. The choice
// is kept in the settings, so it is the search of the plugin from now on.
func (a *App) applySearch(d *detailState, value string) {
	if err := d.controller.ChooseSearch(value); err != nil {
		a.notifyOf(d.model, a.describeError(err))
		return
	}
	a.settingsSaved()
	// The versions of another search are another list, which starts at its top.
	d.scroll.ScrollTo(0, 0)
	d.controller.Versions.EnsureLoaded()
}

// askInstallName installs a version by the name that the user types, which vfox
// resolves while it installs: `24` for the newest Node.js 24, `stable` for the
// release of a Flutter channel, `21-tem` for the newest Temurin 21. The names
// that the profile suggests are chips that fill the field.
func (a *App) askInstallName(name string, p profile.Profile, hasProfile bool, initial string) {
	model := a.model()
	a.env.ShowDialog("install-by-name", func(k kit.Ctx, closeDialog func()) kit.DialogSpec {
		cs := k.Colors()
		text, problem := mui.NewSignal(initial), mui.NewSignal("")
		useAfter := mui.NewSignal(false)
		// The name of a copy, which is asked for once its field is opened.
		asCopy, copyName, copyProblem := mui.NewSignal(false), mui.NewSignal(""), mui.NewSignal("")
		checking := mui.NewSignal(false)
		closed := false
		checkCopy := func() string { return a.copyNameProblem(model, name, strings.TrimSpace(copyName.Peek()), nil) }
		// queued closes the dialog once the installation is queued, and shows the tasks.
		queued := func() {
			closeDialog()
			a.navigate(destTasks)
		}
		submit := func() {
			spec := strings.TrimSpace(text.Peek())
			chosen := strings.TrimSpace(copyName.Peek())
			switch {
			case checking.Peek():
				return
			case spec == "":
				problem.Set(a.T("installNameRequired"))
			case strings.HasPrefix(spec, "-") || strings.ContainsAny(spec, " \t\r\n@"):
				problem.Set(a.T("installNameInvalid"))
			// A copy that is asked for is installed under its name or not at all, as on the phone.
			case asCopy.Peek() && chosen == "":
				copyProblem.Set(a.T("copyNameRequired"))
			case asCopy.Peek():
				if found := checkCopy(); found != "" {
					copyProblem.Set(found)
					return
				}
				checking.Set(true)
				a.installCopy(model, name, spec, chosen, useAfter.Peek(), func(found string) {
					switch {
					case closed:
					case found != "":
						checking.Set(false)
						copyProblem.Set(found)
					default:
						queued()
					}
				})
			default:
				var command vfox.VfoxCommand
				var err error
				if useAfter.Peek() {
					command, err = model.Cli.InstallWithOptions(name, spec, vfox.InstallOptions{Use: true})
				} else {
					command, err = model.Cli.Install(name, spec)
				}
				if err != nil {
					problem.Set(a.T("installNameInvalid"))
					return
				}
				closeDialog()
				if a.runIn(model, command, nil) {
					a.navigate(destTasks)
				}
			}
		}
		meaning := func() string {
			for _, shorthand := range p.Shorthands {
				if strings.TrimSpace(text.Get()) == shorthand.Name {
					return a.text(shorthand.Meaning)
				}
			}
			return ""
		}
		return kit.DialogSpec{
			OnClose: func() { closed = true },
			Icon:    "terminal", TitleFunc: func() string { return a.T("installNameTitle", "name", name) }, MaxWidth: 560,
			Content: func() {
				kit.TextField(k, func() kit.TextFieldSpec {
					guide := ""
					if hasProfile {
						guide = a.text(p.Guide)
					}
					return kit.TextFieldSpec{
						ID: "name", Label: a.T("installNameField"), Helper: guide, Error: problem.Get(),
						AutoFocus: true, Text: text, Monospace: true, OnSubmit: func(string) { submit() },
						OnChange: func(string) { problem.Set("") },
					}
				})
				if hasProfile && len(p.Shorthands) > 0 {
					kit.Label(k, func() string { return a.T("installNameExamples") }, kit.Type(kit.LabelLarge), cs.OnSurfaceVariant).
						Style(s.Margin(gapL, 0, gapS, 0))
					mui.Row().Style(s.Wrap(true), s.Gap(gapS), s.GapY(gapS)).Children(func() {
						for _, shorthand := range p.Shorthands {
							kit.FilterChip(k, func() kit.ChipSpec {
								return kit.ChipSpec{
									ID: "shorthand:" + shorthand.Name, Label: shorthand.Name, Selected: strings.TrimSpace(text.Get()) == shorthand.Name,
									OnClick: func() {
										text.Set(shorthand.Name)
										problem.Set("")
									},
								}
							})
						}
					})
					mui.Show(func() bool { return meaning() != "" }, func() {
						kit.Label(k, meaning, kit.Type(kit.BodyMedium), cs.OnSurface).Style(s.Margin(gapM, 0, 0, 0))
					})
				}
				a.switchRow(k, "use-after", func() string { return a.T("installUseAfter") }, useAfter.Get, func(on bool) { useAfter.Set(on) })
				mui.Row().Style(s.Margin(gapS, 0, 0, 0)).Children(func() {
					disclosure := kit.Button(k, func() kit.ButtonSpec {
						icon := "expandMore"
						if asCopy.Get() {
							icon = "expandLess"
						}
						return kit.ButtonSpec{ID: "as-copy", Kind: kit.TextButton, Icon: icon, Label: a.T("installNameAsCopy"), OnClick: func() {
							open := !asCopy.Peek()
							if spec := strings.TrimSpace(text.Peek()); open && copyName.Peek() == "" && spec != "" {
								copyName.Set(model.CopyName(name, spec))
							}
							asCopy.Set(open)
						}}
					})
					kit.Discloses(disclosure, asCopy.Get, nil)
				})
				mui.Show(asCopy.Get, func() {
					kit.TextField(k, func() kit.TextFieldSpec {
						return kit.TextFieldSpec{
							ID: "copy-name", Label: a.T("copyNameLabel"), Helper: a.T("copyNameHelp"), Error: copyProblem.Get(),
							Text: copyName, Monospace: true, OnSubmit: func(string) { submit() },
							OnChange: func(string) { copyProblem.Set(checkCopy()) },
						}
					})
				})
			},
			Actions: []func(){
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "cancel", Kind: kit.TextButton, Label: a.T("actionCancel"), OnClick: closeDialog}
					})
				},
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID: "confirm", Kind: kit.FilledButton, Icon: "install", Label: a.T("versionInstall"), Disabled: checking.Get(), OnClick: submit,
						}
					})
				},
			},
		}
	})
}

// switchRow is a switch of a dialog with its label in front of it: the label is the text of the row, and
// names the switch for assistive technology.
func (a *App) switchRow(k kit.Ctx, id string, label func() string, on func() bool, change func(bool)) {
	cs := k.Colors()
	mui.Row().Style(s.Align(s.Center), s.Gap(gapM), s.Margin(gapL, 0, 0, 0)).Children(func() {
		kit.Label(k, label, kit.Type(kit.BodyLarge), cs.OnSurface).Style(s.Grow(1))
		kit.Switch(k, func() kit.SwitchSpec { return kit.SwitchSpec{ID: id, On: on(), Label: label(), OnChange: change} })
	})
}

// askLinkPath links the SDK already on the machine at a directory the user
// names, as the version they name.
func (a *App) askLinkPath(name string) { a.askLink(a.model(), name, "", "", "") }

// askLink is askLinkPath in the environment of model, starting with a version and
// a directory, and with what keeps them from being linked.
func (a *App) askLink(model *state.EnvModel, name, version, path, problem string) {
	a.env.ShowDialog("link-manual", func(k kit.Ctx, closeDialog func()) kit.DialogSpec {
		versionText, pathText := mui.NewSignal(version), mui.NewSignal(path)
		force := mui.NewSignal(false)
		versionProblem, pathProblem := mui.NewSignal(problem), mui.NewSignal("")
		// checking says that vfox is asked about the name, and closed that the dialog
		// is gone, so that what it answers comes too late.
		checking := mui.NewSignal(false)
		closed := false
		submit := func() {
			if checking.Peek() {
				return
			}
			versionProblem.Set("")
			pathProblem.Set("")
			trimmedVersion, trimmedPath := strings.TrimSpace(versionText.Peek()), strings.TrimSpace(pathText.Peek())
			if trimmedVersion == "" || strings.HasPrefix(trimmedVersion, "-") || strings.ContainsAny(trimmedVersion, " \t\r\n@") {
				versionProblem.Set(a.T("installNameInvalid"))
			}
			if trimmedPath == "" {
				pathProblem.Set(a.T("linkPathRequired"))
			}
			if versionProblem.Peek() != "" || pathProblem.Peek() != "" {
				return
			}
			if model.Vfox.Availability() == state.VfoxOutdated {
				a.notifyOf(model, a.T("environmentReadOnly"))
				return
			}
			// vfox is asked whether the name can be linked, in the background.
			checking.Set(true)
			replace := force.Peek()
			go func() {
				_, err := model.Link(name, trimmedVersion, trimmedPath, replace)
				a.post(func() {
					if closed {
						return
					}
					checking.Set(false)
					var linkProblem *state.LinkNameError
					switch {
					case errors.As(err, &linkProblem):
						versionProblem.Set(a.linkProblem(linkProblem))
					case err != nil:
						versionProblem.Set(a.describeError(err))
					default:
						closeDialog()
						a.navigate(destTasks)
					}
				})
			}()
		}
		return kit.DialogSpec{
			OnClose: func() { closed = true },
			Icon:    "link", TitleFunc: func() string { return a.T("linkPathTitle", "name", name) }, MaxWidth: 560,
			Content: func() {
				kit.TextField(k, func() kit.TextFieldSpec {
					return kit.TextFieldSpec{
						ID: "version", Label: a.T("linkVersionField"), Hint: a.T("linkVersionHint"), Error: versionProblem.Get(),
						AutoFocus: true, Text: versionText, Monospace: true, OnSubmit: func(string) { submit() },
						OnChange: func(string) { versionProblem.Set("") },
					}
				})
				// The button that browses is beside the field, as in the other dialogs that ask for a directory, and under it where the
				// room is short: a label that rests in a field has the room of the field, and not what a button at its end leaves.
				mui.Row().Style(s.Wrap(true), s.Gap(gapS), s.Align(s.Start), s.Margin(gapM, 0, 0, 0)).Children(func() {
					kit.TextField(k, func() kit.TextFieldSpec {
						return kit.TextFieldSpec{
							ID: "path", Label: a.T("linkPathField"), Helper: a.T("linkPathHelp"), Error: pathProblem.Get(),
							Text: pathText, Monospace: true, OnSubmit: func(string) { submit() },
							OnChange: func(string) { pathProblem.Set("") },
						}
					}).Style(s.Grow(1), s.Shrink(1), s.Basis(func() float32 { return scaled(k, 200) }))
					if !canBrowse(model) {
						return
					}
					a.browseButton(k, func() {
						a.choosePath(model, chooseOptions{Title: a.T("linkPathField"), Initial: strings.TrimSpace(pathText.Peek()), Directory: true},
							func(picked string) {
								pathText.Set(picked)
								pathProblem.Set("")
							},
							func() { pathProblem.Set(a.T("environmentPathHidden", "name", a.modelName(model))) })
					}).Style(s.Margin(gapS, 0, 0, 0))
				})
				a.switchRow(k, "force", func() string { return a.T("linkForce") }, force.Get, func(on bool) { force.Set(on) })
			},
			Actions: []func(){
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "cancel", Kind: kit.TextButton, Label: a.T("actionCancel"), OnClick: closeDialog}
					})
				},
				func() {
					mui.Show(checking, func() {
						kit.LoadingIndicator(k, func() kit.LoadingSpec {
							return kit.LoadingSpec{ID: "linking", Size: 40, Label: a.T("loading")}
						})
					}, func() {
						kit.Button(k, func() kit.ButtonSpec {
							return kit.ButtonSpec{ID: "confirm", Kind: kit.FilledButton, Icon: "link", Label: a.T("linkConfirm"), OnClick: submit}
						})
					})
				},
			},
		}
	})
}

// optionsBody is the tab of what is particular to a plugin: how its version names
// work, the environment variables that it reads, the version files that vfox reads
// through it, the names that it takes besides the listed versions, notes and
// documentation. It is made again where the profile changes, as the files of the plugin are read.
func (a *App) optionsBody(k kit.Ctx, d *detailState) {
	mui.Column().Style(s.Padding(0, gapXL, gapXXL, gapXL)).Children(func() {
		mui.DynamicOn(func() any { return d.view.Get().Effective }, func(any) {
			p := mui.Untrack(func() profile.Profile { return d.view.Get().Effective })
			a.pluginLine(k, d)
			a.variablesSection(k, d.model, p)
			a.legacySection(k, d.model, p)
			// A vfox that is too old lists no aliases: they show where they were listed.
			mui.Show(func() bool { return !a.readOnly(d.model) || d.view.Get().Aliases.Has }, func() {
				mui.Column().Children(func() { a.aliasSection(k, d) })
			})
			a.tipsSection(k, p)
			a.docsSection(k, p)
		})
	})
}

// pluginLine is the version of the plugin, at the head of its options, which is where a person who wants it looks.
func (a *App) pluginLine(k kit.Ctx, d *detailState) {
	version := func() string {
		if r := d.view.Get().Info; r.Has {
			return r.Value.Version
		}
		return ""
	}
	mui.Show(func() bool { return version() != "" }, func() {
		kit.ListGroup(k, func() []kit.ListItemSpec {
			return []kit.ListItemSpec{{ID: "plugin-version", Title: a.T("sdkPluginVersion", "version", version()), Leading: icon(k, "plugins")}}
		}).Style(s.Margin(gapM, 0, 0, 0))
	})
}

func (a *App) variablesSection(k kit.Ctx, model *state.EnvModel, p profile.Profile) {
	if len(p.Variables) == 0 {
		return
	}
	kit.GroupHeader(k, func() string { return a.T("optionsVariables") }, nil)
	kit.ListGroup(k, func() []kit.ListItemSpec {
		var items []kit.ListItemSpec
		for _, variable := range p.Variables {
			items = append(items, a.variableItem(k, model, p, variable))
		}
		return items
	})
}

// pluginVariable is the value of an environment variable of the environment of model, which a binding follows.
func (a *App) pluginVariable(model *state.EnvModel, key string) string {
	return a.mirror.settings.Get().Environment(model.ID()).ExtraEnvironment[key]
}

// variableItem is an environment variable of a plugin: a switch for one that is
// on or off, and otherwise a button that changes it. A binding makes it.
func (a *App) variableItem(k kit.Ctx, model *state.EnvModel, p profile.Profile, variable profile.Variable) kit.ListItemSpec {
	item := kit.ListItemSpec{
		ID: "variable:" + variable.Key,
		TitleWidget: func(foreground func() kit.Color) {
			titleWithTags(k, func() string { return a.text(variable.Label) }, kit.Type(kit.BodyLarge), foreground, func() []kit.TagSpec {
				if variable.Advanced {
					return []kit.TagSpec{{Label: a.T("optionsVariableAdvanced")}}
				}
				return nil
			})
		},
		Name: a.text(variable.Label),
		SubtitleWidget: func(secondary func() kit.Color) {
			mui.Column().Style(s.Align(s.Start)).Children(func() {
				// The name of the variable is one word that has no space to break at, and the value is a few words or an address:
				// both break where the room ends, at the size of the text of the system.
				kit.Label(k, variable.Key, kit.Type(kit.BodyMedium), secondary, kit.Breakable())
				// A variable that is not set shows no value: the default is what is there when the line is not.
				mui.Show(func() bool { return a.pluginVariable(model, variable.Key) != "" }, func() {
					kit.Label(k, func() string {
						value := a.pluginVariable(model, variable.Key)
						if preset, ok := variable.PresetFor(value); ok {
							return a.text(preset.Name) + " · " + value
						}
						return value
					}, kit.Type(kit.BodyMedium), secondary, kit.Lines(2), kit.Breakable())
				})
			})
		},
		Trailing: func() {
			kit.IconButton(k, func() kit.IconButtonSpec {
				// Every variable has the button: the name says which one it changes.
				tooltip := a.T("optionsVariableChange")
				return kit.IconButtonSpec{
					ID: "change:" + variable.Key, Icon: "edit", Tooltip: tooltip, Name: tooltip + " " + a.text(variable.Label),
					OnClick: func() { a.askVariable(model, p, variable) },
				}
			})
		},
	}
	if variable.Kind == profile.VariableToggle {
		on := func() bool { return a.pluginVariable(model, variable.Key) == variable.On }
		toggle := func() {
			next := variable.On
			if mui.Untrack(on) {
				next = variable.Off
			}
			a.setVariable(model, p, variable, next)
		}
		// A switch is narrow: it stays at the end of the item.
		item.Wrap = false
		item.Trailing = func() {
			kit.Switch(k, func() kit.SwitchSpec {
				return kit.SwitchSpec{ID: "toggle:" + variable.Key, On: on(), Label: a.text(variable.Label), OnChange: func(bool) { toggle() }}
			})
		}
		item.OnClick = toggle
	}
	return item
}

// setVariable sets a variable of a plugin to a value that it takes, after a
// question for a value from a profile that the application does not ship.
func (a *App) setVariable(model *state.EnvModel, p profile.Profile, variable profile.Variable, value string) {
	apply := func() {
		if err := model.SetPluginVariable(p, variable.Key, value); err != nil {
			a.notifyOf(model, a.describeError(err))
			return
		}
		// The variable is set either way; whether its file holds it is the other half.
		if a.settingsSaved() {
			a.notify(a.T("settingsSaved"))
		}
	}
	if !variable.NeedsConfirmation(value) {
		apply()
		return
	}
	a.confirm("variable-confirm", confirmation{
		Title: a.says("variableConfirmTitle"), Icon: "warning",
		Body:         a.says("variableConfirmBody", "key", variable.Key, "value", strings.TrimSpace(value)),
		ConfirmLabel: a.says("variableConfirmAction"), OnConfirm: apply,
	})
}

// askVariable sets an environment variable that the plugin reads: a mirror
// address or a text that is typed or picked from the ones that were checked, or
// one of the values of a choice.
func (a *App) askVariable(model *state.EnvModel, p profile.Profile, variable profile.Variable) {
	initial := model.PluginVariable(variable.Key)
	a.env.ShowDialog("variable", func(k kit.Ctx, closeDialog func()) kit.DialogSpec {
		cs := k.Colors()
		text, problem := mui.NewSignal(initial), mui.NewSignal("")
		submit := func() {
			var invalid *profile.ValueError
			switch err := variable.Validate(text.Peek()); {
			case errors.As(err, &invalid) && invalid.Reason == profile.ReasonChoice:
				problem.Set(a.T("variableInvalidChoice"))
			case errors.As(err, &invalid) && invalid.Reason == profile.ReasonText:
				problem.Set(a.T("variableInvalidText"))
			case err != nil:
				problem.Set(a.T("variableInvalidAddress"))
			default:
				closeDialog()
				a.setVariable(model, p, variable, text.Peek())
			}
		}
		return kit.DialogSpec{
			Icon: "install", TitleFunc: func() string { return a.text(variable.Label) }, MaxWidth: 560,
			Content: func() {
				kit.Label(k, func() string { return a.text(variable.Help) }, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant)
				kit.Label(k, variable.Key, kit.Type(kit.LabelMedium), cs.OnSurfaceVariant, kit.Monospace()).Style(s.Margin(gapS, 0, 0, 0))
				if variable.Kind == profile.VariableURL || variable.Kind == profile.VariableText {
					kit.TextField(k, func() kit.TextFieldSpec {
						label := a.T("variableAddress")
						if variable.Kind == profile.VariableText {
							label = a.T("variableValue")
						}
						return kit.TextFieldSpec{
							ID: "value", Label: label, Hint: variable.Example, Error: problem.Get(), AutoFocus: true, Text: text,
							Monospace: true, OnSubmit: func(string) { submit() }, OnChange: func(string) { problem.Set("") },
						}
					}).Style(s.Margin(gapL, 0, 0, 0))
				} else {
					mui.Show(func() bool { return problem.Get() != "" }, func() {
						kit.Label(k, problem, kit.Type(kit.BodySmall), cs.Error).Style(s.Margin(gapS, 0, 0, 0))
					})
				}
				kit.Label(k, func() string { return a.T("variablePresets") }, kit.Type(kit.LabelLarge), cs.OnSurfaceVariant).
					Style(s.Margin(gapL, 0, gapS, 0))
				mui.Row().Style(s.Wrap(true), s.Gap(gapS), s.GapY(gapS)).Children(func() {
					kit.FilterChip(k, func() kit.ChipSpec {
						return kit.ChipSpec{
							ID: "preset:default", Label: a.T("variableDefaultOption"), Selected: strings.TrimSpace(text.Get()) == "",
							OnClick: func() {
								text.Set("")
								problem.Set("")
							},
						}
					})
					for _, preset := range variable.Presets {
						kit.FilterChip(k, func() kit.ChipSpec {
							return kit.ChipSpec{
								ID: "preset:" + preset.Value, Label: a.text(preset.Name), Selected: strings.TrimSpace(text.Get()) == preset.Value,
								OnClick: func() {
									text.Set(preset.Value)
									problem.Set("")
								},
							}
						})
					}
				})
			},
			Actions: []func(){
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "cancel", Kind: kit.TextButton, Label: a.T("actionCancel"), OnClick: closeDialog}
					})
				},
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "confirm", Kind: kit.FilledButton, Label: a.T("actionSave"), OnClick: submit}
					})
				},
			},
		}
	})
}

func (a *App) legacySection(k kit.Ctx, model *state.EnvModel, p profile.Profile) {
	if len(p.LegacyFiles) == 0 {
		return
	}
	config := a.mirror.env(model).config
	model.VfoxConfig.EnsureLoaded()
	mui.Show(func() bool { return config.Get().Has }, func() {
		kit.GroupHeader(k, func() string { return a.T("optionsLegacy") }, nil)
		kit.ListGroup(k, func() []kit.ListItemSpec {
			enable := a.configSwitch(k, model, keyLegacyEnable, "", a.says("configLegacyEnable"))
			enable.Leading, enable.Wrap = nil, a.itemWraps()
			enable.SubtitleWidget = func(func() kit.Color) {
				mui.Row().Style(s.Wrap(true), s.Gap(gapS), s.GapY(gapS), s.Margin(gapS, 0, 0, 0)).Children(func() {
					for _, file := range p.LegacyFiles {
						kit.Tag(k, kit.TagSpec{Label: file})
					}
				})
			}
			items := []kit.ListItemSpec{enable}
			if p.LegacyStrategy {
				// The choice has no meaning while the files are not read: it is not offered.
				strategy := a.configChoiceUnless(k, model, keyLegacyStrategy, "", a.T("configLegacyStrategy"), a.strategyChoices,
					func() bool { return !a.configOn(model, keyLegacyEnable) })
				strategy.Leading = nil
				items = append(items, strategy)
			}
			return items
		})
	})
}

// aliasSection lists the names of the versions of the plugin. A plugin that has none has no section: a name is made from the menu
// of a version, which is where it belongs.
func (a *App) aliasSection(k kit.Ctx, d *detailState) {
	aliases := func() resource[[]vfox.VersionAlias] { return d.view.Get().Aliases }
	mui.Watch(func() bool { r := aliases(); return !r.Has && r.Err == nil }, func(load, _ bool) {
		if load {
			d.controller.Aliases.EnsureLoaded()
		}
	})
	named := func() int {
		n := 0
		for _, alias := range aliases().Value {
			if alias.Sdk == d.name {
				n++
			}
		}
		return n
	}
	mui.Show(func() bool { return !aliases().Has || named() > 0 }, func() {
		a.aliasList(k, d, aliases)
	})
}

// aliasList is the group of the names that the plugin has, with its loading or its failure.
func (a *App) aliasList(k kit.Ctx, d *detailState, aliases func() resource[[]vfox.VersionAlias]) {
	kit.GroupHeader(k, func() string { return a.T("aliasTitle") }, nil)
	mui.Show(func() bool { return !aliases().Has }, func() {
		mui.Column().Style(s.Height(120)).Children(func() {
			a.loadingOrError(k, func() string { return a.T("settingsVfoxConfigError") }, func() error { return aliases().Err },
				func() { d.controller.Aliases.Load() })
		})
	}, func() {
		items := func() []kit.ListItemSpec {
			var items []kit.ListItemSpec
			for _, alias := range aliases().Value {
				if alias.Sdk != d.name {
					continue
				}
				items = append(items, kit.ListItemSpec{
					ID: "alias:" + alias.Alias, Title: alias.Alias, Subtitle: alias.Target,
					Trailing: func() {
						kit.IconButton(k, func() kit.IconButtonSpec {
							tooltip := a.T("aliasUnset")
							return kit.IconButtonSpec{
								ID: "unset:" + alias.Alias, Icon: "close", Tooltip: tooltip, Name: tooltip + " " + alias.Alias,
								Disabled: a.readOnly(d.model),
								OnClick: func() {
									model, name, was, target := d.model, d.name, alias.Alias, alias.Target
									if _, version, ok := strings.Cut(target, "@"); ok {
										target = version
									}
									command, err := model.Cli.AliasUnset(name, was)
									a.runUndoably(model, command, err, a.T("aliasRemoved", "alias", was), target, a.T("undoItemAlias", "name", name, "alias", was), aliasTarget(model, name, was))
								},
							}
						})
					},
				})
			}
			return items
		}
		mui.Show(func() bool { return len(items()) > 0 }, func() { kit.ListGroup(k, items) })
		mui.Row().Style(s.Margin(gapM, 0, 0, gapL)).Children(func() {
			kit.IconButton(k, func() kit.IconButtonSpec {
				return kit.IconButtonSpec{
					ID: "alias-set", Icon: "add", Tooltip: a.T("aliasSet"), Disabled: a.readOnly(d.model),
					OnClick: func() { a.askAliasSet(d) },
				}
			})
			kit.IconButton(k, func() kit.IconButtonSpec {
				return kit.IconButtonSpec{
					ID: "alias-refresh", Icon: "refresh", Tooltip: a.T("actionRefresh"),
					OnClick: func() { d.controller.Aliases.Load() },
				}
			})
		})
	})
}

func (a *App) askAliasSet(d *detailState) {
	a.askAliasSetFor(d, "")
}

func (a *App) askAliasSetFor(d *detailState, initialVersion string) {
	version := initialVersion
	if version == "" {
		if sdk, ok := d.model.InstalledSdk(d.name); ok && len(sdk.Versions) > 0 {
			if sdk.HasCurrent {
				version = sdk.Current
			} else {
				version = sdk.Versions[0]
			}
		}
	}
	a.env.ShowDialog("alias-set", func(k kit.Ctx, closeDialog func()) kit.DialogSpec {
		aliasText, versionText := mui.NewSignal(""), mui.NewSignal(version)
		aliasProblem, versionProblem := mui.NewSignal(""), mui.NewSignal("")
		submit := func() {
			aliasProblem.Set("")
			versionProblem.Set("")
			trimmedAlias, trimmedVersion := strings.TrimSpace(aliasText.Peek()), strings.TrimSpace(versionText.Peek())
			if trimmedAlias == "" || strings.HasPrefix(trimmedAlias, "-") || strings.ContainsAny(trimmedAlias, " \t\r\n@") {
				aliasProblem.Set(a.T("installNameInvalid"))
			}
			// A version that is a path is refused here, under its field, rather than by the command under that of the alias.
			if !vfox.IsValidVersion(trimmedVersion) {
				versionProblem.Set(a.T("installNameInvalid"))
			}
			if aliasProblem.Peek() != "" || versionProblem.Peek() != "" {
				return
			}
			command, err := d.model.Cli.AliasSet(d.name, trimmedAlias, trimmedVersion)
			if err != nil {
				aliasProblem.Set(a.T("installNameInvalid"))
				return
			}
			closeDialog()
			a.runIn(d.model, command, nil)
		}
		return kit.DialogSpec{
			Icon: "alias", TitleFunc: func() string { return a.T("aliasDialogTitle", "name", d.name) }, MaxWidth: 560,
			Content: func() {
				kit.TextField(k, func() kit.TextFieldSpec {
					return kit.TextFieldSpec{
						ID: "alias", Label: a.T("aliasField"), Hint: a.T("aliasHint"), Error: aliasProblem.Get(),
						AutoFocus: true, Text: aliasText, Monospace: true, OnSubmit: func(string) { submit() },
						OnChange: func(string) { aliasProblem.Set("") },
					}
				})
				kit.TextField(k, func() kit.TextFieldSpec {
					return kit.TextFieldSpec{
						ID: "version", Label: a.T("linkVersionField"), Hint: a.T("linkVersionHint"), Error: versionProblem.Get(),
						Text: versionText, Monospace: true, OnSubmit: func(string) { submit() },
						OnChange: func(string) { versionProblem.Set("") },
					}
				}).Style(s.Margin(gapM, 0, 0, 0))
			},
			Actions: []func(){
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "cancel", Kind: kit.TextButton, Label: a.T("actionCancel"), OnClick: closeDialog}
					})
				},
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "confirm", Kind: kit.FilledButton, Icon: "add", Label: a.T("aliasConfirm"), OnClick: submit}
					})
				},
			},
		}
	})
}

func (a *App) tipsSection(k kit.Ctx, p profile.Profile) {
	if len(p.Tips) == 0 {
		return
	}
	kit.GroupHeader(k, func() string { return a.T("optionsTips") }, nil)
	kit.ListGroup(k, func() []kit.ListItemSpec {
		var items []kit.ListItemSpec
		for i, tip := range p.Tips {
			items = append(items, kit.ListItemSpec{
				ID: fmt.Sprintf("tip:%d", i),
				TitleWidget: func(foreground func() kit.Color) {
					kit.Label(k, func() string { return a.text(tip) }, kit.Type(kit.BodyMedium), foreground)
				},
			})
		}
		return items
	})
}

func (a *App) docsSection(k kit.Ctx, p profile.Profile) {
	if len(p.Docs) == 0 {
		return
	}
	kit.GroupHeader(k, func() string { return a.T("optionsDocs") }, nil)
	// The links are chips that open the page, in a row that goes on to the next line where it has no room.
	mui.Row().Style(s.Wrap(true), s.Gap(gapS), s.GapY(gapS), s.Margin(0, gapL)).Children(func() {
		// A link is keyed by its place, as two links may go to one address.
		for i, link := range p.Docs {
			address := a.text(link.URL)
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{
					ID: fmt.Sprintf("doc:%d", i), Kind: kit.OutlinedButton, Icon: "openInNew", Label: a.text(link.Title),
					OnClick: func() { a.openURL(address) },
				}
			})
		}
	})
}
