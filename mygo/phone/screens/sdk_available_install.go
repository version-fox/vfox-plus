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

// The other ways to add a version of an SDK, which the web's "More ways to add" menu
// offers: installing by a name that the person types, detecting an installation and
// linking it, and linking an SDK that is on the computer already.

// The ways to add a version of an SDK besides downloading it, which the menu of the
// "Add version" button of its page offers: installing it by a name that the person
// types, and linking an SDK that is on the computer already (see
// page_sdk_detect.go).

import (
	"cmp"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// availOpenInstallName opens the dialog that installs a version of the plugin name by
// the name that the person types. The plugin's profile suggests names, and its guide
// explains them. The name is checked as the desktop checks it, before it is sent: a name that is
// a path is refused here, and the computer never hears of it. A part that is folded away installs
// the version as a copy under a name of its own.
func (r *Root) availOpenInstallName(env *kit.Env, name string, profile *remote.Profile, initial string) {
	r.showDialog(env, "availInstallName", func(c kit.Ctx, close func()) kit.DialogSpec {
		// What is typed, what the check that refused it said, and whether to use the
		// version after it is installed.
		text, refused, use := ui.NewSignal(initial), ui.NewSignal(""), ui.NewSignal(false)
		// Whether the version is installed as a copy, under the name in as, and what the check that refused that name said.
		copied, as, asRefused := ui.NewSignal(false), ui.NewSignal(""), ui.NewSignal("")
		inventory := r.src.inventory.use(c, one{})
		aliases := r.src.aliases.use(c, name)
		// A computer with an older vfox+ ignores the name of a copy and would install the
		// version under its own, so no copy is offered there.
		copies := func() bool {
			value, _ := inventory.Get().Value()
			return value.Supports(remote.FeatureInstallCopy)
		}
		taken := func(chosen string) string {
			value, _ := inventory.Get().Value()
			sdk, _ := sdkFindInstalled(value.Installed.Value, name)
			known, _ := aliases.Get().Value()
			return copyNameProblem(name, chosen, sdk.Versions, known)
		}
		call := newDialogCall()
		call.close = close
		// What is typed changes: what was said of it goes.
		edited := func() {
			refused.Set("")
			asRefused.Set("")
			call.edited()
		}
		submit := func() {
			version := availTrim(text.Peek())
			switch {
			case version == "":
				refused.Set(once("installNameRequired"))
			case !availValidSpec(version):
				refused.Set(once("installNameInvalid"))
			default:
				request := remote.TaskRequest{Operation: remote.RequestInstall, Sdk: name, Version: version, Use: use.Peek()}
				if copied.Peek() && ui.Untrack(copies) {
					chosen := availTrim(as.Peek())
					if chosen == "" {
						asRefused.Set(once("copyNameRequired"))
						return
					}
					if problem := ui.Untrack(func() string { return taken(chosen) }); problem != "" {
						asRefused.Set(problem)
						return
					}
					request.As = chosen
				}
				r.submitTask(call, request)
			}
		}
		guide := func() string {
			if profile == nil {
				return ""
			}
			return profile.Guide.In(availChinese())
		}
		return kit.DialogSpec{
			Icon:      "terminal",
			TitleFunc: msg("installNameTitle", "name", name),
			OnClose:   call.leave,
			Content: func() {
				ui.Column().Style(s.Gap(12)).Children(func() {
					kit.TextField(c, func() kit.TextFieldSpec {
						return kit.TextFieldSpec{
							ID:        "name",
							Label:     tr("installNameField"),
							Text:      text,
							Monospace: true,
							Helper:    guide(),
							Error:     cmp.Or(refused.Get(), problemUnder(!copied.Get(), call)),
							AutoFocus: true,
							OnChange:  func(string) { edited() },
							OnSubmit:  func(string) { submit() },
						}
					})
					if profile != nil && len(profile.Shorthands) > 0 {
						availShorthands(c, profile.Shorthands, text, edited)
					}
					availSwitch(c, "use", msg("installUseAfter"), use, func(on bool) {
						use.Set(on)
						call.edited()
					})
					// A computer with an older vfox+ would install the version under its own name.
					ui.Show(copies, func() {
						ui.Column().Style(s.Gap(12)).Children(func() {
							ui.Row().Children(func() {
								kit.Discloses(kit.Button(c, func() kit.ButtonSpec {
									icon := "expandMore"
									if copied.Get() {
										icon = "expandLess"
									}
									return kit.ButtonSpec{
										ID: "asCopy", Kind: kit.TextButton, Icon: icon, Label: tr("installNameAsCopy"),
										OnClick: func() {
											copied.Set(!copied.Peek())
											edited()
										},
									}
								}), copied.Get, expandedWords)
							})
							kit.Collapsible(c, "asCopyName", copied, func() {
								kit.TextField(c, func() kit.TextFieldSpec {
									chosen := availTrim(as.Get())
									return kit.TextFieldSpec{
										ID: "copyName", Label: tr("copyNameLabel"), Helper: tr("copyNameHelp"), Text: as, Monospace: true,
										Error:    cmp.Or(asRefused.Get(), taken(chosen), problemUnder(copied.Get(), call)),
										OnChange: func(string) { edited() },
										OnSubmit: func(string) { submit() },
									}
								})
							})
						})
					})
				})
			},
			Actions: []func(){
				func() {
					kit.Button(c, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "cancel", Kind: kit.TextButton, Label: tr("actionCancel"), OnClick: close}
					})
				},
				func() {
					kit.Button(c, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID: "install", Kind: kit.FilledButton, Label: tr("versionInstall"), Icon: "install", Disabled: call.busy.Get(), OnClick: submit,
						}
					})
				},
			},
		}
	})
}

