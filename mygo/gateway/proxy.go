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
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"os"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/version-fox/vfox-plus/mygo/pair"
)

// upstreamKey carries the instance that a request is forwarded to, from the handler that chose it to the
// proxy: the instance and the session it began with are the ones it finishes with, even if the gateway
// is paired again meanwhile.
type upstreamKey struct{}

func upstreamOf(request *http.Request) *upstream {
	up, _ := request.Context().Value(upstreamKey{}).(*upstream)
	return up
}

// instanceRoundTripper sends a request to the instance that the request carries.
type instanceRoundTripper struct{ g *Gateway }

// RoundTrip sends the request. One that the instance refuses because the gateway renewed its session while it was on
// its way is sent again with the new one: the browser must not take it for the end of the session.
func (t instanceRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	up := upstreamOf(request)
	if up == nil {
		return nil, errNotConnected
	}
	response, err := up.transport.RoundTrip(request)
	if err != nil || response.StatusCode != http.StatusUnauthorized {
		return response, err
	}
	next := t.g.renewedSince(up)
	if next == nil {
		return response, nil
	}
	_ = response.Body.Close()
	again, ok := replayed(request, next)
	if !ok {
		return refusalResponse(request, http.StatusServiceUnavailable,
			pair.NewRefusal(pair.CodeSessionRenewed, "The gateway renewed its session at vfox+ meanwhile. Try again."))
	}
	return next.transport.RoundTrip(again)
}

// replayed is the request with the session of up, to be sent again, and whether it can be: where it has a body, one
// that can be read again.
func replayed(request *http.Request, up *upstream) (*http.Request, bool) {
	again := request.Clone(context.WithValue(request.Context(), upstreamKey{}, up))
	if request.Body != nil && request.Body != http.NoBody {
		if request.GetBody == nil {
			return nil, false
		}
		body, err := request.GetBody()
		if err != nil {
			return nil, false
		}
		again.Body = body
	}
	again.Header.Set("Cookie", instanceCookie+"="+up.session)
	return again, true
}

// refusalResponse is an answer of the gateway to request in place of one of the instance.
func refusalResponse(request *http.Request, status int, refusal pair.Refusal) (*http.Response, error) {
	body, err := json.Marshal(refusal)
	if err != nil {
		return nil, err
	}
	return &http.Response{
		Status: strconv.Itoa(status) + " " + http.StatusText(status), StatusCode: status,
		Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1, Request: request,
		Header:        http.Header{"Content-Type": {"application/json; charset=utf-8"}, "X-Content-Type-Options": {"nosniff"}},
		Body:          io.NopCloser(bytes.NewReader(body)),
		ContentLength: int64(len(body)),
	}, nil
}

// newProxy makes the proxy that forwards the routes of the API of the instance.
func (g *Gateway) newProxy() *httputil.ReverseProxy {
	return &httputil.ReverseProxy{
		Rewrite:        rewrite,
		ModifyResponse: g.modify,
		ErrorHandler:   g.fail,
		Transport:      instanceRoundTripper{g: g},
		// The events of the page are server-sent: every piece goes on as it comes.
		FlushInterval: -1,
		ErrorLog:      log.New(io.Discard, "", 0),
	}
}

// rewrite points the request at the instance and takes out of it what is the browser's and the gateway's, and
// not for the instance: the cookies and the headers that say where the browser is from or who sent it. The
// instance refuses a state-changing request whose origin is not its own host (the gateway checked the origin
// against its own before it forwarded the request), and it would take the session of the browser for its own.
func rewrite(request *httputil.ProxyRequest) {
	up := upstreamOf(request.In)
	request.SetURL(up.base)
	header := request.Out.Header
	for name := range header {
		if strippedHeader(name) {
			delete(header, name)
		}
	}
	if up.session != "" {
		header.Set("Cookie", instanceCookie+"="+up.session)
	}
}

// strippedHeader says whether a header of the browser stays with the gateway.
func strippedHeader(name string) bool {
	switch name = http.CanonicalHeaderKey(name); name {
	case "Cookie", "Origin", "Referer", "Authorization", "Proxy-Authorization", "Forwarded", "X-Real-Ip":
		return true
	}
	return strings.HasPrefix(name, "X-Forwarded-") || strings.HasPrefix(name, "Sec-Fetch-")
}

// maxRefusal is the most of the answer of an instance that refuses the session that the gateway holds back.
const maxRefusal = 64 << 10

// modify keeps from the browser what the instance sets for the gateway, its cookie above all, and learns when
// the instance has ended the session.
func (g *Gateway) modify(response *http.Response) error {
	response.Header.Del("Set-Cookie")
	if response.StatusCode == http.StatusUnauthorized {
		// What the instance says is read before what is forwarded with the session ends, which this answer is.
		body, err := io.ReadAll(io.LimitReader(response.Body, maxRefusal))
		if err != nil {
			return err
		}
		_ = response.Body.Close()
		response.Body = io.NopCloser(bytes.NewReader(body))
		response.ContentLength = int64(len(body))
		response.Header.Set("Content-Length", strconv.Itoa(len(body)))
		g.invalidate(upstreamOf(response.Request))
	}
	return nil
}

