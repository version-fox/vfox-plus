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

import (
	"context"
	"errors"
	"net"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/pair"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// Web is the server that other devices connect to, the Docker gateway and the
// phones among them, as the settings of the window allow. The application shows no
// web interface on this computer. The Host of package pair is the one.
type Web interface {
	state.Listenable
	// Start serves other devices as the settings say, and follows them.
	Start()
	// Close stops serving them, and ends the connections.
	Close()
	// Status describes the server for other devices.
	Status() pair.Status
	// Change saves what change does to the settings of how other devices connect,
	// and makes the server match them. A port that cannot be listened on and a
	// certificate that cannot be served with are refused, with a *pair.PortError
	// and a *pair.CertificateError, before anything is saved, and the server that
	// runs goes on. Where apply is not nil, the change ends the connections of the
	// devices that are paired, and the caller must call it to apply the change.
	Change(change func(*settings.AppSettings)) (status pair.Status, apply func(), err error)
	// RemoteLink makes a pairing link for a device on the network, with host as
	// the address of this computer, or the likeliest one when it is empty.
	RemoteLink(host string) (string, error)
	// Publish starts the public tunnel, and returns the address it serves.
	Publish() (string, error)
	// Unpublish ends the public tunnel.
	Unpublish()
	// Devices lists the devices that are paired with this computer.
	Devices() []pair.Device
	// RevokeDevice revokes a paired device, and the devices that it invited.
	RevokeDevice(id string) []string
	// SetAccent says the accent colour of the desktop (0xAARRGGBB), or 0 where it
	// has none, which the colour scheme of the web interface follows while the
	// settings say so.
	SetAccent(argb uint32)
}

// pairChoice is an address that a pairing link may name: what the dialog offers
// and the pairing row lists, with the value that goes into the link.
type pairChoice struct {
	value string
	label string
}

// pairingState is the link that the dialog shows, and the code of it.
type pairingState struct {
	link   string
	host   string
	matrix [][]bool
	err    error
}

// webSection holds what the application asks of the user about other devices: whether they may connect,
// the port and the addresses they reach it at, whether the application stays running for them when the
// window is closed, and which devices are paired.
func (a *App) webSection(k kit.Ctx) {
	current, web := a.mirror.settings, a.mirror.web
	a.followWebFields()
	// The row of the other devices has its parts made anew as the server says that it listens, which comes with the switch, so its pulse is
	// the section's.
	devices := holdPulse(k, func() bool { return current.Get().WebRemote })
	kit.GroupHeader(k, func() string { return a.T("settingsRemote") }, nil)
	kit.ListGroup(k, func() []kit.ListItemSpec {
		settings, status := current.Get(), web.Get().Status
		items := []kit.ListItemSpec{a.remoteItem(k, status, devices)}
		if settings.WebRemote {
			items = append(items, a.portItem(k), a.publicAddressItem(k), a.publishItem(k, status))
			if status.Remote {
				items = append(items, a.pairItem(k, status), a.certificateItem(k))
			}
		}
		items = append(items, a.lightweightItem(k))
		if settings.Lightweight {
			items = append(items, a.quitItem(k))
		}
		return items
	})
	mui.Show(func() bool { return current.Get().WebRemote && web.Get().Status.Remote && len(web.Get().Devices) > 0 }, func() {
		a.devicesSection(k)
	})
}

// followWebFields keeps the fields of the port and of the public address with the settings, also when another device
// changed them: what the person typed and did not save stays until they do.
func (a *App) followWebFields() {
	current := a.mirror.settings
	mui.Watch(func() int { return current.Get().EffectiveWebPort() }, func(effective, _ int) {
		p := &a.pages
		if !p.portReady || effective != p.portSeen {
			p.portReady, p.portSeen = true, effective
			p.portText.Set(itoa(effective))
		}
	})
	mui.Watch(func() string { return current.Get().EffectiveWebAddress() }, func(address, _ string) {
		p := &a.pages
		if !p.publicAddressReady || address != p.publicAddressSeen {
			p.publicAddressReady, p.publicAddressSeen = true, address
			p.publicAddressText.Set(address)
		}
	})
}

// devicesSection lists the devices that are paired with this computer, each of which can be revoked. It is left out
// while none is: the code above pairs one.
func (a *App) devicesSection(k kit.Ctx) {
	kit.GroupHeader(k, func() string { return a.T("webDevices") }, nil)
	kit.ListGroup(k, func() []kit.ListItemSpec {
		devices := a.mirror.web.Get().Devices
		items := make([]kit.ListItemSpec, 0, len(devices))
		for _, device := range devices {
			items = append(items, a.deviceItem(k, device, devices))
		}
		return items
	})
}

// deviceTime is a time as the list of the devices writes it, in the same way in every language.
const deviceTime = "2006-01-02 15:04"

// deviceItem says what a paired device is, when it was paired and seen last, from where, and which device invited it.
func (a *App) deviceItem(k kit.Ctx, device pair.Device, devices []pair.Device) kit.ListItemSpec {
	name := a.deviceName(device)
	return kit.ListItemSpec{
		ID: "web-device-" + device.ID, Title: name, Subtitle: strings.Join(a.deviceLines(device, devices), "\n"),
		// An avatar tells the rows apart, as an icon of every device would not; it follows the name, as the row stays.
		Leading: func(func() kit.Color) {
			kit.Avatar(k, func() kit.AvatarSpec {
				for _, now := range a.mirror.web.Get().Devices {
					if now.ID == device.ID {
						return kit.AvatarSpec{Name: a.deviceName(now), Size: 40}
					}
				}
				return kit.AvatarSpec{Name: name, Size: 40}
			})
		}, Wrap: a.wideSettingsWrap(),
		Trailing: func() {
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{ID: "web-device-revoke-" + device.ID, Kind: kit.TonalButton, Label: a.T("webDeviceRevoke"), OnClick: func() {
					a.confirmRevoke(device)
				}}
			})
		},
	}
}

