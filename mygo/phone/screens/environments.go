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

// The environments that vfox runs in on the computer (the computer itself, its WSL
// distributions, its development containers and its SSH hosts): the strip above the
// tabs that names the chosen one and switches it, the dialog that lists them and
// starts one or connects to it, and what a tab says when vfox cannot run in the
// chosen one.

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// environmentView is what a frame shows of the environments: those of the computer,
// the chosen one, and its vfox, once the computer has said how it is.
type environmentView struct {
	list   remote.Environments
	chosen remote.Environment
	vfox   *remote.VfoxStatus
}

// readEnvironments reads the environments of the computer and the vfox of the chosen
// one: that of its inventory, or what the list says of it until the inventory is read.
func (r *Root) readEnvironments() environmentView {
	list, _ := r.service.Environments().Value()
	id := r.service.Selected()
	view := environmentView{list: list, chosen: remote.Environment{ID: id, Running: true}}
	for _, e := range list.Environments {
		if e.ID == id {
			view.chosen = e
		}
	}
	view.vfox = view.chosen.Vfox
	if inventory, loaded := r.service.Inventory().Value(); loaded {
		view.vfox = &inventory.Vfox
	}
	return view
}

// outdated reports whether the vfox of the chosen environment is too old to change
// anything.
func (v environmentView) outdated() bool {
	return v.vfox != nil && v.vfox.Availability == remote.AvailabilityOutdated
}

// ready reports whether the vfox of the chosen environment runs and is new enough
// for what vfox+ asks of it, as its health and what a plugin finds. The computer
// checks one that does not run again each time it is asked for those, and tells
// of it, which would have the phone ask again, without end.
func (v environmentView) ready() bool {
	return v.vfox != nil && v.vfox.Availability == remote.AvailabilityReady
}

// runs is ready, or a vfox that is too old to change anything, which is read.
func (v environmentView) runs() bool {
	return v.ready() || v.outdated()
}

// stripShown reports whether the strip is worth its room: for another environment than
// the computer, for a computer with others, and for a vfox that cannot change anything.
func (v environmentView) stripShown() bool {
	return v.chosen.ID != remote.LocalEnvironment || len(v.list.Environments) > 1 || v.outdated()
}

// environmentName is what people call an environment.
func environmentName(e remote.Environment) string {
	switch {
	case e.ID == remote.LocalEnvironment:
		return i18n.Text("environmentLocal")
	case e.Name != "":
		return e.Name
	}
	return e.ID
}

// environmentKind is the kind of an environment, which the ID of one that the computer
// no longer lists still says.
func environmentKind(e remote.Environment) string {
	if e.Kind != "" {
		return e.Kind
	}
	kind, _, found := strings.Cut(e.ID, ":")
	if !found {
		return remote.EnvironmentLocal
	}
	return kind
}

// environmentIcon is the icon of the kind of an environment.
func environmentIcon(e remote.Environment) string {
	switch environmentKind(e) {
	case remote.EnvironmentWSL:
		return "envWsl"
	case remote.EnvironmentContainer:
		return "envContainer"
	case remote.EnvironmentSSH:
		return "envSsh"
	}
	return "envLocal"
}

// environmentAbout says what an environment is: its kind, with the image of a
// container, the distribution whose Docker runs it or the destination of an SSH
// host. It is empty for the computer.
func environmentAbout(e remote.Environment) string {
	var parts []string
	switch environmentKind(e) {
	case remote.EnvironmentWSL:
		parts = append(parts, i18n.Text("environmentKindWsl"))
	case remote.EnvironmentContainer:
		parts = append(parts, i18n.Text("environmentKindContainer"))
	case remote.EnvironmentSSH:
		parts = append(parts, i18n.Text("environmentKindSsh"))
	}
	if e.Detail != "" {
		parts = append(parts, e.Detail)
	}
	return strings.Join(parts, " · ")
}

// environmentState says in a few words how an environment is: whether it runs, and the
// vfox there, once something asked for it. It is empty for a computer that has not said
// anything of its vfox.
func environmentState(e remote.Environment, starting bool, vfox *remote.VfoxStatus) string {
	local := e.ID == remote.LocalEnvironment
	switch {
	case starting && isSSH(e):
		return i18n.Text("environmentConnecting")
	case starting:
		return i18n.Text("environmentStarting")
	case !e.Running && isSSH(e) && e.Failure != nil:
		return sshShortFailure(e.Failure.Reason)
	case !e.Running && isSSH(e):
		return i18n.Text("environmentNotConnected")
	case !e.Running && !local:
		return i18n.Text("environmentStopped")
	case vfox == nil && local:
		return ""
	case vfox == nil:
		return i18n.Text("environmentRunning")
	}
	switch vfox.Availability {
	case remote.AvailabilityReady:
		return i18n.Text("homeSubtitle", "version", vfox.Version)
	case remote.AvailabilityOutdated:
		return i18n.Text("environmentOutdated", "version", vfox.Version)
	case remote.AvailabilityNotFound:
		return i18n.Text("environmentNoVfox")
	case remote.AvailabilityBroken:
		if isSSH(e) && e.Failure != nil {
			return sshShortFailure(e.Failure.Reason)
		}
		return i18n.Text("environmentBroken")
	case remote.AvailabilityStopped:
		return i18n.Text("environmentStopped")
	}
	return i18n.Text("environmentChecking")
}

