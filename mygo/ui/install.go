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

// Installing vfox in an environment that has none, or one that is broken or too
// old: the dialog says what will be installed where, installs it once the person
// agrees and says how it goes, and offers the other ways for a terminal, those that
// need no administrator first and the others behind "more ways"
// (docs/en/dev/ui-spec.md#installing-vfox).

import (
	"errors"
	"math"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/vfoxinstall"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// installButton opens the dialog that installs vfox in the environment of model,
// or that updates it where it is too old.
func (a *App) installButton(k kit.Ctx, model *state.EnvModel, kind kit.ButtonKind) {
	vfox := a.mirror.env(model).vfox
	kit.Button(k, func() kit.ButtonSpec {
		label := a.T("installVfox")
		if vfox.Get().Availability == state.VfoxOutdated {
			label = a.T("installVfoxUpdate")
		}
		return kit.ButtonSpec{ID: "install-vfox", Kind: kind, Icon: "install", Label: label, OnClick: func() { a.askInstallVfox(model) }}
	})
}

// installShape is what the dialog that installs vfox shows, which it makes again where it changes: its phase, and whether
// the plan is known.
type installShape struct {
	phase   state.InstallPhase
	planned bool
}

// askInstallVfox looks for the latest release of vfox and shows what installing
// it in the environment of model does.
func (a *App) askInstallVfox(model *state.EnvModel) {
	// A version that was chosen in an earlier dialog is not this one's.
	model.Installer.ClearChoice()
	// Looking again, since what was planned before may have changed.
	if phase := model.Installer.State().Phase; !phase.Busy() {
		model.Installer.Plan(phase != state.InstallIdle)
	}
	a.showInstallVfox(model)
}

// installVfox installs version of vfox in the environment of model, and says how that ended where the dialog that shows
// it has been closed meanwhile.
func (a *App) installVfox(model *state.EnvModel, version string) error {
	done, err := model.Installer.Install(version)
	if err != nil {
		return err
	}
	go func() {
		<-done
		a.post(func() { a.installEnded(model) })
	}()
	return nil
}

// installEnded says how the installation of vfox in the environment of model ended, unless its dialog says it: a failure
// stays until it is dismissed, with the button that shows it.
func (a *App) installEnded(model *state.EnvModel) {
	if a.pages.installShown == model.ID() {
		return
	}
	now := model.Installer.State()
	switch now.Phase {
	case state.InstallDone:
		if now.Plan != nil {
			a.notify(a.T("installVfoxDone", "version", now.Plan.Version, "path", now.Plan.Path))
		}
	case state.InstallFailed:
		var unsaved *state.SettingsNotSavedError
		if errors.As(now.Err, &unsaved) && now.Plan != nil {
			// vfox is installed and runs, as the dialog says: only the choice of it was not kept.
			a.notify(a.T("installVfoxDone", "version", now.Plan.Version, "path", now.Plan.Path))
			a.notifyOf(model, a.T("settingsNotSaved", "reason", a.describeError(unsaved.Err)))
			return
		}
		a.env.ShowSnackbar(kit.Snack{
			Text:    a.T("installVfoxFailed") + "\n" + a.errorText(now.Err),
			Persist: true, Closable: true, CloseLabel: a.T("actionClose"), Action: a.T("taskView"),
			OnAction: func() { a.showInstallVfox(model) }, Where: a.elsewhere(model),
		})
	}
}

// showInstallVfox shows the dialog that installs vfox in the environment of model, as it is.
func (a *App) showInstallVfox(model *state.EnvModel) {
	update := model.Vfox.Availability() == state.VfoxOutdated
	installer := a.mirror.env(model).installer
	a.env.ShowDialog("install-vfox", func(k kit.Ctx, closeDialog func()) kit.DialogSpec {
		// Whether the ways that need an administrator are shown, which a person opens.
		more := mui.NewSignal(false)
		// Whether the details are shown: the choice of the release, the ways to install it in a terminal, and its page. Only the plan
		// and the button that carries it out are there before.
		details := mui.NewSignal(false)
		// Whether the advanced choices are shown, and the version that is typed in them.
		advanced, version := mui.NewSignal(false), mui.NewSignal("")
		shape := func() installShape {
			current := installer.Get()
			return installShape{phase: current.Phase, planned: current.Plan != nil}
		}
		button := func(id string, kind kit.ButtonKind, label func() string, click func()) {
			kit.Button(k, func() kit.ButtonSpec { return kit.ButtonSpec{ID: id, Kind: kind, Label: label(), OnClick: click} })
		}
		a.pages.installShown = model.ID()
		return kit.DialogSpec{
			OnClose: func() { a.pages.installShown = "" },
			Icon:    "install", MaxWidth: 560,
			TitleFunc: func() string {
				if update {
					return a.T("installVfoxUpdateTitle")
				}
				return a.T("installVfoxTitle")
			},
			Content: func() {
				mui.DynamicOn(shape, func(installShape) { a.installContent(k, model, more, advanced, details, version) })
			},
			Actions: []func(){
				func() {
					button("cancel", kit.TextButton, func() string {
						switch installer.Get().Phase {
						case state.InstallIdle, state.InstallPlanning, state.InstallPlanned:
							return a.T("actionCancel")
						}
						return a.T("actionClose")
					}, closeDialog)
				},
				func() {
					mui.DynamicOn(func() state.InstallPhase { return installer.Get().Phase }, func(phase state.InstallPhase) {
						switch {
						case phase == state.InstallPlanned:
							button("confirm", kit.FilledButton, func() string { return a.T("installVfoxConfirm") }, func() {
								if current := installer.Peek(); current.Plan != nil {
									if err := a.installVfox(model, current.Plan.Version); err != nil {
										a.notifyOf(model, a.describeError(err))
									}
								}
							})
						case phase == state.InstallFailed:
							button("confirm", kit.FilledButton, func() string { return a.T("actionRetry") }, func() {
								if current := installer.Peek(); current.Plan != nil {
									if err := a.installVfox(model, current.Plan.Version); err == nil {
										return
									}
								}
								model.Installer.Plan(true)
							})
						case phase == state.InstallDone && model.Local():
							button("confirm", kit.FilledButton, func() string { return a.T("installVfoxTerminals") }, func() {
								closeDialog()
								a.navigate(destOverview)
							})
						}
					})
				},
			},
		}
	})
}

// installContent is what the dialog says in the phase that it is made in, which it follows within it; more says whether
// the ways that need an administrator are shown.
func (a *App) installContent(k kit.Ctx, model *state.EnvModel, more, advanced, details *mui.Signal[bool], version *mui.Signal[string]) {
	cs := k.Colors()
	installer := a.mirror.env(model).installer
	current := mui.Untrack(installer.Get)
	body := func(text func() string, color kit.Color) {
		kit.Label(k, text, kit.Type(kit.BodyMedium), color, kit.Breakable())
	}
	plan := func() state.InstallPlan {
		if now := installer.Get(); now.Plan != nil {
			return *now.Plan
		}
		return state.InstallPlan{}
	}
	mui.Column().Style(s.Gap(gapM)).Children(func() {
		switch current.Phase {
		case state.InstallIdle, state.InstallPlanning:
			mui.Row().Style(s.Gap(gapM), s.Align(s.Center)).Children(func() {
				kit.LoadingIndicator(k, func() kit.LoadingSpec {
					return kit.LoadingSpec{ID: "install-planning", Size: 32, Label: a.T("installVfoxLooking")}
				})
				kit.Label(k, func() string { return a.T("installVfoxLooking") }, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable()).
					Style(s.Grow(1), s.Shrink(1))
			})
			return
		case state.InstallDownloading:
			text := func() string {
				now := installer.Get()
				text := a.T("installVfoxDownloading", "version", plan().Version)
				if now.Progress >= 0 {
					text += " " + itoa(int(math.Floor(now.Progress*100))) + "%"
				}
				return text
			}
			body(text, cs.OnSurface)
			kit.WavyProgress(k, func() kit.WavySpec {
				now := installer.Get()
				return kit.WavySpec{ID: "install-progress", Value: max(now.Progress, 0), Indeterminate: now.Progress < 0, Label: text()}
			})
			return
		case state.InstallWriting:
			text := func() string { return a.T("installVfoxWriting", "path", plan().Path) }
			body(text, cs.OnSurface)
			kit.WavyProgress(k, func() kit.WavySpec { return kit.WavySpec{ID: "install-progress", Indeterminate: true, Label: text()} })
			return
		case state.InstallDone:
			body(func() string { return a.T("installVfoxDone", "version", plan().Version, "path", plan().Path) }, cs.OnSurface)
			if model.Local() {
				body(func() string { return a.T("installVfoxActivate") }, cs.OnSurfaceVariant)
			}
			return
		case state.InstallFailed:
			var unsaved *state.SettingsNotSavedError
			if errors.As(current.Err, &unsaved) && current.Plan != nil {
				// vfox is installed and runs: what failed is keeping the choice of it.
				body(func() string { return a.T("installVfoxDone", "version", plan().Version, "path", plan().Path) }, cs.OnSurface)
				body(func() string { return a.T("settingsNotSaved", "reason", a.describeError(unsaved.Err)) }, cs.Error)
			} else {
				body(func() string { return a.errorText(installer.Get().Err) }, cs.Error)
			}
		}
		if current.Plan == nil {
			return
		}
		if current.Phase == state.InstallPlanned {
			body(func() string { return a.T("installVfoxPlan", "version", plan().Version, "path", plan().Path) }, cs.OnSurface)
			if current.Plan.Replaces {
				body(func() string { return a.T("installVfoxReplaces") }, cs.OnSurfaceVariant)
			}
			chosen := func() string { return a.mirror.settings.Get().Environment(model.ID()).VfoxExecutable }
			mui.Show(func() bool { return chosen() != "" && chosen() != plan().Path }, func() {
				body(func() string { return a.T("installVfoxInsteadOf", "path", chosen()) }, cs.OnSurfaceVariant)
			})
		}
		// The rest is for those who look for it: folded under one row, whose chevron turns as it opens.
		mui.Row().Style(s.Margin(gapS, 0, 0, 0)).Children(func() {
			kit.Discloses(kit.Button(k, func() kit.ButtonSpec {
				icon := "expandMore"
				if details.Get() {
					icon = "expandLess"
				}
				return kit.ButtonSpec{
					ID: "install-details", Kind: kit.TextButton, Icon: icon, Label: a.T("installVfoxDetails"),
					OnClick: func() { details.Set(!details.Peek()) },
				}
			}), details.Get, nil)
		})
		kit.Collapsible(k, "install-details-body", details, func() {
			mui.Column().Style(s.Gap(gapM)).Children(func() {
				a.installAdvanced(k, model, advanced, version)
				a.installWays(k, current.Plan.Commands, more)
				page := current.Plan.Page
				mui.Row().Children(func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "release", Kind: kit.TextButton, Icon: "openInNew", Label: a.T("installVfoxRelease"),
							OnClick: func() { a.openURL(page) }}
					})
				})
			})
		})
	})
}