// deviceLines say when a device was paired and seen last, from where, and which of devices invited it.
func (a *App) deviceLines(device pair.Device, devices []pair.Device) []string {
	lines := []string{a.T("webDeviceSeen", "paired", device.PairedAt.Local().Format(deviceTime), "seen", device.LastSeen.Local().Format(deviceTime))}
	if device.Address != "" {
		lines = append(lines, a.T("webDeviceFrom", "address", device.Address))
	}
	if device.InvitedBy == "" {
		return lines
	}
	invited := a.T("webDeviceInvitedByGone")
	if i := slices.IndexFunc(devices, func(other pair.Device) bool { return other.ID == device.InvitedBy }); i >= 0 {
		invited = a.T("webDeviceInvitedBy", "device", a.deviceName(devices[i]))
	}
	return append(lines, invited)
}

// deviceName is what a paired device is called: its kind, and what else it says of itself.
func (a *App) deviceName(device pair.Device) string {
	kind := "webDeviceOther"
	switch device.Kind {
	case pair.DeviceBrowser:
		kind = "webDeviceBrowser"
	case pair.DeviceGateway:
		kind = "webDeviceGateway"
	case pair.DevicePhone:
		kind = "webDevicePhone"
	}
	if device.Name == "" {
		return a.T(kind)
	}
	return a.T(kind) + " · " + device.Name
}

// confirmRevoke asks before a device is revoked, which cannot be undone but by pairing it again.
func (a *App) confirmRevoke(device pair.Device) {
	a.confirm("web-revoke", confirmation{
		Title: a.says("webDeviceRevokeTitle"), Body: a.says("webDeviceRevokeBody", "device", a.deviceName(device)),
		ConfirmLabel: a.says("webDeviceRevoke"), Icon: "otherDevices", Destructive: true,
		OnConfirm: func() { a.web.RevokeDevice(device.ID) },
	})
}

