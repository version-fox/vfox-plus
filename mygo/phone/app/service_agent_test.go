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

import (
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/phone/remote"
)

// The computer lists a paired device by the User-Agent of the request that paired it, so
// what the service makes of the pairing, and of the calls and the stream after it, names
// the phone: no client of the service goes out without it.
func TestTheRequestsOfAServiceNameThePhone(t *testing.T) {
	remote.SetUserAgent("0.1.0", "Pixel 9")
	t.Cleanup(func() { remote.SetUserAgent("", "") })
	const want = "vfox-plus-phone/0.1.0 (Pixel 9)"
	d := newDesktop(t)
	svc := paired(t, d)
	startRun(t, svc)
	waitFor(t, "the event stream", func() bool { return d.count("/api/events") > 0 })
	if inventory := loaded(t, svc.Inventory); !inventory.Complete {
		t.Fatal("the inventory of the paired computer is not complete")
	}

	var connect, calls, stream bool
	agents := d.userAgents()
	for request, agent := range agents {
		if agent != want {
			t.Errorf("%s said it was %q, want %q", request, agent, want)
		}
		switch {
		case strings.HasPrefix(request, "POST /auth/connect/"):
			connect = true
		case request == "GET /api/events":
			stream = true
		case strings.HasPrefix(request, "GET /api/"):
			calls = true
		}
	}
	if !connect || !calls || !stream {
		t.Errorf("the computer saw the pairing link %v, a call %v and the event stream %v: %v", connect, calls, stream, agents)
	}
}
