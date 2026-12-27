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
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/update"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// DefaultTokenTTL is how long a pairing link works: five minutes.
const DefaultTokenTTL = 5 * time.Minute

// DefaultBind is the interface the server on this computer listens on: the
// IPv4 loopback, so a pairing link never leaves the machine.
const DefaultBind = "127.0.0.1"

// DefaultSessionTTL is how long a device that connects over the network stays
// paired. Zero means the session lives as long as the server.
const DefaultSessionTTL = 24 * time.Hour

// DefaultRenewGrace is how long the session that a renewal replaced is still
// accepted: ten minutes, which is longer than the five that the gateway waits
// before it asks again for a renewal whose answer did not come.
const DefaultRenewGrace = 10 * time.Minute

// Control is what the server asks of the application besides vfox: how
// the other devices can connect, the colour of the interface, and the end of
// the application. The Host implements it. Its listeners are told when the
// status or the colour may have changed.
type Control interface {
	state.Listenable
	// Status describes the server for other devices.
	Status() Status
	// Seed is the colour (0xAARRGGBB) that the colour scheme of the application
	// is generated from: that of the desktop while the settings follow it, and
	// else the one that they choose.
	Seed() uint32
	// RemoteLink mints a pairing link for a device on the network, with host as
	// the address of this computer in it, or the most likely one when host is
	// empty. It fails while no server listens for other devices.
	RemoteLink(host string) (string, error)
	// Quit ends the application.
	Quit()
}

// Inviting is what a Control adds that knows which device asks for a pairing link,
// as the Host does: the device that pairs with the link is then invited by it. A
// Control without it makes the links of this computer.
type Inviting interface {
	// InviteLink is RemoteLink for a link that a paired device asked for.
	InviteLink(host string, by Inviter) (string, error)
}

// Changing is what a Control adds that follows the settings of the connections of
// other devices, as the Host does, and so saves a change of them itself. A Control
// without it has the settings saved as they are, and follows them as it does.
type Changing interface {
	// Change saves what change does to the settings of the connections of other
	// devices, and makes the server for them match. A server that moves to
	// another port is made there before anything is saved, and a port that cannot
	// be listened on fails with a *PortError, with nothing saved. A change that
	// ends the connections of the devices, closing the server or moving it, is not
	// applied yet: apply applies it, which the caller calls once it has answered,
	// and status is what the connections are then. Where apply is nil, the change
	// was applied, and status is what they are now.
	Change(change func(*settings.AppSettings)) (status Status, apply func(), err error)
}

// Options configures a Server.
type Options struct {
	// Bind is the interface to listen on. Empty means DefaultBind. Only
	// loopback addresses are accepted unless AllowNonLoopback is set, for the
	// server that other devices connect to.
	Bind string
	// AllowNonLoopback permits listening on a non-loopback interface. Pairing
	// links then travel the network, so such a server speaks HTTPS only
	// (TLSCertFile and TLSKeyFile).
	AllowNonLoopback bool
	// Port is the port to listen on. Zero picks a free one.
	Port int
	// TokenTTL is how long a pairing link works. Zero means DefaultTokenTTL.
	TokenTTL time.Duration
	// SessionTTL is how long a paired browser stays paired. Zero means the
	// session lives as long as the server. Expired sessions answer 401 and
	// must pair again.
	SessionTTL time.Duration
	// RenewGrace is how long the session that a renewal replaced is still
	// accepted, so that a device that did not get the answer to the renewal goes
	// on with it, and asking again with it is answered with the new session that
	// it was not told of. Zero means DefaultRenewGrace.
	RenewGrace time.Duration
	// Workspace is the application state behind the server.
	Workspace *state.Workspace
	// TLSCertFile and TLSKeyFile switch the server to HTTPS. Empty means
	// plain HTTP, which only loopback binds use.
	TLSCertFile string
	TLSKeyFile  string
	// Control answers what the server asks of the application besides
	// vfox. Nil leaves those routes unavailable.
	Control Control
	// Version is the version of this application, which /api/update says is the current one; empty where the server does not
	// know it.
	Version string
	// CheckRelease asks for the newest release of the application, update.Check where it is nil: a test names another.
	CheckRelease func(ctx context.Context) (update.Release, error)
	// CheckReleaseEveryTime has every request for the newest release ask CheckRelease, and keeps nothing of what it answered: no
	// time that a release or a failure is kept for, and no limit to how often a page may ask again (?refresh=1). The requests that
	// come while a look is under way still share it. A build whose scenarios serve a release of their own, and change it between
	// two questions, sets it (the end-to-end build); every other leaves it off, as GitHub answers a computer that sends no token
	// sixty times in an hour (see update.go).
	CheckReleaseEveryTime bool

	// listener, when set, is the listener to serve on, that was made before the
	// server, which then owns it.
	listener net.Listener
	// limits are the limits of the bodies of requests, DefaultBodyLimits when zero.
	limits BodyLimits
	// idle is how long a connection without a request stays open, IdleTimeout when zero.
	idle time.Duration
	// now is the time that the links and the sessions go by, time.Now when nil (see RegistryOptions.Now).
	now func() time.Time
}