// switchItem is an item of a list with a switch at its end. A switch that cannot be
// flipped now is left out of the interaction. A binding makes it; the switch follows on, enabled and label, which read
// what the binding reads. The icon and the row pulse whenever on changes, whoever flips the switch.
func (a *App) switchItem(k kit.Ctx, id, title, subtitle, iconName string, on, enabled func() bool, label func() string, change func(on bool)) kit.ListItemSpec {
	return kit.ListItemSpec{
		ID: id, Title: title, Subtitle: subtitle, Wrap: a.wideSettingsWrap(),
		Leading: kit.PulsingIcon(k, iconName, on), Parts: kit.PulsingParts(k, on),
		OnClick: func() { change(!mui.Untrack(on)) }, Unavailable: !enabled(),
		Trailing: func() {
			kit.Switch(k, func() kit.SwitchSpec {
				return kit.SwitchSpec{ID: id + "-switch", On: on(), Label: label(), Disabled: !enabled(), OnChange: change}
			})
		},
	}
}

func (a *App) lightweightItem(k kit.Ctx) kit.ListItemSpec {
	settingsNow := a.mirror.settings
	item := a.switchItem(k, "lightweight", a.T("settingsLightweight"), "", "lightweight",
		func() bool { return settingsNow.Get().Lightweight }, func() bool { return true },
		func() string { return a.T("settingsLightweight") },
		func(on bool) { a.updateSettings(func(s *settings.AppSettings) { s.Lightweight = on }) })
	// What it does is the tip of the row, for those who ask.
	item.Tip = a.T("settingsLightweightHelp")
	return item
}

func (a *App) remoteItem(k kit.Ctx, status pair.Status, pulse heldPulse) kit.ListItemSpec {
	subtitle := ""
	switch {
	case status.RemoteError != "":
		subtitle = a.T("webRemoteFailed", "reason", status.RemoteError)
	case status.Remote:
		subtitle = a.T("webRemoteListening", "port", itoa(status.Port))
	}
	settingsNow := a.mirror.settings
	item := a.switchItem(k, "web-remote", a.T("settingsRemote"), subtitle, "otherDevices",
		func() bool { return settingsNow.Get().WebRemote }, func() bool { return true }, func() string { return a.T("settingsRemote") },
		a.allowOtherDevices)
	// The subtitle comes and goes with the switch, and the item makes its parts anew then: the pulse is the section's, not the parts'.
	item.Leading, item.Parts = pulse.leading(k, "otherDevices"), pulse.parts()
	return item
}

// allowOtherDevices lets other devices connect, after the user has confirmed, or stops them, which asks first while
// devices are paired: every pairing ends with the server.
func (a *App) allowOtherDevices(allow bool) {
	if !allow {
		a.changeWebAsking("web-remote-off", confirmation{
			Title: a.says("webRemoteOffTitle"), ConfirmLabel: a.says("webRemoteOffAction"), Icon: "otherDevices",
		}, func(s *settings.AppSettings) { s.WebRemote = false })
		return
	}
	a.confirm("web-remote", confirmation{
		Title: a.says("webRemoteConfirmTitle"), Body: a.says("webRemoteConfirmBody"), ConfirmLabel: a.says("webRemoteConfirmAction"), Icon: "otherDevices",
		OnConfirm: func() {
			a.pages.pairing.Set(nil)
			a.updateSettings(func(s *settings.AppSettings) { s.WebRemote = true })
		},
	})
}

// changeWeb saves a change of how other devices connect through the server, which
// refuses a port that it cannot listen on and a certificate that it cannot serve
// with before anything is saved, and goes on serving as it did: the settings then
// say what is the case, as they do not when a refused change is saved and the
// server stops for it. It says why a change was refused.
func (a *App) changeWeb(change func(*settings.AppSettings)) {
	_, apply, err := a.web.Change(change)
	if apply != nil {
		// The change ends the connections of the devices, which nobody has to be
		// answered before: the application is the one that changes them.
		apply()
	}
	var port *pair.PortError
	var certificate *pair.CertificateError
	switch {
	case err == nil:
		a.settingsSaved()
	case errors.As(err, &port):
		a.notify(a.T("webPortRefused", "port", itoa(port.Port), "reason", port.Err.Error()))
	case errors.As(err, &certificate):
		a.notify(a.T("webCertificateRefused", "reason", certificate.Err.Error()))
	default:
		a.notify(a.describeError(err))
	}
}

