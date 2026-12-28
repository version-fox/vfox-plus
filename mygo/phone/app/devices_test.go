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

package app

import (
	"errors"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/phone/remote"
)

// listDevices answers GET /api/devices: the paired devices, or 404 where the computer has no list.
func (d *desktop) listDevices(w http.ResponseWriter) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.devices == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such route /api/devices"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": d.devices})
}

// revokeDevice answers DELETE /api/devices/<id>: it revokes the device and those that it invited, and says which ended.
func (d *desktop) revokeDevice(w http.ResponseWriter, id string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	revoked := []string{}
	var kept []remote.Device
	for _, device := range d.devices {
		if device.ID == id || slices.Contains(revoked, device.InvitedBy) {
			revoked = append(revoked, device.ID)
		} else {
			kept = append(kept, device)
		}
	}
	if len(revoked) == 0 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such device", "code": "noSuchDevice"})
		return
	}
	d.devices = kept
	writeJSON(w, http.StatusOK, map[string]any{"revoked": revoked})
}

// pairedDevices are the devices of a computer that the phone is paired with: a browser and the phone itself.
func pairedDevices() []remote.Device {
	return []remote.Device{
		{ID: "aaaa", Kind: "browser", Name: "Firefox"},
		{ID: "bbbb", Kind: "phone", Name: "Pixel 9", Current: true},
	}
}

// The list of the paired devices is a resource of the service, as the others are: it is read once, and again where something marks
// it out of date, which is what the refresh of the phone does with every resource.
func TestTheDevicesAreReadOnceAndAgainWhereTheyAreMarkedOutOfDate(t *testing.T) {
	d := newDesktop(t)
	d.devices = pairedDevices()
	svc := paired(t, d)
	if got := loaded(t, svc.Devices); len(got) != 2 {
		t.Fatalf("the devices are %+v, want the two of the computer", got)
	}
	// Reading it again, as each frame does, asks the computer nothing.
	_ = svc.Devices()
	time.Sleep(20 * time.Millisecond)
	if n := d.count("/api/devices"); n != 1 {
		t.Errorf("%d reads of the list for one load, want 1", n)
	}
	svc.RefreshDevices()
	loaded(t, svc.Devices)
	if n := d.count("/api/devices"); n != 2 {
		t.Errorf("%d reads of the list after it was marked out of date, want 2", n)
	}
	svc.Refresh()
	loaded(t, svc.Devices)
	if n := d.count("/api/devices"); n != 3 {
		t.Errorf("%d reads of the list after the refresh of every resource, want 3", n)
	}
}

// The computer says web as a device pairs or is revoked, on it or on another device, and the list that the phone has is old then: it
// is read again, and the device that was revoked elsewhere is gone.
func TestAnEventOfTheWebMarksTheDevicesOutOfDate(t *testing.T) {
	d := newDesktop(t)
	d.devices = pairedDevices()
	svc := paired(t, d)
	startRun(t, svc)
	waitFor(t, "the event stream", func() bool { return d.openStreams() == 1 })
	time.Sleep(50 * time.Millisecond) // the hello of the stream has come before the load below
	loaded(t, svc.Devices)
	reads := d.count("/api/devices")
	d.mu.Lock()
	d.devices = d.devices[1:] // the browser was revoked on the computer
	d.mu.Unlock()
	d.emit(remote.EventWeb)
	waitFor(t, "the list to be read again", func() bool { return len(loaded(t, svc.Devices)) == 1 })
	if n := d.count("/api/devices"); n != reads+1 {
		t.Errorf("%d reads of the list after the event, want %d", n, reads+1)
	}
}

// A computer with an older vfox+ has no list: its resource says so, as the screens read it.
func TestAComputerWithAnOlderVfoxHasNoListOfDevices(t *testing.T) {
	d := newDesktop(t)
	svc := paired(t, d)
	if r := settle(t, svc.Devices); !errors.Is(r.Err(), remote.ErrNotFound) {
		t.Errorf("the list of an older computer is %v, want not found", r.Err())
	}
}

// Revoking a device marks the list out of date whether the computer revoked it or not: a device that is gone already is a list that the
// phone has old.
func TestRevokingADeviceMarksTheListOutOfDateWhetherOrNotTheComputerRevokedIt(t *testing.T) {
	d := newDesktop(t)
	d.devices = pairedDevices()
	svc := paired(t, d)
	loaded(t, svc.Devices)
	revoked, err := svc.RevokeDevice(t.Context(), "aaaa", "bbbb")
	if err != nil || !slices.Equal(revoked, []string{"aaaa"}) {
		t.Fatalf("revoking the browser gave %v and %v, want it revoked", revoked, err)
	}
	if got := loaded(t, svc.Devices); len(got) != 1 || got[0].ID != "bbbb" {
		t.Errorf("the devices after the revoke are %+v, want the phone alone", got)
	}
	reads := d.count("/api/devices")
	if _, err := svc.RevokeDevice(t.Context(), "zzzz", "bbbb"); !errors.Is(err, remote.ErrNotFound) {
		t.Fatalf("revoking a device that is gone gave %v, want not found", err)
	}
	loaded(t, svc.Devices)
	if n := d.count("/api/devices"); n != reads+1 {
		t.Errorf("%d reads of the list after a revoke that the computer refused, want %d: what the phone has is old", n, reads+1)
	}
}

// A read of the list that the app's going to the background cancelled is no failure of it: the resource is as it was, with no error,
// and is read again after Resume.
func TestAReadOfTheDevicesThatTheAppLeftIsNoFailureAndIsReadAgainAfterResume(t *testing.T) {
	d := newDesktop(t)
	d.devices = pairedDevices()
	svc := paired(t, d)
	startRun(t, svc)
	release := d.hold("GET", "/api/devices")
	_ = svc.Devices()
	waitFor(t, "the request to arrive", func() bool { return d.count("/api/devices") == 1 })

	svc.Suspend()
	waitFor(t, "the call to end", func() bool { return !svc.Devices().Loading() })
	if r := svc.Devices(); r.Err() != nil || r.Phase() != Empty {
		t.Errorf("the cancelled read is %v with %v; want empty, without an error", r.Phase(), r.Err())
	}
	time.Sleep(20 * time.Millisecond)
	if n := d.count("/api/devices"); n != 1 {
		t.Errorf("%d reads of the list while in the background, want none new", n)
	}

	release()
	svc.Resume()
	if got := loaded(t, svc.Devices); len(got) != 2 {
		t.Errorf("the devices after Resume are %+v, want the two of the computer", got)
	}
}

// Resumes counts the times that the app came back from the background, which is what a screen that asked for something in a call of
// its own asks again by.
func TestTheResumesAreCountedOnlyWhereTheAppCameBackFromTheBackground(t *testing.T) {
	d := newDesktop(t)
	svc := paired(t, d)
	if got := svc.Resumes(); got != 0 {
		t.Errorf("%d resumes of an app that did not go away, want none", got)
	}
	svc.Resume()
	if got := svc.Resumes(); got != 0 {
		t.Errorf("%d resumes of an app that was in the foreground already, want none", got)
	}
	svc.Suspend()
	if got := svc.Resumes(); got != 0 {
		t.Errorf("%d resumes while the app is in the background, want none", got)
	}
	svc.Resume()
	svc.Resume()
	if got := svc.Resumes(); got != 1 {
		t.Errorf("%d resumes of an app that came back once, want 1", got)
	}
}
