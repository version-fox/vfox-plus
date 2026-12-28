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

// The shells of the environment on the overview, with whether vfox is activated
// in each, how a person activates it, the activation that the application writes
// once they ask for it, and those that the environment lacks, with where to get
// them (docs/en/dev/ui-spec.md#overview).

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/shells"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// terminalsSection lists the shells of the environment of model, and offers those
// that it lacks.
func (a *App) terminalsSection(k kit.Ctx, model *state.EnvModel) {
	cs := k.Colors()
	found := a.mirror.env(model).shells
	// The shells are looked for the first time that the overview shows them.
	mui.Watch(func() bool {
		r := found.Get()
		return !r.Has && r.Err == nil && !r.Loading
	}, func(load, _ bool) {
		if load {
			model.Shells.EnsureLoaded()
		}
	})
	// What the section shows is made again where what it is changes: loading, failed, none, or the shells.
	type shape int
	const (
		loading shape = iota
		failed
		none
		listed
	)
	mui.Column().Key("terminals").Children(func() {
		kit.SectionHeader(k, func() string { return a.T("shellsTitle") }, func() {
			a.refreshButton(k, "shells-refresh", func() bool { return found.Get().Loading }, func() { model.Shells.Load() })
		})
		mui.DynamicOn(func() shape {
			r := found.Get()
			switch {
			case !r.Has && r.Err != nil:
				return failed
			case !r.Has:
				return loading
			case len(r.Value.Shells) == 0:
				return none
			}
			return listed
		}, func(now shape) {
			switch now {
			case failed:
				kit.ListGroup(k, func() []kit.ListItemSpec {
					return []kit.ListItemSpec{{
						ID: "shells-error", Title: a.T("shellsError"), Subtitle: a.errorText(found.Get().Err), SubtitleLines: 3,
						Leading: icon(k, "terminal"),
						Trailing: func() {
							kit.Button(k, func() kit.ButtonSpec {
								return kit.ButtonSpec{ID: "shells-retry", Kind: kit.TonalButton, Label: a.T("actionRetry"), OnClick: func() { model.Shells.Load() }}
							})
						},
					}}
				})
			case loading:
				kit.ListGroup(k, func() []kit.ListItemSpec {
					return []kit.ListItemSpec{{
						ID: "shells-loading", Title: a.T("shellsLoading"), Leading: icon(k, "terminal"),
						Trailing: func() {
							kit.LoadingIndicator(k, func() kit.LoadingSpec {
								return kit.LoadingSpec{ID: "shells-loading", Size: 24, Label: a.T("shellsLoading")}
							})
						},
					}}
				})
			case none:
				kit.Label(k, func() string { return a.T("shellsNone") }, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant).
					Style(s.Margin(0, gapL))
			default:
				a.terminalList(k, model)
			}
		})
		offers := func() []shells.Offer { return found.Get().Value.Available }
		mui.Show(func() bool { return len(offers()) > 0 }, func() { a.moreShells(k, offers) })
	})
}