// changeWebAsking is changeWeb for a change that ends the connections of the devices that are paired, which then have to
// pair again: it asks first while there are any, and says so. question has the title, the label of the button, and what
// to do when the question is closed, whichever way. A server with no device paired has no connection to end.
func (a *App) changeWebAsking(id string, question confirmation, change func(*settings.AppSettings)) {
	question.Body = a.says("webSessionsEndBody")
	question.Destructive = true
	question.OnConfirm = func() { a.changeWeb(change) }
	if len(a.web.Devices()) > 0 {
		a.confirm(id, question)
		return
	}
	if question.OnClose != nil {
		question.OnClose()
	}
	question.OnConfirm()
}

// setWebPort moves the server for other devices to port, after the question while devices are paired. The field holds the
// port of the settings again once the question is closed, and where the port is refused. The port that is set already is
// no move and asks nothing, but it is saved all the same: it makes a server that could not listen on it try again.
func (a *App) setWebPort(port int) {
	revert := func() { a.pages.portText.Set(itoa(a.workspace.Settings.Settings().EffectiveWebPort())) }
	change := func(s *settings.AppSettings) { s.WebPort = port }
	if port == a.workspace.Settings.Settings().EffectiveWebPort() {
		a.changeWeb(change)
		revert()
		return
	}
	a.changeWebAsking("web-port", confirmation{
		Title: a.says("webPortConfirmTitle", "port", itoa(port)), ConfirmLabel: a.says("webPortConfirmAction"), Icon: "otherDevices",
		OnClose: revert,
	}, change)
}

// portItem is the port that other devices connect to.
func (a *App) portItem(k kit.Ctx) kit.ListItemSpec {
	save := func(text string) {
		port, err := strconv.Atoi(strings.TrimSpace(text))
		if err != nil || !settings.ValidWebPort(port) {
			a.pages.portText.Set(itoa(a.workspace.Settings.Settings().EffectiveWebPort()))
			a.notify(a.T("webPortInvalid", "min", itoa(settings.MinWebPort), "max", itoa(settings.MaxWebPort)))
			return
		}
		a.setWebPort(port)
	}
	// The port that the server listens on pulses the row where it changes, the one of the settings and not the text of the field, which
	// follows it and holds what the person typed meanwhile.
	listening := func() int { return a.mirror.settings.Get().EffectiveWebPort() }
	return kit.ListItemSpec{
		ID: "web-port", Title: a.T("settingsWebPort"), Subtitle: a.T("settingsWebPortHelp"), Wrap: a.wideSettingsWrap(),
		Leading: kit.PulsingIcon(k, "proxy", listening), Parts: kit.PulsingParts(k, listening),
		Trailing: func() {
			kit.TextField(k, kit.TextFieldSpec{
				ID: "web-port.field", Hint: itoa(settings.DefaultWebPort), Text: a.pages.portText, Dense: true, Monospace: true, Keyboard: mui.KeyboardNumber,
				OnSubmit: save, OnBlur: save,
			}).Style(s.Width(func() float32 { return min(scaled(k, 144), a.settingsContentWidth()) }))
		},
	}
}

// publicAddressItem is the address at which something else publishes the
// interface: pairing links and the code a phone scans carry it instead of the
// address of this computer on the network.
func (a *App) publicAddressItem(k kit.Ctx) kit.ListItemSpec {
	save := func(text string) {
		address := strings.TrimRight(strings.TrimSpace(text), "/")
		if address != "" && !settings.ValidWebAddress(address) {
			a.pages.publicAddressText.Set(a.workspace.Settings.Settings().EffectiveWebAddress())
			a.notify(a.T("settingsWebPublicAddressInvalid"))
			return
		}
		a.pages.publicAddressSeen = address
		a.changeWeb(func(s *settings.AppSettings) { s.WebPublicAddress = address })
	}
	published := func() string { return a.mirror.settings.Get().EffectiveWebAddress() }
	return kit.ListItemSpec{
		ID: "web-public-address", Title: a.T("settingsWebPublicAddress"), Subtitle: a.T("settingsWebPublicAddressHelp"),
		Leading: kit.PulsingIcon(k, "proxy", published), Parts: kit.PulsingParts(k, published), Wrap: a.wideSettingsWrap(),
		Trailing: func() {
			kit.TextField(k, kit.TextFieldSpec{
				ID: "web-public-address.field", Hint: "https://vfox.example.com", Text: a.pages.publicAddressText,
				Dense: true, OnSubmit: save, OnBlur: save,
			}).Style(s.Width(func() float32 { return min(scaled(k, 260), a.settingsContentWidth()) }))
		},
	}
}