// installWays offers the other ways to install vfox, for a terminal of the environment: first
// those that need no administrator, each with what to know of it and the script to copy, then,
// folded away until a person opens them, those that need one.
func (a *App) installWays(k kit.Ctx, commands []vfoxinstall.Command, more *mui.Signal[bool]) {
	cs := k.Colors()
	var plain, administrator []vfoxinstall.Command
	for _, command := range commands {
		if command.Administrator {
			administrator = append(administrator, command)
		} else {
			plain = append(plain, command)
		}
	}
	if len(plain) > 0 {
		kit.Label(k, func() string { return a.T("installVfoxOrTerminal") }, kit.Type(kit.TitleSmall), cs.OnSurface, kit.Breakable()).
			Style(s.Margin(gapS, 0, 0, 0))
		kit.Label(k, func() string { return a.T("installVfoxNoAdministrator") }, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable())
		for _, command := range plain {
			a.installWay(k, command)
		}
	}
	if len(administrator) == 0 {
		return
	}
	mui.Row().Style(s.Margin(gapS, 0, 0, 0)).Children(func() {
		kit.Discloses(kit.Button(k, func() kit.ButtonSpec {
			icon := "expandMore"
			if more.Get() {
				icon = "expandLess"
			}
			return kit.ButtonSpec{
				ID: "more-ways", Kind: kit.TextButton, Icon: icon, Label: a.T("installVfoxMore"),
				OnClick: func() { more.Set(!more.Peek()) },
			}
		}), more.Get, nil)
	})
	kit.Collapsible(k, "ways", more, func() {
		mui.Column().Style(s.Gap(gapM)).Children(func() {
			for _, command := range administrator {
				a.installWay(k, command)
			}
		})
	})
}