// environmentHealth marks how an environment is.
func environmentHealth(e remote.Environment, starting bool, vfox *remote.VfoxStatus) kit.Health {
	switch {
	case starting:
		return kit.HealthUnknown
	case !e.Running && isSSH(e) && e.Failure != nil:
		return kit.HealthError
	case !e.Running && e.ID != remote.LocalEnvironment:
		return kit.HealthOff
	case vfox == nil:
		return kit.HealthUnknown
	}
	switch vfox.Availability {
	case remote.AvailabilityReady:
		return kit.HealthGood
	case remote.AvailabilityOutdated:
		return kit.HealthWarning
	case remote.AvailabilityNotFound, remote.AvailabilityBroken:
		return kit.HealthError
	case remote.AvailabilityStopped:
		return kit.HealthOff
	}
	return kit.HealthUnknown
}

// environmentStrip is the strip above a tab that names the environment that the tab is
// of, says how it is, and opens the choice of another one.
func (r *Root) environmentStrip(k kit.Ctx, view environmentView) {
	kit.Collapsible(k, "environmentStrip", view.stripShown(), func() {
		e := view.chosen
		starting := r.environmentStarting(e)
		state := environmentState(e, starting, view.vfox)
		// The overview says the version of a vfox that is ready; the strip says what
		// the environment is instead.
		if !starting && view.vfox != nil && view.vfox.Availability == remote.AvailabilityReady {
			state = environmentAbout(e)
		}
		item := kit.ContextSpec{
			ID: "environment", Position: kit.PosSingle, Current: true, Icon: environmentIcon(e), Title: environmentName(e),
			State: state, Health: environmentHealth(e, starting, view.vfox),
		}
		// A vfox that is too old can be updated from every tab.
		if view.outdated() && r.vfoxInstallable(view) {
			item.Below = func() {
				ui.Row(k.Context).Justify(ui.End).Children(func() { r.installVfoxButton(k, view) })
			}
		}
		// Another environment than the computer can always be left.
		if len(view.list.Environments) > 1 || e.ID != remote.LocalEnvironment {
			item.OnClick = r.openEnvironments
			item.Trailing = func() {
				kit.IconButton(k, kit.IconButtonSpec{
					ID: "switchEnvironment", Icon: "envSwitch", Tooltip: i18n.Text("environmentSwitch"), OnClick: r.openEnvironments,
				})
			}
		}
		ui.Column(k.Context).Padding(8, 16, 0, 16).Children(func() {
			kit.ContextItem(k, item)
		})
	})
}

// environmentDown reports whether vfox cannot run in the chosen environment, which
// the tabs then say: another one than the computer that is stopped, is being
// checked, or has no vfox or one that does not work; and the computer without a
// vfox that works, where it can install one. A computer with an older vfox+ shows
// its tabs as before.
func (r *Root) environmentDown(view environmentView) bool {
	if view.vfox == nil || view.vfox.Availability == remote.AvailabilityReady || view.vfox.Availability == remote.AvailabilityOutdated {
		return false
	}
	return view.chosen.ID != remote.LocalEnvironment || r.vfoxInstallable(view)
}

// environmentUnavailable builds, in place of a tab about vfox, why vfox cannot run in
// the chosen environment, and reports whether it did (see environmentDown).
func (r *Root) environmentUnavailable(k kit.Ctx, title string, view environmentView) bool {
	if !r.environmentDown(view) {
		return false
	}
	ui.Column(k.Context).Fill().Children(func() {
		kit.PageHeader(k, title, "", nil)
		ui.Column(k.Context).Grow(1).Shrink(1).Children(func() {
			r.environmentMessage(k, view, func(spec kit.StatusSpec) { statusView(k, spec) })
		})
	})
	return true
}

