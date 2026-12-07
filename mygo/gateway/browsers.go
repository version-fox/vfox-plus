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
	"net/http"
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

// cookieName is the cookie of a browser that is paired with the gateway. It is not the cookie of
// the instances (vfox-plus-session): cookies belong to a host and not to a port, so the cookie of a
// gateway and that of an instance on the same host would be one.
const cookieName = "vfox-plus-gateway"

// newBrowsers is the record of the browsers that are paired with the gateway, and of the one-time links that pair
// them: the one that the servers of the application keep of their devices, with the lifetimes of the gateway, by the time
// of now (time.Now when nil, a clock that the tests move otherwise).
func newBrowsers(now func() time.Time) *pair.Registry {
	return pair.NewRegistry(pair.RegistryOptions{Cookie: cookieName, TokenTTL: DefaultTokenTTL, SessionTTL: DefaultSessionTTL, Now: now})
}

// paired says whether the request is of a browser that is paired with the gateway.
func (g *Gateway) paired(request *http.Request) bool {
	_, ok := g.browsers.DeviceOf(request)
	return ok
}