// publishItem publishes the interface for other devices through a quick tunnel
// of Cloudflare: a random public address, no account, while the switch is on.
func (a *App) publishItem(k kit.Ctx, status pair.Status) kit.ListItemSpec {
	subtitle := a.T("settingsPublishHelp")
	switch {
	case status.TunnelURL != "":
		subtitle = status.TunnelURL
	case a.pages.publishing.Get():
		subtitle = a.T("settingsPublishBusy")
	case status.TunnelError != "":
		subtitle = a.T("settingsPublishEnded", "reason", status.TunnelError)
	}
	web := a.mirror.web
	on := func() bool { return web.Get().Status.TunnelURL != "" }
	enabled := func() bool { return web.Get().Status.Remote && !a.pages.publishing.Get() }
	return a.switchItem(k, "web-publish", a.T("settingsPublish"), subtitle, "otherDevices", on, enabled,
		func() string { return a.T("settingsPublish") }, func(want bool) {
			if !want {
				a.web.Unpublish()
				return
			}
			body := a.says("settingsPublishConfirmBody")
			if pair.CloudflaredPath() == "" {
				body = a.says("settingsPublishDownloadBody")
			}
			a.confirm("web-publish", confirmation{
				Title: a.says("settingsPublishConfirmTitle"), Body: body,
				ConfirmLabel: a.says("settingsPublishConfirmAction"), Icon: "otherDevices",
				OnConfirm: func() { a.publish() },
			})
		})
}

// publish downloads the tunnel program when it is not there yet, then starts
// the tunnel off the main thread, and tells what became of it.
func (a *App) publish() {
	a.pages.publishing.Set(true)
	publishing := a.pages.publishing
	go func() {
		if pair.CloudflaredPath() == "" {
			a.post(func() { a.notify(a.T("settingsPublishDownloading")) })
			if _, err := pair.DownloadCloudflared(context.Background()); err != nil {
				a.post(func() {
					publishing.Set(false)
					a.notify(a.T("settingsPublishDownloadFailed", "reason", a.describeError(err)))
				})
				return
			}
		}
		_, err := a.web.Publish()
		a.post(func() {
			publishing.Set(false)
			if err != nil {
				a.notify(a.T("settingsPublishFailed", "reason", a.describeError(err)))
			}
		})
	}()
}

// reachable lists the addresses that other devices connect to.
func reachable(status pair.Status) []string {
	addresses := make([]string, 0, len(status.Addresses))
	for _, address := range status.Addresses {
		addresses = append(addresses, "https://"+net.JoinHostPort(address, itoa(status.Port)))
	}
	return addresses
}

// pairItem shows the code that a phone scans.
func (a *App) pairItem(k kit.Ctx, status pair.Status) kit.ListItemSpec {
	addresses := a.pairAddresses(status)
	subtitle := a.T("webPairNone")
	if len(addresses) > 0 {
		subtitle = a.T("webReachable", "addresses", strings.Join(addresses, " · "))
	}
	web := a.mirror.web
	return kit.ListItemSpec{
		ID: "web-pair", Title: a.T("webPair"), Subtitle: subtitle, Leading: icon(k, "qrCode"), Wrap: a.wideSettingsWrap(),
		Trailing: func() {
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{
					ID: "web-pair-button", Kind: kit.TonalButton, Label: a.T("webPairShow"), Disabled: len(a.pairAddresses(web.Get().Status)) == 0,
					OnClick: func() { a.showPairing("") },
				}
			})
		},
	}
}

// pairPublic is the address at which something else publishes the interface —
// the tunnel of the application, or the proxy or gateway of the settings — or
// empty when a pairing link names this computer instead.
func (a *App) pairPublic(status pair.Status) string {
	if status.TunnelURL != "" {
		return status.TunnelURL
	}
	return a.mirror.settings.Get().EffectiveWebAddress()
}

