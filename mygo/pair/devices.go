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

// The devices that are paired with the server (see docs/en/dev/remote-protocol.md#devices): the one-time links that
// pair them, their sessions, which they renew, what they are, which device invited each, and how they are revoked.

package pair

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/version-fox/vfox-plus/mygo/state"
)

// sessionCookie is the name of the cookie that carries the session of a paired device.
const sessionCookie = "vfox-plus-session"

// The kinds of a paired device, as the request that paired it tells.
const (
	DeviceBrowser = "browser"
	DeviceGateway = "gateway"
	DevicePhone   = "phone"
	DeviceOther   = "other"
)

// The products that the clients of the application name in their User-Agent, which say what they are.
const (
	GatewayAgent = "vfox-plus-gateway"
	PhoneAgent   = "vfox-plus-phone"
)

// Device describes a paired device.
type Device struct {
	// ID names the device among those of the server.
	ID string
	// Kind is DeviceBrowser, DeviceGateway, DevicePhone or DeviceOther.
	Kind string
	// Name says more of it, where the request that paired it did, such as "Firefox · Windows" for a browser. It is the
	// same in every language.
	Name string
	// Address is the address that it paired from.
	Address string
	// PairedAt is when it paired, and LastSeen when it asked for something last, or a stream of it was written to.
	PairedAt, LastSeen time.Time
	// Expires is when its session ends unless it is renewed, and zero while sessions last as long as the server.
	Expires time.Time
	// InvitedBy is the ID of the device that made the link that paired it, empty for a link made on this computer.
	// That device may be listed no longer.
	InvitedBy string
}

// Inviter is who asks for a pairing link: a device that is paired with a server, or this computer, which the zero
// value is.
type Inviter struct {
	server *Server
	device string
}

// invitation is a pairing link that was not used yet.
type invitation struct {
	expires time.Time
	// invitedBy is the ID of the device that asked for it, empty for this computer.
	invitedBy string
}

// pairedDevice is a device of the server, with the session that it holds. A device stays on record while its session
// lasts, and while devices that it invited, or links that it made, do, so that revoking it revokes them too.
type pairedDevice struct {
	Device
	// session is the value of the cookie of its session, which was made at issued.
	session string
	issued  time.Time
	// previous is the value of the session that the last renewal replaced, which is accepted until previousUntil, and
	// previousIssued is when it was made, which says when it would have expired anyway. They are empty and zero where
	// no renewal replaced one, or the time that it is accepted for is over.
	previous       string
	previousIssued time.Time
	previousUntil  time.Time
	// revoked is closed once the device is revoked.
	revoked chan struct{}
}

// session is what a request that carries a session that lasts knows of it.
type session struct {
	device string
	// expires is when the session of the request ends, zero for one that lasts as long as the server.
	expires time.Time
	// revoked is closed once its device is revoked.
	revoked <-chan struct{}
}

// over reports whether the session has ended: it expired, or its device was revoked.
func (s session) over() bool {
	select {
	case <-s.revoked:
		return true
	default:
		return !s.expires.IsZero() && !time.Now().Before(s.expires)
	}
}

// errInviterGone means that the device that asked for a link was revoked meanwhile.
var errInviterGone = errors.New("pair: the device that asked for a link is paired no longer")

// randomHex is a random value of n bytes, in hexadecimal.
func randomHex(n int) string {
	value := make([]byte, n)
	// Read never fails: it ends the program where the system has no randomness.
	_, _ = rand.Read(value)
	return hex.EncodeToString(value)
}

// AddDevicesListener calls listener after a device was paired or revoked.
func (s *Server) AddDevicesListener(listener state.Listener) state.Unsubscribe {
	return s.devicesChanged.AddListener(listener)
}

// invite makes a one-time token of a pairing link that by asked for. Expired unused tokens and devices are swept along
// the way, so that minting links cannot grow the maps without bound on a long-lived server.
func (s *Server) invite(by Inviter) (string, error) {
	token := randomHex(16)
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sweepLocked(now)
	// A device of another server, such as the loopback one of the end-to-end tests, is none of this one: its link is
	// one of this computer.
	invitedBy := ""
	if by.server == s && by.device != "" {
		if _, paired := s.devices[by.device]; !paired {
			return "", errInviterGone
		}
		invitedBy = by.device
	}
	s.tokens[token] = invitation{expires: now.Add(s.ttl), invitedBy: invitedBy}
	return token, nil
}

// linkWorks reports whether token is a pairing link that was not used and has not expired, and uses nothing up: it is
// what a HEAD to the link is told.
func (s *Server) linkWorks(token string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	link, ok := s.tokens[token]
	return ok && time.Now().Before(link.expires)
}

