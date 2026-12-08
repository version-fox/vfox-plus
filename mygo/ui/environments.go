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

// The environments that vfox runs in (the machine of the application, the
// distributions of WSL, the development containers and the SSH hosts): the one
// that the pages show, the switcher of the navigation rail and the strip of a
// narrow window, the dialog that chooses another one and starts or connects to
// one, what a page says of a vfox that is read only or cannot run there, and the
// paths that the user chooses for one (docs/en/dev/ui-spec.md#environments).

import (
	"context"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/env"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// pathTimeout bounds how long it takes to say where a chosen path is in an
// environment.
const pathTimeout = 30 * time.Second

// environmentsHeight is the greatest height in dp of the list of the dialog of
// the environments, beyond which it scrolls: room for about five of them.
const environmentsHeight = 480

// model is the state of the environment that the pages show, for a handler, or the body of a page, which the shell makes
// anew for another environment.
func (a *App) model() *state.EnvModel {
	if id := a.shell.environment.Peek(); id != "" {
		if model, ok := a.workspace.Model(id); ok {
			return model
		}
	}
	return a.workspace.Local
}

// here is the mirror of the environment that the pages show, for a handler or the body of a page.
func (a *App) here() *envMirror { return a.mirror.env(a.model()) }

// selectEnvironment shows the pages of the environment with id.
func (a *App) selectEnvironment(id string) {
	if id == env.LocalID {
		id = ""
	}
	if id == a.shell.environment.Peek() {
		return
	}
	if id != "" {
		model, ok := a.workspace.Model(id)
		if !ok {
			return
		}
		// The pages of the environment read its mirror, which is made here, out of their bindings.
		a.mirror.env(model)
	}
	a.resetEnvironmentPages()
	a.shell.selectedSdk.Set("")
	a.shell.registry.Set(false)
	a.shell.system.Set(false)
	a.shell.environment.Set(id)
}

// existingModel is the state of an environment that was shown or asked about, or
// nil.
func (a *App) existingModel(id string) *state.EnvModel {
	for _, model := range a.workspace.Models() {
		if model.ID() == id {
			return model
		}
	}
	return nil
}

// environmentInfo is what discovery says about the environment of id now, or what its model said last when it no
// longer lists it. A binding follows it.
func (a *App) environmentInfo(id string, v vfoxView) env.Info {
	for _, info := range a.mirror.world.Get().Environments {
		if info.ID == id {
			return info
		}
	}
	return v.Info
}

// environmentName is what people call an environment.
func (a *App) environmentName(info env.Info) string {
	switch {
	case info.ID == env.LocalID:
		return a.T("environmentLocal")
	case info.Name != "":
		return info.Name
	}
	return info.ID
}

// modelName is what people call the environment of model, for a handler.
func (a *App) modelName(model *state.EnvModel) string {
	return a.environmentName(a.environmentInfo(model.ID(), a.mirror.env(model).vfox.Peek()))
}

// environmentIcon is the icon of a kind of environment.
func environmentIcon(kind env.Kind) string {
	switch kind {
	case env.KindWSL:
		return "envWsl"
	case env.KindContainer:
		return "envContainer"
	case env.KindSSH:
		return "envSsh"
	}
	return "envLocal"
}

// environmentAbout says what an environment is: its kind, with the image of a
// container or the distribution whose Docker runs it, or the destination of an SSH
// host. It is empty for the machine of the application.
func (a *App) environmentAbout(info env.Info) string {
	var parts []string
	switch info.Kind {
	case env.KindWSL:
		parts = append(parts, a.T("environmentKindWsl"))
	case env.KindContainer:
		parts = append(parts, a.T("environmentKindContainer"))
	case env.KindSSH:
		parts = append(parts, a.T("environmentKindSsh"))
	}
	if info.Detail != "" {
		parts = append(parts, info.Detail)
	}
	return strings.Join(parts, " · ")
}

// environmentState says how an environment is, once something asked for it: v is nil while nothing did.
func (a *App) environmentState(info env.Info, v *vfoxView) (string, kit.Health) {
	local := info.ID == env.LocalID
	ssh := info.Kind == env.KindSSH
	availability, version := state.VfoxUnknown, ""
	if v != nil {
		availability, version = v.Availability, v.Version
	}
	switch {
	case v != nil && v.Starting:
		return a.startingText(info), kit.HealthUnknown
	case ssh && !info.Running:
		if v != nil && v.StartFailure != nil {
			return a.sshShortError(v.StartFailure), kit.HealthError
		}
		return a.T("environmentNotConnected"), kit.HealthOff
	case !local && !info.Running:
		return a.T("environmentStopped"), kit.HealthOff
	}
	switch availability {
	case state.VfoxReady:
		return a.T("homeSubtitle", "version", version), kit.HealthGood
	case state.VfoxOutdated:
		return a.T("environmentOutdated", "version", version), kit.HealthWarning
	case state.VfoxNotFound:
		return a.T("environmentNoVfox"), kit.HealthError
	case state.VfoxBroken:
		if failure := sshFailureOf(v.Err); failure != nil {
			return a.sshShortFailure(failure.Failure), kit.HealthError
		}
		return a.T("environmentBroken"), kit.HealthError
	case state.VfoxStopped:
		return a.T("environmentStopped"), kit.HealthOff
	case state.VfoxChecking:
		return a.T("environmentChecking"), kit.HealthUnknown
	}
	if local {
		return "", kit.HealthUnknown
	}
	return a.T("environmentRunning"), kit.HealthUnknown
}

// startingText says that an environment is being started, or an SSH host
// connected to.
func (a *App) startingText(info env.Info) string {
	if info.Kind == env.KindSSH {
		return a.T("environmentConnecting")
	}
	return a.T("environmentStarting")
}

// sshShortError is why connecting to an SSH host failed, in a few words.
func (a *App) sshShortError(err error) string {
	if failure := sshFailureOf(err); failure != nil {
		return a.sshShortFailure(failure.Failure)
	}
	return a.T("sshShortFailed")
}

// environmentsShown reports whether the choice of the environment has a place: for
// a machine with others, and while the pages show another one than the machine. A binding follows it.
func (a *App) environmentsShown() bool {
	return len(a.mirror.world.Get().Environments) > 1 || a.shell.environment.Get() != ""
}

// shownEnvironment is the environment that the pages show, its mirror, and what is known of it, which a binding
// follows.
func (a *App) shownEnvironment() (env.Info, vfoxView) {
	model := a.shownModel()
	v := a.mirror.env(model).vfox.Get()
	return a.environmentInfo(model.ID(), v), v
}

// environmentSwitcher is the switcher of the navigation rail, which says how the
// environment is in a few words: the pages say more. A binding calls it.
func (a *App) environmentSwitcher() *kit.NavSwitcher {
	info, v := a.shownEnvironment()
	text, health := a.environmentState(info, &v)
	if info.ID == env.LocalID || info.Running {
		switch v.Availability {
		case state.VfoxOutdated:
			text = a.T("environmentShortOutdated")
		case state.VfoxNotFound:
			text = a.T("environmentShortNoVfox")
		case state.VfoxBroken:
			if sshFailureOf(v.Err) == nil {
				text = a.T("environmentShortBroken")
			}
		}
	}
	return &kit.NavSwitcher{
		Icon: environmentIcon(info.Kind), Label: a.environmentName(info), Detail: text, Health: health,
		Tooltip: a.T("environmentSwitch"), OnClick: a.openEnvironments,
	}
}

// environmentStrip is the strip above the pages of a narrow window that names the
// environment that they are of and chooses another one.
func (a *App) environmentStrip(k kit.Ctx) {
	mui.Column().Style(s.Padding(gapS, gapL, 0, gapL)).Children(func() {
		kit.ContextItem(k, func() kit.ContextSpec {
			info, v := a.shownEnvironment()
			text, health := a.environmentState(info, &v)
			// The pages say the version of a vfox that is ready, and the banner above them
			// that it is only read: the strip then says what the environment is instead.
			if health == kit.HealthGood || health == kit.HealthWarning {
				text, health = a.environmentAbout(info), kit.HealthUnknown
			}
			return kit.ContextSpec{
				ID: "environment-strip", Position: kit.PosSingle, Current: true, Icon: environmentIcon(info.Kind),
				Title: a.environmentName(info), State: text, Health: health, OnClick: a.openEnvironments,
				Trailing: func() {
					kit.IconButton(k, func() kit.IconButtonSpec {
						return kit.IconButtonSpec{
							ID: "switch-environment", Icon: "envSwitch", Tooltip: a.T("environmentSwitch"), OnClick: a.openEnvironments,
						}
					})
				},
			}
		})
	})
}

// openEnvironments lists the environments, which it looks for again, to choose one
// and to start one that does not run.
func (a *App) openEnvironments() {
	a.workspace.Discover()
	world := a.mirror.world
	a.env.ShowDialog("environments", func(k kit.Ctx, closeDialog func()) kit.DialogSpec {
		discovering := world.Select(func(w *worldView) bool { return w.Discovering })
		ids := world.SelectFunc(func(w *worldView) []string {
			list := make([]string, len(w.Environments))
			for i, info := range w.Environments {
				list[i] = info.ID
			}
			return list
		}, sameStrings)
		return kit.DialogSpec{
			Icon: "envSwitch", TitleFunc: func() string { return a.T("environmentTitle") }, MaxWidth: 560,
			Content: func() {
				mui.Show(discovering, func() {
					mui.Row().Style(s.Gap(gapM), s.Align(s.Center), s.Margin(0, 0, gapM, 0)).Key("discovering").Children(func() {
						kit.LoadingIndicator(k, func() kit.LoadingSpec {
							return kit.LoadingSpec{ID: "discovering", Size: 24, Label: a.T("environmentDiscovering")}
						})
						kit.Label(k, func() string { return a.T("environmentDiscovering") }, kit.Type(kit.BodyMedium),
							k.Colors().OnSurfaceVariant).Style(s.Grow(1), s.Shrink(1))
					})
				})
				kit.ScrollView().Style(s.MaxHeight(environmentsHeight), s.Shrink(1)).Children(func() {
					mui.Column().Style(s.Gap(hairline)).Children(func() {
						mui.For(ids, func(id string) string { return id }, func(id string) {
							a.environmentChoice(k, id, ids.Get, closeDialog)
						})
					})
				})
			},
			Actions: []func(){
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID: "environments-add-ssh", Kind: kit.TextButton, Icon: "add", Label: a.T("sshAdd"),
							OnClick: func() {
								closeDialog()
								a.addSSHHost()
							},
						}
					})
				},
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID: "environments-refresh", Kind: kit.TextButton, Icon: "refresh", Label: a.T("actionRefresh"),
							Disabled: discovering.Get(), OnClick: func() { a.workspace.Discover() },
						}
					})
				},
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "close", Kind: kit.TextButton, Label: a.T("actionClose"), OnClick: closeDialog}
					})
				},
			},
		}
	})
}