// installWay is a way to install vfox for a terminal: its name, with what a person should know
// of it, and the script that they copy. The script says on a line of its own that it leaves out
// the update mirror of the settings, which is not an https address, so that the person who set
// the mirror knows that the script comes from GitHub.
func (a *App) installWay(k kit.Ctx, command vfoxinstall.Command) {
	cs := k.Colors()
	mui.Column().Key("way:" + command.ID).Style(s.Gap(gapS)).Children(func() {
		mui.Row().Style(s.Gap(gapS), s.Align(s.Center)).Children(func() {
			kit.Icon(k, wayIcon(command), 20, cs.Primary, 0)
			kit.Label(k, func() string {
				switch {
				case command.ID == vfoxinstall.WayScript:
					return a.T("installVfoxScript")
				case command.ID == vfoxinstall.WayScriptSystem:
					return a.T("installVfoxScriptSystem")
				case command.Unsigned:
					return a.T("installVfoxUnsigned", "manager", command.Manager)
				}
				return command.Manager
			}, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable()).Style(s.Grow(1), s.Shrink(1))
		})
		if command.ID == vfoxinstall.WayScript {
			kit.Label(k, func() string {
				note := a.T("installVfoxNoteScript")
				if command.Mirrored {
					note += " " + a.T("installVfoxNoteMirror")
				}
				return note
			}, kit.Type(kit.BodySmall), cs.OnSurfaceVariant, kit.Breakable())
			if command.MirrorLeftOut {
				kit.Label(k, func() string { return a.T("installVfoxNoteMirrorLeftOut") }, kit.Type(kit.BodySmall), cs.OnSurfaceVariant, kit.Breakable())
			}
		}
		a.commandCard(k, "command:"+command.ID, command.Script)
	})
}

