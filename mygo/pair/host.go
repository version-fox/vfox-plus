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

package pair

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/update"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// The reasons that a link cannot be made.
var (
	// ErrNoRemote means that no server listens for other devices.
	ErrNoRemote = errors.New("other devices cannot connect")
	// ErrNoAddress means that this computer has no address on a network, or not
	// the one that was asked for.
	ErrNoAddress = errors.New("this computer has no such address on a network")
)

// PortError is a port that the server for other devices cannot listen on, such
// as one that another program uses.
type PortError struct {
	Port int
	Err  error
}

func (e *PortError) Error() string { return fmt.Sprintf("cannot listen on port %d: %v", e.Port, e.Err) }

// Unwrap is why the port cannot be listened on.
func (e *PortError) Unwrap() error { return e.Err }

// CertificateError is a certificate and key that the server for other devices cannot serve with, such as files that are
// not there, a file that is no certificate, or a key that is not the one of the certificate.
type CertificateError struct {
	Err error
}

func (e *CertificateError) Error() string { return "cannot use the certificate: " + e.Err.Error() }

// Unwrap is why the certificate cannot be used.
func (e *CertificateError) Unwrap() error { return e.Err }

// Status describes the server for other devices, as the settings made it.
type Status struct {
	// Remote reports whether other devices can connect now.
	Remote bool
	// Port is the port that other devices connect to, whether they can now or not.
	Port int
	// Addresses are the addresses of this computer on the networks it is on, the
	// likeliest first: what other devices may connect to. They are listed while
	// Remote is true.
	Addresses []string
	// Fingerprint is the SHA-256 fingerprint of the certificate that other
	// devices get, in the form that browsers show it. It is set while Remote is true.
	Fingerprint string
	// SelfSigned reports whether the application made that certificate itself.
	SelfSigned bool
	// RemoteError says why other devices cannot connect, when they are allowed to
	// and cannot: the port is in use, the certificate does not load.
	RemoteError string
	// TunnelURL is the public address of the tunnel while it runs, and empty
	// otherwise: pairing links then name it instead of this computer.
	TunnelURL string
	// TunnelError says why the tunnel ended on its own, until it is published or
	// turned off again.
	TunnelError string
}

// HostOptions are what a Host needs besides the application state.
type HostOptions struct {
	// SettingsDir is the directory of the settings, where the certificate that
	// the application makes for itself is kept.
	SettingsDir string
	// Quit ends the application, when a paired device asks for it.
	Quit func()
	// Addresses lists the addresses of this computer on the networks it is on, as its interfaces have them when it is nil.
	// A test, or a build whose screens are shown, names them, so that what says them does not depend on the machine that
	// runs it: a computer with no network has none to pair a phone with, and one with several has a long list of them.
	Addresses func() []string
	// Version is the version of the application, which the servers say is the current one to a device that asks for the
	// updates.
	Version string
	// CheckRelease asks for the newest release, update.Check when it is nil.
	CheckRelease func(ctx context.Context) (update.Release, error)
	// CheckReleaseEveryTime has the servers ask CheckRelease for every request for the newest release, and keep nothing of what it
	// answered (see Options.CheckReleaseEveryTime): only a build whose scenarios change what they serve between two questions sets it.
	CheckReleaseEveryTime bool
}

// webConfig is what the server for other devices is started for: the part of the
// settings that it depends on.
type webConfig struct {
	remote           bool
	port             int
	certificate, key string
}

func webConfigOf(current settings.AppSettings) webConfig {
	return webConfig{
		remote:      current.WebRemote,
		port:        current.EffectiveWebPort(),
		certificate: current.WebCertificate,
		key:         current.WebKey,
	}
}