// sameStrings reports whether two lists of strings are the same.
func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// listedInfo is what discovery lists of the environment of id now, which a binding follows.
func (a *App) listedInfo(id string) env.Info {
	for _, info := range a.mirror.world.Get().Environments {
		if info.ID == id {
			return info
		}
	}
	return env.Info{ID: id}
}

// existingVfox is what is known of vfox in the environment of id, nil while it has no model. A binding follows it.
func (a *App) existingVfox(id string) *vfoxView {
	if e := a.mirror.existing(id); e != nil {
		v := e.vfox.Get()
		return &v
	}
	return nil
}

// environmentChoice is an environment of the dialog: what it is and how it is, with
// the button that starts one that does not run, or connects to it. Choosing it
// shows its pages. ids are those of the dialog, in their order.
func (a *App) environmentChoice(k kit.Ctx, id string, ids func() []string, closeDialog func()) {
	stopped := func() bool {
		info := a.listedInfo(id)
		return info.ID != env.LocalID && !info.Running
	}
	kit.ContextItem(k, func() kit.ContextSpec {
		info := a.listedInfo(id)
		chosen := info.ID == a.shownModel().ID()
		text, health := a.environmentState(info, a.existingVfox(id))
		list := ids()
		return kit.ContextSpec{
			ID: "environment:" + info.ID, Position: kit.PositionOf(indexOf(list, id), len(list)), Selected: chosen, Current: chosen,
			Icon: environmentIcon(info.Kind), Title: a.environmentName(info), About: a.environmentAbout(info), State: text, Health: health,
			Trailing: func() {
				mui.DynamicOn(func() int {
					switch {
					case stopped():
						return 1
					case a.listedInfo(id).ID == a.shownModel().ID():
						return 2
					}
					return 0
				}, func(what int) {
					switch what {
					case 1:
						a.startButton(k, id, "start:"+id)
					case 2:
						kit.Icon(k, "check", 24, k.Colors().Primary, 0)
					}
				})
			},
			OnClick: func() {
				closeDialog()
				a.selectEnvironment(id)
			},
		}
	})
}