// pairAddresses are the addresses that the pairing row shows: the public one
// first, then the ones of this computer on the networks it is on.
func (a *App) pairAddresses(status pair.Status) []string {
	addresses := reachable(status)
	if public := a.pairPublic(status); public != "" {
		addresses = append([]string{public}, addresses...)
	}
	return addresses
}

// pairChoices are the addresses that the pairing dialog offers: what goes into
// the link, and the short label of it.
func (a *App) pairChoices(status pair.Status) []pairChoice {
	choices := make([]pairChoice, 0, len(status.Addresses)+1)
	if public := a.pairPublic(status); public != "" {
		choices = append(choices, pairChoice{public, strings.TrimPrefix(strings.TrimPrefix(public, "https://"), "http://")})
	}
	for _, address := range status.Addresses {
		choices = append(choices, pairChoice{address, address})
	}
	return choices
}

// certificateItem says which certificate other devices get, and lets the user bring their own.
func (a *App) certificateItem(k kit.Ctx) kit.ListItemSpec {
	cs := k.Colors()
	current, web := a.mirror.settings, a.mirror.web
	custom := func() bool { now := current.Get(); return now.WebCertificate != "" || now.WebKey != "" }
	// The certificate and its key are the setting: the row pulses when either changes, and not as the server takes the certificate.
	chosen := func() [2]string { now := current.Get(); return [2]string{now.WebCertificate, now.WebKey} }
	return kit.ListItemSpec{
		ID: "web-certificate", Title: a.T("webCertificate"), Wrap: a.wideSettingsWrap(),
		Leading: kit.PulsingIcon(k, "certificate", chosen), Parts: kit.PulsingParts(k, chosen),
		// The fingerprint is to be compared with the one that the other device shows, so it is
		// text that can be selected, in lines that fit the item: a line of colons does not break.
		SubtitleWidget: func(func() kit.Color) {
			mui.Column().Children(func() {
				kit.Label(k, func() string {
					if web.Get().Status.SelfSigned {
						return a.T("webCertificateMade")
					}
					return a.T("webCertificateOwn", "file", current.Get().WebCertificate)
				}, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable())
				kit.Label(k, func() string { return a.T("webFingerprint") }, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant)
				lines := func() []string {
					// Beside the buttons, the lines have what they leave.
					room := a.settingsContentWidth()
					if !a.wideSettingsWrap() {
						room -= kit.ButtonWidth(k, kit.ButtonSpec{Label: a.T("actionBrowse")}) + gapL
						if custom() {
							room -= 48 + gapXS
						}
					}
					return fingerprintLines(web.Get().Status.Fingerprint, fingerprintBytesPerLine(k, room))
				}
				mui.For(lines, func(line string) string { return line }, func(line string) {
					kit.Label(k, line, kit.Type(kit.BodySmall), cs.OnSurfaceVariant, kit.Selectable(), kit.Monospace())
				})
			})
		},
		Trailing: func() {
			mui.Row().Style(s.Gap(gapXS)).Children(func() {
				mui.Show(custom, func() {
					kit.IconButton(k, func() kit.IconButtonSpec {
						return kit.IconButtonSpec{ID: "web-certificate-reset", Icon: "close", Tooltip: a.T("webCertificateReset"), OnClick: func() {
							a.changeCertificate("", "")
						}}
					})
				})
				kit.Button(k, func() kit.ButtonSpec {
					return kit.ButtonSpec{ID: "web-certificate-button", Kind: kit.TonalButton, Label: a.T("actionBrowse"), OnClick: a.chooseCertificate}
				})
			})
		},
	}
}

// fingerprintBytesPerLine is how many bytes of a fingerprint a line holds in a width of dp, at most sixteen, which is two
// lines for a SHA-256 fingerprint. A byte is two characters of the monospaced font and a colon; the width of a character
// is measured, so that the lines follow the text scale, which a binding that calls it follows.
func fingerprintBytesPerLine(k kit.Ctx, width float32) int {
	character, _ := k.MeasureMono("0", kit.Type(kit.BodySmall), k.TextScale(), 0)
	if character <= 0 {
		return 16
	}
	return max(4, min(16, int((width/character+1)/3)))
}

