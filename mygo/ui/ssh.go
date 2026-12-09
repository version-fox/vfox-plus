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

// The SSH hosts: the section of the settings that adds, edits and removes them,
// and what the pages say of one that is not connected, or cannot be
// (docs/en/dev/ui-spec.md#ssh-hosts).

import (
	"errors"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/env"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// sshSuggestions is the most hosts of the configuration of ssh that the dialog of
// a host offers at once: typing narrows them down.
const sshSuggestions = 8

// sshFailureOf is the failure of ssh that err reports, or nil.
func sshFailureOf(err error) *env.SSHError {
	var failure *env.SSHError
	if errors.As(err, &failure) {
		return failure
	}
	return nil
}

// sshShortFailure is how an SSH host failed, in a few words.
func (a *App) sshShortFailure(failure env.SSHFailure) string {
	switch failure {
	case env.SSHAuthentication:
		return a.T("sshShortAuthentication")
	case env.SSHUnknownHostKey:
		return a.T("sshShortUnknownHostKey")
	case env.SSHChangedHostKey:
		return a.T("sshShortChangedHostKey")
	case env.SSHUnreachable:
		return a.T("sshShortUnreachable")
	case env.SSHUnsupported:
		return a.T("sshShortUnsupported")
	case env.SSHNoClient:
		return a.T("sshShortNoClient")
	}
	return a.T("sshShortFailed")
}

// sshFailureText says why an SSH host cannot be connected to, and what to do
// about it.
func (a *App) sshFailureText(failure env.SSHFailure) string {
	switch failure {
	case env.SSHAuthentication:
		return a.T("sshFailureAuthentication")
	case env.SSHUnknownHostKey:
		return a.T("sshFailureUnknownHostKey")
	case env.SSHChangedHostKey:
		return a.T("sshFailureChangedHostKey")
	case env.SSHUnreachable:
		return a.T("sshFailureUnreachable")
	case env.SSHUnsupported:
		return a.T("sshFailureUnsupported")
	case env.SSHNoClient:
		return a.T("sshFailureNoClient")
	}
	return a.T("sshFailureFailed")
}

// sshCommandShown reports whether the command that connects to a host in a
// terminal helps with a failure.
func sshCommandShown(failure env.SSHFailure) bool {
	switch failure {
	case env.SSHAuthentication, env.SSHUnknownHostKey, env.SSHChangedHostKey, env.SSHFailed:
		return true
	}
	return false
}

// sshStatusShown reports whether the page of the SSH host of model says that it is not connected, or why it cannot be
// reached, in place of the pages about vfox: a host whose vfox fails is shown as the other environments are. A binding
// follows it.
func (a *App) sshStatusShown(model *state.EnvModel) func() bool {
	vfox := a.mirror.env(model).vfox
	return func() bool {
		v := vfox.Get()
		if a.environmentInfo(model.ID(), v).Kind != env.KindSSH {
			return false
		}
		_, shown := a.sshProblem(model)
		return shown
	}
}

// sshProblem is why the SSH host of model cannot be reached, nil where it is not connected, and whether its page says
// either. A binding follows it.
func (a *App) sshProblem(model *state.EnvModel) (error, bool) {
	v := a.mirror.env(model).vfox.Get()
	info := a.environmentInfo(model.ID(), v)
	switch {
	case v.Availability == state.VfoxStopped && !info.Running:
		return v.StartFailure, true
	case v.Availability == state.VfoxBroken:
		if sshFailureOf(v.Err) == nil && !errors.Is(v.Err, env.ErrForgotten) {
			return nil, false
		}
		return v.Err, true
	}
	return nil, false
}

// sshStatus says in place of the pages about vfox that the SSH host of model is not connected, or why it cannot be
// reached.
func (a *App) sshStatus(k kit.Ctx, model *state.EnvModel) {
	vfox := a.mirror.env(model).vfox
	info := func() env.Info { return a.environmentInfo(model.ID(), vfox.Get()) }
	name := func() string { return a.environmentName(info()) }
	connect := func() {
		mui.Show(func() bool { return info().Running }, func() {
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{
					ID: "retry", Kind: kit.TonalButton, Icon: "retry", Label: a.T("actionRetry"),
					OnClick: func() { go model.Vfox.Check() },
				}
			})
		}, func() { a.startButton(k, model.ID(), "start") })
	}
	edit := func() {
		kit.Button(k, func() kit.ButtonSpec {
			return kit.ButtonSpec{
				ID: "edit-host", Kind: kit.OutlinedButton, Icon: "edit", Label: a.T("sshEdit"),
				OnClick: func() {
					if host, ok := a.workspace.Settings.Settings().SSHHost(model.ID()); ok {
						a.editSSHHost(host)
					}
				},
			}
		})
	}
	// The message is made again for another kind of problem: whether there is one, whether ssh said what it was, and whether
	// the host can be edited.
	type shape struct {
		problem, ssh, editable bool
	}
	mui.ScrollView().Style(s.Grow(1)).Children(func() {
		mui.DynamicOn(func() shape {
			err, _ := a.sshProblem(model)
			_, editable := a.mirror.settings.Get().SSHHost(model.ID())
			return shape{problem: err != nil, ssh: sshFailureOf(err) != nil, editable: editable}
		}, func(now shape) {
			actions := []func(){connect}
			if now.editable {
				actions = append(actions, edit)
			}
			var extra func()
			if now.ssh {
				extra = func() { a.sshFailureDetails(k, model) }
			}
			kit.StatusMessage(k, func() kit.StatusSpec {
				err, _ := a.sshProblem(model)
				if !now.problem || err == nil {
					return kit.StatusSpec{
						Icon: environmentIcon(info().Kind), Shape: shapes.ShapeClover4,
						Title: a.T("environmentNotConnectedTitle", "name", name()), Body: a.T("environmentNotConnectedBody"),
						Actions: actions,
					}
				}
				body := describeError(err)
				if failure := sshFailureOf(err); failure != nil {
					body = a.sshFailureText(failure.Failure)
				}
				return kit.StatusSpec{
					Icon: "warning", Shape: shapes.ShapeSoftBurst, IsError: true, Title: a.T("sshFailureTitle", "name", name()),
					Body: body, Extra: extra, Actions: actions,
				}
			})
		})
	})
}