// Host runs the server for other devices as its settings say, and follows them:
// with other devices allowed, a server on the network serves them over HTTPS, and
// turning that off stops it at once, together with the connections it holds. The
// application shows no web interface on this computer: the Docker gateway, and a
// phone that pairs with the application, are the clients of that server.
//
// A Host is also a Listenable: it notifies its listeners when its status may have
// changed.
type Host struct {
	state.Notifier
	workspace *state.Workspace
	options   HostOptions
	// loopback is the server of this computer that only the end-to-end tests have,
	// see loopback_e2e.go: the application has none in the builds that are released.
	loopback loopbackState

	// applyMu serializes Apply and Change, until the change is applied.
	applyMu sync.Mutex
	// publishMu serializes Publish.
	publishMu sync.Mutex
	// mu guards the fields below.
	mu     sync.Mutex
	remote *Server
	// pending is the server on the new port of a change that waits to be applied.
	pending *Server
	applied webConfig
	status  Status
	stop    state.Unsubscribe
	closed  bool
	// tunnel publishes the server for other devices through Cloudflare, while
	// the user keeps the switch on.
	tunnel *Tunnel
	// accent is the accent colour of the desktop (0xAARRGGBB) that the interface
	// said last, 0 where the desktop has none or the interface said none yet, and
	// seed the colour of the scheme that the listeners were told of last.
	accent, seed uint32
}

// The host is the control of the servers that it runs, and knows who asks for a link and how the connections change.
var (
	_ Control  = (*Host)(nil)
	_ Inviting = (*Host)(nil)
	_ Changing = (*Host)(nil)
)

// NewHost creates the host of the server for other devices. Nothing is served
// until Start.
func NewHost(workspace *state.Workspace, options HostOptions) *Host {
	return &Host{workspace: workspace, options: options}
}

// Start serves other devices as the settings say, and follows the settings from
// now on. The settings must be loaded.
func (h *Host) Start() {
	h.Apply()
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || h.stop != nil {
		return
	}
	h.seed = h.seedLocked()
	h.stop = h.workspace.Settings.AddListener(func() {
		h.announceSeed()
		go h.Apply()
	})
}

// Seed implements Control: it is the colour (0xAARRGGBB) that the colour scheme
// of the application is generated from: the accent of the desktop while the
// settings follow it and the interface said that there is one, and else the
// colour that the settings choose, as without a window.
func (h *Host) Seed() uint32 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.seedLocked()
}

func (h *Host) seedLocked() uint32 {
	return h.workspace.Settings.Settings().ColorSeed(h.accent)
}

// SetAccent tells the host the accent colour of the desktop (0xAARRGGBB), as the
// interface learns it, or 0 where the desktop has none. The host keeps it while
// the application runs without its window, and tells its listeners when the
// colour of the scheme changes with it.
func (h *Host) SetAccent(argb uint32) {
	h.mu.Lock()
	h.accent = argb
	h.mu.Unlock()
	h.announceSeed()
}

// announceSeed tells the listeners that the colour of the scheme is another than
// the one that they were told of last, when it is.
func (h *Host) announceSeed() {
	h.mu.Lock()
	seed := h.seedLocked()
	changed := seed != h.seed && !h.closed
	h.seed = seed
	h.mu.Unlock()
	if changed {
		h.NotifyListeners()
	}
}

// Apply makes the server match the settings now: it starts it when other devices
// may connect and stops it when they may not. It does nothing when they already
// match.
func (h *Host) Apply() {
	h.applyMu.Lock()
	defer h.applyMu.Unlock()
	h.applyLocked(nil)
}

// serving is what is made for config before the settings are saved: the server
// on the port that it moves to, and the certificate that the server serves with.
type serving struct {
	config webConfig
	// server listens on the new port already, and is nil where the port stays.
	server      *Server
	fingerprint string
	selfSigned  bool
}

// take is the server that was made for config, which the caller then owns, or nil.
func (p *serving) take(config webConfig) *Server {
	if p == nil || p.config != config {
		return nil
	}
	server := p.server
	p.server = nil
	return server
}

// discard closes the server unless it was taken.
func (p *serving) discard() {
	if p != nil {
		closeServer(p.server)
		p.server = nil
	}
}