// Server is a pairing server. Create it with NewServer, hand out links with
// NewToken, and close it with Close.
type Server struct {
	listener   net.Listener
	httpServer *http.Server
	handler    http.Handler
	// routes are the routes of the server, and environmentRoutes those that each environment has under
	// /api/environments/<id>/, as /api/… (see routeEnvironments).
	routes, environmentRoutes *Mux
	// crossOrigin refuses the cross-origin requests of browsers that change state.
	crossOrigin *http.CrossOriginProtection
	// registry is the record of the paired devices: the pairing links that were
	// not used yet, the devices and their sessions (devices.go).
	registry  *Registry
	workspace *state.Workspace
	control   Control
	tls       bool
	// refreshing is set while a look for the vfox of this computer runs, so that repeated requests start one.
	refreshing atomic.Bool
	// backup is what takes the last import of the settings back.
	backup backupUndo
	// plans are the applied plans, which can be cancelled and taken back.
	plans planRuns
	// groupUses are the changes of a version of a group that the computer keeps to take back (see serveGroupUseUndo).
	groupUses groupUseRuns
	// updates answers /api/update (update.go).
	updates updateInfo
}

// NewServer starts a pairing server, by default on the loopback interface.
func NewServer(options Options) (result *Server, err error) {
	defer func() {
		// A listener that was handed over is the server's: where no server is made, it is closed here.
		if err != nil && options.listener != nil {
			_ = options.listener.Close()
		}
	}()
	if options.Workspace == nil {
		return nil, errors.New("pair: a server needs the application state to serve")
	}
	bind := options.Bind
	if bind == "" {
		bind = DefaultBind
	}
	if !options.AllowNonLoopback {
		if ip := net.ParseIP(bind); ip == nil || !ip.IsLoopback() {
			return nil, fmt.Errorf("pair: refusing to listen on non-loopback %q", bind)
		}
	}
	if (options.TLSCertFile == "") != (options.TLSKeyFile == "") {
		return nil, fmt.Errorf("pair: a TLS certificate and key go together")
	}
	if options.AllowNonLoopback && options.TLSCertFile == "" {
		return nil, fmt.Errorf("pair: a server that other devices connect to needs a TLS certificate")
	}
	var certificate tls.Certificate
	if options.TLSCertFile != "" {
		var err error
		certificate, err = tls.LoadX509KeyPair(options.TLSCertFile, options.TLSKeyFile)
		if err != nil {
			return nil, err
		}
	}
	listener := options.listener
	if listener == nil {
		var err error
		if listener, err = net.Listen("tcp", net.JoinHostPort(bind, fmt.Sprint(options.Port))); err != nil {
			return nil, err
		}
	}
	server := &Server{
		listener:    listener,
		crossOrigin: http.NewCrossOriginProtection(),
		registry: NewRegistry(RegistryOptions{
			Cookie: sessionCookie, TokenTTL: options.TokenTTL, SessionTTL: options.SessionTTL, RenewGrace: options.RenewGrace,
			Now: options.now,
		}),
		workspace: options.Workspace,
		control:   options.Control,
		updates:   updateInfo{version: options.Version, check: options.CheckRelease, everyTime: options.CheckReleaseEveryTime, now: options.now},
	}
	if options.TLSCertFile != "" {
		server.tls = true
		listener = tls.NewListener(listener, &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS12})
	}
	mux := NewMux()
	mux.HandleFunc("/auth/connect/", server.serveConnect)
	mux.HandleFunc("/api/token", server.serveToken)
	mux.HandleFunc("/api/session/renew", server.serveRenew)
	mux.HandleFunc("/api/devices", server.serveDevices)
	mux.HandleFunc("/api/devices/{id}", server.serveDevice)
	mux.HandleFunc("/api/inventory", server.serveInventory)
	mux.HandleFunc("/api/sdks/", server.serveSdks)
	mux.HandleFunc("/api/doctor", server.serveDoctor)
	mux.HandleFunc("/api/doctor/ignore", server.serveIgnore)
	mux.HandleFunc("/api/tasks", server.serveTasks)
	mux.HandleFunc("/api/tasks/", server.serveTask)
	mux.HandleFunc("/api/plugins", server.servePlugins)
	mux.HandleFunc("/api/settings", server.serveSettings)
	mux.HandleFunc("/api/backup", server.serveBackup)
	mux.HandleFunc("/api/backup/undo", server.serveBackupUndo)
	mux.HandleFunc("/api/web", server.serveWeb)
	mux.HandleFunc("/api/web/pairing", server.serveWebPairing)
	mux.HandleFunc("/api/quit", server.serveQuit)
	mux.HandleFunc("/api/config", server.serveConfig)
	mux.HandleFunc("/api/storage", server.serveStorage)
	mux.HandleFunc("/api/projects", server.serveProjects)
	mux.HandleFunc("/api/projects/install", server.serveInstallProject)
	mux.HandleFunc("/api/groups", server.serveGroups)
	mux.HandleFunc("/api/groups/members", server.serveGroupMembers)
	mux.HandleFunc("/api/groups/use", server.serveGroupUse)
	mux.HandleFunc("/api/groups/use/undo", server.serveGroupUseUndo)
	mux.HandleFunc("/api/groups/versions", server.serveGroupVersions)
	mux.HandleFunc("/api/plan", server.servePlan)
	mux.HandleFunc("/api/plan/apply", server.servePlanApply)
	mux.HandleFunc("/api/plan/cancel", server.servePlanCancel)
	mux.HandleFunc("/api/plan/undo", server.servePlanUndo)
	mux.HandleFunc("/api/update", server.serveUpdate)
	mux.HandleFunc("/api/scene", server.serveScene)
	mux.HandleFunc("/api/notices", server.serveNotices)
	mux.HandleFunc("/api/system", server.serveSystem)
	mux.HandleFunc("/api/shells", server.serveShells)
	mux.HandleFunc("/api/vfox/installer", server.serveInstaller)
	mux.HandleFunc("/api/theme", server.serveTheme)
	mux.HandleFunc("/api/events", server.serveEvents)
	mux.HandleFunc("/api/", server.serveNoSuchEndpoint)
	server.routeEnvironments(mux)
	server.routes = mux
	limits := options.limits
	if limits == (BodyLimits{}) {
		limits = DefaultBodyLimits
	}
	server.handler = GuardBodies(boundBodies(mux), limits, server.known)
	// The writes stay unbounded: the server answers big logs and keeps
	// server-sent events open.
	idle := options.idle
	if idle <= 0 {
		idle = IdleTimeout
	}
	server.httpServer = &http.Server{Handler: server.handler, ReadHeaderTimeout: ReadHeaderTimeout, IdleTimeout: idle}
	go func() {
		_ = server.httpServer.Serve(listener)
	}()
	return server, nil
}

