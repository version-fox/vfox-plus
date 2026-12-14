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

// Installing vfox in an environment that has none, one that does not work or one
// that is too old: the button beside what says so, and the dialog that says what
// the computer would install where, has it installed once the person agrees and
// shows how far it is, with the other ways for a terminal, those that need no
// administrator first and the others behind "more ways"
// (docs/en/dev/ui-spec.md#installing-vfox). The computer installs it, and goes on
// when the dialog is closed.

import (
	"context"
	"math"
	"reflect"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// vfoxGuide is the guide of vfox on installing it.
const vfoxGuide = "https://vfox.dev/guides/quick-start.html"

// vfoxInstallable returns whether the phone offers to install vfox in the environment
// that view shows, which a binding follows: where it has no vfox, one that is too old,
// or one that does not work in an environment that the computer reached, on a computer
// that can install it.
func (r *Root) vfoxInstallable(k kit.Ctx, view func() environmentView) func() bool {
	// The computer is asked whether it installs vfox in the environment shown, only
	// where the phone would offer it.
	wanted := func() (string, bool) {
		v := view()
		return v.chosen.ID, vfoxWanted(v)
	}
	can := r.src.canInstall.followIf(k, wanted)
	return func() bool {
		if _, ok := wanted(); !ok {
			return false
		}
		installs, _ := can().Value()
		return installs
	}
}

// vfoxWanted reports whether the environment of view lacks a vfox that works: it has
// none, one that is too old, or one that does not work in an environment that the
// computer reached.
func vfoxWanted(v environmentView) bool {
	if v.vfox == nil {
		return false
	}
	switch v.vfox.Availability {
	case remote.AvailabilityNotFound, remote.AvailabilityOutdated:
		return true
	case remote.AvailabilityBroken:
		// The computer says how the shells of another environment activate vfox once it
		// has reached it.
		return v.chosen.ID == remote.LocalEnvironment || len(v.vfox.Activations) > 0
	}
	return false
}

// installVfoxButton is the button that opens the dialog that installs vfox in the
// chosen environment, or updates it where it is too old.
func (r *Root) installVfoxButton(k kit.Ctx, view func() environmentView) {
	kit.Button(k, func() kit.ButtonSpec {
		v := view()
		id, update := v.chosen.ID, v.outdated()
		label := tr("installVfox")
		if update {
			label = tr("installVfoxUpdate")
		}
		return kit.ButtonSpec{
			ID: "installVfox", Kind: kit.FilledButton, Icon: "install", Label: label,
			OnClick: func() { r.openInstallVfox(id, update) },
		}
	})
}

// installDialog is what the dialog that installs vfox keeps while it is open.
type installDialog struct {
	// environment is the ID of the environment that vfox is installed in.
	environment string
	// update says that vfox is there already, and too old.
	update bool
	// copied is the command of a way that was copied last.
	copied *shellState
	// more says that the ways that need an administrator are shown, which a person
	// opens.
	more *ui.Signal[bool]
	// advanced says that the choice of the version is shown, and version is what is typed in it.
	advanced *ui.Signal[bool]
	version  *ui.Signal[string]
	// asking is set while the computer is asked to install.
	asking *ui.Signal[bool]
	// told says that the computer has said where installing stands, and replanned
	// that it was asked to look again, since it told of an install that vfox has
	// not outlived. Only the main thread reads them.
	told, replanned bool
}

// installShownState is what the dialog shows: what the computer answered, the
// installer of the answer, and the phase that the dialog shows it in.
type installShownState struct {
	res     app.Resource[remote.Installer]
	current remote.Installer
	phase   string
}

// openInstallVfox opens the dialog that installs vfox in the environment with id,
// which says what the computer says of it then, and updates it where update is
// set.
func (r *Root) openInstallVfox(id string, update bool) {
	r.service.ForgetInstaller(id)
	r.src.installer.sync()
	dialog := &installDialog{
		environment: id, update: update, copied: newShellState(), more: ui.NewSignal(false), advanced: ui.NewSignal(false), version: ui.NewSignal(""), asking: ui.NewSignal(false),
	}
	r.showDialog(r.env, "installVfox/"+id, func(c kit.Ctx, close func()) kit.DialogSpec {
		return r.installVfoxDialog(c, dialog, close)
	})
}

// installUnanswered is the phase of the dialog while the computer has not said
// where installing stands, and why it has not is known.
const installUnanswered = ""

// installVfoxDialog is the dialog, made once as it opens. It closes where the phone
// shows another environment, such as when the computer lists its own no longer, or no
// computer.
func (r *Root) installVfoxDialog(c kit.Ctx, d *installDialog, close func()) kit.DialogSpec {
	ui.Watch(func() bool {
		return r.screen.Get() != app.ScreenTabs || r.place.Get().Environment != d.environment
	}, func(gone, _ bool) {
		if gone {
			close()
		}
	})
	res := r.src.installer.use(c, d.environment)
	shown := ui.NewSignalFunc(installShownState{phase: remote.InstallPlanning}, func(a, b installShownState) bool {
		return reflect.DeepEqual(a, b)
	})
	// What the computer answers is shown as installShown says, which may have the
	// computer look again.
	ui.WatchFunc(res.Get, func(res, _ app.Resource[remote.Installer]) {
		current, phase := r.installShown(d, res)
		shown.Set(installShownState{res: res, current: current, phase: phase})
	}, func(a, b app.Resource[remote.Installer]) bool { return reflect.DeepEqual(a, b) })
	phase := ui.NewMemo(func() string { return shown.Get().phase })
	title := func() string {
		if d.update {
			return tr("installVfoxUpdateTitle")
		}
		return tr("installVfoxTitle")
	}
	confirm := func(label func() string, click func()) {
		kit.Button(c, func() kit.ButtonSpec {
			return kit.ButtonSpec{ID: "confirm", Kind: kit.FilledButton, Label: label(), Disabled: d.asking.Get(), OnClick: click}
		})
	}
	return kit.DialogSpec{
		Icon: "install", TitleFunc: title, MaxWidth: 560,
		Actions: []func(){
			func() {
				kit.Button(c, func() kit.ButtonSpec {
					dismiss := tr("actionClose")
					if p := phase.Get(); p == remote.InstallPlanning || p == remote.InstallPlanned {
						dismiss = tr("actionCancel")
					}
					return kit.ButtonSpec{ID: "dismiss", Kind: kit.TextButton, Label: dismiss, OnClick: close}
				})
			},
			func() {
				ui.DynamicOn(phase.Get, func(p string) {
					switch {
					case p == installUnanswered:
						confirm(msg("actionRetry"), func() {
							d.told, d.replanned = false, false
							r.service.ForgetInstaller(d.environment)
						})
					case p == remote.InstallPlanned:
						confirm(msg("installVfoxConfirm"), func() { r.installVfox(d, shown.Peek().current.Plan.Version) })
					case p == remote.InstallFailed:
						confirm(msg("actionRetry"), func() { r.retryInstallVfox(d, shown.Peek().current.Plan) })
					case p == remote.InstallDone && d.environment == remote.LocalEnvironment:
						confirm(msg("installVfoxTerminals"), func() {
							close()
							r.showTerminals()
						})
					}
				})
			},
		},
		Content: func() { r.installVfoxContent(c, d, shown.Get, phase.Get) },
	}
}

// installShown is what the dialog shows of the installer that the computer
// answered, and the phase it shows it in: one of those of remote.Installer, where
// what the phase needs is known, or installUnanswered. A look for a release that
// failed before the dialog opened is made again, which the computer does only when
// asked to; and so, once, is the look for an install that is done where vfox is
// gone or too old again. The dialog calls it as the answer changes.
func (r *Root) installShown(d *installDialog, res app.Resource[remote.Installer]) (remote.Installer, string) {
	current, answered := res.Value()
	switch {
	case !answered && res.Err() != nil:
		return current, installUnanswered
	case !answered:
		return current, remote.InstallPlanning
	}
	first := !d.told
	d.told = true
	switch current.Phase {
	case remote.InstallFailed:
		if first && current.Plan == nil {
			r.service.ReplanInstaller(d.environment)
			return current, remote.InstallPlanning
		}
		return current, current.Phase
	case remote.InstallDone:
		switch current.Vfox.Availability {
		case remote.AvailabilityNotFound, remote.AvailabilityBroken, remote.AvailabilityOutdated:
			if !d.replanned {
				d.replanned = true
				r.service.ReplanInstaller(d.environment)
			}
			return current, remote.InstallPlanning
		}
	case remote.InstallPlanned, remote.InstallDownloading, remote.InstallWriting:
	default:
		return current, remote.InstallPlanning
	}
	if current.Plan == nil {
		return current, remote.InstallPlanning
	}
	return current, current.Phase
}

// installVfox has the computer install the release of version that it planned,
// once at a time.
func (r *Root) installVfox(d *installDialog, version string) {
	if d.asking.Peek() {
		return
	}
	d.asking.Set(true)
	r.Do(func(ctx context.Context) error {
		defer r.later(func() { d.asking.Set(false) })
		return r.service.InstallVfox(ctx, d.environment, version)
	}, "")
}

// retryInstallVfox tries again what failed: the install of the release planned,
// or the look for one where there is none.
func (r *Root) retryInstallVfox(d *installDialog, plan *remote.InstallPlan) {
	if plan == nil {
		r.service.ReplanInstaller(d.environment)
		return
	}
	r.installVfox(d, plan.Version)
}

// installVfoxContent is what the dialog says in the phase shown, which it is made
// anew for, and why the computer did not answer the last time it was asked.
func (r *Root) installVfoxContent(c kit.Ctx, d *installDialog, shown func() installShownState, phase func() string) {
	cs := c.Colors()
	say := func(text func() string, color kit.Color) {
		kit.Label(c, text, kit.Type(kit.BodyMedium), color, kit.Breakable())
	}
	failure := func() string {
		if err := shown().res.Err(); err != nil {
			return sdkErrorText(err)
		}
		return ""
	}
	plan := ui.NewMemoFunc(func() *remote.InstallPlan { return shown().current.Plan }, func(a, b *remote.InstallPlan) bool {
		return reflect.DeepEqual(a, b)
	})
	ui.Column().Style(s.Gap(12)).Children(func() {
		ui.DynamicOn(phase, func(p string) {
			current := ui.Untrack(shown).current
			switch p {
			case installUnanswered:
				return
			case remote.InstallPlanning:
				ui.Row().Key("looking").Style(s.Gap(12), s.Align(s.Center)).Children(func() {
					looking := msg("installVfoxLooking")
					kit.LoadingIndicator(c, func() kit.LoadingSpec { return kit.LoadingSpec{ID: "installLooking", Size: 32, Label: looking()} })
					kit.Label(c, looking, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable()).Style(s.Grow(1), s.Shrink(1))
				})
			case remote.InstallDownloading:
				// How far it is follows the computer, in place.
				text := func() string {
					current := shown().current
					text := tr("installVfoxDownloading", "version", planVersion(current))
					if current.Progress != nil {
						text += " " + strconv.Itoa(int(math.Floor(*current.Progress*100))) + "%"
					}
					return text
				}
				kit.Label(c, text, kit.Type(kit.BodyMedium), cs.OnSurface, kit.Breakable())
				kit.WavyProgress(c, func() kit.WavySpec {
					current := shown().current
					value, known := 0.0, current.Progress != nil
					if known {
						value = *current.Progress
					}
					return kit.WavySpec{ID: "installProgress", Value: value, Indeterminate: !known, Label: text()}
				})
			case remote.InstallWriting:
				path := current.Plan.Path
				text := func() string { return tr("installVfoxWriting", "path", path) }
				say(text, cs.OnSurface)
				kit.WavyProgress(c, func() kit.WavySpec { return kit.WavySpec{ID: "installProgress", Indeterminate: true, Label: text()} })
			case remote.InstallDone:
				version, path := current.Plan.Version, current.Plan.Path
				say(func() string { return tr("installVfoxDone", "version", version, "path", path) }, cs.OnSurface)
				if d.environment == remote.LocalEnvironment {
					say(msg("phoneInstallVfoxActivate"), cs.OnSurfaceVariant)
				}
			default:
				if p == remote.InstallFailed {
					kit.Label(c, func() string {
						reason := shown().current.Error
						if reason == "" {
							reason = tr("phoneFailed")
						}
						return reason
					}, kit.Type(kit.BodyMedium), cs.Error, kit.Breakable())
				}
				ui.Dynamic(func() {
					if plan := plan.Get(); plan != nil {
						r.installVfoxPlan(c, d, *plan, p == remote.InstallPlanned)
					}
				})
			}
		})
		ui.Show(func() bool { return failure() != "" }, func() {
			kit.Label(c, failure, kit.Type(kit.BodyMedium), cs.Error, kit.Breakable())
		})
	})
}

// planVersion is the version that an installer plans, "" without a plan.
func planVersion(installer remote.Installer) string {
	if installer.Plan == nil {
		return ""
	}
	return installer.Plan.Version
}

// installVfoxPlan says what installing does, where it waits for the person
// (planned), and offers the other ways to install vfox, which a person runs in a
// terminal of the environment, and the page of the release, which the phone opens.
func (r *Root) installVfoxPlan(c kit.Ctx, d *installDialog, plan remote.InstallPlan, planned bool) {
	cs := c.Colors()
	say := func(text func() string, color kit.Color) {
		kit.Label(c, text, kit.Type(kit.BodyMedium), color, kit.Breakable())
	}
	if planned {
		say(func() string { return tr("installVfoxPlan", "version", plan.Version, "path", plan.Path) }, cs.OnSurface)
		if plan.Replaces {
			say(msg("installVfoxReplaces"), cs.OnSurfaceVariant)
		}
		// The chosen environment is that of the dialog.
		settings := r.src.settings.use(c, one{})
		instead := func() string {
			if settings, loaded := settings.Get().Value(); loaded && settings.VfoxExecutable != "" && settings.VfoxExecutable != plan.Path {
				return tr("installVfoxInsteadOf", "path", settings.VfoxExecutable)
			}
			return ""
		}
		ui.Show(func() bool { return instead() != "" }, func() {
			kit.Label(c, instead, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable())
		})
	}
	r.installVfoxWays(c, d, plan.Commands)
	window := ui.Current()
	ui.Row().Children(func() {
		kit.Button(c, func() kit.ButtonSpec {
			return kit.ButtonSpec{
				ID: "release", Kind: kit.TextButton, Icon: "openInNew", Label: tr("installVfoxRelease"),
				OnClick: func() { r.sdkOpenLink(window, plan.Page) },
			}
		})
	})
}

// installVfoxWays offers the ways to install vfox in a terminal: first those that need no
// administrator, each with what to know of it and the script to copy, then, folded away
// until a person opens them, those that need one. A computer with an older vfox+ names no
// way and none that needs an administrator: its commands are listed as it listed them,
// which does not say that they need none.
func (r *Root) installVfoxWays(c kit.Ctx, d *installDialog, commands []remote.PackageCommand) {
	cs := c.Colors()
	r.installVfoxAdvanced(c, d)
	var plain, administrator []remote.PackageCommand
	named := false
	for _, command := range commands {
		named = named || command.ID != ""
		if command.Administrator {
			administrator = append(administrator, command)
		} else {
			plain = append(plain, command)
		}
	}
	if len(plain) > 0 {
		kit.Label(c, msg("installVfoxOrTerminal"), kit.Type(kit.TitleSmall), cs.OnSurface, kit.Heading(), kit.Breakable()).
			Style(s.Margin(4, 0, 0, 0))
		if named {
			kit.Label(c, msg("installVfoxNoAdministrator"), kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable())
		}
		for _, command := range plain {
			r.installVfoxWay(c, d, command)
		}
	}
	if len(administrator) == 0 {
		return
	}
	ui.Row().Key("more").Style(s.Margin(4, 0, 0, 0)).Children(func() {
		kit.Discloses(kit.Button(c, func() kit.ButtonSpec {
			icon := "expandMore"
			if d.more.Get() {
				icon = "expandLess"
			}
			return kit.ButtonSpec{
				ID: "moreWays", Kind: kit.TextButton, Icon: icon, Label: tr("installVfoxMore"),
				OnClick: func() { d.more.Set(!d.more.Peek()) },
			}
		}), d.more.Get, expandedWords)
	})
	kit.Collapsible(c, "ways", d.more, func() {
		ui.Column().Style(s.Gap(12)).Children(func() {
			for _, command := range administrator {
				r.installVfoxWay(c, d, command)
			}
		})
	})
}

// installVfoxWay is a way to install vfox for a terminal: its name, with what a person
// should know of it, and the script that they copy. The script says on a line of its own
// that it leaves out the update mirror of the computer's settings, which is not an https
// address, so that the person who set the mirror knows that the script comes from GitHub.
func (r *Root) installVfoxWay(c kit.Ctx, d *installDialog, command remote.PackageCommand) {
	cs := c.Colors()
	name := func() string {
		switch {
		case command.ID == "script":
			return tr("installVfoxScript")
		case command.ID == "script-system":
			return tr("installVfoxScriptSystem")
		case command.Unsigned:
			return tr("installVfoxUnsigned", "manager", command.Manager)
		}
		return command.Manager
	}
	ui.Column().Key("command/" + command.ID + "/" + command.Manager).Style(s.Gap(4)).Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			kit.Icon(c, wayIcon(command.ID), 20, cs.Primary, 0)
			kit.Label(c, name, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable()).Style(s.Grow(1), s.Shrink(1))
		})
		if command.ID == "script" {
			note := func() string {
				note := tr("installVfoxNoteScript")
				if command.Mirrored {
					note += " " + tr("installVfoxNoteMirror")
				}
				return note
			}
			kit.Label(c, note, kit.Type(kit.BodySmall), cs.OnSurfaceVariant, kit.Breakable())
			if command.MirrorLeftOut {
				kit.Label(c, msg("installVfoxNoteMirrorLeftOut"), kit.Type(kit.BodySmall), cs.OnSurfaceVariant, kit.Breakable())
			}
		}
		r.copyCommand(c, "command", name, 0, command.Script, d.copied)
	})
}

