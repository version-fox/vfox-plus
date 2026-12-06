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
	"errors"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/phone/remote"
)

// A computer that says nothing on its stream, such as one that hangs while its system answers,
// makes the phone unreachable once the stream has been silent for the silence, and not
// before: what the computer says keeps the phone connected, and the phone is connected again
// once it speaks.
func TestAComputerThatFallsSilentIsUnreachable(t *testing.T) {
	const silence = 300 * time.Millisecond
	d := newDesktop(t)
	servers, sessions := savedComputer(t, d)
	svc, err := NewService(Options{Servers: servers, Sessions: sessions, RetryDelay: 10 * time.Millisecond, EventSilence: silence})
	if err != nil {
		t.Fatal(err)
	}
	startRun(t, svc)
	waitFor(t, "the connection", func() bool { return svc.Status().Session == Paired })

	// It says something every 100 ms, which is a third of the silence: the phone stays connected
	// for more than twice the silence.
	for range 7 {
		time.Sleep(100 * time.Millisecond)
		d.emit(remote.EventWeb)
		if got := svc.Status().Session; got != Paired {
			t.Fatalf("the phone is %v while the computer speaks", got)
		}
	}

	d.setMute(true)
	silent := time.Now()
	waitFor(t, "the silence", func() bool { return svc.Status().Session == Unreachable })
	if took := time.Since(silent); took > 20*silence {
		t.Errorf("the phone took %v to take the computer for unreachable, silence %v", took, silence)
	}
	cause := svc.Status().Cause
	if !errors.Is(cause, remote.ErrSilent) || KindOf(cause) != KindUnreachable {
		t.Errorf("the cause is %v (%v), want a silence that is a failure of the connection", cause, KindOf(cause))
	}
	// A computer that hangs stays unreachable, however often the phone tries again.
	time.Sleep(2 * silence)
	if got := svc.Status().Session; got != Unreachable {
		t.Errorf("the phone is %v while the computer hangs", got)
	}

	d.setMute(false)
	waitFor(t, "the computer to speak again", func() bool { return svc.Status().Session == Paired })
}
