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

// The renewals of the session against the real server of the desktop application, mygo/pair, which replaces a session
// when it gets the request and accepts the one that it replaced for its grace only: what the phone must not lose is
// what that server does, not what a fake of it does.

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core/profile"
	"github.com/version-fox/vfox-plus/mygo/core/profile/profiletest"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/shells"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/fakemachine"
	"github.com/version-fox/vfox-plus/mygo/internal/fakeshells"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/pair"
	"github.com/version-fox/vfox-plus/mygo/phone/pairing"
	"github.com/version-fox/vfox-plus/mygo/phone/store"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// computer is the server of the desktop application on the loopback interface, with the fixtures of vfox, behind a proxy
// that presents the certificate of the server: the phone talks to the proxy as it would to the computer. The proxy can
// hold the answer of a renewal, which the server has made by then, and keeps what the phone asked.
type computer struct {
	server      *pair.Server
	certificate []byte
	// client reaches the server itself, trusting its certificate alone, as the proxy does.
	client  *http.Client
	forward *httputil.ReverseProxy
	proxy   *httptest.Server

	mu sync.Mutex
	// holding, while it is set, holds the answers of the renewals until it is closed; held is told the session of each
	// answer that waits.
	holding chan struct{}
	held    chan string
	// renewals are the sessions that the renewals carried, and given those that the server gave them, in order.
	renewals, given []string
	// renewing is how many renewals are under way at the proxy, and mostRenewing the most that there ever were at once.
	renewing, mostRenewing int
	// streams are the sessions that the event streams were opened with, and open how many are open now.
	streams []string
	open    int
	// carried are the sessions that the requests of each method and path carried, in order.
	carried map[string][]string
}

// startComputer starts the server, with grace as the time that it accepts a session that a renewal replaced (zero for
// that of the application), and the proxy in front of it. Both stop when the test ends.
func startComputer(t *testing.T, grace time.Duration) *computer {
	t.Helper()
	certFile, keyFile, _, err := pair.EnsureServerCert(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	keyPair, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(keyPair.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	server, err := pair.NewServer(pair.Options{
		Workspace: computerWorkspace(t), TLSCertFile: certFile, TLSKeyFile: keyFile, RenewGrace: grace,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	target, err := url.Parse(server.BaseURL())
	if err != nil {
		t.Fatal(err)
	}
	// The certificate is the only root, and it is verified for a name that it has, as the phone verifies it.
	roots := x509.NewCertPool()
	roots.AddCert(leaf)
	name := ""
	switch {
	case len(leaf.DNSNames) > 0:
		name = leaf.DNSNames[0]
	case len(leaf.IPAddresses) > 0:
		name = leaf.IPAddresses[0].String()
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, ServerName: name, MinVersion: tls.VersionTLS12}}
	c := &computer{
		server: server, certificate: keyPair.Certificate[0], held: make(chan string, 8), carried: map[string][]string{},
		client: &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}
	c.forward = &httputil.ReverseProxy{
		Rewrite:   func(r *httputil.ProxyRequest) { r.SetURL(target) },
		Transport: transport,
		// The events go to the phone as they come.
		FlushInterval:  -1,
		ModifyResponse: c.answered,
		ErrorLog:       log.New(io.Discard, "", 0),
	}
	c.proxy = httptest.NewUnstartedServer(c)
	c.proxy.TLS = &tls.Config{Certificates: []tls.Certificate{keyPair}, MinVersion: tls.VersionTLS12}
	c.proxy.Config.ErrorLog = log.New(io.Discard, "", 0)
	c.proxy.StartTLS()
	t.Cleanup(func() {
		c.release()
		c.proxy.Close()
		transport.CloseIdleConnections()
	})
	return c
}

// computerWorkspace is the state of the application behind the server: the fixtures of vfox, and nothing of the machine
// that runs the test.
func computerWorkspace(t *testing.T) *state.Workspace {
	t.Helper()
	workspace := state.NewWorkspace(state.WorkspaceOptions{
		Runner:        testsupport.FixtureRunner(),
		SettingsStore: settings.NewMemorySettingsStore(settings.DefaultSettings()),
		Environment:   map[string]string{"HOME": t.TempDir()},
		Profiles:      profiletest.Registry(t, profile.CurrentPlatform()),
		Locator:       vfox.NewVfoxLocator(map[string]string{}, func(path string) bool { return path == "/usr/bin/vfox" }),
		TaskLogDir:    t.TempDir(),
		Discover:      testsupport.Discover(),
		FindCommands:  func(string, []string) ([]vfox.CommandPath, error) { return nil, nil },
		Shells:        func(string) shells.Finder { return fakeshells.On("linux") },
		FindInstalls:  fakemachine.None,
	})
	t.Cleanup(workspace.Dispose)
	workspace.Start()
	<-workspace.Discover()
	return workspace
}

// ServeHTTP notes what the phone asks, and forwards it to the server.
func (c *computer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	session := ""
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		session = cookie.Value
	}
	c.mu.Lock()
	c.carried[r.Method+" "+r.URL.Path] = append(c.carried[r.Method+" "+r.URL.Path], session)
	c.mu.Unlock()
	switch {
	case r.Method == http.MethodPost && r.URL.Path == renewPath:
		c.mu.Lock()
		c.renewals = append(c.renewals, session)
		c.renewing++
		c.mostRenewing = max(c.mostRenewing, c.renewing)
		c.mu.Unlock()
		defer func() {
			c.mu.Lock()
			c.renewing--
			c.mu.Unlock()
		}()
	case r.URL.Path == "/api/events":
		c.mu.Lock()
		c.streams = append(c.streams, session)
		c.open++
		c.mu.Unlock()
		defer func() {
			c.mu.Lock()
			c.open--
			c.mu.Unlock()
		}()
	}
	c.forward.ServeHTTP(w, r)
}

// answered notes the session that the server gave a renewal, and holds the answer while the test holds the renewals: the
// server has replaced the session, and the phone has not heard of it.
func (c *computer) answered(response *http.Response) error {
	if response.Request.URL.Path != renewPath {
		return nil
	}
	given := ""
	for _, cookie := range response.Cookies() {
		if cookie.Name == sessionCookie {
			given = cookie.Value
		}
	}
	c.mu.Lock()
	c.given = append(c.given, given)
	holding := c.holding
	c.mu.Unlock()
	if holding != nil {
		c.held <- given
		<-holding
	}
	return nil
}

// hold holds the answers of the renewals from now until release.
func (c *computer) hold() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.holding == nil {
		c.holding = make(chan struct{})
	}
}

// release lets the answers that wait go, and holds no more.
func (c *computer) release() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.holding != nil {
		close(c.holding)
		c.holding = nil
	}
}

