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
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/version-fox/vfox-plus/mygo/pair"
)

const (
	// DefaultRenewEvery is how often the gateway renews its session at the instance: a quarter of the
	// day that a session lasts, so that the instance has to be out of reach for most of a day for the
	// session to end.
	DefaultRenewEvery = 6 * time.Hour
	// retryRenewAfter is how soon the gateway tries to renew its session again when the instance could not
	// be reached, or its answer did not come, in which case the instance has replaced the session already: it accepts
	// the old one for pair.DefaultRenewGrace, which this and the time of a request have to fit in.
	retryRenewAfter = 5 * time.Minute
)

// maxForm is the most that a form of the gateway may send.
const maxForm = 8 << 10

// Options configures a Gateway.
type Options struct {
	// Dir is the directory that the gateway remembers in: the instance it is paired with and its
	// session (private), and the certificate that it serves with.
	Dir string
	// RenewEvery is how often the session at the instance is renewed, DefaultRenewEvery when zero.
	RenewEvery time.Duration

	// clock is the time that the pairing links and the sessions of the browsers go by, time.Now when nil. The tests
	// move it; a link works for DefaultTokenTTL and a session lasts DefaultSessionTTL.
	clock func() time.Time
	// check is how often what is forwarded for a browser looks at the clock for the end of its session (see
	// pair.Registry.Watch), sessionCheck when zero. The tests make it short.
	check time.Duration
	// limits are the limits of the bodies of requests, pair.DefaultBodyLimits when zero.
	limits pair.BodyLimits
	// idle is how long a connection without a request stays open, pair.IdleTimeout when zero.
	idle time.Duration
}

// Status says to which instance the gateway is paired.
type Status struct {
	// Address is the host and port of the instance, empty for a gateway that was never paired or
	// that forgot its instance.
	Address string
	// Connected says that the gateway holds a session at the instance, and so serves its interface.
	Connected bool
	// Fingerprint is the SHA-256 fingerprint of the certificate of the instance that was trusted, in the
	// form that the settings of the application show, empty when the roots of the system vouch for it or
	// the instance speaks HTTP on a loopback address.
	Fingerprint string
	// RenewedAt is when the session was made, or renewed last.
	RenewedAt time.Time
}

// The causes for which the gateway leaves a pairing, which end what is forwarded to it.
var (
	errPairedAnew = errors.New("the gateway was paired with a vfox+ again")
	errForgotten  = errors.New("the gateway forgot its vfox+")
)

// errBrowserGone ends what is forwarded for a browser whose session at the gateway is over.
var errBrowserGone = errors.New("the session of the browser at the gateway has ended")

// Gateway is the interface of one instance, served to the browsers that are paired with it.
type Gateway struct {
	options Options
	// id tells the gateway from another on the same host (see cookiePrefix).
	id          string
	browsers    *pair.Registry
	crossOrigin *http.CrossOriginProtection
	proxy       *httputil.ReverseProxy
	// served is the certificate that the gateway serves with, whose fingerprint its intro page shows for the comparison
	// with what the browser shows. Set before it serves; nil for a handler that is served without it, as in tests.
	served *servedCertificate
	// roots are the authorities that vouch for the certificate of an instance; nil, the system's. The
	// tests put their own.
	roots *x509.CertPool

	// mu guards up, and the file that remembers it.
	mu sync.Mutex
	up *upstream
	// renewing is held while the session at the instance is renewed, which ends the one before it (at once, at an
	// instance that is older, and else after its grace): a request that the instance refuses meanwhile waits to see
	// whether it was for that.
	renewing sync.Mutex
}