// indexOf is the place of id in list, -1 where it is not in it.
func indexOf(list []string, id string) int {
	for i, each := range list {
		if each == id {
			return i
		}
	}
	return -1
}

// startButton starts an environment that does not run, or connects to an SSH
// host, which only the user asks for.
func (a *App) startButton(k kit.Ctx, id, buttonID string) {
	kit.Button(k, func() kit.ButtonSpec {
		info := a.listedInfo(id)
		v := a.existingVfox(id)
		starting := v != nil && v.Starting
		label, iconName := a.T("environmentStart"), "envStart"
		if info.Kind == env.KindSSH {
			label, iconName = a.T("environmentConnect"), "envConnect"
		}
		if starting {
			label = a.startingText(info)
		}
		return kit.ButtonSpec{
			ID: buttonID, Kind: kit.FilledButton, Icon: iconName, Label: label, Disabled: starting,
			OnClick: func() { a.startEnvironment(info) },
		}
	})
}

// startEnvironment starts the environment of info, or connects to it, on the
// request of the user, and says when it cannot.
func (a *App) startEnvironment(info env.Info) {
	model, ok := a.workspace.Model(info.ID)
	if !ok || model.Starting() {
		return
	}
	a.mirror.env(model)
	name := a.environmentName(info)
	result := a.workspace.StartEnvironment(info.ID)
	go func() {
		if err := <-result; err != nil {
			a.post(func() {
				switch {
				case info.Kind != env.KindSSH:
					a.notify(a.T("environmentStartFailed", "name", name, "error", describeError(err)))
				case !a.explains(info.ID):
					// The page of the host says why, and what to do.
					a.notify(a.T("environmentConnectFailed", "name", name, "reason", a.sshShortError(err)))
				}
			})
		}
	}()
}