// redeem consumes token and pairs the device of request, and returns the value of its session. It reports whether the
// token was valid, unused and unexpired.
func (s *Server) redeem(token string, request *http.Request) (string, bool) {
	now := time.Now()
	kind, name := describeClient(request.UserAgent())
	address, _, err := net.SplitHostPort(request.RemoteAddr)
	if err != nil {
		address = ""
	}
	value := randomHex(16)
	s.mu.Lock()
	link, ok := s.tokens[token]
	delete(s.tokens, token)
	if !ok || !now.Before(link.expires) {
		s.mu.Unlock()
		return "", false
	}
	device := &pairedDevice{
		Device:  Device{ID: randomHex(8), Kind: kind, Name: name, Address: address, PairedAt: now, LastSeen: now, InvitedBy: link.invitedBy},
		session: value, issued: now, revoked: make(chan struct{}),
	}
	s.devices[device.ID] = device
	s.sessions[value] = device
	s.sweepLocked(now)
	s.mu.Unlock()
	s.devicesChanged.NotifyListeners()
	return value, true
}

// expiresAt is when the session that was made at issued ends, zero for one that lasts as long as the server.
func (s *Server) expiresAt(issued time.Time) time.Time {
	if s.sttl <= 0 {
		return time.Time{}
	}
	return issued.Add(s.sttl)
}

// expired reports whether the session that was made at issued has ended at now.
func (s *Server) expired(issued, now time.Time) bool {
	return s.sttl > 0 && !now.Before(issued.Add(s.sttl))
}

// keepsPreviousLocked reports whether the session that the last renewal of device replaced is still accepted at now: for
// the grace after the renewal, and not past the time that it would have lasted anyway. The caller holds s.mu.
func (s *Server) keepsPreviousLocked(device *pairedDevice, now time.Time) bool {
	return device.previous != "" && now.Before(device.previousUntil) && !s.expired(device.previousIssued, now)
}

// dropPreviousLocked forgets the session that the last renewal of device replaced. The caller holds s.mu.
func (s *Server) dropPreviousLocked(device *pairedDevice) {
	if device.previous != "" {
		delete(s.sessions, device.previous)
	}
	device.previous, device.previousIssued, device.previousUntil = "", time.Time{}, time.Time{}
}

// authenticate returns the session that the request carries, while it lasts, and notes that its device was seen.
// Expired sessions are dropped. The session that a renewal replaced is accepted for a while longer (see renew), and ends
// when it would have expired anyway.
func (s *Server) authenticate(request *http.Request) (session, bool) {
	cookie, err := request.Cookie(sessionCookie)
	if err != nil {
		return session{}, false
	}
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	device, ok := s.sessions[cookie.Value]
	if !ok {
		return session{}, false
	}
	issued := device.issued
	if cookie.Value == device.previous {
		if !s.keepsPreviousLocked(device, now) {
			s.dropPreviousLocked(device)
			return session{}, false
		}
		issued = device.previousIssued
	} else if s.expired(device.issued, now) {
		delete(s.sessions, cookie.Value)
		return session{}, false
	}
	device.LastSeen = now
	return session{device: device.ID, expires: s.expiresAt(issued), revoked: device.revoked}, true
}

// seen notes that the device with id was heard of, such as by a stream that it reads.
func (s *Server) seen(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if device, ok := s.devices[id]; ok {
		device.LastSeen = time.Now()
	}
}

// renew replaces the session of the request with a new one of the same device, which lasts as long as a new one does.
// The streams that the old one opened go on until it would have ended. It returns the value of the new session, and
// false for a request without a session that lasts.
//
// The old session is still accepted for the grace of the server, so that a device that did not get the answer, because
// the connection broke or the answer was late, goes on with the session that it has. Asking again with it is answered
// with the session that the first request made, and no other: sending the request again does what sending it once did. The
// session that a device has is the one that its last renewal made and the one before it, and no more.
func (s *Server) renew(request *http.Request) (string, bool) {
	cookie, err := request.Cookie(sessionCookie)
	if err != nil {
		return "", false
	}
	now := time.Now()
	value := randomHex(16)
	s.mu.Lock()
	defer s.mu.Unlock()
	device, ok := s.sessions[cookie.Value]
	if !ok {
		return "", false
	}
	if cookie.Value == device.previous {
		if !s.keepsPreviousLocked(device, now) || s.expired(device.issued, now) {
			s.dropPreviousLocked(device)
			return "", false
		}
		device.LastSeen = now
		return device.session, true
	}
	if s.expired(device.issued, now) {
		return "", false
	}
	s.dropPreviousLocked(device)
	device.previous, device.previousIssued, device.previousUntil = device.session, device.issued, now.Add(s.grace)
	device.session, device.issued, device.LastSeen = value, now, now
	s.sessions[value] = device
	return value, true
}

