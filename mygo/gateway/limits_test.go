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
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/pair"
)

// quick are limits that a test can wait for.
var quick = pair.BodyLimits{Body: 300 * time.Millisecond, Upload: 10 * time.Second, Refused: 200 * time.Millisecond}

// rawConn is a connection to address that sends what the test writes to it, as a client that stops in the middle does.
func rawConn(t *testing.T, address string) (net.Conn, *bufio.Reader) {
	t.Helper()
	conn, err := net.Dial("tcp", address)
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
	defer func() { _ = response.Body.Close() }()
	body, _ := io.ReadAll(response.Body)
	var refusal pair.Refusal
	if strings.HasPrefix(response.Header.Get("Content-Type"), "application/json") {
		refusal = refusalOf(t, response.StatusCode, string(body))
	}
	return response, refusal
}

// The body of a request that is refused is not waited for: what is not paired sends none, and a client that says that
// it does and does not is no reason to hold the connection.
func TestARequestThatIsRefusedIsNotWaitedForItsBodyByTheGateway(t *testing.T) {
	_, server := serveGateway(t, Options{limits: quick})
	address := server.Listener.Addr().String()
	for _, target := range []string{"/api/tasks", "/gateway/connect", "/gateway/forget", "/nothing"} {
		conn, reader := rawConn(t, address)
		_, _ = fmt.Fprintf(conn, "POST %s HTTP/1.1\r\nHost: x\r\nContent-Length: 100\r\n\r\n", target)
		started := time.Now()
		response, _ := answerWithin(t, conn, reader)
		if response.StatusCode < 400 {
			t.Errorf("%s: got %d", target, response.StatusCode)
		}
		if !response.Close {
			t.Errorf("%s: the connection is not closed with the answer", target)
		}
		if took := time.Since(started); took > 3*time.Second {
			t.Errorf("%s: took %v", target, took)
		}
	}
}

// The body of a request of a browser that is paired has the time that the limits give it, and says so when it does not
// come: the page shows what that was.
func TestTheBodyOfARequestOfAPairedBrowserHasToArriveInTime(t *testing.T) {
	instance := startFakeInstance(t)
	g, server := serveGateway(t, Options{limits: quick})
	b := pairedBrowser(t, g, server)
	pairGateway(t, b, instance.link())
	address := server.Listener.Addr().String()

	conn, reader := rawConn(t, address)
	_, _ = fmt.Fprintf(conn, "POST /api/echo HTTP/1.1\r\nHost: x\r\nCookie: %s=%s\r\nContent-Type: application/json\r\nContent-Length: 100\r\n\r\n{\"a\":", cookieName, b.session)
	response, refusal := answerWithin(t, conn, reader)
	if response.StatusCode != http.StatusRequestTimeout || refusal.Code != pair.CodeRequestTooSlow {
		t.Errorf("got %d %+v", response.StatusCode, refusal)
	}
	if requests := instance.requests("/api/echo"); len(requests) != 0 {
		t.Errorf("the instance was sent a request whose body did not arrive: %+v", requests)
	}
	// A body that comes in time is forwarded.
	conn, reader = rawConn(t, address)
	_, _ = fmt.Fprintf(conn, "POST /api/echo HTTP/1.1\r\nHost: x\r\nCookie: %s=%s\r\nContent-Type: application/json\r\nContent-Length: 7\r\n\r\n{\"a\":1}", cookieName, b.session)
	if response, _ := answerWithin(t, conn, reader); response.StatusCode != http.StatusOK {
		t.Errorf("got %d", response.StatusCode)
	}
}

// A connection that sends no request ends, and the next request of one that had a request waits no longer than that.
func TestAConnectionWithoutARequestIsClosedByTheGateway(t *testing.T) {
	g, err := New(Options{Dir: t.TempDir(), idle: 300 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	ended := make(chan error, 1)
	go func() { ended <- g.Serve(ctx, listener, io.Discard) }()
	t.Cleanup(func() {
		stop()
		if err := <-ended; err != nil {
			t.Errorf("the gateway ended with %v", err)
		}
	})
	conn, err := tls.Dial("tcp", listener.Addr().String(), &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12}) //nolint:gosec // The test looks at when the connection ends, not at whom it is with.
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	reader := bufio.NewReader(conn)
	_, _ = fmt.Fprint(conn, "GET /manifest.webmanifest HTTP/1.1\r\nHost: x\r\n\r\n")
	if response, _ := answerWithin(t, conn, reader); response.StatusCode != http.StatusOK || response.Close {
		t.Fatalf("got %d, closed: %t", response.StatusCode, response.Close)
	}
	// It is kept for the next request, for a while.
	_, _ = fmt.Fprint(conn, "GET /manifest.webmanifest HTTP/1.1\r\nHost: x\r\n\r\n")
	if response, _ := answerWithin(t, conn, reader); response.StatusCode != http.StatusOK {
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