// moreShells is the part after the shells of the environment that offers those that
// vfox works with and that it lacks, folded away until a person opens it.
func (a *App) moreShells(k kit.Ctx, offers func() []shells.Offer) {
	cs := k.Colors()
	open := a.pages.moreShells
	turn := k.Animate(func() float32 { return kit.Flag(open.Get()) }, kit.FastSpatial)
	toggle := func() { open.Set(!open.Peek()) }
	listed := func() string {
		names := make([]string, 0, len(offers()))
		for _, offer := range offers() {
			names = append(names, offer.Name)
		}
		return strings.Join(names, ", ")
	}
	mui.Column().Key("more-shells").Style(s.Margin(gapS, 0, 0, 0)).Children(func() {
		kit.ListItem(k, func() kit.ListItemSpec {
			position := kit.PosSingle
			if open.Get() {
				position = kit.PosFirst
			}
			return kit.ListItemSpec{
				ID: "more", Title: a.T("shellsMore"), Name: a.T("shellsMore") + ", " + listed(), Subtitle: listed(), SubtitleLines: 3,
				Position: position, OnClick: toggle,
				Leading: func(func() kit.Color) {
					kit.Shape(k, shapes.ShapeCookie9, 40, cs.SecondaryContainer, func() {
						kit.Icon(k, "install", 22, cs.OnSecondaryContainer, 0)
					})
				},
				Trailing: func() {
					kit.Discloses(kit.IconButton(k, func() kit.IconButtonSpec {
						return kit.IconButtonSpec{
							ID: "more-toggle", Icon: "expandMore", Tooltip: a.T("shellsMore"), Rotation: 180 * turn.Get(), Selected: open.Get(),
							OnClick: toggle,
						}
					}), open.Get, nil)
				},
			}
		})
		kit.Collapsible(k, "offers", open, func() {
			ids := func() []string {
				list := make([]string, 0, len(offers()))
				for _, offer := range offers() {
					list = append(list, string(offer.ID))
				}
				return list
			}
			mui.Column().Style(s.Gap(hairline), s.Margin(hairline, 0, 0, 0)).Children(func() {
				mui.For(ids, func(id string) string { return id }, func(id string) {
					offer := func() shells.Offer {
						for _, offer := range offers() {
							if string(offer.ID) == id {
								return offer
							}
						}
						return shells.Offer{}
					}
					a.offerItem(k, offer, func() kit.Position {
						list := ids()
						return kit.PositionOf(indexOf(list, id)+1, len(list)+1)
					})
				})
			})
		})
	})
}

// offerItem is a shell that the environment lacks: what to know of it, the button
// that opens its official page, and the commands that install it, each with the
// button that copies it.
func (a *App) offerItem(k kit.Ctx, offer func() shells.Offer, position func() kit.Position) {
	id := string(mui.Untrack(offer).ID)
	kit.ListItem(k, func() kit.ListItemSpec {
		now := offer()
		item := kit.ListItemSpec{
			ID: "offer:" + id, Title: now.Name, Subtitle: a.offerLine(now), SubtitleLines: 3, Position: position(),
			Wrap:    !a.wideItems(),
			Leading: func(func() kit.Color) { avatar(k, mui.Untrack(offer).Name, 40) },
			Trailing: func() {
				kit.Button(k, func() kit.ButtonSpec {
					return kit.ButtonSpec{
						ID: "download:" + id, Kind: kit.TonalButton, Icon: "openInNew", Label: a.T("shellDownload"),
						OnClick: func() { a.openURL(offer().URL) },
					}
				})
			},
		}
		if len(now.Commands) > 0 {
			item.Below = func() {
				mui.For(func() []string { return offer().Commands }, func(command string) string { return command }, func(command string) {
					a.commandCard(k, "command"+itoa(slices.Index(mui.Untrack(offer).Commands, command)), command)
				})
			}
		}
		return item
	})
}

// offerLine says what a person should know of a shell that the environment lacks,
// before they get it.
func (a *App) offerLine(offer shells.Offer) string {
	var said []string
	switch offer.ID {
	case shells.OfferGitBash:
		said = append(said, a.T("shellOfferGitBash"))
	case shells.OfferClink:
		said = append(said, a.T("shellOfferClink"))
	}
	for _, note := range offer.Notes {
		said = append(said, a.shellNote(note))
	}
	return strings.Join(said, " · ")
}

// shellEntry is a row of the list of the shells: a shell, or how it is activated under it.
type shellEntry struct {
	id     string
	detail bool
}

// terminalList is the segmented list of the shells, each with what it takes to
// activate vfox in it once it is opened.
func (a *App) terminalList(k kit.Ctx, model *state.EnvModel) {
	found := a.mirror.env(model).shells
	entries := mui.NewMemoFunc(func() []shellEntry {
		var rows []shellEntry
		for _, sh := range found.Get().Value.Shells {
			rows = append(rows, shellEntry{id: sh.ID})
			if a.pages.openShell.Get() == sh.ID && sh.Family != shells.FamilyWSL {
				rows = append(rows, shellEntry{id: sh.ID, detail: true})
			}
		}
		return rows
	}, slices.Equal)
	position := func(entry shellEntry) kit.Position {
		rows := entries.Get()
		return kit.PositionOf(slices.Index(rows, entry), len(rows))
	}
	mui.Column().Style(s.Gap(hairline)).Children(func() {
		mui.For(entries, func(entry shellEntry) shellEntry { return entry }, func(entry shellEntry) {
			shell := func() shells.Shell {
				for _, sh := range found.Get().Value.Shells {
					if sh.ID == entry.id {
						return sh
					}
				}
				return shells.Shell{ID: entry.id}
			}
			if entry.detail {
				a.terminalDetail(k, shell, func() bool { rows := entries.Get(); return rows[len(rows)-1] == entry })
				return
			}
			a.terminalItem(k, model, shell, func() kit.Position { return position(entry) })
		})
	})
}

