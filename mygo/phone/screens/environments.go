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
	"reflect"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// environmentView is what the views show of the environments: those of the computer,
// the chosen one, and its vfox, once the computer has said how it is.
type environmentView struct {
	list   remote.Environments
	chosen remote.Environment
	vfox   *remote.VfoxStatus
}

// environments returns what the views show of the environments, which a binding
// follows: the environments of the computer and the vfox of the chosen one, that of its
// inventory, or what the list says of it until the inventory is read.
func (r *Root) environments(k kit.Ctx) func() environmentView {
	list := r.src.environments.use(k, one{})
	inventory := r.src.inventory.use(k, one{})
	view := ui.NewMemoFunc(func() environmentView {
		return environmentsOf(list.Get(), r.place.Get().Environment, inventory.Get())
	}, func(a, b environmentView) bool { return reflect.DeepEqual(a, b) })
	return view.Get
}

// environmentsOf is the view of the environments of list, of which id is chosen, with
// the vfox of the inventory.
func environmentsOf(listed app.Resource[remote.Environments], id string, inventory app.Resource[remote.Inventory]) environmentView {
	list, _ := listed.Value()
	view := environmentView{list: list, chosen: remote.Environment{ID: id, Running: true}}
	for _, e := range list.Environments {
		if e.ID == id {
			view.chosen = e
		}
	}
	view.vfox = view.chosen.Vfox
	if inventory, loaded := inventory.Value(); loaded {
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
func environmentName(e remote.Environment) string { return environmentNameBy(tr, e) }

// environmentNameBy is environmentName said with say.
func environmentNameBy(say sayer, e remote.Environment) string {
	switch {
	case e.ID == remote.LocalEnvironment:
		return say("environmentLocal")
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
		parts = append(parts, tr("environmentKindWsl"))
	case remote.EnvironmentContainer:
		parts = append(parts, tr("environmentKindContainer"))
	case remote.EnvironmentSSH:
		parts = append(parts, tr("environmentKindSsh"))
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
		return tr("environmentConnecting")
	case starting:
		return tr("environmentStarting")
	case !e.Running && isSSH(e) && e.Failure != nil:
		return sshShortFailure(e.Failure.Reason)
	case !e.Running && isSSH(e):
		return tr("environmentNotConnected")
	case !e.Running && !local:
		return tr("environmentStopped")
	case vfox == nil && local:
		return ""
	case vfox == nil:
		return tr("environmentRunning")
	}
	switch vfox.Availability {
	case remote.AvailabilityReady:
		return tr("homeSubtitle", "version", vfox.Version)
	case remote.AvailabilityOutdated:
		return tr("environmentOutdated", "version", vfox.Version)
	case remote.AvailabilityNotFound:
		return tr("environmentNoVfox")
	case remote.AvailabilityBroken:
		if isSSH(e) && e.Failure != nil {
			return sshShortFailure(e.Failure.Reason)
		}
		return tr("environmentBroken")
	case remote.AvailabilityStopped:
		return tr("environmentStopped")
	}
	return tr("environmentChecking")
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
func (r *Root) environmentStrip(k kit.Ctx, view func() environmentView) {
	installable := r.vfoxInstallable(k, view)
	kit.Collapsible(k, "environmentStrip", func() bool { return view().stripShown() }, func() {
		// Another environment than the computer can always be left; a vfox that is too
		// old can be updated from every tab. The item reacts, and has its parts, as it is
		// made for them.
		shape := func() [2]bool {
			v := view()
			return [2]bool{len(v.list.Environments) > 1 || v.chosen.ID != remote.LocalEnvironment, v.outdated() && installable()}
		}
		ui.DynamicOn(shape, func(shape [2]bool) {
			switchable, update := shape[0], shape[1]
			ui.Column().Style(s.Padding(8, 16, 0, 16)).Children(func() {
				kit.ContextItem(k, func() kit.ContextSpec {
					v := view()
					e := v.chosen
					starting := r.environmentStarting(e)
					state := environmentState(e, starting, v.vfox)
					// The overview says the version of a vfox that is ready; the strip says what
					// the environment is instead.
					if !starting && v.vfox != nil && v.vfox.Availability == remote.AvailabilityReady {
						state = environmentAbout(e)
					}
					item := kit.ContextSpec{
						ID: "environment", Position: kit.PosSingle, Current: true, Icon: environmentIcon(e), Title: environmentName(e),
						State: state, Health: environmentHealth(e, starting, v.vfox),
					}
					if update {
						item.Below = func() {
							ui.Row().Style(s.Justify(s.End)).Children(func() { r.installVfoxButton(k, view) })
						}
					}
					if switchable {
						item.OnClick = r.openEnvironments
						item.Trailing = func() {
							kit.IconButton(k, func() kit.IconButtonSpec {
								return kit.IconButtonSpec{
									ID: "switchEnvironment", Icon: "envSwitch", Tooltip: tr("environmentSwitch"), OnClick: r.openEnvironments,
								}
							})
						}
					}
					return item
				})
			})
		})
	})
}

// environmentDown reports whether vfox cannot run in the chosen environment, which
// the tabs then say: another one than the computer that is stopped, is being
// checked, or has no vfox or one that does not work; and the computer without a
// vfox that works, where it can install one. A computer with an older vfox+ shows
// its tabs as before. installable is the vfoxInstallable of the view.
func environmentDown(view environmentView, installable bool) bool {
	if view.vfox == nil || view.vfox.Availability == remote.AvailabilityReady || view.vfox.Availability == remote.AvailabilityOutdated {
		return false
	}
	return view.chosen.ID != remote.LocalEnvironment || installable
}

// downFor returns whether vfox cannot run in the chosen environment of view (see
// environmentDown), which a binding follows.
func (r *Root) downFor(k kit.Ctx, view func() environmentView) func() bool {
	installable := r.vfoxInstallable(k, view)
	return func() bool { return environmentDown(view(), installable()) }
}

// unlessUnavailable makes, in place of a tab about vfox, why vfox cannot run in the
// chosen environment while it cannot (see environmentDown), and the tab that build
// makes while it can.
func (r *Root) unlessUnavailable(k kit.Ctx, title func() string, view func() environmentView, build func()) {
	ui.Show(r.downFor(k, view), func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			kit.PageHeader(k, title, "", nil)
			ui.Column().Style(s.Grow(1), s.Shrink(1)).Children(func() {
				r.environmentMessage(k, view, func(spec func() kit.StatusSpec) { statusView(k, spec) })
			})
		})
	}, build)
}