// fail answers a request whose instance could not be reached, in the form that the web interface shows the
// message of.
func (g *Gateway) fail(writer http.ResponseWriter, request *http.Request, err error) {
	switch cause := context.Cause(request.Context()); {
	case errors.Is(cause, errBrowserGone):
		// The session of the browser ended while the request was under way.
		refuseUnpaired(writer)
		return
	case errors.Is(cause, errPairedAnew), errors.Is(cause, errForgotten), errors.Is(cause, errSessionEnded):
		// The gateway left the pairing while the request was under way.
		if !g.current().connected() {
			refuseNotConnected(writer)
			return
		}
		refuse(writer, http.StatusBadGateway, pair.CodeInstanceChanged, "The gateway was paired with a vfox+ again while the request was under way.")
		return
	case errors.Is(err, context.Canceled):
		return // The browser left, and there is no one to tell.
	case errors.Is(err, os.ErrDeadlineExceeded):
		refuse(writer, http.StatusRequestTimeout, pair.CodeRequestTooSlow, "The request did not arrive in time.")
		return
	}
	up := upstreamOf(request)
	if up == nil {
		refuse(writer, http.StatusBadGateway, pair.CodeServerFailed, sentence(err.Error()))
		return
	}
	pair.WriteRefusal(writer, http.StatusBadGateway, up.unreachable(err).refusal)
}

// refuse answers in the form that the web interface reads an error from, its code with it.
func refuse(writer http.ResponseWriter, status int, code, message string) {
	pair.WriteRefusal(writer, status, pair.NewRefusal(code, message))
}

// refuseUnpaired answers a browser that is not paired with the gateway.
func refuseUnpaired(writer http.ResponseWriter) {
	refuse(writer, http.StatusUnauthorized, pair.CodeNotPaired, "Not paired. Open a pairing link first.")
}

// refuseNotConnected answers a browser of a gateway that is paired with no instance.
func refuseNotConnected(writer http.ResponseWriter) {
	// 401, as for a browser that is not paired: the web interface goes to the page of the gateway.
	refuse(writer, http.StatusUnauthorized, pair.CodeGatewayNotPaired, "The gateway is not paired with a vfox+. Open its page and pair it.")
}

// sentence makes a message of the errors of the program begin with a capital, as the messages of the
// application do.
func sentence(message string) string {
	first, size := utf8.DecodeRuneInString(message)
	if first == utf8.RuneError || unicode.IsUpper(first) {
		return message
	}
	return string(unicode.ToUpper(first)) + message[size:]
}

// serveInstance forwards a route of the API to the instance for a browser that is paired with the gateway, and
// answers everyone else that they are not paired.
func (g *Gateway) serveInstance(writer http.ResponseWriter, request *http.Request) {
	if !g.paired(request) {
		refuseUnpaired(writer)
		return
	}
	up := g.current()
	if !up.connected() {
		refuseNotConnected(writer)
		return
	}
	if err := g.crossOrigin.Check(request); err != nil {
		refuse(writer, http.StatusForbidden, pair.CodeCrossSite, "Cross-site requests are not allowed.")
		return
	}
	g.forward(writer, request, up)
}

// maxHeld is the largest body that the gateway reads before it forwards the request, so that it can send it again where
// it renewed its session meanwhile: what the page sends, but for a plugin file.
const maxHeld = 1 << 20

// forward sends the request to the instance. It ends with the pairing: once the gateway leaves it, the instance is
// asked for nothing more, and the events that it sends end. It ends with the session of the browser too: a browser that
// is revoked, signs out or whose session expires is sent nothing more, as the instance sends a device nothing more.
func (g *Gateway) forward(writer http.ResponseWriter, request *http.Request, up *upstream) {
	ctx, cancel := context.WithCancelCause(request.Context())
	defer cancel(nil)
	stop := context.AfterFunc(up.ctx, func() { cancel(context.Cause(up.ctx)) })
	defer stop()
	unwatch, ok := g.browsers.Watch(request, g.options.check, func() { cancel(errBrowserGone) })
	if !ok {
		// The session ended since the request was let in.
		refuseUnpaired(writer)
		return
	}
	defer unwatch()
	forwarded := request.WithContext(context.WithValue(ctx, upstreamKey{}, up))
	if request.ContentLength > 0 && request.ContentLength <= maxHeld {
		body, err := io.ReadAll(request.Body)
		if errors.Is(err, os.ErrDeadlineExceeded) {
			g.fail(writer, forwarded, err)
			return
		}
		if err != nil {
			refuse(writer, http.StatusBadRequest, pair.CodeInvalidRequest, "Invalid request.")
			return
		}
		forwarded.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(body)), nil }
		forwarded.Body, _ = forwarded.GetBody()
	}
	// The proxy reads the body of the request once more after it has sent it, to see that it has ended, and
	// the instance may answer before that. Over HTTP/1 Go's server closes the body as the answer begins,
	// unless the handler says that it reads and writes at once: the read would fail, and the proxy would break
	// off the connection to the instance with the answer cut short. HTTP/2 always allows both, and a writer
	// that cannot say it has no body to close.
	_ = http.NewResponseController(writer).EnableFullDuplex()
	g.proxy.ServeHTTP(writer, forwarded)
}