// Devices lists the devices whose sessions last, the one that paired first first.
func (s *Server) Devices() []Device {
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sweepLocked(now)
	var devices []Device
	for _, device := range s.devices {
		if !s.expired(device.issued, now) {
			one := device.Device
			one.Expires = s.expiresAt(device.issued)
			devices = append(devices, one)
		}
	}
	slices.SortFunc(devices, func(a, b Device) int {
		return cmp.Or(a.PairedAt.Compare(b.PairedAt), strings.Compare(a.ID, b.ID))
	})
	return devices
}

// Revoke ends the session of the device with id, and of every device that it invited, directly or through others, with
// the links that they made and the streams that they read. It returns the IDs of the devices that it revoked, none for
// an ID that no device has.
func (s *Server) Revoke(id string) []string {
	s.mu.Lock()
	s.sweepLocked(time.Now())
	if _, ok := s.devices[id]; !ok {
		s.mu.Unlock()
		return nil
	}
	revoked := map[string]bool{id: true}
	for more := true; more; {
		more = false
		for _, device := range s.devices {
			if !revoked[device.ID] && revoked[device.InvitedBy] {
				revoked[device.ID], more = true, true
			}
		}
	}
	ids := make([]string, 0, len(revoked))
	for one := range revoked {
		device := s.devices[one]
		delete(s.devices, one)
		delete(s.sessions, device.session)
		s.dropPreviousLocked(device)
		close(device.revoked)
		ids = append(ids, one)
	}
	for token, link := range s.tokens {
		if revoked[link.invitedBy] {
			delete(s.tokens, token)
		}
	}
	s.mu.Unlock()
	slices.Sort(ids)
	s.devicesChanged.NotifyListeners()
	return ids
}

// sweepLocked forgets the links that expired, and the devices whose sessions ended that no device or link that lasts
// descends from.
func (s *Server) sweepLocked(now time.Time) {
	keep := map[string]bool{}
	mark := func(id string) {
		for id != "" && !keep[id] {
			device, ok := s.devices[id]
			if !ok {
				return
			}
			keep[id] = true
			id = device.InvitedBy
		}
	}
	for token, link := range s.tokens {
		if !now.Before(link.expires) {
			delete(s.tokens, token)
			continue
		}
		mark(link.invitedBy)
	}
	for _, device := range s.devices {
		if !s.expired(device.issued, now) {
			mark(device.ID)
		}
	}
	for id, device := range s.devices {
		if s.expired(device.issued, now) {
			delete(s.sessions, device.session)
		}
		if device.previous != "" && !s.keepsPreviousLocked(device, now) {
			s.dropPreviousLocked(device)
		}
		if !keep[id] {
			delete(s.devices, id)
		}
	}
}

// maxName is the most characters of a name that a client says of itself that is kept.
const maxName = 64

// describeClient is what the User-Agent of the request that pairs a device says it is: the kind, and what else it says
// that a person may know it by.
func describeClient(userAgent string) (kind, name string) {
	product, rest, _ := strings.Cut(userAgent, " ")
	product, _, _ = strings.Cut(product, "/")
	switch product {
	case GatewayAgent:
		return DeviceGateway, ""
	case PhoneAgent:
		// The comment that follows the product, such as "(Pixel 9)", names the phone.
		comment, found := strings.CutPrefix(strings.TrimSpace(rest), "(")
		if comment, _, closed := strings.Cut(comment, ")"); found && closed {
			return DevicePhone, printable(comment)
		}
		return DevicePhone, ""
	case "Mozilla":
		return DeviceBrowser, browserName(userAgent)
	}
	return DeviceOther, printable(product)
}

// The words of the User-Agent of a browser that name it and its system, the first that is there: a browser of another
// engine names the ones that it is built on too.
var (
	browsers = [][2]string{
		{"Edg/", "Edge"}, {"EdgA/", "Edge"}, {"EdgiOS/", "Edge"}, {"OPR/", "Opera"}, {"SamsungBrowser/", "Samsung Internet"},
		{"Firefox/", "Firefox"}, {"FxiOS/", "Firefox"}, {"Chrome/", "Chrome"}, {"CriOS/", "Chrome"}, {"Safari/", "Safari"},
	}
	systems = [][2]string{
		{"iPhone", "iPhone"}, {"iPad", "iPad"}, {"Android", "Android"}, {"Windows", "Windows"}, {"CrOS", "ChromeOS"},
		{"Macintosh", "macOS"}, {"Linux", "Linux"},
	}
)

