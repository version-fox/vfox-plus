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

package gateway

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/fakemachine"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/pair"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// TestMain keeps the log of the gateway, which says what it does on a console, out of the output of the tests.
func TestMain(m *testing.M) {
	log.SetOutput(io.Discard)
	os.Exit(m.Run())
}

// clock is a time that moves when a test says so: the links and the sessions of the browsers go by it, so that
// no test waits for five minutes or a day, or hopes that a request is quicker than a tenth of a second.
type clock struct {
	mu sync.Mutex
	at time.Time
}

func newClock() *clock { return &clock{at: time.Unix(1_700_000_000, 0)} }

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = c.at.Add(d)
}

// testModel is the application state of the captured output of vfox: what an instance serves.
func testModel(t *testing.T) *state.EnvModel {
	t.Helper()
	workspace := state.NewWorkspace(state.WorkspaceOptions{
		Runner:        testsupport.FixtureRunner(),
		SettingsStore: settings.NewMemorySettingsStore(settings.DefaultSettings()),
		Environment:   map[string]string{"HOME": "/home/u"},
		Locator: vfox.NewVfoxLocator(map[string]string{},
			func(path string) bool { return path == "/usr/bin/vfox" }),
		FindInstalls: fakemachine.None,
	})
	t.Cleanup(workspace.Dispose)
	workspace.Start()
	model := workspace.Local
	model.Vfox.EnsureChecked()
	deadline := time.Now().Add(5 * time.Second)
	for !model.Installed.HasValue() {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for the installed SDKs")
		}
		time.Sleep(2 * time.Millisecond)
	}
	return model
}

// instance is a real server of the application, the way the application serves other devices: on the
// loopback address in plain HTTP, or in HTTPS with the certificate that the application makes for itself.
type instance struct {
	t      *testing.T
	server *pair.Server
	model  *state.EnvModel
	// fingerprint is that of its certificate, empty for plain HTTP.
	fingerprint string
	certFile    string
}

// startInstance serves the application state on a loopback address, in plain HTTP.
func startInstance(t *testing.T) *instance { return startInstanceFor(t, 0) }

// startInstanceFor is startInstance with sessions that last as long as sessionTTL (0: as long as the server).
func startInstanceFor(t *testing.T, sessionTTL time.Duration) *instance {
	t.Helper()
	model := testModel(t)
	server, err := pair.NewServer(pair.Options{Workspace: model.Workspace(), SessionTTL: sessionTTL})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	return &instance{t: t, server: server, model: model}
}

// startSecureInstance serves it in HTTPS, with a self-signed certificate made in dir, on port (0: any).
func startSecureInstance(t *testing.T, dir string, port int) *instance {
	t.Helper()
	certFile, keyFile, fingerprint, err := pair.EnsureServerCert(dir, []string{"127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	model := testModel(t)
	server, err := pair.NewServer(pair.Options{
		Bind: "127.0.0.1", AllowNonLoopback: true, Port: port,
		Workspace: model.Workspace(), TLSCertFile: certFile, TLSKeyFile: keyFile,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	return &instance{t: t, server: server, model: model, fingerprint: fingerprint, certFile: certFile}
}

// link makes a pairing link, as the settings of the application do.
func (i *instance) link() string {
	i.t.Helper()
	_, link, err := i.server.NewToken()
	if err != nil {
		i.t.Fatal(err)
	}
	return link
}

// fakeInstance is a server that answers like an instance and notes what it was asked, for what the real
// one does not show: the headers that arrive.
type fakeInstance struct {
	t      *testing.T
	server *httptest.Server

	mu       sync.Mutex
	tokens   map[string]bool
	sessions map[string]bool
	seen     []seenRequest
	counter  int
	// held, when it is set, is what a renewal waits for before it answers.
	held chan struct{}
	// gate, when it is set, is what a request for gatedPath waits for, once the instance has seen it and before it
	// looks at its session.
	gate chan struct{}
	// streams is how many of the streams of /api/stream are open.
	streams int
}

// gatedPath is the path whose requests the fake instance holds when it is told to (see holdRequests).
const gatedPath = "/api/gated"

// seenRequest is a request that the fake instance got.
type seenRequest struct {
	Method string
	Path   string
	Host   string
	Header http.Header
	Body   string
}

func startFakeInstance(t *testing.T) *fakeInstance {
	t.Helper()
	f := &fakeInstance{t: t, tokens: map[string]bool{}, sessions: map[string]bool{}}
	f.server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.server.Close)
	return f
}

// startFakeSecureInstance is the fake instance in HTTPS, with the certificate that it is given.
func startFakeSecureInstance(t *testing.T, certificate tls.Certificate) *fakeInstance {
	t.Helper()
	f := &fakeInstance{t: t, tokens: map[string]bool{}, sessions: map[string]bool{}}
	f.server = httptest.NewUnstartedServer(http.HandlerFunc(f.serve))
	f.server.TLS = &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS12}
	// A client that does not trust the certificate hangs up on it, and the server says so.
	f.server.Config.ErrorLog = log.New(io.Discard, "", 0)
	f.server.StartTLS()
	t.Cleanup(f.server.Close)
	return f
}

// selfSigned makes a certificate that nobody signed but itself, as the application does, for the names and the
// dates that the test wants. It is good for a server, which is what a certificate of the application is.
func selfSigned(t *testing.T, dnsNames []string, addresses []net.IP, notBefore, notAfter time.Time) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: "vfox+ of a test"},
		NotBefore: notBefore, NotAfter: notAfter,
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true, DNSNames: dnsNames, IPAddresses: addresses,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

func (f *fakeInstance) next(prefix string) string {
	f.counter++
	return fmt.Sprintf("%s%08d", prefix, f.counter)
}

// link makes a pairing link of the fake instance.
func (f *fakeInstance) link() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	token := f.next("token")
	f.tokens[token] = true
	return f.server.URL + pairingPath + token
}

