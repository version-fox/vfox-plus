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

// The shells of the computer on the overview, whether vfox is activated in each,
// how a person activates it there, and those that it lacks, with where to get
// them; a computer with an older vfox+, which says nothing of its shells, has the
// card of the activations instead.

import (
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/shells"
	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// shellCopiedFor is how long the copy button shows that the command was copied.
const shellCopiedFor = 1200 * time.Millisecond

// shellState is what the shells keep while the overview shows them: the shell the
// person chose in the card of the activations, or the one open in the list, whether the
// shells that the computer lacks are shown, and the command that was copied, for a
// moment after the copy.
type shellState struct {
	shell  *ui.Signal[string]
	open   *ui.Signal[string]
	more   *ui.Signal[bool]
	copied *ui.Signal[copiedCommand]
}

// copiedCommand is a command that was copied, and which copy it was, so that a later
// copy of the same command keeps its mark for its own moment.
type copiedCommand struct {
	command string
	copy    int
}

// newShellState returns the state of shells of which none is chosen, open or copied.
func newShellState() *shellState {
	return &shellState{
		shell: ui.NewSignal(""), open: ui.NewSignal(""), more: ui.NewSignal(false), copied: ui.NewSignal(copiedCommand{}),
	}
}

// terminals lists the shells of the computer and offers those that it lacks, or
// shows the card of the activations for a computer that says nothing of its
// shells.
func (r *Root) terminals(k kit.Ctx, data overviewData, state *shellState) {
	found := data.shells
	// What shows, by what the computer said of its shells.
	const (
		nothing = iota
		listed
		card
		failed
	)
	shown := func() int {
		res := found()
		value, loaded := res.Value()
		switch {
		case loaded && value.Loaded && (len(value.Shells) > 0 || len(value.Available) > 0):
			return listed
		case !loaded && res.Err() != nil:
			return card
		case loaded && !value.Loading && value.Error != "":
			return failed
		}
		return nothing
	}
	shells := ui.NewMemoFunc(func() remote.Shells {
		value, _ := found().Value()
		return value
	}, func(a, b remote.Shells) bool { return reflect.DeepEqual(a, b) })
	ui.DynamicOn(shown, func(what int) {
		switch what {
		case listed:
			r.shellList(k, shells.Get, state)
		case card:
			r.shellCard(k, data.inventory, state)
		case failed:
			cs := k.Colors()
			ui.Column().Key("terminals").Style(style.Gap(8)).Children(func() {
				kit.GroupHeader(k, msg("shellsTitle"), nil)
				kit.Label(k, func() string { return shells.Get().Error }, kit.Type(kit.BodyMedium), cs.Error, kit.Breakable()).
					Style(style.Margin(0, 16))
			})
		}
	})
}

// shellRow is a row of the list of the shells: a shell, or the detail of the one that
// is open under it.
type shellRow struct {
	id     string
	detail bool
}

// shellList is the list of the shells, each with what it takes to activate vfox in
// it once it is opened, and after it those that the computer lacks.
func (r *Root) shellList(k kit.Ctx, found func() remote.Shells, state *shellState) {
	rows := func() []shellRow {
		var rows []shellRow
		open := state.open.Get()
		for _, s := range found().Shells {
			rows = append(rows, shellRow{id: s.ID})
			if s.ID == open {
				rows = append(rows, shellRow{id: s.ID, detail: true})
			}
		}
		return rows
	}
	shell := func(id string) (shells.Shell, kit.Position, bool) {
		all := rows()
		for i, row := range all {
			if row.id == id && !row.detail {
				for _, s := range found().Shells {
					if s.ID == id {
						return s, kit.PositionOf(i, len(all)), i+1 < len(all) && all[i+1].detail && i+1 == len(all)-1
					}
				}
			}
		}
		return shells.Shell{ID: id}, kit.PosSingle, false
	}
	ui.Column().Key("terminals").Style(style.Gap(8)).Children(func() {
		kit.GroupHeader(k, msg("shellsTitle"), nil)
		ui.Show(func() bool { return len(found().Shells) == 0 }, func() {
			kit.Label(k, msg("shellsNone"), kit.Type(kit.BodyMedium), k.Colors().OnSurfaceVariant).Style(style.Margin(0, 16))
		}, func() {
			ui.Column().Style(style.Gap(2)).Children(func() {
				ui.For(rows, func(row shellRow) shellRow { return row }, func(row shellRow) {
					s := ui.NewMemoFunc(func() shells.Shell {
						s, _, _ := shell(row.id)
						return s
					}, func(a, b shells.Shell) bool { return reflect.DeepEqual(a, b) })
					if row.detail {
						r.shellDetail(k, s.Get, func() bool {
							_, _, last := shell(row.id)
							return last
						}, state)
						return
					}
					r.shellItem(k, s.Get, func() kit.Position {
						_, position, _ := shell(row.id)
						return position
					}, state)
				})
			})
		})
		ui.Show(func() bool { return len(found().Available) > 0 }, func() {
			r.moreShells(k, func() []shells.Offer { return found().Available }, state)
		})
	})
}

// moreShells is the part after the shells of the computer that offers those that
// vfox works with and that it lacks, folded away until a person opens it.
func (r *Root) moreShells(k kit.Ctx, offers func() []shells.Offer, state *shellState) {
	cs := k.Colors()
	turn := k.Animate(func() float32 { return kit.Flag(state.more.Get()) }, kit.FastSpatial)
	listed := func() string {
		var names []string
		for _, offer := range offers() {
			names = append(names, offer.Name)
		}
		return strings.Join(names, ", ")
	}
	ui.Column().Key("more-shells").Children(func() {
		kit.Discloses(kit.ListItem(k, func() kit.ListItemSpec {
			position := kit.PosSingle
			if state.more.Get() {
				position = kit.PosFirst
			}
			return kit.ListItemSpec{
				ID: "shells/more", Title: tr("shellsMore"), Name: tr("shellsMore") + ", " + listed(),
				Subtitle: listed(), SubtitleLines: 3, Position: position,
				Leading: func(func() kit.Color) {
					kit.Shape(k, shapes.ShapeCookie9, 40, cs.SecondaryContainer, func() {
						kit.Icon(k, "install", 22, cs.OnSecondaryContainer, 0)
					})
				},
				Trailing: func() {
					kit.Icon(k, "expandMore", 24, cs.OnSurfaceVariant, 0).Style(style.Rotate(func() float32 { return 180 * turn.Get() }))
				},
				OnClick: func() { state.more.Set(!state.more.Peek()) },
			}
		}), state.more.Get, expandedWords)
		kit.Collapsible(k, "offers", state.more, func() {
			ui.Column().Style(style.Gap(2), style.Margin(2, 0, 0, 0)).Children(func() {
				ids := func() []string {
					var ids []string
					for _, offer := range offers() {
						ids = append(ids, string(offer.ID))
					}
					return ids
				}
				ui.For(ids, func(id string) string { return id }, func(id string) {
					at := func() (shells.Offer, kit.Position) {
						all := offers()
						for i, offer := range all {
							if string(offer.ID) == id {
								return offer, kit.PositionOf(i+1, len(all)+1)
							}
						}
						return shells.Offer{ID: shells.OfferID(id)}, kit.PosLast
					}
					r.offerItem(k, at, state)
				})
			})
		})
	})
}

// offerItem is a shell that the computer lacks: what to know of it, the button that
// opens its official page on the phone, and the commands that install it on the
// computer, each with the button that copies it. at gives the shell and its place in
// the list.
func (r *Root) offerItem(k kit.Ctx, at func() (shells.Offer, kit.Position), state *shellState) {
	c := ui.Current()
	offer := ui.NewMemoFunc(func() shells.Offer {
		offer, _ := at()
		return offer
	}, func(a, b shells.Offer) bool { return reflect.DeepEqual(a, b) })
	kit.ListItem(k, func() kit.ListItemSpec {
		o := offer.Get()
		_, position := at()
		id := string(o.ID)
		item := kit.ListItemSpec{
			ID: "offer/" + id, Title: o.Name, Subtitle: offerLine(o), SubtitleLines: 3, Position: position,
			Leading: func(func() kit.Color) { sdkAvatar(k, o.Name, 40) },
			Trailing: func() {
				kit.Button(k, func() kit.ButtonSpec {
					return kit.ButtonSpec{
						ID: "download/" + id, Kind: kit.TonalButton, Icon: "openInNew", Label: tr("shellDownload"),
						OnClick: func() { r.sdkOpenLink(c, ui.Untrack(offer.Get).URL) },
					}
				})
			},
		}
		if len(o.Commands) > 0 {
			item.Below = func() {
				ui.Dynamic(func() {
					for i, command := range offer.Get().Commands {
						r.copyCommand(k, "command"+strconv.Itoa(i), func() string { return o.Name }, i, command, state)
					}
				})
			}
		}
		return item
	})
}

// offerLine says what a person should know of a shell that the computer lacks,
// before they get it.
func offerLine(offer shells.Offer) string {
	var said []string
	switch offer.ID {
	case shells.OfferGitBash:
		said = append(said, tr("shellOfferGitBash"))
	case shells.OfferClink:
		said = append(said, tr("shellOfferClink"))
	}
	for _, note := range offer.Notes {
		said = append(said, shellNoteText(note))
	}
	return strings.Join(said, " · ")
}

// phoneShellName is what a shell is called.
func phoneShellName(s shells.Shell) string {
	switch s.Family {
	case shells.FamilyCommandPrompt:
		return tr("shellCommandPrompt")
	case shells.FamilyWSL:
		return s.Name + " (WSL)"
	}
	return s.Name
}

// shellStateText says whether vfox is activated in a shell.
func shellStateText(s shells.Shell) string {
	switch {
	case s.Family == shells.FamilyWSL && s.State == shells.StateUnknown:
		return tr("shellStateWsl")
	case s.State == shells.StateActive:
		return tr("shellStateActive")
	case s.State == shells.StateInactive:
		return tr("shellStateInactive")
	case s.State == shells.StateNotNeeded:
		return tr("shellStateNotNeeded")
	case s.State == shells.StateNotRunning:
		return tr("shellStateNotRunning")
	}
	return tr("shellStateUnknown")
}

// shellItem is a shell with whether vfox is activated in it, which a press opens;
// a distribution of WSL opens its environment. found gives the shell, and position its
// place in the list.
func (r *Root) shellItem(k kit.Ctx, found func() shells.Shell, position func() kit.Position, state *shellState) {
	cs := k.Colors()
	open := func() bool { return state.open.Get() == found().ID }
	turn := k.Animate(func() float32 { return 180 * kit.Flag(open()) }, kit.FastSpatial)
	row := kit.ListItem(k, func() kit.ListItemSpec {
		s := found()
		name := phoneShellName(s)
		if s.Version != "" {
			name += " " + s.Version
		}
		words := []string{shellStateText(s)}
		if s.Default {
			words = append(words, tr("shellDefault"))
		}
		if s.Blocked() {
			words = append(words, tr("shellNeedsStep"))
		}
		subtitle := strings.Join(words, " · ")
		wsl := s.Family == shells.FamilyWSL
		click := func() {
			if state.open.Peek() == s.ID {
				state.open.Set("")
			} else {
				state.open.Set(s.ID)
			}
		}
		if wsl {
			click = func() { r.service.SelectEnvironment(s.Environment) }
		}
		return kit.ListItemSpec{
			ID: "shell/" + s.ID, Title: name, Name: name + ", " + subtitle, Subtitle: subtitle, SubtitleLines: 2, Position: position(),
			Leading: func(func() kit.Color) { sdkAvatar(k, s.Name, 40) },
			Trailing: func() {
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					ui.Show(func() bool { return found().State == shells.StateActive }, func() {
						kit.Icon(k, "current", 24, cs.Primary, 1)
					})
					trailing := func() string {
						if found().Family == shells.FamilyWSL {
							return "chevronRight"
						}
						return "expandMore"
					}
					kit.Icon(k, trailing, 24, cs.OnSurfaceVariant, 0).Style(style.Rotate(func() float32 {
						if found().Family == shells.FamilyWSL {
							return 0
						}
						return turn.Get()
					}))
				})
			},
			OnClick: click,
		}
	})
	// A distribution of WSL opens its environment: it shows nothing below it.
	if ui.Untrack(found).Family != shells.FamilyWSL {
		kit.Discloses(row, open, expandedWords)
	}
}