// environmentMessageOf is what a message about the chosen environment says, by which
// it is made anew: the environment, how its vfox is, whether it is starting, and
// whether vfox can be installed there.
type environmentMessageOf struct {
	id, kind, name, detail string
	running, starting      bool
	availability, problem  string
	failed                 bool
	failure, command, said string
	installable            bool
}

// messageOf is what the message about the chosen environment of view says.
func (r *Root) messageOf(view environmentView, installable bool) environmentMessageOf {
	e := view.chosen
	m := environmentMessageOf{
		id: e.ID, kind: e.Kind, name: e.Name, detail: e.Detail, running: e.Running, starting: r.environmentStarting(e),
		installable: installable,
	}
	if view.vfox != nil {
		m.availability, m.problem = view.vfox.Availability, view.vfox.Error
	}
	if e.Failure != nil {
		m.failed, m.failure, m.command, m.said = true, e.Failure.Reason, e.Failure.Command, e.Failure.Message
	}
	return m
}

// environmentMessage says why vfox cannot run in the chosen environment, with the
// button that installs vfox where the computer can, and the one that starts the
// environment, connects to it or tries again, which has the computer look for its
// environments again and so check vfox again. show makes the message, again as what
// it says changes, and says its words again in another language (spec functions).
func (r *Root) environmentMessage(k kit.Ctx, view func() environmentView, show func(func() kit.StatusSpec)) {
	installable := r.vfoxInstallable(k, view)
	ui.DynamicOn(func() environmentMessageOf { return r.messageOf(view(), installable()) }, func(m environmentMessageOf) {
		shown := ui.Untrack(view)
		if r.sshMessage(k, shown, m, show) {
			return
		}
		e := shown.chosen
		local := e.ID == remote.LocalEnvironment
		retry := func() {
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{
					ID: "environmentRetry", Kind: kit.TonalButton, Label: tr("actionRetry"), Icon: "retry", OnClick: r.refreshEnvironments,
				}
			})
		}
		c := ui.Current()
		actions := func() []func() {
			actions := []func(){retry}
			if m.installable {
				actions = []func(){func() { r.installVfoxButton(k, view) }, retry}
			}
			if local {
				// The computer's page offers the guide, as the desktop's does.
				actions = append(actions, func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID: "installGuide", Kind: kit.TextButton, Icon: "openInNew", Label: tr("vfoxInstallGuide"),
							OnClick: func() { c.OpenURL(vfoxGuide) },
						}
					})
				})
			}
			return actions
		}
		switch m.availability {
		case remote.AvailabilityStopped:
			show(func() kit.StatusSpec {
				return kit.StatusSpec{
					Icon: environmentIcon(e), Title: tr("environmentStoppedTitle", "name", environmentName(e)), Body: tr("environmentStoppedBody"),
					Actions: []func(){func() { r.environmentStartButton(k, e) }},
				}
			})
		case remote.AvailabilityNotFound:
			// The path of vfox is set on the computer, which the phone does not change: the
			// words of the desktop say to set it in the settings, which are its own.
			buttons := actions()
			show(func() kit.StatusSpec {
				title, body := tr("environmentNoVfoxTitle", "name", environmentName(e)), tr("phoneEnvironmentNoVfoxBody")
				if local {
					title, body = tr("phoneVfoxMissingTitle"), tr("phoneVfoxMissingBody")
				}
				return kit.StatusSpec{Icon: "notFound", Title: title, Body: body, Actions: buttons}
			})
		case remote.AvailabilityBroken:
			buttons := actions()
			show(func() kit.StatusSpec {
				title, body := tr("environmentBrokenTitle", "name", environmentName(e)), m.problem
				if local {
					// What vfox said, and, as on the web, where another vfox is chosen: in
					// the settings of the computer, which the phone does not change.
					title, body = tr("phoneVfoxBrokenTitle"), tr("phoneVfoxPathOnComputer")
					if m.problem != "" {
						body = m.problem + "\n\n" + body
					}
				}
				return kit.StatusSpec{Icon: "error", IsError: true, Title: title, Body: body, Actions: buttons}
			})
		default:
			kit.LoadingMessage(k, "", msg("environmentChecking"))
		}
	})
}