// sshFailureDetails shows the command that connects to the host of model in a terminal,
// where it helps, and, on request, what ssh said.
func (a *App) sshFailureDetails(k kit.Ctx, model *state.EnvModel) {
	cs := k.Colors()
	id := model.ID()
	failure := func() *env.SSHError {
		err, _ := a.sshProblem(model)
		if failure := sshFailureOf(err); failure != nil {
			return failure
		}
		return &env.SSHError{}
	}
	mui.DynamicOn(func() string {
		f := failure()
		if sshCommandShown(f.Failure) {
			return f.Command
		}
		return ""
	}, func(command string) {
		if command != "" {
			a.commandCard(k, "ssh-command", command)
		}
	})
	open := func() bool { return a.pages.sshDetails.Get() == id }
	mui.Show(func() bool { return failure().Message != "" }, func() {
		mui.Row().Style(s.Justify(s.Center)).Children(func() {
			kit.Button(k, func() kit.ButtonSpec {
				icon := "expandMore"
				if open() {
					icon = "expandLess"
				}
				return kit.ButtonSpec{
					ID: "ssh-details", Kind: kit.TextButton, Icon: icon, Label: a.T("sshDetails"),
					OnClick: func() {
						if a.pages.sshDetails.Peek() == id {
							a.pages.sshDetails.Set("")
							return
						}
						a.pages.sshDetails.Set(id)
					},
				}
			})
		})
		mui.Show(open, func() {
			kit.Card(k, kit.CardSpec{
				ID: "ssh-said", Color: cs.SurfaceContainerLowest, Radius: kit.CornerMedium,
				Children: func() {
					mui.Column().Style(s.MinWidth(0), s.Padding(gapM, gapL)).Children(func() {
						kit.Label(k, func() string { return failure().Message }, kit.Type(kit.BodySmall), cs.OnSurfaceVariant, kit.Selectable(),
							kit.Monospace(), kit.Breakable()).Style(s.MinWidth(0))
					})
				},
			}).Style(s.MinWidth(0))
		})
	})
}

// sshSection lists the SSH hosts of the settings, which this computer adds, edits
// and removes.
func (a *App) sshSection(k kit.Ctx) {
	kit.GroupHeader(k, func() string { return a.T("sshTitle") }, nil)
	kit.ListGroup(k, func() []kit.ListItemSpec {
		var items []kit.ListItemSpec
		hosts := a.mirror.settings.Get().SSHHosts
		for _, host := range hosts {
			items = append(items, kit.ListItemSpec{
				ID: "ssh-host:" + host.ID, Title: host.Name, Subtitle: host.Address(),
				// A host is told apart by its name, as an SDK is.
				Leading: func(func() kit.Color) { kit.Avatar(k, kit.AvatarSpec{Name: host.Name, Size: 40}) },
				Trailing: func() {
					kit.IconButton(k, func() kit.IconButtonSpec {
						now, _ := a.mirror.settings.Get().SSHHost(host.ID)
						return kit.IconButtonSpec{
							ID: "ssh-more:" + host.ID, Icon: "more", Tooltip: a.T("sshMore", "name", now.Name), MenuAlignEnd: true,
							Menu: []kit.MenuItem{
								{Label: a.T("sshEdit"), Icon: "edit", OnClick: func() { a.editSSHHost(now) }},
								{Label: a.T("sshRemove"), Icon: "uninstall", Danger: true, OnClick: func() { a.confirmRemoveSSHHost(now) }},
							},
						}
					})
				},
			})
		}
		add := kit.ListItemSpec{
			ID: "ssh-add", Title: a.T("sshAdd"), OnClick: a.addSSHHost,
			Leading: func(foreground func() kit.Color) {
				mui.Box().Style(s.Width(40), s.Height(40), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					kit.Icon(k, "add", 24, foreground, 0)
				})
			},
		}
		if len(hosts) == 0 {
			add.Subtitle = a.T("sshAddHelp")
		}
		return append(items, add)
	})
}