// Change implements Changing: it saves change in the settings and makes the
// server for other devices match them. A server that moves to another port is
// made there first, and a certificate is loaded first: a port that cannot be
// listened on, and a certificate that cannot be served with, fail with a
// *PortError and a *CertificateError, with nothing saved, and the server that
// runs goes on. A change that ends the connections of the devices is applied by
// apply, once the caller has answered; the caller must call it, since the host
// applies nothing else until it does.
func (h *Host) Change(change func(*settings.AppSettings)) (status Status, apply func(), err error) {
	h.applyMu.Lock()
	prepared, err := h.prepare(change)
	if err != nil {
		h.applyMu.Unlock()
		return Status{}, nil, err
	}
	h.workspace.Settings.Update(func(current settings.AppSettings) settings.AppSettings {
		change(&current)
		return current
	})
	config := webConfigOf(h.workspace.Settings.Settings())
	h.mu.Lock()
	ends := !h.closed && h.remote != nil && config != h.applied
	h.mu.Unlock()
	finish := func() {
		defer h.applyMu.Unlock()
		h.applyLocked(prepared)
	}
	if !ends {
		finish()
		return h.Status(), nil, nil
	}
	return h.statusAfter(config, prepared), sync.OnceFunc(finish), nil
}

// prepare makes, before change is saved, what the server for other devices needs
// to follow it, so that what cannot be done changes nothing: the server on the
// port that it moves to, since the old server ends only once the new one listens,
// and the certificate that the change chooses, which is loaded once to see that
// the server can serve with it. It returns nil where change moves no server and
// chooses no other certificate. A certificate that was saved before and does not
// load is no concern of a change that does not choose another: applying the
// settings says why nothing serves. applyMu is held.
func (h *Host) prepare(change func(*settings.AppSettings)) (*serving, error) {
	current := h.workspace.Settings.Settings()
	next := current.Clone()
	change(&next)
	config, was := webConfigOf(next), webConfigOf(current)
	h.mu.Lock()
	closed, applied, running := h.closed, h.applied, h.remote != nil
	h.mu.Unlock()
	if closed || !config.remote {
		return nil, nil
	}
	var prepared *serving
	if config.certificate != was.certificate || config.key != was.key {
		fingerprint, selfSigned, err := h.checkCertificate(config)
		if err != nil {
			return nil, &CertificateError{Err: err}
		}
		prepared = &serving{config: config, fingerprint: fingerprint, selfSigned: selfSigned}
	}
	if config.port == was.port || running && config.port == applied.port {
		return prepared, nil
	}
	listener, err := net.Listen("tcp", net.JoinHostPort("0.0.0.0", strconv.Itoa(config.port))) //nolint:gosec // The server for other devices listens on every interface.
	if err != nil {
		var failed *net.OpError
		if errors.As(err, &failed) {
			err = failed.Err
		}
		return nil, &PortError{Port: config.port, Err: err}
	}
	server, fingerprint, selfSigned, err := h.startRemote(config, listener)
	if err != nil {
		// A certificate that was saved before, and does not load: no server can be
		// made, whatever the port, which applying the settings says.
		_ = listener.Close()
		return prepared, nil
	}
	h.mu.Lock()
	if h.closed {
		// The host was closed while the server was made: nothing keeps it, so it goes at once.
		h.mu.Unlock()
		closeServer(server)
		return nil, nil
	}
	h.pending = server
	h.mu.Unlock()
	return &serving{config: config, server: server, fingerprint: fingerprint, selfSigned: selfSigned}, nil
}

// statusAfter is what the connections of other devices are once a change that was
// not applied yet is.
func (h *Host) statusAfter(config webConfig, prepared *serving) Status {
	switch {
	case !config.remote:
		return Status{Port: config.port}
	case prepared != nil:
		return Status{
			Remote: true, Port: config.port, Addresses: h.networkAddresses(),
			Fingerprint: prepared.fingerprint, SelfSigned: prepared.selfSigned,
		}
	}
	status := h.Status()
	status.Port, status.TunnelURL = config.port, ""
	return status
}