// shellName is what a shell is called in the interface.
func (a *App) shellName(s shells.Shell) string {
	switch s.Family {
	case shells.FamilyCommandPrompt:
		return a.T("shellCommandPrompt")
	case shells.FamilyWSL:
		return s.Name + " (WSL)"
	}
	return s.Name
}

// shellState says whether vfox is activated in a shell.
func (a *App) shellState(s shells.Shell) string {
	switch {
	case s.Family == shells.FamilyWSL && s.State == shells.StateUnknown:
		return a.T("shellStateWsl")
	case s.State == shells.StateActive:
		return a.T("shellStateActive")
	case s.State == shells.StateInactive:
		return a.T("shellStateInactive")
	case s.State == shells.StateNotNeeded:
		return a.T("shellStateNotNeeded")
	case s.State == shells.StateNotRunning:
		return a.T("shellStateNotRunning")
	}
	return a.T("shellStateUnknown")
}

// terminalItem is a shell: whether vfox is activated in it under its name, and at
// its end what activates it, or a mark that it is. A press shows how it is
// activated, with where it is and what keeps it from it, and for a distribution of
// WSL opens it.
func (a *App) terminalItem(k kit.Ctx, model *state.EnvModel, shell func() shells.Shell, position func() kit.Position) {
	cs := k.Colors()
	first := mui.Untrack(shell)
	id := first.ID
	name := func() string {
		sh := shell()
		name := a.shellName(sh)
		if sh.Version != "" {
			name += " " + sh.Version
		}
		return name
	}
	tags := func() []kit.TagSpec {
		sh := shell()
		var tags []kit.TagSpec
		if sh.Default {
			tags = append(tags, kit.TagSpec{Label: a.T("shellDefault")})
		}
		if sh.Blocked() {
			tags = append(tags, kit.TagSpec{Label: a.T("shellNeedsStep"), Icon: "warning"})
		}
		return tags
	}
	open := a.pages.openShell
	toggle := func() {
		if open.Peek() == id {
			open.Set("")
		} else {
			open.Set(id)
		}
	}
	turn := k.Animate(func() float32 { return kit.Flag(open.Get() == id) }, kit.FastSpatial)
	wsl := first.Family == shells.FamilyWSL
	kit.ListItem(k, func() kit.ListItemSpec {
		sh := shell()
		state := a.shellState(sh)
		said := []string{name(), state}
		// The button that activates says that it is not, and the check that it is: the line says what neither does.
		if sh.CanActivate() || sh.State == shells.StateActive {
			state = ""
		}
		for _, tag := range tags() {
			said = append(said, tag.Label)
		}
		item := kit.ListItemSpec{
			ID: "shell:" + id, Title: name(), Name: strings.Join(said, ", "), Subtitle: state, Position: position(),
			Wrap:    !a.wideItems(),
			Leading: func(func() kit.Color) { avatar(k, first.Name, 40) },
			TitleWidget: func(foreground func() kit.Color) {
				titleWithTags(k, name, kit.Type(kit.BodyLarge), foreground, tags)
			},
		}
		if wsl {
			environment := sh.Environment
			item.Trailing = func() {
				kit.Button(k, func() kit.ButtonSpec {
					return kit.ButtonSpec{
						ID: "open:" + id, Kind: kit.TextButton, Label: a.T("shellOpenEnvironment"),
						OnClick: func() { a.selectEnvironment(shell().Environment) },
					}
				})
			}
			item.OnClick = func() { a.selectEnvironment(environment) }
			return item
		}
		item.OnClick = toggle
		item.Trailing = func() {
			// With large text the button that opens the details goes under the
			// one that activates, where the row has no room for both.
			mui.Row().Style(s.Wrap(true), s.Gap(gapXS), s.Align(s.Center)).Children(func() {
				type mark int
				mui.DynamicOn(func() mark {
					sh := shell()
					switch {
					case sh.CanActivate():
						return 1
					case sh.State == shells.StateActive:
						return 2
					}
					return 0
				}, func(m mark) {
					switch m {
					case 1:
						kit.Button(k, func() kit.ButtonSpec {
							return kit.ButtonSpec{
								ID: "activate:" + id, Kind: kit.TonalButton, Label: a.T("shellActivate"),
								OnClick: func() { a.askActivate(model, shell()) },
							}
						})
					case 2:
						kit.Icon(k, "current", 24, cs.Primary, 1)
					}
				})
				kit.Discloses(kit.IconButton(k, func() kit.IconButtonSpec {
					return kit.IconButtonSpec{
						ID: "details:" + id, Icon: "expandMore", Tooltip: a.T("shellDetails", "shell", a.shellName(shell())),
						Rotation: 180 * turn.Get(), Selected: open.Get() == id, OnClick: toggle,
					}
				}), func() bool { return open.Get() == id }, nil)
			})
		}
		return item
	})
}