// addSSHHost asks for a new SSH host.
func (a *App) addSSHHost() { a.editSSHHost(settings.SSHHost{}) }

// editSSHHost asks for what host connects to, a new one where it has no ID, and
// saves it.
func (a *App) editSSHHost(host settings.SSHHost) {
	editing := host.ID != ""
	initialName, port := host.Name, ""
	// A name that was taken from the destination follows it.
	if initialName == settings.HostName(host.Destination) {
		initialName = ""
	}
	if host.Port != 0 {
		port = strconv.Itoa(host.Port)
	}
	a.env.ShowDialog("ssh-host", func(k kit.Ctx, closeDialog func()) kit.DialogSpec {
		destination, name, identity, portText := mui.NewSignal(host.Destination), mui.NewSignal(initialName),
			mui.NewSignal(host.IdentityFile), mui.NewSignal(port)
		destinationProblem, nameProblem, portProblem, identityProblem := mui.NewSignal(""), mui.NewSignal(""), mui.NewSignal(""),
			mui.NewSignal("")
		aliases := mui.NewSignalFunc[[]string](nil, nil)
		// The configuration of ssh of this computer is read apart, and a dialog that
		// closed meanwhile takes nothing of it.
		go func() {
			found := env.SSHConfigAliases(runtime.GOOS, a.environment)
			a.post(func() { aliases.Set(found) })
		}()
		submit := func() {
			saved := settings.SSHHost{
				ID: host.ID, Name: strings.TrimSpace(name.Peek()), Destination: strings.TrimSpace(destination.Peek()),
				IdentityFile: strings.TrimSpace(identity.Peek()),
			}
			problems := [4]string{}
			if !settings.ValidDestination(saved.Destination) {
				problems[0] = a.T("sshDestinationInvalid")
			}
			if text := strings.TrimSpace(portText.Peek()); text != "" {
				number, err := strconv.Atoi(text)
				if err != nil || number < 1 || !settings.ValidSSHPort(number) {
					problems[2] = a.T("sshPortInvalid")
				}
				saved.Port = number
			}
			if saved.IdentityFile != "" && (!settings.ValidIdentityFile(saved.IdentityFile) || !wholePath(saved.IdentityFile)) {
				problems[3] = a.T("sshIdentityInvalid")
			}
			if saved.Name == "" {
				saved.Name = settings.HostName(saved.Destination)
			}
			if problems[0] == "" && !settings.ValidSSHName(saved.Name) {
				problems[1] = a.T("sshNameInvalid")
			}
			destinationProblem.Set(problems[0])
			nameProblem.Set(problems[1])
			portProblem.Set(problems[2])
			identityProblem.Set(problems[3])
			if problems[0]+problems[1]+problems[2]+problems[3] != "" {
				return
			}
			closeDialog()
			if !editing {
				saved.ID = settings.NewSSHHostID()
			}
			a.updateSettings(func(s *settings.AppSettings) { s.SetSSHHost(saved) })
			if !editing {
				a.announceSSHHost(saved)
			}
		}
		return kit.DialogSpec{
			Icon: "envSsh", MaxWidth: 560,
			TitleFunc: func() string {
				if editing {
					return a.T("sshEditTitle", "name", host.Name)
				}
				return a.T("sshAdd")
			},
			Content: func() {
				mui.Column().Style(s.Gap(gapM)).Children(func() {
					kit.TextField(k, func() kit.TextFieldSpec {
						return kit.TextFieldSpec{
							ID: "ssh-destination", Label: a.T("sshDestination"), Hint: "user@host", Text: destination, Monospace: true,
							Error: destinationProblem.Get(), AutoFocus: true, OnSubmit: func(string) { submit() },
							OnChange: func(string) { destinationProblem.Set("") },
						}
					})
					a.sshAliasChips(k, aliases.Get, destination.Get, func(alias string) {
						destination.Set(alias)
						destinationProblem.Set("")
					})
					kit.TextField(k, func() kit.TextFieldSpec {
						return kit.TextFieldSpec{
							ID: "ssh-name", Label: a.T("sshName"), Hint: settings.HostName(strings.TrimSpace(destination.Get())), Text: name,
							Error: nameProblem.Get(), OnSubmit: func(string) { submit() }, OnChange: func(string) { nameProblem.Set("") },
						}
					})
					kit.TextField(k, func() kit.TextFieldSpec {
						return kit.TextFieldSpec{
							ID: "ssh-port", Label: a.T("sshPort"), Hint: "22", Text: portText, Error: portProblem.Get(),
							OnSubmit: func(string) { submit() }, OnChange: func(string) { portProblem.Set("") },
						}
					})
					kit.TextField(k, func() kit.TextFieldSpec {
						return kit.TextFieldSpec{
							ID: "ssh-identity", Label: a.T("sshIdentityFile"), Hint: "~/.ssh/id_ed25519", Text: identity, Monospace: true,
							Error: identityProblem.Get(), OnSubmit: func(string) { submit() }, OnChange: func(string) { identityProblem.Set("") },
							Trailing: func() {
								kit.IconButton(k, func() kit.IconButtonSpec {
									return kit.IconButtonSpec{ID: "ssh-identity-browse", Icon: "folder", Tooltip: a.T("actionBrowse"), OnClick: func() {
										options := chooseOptions{Title: a.T("sshIdentityChoose"), Initial: filepath.Join(a.home(), ".ssh")}
										a.choose(options, func(chosen string) {
											identity.Set(chosen)
											identityProblem.Set("")
										})
									}}
								})
							},
						}
					})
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
						confirm := a.T("actionSave")
						if !editing {
							confirm = a.T("projectsAddSuggestion")
						}
						return kit.ButtonSpec{ID: "confirm", Kind: kit.FilledButton, Label: confirm, OnClick: submit}
					})
				},
			},
		}
	})
}

