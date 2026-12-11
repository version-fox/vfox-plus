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

// The renewal of the session of the phone at its computer. A session lasts 24 hours from the pairing or from its last renewal
// (see docs/en/dev/remote-protocol.md#devices), so a phone that did not renew it would have to pair again every day. The
// phone renews it when the app starts and every time it comes back to the foreground, before it opens the event stream, so
// that the stream opens once, with the new session; and every six hours while the app stays in the foreground, which opens
// the stream again, since the computer ends a stream when the session that opened it would have expired.
//
// A renewal that was sent is not given up half way. The computer replaces the session when it gets the request, and accepts
// the one that it replaced for ten minutes only, so going to the background does not end the call, as it ends the others:
// the phone reads the answer, for renewTimeout at most, and saves the new session, without opening the stream or asking
// anything else while the app is in the background. When the app comes back, the phone renews that session, as it does
// whenever it comes back, and opens the stream with what it got. Only the end of the app ends the call, and then nothing is
// known of what the computer did. There is one renewal at a time: one that is due when the app comes back waits for the
// one that is under way, and the timer leaves it alone.
//
// A renewal that did not get its answer is not lost: the computer keeps the session that it replaced for ten minutes, so the
// phone goes on with the one that it has and asks again after half a minute, and is answered with the new session that it
// was not told of. A computer that has no such route is older than the phone, and is left alone.

import (
	"context"
	"errors"
	"time"

	"github.com/version-fox/vfox-plus/mygo/phone/remote"
)

const (
	// DefaultRenewEvery is how often a phone that stays in the foreground renews its session: a quarter of the day that a
	// session lasts, as the gateway renews its own, so that the computer has to be out of reach for most of a day for the
	// session to end.
	DefaultRenewEvery = 6 * time.Hour
	// DefaultRenewRetry is how soon a renewal that did not work is tried again. The computer accepts the session that a lost
	// renewal replaced for ten minutes, so there is time for a score of tries.
	DefaultRenewRetry = 30 * time.Second
	// renewTimeout is how long a renewal may take: a computer that does not answer must not hold the stream back for the 150
	// seconds of a call, nor keep a renewal going in the background.
	renewTimeout = 10 * time.Second
)

// renewal is what the Service keeps of the renewal of its session.
type renewal struct {
	// every is how often a phone in the foreground renews, and retry how soon a renewal that did not work is tried again.
	every, retry time.Duration
	// wanted says that the next event stream is to be opened with a session that was renewed first: the app has started, or
	// came back to the foreground. It stays while a renewal has no answer.
	wanted bool
	// unsupported says that the computer has no route to renew a session, as a vfox+ that is older than the phone has none:
	// the phone goes on with the session that it has, which ends within a day.
	unsupported bool
	// timer wakes the renewal that is made while a stream is open, every `every`, and every `retry` after one that did not
	// work. It is nil while none is due, and while the app is in the background.
	timer *time.Timer
	// running is closed when the renewal that is under way ends, and is nil while none is.
	running chan struct{}
	// app is the context of Run, which a renewal ends with; nil before Run.
	app context.Context
}

// newRenewal is the renewal of a service that was made with options.
func newRenewal(options Options) renewal {
	r := renewal{every: options.RenewEvery, retry: options.RenewRetry, wanted: true}
	if r.every <= 0 {
		r.every = DefaultRenewEvery
	}
	if r.retry <= 0 {
		r.retry = DefaultRenewRetry
	}
	return r
}

// renewBeforeStream renews the session when the app has started or came back to the foreground, before the event stream is
// opened with it. It asks nothing while the app is in the background, no computer is paired, or the computer has been
// found to have no route to renew by. A renewal that is under way, such as one that the timer began before the app went to
// the background, is waited for first, and may leave nothing to renew. ctx is that of Run.
func (s *Service) renewBeforeStream(ctx context.Context) {
	for {
		s.mu.Lock()
		if running := s.renew.running; running != nil {
			s.mu.Unlock()
			select {
			case <-running:
				continue
			case <-ctx.Done():
				return
			}
		}
		client := s.client
		due := s.renew.wanted && client != nil && s.foreground && !s.renew.unsupported
		var end func()
		if due {
			end = s.beginRenewalLocked()
		}
		s.mu.Unlock()
		if due {
			s.renewSession(ctx, client)
			end()
		}
		return
	}
}