// applyLocked makes the server match the settings now, with applyMu held.
// prepared is a server that was made for them already, which is closed unless it
// is taken.
func (h *Host) applyLocked(prepared *serving) {
	config := webConfigOf(h.workspace.Settings.Settings())
	if prepared != nil && prepared.config != config {
		prepared.discard()
	}
	defer prepared.discard()
	h.mu.Lock()
	h.pending = nil
	if h.closed || config == h.applied {
		h.mu.Unlock()
		return
	}
	previous, remote := h.applied, h.remote
	h.mu.Unlock()

	status := Status{Port: config.port}
	// Other devices connect again when anything about the connection changed, and
	// the tunnel publishes that server: it ends with the server, since a tunnel
	// reaches one port.
	changed := previous.remote != config.remote || previous.port != config.port ||
		previous.certificate != config.certificate || previous.key != config.key
	endTunnel := !config.remote || changed
	if remote != nil && (changed || !config.remote) {
		closeServer(remote)
		remote = nil
	}
	if config.remote && remote == nil {
		if made := prepared.take(config); made != nil {
			remote, status.Fingerprint, status.SelfSigned = made, prepared.fingerprint, prepared.selfSigned
		} else {
			var err error
			if remote, status.Fingerprint, status.SelfSigned, err = h.startRemote(config, nil); err != nil {
				status.RemoteError = err.Error()
			}
		}
	}
	if endTunnel {
		h.mu.Lock()
		tunnel := h.tunnel
		h.tunnel = nil
		h.mu.Unlock()
		tunnel.Stop()
	}

	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		closeServer(remote)
		return
	}
	h.remote, h.applied = remote, config
	if remote != nil {
		status.Remote = true
	} else {
		status.Fingerprint, status.SelfSigned = "", false
		if config.remote {
			// The server could not start, so these settings are not applied: the
			// next Apply, or the same change made again, tries to start it once more,
			// such as when the program that held the port has let it go.
			h.applied = webConfig{}
		}
	}
	if h.tunnel != nil {
		status.TunnelURL = h.tunnel.URL()
	}
	h.status = status
	h.mu.Unlock()
	h.NotifyListeners()
}

// startRemote starts the server for other devices, with the certificate of the
// user or one that the application makes for itself, on listener where the
// caller made one.
func (h *Host) startRemote(config webConfig, listener net.Listener) (server *Server, fingerprint string, selfSigned bool, err error) {
	certFile, keyFile, fingerprint, selfSigned, err := h.serverCertificate(config)
	if err != nil {
		return nil, "", false, err
	}
	server, err = NewServer(Options{
		Bind:             "0.0.0.0",
		AllowNonLoopback: true,
		Port:             config.port,
		SessionTTL:       DefaultSessionTTL,
		Workspace:        h.workspace,
		TLSCertFile:      certFile,
		TLSKeyFile:       keyFile,
		Control:          h,
		Version:          h.options.Version,
		CheckRelease:     h.options.CheckRelease,
		// A gateway shows the pages of this server, so the build that changes what it serves between two questions has it keep nothing.
		CheckReleaseEveryTime: h.options.CheckReleaseEveryTime,
		listener:              listener,
	})
	if err != nil {
		return nil, "", false, err
	}
	server.AddDevicesListener(h.NotifyListeners)
	return server, fingerprint, selfSigned, nil
}