// heldSession waits for the answer of a renewal to wait, and returns the session that the server made for it.
func (c *computer) heldSession(t *testing.T) string {
	t.Helper()
	select {
	case given := <-c.held:
		return given
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the answer of a renewal")
		return ""
	}
}

// asked returns the sessions that the renewals carried, the sessions that the server gave them, and those that the event
// streams were opened with, in order.
func (c *computer) asked() (renewals, given, streams []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.renewals), slices.Clone(c.given), slices.Clone(c.streams)
}

// sessionsOf returns the sessions that the requests with method and path carried, in order.
func (c *computer) sessionsOf(method, path string) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.carried[method+" "+path])
}

// openStreams is how many event streams are open now.
func (c *computer) openStreams() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.open
}

// mostRenewalsAtOnce is the most renewals that were ever under way at once.
func (c *computer) mostRenewalsAtOnce() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.mostRenewing
}

// accepts says whether the server accepts session, which it is asked about directly.
func (c *computer) accepts(t *testing.T, session string) bool {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, c.server.BaseURL()+"/api/web", nil)
	if err != nil {
		t.Fatal(err)
	}
	// The cookie as the phone sends it.
	request.Header.Set("Cookie", sessionCookie+"="+session)
	response, err := c.client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	_, _ = io.Copy(io.Discard, response.Body)
	return response.StatusCode == http.StatusOK
}

// pairPhone pairs a phone with the server, as the phone does with a link of it, by a POST of the link (a GET only shows
// what the link is), and saves the computer, at the address of the proxy, and the session in stores of the test. It
// returns the stores, and the session.
func (c *computer) pairPhone(t *testing.T) (store.ServerStore, store.SessionStore, string) {
	t.Helper()
	_, link, err := c.server.NewToken()
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, link, nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := c.client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, response.Body)
	_ = response.Body.Close()
	session := ""
	for _, cookie := range response.Cookies() {
		if cookie.Name == sessionCookie {
			session = cookie.Value
		}
	}
	if session == "" {
		t.Fatal("the pairing link gave no session")
	}
	servers, sessions := stores(t)
	if err := servers.Save(store.Record{
		Name: "computer", Base: c.proxy.URL, Fingerprint: pairing.FormatFingerprint(c.certificate),
		Certificate: store.EncodeCertificate(c.certificate),
	}); err != nil {
		t.Fatal(err)
	}
	if err := sessions.Save(session); err != nil {
		t.Fatal(err)
	}
	return servers, sessions, session
}

// backgroundDuringARenewal runs a phone paired with c whose first renewal, which comes before the stream, is answered
// once the app is in the background. It returns the stores, the service, the session that the phone paired with and the
// one that the renewal gave.
func backgroundDuringARenewal(t *testing.T, c *computer) (store.SessionStore, *Service, string, string) {
	t.Helper()
	servers, sessions, paired := c.pairPhone(t)
	c.hold()
	svc := renewingService(t, servers, sessions, Options{})
	startRun(t, svc)
	given := c.heldSession(t)
	svc.Suspend()
	// The going to the background has reached the call, which a phone that gave it up has cancelled by now.
	time.Sleep(50 * time.Millisecond)
	c.release()
	return sessions, svc, paired, given
}