// environmentMessage says why vfox cannot run in the chosen environment, with the
// button that installs vfox where the computer can, and the one that starts the
// environment, connects to it or tries again, which has the computer look for its
// environments again and so check vfox again. show draws the message.
func (r *Root) environmentMessage(k kit.Ctx, view environmentView, show func(kit.StatusSpec)) {
	if r.sshMessage(k, view, show) {
		return
	}
	e := view.chosen
	local := e.ID == remote.LocalEnvironment
	named := environmentName(e)
	retry := func() {
		kit.Button(k, kit.ButtonSpec{
			ID: "environmentRetry", Kind: kit.TonalButton, Label: i18n.Text("actionRetry"), Icon: "retry", OnClick: r.refreshEnvironments,
		})
	}
	services := k.Services()
	actions := func() []func() {
		actions := []func(){retry}
		if r.vfoxInstallable(view) {
			actions = []func(){func() { r.installVfoxButton(k, view) }, retry}
		}
		if local {
			// The computer's page offers the guide, as the desktop's does.
			actions = append(actions, func() {
				kit.Button(k, kit.ButtonSpec{
					ID: "installGuide", Kind: kit.TextButton, Icon: "openInNew", Label: i18n.Text("vfoxInstallGuide"),
					OnClick: func() { services.OpenURL(vfoxGuide) },
				})
			})
		}
		return actions
	}
	switch view.vfox.Availability {
	case remote.AvailabilityStopped:
		show(kit.StatusSpec{
			Icon: environmentIcon(e), Title: i18n.Text("environmentStoppedTitle", "name", named), Body: i18n.Text("environmentStoppedBody"),
			Actions: []func(){func() { r.environmentStartButton(k, e) }},
		})
	case remote.AvailabilityNotFound:
		// The path of vfox is set on the computer, which the phone does not change: the
		// words of the desktop say to set it in the settings, which are its own.
		title, body := i18n.Text("environmentNoVfoxTitle", "name", named), i18n.Text("phoneEnvironmentNoVfoxBody")
		if local {
			title, body = i18n.Text("phoneVfoxMissingTitle"), i18n.Text("phoneVfoxMissingBody")
		}
		show(kit.StatusSpec{Icon: "notFound", Title: title, Body: body, Actions: actions()})
	case remote.AvailabilityBroken:
		title, body := i18n.Text("environmentBrokenTitle", "name", named), view.vfox.Error
		if local {
			// What vfox said, and, as on the web, where another vfox is chosen: in the
			// settings of the computer, which the phone does not change.
			title, body = i18n.Text("phoneVfoxBrokenTitle"), i18n.Text("phoneVfoxPathOnComputer")
			if view.vfox.Error != "" {
				body = view.vfox.Error + "\n\n" + body
			}
		}
		show(kit.StatusSpec{Icon: "error", IsError: true, Title: title, Body: body, Actions: actions()})
	default:
		kit.LoadingMessage(k, "", i18n.Text("environmentChecking"))
	}
}

// environmentStartButton starts an environment that does not run, or connects to
// an SSH host, which only the user asks for.
func (r *Root) environmentStartButton(k kit.Ctx, e remote.Environment) {
	starting := r.environmentStarting(e)
	label, busy, icon := "environmentStart", "environmentStarting", "envStart"
	if isSSH(e) {
		label, busy, icon = "environmentConnect", "environmentConnecting", "envConnect"
	}
	if starting {
		label = busy
	}
	kit.Button(k, kit.ButtonSpec{
		ID: "start/" + e.ID, Kind: kit.FilledButton, Label: i18n.Text(label), Icon: icon, Disabled: starting,
		OnClick: func() { r.startEnvironment(e) },
	})
}

// openEnvironments opens the dialog that chooses the environment that the phone shows,
// and starts one that does not run.
func (r *Root) openEnvironments() {
	r.showComputerDialog(r.env, "environments", func(c kit.Ctx, close func()) kit.DialogSpec {
		list, _ := r.service.Environments().Value()
		return kit.DialogSpec{
			Icon:  "envSwitch",
			Title: i18n.Text("environmentTitle"),
			Content: func() {
				r.environmentChoices(c, list, close)
			},
			Actions: []func(){
				func() {
					kit.Button(c, kit.ButtonSpec{
						ID: "environmentsRefresh", Kind: kit.TextButton, Label: i18n.Text("actionRefresh"), Icon: "refresh",
						Disabled: list.Discovering, OnClick: r.refreshEnvironments,
					})
				},
				func() {
					kit.Button(c, kit.ButtonSpec{ID: "environmentsClose", Kind: kit.TextButton, Label: i18n.Text("actionClose"), OnClick: close})
				},
			},
		}
	})
}

