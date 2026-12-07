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
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/pair"
)

// quick are limits that a test can wait for.
var quick = pair.BodyLimits{Body: 300 * time.Millisecond, Upload: 10 * time.Second, Refused: 200 * time.Millisecond}

// rawConn is a connection to the server that sends what the test writes to it, as a client that stops in the middle does.
func rawConn(t *testing.T, server *pair.Server) (net.Conn, *bufio.Reader) {
	t.Helper()
	conn, err := net.Dial("tcp", server.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn, bufio.NewReader(conn)
}

// answerTime is how long the answer to what a test wrote may take.
const answerTime = 5 * time.Second

// answerWithin reads the answer to what was written to conn, which has to come in time.
func answerWithin(t *testing.T, conn net.Conn, reader *bufio.Reader) (*http.Response, pair.Refusal) {
	t.Helper()
	if err := conn.SetReadDeadline(time.Now().Add(answerTime)); err != nil {
		t.Fatal(err)
	}
	response, err := http.ReadResponse(reader, nil)
	if err != nil {
		t.Fatalf("no answer within %v: %v", answerTime, err)
	}
	var refusal pair.Refusal
	body, _ := io.ReadAll(response.Body)
	_ = json.Unmarshal(body, &refusal)
	return response, refusal
}

// A request that is refused is not waited for its body: nothing that is not paired sends one, and a client that says it
// does and does not is no reason to hold the connection.
func TestARequestThatIsRefusedIsNotWaitedForItsBody(t *testing.T) {
	server := ownServer(t, pair.WithBodyLimits(pair.Options{}, quick))
	for _, target := range []string{"/api/tasks", "/api/plugins", "/api/web", "/auth/connect/0123", "/nothing"} {
		conn, reader := rawConn(t, server)
		_, _ = fmt.Fprintf(conn, "POST %s HTTP/1.1\r\nHost: x\r\nContent-Length: 100\r\n\r\n", target)
		started := time.Now()
		response, _ := answerWithin(t, conn, reader)
		// What is refused: no session (401), a link that does not work (403), no such route (404) and a pairing link
		// that is asked with a method that it does not take, which only a GET pairs by (405).
		if response.StatusCode != http.StatusUnauthorized && response.StatusCode != http.StatusForbidden &&
			response.StatusCode != http.StatusNotFound && response.StatusCode != http.StatusMethodNotAllowed {
			t.Errorf("%s: got %d", target, response.StatusCode)
		}
		if !response.Close {
			t.Errorf("%s: the connection is not closed with the answer", target)
		}
		if took := time.Since(started); took > 3*time.Second {
			t.Errorf("%s: took %v", target, took)
		}
		// The server closes it, and does not wait for the body either.
		if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
			t.Fatal(err)
		}
		if _, err := reader.ReadByte(); !errors.Is(err, io.EOF) {
			t.Errorf("%s: the connection stays open: %v", target, err)
		}
	}
}

// The body of the request of a paired device has to arrive in time.
func TestTheBodyOfARequestOfAPairedDeviceHasToArriveInTime(t *testing.T) {
	server := ownServer(t, pair.WithBodyLimits(pair.Options{}, quick))
	session := webSession(t, server)
	conn, reader := rawConn(t, server)
	_, _ = fmt.Fprintf(conn, "POST /api/tasks HTTP/1.1\r\nHost: x\r\nCookie: vfox-plus-session=%s\r\nContent-Type: application/json\r\nContent-Length: 100\r\n\r\n{\"operation\":", session)
	response, refusal := answerWithin(t, conn, reader)
	if response.StatusCode != http.StatusRequestTimeout || refusal.Code != pair.CodeRequestTooSlow {
		t.Errorf("got %d %+v", response.StatusCode, refusal)
	}
	// A body that comes in time is read.
	conn, reader = rawConn(t, server)
	body := `{"operation":"install","sdk":"go","version":"1"}`
	_, _ = fmt.Fprintf(conn, "POST /api/tasks HTTP/1.1\r\nHost: x\r\nCookie: vfox-plus-session=%s\r\nContent-Type: application/json\r\nContent-Length: %d\r\n\r\n%s", session, len(body), body)
	if response, _ := answerWithin(t, conn, reader); response.StatusCode != http.StatusCreated {
		t.Errorf("got %d", response.StatusCode)
	}
}

