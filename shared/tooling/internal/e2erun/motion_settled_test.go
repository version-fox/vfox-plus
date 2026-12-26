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

package e2erun

import (
	"strings"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/appsession"
)

// The application reads what is installed again a second after a task ended, which draws the pictures once more. The first session of the
// motion checks opens the overview after an installation, and watches the pictures come to rest for the entrance, the tail and the slack
// of the policy and a Quiet more; a computer that is busy draws that frame after it, in the seconds that the pictures are then watched at
// rest, which the application was failed for. The check waits for what the session left to be over, as the second session does, before
// it watches them at rest.
func TestTheFrameThatFollowsTheInstallationIsWaitedForBeforeThePicturesAreWatchedAtRest(t *testing.T) {
	timings := desktopTimings
	// Half a Quiet after the pictures were watched for the entrance, the tail, the slack and a Quiet.
	late := timings.Entrance + timings.Tail + timings.Slack + timings.Quiet + timings.Quiet/2
	r := policy()
	r.Late = late

	w := newWorld(r)
	if message := ended(checksOf(w).onAnApplicationThatHasInstalled); message != "" {
		t.Fatalf("the checks fail an application that keeps the policy, whose frame that follows the installation comes %.1f s after the page was shown: %s\nreported:\n%s",
			late.Seconds(), message, strings.Join(w.reports, "\n"))
	}
	report := strings.Join(w.reports, "\n")
	for _, want := range []string{"at rest, as the page left them: no frame in 3 s", "the map is awake on touch", "with the motion set to Reduced nothing moves"} {
		if !strings.Contains(report, want) {
			t.Errorf("the checks do not report %q after the frame was waited for:\n%s", want, report)
		}
	}

	// The same application, watched at rest as soon as it has come to rest (what the session did before it waited), fails in that frame: the
	// model does draw it where the pictures are taken for ones that rest, which is what the wait is for.
	early := newWorld(r)
	pictures := []awakePicture{installationsPicture, mapPicture}
	message := ended(func() {
		c := checksOf(early)
		c.restsAfterTheEntrance(early.Open(appsession.Overview), pictures...)
		c.staysAtRest("as the page left them", pictures...)
	})
	if !strings.Contains(message, "a picture at rest asks for none") {
		t.Errorf("the pictures that were watched at rest as the entrance ended did not fail in the frame that follows the installation: %q", message)
	}
}

// What the wait ends by is the policy's, and it says what went on: a window that asks for frames where the counts of its pictures stand
// still is told from pictures that draw them, in the first session and in the second, which both wait for what a session left.
func TestTheWaitAfterThePageCameToRestSaysWhatWentOn(t *testing.T) {
	for _, c := range []struct {
		name   string
		breaks func(*rules)
		run    func(awakeChecks)
		want   []string
	}{
		{"pictures that never rest, in the first session", func(r *rules) { r.Never = true }, awakeChecks.onAnApplicationThatHasInstalled,
			[]string{"never rests"}},
		{"a window that asks at rest, in the first session", func(r *rules) { r.Ghost = true }, awakeChecks.onAnApplicationThatHasInstalled,
			[]string{"the window asked for frames for", "after the page came to rest", "where the counts of its pictures stood still", "something in it that no picture counts keeps drawing"}},
		{"a window that asks at rest, in the second session", func(r *rules) { r.Ghost = true }, awakeChecks.withLessMotionFromTheStart,
			[]string{"the window asked for frames for", "after the installation ended", "where the counts of its pictures stood still", "something in it that no picture counts keeps drawing"}},
		{"a tail that is too long, in the first session", func(r *rules) { r.Tail = 5 * time.Second }, awakeChecks.onAnApplicationThatHasInstalled,
			[]string{"they are to rest by their tail of 2 s"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := policy()
			c.breaks(&r)
			w := newWorld(r)
			w.reduced = strings.Contains(c.name, "second session")
			message := ended(func() { c.run(checksOf(w)) })
			if message == "" {
				t.Fatalf("the checks pass an application with %s:\n%s", c.name, strings.Join(w.reports, "\n"))
			}
			for _, want := range c.want {
				if !strings.Contains(message, want) {
					t.Errorf("the failure is\n%s\nwant it to say %q", message, want)
				}
			}
			// The window that asks is not told for pictures that drew.
			if strings.Contains(c.name, "pictures that never rest") && strings.Contains(message, "something in it that no picture counts") {
				t.Errorf("pictures that never rest are told for a window that asks: %s", message)
			}
		})
	}
}