// A renewal whose answer is on its way when the app goes to the background is not given up: the computer replaced the
// session when it got the request, so the phone reads the answer and saves the new session, without opening the event
// stream or asking anything else in the background. When the app comes back, it renews that session, and not the one that
// was replaced, and opens the stream with what it got. A phone that gave the renewal up kept the replaced session, which the
// computer accepts for ten minutes only.
func TestARenewalWhoseAnswerComesInTheBackgroundIsSaved(t *testing.T) {
	c := startComputer(t, 0)
	sessions, svc, paired, given := backgroundDuringARenewal(t, c)
	waitFor(t, "the session that the renewal gave to be saved", func() bool {
		saved, err := sessions.Load()
		return err == nil && saved == given
	})
	// Nothing else is asked in the background.
	time.Sleep(100 * time.Millisecond)
	renewals, _, streams := c.asked()
	if !slices.Equal(renewals, []string{paired}) || len(streams) != 0 {
		t.Errorf("in the background the phone renewed with %q and opened streams with %q, want the renewal of %q and no stream",
			renewals, streams, paired)
	}

	svc.Resume()
	waitFor(t, "the stream to open", func() bool { return c.openStreams() == 1 })
	renewals, issued, streams := c.asked()
	if !slices.Equal(renewals, []string{paired, given}) {
		t.Errorf("the renewals carried %q, want %q, then the session that the first gave, %q", renewals, paired, given)
	}
	if len(issued) != 2 || !slices.Equal(streams, []string{issued[1]}) {
		t.Errorf("the stream was opened with %q, want the session that the renewal of the app that came back gave, of %q", streams, issued)
	}
	if got := svc.Status().Session; got != Paired {
		t.Errorf("the phone is %v", got)
	}
	if saved := savedSession(t, sessions); len(issued) != 2 || saved != issued[1] || !c.accepts(t, saved) {
		t.Errorf("the session that is saved is %q, want %q, which the computer accepts", saved, issued)
	}
}

// A phone that comes back after the grace of the session that a renewal replaced, a renewal whose answer it got in the
// background, still works: it renews the session that it saved then. One that gave the renewal up had to pair again.
func TestAPhoneThatComesBackAfterTheGraceOfARenewalStillWorks(t *testing.T) {
	const grace = 300 * time.Millisecond
	c := startComputer(t, grace)
	sessions, svc, paired, given := backgroundDuringARenewal(t, c)
	// Away for longer than the grace: the computer no longer accepts the session that was replaced.
	time.Sleep(2 * grace)
	if c.accepts(t, paired) {
		t.Fatal("the computer still accepts the session that the renewal replaced: the grace did not end")
	}

	svc.Resume()
	waitFor(t, "the phone to be paired, or to need pairing", func() bool {
		session := svc.Status().Session
		return session == Paired || session == NeedsPairing
	})
	if got := svc.Status(); got.Session != Paired {
		t.Fatalf("the phone that came back is %v (%v), want it paired", got.Session, got.Cause)
	}
	waitFor(t, "the stream to open", func() bool { return c.openStreams() == 1 })
	if renewals, _, _ := c.asked(); !slices.Equal(renewals, []string{paired, given}) {
		t.Errorf("the renewals carried %q, want %q, then %q", renewals, paired, given)
	}
	if saved := savedSession(t, sessions); saved == given || !c.accepts(t, saved) {
		t.Errorf("the session that is saved is %q, want a new one that the computer accepts", saved)
	}
}

// There is one renewal at a time. One that the timer began, whose answer is on its way when the app goes to the background
// and comes back, is waited for by the renewal that the app's coming back asks for, which then has nothing to do: the
// stream opens with the session that the timer's renewal gave. A second renewal at once would carry the session that the
// first replaced, which only the grace of the computer would save.
func TestARenewalThatIsUnderWayWhenTheAppComesBackIsWaitedFor(t *testing.T) {
	c := startComputer(t, 0)
	servers, sessions, paired := c.pairPhone(t)
	svc := renewingService(t, servers, sessions, Options{RenewEvery: 300 * time.Millisecond})
	startRun(t, svc)
	waitFor(t, "the stream to open", func() bool { return c.openStreams() == 1 })
	c.hold()
	// The renewal of the timer, made while the stream is open.
	given := c.heldSession(t)
	svc.Suspend()
	svc.Resume()
	time.Sleep(100 * time.Millisecond)
	c.release()
	waitFor(t, "the stream to open again", func() bool {
		_, _, streams := c.asked()
		return len(streams) >= 2 && c.openStreams() == 1
	})
	renewals, issued, streams := c.asked()
	if most := c.mostRenewalsAtOnce(); most != 1 {
		t.Errorf("%d renewals were under way at once, want one: the renewals carried %q", most, renewals)
	}
	if len(renewals) < 2 || renewals[0] != paired || len(issued) < 2 || renewals[1] != issued[0] || issued[1] != given {
		t.Fatalf("the renewals carried %q and were given %q, want %q first, then what it gave, which was given %q",
			renewals, issued, paired, given)
	}
	if streams[1] != given {
		t.Errorf("the stream of the app that came back was opened with %q, want %q, which the timer's renewal gave", streams[1], given)
	}
	if got := svc.Status().Session; got != Paired {
		t.Errorf("the phone is %v", got)
	}
}