// New makes a gateway that remembers in options.Dir, and is paired with the instance that it was paired
// with when it last ran, if any.
func New(options Options) (*Gateway, error) {
	if options.Dir == "" {
		return nil, errors.New("gateway: a directory to remember in is needed")
	}
	if options.RenewEvery <= 0 {
		options.RenewEvery = DefaultRenewEvery
	}
	if options.check <= 0 {
		options.check = sessionCheck
	}
	remembered := loadState(options.Dir)
	id := remembered.ID
	if !idPattern.MatchString(id) {
		id = newID()
	}
	g := &Gateway{
		options:     options,
		id:          id,
		browsers:    newBrowsers(id, options.clock),
		crossOrigin: http.NewCrossOriginProtection(),
	}
	g.proxy = g.newProxy()
	if remembered.Upstream != "" {
		if base, err := url.Parse(remembered.Upstream); err == nil && (base.Scheme == "https" || (base.Scheme == "http" && isLoopback(base.Hostname()))) && base.Host != "" {
			// A certificate that cannot be read is no certificate that was compared: the gateway is paired with nothing.
			var pinned *x509.Certificate
			if len(remembered.Certificate) > 0 {
				pinned, err = x509.ParseCertificate(remembered.Certificate)
			}
			if err == nil {
				g.up = newUpstream(&url.URL{Scheme: base.Scheme, Host: base.Host}, pinned, g.roots).withSession(remembered.Session, remembered.RenewedAt)
			}
		}
	}
	if remembered.ID != id {
		// The ID is remembered at once, so that the cookie keeps its name: a gateway that was made before gateways had
		// one gets it now.
		g.mu.Lock()
		g.rememberLocked()
		g.mu.Unlock()
	}
	return g, nil
}

// NewToken makes a one-time token that pairs a browser with the gateway: its link is
// /auth/connect/<token> on the address that reaches the gateway. It is a link of the gateway itself, which no browser
// asked for.
func (g *Gateway) NewToken() string {
	// It is called when the gateway starts, where no link is open yet, so the cap on open links (see pair.Registry)
	// cannot be reached here.
	token, _ := g.browsers.NewLink("")
	return token
}

// Status says to which instance the gateway is paired.
func (g *Gateway) Status() Status {
	up := g.current()
	if up == nil {
		return Status{}
	}
	return Status{Address: up.base.Host, Connected: up.connected(), Fingerprint: up.fingerprint(), RenewedAt: up.renewedAt}
}

// Handler is the gateway: the pages that it serves itself, and the routes of the instance's API that it forwards.
// The body of a request has to arrive in time, and that of one that is refused is not waited for (see
// pair.GuardBodies).
func (g *Gateway) Handler() http.Handler {
	limits := g.options.limits
	if limits == (pair.BodyLimits{}) {
		limits = pair.DefaultBodyLimits
	}
	return pair.GuardBodies(g.routes(), limits, g.paired)
}

// routes are the routes of the gateway.
func (g *Gateway) routes() *pair.Mux {
	mux := pair.NewMux()
	// What the gateway serves itself: its own pages, the page of the interface, and the manifest of that page. A route that
	// takes some methods answers the others with a page that says so (405), and a path that is none of these is a page too (404);
	// the routes of /api/ are answered in JSON, below.
	mux.HandleFunc("GET /{$}", g.serveHome)
	mux.HandleFunc("/{$}", methods("GET, HEAD"))
	mux.HandleFunc("GET "+pairingPath, g.servePairingPage)
	mux.HandleFunc("POST "+pairingPath, g.serveBrowserPairing)
	mux.HandleFunc(pairingPath, methods("GET, HEAD, POST"))
	mux.HandleFunc("/api/token", g.serveToken)
	mux.HandleFunc("POST /gateway/connect", g.serveConnect)
	mux.HandleFunc("/gateway/connect", methods("POST"))
	mux.HandleFunc("POST /gateway/trust", g.serveTrust)
	mux.HandleFunc("/gateway/trust", methods("POST"))
	mux.HandleFunc("POST /gateway/invite", g.serveInvite)
	mux.HandleFunc("/gateway/invite", methods("POST"))
	mux.HandleFunc("POST /gateway/language", g.serveLanguage)
	mux.HandleFunc("/gateway/language", methods("POST"))
	mux.HandleFunc("POST /gateway/revoke", g.serveRevoke)
	mux.HandleFunc("/gateway/revoke", methods("POST"))
	mux.HandleFunc("GET /gateway/forget", g.serveForgetPage)
	mux.HandleFunc("POST /gateway/forget", g.serveForget)
	mux.HandleFunc("/gateway/forget", methods("GET, HEAD, POST"))
	mux.HandleFunc("GET /app", g.servePage)
	mux.HandleFunc("/app", methods("GET, HEAD"))
	mux.HandleFunc("/manifest.webmanifest", serveManifest)
	mux.HandleFunc("/", g.serveNotFound)
	// The session at the instance is the gateway's, and it renews it: a browser that did would take it away.
	mux.HandleFunc(renewPath, g.serveRenew)
	// What is the instance's: the routes of its API.
	mux.HandleFunc("/api/", g.serveInstance)
	return mux
}