// explains reports whether the page that is shown is one that says why the
// environment of id cannot run vfox.
func (a *App) explains(id string) bool {
	current := a.shell.destination.Peek()
	return a.model().ID() == id && current != destSettings && current != destTasks
}

// taskPlace names the environment of a task, for a machine with more than one; it
// is empty for a machine with only its own. A binding follows it.
func (a *App) taskPlace(environment string) string {
	world := a.mirror.world.Get()
	if environment == "" || environment == env.LocalID {
		if len(world.Environments) < 2 {
			return ""
		}
		return a.T("environmentLocal")
	}
	for _, info := range world.Environments {
		if info.ID == environment {
			return a.environmentName(info)
		}
	}
	if e := a.mirror.existing(environment); e != nil {
		return a.environmentName(e.vfox.Get().Info)
	}
	return environment
}

// readOnlyBanner says above the pages of an environment that its vfox is only read
// from, and how to upgrade it.
func (a *App) readOnlyBanner(k kit.Ctx) mui.Element {
	cs := k.Colors()
	model := a.model()
	vfox := a.mirror.env(model).vfox
	return kit.Card(k, kit.CardSpec{
		ID: "read-only", Color: cs.SecondaryContainer, Radius: kit.CornerLarge, Content: cs.OnSecondaryContainer,
		Children: func() {
			mui.Row().Style(s.Wrap(true), s.Gap(gapM), s.GapY(gapS), s.Padding(gapM, gapL), s.Align(s.Center)).Children(func() {
				kit.Icon(k, "warning", 24, cs.Error, 0)
				mui.Column().Style(s.Grow(1), s.Shrink(1), s.Basis(func() float32 { return scaled(k, 280) })).Children(func() {
					kit.Label(k, func() string { return a.T("environmentReadOnlyTitle", "version", vfox.Get().Version) },
						kit.Emph(kit.TitleSmall), cs.OnSecondaryContainer, kit.Breakable())
					kit.Label(k, func() string { return a.T("environmentReadOnly") }, kit.Type(kit.BodyMedium), cs.OnSecondaryContainer,
						kit.Breakable())
				})
				a.installButton(k, model, kit.FilledButton)
				kit.Button(k, func() kit.ButtonSpec {
					return kit.ButtonSpec{
						ID: "upgrade", Kind: kit.TextButton, Icon: "openInNew", Label: a.T("environmentUpgrade"),
						OnClick: func() { a.openURL(linkVfoxInstall) },
					}
				})
			})
		},
	})
}