// environmentStartButton starts an environment that does not run, or connects to
// an SSH host, which only the user asks for; it says so while it starts.
func (r *Root) environmentStartButton(k kit.Ctx, e remote.Environment) {
	label, busy, icon := "environmentStart", "environmentStarting", "envStart"
	if isSSH(e) {
		label, busy, icon = "environmentConnect", "environmentConnecting", "envConnect"
	}
	kit.Button(k, func() kit.ButtonSpec {
		starting := r.environmentStarting(e)
		text := label
		if starting {
			text = busy
		}
		return kit.ButtonSpec{
			ID: "start/" + e.ID, Kind: kit.FilledButton, Label: tr(text), Icon: icon, Disabled: starting,
			OnClick: func() { r.startEnvironment(e) },
		}
	})
}

// openEnvironments opens the dialog that chooses the environment that the phone shows,
// and starts one that does not run.
func (r *Root) openEnvironments() {
	r.showComputerDialog(r.env, "environments", func(c kit.Ctx, close func()) kit.DialogSpec {
		res := r.src.environments.use(c, one{})
		list := res.SelectFunc(func(res *app.Resource[remote.Environments]) remote.Environments {
			list, _ := res.Value()
			return list
		}, func(a, b remote.Environments) bool { return reflect.DeepEqual(a, b) })
		return kit.DialogSpec{
			Icon:      "envSwitch",
			TitleFunc: msg("environmentTitle"),
			Content: func() {
				r.environmentChoices(c, list.Get, close)
			},
			Actions: []func(){
				func() {
					kit.Button(c, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID: "environmentsRefresh", Kind: kit.TextButton, Label: tr("actionRefresh"), Icon: "refresh",
							Disabled: list.Get().Discovering, OnClick: r.refreshEnvironments,
						}
					})
				},
				func() {
					kit.Button(c, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "environmentsClose", Kind: kit.TextButton, Label: tr("actionClose"), OnClick: close}
					})
				},
			},
		}
	})
}

// environmentChoices lists the environments of the dialog, and says when the computer
// is looking for them.
func (r *Root) environmentChoices(c kit.Ctx, list func() remote.Environments, close func()) {
	ui.Column().Style(s.Gap(8)).Children(func() {
		ui.Show(func() bool { return list().Discovering }, func() {
			ui.Row().Key("discovering").Style(s.Gap(12), s.Align(s.Center)).Children(func() {
				kit.LoadingIndicator(c, func() kit.LoadingSpec {
					return kit.LoadingSpec{ID: "discovering", Size: 24, Label: tr("environmentDiscovering")}
				})
				kit.Label(c, msg("environmentDiscovering"), kit.Type(kit.BodyMedium), c.Colors().OnSurfaceVariant).Style(s.Grow(1), s.Shrink(1))
			})
		})
		kit.ScrollView().Style(s.MaxHeight(360)).Children(func() {
			ui.Column().Style(s.Gap(2)).Children(func() {
				ids := func() []string {
					var ids []string
					for _, e := range list().Environments {
						ids = append(ids, e.ID)
					}
					return ids
				}
				ui.For(ids, func(id string) string { return id }, func(id string) {
					r.environmentChoice(c, id, list, close)
				})
			})
		})
	})
}