// fingerprintLines breaks a fingerprint, the bytes of it in hexadecimal and separated by
// colons, into lines of perLine bytes.
func fingerprintLines(fingerprint string, perLine int) []string {
	bytes := strings.Split(fingerprint, ":")
	var lines []string
	for len(bytes) > perLine {
		lines = append(lines, strings.Join(bytes[:perLine], ":"))
		bytes = bytes[perLine:]
	}
	return append(lines, strings.Join(bytes, ":"))
}

// chooseCertificate asks for the certificate and then for its key.
func (a *App) chooseCertificate() {
	a.choose(chooseOptions{Title: a.T("webCertificateFile"), Initial: a.home(), FilterLabel: a.T("webCertificateFilter"), Extensions: []string{"pem", "crt", "cer"}}, func(certificate string) {
		a.choose(chooseOptions{Title: a.T("webKeyFile"), Initial: a.home(), FilterLabel: a.T("webCertificateFilter"), Extensions: []string{"pem", "key"}}, func(key string) {
			a.changeCertificate(certificate, key)
		})
	})
}

// changeCertificate makes the server serve with the certificate and the key, or with the one that the application makes where
// both are empty. A server restarts for it, which ends the connections of the devices that are paired, so it asks while there
// are any, and a certificate that the server cannot serve with is refused and changes nothing.
func (a *App) changeCertificate(certificate, key string) {
	a.changeWebAsking("web-certificate-change", confirmation{
		Title: a.says("webCertificateConfirmTitle"), ConfirmLabel: a.says("webCertificateConfirmAction"), Icon: "otherDevices",
	}, func(s *settings.AppSettings) { s.WebCertificate, s.WebKey = certificate, key })
}

// quitItem ends the application, which closing the window no longer does.
// The confirm dialog explains what quitting ends, so the row needs no help.
func (a *App) quitItem(k kit.Ctx) kit.ListItemSpec {
	return kit.ListItemSpec{
		ID: "web-quit", Title: a.T("webQuit"), Leading: icon(k, "quit"), Wrap: a.wideSettingsWrap(),
		Trailing: func() {
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{ID: "web-quit-button", Kind: kit.TonalButton, Label: a.T("webQuitAction"), OnClick: func() {
					a.confirm("web-quit", confirmation{
						Title: a.says("webQuitConfirmTitle"), Body: a.says("webQuitConfirmBody"), ConfirmLabel: a.says("webQuitAction"), Icon: "quit", Destructive: true,
						OnConfirm: a.desktop.quit,
					})
				}}
			})
		},
	}
}

// pairingWidth is the width in dp of the dialog of the pairing at the most.
const pairingWidth = 440

// showPairing opens the dialog with the code that a phone scans, for host, the address of
// this computer, or the likeliest one when it is empty.
func (a *App) showPairing(host string) {
	a.makePairing(host)
	pairing := a.pages.pairing
	a.env.ShowDialog("web-pair", func(k kit.Ctx, closeDialog func()) kit.DialogSpec {
		cs := k.Colors()
		return kit.DialogSpec{
			Icon: "qrCode", TitleFunc: func() string { return a.T("webPair") }, MaxWidth: pairingWidth,
			Content: func() {
				mui.Column().Style(s.Gap(gapM), s.Align(s.Center)).Children(func() { a.pairingContent(k) })
			},
			Actions: []func(){
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						now := pairing.Get()
						return kit.ButtonSpec{ID: "copy-link", Kind: kit.TextButton, Label: a.T("webCopyLink"), Disabled: now == nil || now.err != nil, OnClick: func() {
							a.copy(pairing.Peek().link)
							a.notify(a.T("actionCopied"))
						}}
					})
				},
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "new-code", Kind: kit.TextButton, Label: a.T("webPairNew"), OnClick: func() {
							host := ""
							if now := pairing.Peek(); now != nil {
								host = now.host
							}
							a.makePairing(host)
						}}
					})
				},
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "close", Kind: kit.TextButton, Label: a.T("actionClose"), OnClick: func() {
							pairing.Set(nil)
							closeDialog()
						}, Content: cs.Primary}
					})
				},
			},
		}
	})
}