// serverCertificate is the certificate that other devices get and its key: the
// files of the user, or the ones that the application makes for itself, with the
// fingerprint of the certificate and whether the application made it.
func (h *Host) serverCertificate(config webConfig) (certFile, keyFile, fingerprint string, selfSigned bool, err error) {
	switch {
	case config.certificate != "" && config.key != "":
		if fingerprint, err = CertFingerprint(config.certificate); err != nil {
			return "", "", "", false, err
		}
		return config.certificate, config.key, fingerprint, false, nil
	case config.certificate != "" || config.key != "":
		return "", "", "", false, errors.New("a certificate and its key go together")
	}
	if certFile, keyFile, fingerprint, err = EnsureServerCert(h.options.SettingsDir, h.localAddresses()); err != nil {
		return "", "", "", false, err
	}
	return certFile, keyFile, fingerprint, true, nil
}

// checkCertificate loads the certificate of config as the server will, and returns
// its fingerprint and whether the application made it, or why it cannot be used.
func (h *Host) checkCertificate(config webConfig) (fingerprint string, selfSigned bool, err error) {
	certFile, keyFile, fingerprint, selfSigned, err := h.serverCertificate(config)
	if err == nil {
		_, err = tls.LoadX509KeyPair(certFile, keyFile)
	}
	if err != nil {
		return "", false, err
	}
	return fingerprint, selfSigned, nil
}

func closeServer(server *Server) {
	if server != nil {
		_ = server.Close()
	}
}

// Close stops the server, together with the connections it holds, and stops
// following the settings.
func (h *Host) Close() {
	h.mu.Lock()
	h.closed = true
	remote, pending, stop, tunnel := h.remote, h.pending, h.stop, h.tunnel
	h.remote, h.pending, h.stop, h.tunnel = nil, nil, nil, nil
	h.status = Status{}
	h.mu.Unlock()
	if stop != nil {
		stop()
	}
	tunnel.Stop()
	closeServer(remote)
	closeServer(pending)
	h.loopback.close()
}

// Publish starts the public tunnel of the server for other devices, and returns
// the address where it serves it. A tunnel that already runs is kept.
func (h *Host) Publish() (string, error) {
	h.publishMu.Lock()
	defer h.publishMu.Unlock()
	h.mu.Lock()
	if address := h.tunnelAddressLocked(); address != "" {
		h.mu.Unlock()
		return address, nil
	}
	remote, port := h.remote, h.status.Port
	h.status.TunnelError = ""
	h.mu.Unlock()
	if remote == nil {
		return "", ErrNoRemote
	}
	tunnel, err := PublishTunnel(context.Background(), port)
	if err != nil {
		return "", err
	}
	h.mu.Lock()
	// The server may have been replaced while the tunnel started.
	if h.closed || h.remote != remote {
		h.mu.Unlock()
		tunnel.Stop()
		return "", ErrNoRemote
	}
	h.tunnel = tunnel
	h.status.TunnelURL, h.status.TunnelError = tunnel.URL(), ""
	h.mu.Unlock()
	h.NotifyListeners()
	go h.watch(tunnel)
	return tunnel.URL(), nil
}

// watch takes the tunnel down once cloudflared ends on its own, and says why: its
// address is gone with it.
func (h *Host) watch(tunnel *Tunnel) {
	<-tunnel.Done()
	h.mu.Lock()
	if h.tunnel != tunnel {
		// It was stopped, with the server or by the switch.
		h.mu.Unlock()
		return
	}
	h.tunnel = nil
	h.status.TunnelURL, h.status.TunnelError = "", tunnel.Err().Error()
	h.mu.Unlock()
	h.NotifyListeners()
}

// tunnelAddressLocked is the address of the tunnel while it runs, with mu held.
func (h *Host) tunnelAddressLocked() string {
	if h.tunnel == nil || !h.tunnel.running() {
		return ""
	}
	return h.tunnel.URL()
}

// Unpublish ends the public tunnel, and its address with it.
func (h *Host) Unpublish() {
	// A publish that runs ends first: otherwise its tunnel would start after this call and keep running.
	h.publishMu.Lock()
	defer h.publishMu.Unlock()
	h.mu.Lock()
	tunnel := h.tunnel
	h.tunnel = nil
	h.status.TunnelURL, h.status.TunnelError = "", ""
	h.mu.Unlock()
	tunnel.Stop()
	h.NotifyListeners()
}