// problemUnder is why the computer refused the request of call, where it is said under the field, and "" under another.
func problemUnder(here bool, call *dialogCall) string {
	if !here {
		return ""
	}
	return call.problem.Get()
}

// availShorthands makes the names that the plugin suggests: a chip for each, which
// puts it in the field and runs edited, and the meaning of the name that the field
// holds, when the plugin says what it means. text is what the field holds.
func availShorthands(c kit.Ctx, shorthands []remote.Shorthand, text *ui.Signal[string], edited func()) {
	typed := func() string { return availTrim(text.Get()) }
	ui.Column().Style(s.Gap(8)).Children(func() {
		kit.Label(c, msg("installNameExamples"), kit.Type(kit.LabelLarge), c.Colors().OnSurfaceVariant)
		ui.Row().Style(s.Wrap(true), s.Gap(8), s.GapY(8)).Children(func() {
			for _, shorthand := range shorthands {
				kit.FilterChip(c, func() kit.ChipSpec {
					return kit.ChipSpec{
						ID:       shorthand.Name,
						Label:    shorthand.Name,
						Selected: typed() == shorthand.Name,
						OnClick: func() {
							text.Set(shorthand.Name)
							edited()
						},
					}
				})
			}
		})
		meaning := func() string {
			if found, ok := availShorthand(shorthands, typed()); ok {
				return found.Meaning.In(availChinese())
			}
			return ""
		}
		ui.Show(func() bool { _, ok := availShorthand(shorthands, typed()); return ok }, func() {
			kit.Label(c, meaning, kit.Type(kit.BodyLarge), c.Colors().OnSurface, kit.Lines(3))
		})
	})
}

// availSwitch is a row of a dialog: the label of a switch, and the switch that it names,
// which follows on.
func availSwitch(c kit.Ctx, id string, label func() string, on *ui.Signal[bool], change func(bool)) {
	ui.Row().Style(s.Align(s.Center), s.Gap(16)).Children(func() {
		kit.Label(c, label, kit.Type(kit.BodyLarge), c.Colors().OnSurface, kit.Lines(2)).Style(s.Grow(1), s.Shrink(1))
		kit.Switch(c, func() kit.SwitchSpec { return kit.SwitchSpec{ID: id, On: on.Get(), OnChange: change, Label: label()} })
	})
}

// availLinkForm is what the link dialog is filled in with as it opens.
type availLinkForm struct {
	version string
	folder  string
	force   bool
	// problem says why the computer refused the link that the form proposes, until
	// its name is changed.
	problem string
}

// availOpenLink opens the dialog that links an SDK which is on the computer already: the
// name of its version, the folder of the SDK, which is on the computer and not on this
// phone, and whether a version that is linked already is pointed at the folder again.
func (r *Root) availOpenLink(env *kit.Env, name string) {
	r.availOpenLinkForm(env, "availLink", name, &availLinkForm{})
}

// availOpenLinkForm opens, as the dialog id, the dialog that links an SDK of the plugin
// name, filled in with form.
func (r *Root) availOpenLinkForm(env *kit.Env, id, name string, form *availLinkForm) {
	r.showDialog(env, id, func(c kit.Ctx, close func()) kit.DialogSpec {
		version, folder, force := ui.NewSignal(form.version), ui.NewSignal(form.folder), ui.NewSignal(form.force)
		problem := ui.NewSignal(form.problem)
		call := newDialogCall()
		call.close = close
		ready := func() bool {
			return availTrim(version.Get()) != "" && availTrim(folder.Get()) != ""
		}
		submit := func() {
			if !ready() {
				return
			}
			problem.Set("")
			r.submitTask(call, remote.TaskRequest{
				Operation: remote.RequestLink,
				Sdk:       name,
				Version:   availTrim(version.Peek()),
				Path:      availTrim(folder.Peek()),
				Force:     force.Peek(),
			})
		}
		return kit.DialogSpec{
			Icon:      "link",
			TitleFunc: msg("phoneLinkPathTitle"),
			OnClose:   call.leave,
			Content: func() {
				ui.Column().Style(s.Gap(12)).Children(func() {
					kit.TextField(c, func() kit.TextFieldSpec {
						return kit.TextFieldSpec{
							ID:        "linkVersion",
							Label:     tr("linkVersionField"),
							Text:      version,
							Monospace: true,
							AutoFocus: true,
							// Why the computer refused, the name that the form proposed first.
							Error: cmp.Or(call.problem.Get(), problem.Get()),
							OnChange: func(string) {
								problem.Set("")
								call.edited()
							},
							OnSubmit: func(string) { submit() },
						}
					})
					kit.TextField(c, func() kit.TextFieldSpec {
						return kit.TextFieldSpec{
							ID:        "linkFolder",
							Label:     tr("linkPathField"),
							Text:      folder,
							Monospace: true,
							Helper:    tr("linkPathHelp"),
							OnChange:  func(string) { call.edited() },
							OnSubmit:  func(string) { submit() },
						}
					})
					kit.Label(c, msg("phoneAvailPathOnComputer"), kit.Type(kit.BodyMedium), c.Colors().OnSurfaceVariant, kit.Lines(2))
					availSwitch(c, "linkForce", msg("linkForce"), force, func(on bool) {
						force.Set(on)
						call.edited()
					})
				})
			},
			Actions: []func(){
				func() {
					kit.Button(c, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "cancel", Kind: kit.TextButton, Label: tr("actionCancel"), OnClick: close}
					})
				},
				func() {
					kit.Button(c, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID: "link", Kind: kit.FilledButton, Label: tr("linkConfirm"), Icon: "link",
							Disabled: !ready() || call.busy.Get(), OnClick: submit,
						}
					})
				},
			},
		}
	})
}
