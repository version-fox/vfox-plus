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
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Events kinds of the server.
const (
	EventHello     = "hello"
	EventTask      = "task"
	EventInventory = "inventory"
	EventVfox      = "vfox"
	EventWeb       = "web"
	// EventSettings says that the settings of the application changed, on the computer or on a device.
	EventSettings = "settings"
	// EventEnvironments says that the list of environments changed.
	EventEnvironments = "environments"
	// EventProjects says that the list of projects, or what vfox says of one,
	// changed.
	EventProjects = "projects"
	// EventSystem says that what is known of the SDKs of the system changed (see
	// Client.System).
	EventSystem = "system"
	// EventShells says that what is known of the shells changed (see
	// Client.Shells).
	EventShells = "shells"
	// EventInstaller says that installing vfox went on (see Client.Installer).
	EventInstaller = "installer"
	// EventNotices says that the notices of an environment changed (see Client.Notices): what needs attention there, or
	// what a device marked as read, the phone itself included.
	EventNotices = "notices"
)

// EventSilence is how long the event stream may say nothing before the computer is
// taken for gone. The computer writes a comment every 25 s (mygo/pair), so two of its
// pings are missing by then, and a third is not waited for. Neither TCP nor the
// client tells a network that broke without a word, or a computer that hangs while
// its system still answers, in under two and a half minutes or at all: the phone
// then shows the computer as unreachable within a minute and some seconds.
const EventSilence = 65 * time.Second

// Events streams the server-sent events of the server (GET /api/events) and calls
// onEvent with the kind of each one, and the environment that it names, empty for
// the computer itself and for what concerns none, on the goroutine of the call.
// The stream opens with EventHello. The events carry nothing else that the phone
// needs: it refetches what the kind names. Heartbeat comments are ignored, but they
// are what tells that the computer is there: the stream is broken (ErrSilent) when it
// says nothing for EventSilence, from the request on, and what the callbacks take is
// not counted.
//
// Events returns ctx.Err() when ctx ends, nil when the server closes the stream,
// and another error when the connection breaks, the computer is silent or the server
// refuses the stream (an *APIError; ErrUnpaired when the session is no longer
// accepted). The caller reconnects after a pause, such as three seconds, unless ctx has
// ended.
func (c *Client) Events(ctx context.Context, onEvent func(kind, environment string)) error {
	if onEvent == nil {
		onEvent = func(string, string) {}
	}
	stream, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	quiet := time.AfterFunc(c.silence, func() { cancel(ErrSilent) })
	defer quiet.Stop()
	request, err := http.NewRequestWithContext(stream, http.MethodGet, c.endpoint("/api/events", nil), nil)
	if err != nil {
		return fmt.Errorf("remote: make the request: %w", err)
	}
	request.Header.Set("Accept", "text/event-stream")
	c.authorize(request)
	response, err := c.streamer.Do(request)
	if err != nil {
		if end := c.streamEnd(ctx, stream); end != nil {
			return end
		}
		return c.requestError(err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		answer, _ := io.ReadAll(io.LimitReader(response.Body, 4<<10))
		return newAPIError(response.StatusCode, answer)
	}
	waiting := func(waits bool) {
		if waits {
			quiet.Reset(c.silence)
		} else {
			quiet.Stop()
		}
	}
	if err := readEvents(response.Body, onEvent, waiting); err != nil {
		if end := c.streamEnd(ctx, stream); end != nil {
			return end
		}
		return fmt.Errorf("remote: the event stream broke: %w", err)
	}
	return ctx.Err()
}

// streamEnd tells what ended a stream that failed: ctx.Err() when the caller ended it,
// and an error that wraps ErrSilent when the computer said nothing for too long, after
// which the connections that the system keeps are not trusted. It returns nil for a stream
// that broke otherwise.
func (c *Client) streamEnd(ctx, stream context.Context) error {
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.Is(context.Cause(stream), ErrSilent):
		c.streamer.CloseIdleConnections()
		return fmt.Errorf("remote: the event stream broke: %w: %w", ErrSilent, context.DeadlineExceeded)
	}
	return nil
}

// readEvents parses the server-sent events of body. An event is a block of
// lines ended by an empty line; it is delivered when it has a kind and data, as
// the format prescribes. Lines that start with a colon are comments. waiting runs with
// true as the wait for a line begins and with false as it ends: that is how long the
// computer is silent, and what the callbacks take is not.
func readEvents(body io.Reader, onEvent func(kind, environment string), waiting func(waits bool)) error {
	// A line has no limit of length: a scanner would end the stream at a long one, and reconnect to the same.
	reader := bufio.NewReader(body)
	kind := ""
	var data []string
	for {
		waiting(true)
		raw, err := reader.ReadString('\n')
		waiting(false)
		if raw == "" {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		line := strings.TrimRight(raw, "\r\n")
		switch {
		case line == "":
			if kind != "" && data != nil {
				onEvent(kind, eventEnvironment(strings.Join(data, "\n")))
			}
			kind, data = "", nil
		case strings.HasPrefix(line, ":"):
			// A comment: the heartbeat of the server.
		case strings.HasPrefix(line, "event:"):
			kind = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		case strings.HasPrefix(line, "data:"):
			data = append(data, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		}
	}
}

// eventEnvironment is the environment that the data of an event names.
func eventEnvironment(data string) string {
	var named struct {
		Environment string `json:"environment"`
	}
	if json.Unmarshal([]byte(data), &named) != nil {
		return ""
	}
	return named.Environment
}