// Status implements Control: it describes the server now.
func (h *Host) Status() Status {
	h.mu.Lock()
	status := h.status
	h.mu.Unlock()
	if status.Remote {
		status.Addresses = h.networkAddresses()
	}
	return status
}

// RemoteLink makes a pairing link of this computer for a device on the network,
// with host as the address of this computer in it, or the likeliest one when host
// is empty.
func (h *Host) RemoteLink(host string) (string, error) { return h.InviteLink(host, Inviter{}) }

// InviteLink implements Inviting: RemoteLink for a link that by asks for.
func (h *Host) InviteLink(host string, by Inviter) (string, error) {
	h.mu.Lock()
	remote, tunnelURL := h.remote, h.tunnelAddressLocked()
	h.mu.Unlock()
	if remote == nil {
		return "", ErrNoRemote
	}
	addresses := h.networkAddresses()
	host = strings.TrimSpace(host)
	public := h.workspace.Settings.Settings().EffectiveWebAddress()
	if tunnelURL != "" {
		public = tunnelURL
	}
	switch {
	case host == "":
		// The address that a phone reaches first: the public one when the user
		// published the server, and else the likeliest address at home.
		if public != "" {
			host = public
		} else if len(addresses) > 0 {
			host = addresses[0]
		}
	case host == public:
		// The configured public address is one of the two answers, with the
		// addresses of this computer.
	case slices.Contains(addresses, host):
	default:
		return "", ErrNoAddress
	}
	if host == "" {
		return "", ErrNoAddress
	}
	token, err := remote.invite(by)
	if err != nil {
		return "", err
	}
	return remote.PairingURL(host, token), nil
}

// Devices lists the devices that are paired with the server for other devices,
// none while there is no server.
func (h *Host) Devices() []Device {
	h.mu.Lock()
	remote := h.remote
	h.mu.Unlock()
	if remote == nil {
		return nil
	}
	return remote.Devices()
}

// RevokeDevice revokes a device of the server for other devices, and those that
// it invited (see Server.Revoke).
func (h *Host) RevokeDevice(id string) []string {
	h.mu.Lock()
	remote := h.remote
	h.mu.Unlock()
	if remote == nil {
		return nil
	}
	return remote.Revoke(id)
}

// Quit implements Control: it ends the application.
func (h *Host) Quit() {
	if h.options.Quit != nil {
		h.options.Quit()
	}
}

// NetworkAddresses lists the addresses of this computer on the networks it is
// on, which other devices can connect to: the IPv4 addresses first, then the IPv6
// ones, each without brackets. Loopback and link-local addresses are not among
// them.
func NetworkAddresses() []string { return networkAddresses(LocalAddresses()) }

// localAddresses are the addresses of this computer that the options name, or those of its interfaces.
func (h *Host) localAddresses() []string {
	if h.options.Addresses != nil {
		return h.options.Addresses()
	}
	return LocalAddresses()
}

// networkAddresses are the ones of them that other devices can connect to.
func (h *Host) networkAddresses() []string { return networkAddresses(h.localAddresses()) }

// networkAddresses keeps of addresses what NetworkAddresses lists: the IPv4 addresses first, then the IPv6 ones, each once.
func networkAddresses(addresses []string) []string {
	var v4, v6 []string
	for _, address := range addresses {
		ip := net.ParseIP(address)
		switch {
		case ip == nil || slices.Contains(v4, address) || slices.Contains(v6, address):
		case ip.To4() != nil:
			v4 = append(v4, address)
		default:
			v6 = append(v6, address)
		}
	}
	return append(v4, v6...)
}

// String describes the status for logs and test failures.
func (s Status) String() string {
	return fmt.Sprintf("remote=%t port=%d error=%q", s.Remote, s.Port, s.RemoteError)
}