// remoteUnavailablePage says why vfox cannot be used in another environment than
// the machine of the application, and what to do about it.
func (a *App) remoteUnavailablePage(k kit.Ctx, model *state.EnvModel) {
	vfox := a.mirror.env(model).vfox
	info := func() env.Info { return a.environmentInfo(model.ID(), vfox.Get()) }
	name := func() string { return a.environmentName(info()) }
	retry := func() {
		kit.Button(k, func() kit.ButtonSpec {
			return kit.ButtonSpec{
				ID: "retry", Kind: kit.TonalButton, Icon: "retry", Label: a.T("actionRetry"),
				OnClick: func() { go model.Vfox.Check() },
			}
		})
	}
	settingsPage := func() {
		kit.Button(k, func() kit.ButtonSpec {
			return kit.ButtonSpec{
				ID: "settings", Kind: kit.OutlinedButton, Icon: "settings", Label: a.T("navSettings"),
				OnClick: func() { a.navigate(destSettings) },
			}
		})
	}
	// vfox is installed in an environment that was reached.
	install := func(connected bool, actions ...func()) []func() {
		if !connected {
			return actions
		}
		return append([]func(){func() { a.installButton(k, model, kit.FilledButton) }}, actions...)
	}
	// What the page says changes as vfox is looked for: the message is made again for another state.
	type shape struct {
		availability state.VfoxAvailability
		connected    bool
		kind         env.Kind
	}
	kit.Pane(k, func() {
		ssh := a.sshStatusShown(model)
		mui.Show(ssh, func() { a.sshStatus(k, model) }, func() {
			mui.DynamicOn(func() shape {
				v := vfox.Get()
				return shape{availability: v.Availability, connected: v.Connected, kind: info().Kind}
			}, func(now shape) {
				switch now.availability {
				case state.VfoxStopped:
					kit.StatusMessage(k, func() kit.StatusSpec {
						return kit.StatusSpec{
							Icon: environmentIcon(now.kind), Shape: shapes.ShapeClover4,
							Title: a.T("environmentStoppedTitle", "name", name()), Body: a.T("environmentStoppedBody"),
							Actions: []func(){func() { a.startButton(k, model.ID(), "start") }},
						}
					})
				case state.VfoxNotFound:
					actions := install(now.connected, retry, settingsPage)
					kit.StatusMessage(k, func() kit.StatusSpec {
						return kit.StatusSpec{
							Icon: "notFound", Shape: shapes.ShapeClover4,
							Title: a.T("environmentNoVfoxTitle", "name", name()), Body: a.T("environmentNoVfoxBody"), Actions: actions,
						}
					})
				case state.VfoxBroken:
					actions := install(now.connected, retry, settingsPage)
					kit.StatusMessage(k, func() kit.StatusSpec {
						return kit.StatusSpec{
							Icon: "warning", Shape: shapes.ShapeSoftBurst, IsError: true,
							Title: a.T("environmentBrokenTitle", "name", name()), Body: errorText(vfox.Get().Err), Actions: actions,
						}
					})
				default:
					a.loadingView(k, func() string { return a.T("environmentChecking") })
				}
			})
		})
	}).Style(s.Grow(1))
}