// Addr is the address the server listens on.
func (s *Server) Addr() net.Addr {
	return s.listener.Addr()
}

// scheme is the URL scheme of the server.
func (s *Server) scheme() string {
	if s.tls {
		return "https"
	}
	return "http"
}

// BaseURL is the URL of the server, without a trailing slash.
func (s *Server) BaseURL() string {
	host, port, err := net.SplitHostPort(s.listener.Addr().String())
	if err != nil {
		return ""
	}
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		host = "[" + host + "]"
	}
	return s.scheme() + "://" + host + ":" + port
}

// NewToken creates a one-time pairing link of this computer.
func (s *Server) NewToken() (token string, url string, err error) {
	token, err = s.invite(Inviter{})
	if err != nil {
		return "", "", err
	}
	return token, s.BaseURL() + "/auth/connect/" + token, nil
}

// Close stops the server and ends every connection to it, the open streams of
// the paired browsers included. The port is free when it returns.
//
// http.Server.Close closes the listeners that Serve has registered, and the
// goroutine that NewServer made may not have started Serve yet: a server that
// is closed at once has none registered, and its port stays taken until that
// goroutine runs and finds the server closed. The host stops the server for
// other devices and starts it again on the same port when the certificate
// changes, and the second server would fail with "address already in use". So
// the listener is closed here too.
func (s *Server) Close() error {
	err := s.httpServer.Close()
	if closeErr := s.listener.Close(); closeErr != nil && !errors.Is(closeErr, net.ErrClosed) && err == nil {
		err = closeErr
	}
	return err
}