// A body that is larger than the requests of the interface are is refused.
func TestABodyThatIsTooLargeIsRefused(t *testing.T) {
	server := ownServer(t, pair.Options{})
	session := webSession(t, server)
	body := `{"operation":"install","sdk":"go","version":"` + strings.Repeat("1", 2<<20) + `"}`
	status, answer := send(t, http.MethodPost, server.BaseURL()+"/api/tasks", session, body, "")
	var refusal pair.Refusal
	decodeJSON(t, answer, &refusal)
	if status != http.StatusRequestEntityTooLarge || refusal.Code != pair.CodeRequestTooLarge {
		t.Errorf("got %d %s", status, answer)
	}
}

// slowBody is a body whose second half comes late, as one does on a slow network.
func slowBody(first, second []byte, pause time.Duration) io.Reader {
	reader, writer := io.Pipe()
	go func() {
		_, _ = writer.Write(first)
		time.Sleep(pause)
		_, _ = writer.Write(second)
		_ = writer.Close()
	}()
	return reader
}

// The file of a plugin has the time that a file takes.
func TestAnUploadHasTheTimeThatAFileTakes(t *testing.T) {
	server := ownServer(t, pair.WithBodyLimits(pair.Options{}, quick))
	session := webSession(t, server)
	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	part, err := writer.CreateFormFile("file", "mine.lua")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("PLUGIN = {}"))
	_ = writer.Close()
	upload := func(path, contentType string, body []byte) int {
		half := len(body) / 2
		request, err := http.NewRequest(http.MethodPost, server.BaseURL()+path, slowBody(body[:half], body[half:], 700*time.Millisecond))
		if err != nil {
			t.Fatal(err)
		}
		request.AddCookie(&http.Cookie{Name: "vfox-plus-session", Value: session, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		request.Header.Set("Content-Type", contentType)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()
		_, _ = io.Copy(io.Discard, response.Body)
		return response.StatusCode
	}
	if status := upload("/api/plugins", writer.FormDataContentType(), form.Bytes()); status != http.StatusCreated {
		t.Errorf("an upload that is slower than a request of the interface may be: got %d", status)
	}
	tasks := []byte(`{"operation":"install","sdk":"go","version":"1","padding":"` + strings.Repeat(" ", 10) + `"}`)
	if status := upload("/api/tasks", "application/json", tasks); status != http.StatusRequestTimeout {
		t.Errorf("a request that is not an upload is held to its time: got %d", status)
	}
}

// What has no body is left alone: the events are open for as long as the session lasts, whatever the limits of bodies say.
func TestTheEventsAreNotBoundedByTheLimitsOfBodies(t *testing.T) {
	server := ownServer(t, pair.WithBodyLimits(pair.Options{SessionTTL: time.Hour}, pair.BodyLimits{Body: 50 * time.Millisecond, Upload: 50 * time.Millisecond, Refused: 50 * time.Millisecond}))
	ended := eventStream(t, server, webSession(t, server))
	time.Sleep(800 * time.Millisecond)
	open(t, ended, "although no body is read from it")
}

// A connection that sends no request ends, and the next request of one that had a request waits no longer than that.
func TestAnIdleConnectionIsClosed(t *testing.T) {
	server := ownServer(t, pair.WithIdleTimeout(pair.Options{}, 300*time.Millisecond))
	conn, reader := rawConn(t, server)
	_, _ = fmt.Fprint(conn, "GET /api/web HTTP/1.1\r\nHost: x\r\n\r\n")
	if response, _ := answerWithin(t, conn, reader); response.StatusCode != http.StatusUnauthorized || response.Close {
		t.Fatalf("got %d, closed: %t", response.StatusCode, response.Close)
	}
	// The connection is kept for the next request, for a while.
	_, _ = fmt.Fprint(conn, "GET /api/web HTTP/1.1\r\nHost: x\r\n\r\n")
	if response, _ := answerWithin(t, conn, reader); response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("got %d", response.StatusCode)
	}
	if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	if _, err := reader.ReadByte(); !errors.Is(err, io.EOF) {
		t.Fatalf("the connection stays open: %v", err)
	}
	if took := time.Since(started); took > 3*time.Second {
		t.Errorf("took %v", took)
	}
}