// current is the instance that the gateway is paired with, if any.
func (g *Gateway) current() *upstream {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.up
}

// replace pairs the gateway with next (nil: with none) and remembers it. What it forwards to the pairing that it
// leaves ends, the events among it, and the connections to that instance close, unless next is the same pairing with
// another session.
func (g *Gateway) replace(next *upstream) {
	g.mu.Lock()
	previous := g.up
	g.up = next
	g.rememberLocked()
	g.mu.Unlock()
	if previous != nil && (next == nil || next.transport != previous.transport) {
		cause := errPairedAnew
		if next == nil {
			cause = errForgotten
		}
		previous.end(cause)
	}
}

// end ends what is forwarded to the pairing for cause, and closes its connections.
func (u *upstream) end(cause error) {
	u.leave(cause)
	u.transport.CloseIdleConnections()
}

// swap is replace, for when previous is still the instance that the gateway is paired with: a renewal that
// finishes after the gateway was paired with another instance leaves that one alone.
func (g *Gateway) swap(previous, next *upstream) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.up != previous {
		return false
	}
	g.up = next
	g.rememberLocked()
	return true
}

// invalidate is what the gateway does when the instance says that it does not know the session any more: it
// keeps the instance, to offer it to be paired again, drops the session, and ends what it forwards with it.
func (g *Gateway) invalidate(up *upstream) {
	if !up.connected() {
		return
	}
	if g.swap(up, up.withSession("", time.Time{})) {
		up.end(errSessionEnded)
		log.Printf("gateway: the session at %s has ended; pair the gateway again on its page", up.base.Host)
	}
}

// rememberLocked writes what the gateway remembers. A failure is reported and no more: the gateway works
// until it ends.
func (g *Gateway) rememberLocked() {
	state := saved{ID: g.id}
	if up := g.up; up != nil {
		state.Upstream, state.Session, state.RenewedAt = up.base.String(), up.session, up.renewedAt
		if up.pinned != nil {
			state.Certificate = up.pinned.Raw
		}
	}
	if err := saveState(g.options.Dir, state); err != nil {
		log.Printf("gateway: cannot remember the instance in %s: %v", g.options.Dir, err)
	}
}

// trusted is the fingerprint that was trusted for the instance at base, if the gateway is paired with that
// one.
func (g *Gateway) trusted(base *url.URL) string {
	if up := g.current(); up != nil && up.base.Host == base.Host {
		return up.fingerprint()
	}
	return ""
}

// renew replaces the session of the gateway at the instance with a new one, which lasts a day from now. It is
// what keeps the gateway paired for as long as the instance runs.
func (g *Gateway) renew(ctx context.Context) error {
	g.renewing.Lock()
	defer g.renewing.Unlock()
	up := g.current()
	if !up.connected() {
		return errNotConnected
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	session, err := up.renewSession(ctx)
	if errors.Is(err, errSessionEnded) {
		g.invalidate(up)
		return err
	}
	if err != nil {
		return err
	}
	g.swap(up, up.withSession(session, time.Now()))
	return nil
}

// renewedSince is the pairing of up with the session that replaced the one of up, which the instance refused, or nil
// where no renewal replaced it. A renewal that is under way is waited for.
func (g *Gateway) renewedSince(up *upstream) *upstream {
	g.renewing.Lock()
	defer g.renewing.Unlock()
	current := g.current()
	if current.connected() && current.transport == up.transport && current.session != up.session {
		return current
	}
	return nil
}

// keepPaired renews the session at the instance now, to see that it is good, and then as often as the options say,
// until ctx is done.
func (g *Gateway) keepPaired(ctx context.Context) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		wait := g.options.RenewEvery
		if err := g.renew(ctx); err != nil && !errors.Is(err, errNotConnected) && !errors.Is(err, errSessionEnded) && ctx.Err() == nil {
			log.Printf("gateway: cannot renew the session at the instance, will try again: %v", err)
			wait = min(wait, retryRenewAfter)
		}
		timer.Reset(wait)
	}
}