// holdRenewals makes a renewal wait until the function that it returns is called.
func (f *fakeInstance) holdRenewals() (release func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	held := make(chan struct{})
	f.held = held
	var once sync.Once
	return func() { once.Do(func() { close(held) }) }
}

// holdRequests makes the requests for gatedPath wait, after the instance has seen them and before it looks at their
// session, until the function that it returns is called: the session that they carry may be gone by then.
func (f *fakeInstance) holdRequests() (release func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	gate := make(chan struct{})
	f.gate = gate
	var once sync.Once
	return func() { once.Do(func() { close(gate) }) }
}

// openStreams is how many of its streams are open: a stream is open until the connection that it is sent on closes.
func (f *fakeInstance) openStreams() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.streams
}

// endSessions makes the instance forget every session, as a day or a restart does.
func (f *fakeInstance) endSessions() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sessions = map[string]bool{}
}

// requests are what it was asked at a path.
func (f *fakeInstance) requests(path string) []seenRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	var found []seenRequest
	for _, request := range f.seen {
		if request.Path == path {
			found = append(found, request)
		}
	}
	return found
}

func (f *fakeInstance) serve(writer http.ResponseWriter, request *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(request.Body, 1<<20))
	f.mu.Lock()
	f.seen = append(f.seen, seenRequest{Method: request.Method, Path: request.URL.Path, Host: request.Host, Header: request.Header.Clone(), Body: string(body)})
	gate := f.gate
	f.mu.Unlock()
	if request.URL.Path == gatedPath && gate != nil {
		<-gate
	}
	f.mu.Lock()
	cookie, _ := request.Cookie(instanceCookie)
	paired := cookie != nil && f.sessions[cookie.Value]
	f.mu.Unlock()

	switch {
	case strings.HasPrefix(request.URL.Path, pairingPath) && request.Method != http.MethodPost:
		// Only a POST pairs, as at an instance: a GET is a page about the link, which uses nothing up.
		writer.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(writer, "<!doctype html><title>Pairing link of vfox+</title>")
	case strings.HasPrefix(request.URL.Path, pairingPath):
		token := strings.TrimPrefix(request.URL.Path, pairingPath)
		f.mu.Lock()
		ok := f.tokens[token]
		delete(f.tokens, token)
		session := ""
		if ok {
			session = f.next("session")
			f.sessions[session] = true
		}
		f.mu.Unlock()
		if !ok {
			http.Error(writer, "invalid", http.StatusForbidden)
			return
		}
		http.SetCookie(writer, &http.Cookie{Name: instanceCookie, Value: session, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		writer.WriteHeader(http.StatusNoContent)
	case !paired:
		http.Error(writer, "Not paired. Open a pairing link first.", http.StatusUnauthorized)
	case request.URL.Path == renewPath && request.Method == http.MethodPost:
		f.mu.Lock()
		held := f.held
		f.mu.Unlock()
		if held != nil {
			<-held
		}
		f.mu.Lock()
		delete(f.sessions, cookie.Value)
		session := f.next("session")
		f.sessions[session] = true
		f.mu.Unlock()
		http.SetCookie(writer, &http.Cookie{Name: instanceCookie, Value: session, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		writer.WriteHeader(http.StatusNoContent)
	case request.URL.Path == "/api/cookies":
		// The instance sets a cookie of its own with its answer, which the browser must not get.
		http.SetCookie(writer, &http.Cookie{Name: "leak", Value: "1", Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		writer.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(writer, `{}`)
	case request.URL.Path == "/api/slow-end":
		// An answer whose end comes a while after its beginning.
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusAccepted)
		_, _ = io.WriteString(writer, `{"quitting":`)
		if flusher, ok := writer.(http.Flusher); ok {
			flusher.Flush()
		}
		time.Sleep(500 * time.Millisecond)
		_, _ = io.WriteString(writer, `true}`)
	case request.URL.Path == "/api/stream":
		// A stream of events, which is open until the connection that it is sent on closes.
		f.mu.Lock()
		f.streams++
		f.mu.Unlock()
		defer func() {
			f.mu.Lock()
			f.streams--
			f.mu.Unlock()
		}()
		writer.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(writer, "data: hello\n\n")
		if flusher, ok := writer.(http.Flusher); ok {
			flusher.Flush()
		}
		<-request.Context().Done()
	case request.URL.Path == "/api/echo" || request.URL.Path == gatedPath:
		writer.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(writer).Encode(map[string]string{"method": request.Method, "body": string(body)})
	default:
		http.NotFound(writer, request)
	}
}

// browser is a person's browser at the gateway: it sends the cookie that pairing gave it, and follows no
// redirect, so that the test sees where it is sent.
type browser struct {
	t       *testing.T
	base    string
	session string
	// cookie is the name of the cookie that carries the session: the gateway's, or the instance's.
	cookie string
}

var noRedirect = &http.Client{
	Timeout:       30 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// serveGateway serves the handler of a gateway in plain HTTP, which the cookie is sent over by hand: it is
// Secure, and clients do not send that over HTTP.
func serveGateway(t *testing.T, options Options) (*Gateway, *httptest.Server) {
	t.Helper()
	if options.Dir == "" {
		options.Dir = t.TempDir()
	}
	g, err := New(options)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(g.Handler())
	t.Cleanup(server.Close)
	return g, server
}

// unpaired is a browser that is not paired with the gateway.
func unpaired(t *testing.T, server *httptest.Server) *browser {
	return &browser{t: t, base: server.URL}
}

// pairedBrowser is a browser that was paired with the link that the gateway prints.
func pairedBrowser(t *testing.T, g *Gateway, server *httptest.Server) *browser {
	t.Helper()
	b := unpaired(t, server)
	response := b.open(pairingPath+g.NewToken(), nil)
	if response.StatusCode != http.StatusSeeOther {
		t.Fatalf("pairing a browser answered %d, want 303", response.StatusCode)
	}
	b.cookie = g.cookieName()
	for _, cookie := range response.Cookies() {
		if cookie.Name == b.cookie {
			b.session = cookie.Value
		}
	}
	if b.session == "" {
		t.Fatal("pairing a browser gave it no session")
	}
	return b
}

// pairButton is the form of the page of a pairing link of the gateway, whose button pairs the browser that shows it.
var pairButton = regexp.MustCompile(`<form method="post" action="(/auth/connect/[^"]*)"><button class="btn primary" type="submit">`)

// buttonOf is where the button of the page of a pairing link posts. The test fails where the page is not that one.
func buttonOf(t *testing.T, page string) string {
	t.Helper()
	found := pairButton.FindStringSubmatch(page)
	if found == nil || !strings.Contains(page, `data-page="connect"`) {
		t.Fatalf("the page of the link is not the one that asks to pair the browser: %.600s", page)
	}
	return html.UnescapeString(found[1])
}

// open opens a pairing link of the gateway at path in the browser, which shows the page that asks whether to pair it, and
// presses the button of the page, as a person does: its form posts the link, from the page, with the origin of the gateway.
// The headers go with both requests. It returns the answer to the button, with its body still to read.
func (b *browser) open(path string, headers map[string]string) *http.Response {
	b.t.Helper()
	page := b.send(http.MethodGet, path, nil, headers)
	body := readAll(b.t, page)
	if page.StatusCode != http.StatusOK || len(page.Cookies()) != 0 {
		b.t.Fatalf("the page of the link %s answered %d with the cookies %v, want 200 and none: %.300s", path, page.StatusCode, page.Cookies(), body)
	}
	posted := map[string]string{"Origin": b.base}
	for name, value := range headers {
		posted[name] = value
	}
	return b.send(http.MethodPost, buttonOf(b.t, body), nil, posted)
}

// openWith is open for a browser of its own, which keeps its cookies in a jar and follows where it is sent as the client
// says. It returns the answer to the button, which the caller closes.
func openWith(t *testing.T, client *http.Client, link string) *http.Response {
	t.Helper()
	response, err := client.Get(link)
	if err != nil {
		t.Fatal(err)
	}
	page := readAll(t, response)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("the page of the link %s answered %d: %.300s", link, response.StatusCode, page)
	}
	origin := mustURL(t, link)
	origin.Path, origin.RawQuery = "", ""
	request, err := http.NewRequest(http.MethodPost, origin.String()+buttonOf(t, page), nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Origin", origin.String())
	if response, err = client.Do(request); err != nil {
		t.Fatal(err)
	}
	return response
}

// request is a request of the browser, with its session.
func (b *browser) request(method, path string, body io.Reader, headers map[string]string) *http.Request {
	b.t.Helper()
	request, err := http.NewRequest(method, b.base+path, body)
	if err != nil {
		b.t.Fatal(err)
	}
	if b.session != "" {
		if b.cookie == "" {
			b.t.Fatal("a browser that has a session needs the name of its cookie")
		}
		request.Header.Add("Cookie", b.cookie+"="+b.session)
	}
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	return request
}

// send sends a request and returns the answer with its body still to read.
func (b *browser) send(method, path string, body io.Reader, headers map[string]string) *http.Response {
	b.t.Helper()
	response, err := noRedirect.Do(b.request(method, path, body, headers))
	if err != nil {
		b.t.Fatal(err)
	}
	b.t.Cleanup(func() { _ = response.Body.Close() })
	return response
}

// answer is what a request that was sent in the background got.
type answer struct {
	status int
	header http.Header
	body   string
	err    error
}

// later sends a request in the background, and says what it got on the channel that it returns.
func (b *browser) later(method, path string, body io.Reader, headers map[string]string) <-chan answer { //nolint:unparam // The fake instance holds one path so far.
	b.t.Helper()
	request := b.request(method, path, body, headers)
	done := make(chan answer, 1)
	go func() {
		response, err := noRedirect.Do(request)
		if err != nil {
			done <- answer{err: err}
			return
		}
		defer func() { _ = response.Body.Close() }()
		content, err := io.ReadAll(response.Body)
		done <- answer{status: response.StatusCode, header: response.Header, body: string(content), err: err}
	}()
	return done
}

// within waits for the answer of a request that was sent in the background.
func within(t *testing.T, done <-chan answer, what string) answer {
	t.Helper()
	select {
	case got := <-done:
		if got.err != nil {
			t.Fatalf("%s: %v", what, got.err)
		}
		return got
	case <-time.After(10 * time.Second):
		t.Fatalf("%s: no answer", what)
		return answer{}
	}
}

// refusalOf is the refusal that an answer says.
func refusalOf(t *testing.T, status int, body string) pair.Refusal {
	t.Helper()
	var refusal pair.Refusal
	if err := json.Unmarshal([]byte(body), &refusal); err != nil {
		t.Fatalf("the answer %d is no refusal: %q (%v)", status, body, err)
	}
	return refusal
}

// get asks for a path and returns the status and the body.
func (b *browser) get(path string) (int, string) {
	b.t.Helper()
	response := b.send(http.MethodGet, path, nil, nil)
	body, err := io.ReadAll(response.Body)
	if err != nil {
		b.t.Fatal(err)
	}
	return response.StatusCode, string(body)
}

// post sends a form as the page of the gateway does, from its own origin.
func (b *browser) post(path string, form url.Values) (*http.Response, string) {
	b.t.Helper()
	response := b.send(http.MethodPost, path, strings.NewReader(form.Encode()), map[string]string{
		"Content-Type": "application/x-www-form-urlencoded",
		"Origin":       b.base,
	})
	body, err := io.ReadAll(response.Body)
	if err != nil {
		b.t.Fatal(err)
	}
	return response, string(body)
}

// connect pairs the gateway with an instance by its link, as the person does on the page.
func (b *browser) connect(link string) (*http.Response, string) {
	b.t.Helper()
	return b.post("/gateway/connect", url.Values{"link": {link}})
}

// pairGateway pairs the gateway with the instance and fails the test unless that worked.
func pairGateway(t *testing.T, b *browser, link string) {
	t.Helper()
	response, body := b.connect(link)
	if response.StatusCode != http.StatusSeeOther || response.Header.Get("Location") != "/app" {
		t.Fatalf("pairing the gateway answered %d (%s): %s", response.StatusCode, response.Header.Get("Location"), body)
	}
}

// direct is a browser that is paired with the instance itself, without the gateway: what the gateway shows
// is compared with what the instance shows it.
func (i *instance) direct() *browser {
	i.t.Helper()
	b := &browser{t: i.t, base: i.server.BaseURL()}
	request, err := http.NewRequest(http.MethodPost, i.link(), nil)
	if err != nil {
		i.t.Fatal(err)
	}
	response, err := noRedirect.Do(request)
	if err != nil {
		i.t.Fatal(err)
	}
	_ = response.Body.Close()
	for _, cookie := range response.Cookies() {
		if cookie.Name == instanceCookie {
			b.session = cookie.Value
			b.cookie = instanceCookie
		}
	}
	if b.session == "" {
		i.t.Fatal("the instance gave no session")
	}
	return b
}

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}
