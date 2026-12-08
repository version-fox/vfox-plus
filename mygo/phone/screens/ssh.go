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

// The SSH hosts of the computer: what a tab says of one that is not connected, or
// cannot be reached, and why connecting to one failed. The computer adds, edits
// and removes them; the phone connects to them.

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// sshPage is what the page of an SSH host keeps while the app runs: whether it shows
// what ssh said, of the host with the ID, and the copy of its command.
type sshPage struct {
	details *ui.Signal[string]
	copy    *shellState
}

// newSSHPage returns the state of the page of a host that shows nothing yet.
func newSSHPage() sshPage {
	return sshPage{details: ui.NewSignal(""), copy: newShellState()}
}

// sshFailureMessages are the keys of the short and of the whole message of each
// failure of SSH, by the reason that the computer gives.
var sshFailureMessages = map[string][2]string{
	remote.SSHAuthentication: {"sshShortAuthentication", "phoneSshFailureAuthentication"},
	remote.SSHUnknownHostKey: {"sshShortUnknownHostKey", "phoneSshFailureUnknownHostKey"},
	remote.SSHChangedHostKey: {"sshShortChangedHostKey", "phoneSshFailureChangedHostKey"},
	remote.SSHUnreachable:    {"sshShortUnreachable", "sshFailureUnreachable"},
	remote.SSHUnsupported:    {"sshShortUnsupported", "sshFailureUnsupported"},
	remote.SSHNoClient:       {"sshShortNoClient", "phoneSshFailureNoClient"},
	remote.SSHFailed:         {"sshShortFailed", "phoneSshFailureFailed"},
}

// sshFailure are the keys of the messages of a failure; a reason of a newer
// computer is a failure.
func sshFailure(reason string) [2]string {
	if keys, ok := sshFailureMessages[reason]; ok {
		return keys
	}
	return sshFailureMessages[remote.SSHFailed]
}

// sshShortFailure is how an SSH host failed, in a few words.
func sshShortFailure(reason string) string { return sshShortFailureBy(tr, reason) }

// sshShortFailureBy is sshShortFailure said with say.
func sshShortFailureBy(say sayer, reason string) string { return say(sshFailure(reason)[0]) }

// sshCommandHelps reports whether the command that connects to a host in a
// terminal helps with a failure.
func sshCommandHelps(reason string) bool {
	return reason != remote.SSHUnreachable && reason != remote.SSHUnsupported && reason != remote.SSHNoClient
}

// isSSH reports whether an environment is an SSH host.
func isSSH(e remote.Environment) bool { return environmentKind(e) == remote.EnvironmentSSH }

// sshMessage says in place of a tab that the SSH host that is chosen is not
// connected, or why it cannot be reached, and reports whether it did: one whose
// vfox fails is shown as the other environments are. m is what the message says,
// and view the environments as m was read.
func (r *Root) sshMessage(k kit.Ctx, view environmentView, m environmentMessageOf, show func(func() kit.StatusSpec)) bool {
	e := view.chosen
	if !isSSH(e) {
		return false
	}
	stopped := m.availability == remote.AvailabilityStopped && !e.Running
	connect := func() {
		if !e.Running {
			r.environmentStartButton(k, e)
			return
		}
		kit.Button(k, func() kit.ButtonSpec {
			return kit.ButtonSpec{
				ID: "environmentRetry", Kind: kit.TonalButton, Label: tr("actionRetry"), Icon: "retry", OnClick: r.refreshEnvironments,
			}
		})
	}
	failure := e.Failure
	// The message says its words again in another language, and keeps its buttons.
	switch {
	case stopped && m.starting:
		// While it connects, the computer may ask there for a password or a code.
		show(func() kit.StatusSpec {
			return kit.StatusSpec{
				Icon: environmentIcon(e), Title: tr("environmentNotConnectedTitle", "name", environmentName(e)), Body: tr("phoneSshConnectingBody"),
				Actions: []func(){connect},
			}
		})
	case stopped && failure == nil:
		show(func() kit.StatusSpec {
			return kit.StatusSpec{
				Icon: environmentIcon(e), Title: tr("environmentNotConnectedTitle", "name", environmentName(e)), Body: tr("phoneEnvNotConnectedBody"),
				Actions: []func(){connect},
			}
		})
	case failure != nil && (stopped || m.availability == remote.AvailabilityBroken):
		show(func() kit.StatusSpec {
			return kit.StatusSpec{
				Icon: "error", IsError: true, Title: tr("sshFailureTitle", "name", environmentName(e)), Body: tr(sshFailure(failure.Reason)[1]),
				Extra: func() { r.sshDetails(k, e.ID, *failure) }, Actions: []func(){connect},
			}
		})
	default:
		return false
	}
	return true
}

// tellUnconnected says why the SSH hosts that the phone asked for could not be
// connected to, where no page does: the tabs about vfox of the host that is shown
// explain it. sync calls it.
func (r *Root) tellUnconnected() {
	r.mu.Lock()
	unconnected := r.unconnected
	r.unconnected = nil
	r.mu.Unlock()
	if len(unconnected) == 0 {
		return
	}
	list, _ := r.service.Environments().Value()
	_, above := r.app.Top()
	for _, e := range unconnected {
		if r.service.Selected() == e.ID && r.app.Tab() != app.TabSettings && !above {
			continue
		}
		reason := remote.SSHFailed
		for _, listed := range list.Environments {
			if listed.ID == e.ID && listed.Failure != nil {
				reason = listed.Failure.Reason
			}
		}
		r.env.ShowSnackbar(kit.Snack{Text: once("environmentConnectFailed", "name", environmentNameBy(once, e), "reason", sshShortFailureBy(once, reason))})
	}
}

// sshDetails shows the command that connects to the host in a terminal of the
// computer, where it helps, and, on request, what ssh said.
func (r *Root) sshDetails(k kit.Ctx, id string, failure remote.SSHFailure) {
	cs := k.Colors()
	if failure.Command != "" && sshCommandHelps(failure.Reason) {
		r.copyCommand(k, "sshCommand", failure.Command, r.ssh.copy)
	}
	if failure.Message == "" {
		return
	}
	open := func() bool { return r.ssh.details.Get() == id }
	ui.Row().Style(s.Justify(s.Center)).Children(func() {
		kit.Button(k, func() kit.ButtonSpec {
			icon := "expandMore"
			if open() {
				icon = "expandLess"
			}
			return kit.ButtonSpec{
				ID: "sshDetails", Kind: kit.TextButton, Label: tr("sshDetails"), Icon: icon,
				OnClick: func() {
					if r.ssh.details.Peek() == id {
						r.ssh.details.Set("")
					} else {
						r.ssh.details.Set(id)
					}
				},
			}
		})
	})
	ui.Show(open, func() {
		kit.Card(k, kit.CardSpec{
			ID: "sshSaid", Color: cs.SurfaceContainerLowest, Radius: kit.CornerMedium, Content: cs.OnSurface,
			Children: func() {
				ui.Column().Style(s.MinWidth(0), s.Padding(12, 16)).Children(func() {
					kit.Label(k, failure.Message, kit.Type(kit.BodySmall), cs.OnSurfaceVariant, kit.Monospace(), kit.Breakable(), kit.Selectable())
				})
			},
		}).Style(s.MinWidth(0))
	})
}
