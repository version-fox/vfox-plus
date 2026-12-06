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

package remote

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

// streamClient returns a client of a server that answers GET /api/events with handler,
// and takes the stream for broken after silence.
func streamClient(t *testing.T, silence time.Duration, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	base, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	client, err := New(base, nil, "pretend")
	if err != nil {
		t.Fatal(err)
	}
	return client.WithEventSilence(silence)
}

// say writes what a computer writes on its stream, and flushes it.
func say(w http.ResponseWriter, text string) {
	_, _ = fmt.Fprint(w, text)
	if flusher, ok := w.(http.Flusher); ok {
		flusher.Flush()
	}
}

const eventTestSilence = 150 * time.Millisecond

// A computer that opens its stream and then says nothing, as one whose network broke
// without a word or that hangs while its system answers, is taken for gone once it has
// been silent for the silence, with the failure of a connection.
func TestAStreamThatSaysNothingIsTakenForBroken(t *testing.T) {
	client := streamClient(t, eventTestSilence, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		say(w, "event: hello\ndata: {}\n\n")
		<-r.Context().Done()
	})
	var kinds []string
	start := time.Now()
	err := client.Events(t.Context(), func(kind, _ string) { kinds = append(kinds, kind) })
	elapsed := time.Since(start)
	if !errors.Is(err, ErrSilent) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Events = %v, want ErrSilent that is a deadline", err)
	}
	if errors.Is(err, context.Canceled) {
		t.Errorf("a silent stream is reported as stopped on purpose: %v", err)
	}
	if elapsed < eventTestSilence || elapsed > 20*eventTestSilence {
		t.Errorf("the stream was taken for broken after %v, want about %v", elapsed, eventTestSilence)
	}
	if len(kinds) != 1 || kinds[0] != EventHello {
		t.Errorf("the events before the silence are %v, want the hello", kinds)
	}
}

// A computer that takes the connection and never answers it is not waited for either.
func TestAServerThatNeverAnswersTheStreamIsTakenForBroken(t *testing.T) {
	client := streamClient(t, eventTestSilence, func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	})
	if err := client.Events(t.Context(), nil); !errors.Is(err, ErrSilent) {
		t.Fatalf("Events = %v, want ErrSilent", err)
	}
}

// The comments of the computer, which say nothing to the phone, keep the stream alive for
// as long as they come, well past the silence, and the end of the stream is its end.
func TestPingsKeepTheStreamAlive(t *testing.T) {
	client := streamClient(t, eventTestSilence, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		say(w, "event: hello\ndata: {}\n\n")
		for range 20 {
			select {
			case <-time.After(eventTestSilence / 4):
				say(w, ": ping\n\n")
			case <-r.Context().Done():
				return
			}
		}
	})
	start := time.Now()
	if err := client.Events(t.Context(), nil); err != nil {
		t.Fatalf("Events = %v, want nil: the computer closed the stream", err)
	}
	if time.Since(start) < 3*eventTestSilence {
		t.Errorf("the stream ended after %v, before the pings stopped", time.Since(start))
	}
}

// What the callbacks take is not the silence of the computer, whose events wait to be read.
func TestTheTimeOfTheCallbacksIsNotSilence(t *testing.T) {
	client := streamClient(t, eventTestSilence, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		say(w, "event: task\ndata: {}\n\nevent: task\ndata: {}\n\n")
		for range 10 {
			select {
			case <-time.After(eventTestSilence / 5):
				say(w, ": ping\n\n")
			case <-r.Context().Done():
				return
			}
		}
	})
	events := 0
	err := client.Events(t.Context(), func(string, string) {
		events++
		time.Sleep(2 * eventTestSilence)
	})
	if err != nil || events != 2 {
		t.Fatalf("Events = %v after %d events, want nil after 2: slow callbacks are not silence", err, events)
	}
}

// A stream that its caller ends is not a silent one, however it ends.
func TestAStreamThatTheCallerEndsIsNotSilent(t *testing.T) {
	client := streamClient(t, time.Minute, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		say(w, "event: hello\ndata: {}\n\n")
		<-r.Context().Done()
	})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- client.Events(ctx, nil) }()
	time.Sleep(50 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) || errors.Is(err, ErrSilent) {
			t.Fatalf("Events = %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Events did not end with its context")
	}
}

func TestTheSilenceOfAClientIsItsOwn(t *testing.T) {
	base, err := url.Parse("http://127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	client, err := New(base, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if client.silence != EventSilence {
		t.Errorf("a new client waits %v, want %v", client.silence, EventSilence)
	}
	if other := client.WithEventSilence(time.Second); other.silence != time.Second || client.silence != EventSilence {
		t.Errorf("the silence of a copy is %v and of the client %v", other.silence, client.silence)
	}
	if client.In("wsl:Ubuntu").silence != EventSilence {
		t.Error("the client of an environment forgets the silence")
	}
	// The computer pings every 25 s: two pings are missed before the stream is broken, and not a
	// third.
	if EventSilence <= 2*25*time.Second || EventSilence >= 3*25*time.Second {
		t.Errorf("EventSilence is %v, want more than two pings of 25 s and fewer than three", EventSilence)
	}
}

// A connection that nothing answers is probed by its system, and dead within a minute.
func TestTheDialerProbesAnIdleConnectionAndEndsADeadOneWithinAMinute(t *testing.T) {
	config := newDialer().KeepAliveConfig
	if !config.Enable {
		t.Fatal("the connections are not probed")
	}
	if dead := config.Idle + time.Duration(config.Count)*config.Interval; dead > time.Minute {
		t.Errorf("a connection to a computer that is gone lives %v, want a minute at the most", dead)
	}
}