// shellDetail is how a shell is activated, what else a person should know of it,
// and where its activation is. last reports whether it is the last row of the list.
func (r *Root) shellDetail(k kit.Ctx, found func() shells.Shell, last func() bool, state *shellState) {
	cs := k.Colors()
	radii := func() style.Attr {
		bottom := float32(kit.CornerExtraSmall)
		if last() {
			bottom = kit.CornerLargeInc
		}
		return kit.Radii{kit.CornerExtraSmall, kit.CornerExtraSmall, bottom, bottom}.Attr()
	}
	ui.Column().Key("shell-detail/"+ui.Untrack(found).ID).
		Style(k.Background(cs.SurfaceContainer), style.Padding(12, 16, 16, 16), style.Gap(8), style.Dynamic(radii)).Children(func() {
		say := func(text string) {
			kit.Label(k, text, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable())
		}
		c := ui.Current()
		// What the shell says, made again as it changes.
		ui.Dynamic(func() {
			s := found()
			// The buttons that copy are told apart by the shell and the order of their commands.
			copies := 0
			copied := func(id, command string) {
				r.copyCommand(k, id, func() string { return phoneShellName(s) }, copies, command, state)
				copies++
			}
			if s.Path != "" {
				kit.Label(k, s.Path, kit.Type(kit.BodySmall), cs.OnSurfaceVariant, kit.Monospace(), kit.Breakable(), kit.Selectable())
			}
			if s.ActivatedIn != "" {
				say(tr("shellActivatedIn", "file", s.ActivatedIn))
			}
			if s.State != shells.StateActive && s.ActivatedIn == "" && s.Command != "" {
				say(activationInstruction(remote.Activation{Name: phoneShellName(s), Kind: string(s.Kind), File: s.File}))
				copied("command", s.Command)
				if s.Kind == remote.ActivationScript && s.URL != "" {
					ui.Row().Children(func() {
						kit.Button(k, func() kit.ButtonSpec {
							return kit.ButtonSpec{
								ID: "activationScript", Kind: kit.TextButton, Label: tr("homeShellGetScript"), Icon: "openInNew",
								OnClick: func() { r.sdkOpenLink(c, s.URL) },
							}
						})
					})
				}
			}
			for i, note := range s.Notes {
				say(shellNoteText(note))
				if note.Command != "" {
					copied("note"+strconv.Itoa(i), note.Command)
				}
			}
		})
	})
}

