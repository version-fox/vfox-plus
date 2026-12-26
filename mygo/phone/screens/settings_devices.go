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

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// The states of the list of the paired devices.
const (
	devicesLoading = iota
	devicesListed
	devicesFailed
	// devicesAbsent is a computer with an older vfox+, which has no list, and a computer that lists none.
	devicesAbsent
)

// deviceList is what the computer said of the paired devices.
type deviceList struct {
	state   int
	devices []remote.Device
	err     error
}

// sameDeviceList reports whether two lists say the same, which is what the rows show of them.
func sameDeviceList(a, b deviceList) bool {
	return a.state == b.state && slices.Equal(a.devices, b.devices) && errors.Is(a.err, b.err)
}

// devicesOf is what the list of the paired devices shows of the resource that reads it: the devices once it has them, which stay
// where a later reading fails; why it failed, where it has none; and nothing where the computer has no list. A reading that the
// app's going to the background cancelled is no failure: the resource has no error of it, stays as it was, and is read again as
// the app comes back (app.Resource.Cancel), so that it shows nothing, as it does while it is read for the first time.
func devicesOf(res app.Resource[[]remote.Device]) deviceList {
	devices, loaded := res.Value()
	err := res.Err()
	switch {
	case errors.Is(err, remote.ErrNotFound):
		return deviceList{state: devicesAbsent}
	case loaded && len(devices) > 0:
		return deviceList{state: devicesListed, devices: devices}
	case err != nil:
		return deviceList{state: devicesFailed, err: err}
	case loaded:
		return deviceList{state: devicesAbsent}
	}
	return deviceList{state: devicesLoading}
}

// devicesTime is a time of the list as it is written there, in the time of the phone and the same way in every language, as
// the desktop and the web interface write it.
const devicesTime = "2006-01-02 15:04"

// deviceTimeText writes a time of the computer (RFC 3339), or as it came where it is not one.
func deviceTimeText(utc string) string {
	at, err := time.Parse(time.RFC3339, utc)
	if err != nil {
		return utc
	}
	return at.Local().Format(devicesTime)
}

// deviceName is what a paired device is called: its kind, and what else it says of itself, such as Browser · Firefox · Windows.
func deviceName(device remote.Device) string {
	kind := "webDeviceOther"
	switch device.Kind {
	case "browser":
		kind = "webDeviceBrowser"
	case "gateway":
		kind = "webDeviceGateway"
	case "phone":
		kind = "webDevicePhone"
	}
	if device.Name == "" {
		return tr(kind)
	}
	return tr(kind) + " · " + device.Name
}

// deviceLines say what the row of a device says under its name: that it is this phone, when it paired and was seen last, from
// where, and which device invited it.
func deviceLines(device remote.Device, devices []remote.Device) []string {
	var lines []string
	if device.Current {
		lines = append(lines, tr("phoneDeviceThis"))
	}
	lines = append(lines, tr("webDeviceSeen", "paired", deviceTimeText(device.PairedAt), "seen", deviceTimeText(device.LastSeenAt)))
	if device.Address != "" {
		lines = append(lines, tr("webDeviceFrom", "address", device.Address))
	}
	if device.InvitedBy != "" {
		invited := tr("webDeviceInvitedByGone")
		if i := slices.IndexFunc(devices, func(other remote.Device) bool { return other.ID == device.InvitedBy }); i >= 0 {
			invited = tr("webDeviceInvitedBy", "device", deviceName(devices[i]))
		}
		lines = append(lines, invited)
	}
	return lines
}

// endsThisConnection reports whether revoking device ends the connection of this phone: it is this phone, or a device that
// invited it, directly or through others, since revoking a device revokes those that it invited.
func endsThisConnection(device remote.Device, devices []remote.Device) bool {
	seen := map[string]bool{}
	at := slices.IndexFunc(devices, func(d remote.Device) bool { return d.Current })
	for at >= 0 && !seen[devices[at].ID] {
		if devices[at].ID == device.ID {
			return true
		}
		seen[devices[at].ID] = true
		inviter := devices[at].InvitedBy
		at = slices.IndexFunc(devices, func(d remote.Device) bool { return d.ID == inviter })
	}
	return false
}

