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

package chrome

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// How long the tests that read a browser wait for what it does, which a computer that is busy takes longer to do: a test that sleeps for
// the time that is enough on a computer that is not fails on the other, and one that waits for what it needs does not.
const (
	browserWait = 20 * time.Second
	// browserPoll is how often what is waited for is read.
	browserPoll = 20 * time.Millisecond
	// watchedAtRest is how long a page that is at rest is watched for the frames that it asks for: a page that goes on asks for one in each
	// that it runs, so that it shows within a frame or two, however slow, and a page that is watched for longer is no better caught.
	watchedAtRest = 500 * time.Millisecond
)

// waited reads what is waited for until it holds, for within at the most, and says what it last saw where it never does.
func waited(within time.Duration, what string, condition func() (holds bool, saw string)) error {
	deadline := time.Now().Add(within)
	for {
		holds, saw := condition()
		if holds {
			return nil
		}
		if !time.Now().Before(deadline) {
			return fmt.Errorf("%s did not come within %v: %s", what, within, saw)
		}
		time.Sleep(browserPoll)
	}
}

// waitFor ends the test where what it waits for does not come: the browser does it in the time that it takes, which is no time that the
// test knows.
func waitFor(t *testing.T, within time.Duration, what string, condition func() (holds bool, saw string)) {
	t.Helper()
	if err := waited(within, what, condition); err != nil {
		t.Fatal(err)
	}
}

// standsStill reads a count until it has not changed for quiet, which is what the count of the frames of a page that was just hidden does
// once the frame that was under way has run, and gives it. Where it never stands still it is given as it is when within is over, which
// whoever reads it then holds against what it should have been.
func standsStill(read func() int, quiet, within time.Duration) int {
	deadline := time.Now().Add(within)
	last, since := read(), time.Now()
	for time.Now().Before(deadline) {
		time.Sleep(browserPoll)
		if now := read(); now != last {
			last, since = now, time.Now()
		} else if time.Since(since) >= quiet {
			break
		}
	}
	return last
}

func TestWhatATestWaitsForIsWaitedForAndNoLongerThanItIsGiven(t *testing.T) {
	calls := 0
	began := time.Now()
	if err := waited(5*time.Second, "the third call", func() (bool, string) {
		calls++
		return calls == 3, "not yet"
	}); err != nil || calls != 3 {
		t.Errorf("a condition that holds at the third call: %v after %d calls", err, calls)
	}
	if took := time.Since(began); took > time.Second {
		t.Errorf("a condition that holds at once was waited for %v", took)
	}

	began = time.Now()
	err := waited(150*time.Millisecond, "a frame", func() (bool, string) { return false, "it asked for 3 and 2 ran" })
	if err == nil || !strings.Contains(err.Error(), "a frame did not come within 150ms: it asked for 3 and 2 ran") {
		t.Errorf("a condition that never holds ended with %v", err)
	}
	if took := time.Since(began); took < 150*time.Millisecond || took > 5*time.Second {
		t.Errorf("a condition that never holds was waited for %v, where it was given 150ms", took)
	}
}

func TestACountThatStandsStillIsGivenOnceItDoesAndAsItIsWhereItNeverDoes(t *testing.T) {
	// It changes for a while and then stands: the last that it was.
	reads, began := 0, time.Now()
	got := standsStill(func() int {
		reads++
		return min(reads, 4)
	}, 100*time.Millisecond, 10*time.Second)
	if got != 4 {
		t.Errorf("a count that came to 4 and stood there was given as %d", got)
	}
	if took := time.Since(began); took > 5*time.Second {
		t.Errorf("a count that stood still was waited for %v", took)
	}

	// It never does: the wait ends where it was given, with what the count was then.
	reads, began = 0, time.Now()
	got = standsStill(func() int {
		reads++
		return reads
	}, 100*time.Millisecond, 300*time.Millisecond)
	if got < 3 {
		t.Errorf("a count that goes on was given as %d", got)
	}
	if took := time.Since(began); took < 300*time.Millisecond || took > 5*time.Second {
		t.Errorf("a count that goes on was waited for %v, where it was given 300ms", took)
	}
}