// commandName is how a screen reader names the button that copies the nth command (from 0) of what of names, a shell or
// what installs one or vfox; it is empty, for the tooltip to name the button, where of is nil.
func commandName(of func() string, n int) string {
	if of == nil {
		return ""
	}
	name := of()
	if n > 0 {
		name += " (" + strconv.Itoa(n+1) + ")"
	}
	return tr("phoneCopyCommandFor", "name", name)
}

// shellNoteText says a note of a shell.
func shellNoteText(note shells.Note) string {
	key := map[shells.NoteKind]string{
		shells.NoteExecutionPolicy: "shellNoteExecutionPolicy", shells.NoteLoginFile: "shellNoteLoginFile",
		shells.NoteGlobalOnly:      "shellNoteGlobalOnly",
		shells.NoteClinkNotStarted: "shellNoteClinkNotStarted", shells.NoteScriptMissing: "shellNoteScriptMissing",
		shells.NoteUnreadable: "shellNoteUnreadable", shells.NoteZDotDir: "shellNoteZdotdir",
		shells.NoteMinimumVersion: "shellNoteMinimumVersion", shells.NoteCommunityPackage: "shellNoteCommunityPackage",
		shells.NoteMicrosoftRepository: "shellNoteMicrosoftRepository", shells.NoteNotOnPath: "shellNoteNotOnPath",
	}[note.Kind]
	if key == "" {
		return string(note.Kind)
	}
	return tr(key, "value", note.Value, "file", note.File)
}

