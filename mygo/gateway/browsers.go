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
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"regexp"
	"time"

	"github.com/version-fox/vfox-plus/mygo/pair"
)

// The lifetimes of what pairs a browser with the gateway, as the servers of the application have
// them for the devices of the network.
const (
	// DefaultTokenTTL is how long the pairing link of a browser works.
	DefaultTokenTTL = 5 * time.Minute
	// DefaultSessionTTL is how long a browser stays paired.
	DefaultSessionTTL = 24 * time.Hour
)

// sessionCheck is how often what is forwarded for a browser looks at the clock for the end of its session, as the events
// of an instance do at each heartbeat: a computer that slept past the end of a session ends what it forwards for it
// within this time of waking.
const sessionCheck = 25 * time.Second

// cookiePrefix begins the name of the cookie of a browser that is paired with the gateway, which the ID of the gateway
// ends. Cookies belong to a host and not to a port, so two gateways on one host, each on a port of its own, would share a
// cookie of one name, and a browser that pairs with the second would lose the first: the ID tells their cookies apart. It
// is not the cookie of the instances (vfox-plus-session), for the same reason: a gateway and an instance on the same host
// would share it.
const cookiePrefix = "vfox-plus-gateway-"

// idPattern is what the ID of a gateway is: 16 hexadecimal digits, which a cookie name may hold.
var idPattern = regexp.MustCompile(`^[0-9a-f]{16}$`)

// newID is the ID of a gateway that has none yet. It is random, and remembered with the instance (saved.ID), so that the
// name of the cookie stays the same when the gateway is started again.
func newID() string {
	value := make([]byte, 8)
	// Read never fails: it ends the program where the system has no randomness.
	_, _ = rand.Read(value)
	return hex.EncodeToString(value)
}

// cookieName is the name of the cookie of the browsers that are paired with the gateway.
func (g *Gateway) cookieName() string { return cookiePrefix + g.id }

// newBrowsers is the record of the browsers that are paired with the gateway of the ID id, and of the one-time links that
// pair them: the one that the servers of the application keep of their devices, with the lifetimes of the gateway, by the
// time of now (time.Now when nil, a clock that the tests move otherwise).
func newBrowsers(id string, now func() time.Time) *pair.Registry {
	return pair.NewRegistry(pair.RegistryOptions{Cookie: cookiePrefix + id, TokenTTL: DefaultTokenTTL, SessionTTL: DefaultSessionTTL, Now: now})
}

// paired says whether the request is of a browser that is paired with the gateway.
func (g *Gateway) paired(request *http.Request) bool {
	_, ok := g.browsers.DeviceOf(request)
	return ok
}