// settingsDevicesSection lists the devices that are paired with the computer, each with the button that revokes it, as the
// web interface and the desktop do (GET /api/devices, DELETE /api/devices/<id>). It is left out where the computer has no
// list, an older vfox+, and while it is read. res is the resource that reads it (Service.Devices), which the tab follows too, so
// that the indicator of a pull spins while it is read.
func (r *Root) settingsDevicesSection(k kit.Ctx, res *ui.Store[app.Resource[[]remote.Device]]) {
	list := ui.NewMemoFunc(func() deviceList { return devicesOf(res.Get()) }, sameDeviceList)
	revoke := func(device remote.Device, devices []remote.Device) {
		current := ""
		if i := slices.IndexFunc(devices, func(d remote.Device) bool { return d.Current }); i >= 0 {
			current = devices[i].ID
		}
		name, asked := deviceName(device), r.computerItself()
		r.Do(func(ctx context.Context) error {
			// The service marks the list out of date once the computer has answered, also where the device was gone already: what
			// the phone has is old then.
			_, err := r.service.RevokeDevice(ctx, device.ID, current)
			if err == nil {
				r.confirm(asked, once("phoneDeviceRevoked", "device", name))
			}
			return r.sayRefusal(err)
		}, "")
	}
	ui.DynamicOn(func() bool { st := list.Get().state; return st == devicesListed || st == devicesFailed }, func(show bool) {
		if !show {
			return
		}
		// The group is there once the computer has answered, which is after the page was shown: it grows in under the groups above
		// it, on a spring, and the groups below follow.
		ui.Column().Style(s.Gap(2), kit.CollapseRoom(k)).Children(func() {
			kit.GroupHeader(k, msg("webDevices"), nil)
			kit.ListGroup(k, func() []kit.ListItemSpec {
				now := list.Get()
				if now.state == devicesFailed {
					// The label says why in the words of the computer or of the kind of the failure, and never says nothing.
					return []kit.ListItemSpec{{
						ID: "devices-error", Name: sdkErrorText(now.err), Leading: settingsLeading(k, "error"),
						TitleWidget: func(func() kit.Color) {
							kit.Label(k, func() string { return sdkErrorText(list.Get().err) }, kit.Type(kit.BodyMedium), k.Colors().Error, kit.Breakable())
						},
						Trailing: func() {
							// Asking again while the computer is asked is no use: the button waits for the answer.
							kit.Button(k, func() kit.ButtonSpec {
								return kit.ButtonSpec{
									ID: "devices-retry", Kind: kit.TonalButton, Label: tr("actionRetry"),
									Disabled: res.Get().Loading(), OnClick: r.service.RefreshDevices,
								}
							})
						},
					}}
				}
				items := make([]kit.ListItemSpec, 0, len(now.devices))
				for _, device := range now.devices {
					items = append(items, r.deviceItem(k, device, now.devices, revoke))
				}
				return items
			}, kit.CollapseRows())
		})
	})
}

// deviceItem is the row of a paired device, with the button that revokes it, which asks first.
func (r *Root) deviceItem(k kit.Ctx, device remote.Device, devices []remote.Device, revoke func(remote.Device, []remote.Device)) kit.ListItemSpec {
	name := deviceName(device)
	own := endsThisConnection(device, devices)
	return kit.ListItemSpec{
		// The lines are what a person decides by, and the text of the system may be twice as large: none of them is cut.
		ID: "device/" + device.ID, Title: name, Subtitle: strings.Join(deviceLines(device, devices), "\n"), Wrap: true,
		Leading: func(func() kit.Color) { kit.Avatar(k, kit.AvatarSpec{Name: name, Size: 40}) },
		Trailing: func() {
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{
					ID: "device-revoke/" + device.ID, Kind: kit.TonalButton, Label: tr("webDeviceRevoke"),
					Name: tr("webDeviceRevoke") + ": " + name,
					OnClick: func() {
						// Revoking cannot be taken back but by pairing again, so it asks, and says where this phone's own
						// connection ends with it.
						body := msg("webDeviceRevokeBody", "device", name)
						if own {
							body = msg("phoneDeviceRevokeThisBody", "device", name)
						}
						r.confirmDialog(k.Env, "revoke/"+device.ID, "otherDevices", msg("webDeviceRevokeTitle"), body,
							msg("webDeviceRevoke"), true, func() { revoke(device, devices) })
					},
				}
			})
		},
	}
}
