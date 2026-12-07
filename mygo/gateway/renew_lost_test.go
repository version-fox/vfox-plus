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
	"errors"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/pair"
)

// errAnswerLost is why the lossy server does not answer.
var errAnswerLost = errors.New("the answer was lost")

// lossyServer is a server in front of a real instance that sends everything on, and, when it is told to, loses the answer
// to the next renewal of a session after the instance has handled the request: it hangs up without a word, as a connection
// that breaks, a tunnel that hiccups or a request that times out does.
type lossyServer struct {
	server *httptest.Server
	lose   atomic.Bool
}

func startLossy(t *testing.T, instance *instance) *lossyServer {
	t.Helper()
	target, err := url.Parse(instance.server.BaseURL())
	if err != nil {
		t.Fatal(err)
	}
	l := &lossyServer{}
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.ModifyResponse = func(response *http.Response) error {
		if response.Request.URL.Path == renewPath && l.lose.CompareAndSwap(true, false) {
			return errAnswerLost
		}
		return nil
	}
	proxy.ErrorHandler = func(writer http.ResponseWriter, _ *http.Request, err error) {
		if errors.Is(err, errAnswerLost) {
			if conn, _, hijackErr := http.NewResponseController(writer).Hijack(); hijackErr == nil {
				_ = conn.Close()
			}
			return
		}
		writer.WriteHeader(http.StatusBadGateway)
	}
	l.server = httptest.NewServer(proxy)
	t.Cleanup(l.server.Close)
	return l
}

// link is a pairing link of the instance, at the address of the lossy server.
func (l *lossyServer) link(t *testing.T, instance *instance) string {
	t.Helper()
	token, _, err := instance.server.NewToken()
	if err != nil {
		t.Fatal(err)
	}
	return l.server.URL + pairingPath + token
}

// The gateway asks again for a renewal that got no answer before the instance stops accepting the session that the
// renewal replaced: what it waits, and what its request may take, are less than the grace of the instance, with room for a
// second try that is late.
func TestTheGatewayRenewsAgainWithinTheGraceOfTheInstance(t *testing.T) {
	if late := retryRenewAfter + 2*requestTimeout; late >= pair.DefaultRenewGrace {
		t.Errorf("a renewal that is asked again after %v and takes %v is no longer in the %v that the instance keeps the old session for",
			retryRenewAfter, requestTimeout, pair.DefaultRenewGrace)
	}
}

// A renewal that was sent, and whose answer was lost, does not end the pairing: the instance has replaced the session by
// then, and the gateway, which does not know the new one, goes on with the old one, which the instance still accepts for a
// while, and asks again.
func TestALostAnswerToTheRenewalDoesNotEndThePairing(t *testing.T) {
	setup := func(t *testing.T) (*Gateway, *browser) {
		t.Helper()
		instance := startInstanceFor(t, 24*time.Hour)
		lossy := startLossy(t, instance)
		g, server := serveGateway(t, Options{})
		b := pairedBrowser(t, g, server)
		pairGateway(t, b, lossy.link(t, instance))
		lossy.lose.Store(true)
		err := g.renew(context.Background())
		if err == nil || !strings.Contains(err.Error(), "cannot reach vfox+") {
			t.Fatalf("renew = %v, want the instance to be unreachable: its answer was lost", err)
		}
		if !g.Status().Connected {
			t.Fatal("the session was dropped for an answer that did not come")
		}
		return g, b
	}

	t.Run("and the renewal is sent again", func(t *testing.T) {
		g, b := setup(t)
		// The network is back, some minutes later: the gateway renews again with the session that it holds.
		if err := g.renew(context.Background()); err != nil {
			t.Fatalf("renewing again after the answer was lost: %v", err)
		}
		if !g.Status().Connected {
			t.Fatal("the gateway is not paired after the renewal that was sent again")
		}
		if status, _ := b.get("/api/inventory"); status != http.StatusOK {
			t.Errorf("the interface after the renewal that was sent again: %d, want 200", status)
		}
		// And it renews again, with the session that it has now.
		if err := g.renew(context.Background()); err != nil {
			t.Errorf("renewing with the session that the second answer gave: %v", err)
		}
	})

	t.Run("and a browser asks meanwhile", func(t *testing.T) {
		g, b := setup(t)
		// The page forwards what a browser asks with the session that the gateway holds, which the instance has
		// replaced: it takes it for the end of the pairing if it refuses it.
		if status, body := b.get("/api/inventory"); status != http.StatusOK {
			t.Fatalf("a request meanwhile: %d %s, want 200", status, body)
		}
		if !g.Status().Connected {
			t.Fatal("the gateway lost its session to a request that it forwarded meanwhile")
		}
		if err := g.renew(context.Background()); err != nil {
			t.Errorf("renewing after the request: %v", err)
		}
	})
}