// makePairing makes a link for a phone, and the code of it.
func (a *App) makePairing(host string) {
	link, err := a.web.RemoteLink(host)
	pairing := &pairingState{link: link, host: host, err: err}
	if err == nil {
		pairing.matrix, pairing.err = pair.QRMatrix(link)
	}
	a.pages.pairing.Set(pairing)
}

// pairingContent is what the pairing dialog shows: the code, how to use it, the addresses
// to choose from when the computer has more than one, and the link.
func (a *App) pairingContent(k kit.Ctx) {
	cs := k.Colors()
	pairing := a.pages.pairing
	failed := func() bool { now := pairing.Get(); return now == nil || now.err != nil }
	mui.Show(failed, func() {
		kit.Label(k, func() string {
			if now := pairing.Get(); now != nil && now.err != nil {
				return a.T("webLinkFailed", "reason", a.describeError(now.err))
			}
			return a.T("webPairNone")
		}, kit.Type(kit.BodyMedium), cs.Error)
	}, func() {
		qrCode(k, func() [][]bool {
			if now := pairing.Get(); now != nil {
				return now.matrix
			}
			return nil
		}, 240).Role(mui.RoleImage).Label(func() string { return a.T("webPairQrCode") })
		kit.Label(k, func() string { return a.T("webPairHelp", "minutes", itoa(int(pair.DefaultTokenTTL.Minutes()))) },
			kit.Type(kit.BodyMedium), cs.OnSurfaceVariant)
		choices := func() []pairChoice { return a.pairChoices(a.mirror.web.Get().Status) }
		mui.Show(func() bool { return len(choices()) > 1 }, func() {
			// The addresses of a computer are as many as its networks, and an IPv6 one is 39 characters: they are segments while they fit
			// the dialog, and a dropdown when they do not.
			kit.ButtonGroup(k, func() kit.ButtonGroupSpec {
				list := choices()
				segments := make([]kit.Segment, 0, len(list))
				selected := ""
				if now := pairing.Get(); now != nil {
					selected = now.host
				}
				if selected == "" && len(list) > 0 {
					selected = list[0].value
				}
				for _, choice := range list {
					segments = append(segments, kit.Segment{Value: choice.value, Label: choice.label})
				}
				return kit.ButtonGroupSpec{
					ID: "pair-hosts", Selected: selected, Segments: segments,
					OnSelect: func(address string) { a.makePairing(address) },
					MaxWidth: kit.DialogContentWidth(k, pairingWidth), Collapse: true,
				}
			})
		})
		kit.Label(k, func() string {
			if now := pairing.Get(); now != nil {
				return now.link
			}
			return ""
		}, kit.Type(kit.BodySmall), cs.OnSurfaceVariant, kit.Selectable(), kit.Monospace(), kit.Breakable())
	})
}

// qrCode draws the modules of a QR code, black on white whatever the theme is: a scanner
// reads the contrast and not the colours. The matrix has the quiet zone around the code. It draws matrix again where it
// changes.
func qrCode(_ kit.Ctx, matrix func() [][]bool, size float32) mui.Element {
	el := mui.Column().Style(s.Width(size), s.Height(size), s.NoShrink(true))
	black, white := s.RGB(0, 0, 0), s.RGB(255, 255, 255)
	el.Draw(func(p *mui.Painter, r mui.Rect) {
		p.Fill(r, white, 12)
		modules := mui.Untrack(matrix)
		if len(modules) == 0 {
			return
		}
		module := min(r.W, r.H) / float32(len(modules))
		for y, row := range modules {
			for x := 0; x < len(row); x++ {
				if !row[x] {
					continue
				}
				end := x
				for end < len(row) && row[end] {
					end++
				}
				p.Fill(mui.Rect{X: r.X + float32(x)*module, Y: r.Y + float32(y)*module, W: float32(end-x) * module, H: module}, black, 0)
				x = end
			}
		}
	})
	mui.Effect(func() {
		matrix()
		el.Repaint()
	})
	return el
}