// environmentChoice is the environment with id of the dialog: its kind and its state,
// with the button that starts one that does not run. Choosing it shows its vfox.
func (r *Root) environmentChoice(c kit.Ctx, id string, list func() remote.Environments, close func()) {
	at := func() (remote.Environment, kit.Position) {
		listed := list().Environments
		for i, e := range listed {
			if e.ID == id {
				return e, kit.PositionOf(i, len(listed))
			}
		}
		return remote.Environment{ID: id}, kit.PosSingle
	}
	environment := ui.NewMemoFunc(func() remote.Environment {
		e, _ := at()
		return e
	}, func(a, b remote.Environment) bool { return reflect.DeepEqual(a, b) })
	// What is at the end of the item: the button that starts one that does not run, the
	// mark of the chosen one, or nothing.
	trailing := func() int {
		e := environment.Get()
		switch {
		case !e.Running && e.ID != remote.LocalEnvironment:
			return 1
		case e.ID == r.place.Get().Environment:
			return 2
		}
		return 0
	}
	kit.ContextItem(c, func() kit.ContextSpec {
		e := environment.Get()
		_, position := at()
		chosen := e.ID == r.place.Get().Environment
		starting := r.environmentStarting(e)
		return kit.ContextSpec{
			ID: e.ID, Position: position, Selected: chosen, Current: chosen, Icon: environmentIcon(e), Title: environmentName(e),
			About: environmentAbout(e), State: environmentState(e, starting, e.Vfox), Health: environmentHealth(e, starting, e.Vfox),
			Trailing: func() {
				ui.DynamicOn(trailing, func(trailing int) {
					switch trailing {
					case 1:
						r.environmentStartButton(c, ui.Untrack(environment.Get))
					case 2:
						kit.Icon(c, "check", 24, c.Colors().Primary, 0)
					}
				})
			},
			OnClick: func() {
				r.service.SelectEnvironment(id)
				close()
			},
		}
	})
}

// environmentStarting reports whether an environment is being started: the phone asked
// for it and waits for the answer, or the computer says so. A binding that calls it
// follows the phone's asking.
func (r *Root) environmentStarting(e remote.Environment) bool {
	return e.Starting || r.starting.Has(e.ID)
}

// startEnvironment asks the computer to start the environment e, or to connect to
// it, once at a time.
func (r *Root) startEnvironment(e remote.Environment) {
	id := e.ID
	if r.starting.Has(id) {
		return
	}
	r.starting.Add(id)
	r.Do(func(ctx context.Context) error {
		err := r.service.StartEnvironment(ctx, id)
		// Why a host could not be connected to is told apart from the other failures.
		unconnected := isSSH(e) && errors.Is(err, remote.ErrUnavailable)
		if unconnected {
			r.mu.Lock()
			r.unconnected = append(r.unconnected, e)
			r.mu.Unlock()
		}
		r.later(func() { r.starting.Delete(id) })
		r.notify()
		if unconnected {
			return nil
		}
		return err
	}, "")
}

// leaveAGoneEnvironment shows the computer, and says so, when the computer lists the
// chosen environment no longer, once it has looked for them: such as a container that
// was removed. The pages above the tabs, which were of it, close. sync calls it.
func (r *Root) leaveAGoneEnvironment() {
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
	r.env.ShowSnackbar(kit.Snack{Text: once("phoneEnvGone")})
}

// refreshEnvironments has the computer look for the environments again, which checks
// vfox again where it did not work.
func (r *Root) refreshEnvironments() {
	r.Do(r.service.RefreshEnvironments, "")
}

// taskPlaceIn names the environment of a task among those of list, for a computer with
// more than one; it is empty for a computer with only its own.
func taskPlaceIn(say sayer, list remote.Environments, task remote.Task) string {
	if len(list.Environments) < 2 {
		return ""
	}
	id := task.Environment
	if id == "" {
		id = remote.LocalEnvironment
	}
	for _, e := range list.Environments {
		if e.ID == id {
			return environmentNameBy(say, e)
		}
	}
	return environmentNameBy(say, remote.Environment{ID: id})
}

// taskPlace names the environment of a task as the service lists them now, for what
// runs outside a binding, as the messages of the tasks that end.
func (r *Root) taskPlace(task remote.Task) string {
	list, _ := r.service.Environments().Value()
	return taskPlaceIn(once, list, task)
}

// taskPlaces returns the name of the environment of a task (taskPlaceIn), which a
// binding that calls it follows.
func (r *Root) taskPlaces(k kit.Ctx) func(remote.Task) string {
	list := r.src.environments.use(k, one{})
	return func(task remote.Task) string {
		listed, _ := list.Get().Value()
		return taskPlaceIn(tr, listed, task)
	}
}