// terminalDetail is how a shell is activated, what else a person should know of
// it, and where its activation is. last says that it is the last row of the list.
func (a *App) terminalDetail(k kit.Ctx, shell func() shells.Shell, last func() bool) {
	cs := k.Colors()
	id := mui.Untrack(shell).ID
	radii := func() s.Attr {
		bottom := float32(kit.CornerExtraSmall)
		if last() {
			bottom = kit.CornerLargeInc
		}
		return kit.Radii{kit.CornerExtraSmall, kit.CornerExtraSmall, bottom, bottom}.Attr()
	}
	mui.Column().Key("shell-detail:"+id).Style(k.Background(cs.SurfaceContainer), s.Padding(gapM, gapL, gapL, gapL), s.Gap(gapS),
		s.Dynamic(radii)).Children(func() {
		say := func(text func() string) {
			kit.Label(k, text, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable())
		}
		// What the detail says is made again where the shell changes: it is a few lines.
		mui.DynamicOn(func() string { return fmt.Sprintf("%+v", shell()) }, func(string) {
			sh := mui.Untrack(shell)
			if sh.Path != "" {
				kit.Label(k, sh.Path, kit.Type(kit.BodyMedium), cs.OnSurface, kit.Monospace(), kit.Breakable(), kit.Selectable())
			}
			if sh.ActivatedIn != "" {
				say(func() string { return a.T("shellActivatedIn", "file", sh.ActivatedIn) })
			}
			if sh.State != shells.StateActive && sh.ActivatedIn == "" && sh.Command != "" {
				switch sh.Kind {
				case vfox.ActivationOnce:
					say(func() string { return a.T("homeShellOnce", "shell", a.shellName(sh)) })
				case vfox.ActivationScript:
					say(func() string { return a.T("homeShellScript") })
				default:
					if sh.File != "" {
						say(func() string { return a.T("homeShellBody", "file", sh.File) })
					}
				}
				a.commandCard(k, "command", sh.Command)
				if sh.Kind == vfox.ActivationScript && sh.URL != "" {
					mui.Row().Children(func() {
						kit.Button(k, func() kit.ButtonSpec {
							return kit.ButtonSpec{
								ID: "activation-script", Kind: kit.TextButton, Label: a.T("homeShellGetScript"), Icon: "openInNew",
								OnClick: func() { a.openURL(sh.URL) },
							}
						})
					})
				}
			}
			for i, note := range sh.Notes {
				say(func() string { return a.shellNote(note) })
				if note.Command != "" {
					a.commandCard(k, "note"+itoa(i), note.Command)
				}
			}
		})
	})
}