// environmentChoices lists the environments of the dialog, and says when the computer
// is looking for them.
func (r *Root) environmentChoices(c kit.Ctx, list remote.Environments, close func()) {
	ui.Column(c.Context).Gap(8).Children(func() {
		if list.Discovering {
			ui.Row(c.Key("discovering")).Gap(12).AlignItems(ui.Center).Children(func() {
				kit.LoadingIndicator(c, kit.LoadingSpec{ID: "discovering", Size: 24, Label: i18n.Text("environmentDiscovering")})
				kit.Label(c, i18n.Text("environmentDiscovering"), kit.Type(kit.BodyMedium), c.Colors().OnSurfaceVariant).Grow(1).Shrink(1)
			})
		}
		ui.Scroll(c.Context).MaxHeight(360).Children(func() {
			ui.Column(c.Context).Gap(2).Children(func() {
				for i, e := range list.Environments {
					r.environmentChoice(c, e, kit.PositionOf(i, len(list.Environments)), close)
				}
			})
		})
	})
}

// environmentChoice is an environment of the dialog: its kind and its state, with the
// button that starts one that does not run. Choosing it shows its vfox.
func (r *Root) environmentChoice(c kit.Ctx, e remote.Environment, position kit.Position, close func()) {
	chosen := e.ID == r.service.Selected()
	starting := r.environmentStarting(e)
	kit.ContextItem(c, kit.ContextSpec{
		ID: e.ID, Position: position, Selected: chosen, Current: chosen, Icon: environmentIcon(e), Title: environmentName(e),
		About: environmentAbout(e), State: environmentState(e, starting, e.Vfox), Health: environmentHealth(e, starting, e.Vfox),
		Trailing: func() {
			switch {
			case !e.Running && e.ID != remote.LocalEnvironment:
				r.environmentStartButton(c, e)
			case chosen:
				kit.Icon(c, "check", 24, c.Colors().Primary, 0)
			}
		},
		OnClick: func() {
			r.service.SelectEnvironment(e.ID)
			close()
		},
	})
}

// environmentStarting reports whether an environment is being started: the phone asked
// for it and waits for the answer, or the computer says so.
func (r *Root) environmentStarting(e remote.Environment) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return e.Starting || r.starting[e.ID]
}

// startEnvironment asks the computer to start the environment e, or to connect to
// it, once at a time.
func (r *Root) startEnvironment(e remote.Environment) {
	id := e.ID
	r.mu.Lock()
	if r.starting[id] {
		r.mu.Unlock()
		return
	}
	if r.starting == nil {
		r.starting = map[string]bool{}
	}
	r.starting[id] = true
	r.mu.Unlock()
	r.Do(func(ctx context.Context) error {
		err := r.service.StartEnvironment(ctx, id)
		// Why a host could not be connected to is told apart from the other failures.
		unconnected := isSSH(e) && errors.Is(err, remote.ErrUnavailable)
		r.mu.Lock()
		delete(r.starting, id)
		if unconnected {
			r.unconnected = append(r.unconnected, e)
		}
		r.mu.Unlock()
		r.invalidate()
		if unconnected {
			return nil
		}
		return err
	}, "")
}

// leaveAGoneEnvironment shows the computer, and says so, when the computer lists the
// chosen environment no longer, once it has looked for them: such as a container that
// was removed. The pages above the tabs, which were of it, close.
func (r *Root) leaveAGoneEnvironment(k kit.Ctx) {
	if r.app.Screen() != app.ScreenTabs {
		return
	}
	list, loaded := r.service.Environments().Value()
	id := r.service.Selected()
	if !loaded || list.Discovering || id == remote.LocalEnvironment ||
		slices.ContainsFunc(list.Environments, func(e remote.Environment) bool { return e.ID == id }) {
		return
	}
	r.service.SelectEnvironment(remote.LocalEnvironment)
	r.app.SelectTab(r.app.Tab())
	k.Env.ShowSnackbar(kit.Snack{Text: i18n.Text("phoneEnvGone")})
}

// refreshEnvironments has the computer look for the environments again, which checks
// vfox again where it did not work.
func (r *Root) refreshEnvironments() {
	r.Do(r.service.RefreshEnvironments, "")
}

// taskPlace names the environment of a task, for a computer with more than one; it is
// empty for a computer with only its own.
func (r *Root) taskPlace(task remote.Task) string {
	list, _ := r.service.Environments().Value()
	if len(list.Environments) < 2 {
		return ""
	}
	id := task.Environment
	if id == "" {
		id = remote.LocalEnvironment
	}
	for _, e := range list.Environments {
		if e.ID == id {
			return environmentName(e)
		}
	}
	return environmentName(remote.Environment{ID: id})
}