// sshAliasChips offers the hosts of the configuration of ssh that hold what is
// typed, to choose the destination from.
func (a *App) sshAliasChips(k kit.Ctx, aliases func() []string, typed func() string, choose func(alias string)) {
	shown := func() []string {
		var shown []string
		needle := strings.ToLower(strings.TrimSpace(typed()))
		exact := false
		for _, alias := range aliases() {
			exact = exact || alias == strings.TrimSpace(typed())
		}
		for _, alias := range aliases() {
			if (exact || strings.Contains(strings.ToLower(alias), needle)) && len(shown) < sshSuggestions {
				shown = append(shown, alias)
			}
		}
		return shown
	}
	mui.Show(func() bool { return len(shown()) > 0 }, func() {
		mui.Column().Key("ssh-aliases").Style(s.Gap(gapS)).Children(func() {
			kit.Label(k, func() string { return a.T("sshDestinationSuggestions") }, kit.Type(kit.LabelLarge), k.Colors().OnSurfaceVariant,
				kit.Breakable())
			mui.Row().Style(s.Wrap(true), s.Gap(gapS), s.GapY(gapS)).Children(func() {
				mui.For(shown, func(alias string) string { return alias }, func(alias string) {
					kit.FilterChip(k, func() kit.ChipSpec {
						return kit.ChipSpec{
							ID: "ssh-alias:" + alias, Label: alias, Selected: strings.TrimSpace(typed()) == alias,
							OnClick: func() { choose(alias) },
						}
					})
				})
			})
		})
	})
}

// wholePath reports whether path names a file wherever ssh runs: a whole path, or
// one of the home.
func wholePath(path string) bool {
	return filepath.IsAbs(path) || path == "~" || strings.HasPrefix(path, "~/") ||
		runtime.GOOS == "windows" && strings.HasPrefix(path, `~\`)
}

// announceSSHHost says that a host was added, and offers to connect to it.
func (a *App) announceSSHHost(host settings.SSHHost) {
	a.env.ShowSnackbar(kit.Snack{
		Text: a.T("sshAdded", "name", host.Name), Action: a.T("environmentConnect"),
		OnAction: func() {
			a.selectEnvironment(host.ID)
			if model, ok := a.workspace.Model(host.ID); ok {
				a.startEnvironment(model.Info())
			}
		},
	})
}

// confirmRemoveSSHHost removes a host once the user agrees: the pages of it give
// way to those of this computer.
func (a *App) confirmRemoveSSHHost(host settings.SSHHost) {
	a.confirm("ssh-remove", confirmation{
		Title: a.says("sshRemoveTitle", "name", host.Name), Body: a.says("sshRemoveBody"), ConfirmLabel: a.says("sshRemove"),
		Icon: "uninstall", Destructive: true,
		OnConfirm: func() {
			if a.shell.environment.Peek() == host.ID {
				a.selectEnvironment(env.LocalID)
			}
			a.updateSettings(func(s *settings.AppSettings) { s.RemoveSSHHost(host.ID) })
		},
	})
}