// wayIcon is the icon of a way to install vfox: a terminal for the install script that is for one person, a computer for
// the one that is for every user, a package for what a package manager installs.
func wayIcon(command vfoxinstall.Command) string {
	switch command.ID {
	case vfoxinstall.WayScript:
		return "terminal"
	case vfoxinstall.WayScriptSystem:
		return "otherDevices"
	}
	return "install"
}

// installAdvanced is the choice of the release to install, folded away until a person opens it: the latest, or the version
// that they type, which the install script and the install of the application then both take.
func (a *App) installAdvanced(k kit.Ctx, model *state.EnvModel, advanced *mui.Signal[bool], version *mui.Signal[string]) {
	apply := func(text string) {
		if _, err := model.Installer.Choose(text); err != nil {
			a.notify(a.T("installVfoxVersionInvalid"))
		}
	}
	mui.Row().Style(s.Margin(gapS, 0, 0, 0)).Children(func() {
		kit.Discloses(kit.Button(k, func() kit.ButtonSpec {
			icon := "expandMore"
			if advanced.Get() {
				icon = "expandLess"
			}
			return kit.ButtonSpec{
				ID: "advanced", Kind: kit.TextButton, Icon: icon, Label: a.T("installVfoxAdvanced"),
				OnClick: func() { advanced.Set(!advanced.Peek()) },
			}
		}), advanced.Get, nil)
	})
	kit.Collapsible(k, "advanced-choices", advanced, func() {
		kit.TextField(k, func() kit.TextFieldSpec {
			return kit.TextFieldSpec{
				ID: "install-version", Label: a.T("installVfoxVersion"), Hint: a.T("installVfoxVersionHint"), Text: version, Dense: true,
				// Leaving the field chooses what it says, as Enter does: an empty field is the latest version.
				LeadingIcon: "versions", OnSubmit: apply, OnBlur: apply,
			}
		}).Style(s.Width(s.Fill))
	})
}
