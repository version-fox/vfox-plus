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

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/vfoxinstall"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// installButton opens the dialog that installs vfox in the environment of model,
// or that updates it where it is too old.
func (a *App) installButton(k kit.Ctx, model *state.EnvModel, kind kit.ButtonKind) {
	label := a.T("installVfox")
	if model.Vfox.Availability() == state.VfoxOutdated {
		label = a.T("installVfoxUpdate")
	}
	kit.Button(k, kit.ButtonSpec{ID: "install-vfox", Kind: kind, Icon: "install", Label: label, OnClick: func() { a.askInstallVfox(model) }})
}

// askInstallVfox looks for the latest release of vfox and shows what installing
// it in the environment of model does.
func (a *App) askInstallVfox(model *state.EnvModel) {
	update := model.Vfox.Availability() == state.VfoxOutdated
	// Looking again, since what was planned before may have changed.
	if phase := model.Installer.State().Phase; !phase.Busy() {
		model.Installer.Plan(phase != state.InstallIdle)
	}
	// Whether the ways that need an administrator are shown, which a person opens.
	more := new(bool)
	a.env.ShowDialog("install-vfox", func(k kit.Ctx, closeDialog func()) kit.DialogSpec {
		current := model.Installer.State()
		title := a.T("installVfoxTitle")
		if update {
			title = a.T("installVfoxUpdateTitle")
		}
		spec := kit.DialogSpec{
			Icon: "install", Title: title, MaxWidth: 560,
			Content: func() { a.installContent(k, model, current, more) },
		}
		button := func(id string, kind kit.ButtonKind, label string, click func()) func() {
			return func() {
				kit.Button(k, kit.ButtonSpec{ID: id, Kind: kind, Label: label, OnClick: click})
			}
		}
		dismiss := a.T("actionClose")
		if current.Phase == state.InstallIdle || current.Phase == state.InstallPlanning || current.Phase == state.InstallPlanned {
			dismiss = a.T("actionCancel")
		}
		spec.Actions = []func(){button("cancel", kit.TextButton, dismiss, closeDialog)}
		switch {
		case current.Phase == state.InstallPlanned:
			spec.Actions = append(spec.Actions, button("confirm", kit.FilledButton, a.T("installVfoxConfirm"), func() {
				if _, err := model.Installer.Install(current.Plan.Version); err != nil {
					a.notify(describeError(err))
				}
			}))
		case current.Phase == state.InstallFailed:
			spec.Actions = append(spec.Actions, button("confirm", kit.FilledButton, a.T("actionRetry"), func() {
				if current.Plan != nil {
					if _, err := model.Installer.Install(current.Plan.Version); err == nil {
						return
					}
				}
				model.Installer.Plan(true)
			}))
		case current.Phase == state.InstallDone && model.Local():
			spec.Actions = append(spec.Actions, button("confirm", kit.FilledButton, a.T("installVfoxTerminals"), func() {
				closeDialog()
				a.navigate(destOverview)
			}))
		}
		return spec
	})
}