// showTerminals shows the shells of the computer, which are on the overview.
func (r *Root) showTerminals() {
	r.app.SelectTab(app.TabOverview)
	r.terminalsAsked.Set(true)
}

// wayIcon is the icon of a way to install vfox: a terminal for the script of one person, a computer for the script of every
// user, a package for what a package manager installs.
func wayIcon(id string) string {
	switch id {
	case "script":
		return "terminal"
	case "script-system":
		return "otherDevices"
	}
	return "install"
}

// installVfoxAdvanced is the choice of the release to install, folded away until a person opens it.
func (r *Root) installVfoxAdvanced(c kit.Ctx, d *installDialog) {
	apply := func(text string) { r.service.ChooseInstaller(d.environment, strings.TrimSpace(text)) }
	ui.Row().Key("advanced").Style(s.Margin(4, 0, 0, 0)).Children(func() {
		kit.Discloses(kit.Button(c, func() kit.ButtonSpec {
			icon := "expandMore"
			if d.advanced.Get() {
				icon = "expandLess"
			}
			return kit.ButtonSpec{
				ID: "advanced", Kind: kit.TextButton, Icon: icon, Label: tr("installVfoxAdvanced"),
				OnClick: func() { d.advanced.Set(!d.advanced.Peek()) },
			}
		}), d.advanced.Get, expandedWords)
	})
	kit.Collapsible(c, "advanced-choices", d.advanced, func() {
		kit.TextField(c, func() kit.TextFieldSpec {
			return kit.TextFieldSpec{
				ID: "installVersion", Label: tr("installVfoxVersion"), Hint: tr("installVfoxVersionHint"), Text: d.version, Dense: true,
				LeadingIcon: "versions", OnSubmit: apply, OnBlur: func(text string) {
					if strings.TrimSpace(text) != "" {
						apply(text)
					}
				},
			}
		}).Style(s.Width(s.Fill))
	})
}