// serveHome is the page of the gateway: the intro for a browser that is not paired with it, and for one that is,
// the instance it is paired with and the form to pair it with another.
func (g *Gateway) serveHome(writer http.ResponseWriter, request *http.Request) {
	if !g.paired(request) {
		render(writer, request, http.StatusOK, view{Page: pageIntro, Fingerprint: g.fingerprint()})
		return
	}
	g.renderHome(writer, request, http.StatusOK, nil, "")
}

// fingerprint is the fingerprint of the certificate that the gateway serves with now, empty while it serves none.
func (g *Gateway) fingerprint() string {
	if g.served == nil {
		return ""
	}
	return g.served.Fingerprint()
}

// renderHome shows the page of a paired browser, with what went wrong with the last thing it asked, and the link that it
// pasted, which the field keeps for the person to correct, and the browsers that are paired with the gateway.
func (g *Gateway) renderHome(writer http.ResponseWriter, request *http.Request, status int, found *problem, link string) {
	page := view{Page: pageHome, State: stateUnpaired, Problem: found, Link: link}
	if up := g.current(); up != nil {
		page.Address, page.Trusted = up.base.String(), up.fingerprint()
		page.State = stateEnded
		if up.connected() {
			page.State = statePaired
		}
	}
	current, _ := g.browsers.DeviceOf(request)
	now := g.now()
	for _, browser := range g.browsers.Devices() {
		page.Browsers = append(page.Browsers, browserRow{
			ID: browser.ID, Name: browser.Name, Address: browser.Address,
			Paired: now.Sub(browser.PairedAt), Seen: now.Sub(browser.LastSeen), Current: browser.ID == current,
		})
	}
	render(writer, request, status, page)
}

// now is the time of the gateway: that of its clock, which the tests move.
func (g *Gateway) now() time.Time {
	if g.options.clock != nil {
		return g.options.clock()
	}
	return time.Now()
}

// serveNotFound answers a path that is none of the gateway's.
func (g *Gateway) serveNotFound(writer http.ResponseWriter, request *http.Request) {
	refusePage(writer, request, http.StatusNotFound, "notFound")
}

// methods answers a route that takes only the methods that it names: the page that says so, and the methods in Allow.
func methods(allowed string) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Allow", allowed)
		refusePage(writer, request, http.StatusMethodNotAllowed, "methodNotAllowed")
	}
}

// servePairingPage is the page of a pairing link of a browser, /auth/connect/<token>: it asks whether to pair the
// browser that shows it, and its button posts the link (serveBrowserPairing). A GET, and a HEAD, use nothing up and set
// no cookie: a link that a person shares through a messenger or a mail, which a link-preview bot or a scanner fetches
// before the person does, is still good for the browser that it was made for. A link that does not work is the page that
// says so, as its button would be.
func (g *Gateway) servePairingPage(writer http.ResponseWriter, request *http.Request) {
	token := strings.TrimPrefix(request.URL.Path, pairingPath)
	if token == "" || strings.Contains(token, "/") || !g.browsers.LinkWorks(token) {
		refusePage(writer, request, http.StatusForbidden, "linkInvalid")
		return
	}
	render(writer, request, http.StatusOK, view{Page: pageConnect, Action: pairingPath + token, Fingerprint: g.fingerprint()})
}