// browserName names the browser and the system of a User-Agent, such as "Firefox · Windows", as far as it says.
func browserName(userAgent string) string {
	var parts []string
	for _, known := range [][][2]string{browsers, systems} {
		for _, one := range known {
			if strings.Contains(userAgent, one[0]) {
				parts = append(parts, one[1])
				break
			}
		}
	}
	return strings.Join(parts, " · ")
}

// printable is text without what cannot be shown, cut to maxName characters.
func printable(text string) string {
	text = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r == unicode.ReplacementChar || !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, text))
	if runes := []rune(text); len(runes) > maxName {
		return string(runes[:maxName])
	}
	return text
}

// DeviceDTO is a paired device for the clients of the API.
type DeviceDTO struct {
	ID string `json:"id"`
	// Kind is browser, gateway, phone or other.
	Kind string `json:"kind"`
	// Name says more of it, where the request that paired it did, in every language the same.
	Name string `json:"name,omitempty"`
	// Address is the address that it paired from.
	Address    string `json:"address,omitempty"`
	PairedAt   string `json:"pairedAt"`
	LastSeenAt string `json:"lastSeenAt"`
	// ExpiresAt is when its session ends unless it is renewed, left out where it lasts as long as the server.
	ExpiresAt string `json:"expiresAt,omitempty"`
	// InvitedBy is the ID of the device that made the link that paired it, left out for a link of the computer. That
	// device may be listed no longer.
	InvitedBy string `json:"invitedBy,omitempty"`
	// Current marks the device that asks.
	Current bool `json:"current"`
}

// DevicesDTO are the paired devices.
type DevicesDTO struct {
	Devices []DeviceDTO `json:"devices"`
}

// devicesDTO lists the paired devices, marking current.
func (s *Server) devicesDTO(current string) DevicesDTO {
	dto := DevicesDTO{Devices: []DeviceDTO{}}
	for _, device := range s.Devices() {
		one := DeviceDTO{
			ID: device.ID, Kind: device.Kind, Name: device.Name, Address: device.Address,
			PairedAt: device.PairedAt.UTC().Format(time.RFC3339), LastSeenAt: device.LastSeen.UTC().Format(time.RFC3339),
			InvitedBy: device.InvitedBy, Current: device.ID == current,
		}
		if !device.Expires.IsZero() {
			one.ExpiresAt = device.Expires.UTC().Format(time.RFC3339)
		}
		dto.Devices = append(dto.Devices, one)
	}
	return dto
}

// serveDevices lists the paired devices (GET /api/devices).
func (s *Server) serveDevices(writer http.ResponseWriter, request *http.Request) {
	paired, ok := s.pairedSession(writer, request)
	if !ok {
		return
	}
	if request.Method != http.MethodGet {
		refuseMethod(writer)
		return
	}
	writeJSON(writer, s.devicesDTO(paired.device))
}

// serveDevice revokes a device and those that it invited (DELETE /api/devices/{id}).
func (s *Server) serveDevice(writer http.ResponseWriter, request *http.Request) {
	if !s.requireSession(writer, request) {
		return
	}
	if request.Method != http.MethodDelete {
		refuseMethod(writer)
		return
	}
	if !s.requireSameOrigin(writer, request) {
		return
	}
	revoked := s.Revoke(request.PathValue("id"))
	if revoked == nil {
		refuse(writer, http.StatusNotFound, CodeNoSuchDevice, "No such device.")
		return
	}
	writeJSON(writer, map[string][]string{"revoked": revoked})
}

// serveRenew replaces the session of the request with a new one of the same device (POST /api/session/renew), and
// answers 204 with its cookie, as pairing does.
func (s *Server) serveRenew(writer http.ResponseWriter, request *http.Request) {
	if !s.requireSession(writer, request) {
		return
	}
	if request.Method != http.MethodPost {
		refuseMethod(writer)
		return
	}
	if !s.requireSameOrigin(writer, request) {
		return
	}
	value, ok := s.renew(request)
	if !ok {
		refuse(writer, http.StatusUnauthorized, CodeNotPaired, notPaired)
		return
	}
	setSession(writer, value)
	writer.WriteHeader(http.StatusNoContent)
}

// setSession gives the device the cookie of the session value.
func setSession(writer http.ResponseWriter, value string) {
	// Secure unconditionally: loopback origins (localhost, 127.0.0.1) are
	// trustworthy, so browsers send Secure cookies back over plain HTTP
	// there; every non-loopback bind serves HTTPS, where Secure is required.
	// Static analysis (CodeQL, gosec) only accepts the literal.
	http.SetCookie(writer, &http.Cookie{
		Name:     sessionCookie,
		Value:    value,
		Path:     "/",
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}