// renewOnTimer is the renewal that the timer wakes while the app is in the foreground. One that is under way arms the timer
// again when it ends, so the timer leaves it alone.
func (s *Service) renewOnTimer() {
	s.mu.Lock()
	client, app := s.client, s.renew.app
	due := client != nil && s.foreground && !s.renew.unsupported && s.renew.running == nil && app != nil
	var end func()
	if due {
		end = s.beginRenewalLocked()
	}
	s.mu.Unlock()
	if due {
		s.renewSession(app, client)
		end()
	}
}

// beginRenewalLocked notes that a renewal begins, and returns what notes that it ended. The caller holds s.mu.
func (s *Service) beginRenewalLocked() (end func()) {
	done := make(chan struct{})
	s.renew.running = done
	return func() {
		s.mu.Lock()
		s.renew.running = nil
		s.mu.Unlock()
		close(done)
	}
}

// renewSession asks the computer of client for a new session. The call ends with the app, whose context is app, and takes
// renewTimeout at most; going to the background does not end it (see the top of the file). What comes of it:
//   - a session is saved and put to use (renewed);
//   - a computer that does not accept the session, or whose certificate is another, ends the connection, as any call that
//     is told so does (observeLocked);
//   - a computer without the route is left alone from then on;
//   - any other failure says nothing of what the computer did, and the same renewal is asked for again with the session
//     that the phone has, which the computer still accepts: after the retry time in the foreground, and when the app comes
//     back from the background.
func (s *Service) renewSession(app context.Context, client *remote.Client) {
	ctx, cancel := context.WithTimeout(app, renewTimeout)
	defer cancel()
	value, err := client.RenewSession(ctx)
	switch {
	case err == nil:
		s.renewed(client, value)
	case app.Err() != nil:
		// The app is ending, which cancelled the call. Nothing is known of how it ended, and the session that is saved is
		// renewed again when the app starts.
	case errors.Is(err, remote.ErrNotFound):
		s.mu.Lock()
		if s.client == client {
			s.renew.unsupported, s.renew.wanted = true, false
		}
		s.mu.Unlock()
	default:
		s.mu.Lock()
		s.observeLocked(client, err)
		if s.client == client && s.foreground {
			s.armRenewalLocked(s.renew.retry)
		}
		s.mu.Unlock()
		s.notify()
	}
}

// renewed keeps the session that the computer gave client, and puts it to use: the connection is the same one with another
// session, and the event stream that is open, which the computer ends when the session that opened it would have expired, is
// opened again with the new one. While the app is in the background there is no stream, and none is opened: the loop of Run
// opens it when the app comes back, after the renewal of this session that coming back asks for. A phone that was paired
// again or disconnected meanwhile has no use for the session of the computer that it left, which is left alone, and must not
// overwrite what the new pairing saved.
func (s *Service) renewed(client *remote.Client, value string) {
	s.storeMu.Lock()
	defer s.storeMu.Unlock()
	s.mu.Lock()
	same := s.client == client
	s.mu.Unlock()
	if !same {
		return
	}
	// Written without the lock of the service: the secret storage of the phone is the system's, and the window reads the
	// service every frame.
	saveErr := s.sessions.Save(value)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.client != client {
		return
	}
	if saveErr != nil {
		// The session that is saved is the old one, which the computer accepts for a while: asking again gets the same new
		// session, and saves it again.
		if s.foreground {
			s.armRenewalLocked(s.renew.retry)
		}
		return
	}
	s.client = client.WithSession(value)
	s.renew.wanted = false
	if s.foreground {
		s.armRenewalLocked(s.renew.every)
	}
	s.stopStreamLocked()
	s.kickLocked()
}

// armRenewalLocked has the next renewal made after d, in place of the one that was due. The caller holds s.mu.
func (s *Service) armRenewalLocked(d time.Duration) {
	s.stopRenewalLocked()
	s.renew.timer = time.AfterFunc(d, s.renewOnTimer)
}

// stopRenewalLocked has no renewal made until one is asked for again: the app is in the background, or has no computer. A
// renewal that is under way goes on (see renewSession). The caller holds s.mu.
func (s *Service) stopRenewalLocked() {
	if s.renew.timer != nil {
		s.renew.timer.Stop()
		s.renew.timer = nil
	}
}