// copyCommand is a command in the monospaced font with the button that copies it,
// which shows a check mark for a moment after the copy. command is a text, or a
// function that it follows. Where a page has several such buttons, of names what the
// command is of, and n which of its commands it is, from 0, for a screen reader to tell
// them apart; of is nil where there is one.
func (r *Root) copyCommand(k kit.Ctx, id string, of func() string, n int, command string, state *shellState) {
	cs := k.Colors()
	c := ui.Current()
	kit.Card(k, func() kit.CardSpec {
		return kit.CardSpec{
			ID:      id,
			Color:   cs.SurfaceContainerLowest,
			Radius:  kit.CornerMedium,
			Content: cs.OnSurface,
			Children: func() {
				ui.Row().Style(style.Padding(4, 4, 4, 16), style.Gap(8)).Children(func() {
					// A command of several lines keeps away from the edges of the card.
					kit.Label(k, command, kit.Type(kit.BodyMedium), cs.OnSurface, kit.Monospace(), kit.Breakable(), kit.Selectable()).
						Style(style.Grow(1), style.Shrink(1), style.Padding(8, 0))
					kit.IconButton(k, func() kit.IconButtonSpec {
						icon := "copy"
						if state.copied.Get().command == command {
							icon = "check"
						}
						return kit.IconButtonSpec{
							ID:      "copyCommand",
							Icon:    icon,
							Tooltip: tr("actionCopy"),
							Name:    commandName(of, n),
							OnClick: func() {
								c.WriteClipboard(command)
								copied := copiedCommand{command: command, copy: state.copied.Peek().copy + 1}
								state.copied.Set(copied)
								// The mark goes back to a copy after a moment, unless the command was
								// copied again meanwhile.
								c.After(shellCopiedFor, func() {
									if state.copied.Peek() == copied {
										state.copied.Set(copiedCommand{copy: copied.copy})
									}
								})
							},
						}
					})
				})
			},
		}
	})
}