// serveBrowserPairing pairs the browser that pressed the button of the page of a pairing link, which uses the link up,
// and takes it to the interface of the instance, or to the page of the gateway when it is paired with none. The button is a
// form of the page, and as every form of the gateway, the request of another site is refused: a page of another site that
// holds a link does not pair the browser that shows it.
func (g *Gateway) serveBrowserPairing(writer http.ResponseWriter, request *http.Request) {
	if err := g.crossOrigin.Check(request); err != nil {
		refusePage(writer, request, http.StatusForbidden, "crossSite")
		return
	}
	token := strings.TrimPrefix(request.URL.Path, pairingPath)
	session, ok := "", token != "" && !strings.Contains(token, "/")
	if ok {
		session, ok = g.browsers.Redeem(token, request)
	}
	if !ok {
		refusePage(writer, request, http.StatusForbidden, "linkInvalid")
		return
	}
	// Secure unconditionally, as the servers of the application have it: the gateway serves HTTPS, and the browsers send a
	// Secure cookie back over plain HTTP to a loopback address.
	http.SetCookie(writer, &http.Cookie{
		Name:     g.cookieName(),
		Value:    session,
		Path:     "/",
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	remember(writer, request)
	if g.current().connected() {
		http.Redirect(writer, request, "/app", http.StatusSeeOther)
		return
	}
	http.Redirect(writer, request, "/", http.StatusSeeOther)
}

// serveToken mints a one-time link for a second browser, as the servers of the application do for a paired
// device, in the address that the caller used.
func (g *Gateway) serveToken(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		refuse(writer, http.StatusMethodNotAllowed, pair.CodeMethodNotAllowed, "Method not allowed.")
		return
	}
	// A GET is not checked by the cross-origin protection of net/http, yet each call makes a link, and the open links
	// are capped: a page of another site, which the browser loads with an image or a script, must not make them.
	if !sameSiteFetch(request) {
		refuse(writer, http.StatusForbidden, pair.CodeCrossSite, "Cross-site requests are not allowed.")
		return
	}
	link, err := g.inviteLink(request)
	if err != nil {
		refuseUnpaired(writer)
		return
	}
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	// The link is one-time and is not to be kept by a cache.
	writer.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(writer).Encode(map[string]string{"url": link})
}

// serveRenew refuses a browser that asks to renew the session at the instance, which is the gateway's.
func (g *Gateway) serveRenew(writer http.ResponseWriter, request *http.Request) {
	if !g.paired(request) {
		refuseUnpaired(writer)
		return
	}
	refuse(writer, http.StatusForbidden, pair.CodeGatewayRenews, "The gateway renews its session at vfox+ itself.")
}

// inviteBase is what the pairing link of a browser begins with, with the host that the caller used.
func inviteBase(request *http.Request) string {
	scheme := "https"
	if request.TLS == nil {
		scheme = "http"
	}
	return scheme + "://" + request.Host + pairingPath
}

// inviteLink makes the pairing link of a new browser, which the browser of request invites, with the host that it used. It
// fails for a browser that is not paired.
func (g *Gateway) inviteLink(request *http.Request) (string, error) {
	browser, ok := g.browsers.DeviceOf(request)
	if !ok {
		return "", errNotPaired
	}
	token, err := g.browsers.NewLink(browser)
	if err != nil {
		return "", err
	}
	return inviteBase(request) + token, nil
}

// errNotPaired is a request of a browser that is not paired with the gateway.
var errNotPaired = errors.New("the browser is not paired with the gateway")

// authorize checks a form that changes what the gateway is paired with: a browser that is paired, a request that
// comes from the page of the gateway and not from another site, and a form of reasonable size that arrives in time.
// A form that is refused is answered with a page that says why.
func (g *Gateway) authorize(writer http.ResponseWriter, request *http.Request) bool {
	if !g.paired(request) {
		refusePage(writer, request, http.StatusUnauthorized, "notPaired")
		return false
	}
	if err := g.crossOrigin.Check(request); err != nil {
		refusePage(writer, request, http.StatusForbidden, "crossSite")
		return false
	}
	request.Body = http.MaxBytesReader(writer, request.Body, maxForm)
	if err := request.ParseForm(); err != nil {
		var large *http.MaxBytesError
		switch {
		case errors.As(err, &large):
			refusePage(writer, request, http.StatusRequestEntityTooLarge, "tooLarge")
		case errors.Is(err, os.ErrDeadlineExceeded):
			refusePage(writer, request, http.StatusRequestTimeout, "tooSlow")
		default:
			refusePage(writer, request, http.StatusBadRequest, "invalidRequest")
		}
		return false
	}
	return true
}

// serveInvite shows the link of another browser. The page can be shown again in the other language without making another
// link.
func (g *Gateway) serveInvite(writer http.ResponseWriter, request *http.Request) {
	if !g.authorize(writer, request) {
		return
	}
	link, err := g.inviteLink(request)
	if err != nil {
		refusePage(writer, request, http.StatusUnauthorized, "notPaired")
		return
	}
	render(writer, request, http.StatusOK, view{Page: pageInvite, Link: link,
		Switch: &switchForm{Fields: []formField{{"page", pageInvite}, {"link", link}}}})
}

// serveRevoke ends the session of the browser that the form names, and those of the browsers that were paired with a link
// that it made, with the links that they made: what Revoke asks for, and Sign out, which names the browser that asks. A
// browser that is not paired any more is gone already. The browser that asks is taken back to the page of the gateway,
// which is the first page if it ended its own session, and then its cookie goes too.
func (g *Gateway) serveRevoke(writer http.ResponseWriter, request *http.Request) {
	if !g.authorize(writer, request) {
		return
	}
	g.browsers.Revoke(request.PostFormValue("id"))
	if !g.paired(request) {
		http.SetCookie(writer, &http.Cookie{
			Name:     g.cookieName(),
			Path:     "/",
			MaxAge:   -1,
			Secure:   true,
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
		})
	}
	remember(writer, request)
	http.Redirect(writer, request, "/", http.StatusSeeOther)
}

// serveForgetPage asks before the gateway forgets its instance: it says what happens, and changes nothing. The question is a
// page like the others, so that it needs no script and a browser that goes back is where it was.
func (g *Gateway) serveForgetPage(writer http.ResponseWriter, request *http.Request) {
	if !g.paired(request) {
		refusePage(writer, request, http.StatusUnauthorized, "notPaired")
		return
	}
	up := g.current()
	if up == nil {
		// There is nothing to forget, as there is not after the answer to the question.
		remember(writer, request)
		http.Redirect(writer, request, "/", http.StatusSeeOther)
		return
	}
	render(writer, request, http.StatusOK, view{Page: pageForget, Address: up.base.String()})
}

// serveForget makes the gateway forget its instance and the session it holds there: the answer of the person to the question
// that serveForgetPage asks.
func (g *Gateway) serveForget(writer http.ResponseWriter, request *http.Request) {
	if !g.authorize(writer, request) {
		return
	}
	g.replace(nil)
	remember(writer, request)
	http.Redirect(writer, request, "/", http.StatusSeeOther)
}

// serveLanguage shows a page that is the answer to a form again, in the language that the person chose with it (?lang=): only
// the pages that carry something that a request of their own cannot make again, the fingerprint to compare and the link of
// another browser. It does nothing but show: the gateway pairs with nothing, and makes no link. Any other page is the first page.
func (g *Gateway) serveLanguage(writer http.ResponseWriter, request *http.Request) {
	if !g.authorize(writer, request) {
		return
	}
	switch request.PostFormValue("page") {
	case pageTrust:
		link, fingerprint := request.PostFormValue("link"), request.PostFormValue("fingerprint")
		if base, _, err := parseLink(link); err == nil && base.Scheme == "https" && fingerprint != "" {
			render(writer, request, http.StatusOK, g.trustView(base, link, fingerprint))
			return
		}
	case pageInvite:
		// A link of this gateway, which is what the page shows, and nothing else.
		link := request.PostFormValue("link")
		if token, found := strings.CutPrefix(link, inviteBase(request)); found && tokenPattern.MatchString(token) {
			render(writer, request, http.StatusOK, view{Page: pageInvite, Link: link,
				Switch: &switchForm{Fields: []formField{{"page", pageInvite}, {"link", link}}}})
			return
		}
	}
	remember(writer, request)
	http.Redirect(writer, request, "/", http.StatusSeeOther)
}

// sameSiteFetch reports whether a GET comes from the page of the gateway or from no browser. A browser says where a
// request comes from by Sec-Fetch-Site, and a browser that does not say by its Origin, whose host must be the one asked.
func sameSiteFetch(request *http.Request) bool {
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