// installContent is what the dialog says in each phase; more says whether the ways that
// need an administrator are shown.
func (a *App) installContent(k kit.Ctx, model *state.EnvModel, current state.InstallState, more *bool) {
	cs := k.Colors()
	body := func(text string, color mui.Color) {
		kit.Label(k, text, kit.Type(kit.BodyMedium), color, kit.Breakable())
	}
	mui.Column(k.Context).Gap(gapM).Children(func() {
		switch current.Phase {
		case state.InstallIdle, state.InstallPlanning:
			mui.Row(k.Context).Gap(gapM).AlignItems(mui.Center).Children(func() {
				kit.LoadingIndicator(k, kit.LoadingSpec{ID: "install-planning", Size: 32, Label: a.T("installVfoxLooking")})
				kit.Label(k, a.T("installVfoxLooking"), kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable()).Grow(1).Shrink(1)
			})
			return
		case state.InstallDownloading:
			progress := 0.0
			text := a.T("installVfoxDownloading", "version", current.Plan.Version)
			if current.Progress >= 0 {
				progress = current.Progress
				text += " " + itoa(int(math.Floor(progress*100))) + "%"
			}
			body(text, cs.OnSurface)
			kit.WavyProgress(k, kit.WavySpec{ID: "install-progress", Value: progress, Indeterminate: current.Progress < 0, Label: text})
			return
		case state.InstallWriting:
			text := a.T("installVfoxWriting", "path", current.Plan.Path)
			body(text, cs.OnSurface)
			kit.WavyProgress(k, kit.WavySpec{ID: "install-progress", Indeterminate: true, Label: text})
			return
		case state.InstallDone:
			body(a.T("installVfoxDone", "version", current.Plan.Version, "path", current.Plan.Path), cs.OnSurface)
			if model.Local() {
				body(a.T("installVfoxActivate"), cs.OnSurfaceVariant)
			}
			return
		case state.InstallFailed:
			var unsaved *state.SettingsNotSavedError
			if errors.As(current.Err, &unsaved) && current.Plan != nil {
				// vfox is installed and runs: what failed is keeping the choice of it.
				body(a.T("installVfoxDone", "version", current.Plan.Version, "path", current.Plan.Path), cs.OnSurface)
				body(a.T("settingsNotSaved", "reason", describeError(unsaved.Err)), cs.Error)
			} else {
				body(describeError(current.Err), cs.Error)
			}
		}
		plan := current.Plan
		if plan == nil {
			return
		}
		if current.Phase == state.InstallPlanned {
			body(a.T("installVfoxPlan", "version", plan.Version, "path", plan.Path), cs.OnSurface)
			if plan.Replaces {
				body(a.T("installVfoxReplaces"), cs.OnSurfaceVariant)
			}
			if chosen := model.Preference().VfoxExecutable; chosen != "" && chosen != plan.Path {
				body(a.T("installVfoxInsteadOf", "path", chosen), cs.OnSurfaceVariant)
			}
		}
		a.installWays(k, plan.Commands, more)
		page := plan.Page
		mui.Row(k.Context).Children(func() {
			kit.Button(k, kit.ButtonSpec{ID: "release", Kind: kit.TextButton, Icon: "openInNew", Label: a.T("installVfoxRelease"),
				OnClick: func() { a.openURL(page) }})
		})
	})
}

// installWays offers the other ways to install vfox, for a terminal of the environment: first
// those that need no administrator, each with what to know of it and the script to copy, then,
// folded away until a person opens them, those that need one.
func (a *App) installWays(k kit.Ctx, commands []vfoxinstall.Command, more *bool) {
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
		kit.Label(k, a.T("installVfoxOrTerminal"), kit.Type(kit.TitleSmall), cs.OnSurface, kit.Breakable()).Margin(gapS, 0, 0, 0)
		kit.Label(k, a.T("installVfoxNoAdministrator"), kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable())
		for _, command := range plain {
			a.installWay(k, command)
		}
	}
	if len(administrator) == 0 {
		return
	}
	icon := "expandMore"
	if *more {
		icon = "expandLess"
	}
	mui.Row(k.Context).Margin(gapS, 0, 0, 0).Children(func() {
		kit.Button(k, kit.ButtonSpec{
			ID: "more-ways", Kind: kit.TextButton, Icon: icon, Label: a.T("installVfoxMore"),
			OnClick: func() { *more = !*more },
		})
	})
	kit.Collapsible(k, "ways", *more, func() {
		mui.Column(k.Context).Gap(gapM).Children(func() {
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
	name := command.Manager
	switch {
	case command.ID == vfoxinstall.WayScript:
		name = a.T("installVfoxScript")
	case command.Unsigned:
		name = a.T("installVfoxUnsigned", "manager", name)
	}
	mui.Column(k.Key("way:" + command.ID)).Gap(gapS).Children(func() {
		kit.Label(k, name, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable())
		if command.ID == vfoxinstall.WayScript {
			note := a.T("installVfoxNoteScript")
			if command.Mirrored {
				note += " " + a.T("installVfoxNoteMirror")
			}
			kit.Label(k, note, kit.Type(kit.BodySmall), cs.OnSurfaceVariant, kit.Breakable())
			if command.MirrorLeftOut {
				kit.Label(k, a.T("installVfoxNoteMirrorLeftOut"), kit.Type(kit.BodySmall), cs.OnSurfaceVariant, kit.Breakable())
			}
		}
		a.commandCard(k, "command:"+command.ID, command.Script)
	})
}