// activationOf is the activation of the chosen shell, or the first one, which is the
// shell of the person at the computer.
func activationOf(activations []remote.Activation, shell string) remote.Activation {
	for _, activation := range activations {
		if activation.Shell == shell {
			return activation
		}
	}
	return activations[0]
}

// activationInstruction says what to do with the command of an activation.
func activationInstruction(activation remote.Activation) string {
	switch activation.Kind {
	case remote.ActivationOnce:
		return tr("homeShellOnce", "shell", activation.Name)
	case remote.ActivationScript:
		return tr("homeShellScript")
	}
	return tr("homeShellBody", "file", activation.File)
}

// shellCard says how a terminal of the computer comes to use the versions that vfox
// selects: the shells of its system, what to do for the chosen one, and the command with
// the button that copies it. The button shows a check mark for a moment after the copy.
// There is no card for a computer that says nothing about its shells.
func (r *Root) shellCard(k kit.Ctx, inventory func() app.Resource[remote.Inventory], state *shellState) {
	activations := ui.NewMemoFunc(func() []remote.Activation {
		value, loaded := inventory().Value()
		if !loaded {
			return nil
		}
		return value.Vfox.Activations
	}, func(a, b []remote.Activation) bool { return reflect.DeepEqual(a, b) })
	ui.Show(func() bool { return len(activations.Get()) > 0 }, func() {
		cs := k.Colors()
		c := ui.Current()
		chosen := func() remote.Activation { return activationOf(activations.Get(), state.shell.Get()) }
		kit.Card(k, func() kit.CardSpec {
			return kit.CardSpec{
				ID:      "shell",
				Color:   cs.SurfaceContainerHighest,
				Radius:  kit.CornerLarge,
				Content: cs.OnSurface,
				Name:    tr("homeShellTitle"),
				Children: func() {
					ui.Column().Style(style.Padding(16), style.Gap(12)).Children(func() {
						ui.Row().Style(style.Gap(12)).Children(func() {
							kit.Icon(k, "terminal", 24, cs.Primary, 0)
							kit.Label(k, msg("homeShellTitle"), kit.Emph(kit.TitleMedium), cs.OnSurface, kit.Heading()).Style(style.Grow(1), style.Shrink(1))
						})
						ui.Row().Children(func() {
							kit.Dropdown(k, func() kit.DropdownSpec {
								var shells []kit.Choice
								for _, activation := range activations.Get() {
									shells = append(shells, kit.Choice{Value: activation.Shell, Label: activation.Name})
								}
								return kit.DropdownSpec{
									ID:       "activationShell",
									Value:    chosen().Shell,
									Choices:  shells,
									Color:    cs.SurfaceContainerLowest,
									OnSelect: func(shell string) { state.shell.Set(shell) },
								}
							}).Style(style.Shrink(1))
						})
						ui.DynamicOn(chosen, func(chosen remote.Activation) {
							kit.Label(k, func() string { return activationInstruction(chosen) }, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable())
							r.copyCommand(k, "command", nil, 0, chosen.Command, state)
							if chosen.Kind == remote.ActivationScript {
								ui.Row().Children(func() {
									kit.Button(k, func() kit.ButtonSpec {
										return kit.ButtonSpec{
											ID:      "activationScript",
											Kind:    kit.TextButton,
											Label:   tr("homeShellGetScript"),
											Icon:    "openInNew",
											OnClick: func() { r.sdkOpenLink(c, chosen.URL) },
										}
									})
								})
							}
						})
					})
				},
			}
		}).Style(style.Margin(16, 0, 0, 0))
	})
}