// A renewal that the computer handled, whose answer the end of the app cut short, is not lost: the phone saved nothing, and
// the app that starts again renews the session that it saved, which the computer replaced and accepts for its grace, and is
// answered with the session that the first renewal made.
func TestARenewalThatTheEndOfTheAppCutShortIsAnsweredAgainWhenTheAppStarts(t *testing.T) {
	c := startComputer(t, 0)
	servers, sessions, paired := c.pairPhone(t)
	c.hold()
	svc := renewingService(t, servers, sessions, Options{})
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		svc.Run(ctx)
	}()
	given := c.heldSession(t)
	cancel()
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the app did not end while the answer of a renewal was on its way")
	}
	c.release()
	if got := savedSession(t, sessions); got != paired {
		t.Fatalf("the session that is saved is %q, want the one that the phone had, %q: the end of the app cancelled the call", got, paired)
	}

	again := renewingService(t, servers, sessions, Options{})
	startRun(t, again)
	waitFor(t, "the phone to be paired, or to need pairing", func() bool {
		session := again.Status().Session
		return session == Paired || session == NeedsPairing
	})
	if got := again.Status(); got.Session != Paired {
		t.Fatalf("the app that started again is %v (%v), want it paired", got.Session, got.Cause)
	}
	waitFor(t, "the stream to open", func() bool { return c.openStreams() == 1 })
	renewals, issued, streams := c.asked()
	if !slices.Equal(renewals, []string{paired, paired}) || !slices.Equal(issued, []string{given, given}) {
		t.Errorf("the renewals carried %q and were given %q, want %q twice and %q twice", renewals, issued, paired, given)
	}
	if !slices.Equal(streams, []string{given}) || savedSession(t, sessions) != given {
		t.Errorf("the stream was opened with %q and the session that is saved is %q, want %q", streams, savedSession(t, sessions), given)
	}
}

// gatedSessions is the store of the session of a phone, whose Save tells the test what it saved and waits for the test
// before it returns: the phone has saved the session that a renewal gave, and has not put it to use yet.
type gatedSessions struct {
	store.SessionStore
	saved   chan string
	proceed chan struct{}
}

func (g *gatedSessions) Save(session string) error {
	err := g.SessionStore.Save(session)
	g.saved <- session
	<-g.proceed
	return err
}

// A read that the phone makes while it saves the session that a renewal gave carries the session that the renewal replaced:
// the phone puts the new one to use once it is saved, so that what it uses is what it saved. The computer accepts the
// replaced session for its grace, so the read is answered, and the phone goes on, paired, with the new session. A computer
// that ended the replaced session at once would refuse that read, and none does: the fake computer of the other tests of the
// renewal did, and failed them at random.
func TestAReadWhileARenewedSessionIsSavedIsAnswered(t *testing.T) {
	c := startComputer(t, 0)
	servers, stored, paired := c.pairPhone(t)
	gate := &gatedSessions{SessionStore: stored, saved: make(chan string, 1), proceed: make(chan struct{})}
	svc := renewingService(t, servers, gate, Options{})
	startRun(t, svc)
	var once sync.Once
	proceed := func() { once.Do(func() { close(gate.proceed) }) }
	// Before the end of Run, which waits for the renewal.
	t.Cleanup(proceed)

	var given string
	select {
	case given = <-gate.saved:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the phone to save the session that the renewal gave")
	}
	loaded(t, svc.Inventory)
	proceed()
	if got := c.sessionsOf(http.MethodGet, "/api/inventory"); !slices.Equal(got, []string{paired}) {
		t.Errorf("the read carried %q, want the session that the renewal replaced, %q", got, paired)
	}
	waitFor(t, "the stream to open", func() bool { return c.openStreams() == 1 })
	if _, _, streams := c.asked(); !slices.Equal(streams, []string{given}) {
		t.Errorf("the stream was opened with %q, want the session that the renewal gave, %q", streams, given)
	}
	if got := svc.Status().Session; got != Paired {
		t.Errorf("the phone is %v", got)
	}
}