// shellNote says a note of a shell.
func (a *App) shellNote(note shells.Note) string {
	switch note.Kind {
	case shells.NoteExecutionPolicy:
		return a.T("shellNoteExecutionPolicy", "value", note.Value)
	case shells.NoteLoginFile:
		return a.T("shellNoteLoginFile", "file", note.File)
	case shells.NoteGlobalOnly:
		return a.T("shellNoteGlobalOnly")
	case shells.NoteClinkNotStarted:
		return a.T("shellNoteClinkNotStarted")
	case shells.NoteScriptMissing:
		return a.T("shellNoteScriptMissing", "file", note.File)
	case shells.NoteUnreadable:
		return a.T("shellNoteUnreadable", "file", note.File, "value", note.Value)
	case shells.NoteZDotDir:
		return a.T("shellNoteZdotdir", "file", note.File)
	case shells.NoteNotOnPath:
		return a.T("shellNoteNotOnPath", "file", note.File, "value", note.Value)
	case shells.NoteMinimumVersion:
		return a.T("shellNoteMinimumVersion", "value", note.Value)
	case shells.NoteCommunityPackage:
		return a.T("shellNoteCommunityPackage")
	case shells.NoteMicrosoftRepository:
		return a.T("shellNoteMicrosoftRepository")
	}
	return string(note.Kind)
}

// commandCard is a command in the monospaced font, with the button that copies it.
func (a *App) commandCard(k kit.Ctx, id, command string) mui.Element {
	cs := k.Colors()
	return kit.Card(k, kit.CardSpec{
		ID: id, Color: cs.SurfaceContainerLowest, Radius: kit.CornerMedium,
		Children: func() {
			// A word of a command, such as the destination of ssh, may be longer than the room.
			mui.Row().Style(s.MinWidth(0), s.Padding(0, gapXS, 0, gapL), s.Align(s.Center)).Children(func() {
				// A command of several lines keeps away from the edges of the card.
				kit.Label(k, command, kit.Type(kit.BodyMedium), cs.OnSurface, kit.Selectable(), kit.Monospace(), kit.Breakable()).
					Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Padding(gapS, 0))
				kit.IconButton(k, func() kit.IconButtonSpec {
					// A page can show several commands: the name says which one is copied, on one line.
					tooltip := a.T("actionCopy")
					return kit.IconButtonSpec{ID: "copy", Icon: "copy", Tooltip: tooltip, Name: tooltip + " " + strings.Join(strings.Fields(command), " "), OnClick: func() {
						a.copy(command)
						a.notify(a.T("actionCopied"))
					}}
				})
			})
		},
	}).Style(s.MinWidth(0))
}

// askActivate asks whether vfox is to be activated in the shell, saying what
// changes, and activates it.
func (a *App) askActivate(model *state.EnvModel, sh shells.Shell) {
	a.env.ShowDialog("shell-activate", func(k kit.Ctx, closeDialog func()) kit.DialogSpec {
		return kit.DialogSpec{
			Icon: "terminal", TitleFunc: func() string { return a.T("shellActivateTitle", "shell", a.shellName(sh)) }, MaxWidth: 560,
			Content: func() {
				kit.Label(k, func() string {
					if sh.Kind == vfox.ActivationOnce {
						return a.T("shellActivateOnce", "shell", a.shellName(sh))
					}
					return a.T("shellActivateFile", "file", sh.File)
				}, kit.Type(kit.BodyMedium), k.Colors().OnSurfaceVariant, kit.Breakable())
				a.commandCard(k, "activation", sh.Command).Style(s.Margin(gapM, 0, 0, 0))
			},
			Actions: []func(){
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "cancel", Kind: kit.TextButton, Label: a.T("actionCancel"), OnClick: closeDialog}
					})
				},
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "confirm", Kind: kit.FilledButton, Label: a.T("shellActivate"), OnClick: func() {
							closeDialog()
							a.activate(model, sh.ID, a.shellName(sh))
						}}
					})
				},
			},
		}
	})
}

// activate activates vfox in a shell in the background, and says what came of it.
func (a *App) activate(model *state.EnvModel, id, name string) {
	go func() {
		result, err := model.ActivateShell(id)
		a.post(func() {
			switch {
			case err != nil:
				a.notifyOf(model, a.T("shellActivateFailed", "shell", name, "error", a.describeError(err)))
			case result.Shell.State == shells.StateActive || result.Changed && len(result.Shell.Notes) == 0:
				a.notify(a.T("shellActivated", "shell", name))
			default:
				// Something keeps the shell from reading the line, which its notes say.
				a.pages.openShell.Set(id)
				a.notifyOf(model, a.T("shellActivatedBlocked", "shell", name))
			}
		})
	}()
}
