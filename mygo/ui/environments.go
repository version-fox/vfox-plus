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
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/env"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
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

// pageEnvironment is what the pages decide of an environment (pages.Environment), which the phone decides in the same way: what
// discovery says of it, and how its vfox stands once something asked for it (v is nil while nothing did).
func pageEnvironment(info env.Info, v *vfoxView) pages.Environment {
	e := pages.Environment{ID: info.ID, Kind: string(info.Kind), Name: info.Name, Detail: info.Detail, Running: info.Running}
	if v == nil {
		return e
	}
	e.Starting = v.Starting
	e.Vfox = &pages.Vfox{Availability: availabilityOf(v.Availability), Version: v.Version}
	switch {
	case info.Kind == env.KindSSH && !info.Running && v.StartFailure != nil:
		// Why the latest connection failed.
		e.Failure = failureReason(v.StartFailure)
	case v.Availability == state.VfoxBroken:
		// Why vfox could not be checked on a host that is connected.
		if failure := sshFailureOf(v.Err); failure != nil {
			e.Failure = string(failure.Failure)
		}
	}
	return e
}

// availabilityOf is how vfox stands, as the pages name it.
func availabilityOf(availability state.VfoxAvailability) pages.Availability {
	switch availability {
	case state.VfoxReady:
		return pages.VfoxReady
	case state.VfoxOutdated:
		return pages.VfoxOutdated
	case state.VfoxNotFound:
		return pages.VfoxNotFound
	case state.VfoxBroken:
		return pages.VfoxBroken
	case state.VfoxStopped:
		return pages.VfoxStopped
	case state.VfoxChecking:
		return pages.VfoxChecking
	}
	return pages.VfoxUnknown
}

// failureReason is why err says that an SSH host could not be reached: the failure of ssh that it reports, or that ssh failed.
func failureReason(err error) string {
	if failure := sshFailureOf(err); failure != nil {
		return string(failure.Failure)
	}
	return pages.SSHFailed
}

// environmentName is what people call an environment.
func (a *App) environmentName(info env.Info) string { return pageEnvironment(info, nil).Called(a.T) }

// modelName is what people call the environment of model, for a handler.
func (a *App) modelName(model *state.EnvModel) string {
	return a.environmentName(a.environmentInfo(model.ID(), a.mirror.env(model).vfox.Peek()))
}

// environmentIcon is the icon of a kind of environment.
func environmentIcon(kind env.Kind) string { return pages.Environment{Kind: string(kind)}.Icon() }

// environmentAbout says what an environment is: its kind, with the image of a
// container or the distribution whose Docker runs it, or the destination of an SSH
// host. It is empty for the machine of the application.
func (a *App) environmentAbout(info env.Info) string { return pageEnvironment(info, nil).About(a.T) }

// environmentState says how an environment is, once something asked for it: v is nil while nothing did.
func (a *App) environmentState(info env.Info, v *vfoxView) (string, kit.Health) {
	return pageEnvironment(info, v).State(a.T)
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
func (a *App) sshShortError(err error) string { return pages.SSHShort(a.T, failureReason(err)) }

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
				mui.ScrollView().Style(s.MaxHeight(environmentsHeight), s.Shrink(1)).Children(func() {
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
	// What stands at the end: the button that starts one that does not run, the mark of the one on show, or nothing.
	const (
		nothing = iota
		start
		mark
	)
	end := func() int {
		switch {
		case stopped():
			return start
		case a.listedInfo(id).ID == a.shownModel().ID():
			return mark
		}
		return nothing
	}
	kit.ContextItem(k, func() kit.ContextSpec {
		info := a.listedInfo(id)
		chosen := info.ID == a.shownModel().ID()
		text, health := a.environmentState(info, a.existingVfox(id))
		list := ids()
		item := kit.ContextSpec{
			ID: "environment:" + info.ID, Position: kit.PositionOf(indexOf(list, id), len(list)), Selected: chosen, Current: chosen,
			Icon: environmentIcon(info.Kind), Title: a.environmentName(info), About: a.environmentAbout(info), State: text, Health: health,
			OnClick: func() {
				closeDialog()
				a.selectEnvironment(id)
			},
		}
		if end() != nothing {
			item.Trailing = func() {
				mui.DynamicOn(end, func(what int) {
					switch what {
					case start:
						a.startButton(k, id, "start:"+id)
					case mark:
						kit.Icon(k, "check", 24, k.Colors().Primary, 0)
					}
				})
			}
		}
		return item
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
					a.notify(a.T("environmentStartFailed", "name", name, "error", a.describeError(err)))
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

// taskPlace names the environment of a task, for a machine with more than one; it is empty for a machine with only its own
// (pages.TaskPlace, as the phone names it). An environment that the machine no longer lists, and whose model is still there,
// is named as that model last said. A binding follows it.
func (a *App) taskPlace(environment string) string {
	world := a.mirror.world.Get()
	listed := make([]pages.Environment, len(world.Environments))
	for i, info := range world.Environments {
		listed[i] = pageEnvironment(info, nil)
	}
	if environment != "" && environment != env.LocalID && !slices.ContainsFunc(listed, func(e pages.Environment) bool { return e.ID == environment }) {
		// The model of an environment that the machine no longer lists is kept (Workspace.Model), though it is not
		// among those that exist (Workspace.Models); it makes none here, as there is nothing to make one of.
		if model, ok := a.workspace.Model(environment); ok {
			listed = append(listed, pageEnvironment(model.Info(), nil))
		}
	}
	return pages.TaskPlace(a.T, listed, environment)
}

// elsewhere names the environment of model while the pages show another one, which a snack bar says before its words
// (kit.Snack.Where): a binding follows the environment that the pages show, and what discovery says of the names.
func (a *App) elsewhere(model *state.EnvModel) func() string {
	id := model.ID()
	return func() string {
		shown := a.shell.environment.Get()
		if shown == "" {
			shown = env.LocalID
		}
		if id == shown {
			return ""
		}
		// The tasks name no environment where the machine lists only its own, which is named here all the same: the pages may show
		// another one, added since or listed no longer.
		return cmp.Or(a.taskPlace(id), a.T("environmentLocal"))
	}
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
							Title: a.T("environmentBrokenTitle", "name", name()), Body: a.errorText(vfox.Get().Err), Actions: actions,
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