// canBrowse reports whether the paths that the user chooses on the machine of the
// application can be found in the environment of model.
func canBrowse(model *state.EnvModel) bool {
	if model.Local() {
		return true
	}
	connection := model.Vfox.Connection()
	return connection != nil && connection.TargetPath != nil
}

// choosePath lets the user choose a file or a directory of the machine of the
// application that the environment of model sees, and runs onChosen with its path
// there, on the main thread; onHidden runs when the environment does not see it.
func (a *App) choosePath(model *state.EnvModel, options chooseOptions, onChosen func(path string), onHidden func()) {
	if model.Local() {
		a.choose(options, onChosen)
		return
	}
	connection := model.Vfox.Connection()
	// The chooser starts where the user is on the machine of the application.
	options.Initial = a.home()
	a.choose(options, func(chosen string) {
		go func() {
			target, found := "", false
			if connection != nil && connection.TargetPath != nil {
				ctx, cancel := context.WithTimeout(context.Background(), pathTimeout)
				defer cancel()
				target, found = connection.TargetPath(ctx, chosen)
			}
			a.post(func() {
				if !found {
					onHidden()
					return
				}
				onChosen(target)
			})
		}()
	})
}

// askExecutable sets the path of vfox in another environment than the machine of
// the application.
func (a *App) askExecutable(model *state.EnvModel) {
	text := model.Preference().VfoxExecutable
	name := a.modelName(model)
	a.env.ShowDialog("executable", func(k kit.Ctx, closeDialog func()) kit.DialogSpec {
		path := mui.NewSignal(text)
		submit := func() {
			closeDialog()
			value := strings.TrimSpace(path.Peek())
			a.updatePreference(model, func(current settings.EnvironmentSettings) settings.EnvironmentSettings {
				current.VfoxExecutable = value
				return current
			})
		}
		return kit.DialogSpec{
			Icon: "terminal", TitleFunc: func() string { return a.T("environmentExecutableTitle", "name", name) }, MaxWidth: 560,
			Content: func() {
				kit.TextField(k, func() kit.TextFieldSpec {
					return kit.TextFieldSpec{
						ID: "path", Label: a.T("settingsExecutable"), Helper: a.T("environmentExecutableHelp"), AutoFocus: true,
						Text: path, Monospace: true, OnSubmit: func(string) { submit() },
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

// sameEnvironment reports whether two IDs name the same environment: an empty one names the machine of the application.
func sameEnvironment(a, b string) bool {
	local := func(id string) bool { return id == "" || id == env.LocalID }
	return a == b || local(a) && local(b)
}
