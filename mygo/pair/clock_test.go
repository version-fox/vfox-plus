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

package pair_test

import (
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/pair"
)

// monotonic says whether t carries a reading of the monotonic clock, which its String ends with ("m=+…"). Go compares
// two times that both carry one by that reading alone, and the monotonic clock of Linux and macOS stops while the
// computer sleeps.
func monotonic(t time.Time) bool { return strings.Contains(t.String(), " m=") }

// The times of the devices and of their sessions are those of the wall clock: had they the reading of the monotonic clock
// that time.Now gives, a session of a day would last the day and the night that the computer slept, and so would a link of
// five minutes and the grace of a renewal.
func TestTheTimesOfTheDevicesAreThoseOfTheWallClock(t *testing.T) {
	server := ownServer(t, pair.Options{SessionTTL: time.Hour})
	first := webSession(t, server)
	if status, _ := renew(t, server, first); status != http.StatusNoContent {
		t.Fatalf("the renewal answered %d", status)
	}
	webSession(t, server)
	devices := server.Devices()
	if len(devices) != 2 {
		t.Fatalf("got %d devices, want 2", len(devices))
	}
	for _, device := range devices {
		for name, at := range map[string]time.Time{"paired": device.PairedAt, "was seen": device.LastSeen, "expires": device.Expires} {
			if monotonic(at) {
				t.Errorf("the time that the device %s %s at carries the reading of the monotonic clock: %v", device.ID, name, at)
			}
		}
	}
}

// sleepingClock is the wall clock of a computer that a test puts to sleep: it goes on by the time that the computer slept,
// and the timers of the program, which go by the monotonic clock, do not.
type sleepingClock struct {
	mu    sync.Mutex
	slept time.Duration
}

func (c *sleepingClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Now().Add(c.slept)
}

func (c *sleepingClock) sleep(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.slept += d
}

// A computer that sleeps past the end of a session finds it ended when it wakes, and so does the stream of events that the
// session opened: it ends at the next heartbeat, and not when its timer, which slept too, says so.
func TestTheEventsOfASessionThatEndedInTheSleepOfTheComputerEndWhenItWakes(t *testing.T) {
	const beat = 50 * time.Millisecond
	t.Cleanup(pair.SetHeartbeat(beat))
	clock := &sleepingClock{}
	server := ownServer(t, pair.WithClock(pair.Options{SessionTTL: time.Hour}, clock.now))
	session := webSession(t, server)
	ended := eventStream(t, server, session)
	time.Sleep(4 * beat)
	open(t, ended, "while its session lasts, at its heartbeats")

	clock.sleep(2 * time.Hour)
	endsBy(t, ended, time.Now().Add(20*beat+2*time.Second), "at the heartbeat after the computer woke")
	if accepted(t, server, session) {
		t.Error("the session is accepted after it ended in the sleep of the computer")
	}
}