// hasSession reports whether the request carries a paired session that has
// not expired yet.
func (s *Server) hasSession(request *http.Request) bool {
	_, ok := s.authenticate(request)
	return ok
}

// known reports whether the body of a request is worth waiting for: that of a
// paired device. A pairing link, which is the one route that needs no session,
// has no body.
func (s *Server) known(request *http.Request) bool { return s.hasSession(request) }

// publicURL renders a pairing path with the host the client used, so that a
// browser behind a port mapping or a proxy gets a link it can open: a host
// without a port is one at the default port of the scheme, as of a proxy on
// port 443. It falls back to the listening address when the request carries no
// host.
func (s *Server) publicURL(request *http.Request, token string) string {
	host := request.Host
	if host == "" {
		return s.BaseURL() + "/auth/connect/" + token
	}
	return s.scheme() + "://" + host + "/auth/connect/" + token
}

// portSuffix renders the listening port for hosts without one.
func (s *Server) portSuffix() string {
	_, port, err := net.SplitHostPort(s.listener.Addr().String())
	if err != nil || port == "" || port == "80" {
		return ""
	}
	return ":" + port
}

// serveToken mints another one-time pairing link for an already paired
// browser, so that a second browser can join without returning to the
// computer. It renders the link with the host the caller used, which is the
// reachable address behind a port mapping. Only a GET makes one: what it answers
// is read by the page that asked, and by no page of another site.
func (s *Server) serveToken(writer http.ResponseWriter, request *http.Request) {
	paired, ok := s.pairedSession(writer, request)
	if !ok {
		return
	}
	if request.Method != http.MethodGet {
		refuseMethod(writer)
		return
	}
	// A GET is not checked by the cross-origin protection of net/http, yet each call makes a link, and the open links are capped:
	// a page of another site, or a navigation to this address that carries the cookie of the browser (the cookie is SameSite=Lax,
	// which a navigation of the top level keeps), must not use them up.
	if !SameSiteFetch(request) {
		refuse(writer, http.StatusForbidden, CodeCrossSite, "Cross-site requests are not allowed.")
		return
	}
	token, err := s.invite(Inviter{server: s, device: paired.device})
	if err != nil {
		refuseInvitation(writer, err)
		return
	}
	// The link is one-time and is not to be kept by a cache, as the gateway says of the links that it makes. The headers go before
	// the status, which is what sends them.
	writer.Header().Set("Cache-Control", "no-store")
	writeJSON(writer, map[string]string{"url": s.publicURL(request, token)})
}

// SameSiteFetch reports whether a GET comes from a page of this server, from the person who opened its address, or from no browser.
// A browser says where a request comes from by Sec-Fetch-Site, and a browser that does not say by its Origin, whose host must be
// the one that was asked. The gateway makes the same check of the links that it makes, for the same reason, and with this function.
func SameSiteFetch(request *http.Request) bool {
	switch request.Header.Get("Sec-Fetch-Site") {
	case "", "same-origin", "none":
	default:
		return false
	}
	origin := request.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	return err == nil && u.Host == request.Host
}

// serveNoSuchEndpoint answers a path of the API that is no route of the server, as the routes answer, in JSON: a paired
// device is told that there is no such route (404 noSuchEndpoint), which a client that is newer than the server asks for,
// and anyone else that they are not paired, as on every route.
func (s *Server) serveNoSuchEndpoint(writer http.ResponseWriter, request *http.Request) {
	if !s.requireSession(writer, request) {
		return
	}
	refuse(writer, http.StatusNotFound, CodeNoSuchEndpoint, "No such endpoint.")
}

// refuseInvitation answers why no pairing link was made for a device.
func refuseInvitation(writer http.ResponseWriter, err error) {
	if errors.Is(err, errInviterGone) {
		refuse(writer, http.StatusUnauthorized, CodeNotPaired, notPaired)
		return
	}
	refuse(writer, http.StatusInternalServerError, CodeServerFailed, "Cannot make a link right now.")
}
