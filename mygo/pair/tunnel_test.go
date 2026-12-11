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

package pair

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The address of a quick tunnel arrives in a box of the log of cloudflared.
func TestTheTunnelAddressIsFoundInTheLog(t *testing.T) {
	for _, line := range []string{
		"2026-11-09T12:56:12Z INF |  https://charms-bosnia-participation-belongs.trycloudflare.com  |",
		"INF Your quick Tunnel has been created! Visit it at https://one-two-three.trycloudflare.com",
		`{"level":"info","message":"|  https://one-two-three.trycloudflare.com          |"}`,
	} {
		if got := announcedAddress(line); got == "" || !isTunnelAddress(got) {
			t.Errorf("%q: got %q", line, got)
		}
	}
	for _, line := range []string{
		"INF Requesting new quick Tunnel on trycloudflare.com...",
		"ERR failed to connect to an ideally positioned edge: https://example.com",
		// What cloudflared says when it cannot reach the service that makes quick tunnels (2026.10.7 and 2026.12.0 alike).
		`failed to request quick Tunnel: Post "https://api.trycloudflare.com/tunnel": dial tcp: lookup api.trycloudflare.com: network is unreachable`,
		`2026-12-05T14:44:58Z ERR Error unmarshaling QuickTunnel response: error code: 1015 url="https://api.trycloudflare.com"`,
		"|  https://api.trycloudflare.com  |",
		"INF Visit it at https://api.trycloudflare.com",
		// An address that is announced in no way.
		"INF Registered tunnel connection https://one-two-three.trycloudflare.com/tunnel",
	} {
		if got := announcedAddress(line); got != "" {
			t.Errorf("%q has no tunnel address, got %q", line, got)
		}
	}
	if !isTunnelAddress("https://a-b-c.trycloudflare.com/") {
		t.Error("a trailing slash is still a tunnel address")
	}
	if isTunnelAddress("https://example.com") {
		t.Error("another host is no tunnel")
	}
}

// What cloudflared says of a failure is a line that neither informs nor warns, without its time and level.
func TestTheComplaintsOfCloudflaredAreItsErrors(t *testing.T) {
	for line, want := range map[string]string{
		"2026-12-05T14:44:58Z INF Requesting new quick Tunnel on trycloudflare.com...": "",
		"2026-12-05T14:44:58Z WRN The user running cloudflared process has a GID":      "",
		"INF Starting metrics server": "",
		"   ":                         "",
		"2026-12-05T14:44:58Z ERR Error unmarshaling QuickTunnel response: error code: 1015":                  "Error unmarshaling QuickTunnel response: error code: 1015",
		"2026-12-05T14:44:58+08:00 ERR no route":                                                              "no route",
		`failed to request quick Tunnel: Post "https://api.trycloudflare.com/tunnel": network is unreachable`: `failed to request quick Tunnel: Post "https://api.trycloudflare.com/tunnel": network is unreachable`,
	} {
		if got := complaint(line); got != want {
			t.Errorf("%q: got %q, want %q", line, got, want)
		}
	}
}

// The environment may name the tunnel program; without one, the program is
// found beside the application, in the cache or on the PATH.
func TestTheTunnelProgramIsFound(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cloudflared")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil { //nolint:gosec // A stand-in program is executable.
		t.Fatal(err)
	}
	t.Setenv("VFOX_PLUS_CLOUDFLARED", path)
	t.Setenv("VFOX_PLUS_CLOUDFLARED_CACHE", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	if got := CloudflaredPath(); got != path {
		t.Errorf("got %q, want %q", got, path)
	}
	t.Setenv("VFOX_PLUS_CLOUDFLARED", filepath.Join(dir, "missing"))
	if got := CloudflaredPath(); got != "" {
		t.Errorf("a missing program is not found, got %q", got)
	}
}

// standIn makes a script that stands in for cloudflared.
func standIn(t *testing.T, script string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for cloudflared is a shell script")
	}
	path := filepath.Join(t.TempDir(), "cloudflared")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o700); err != nil { //nolint:gosec // A stand-in program is executable.
		t.Fatal(err)
	}
	t.Setenv("VFOX_PLUS_CLOUDFLARED", path)
}

// A cloudflared that cannot reach Cloudflare names its API host in the line that says so, and exits: that is a failure,
// which publishing says at once, with that line.
func TestATunnelThatFailsSaysWhatCloudflaredSaidAndPublishesNothing(t *testing.T) {
	said := `failed to request quick Tunnel: Post "https://api.trycloudflare.com/tunnel": dial tcp: network is unreachable`
	standIn(t, `echo "2026-12-05T14:44:58Z INF Requesting new quick Tunnel on trycloudflare.com..." >&2
echo '`+said+`' >&2
exit 1
`)
	started := time.Now()
	tunnel, err := PublishTunnel(context.Background(), 8369)
	if err == nil {
		tunnel.Stop()
		t.Fatalf("published at %q", tunnel.URL())
	}
	if !errors.Is(err, errTunnelStopped) || !strings.HasSuffix(err.Error(), said) {
		t.Errorf("the error is what cloudflared said: %v", err)
	}
	if took := time.Since(started); took > 30*time.Second {
		t.Errorf("an exit is noticed at once, not after the time that cloudflared has: %v", took)
	}
}

func TestATunnelThatExitsWithoutAWordSaysItsExitStatus(t *testing.T) {
	standIn(t, "echo '2026-12-05T14:44:58Z INF Starting' >&2\nexit 3\n")
	_, err := PublishTunnel(context.Background(), 8369)
	if err == nil || !strings.Contains(err.Error(), "exit status 3") {
		t.Errorf("got %v", err)
	}
}

// A tunnel that has an address and ends on its own is known to have ended, and why; a program that cloudflared left
// behind, which keeps its output open, holds that up no longer than a moment.
func TestATunnelThatEndsIsKnownToHaveEnded(t *testing.T) {
	standIn(t, `echo "INF |  https://one-two-three.trycloudflare.com  |" >&2
sleep 0.3
echo "ERR connection to the edge lost" >&2
sleep 30 &
exit 1
`)
	previous := tunnelDrain
	tunnelDrain = 100 * time.Millisecond
	t.Cleanup(func() { tunnelDrain = previous })
	tunnel, err := PublishTunnel(context.Background(), 8369)
	if err != nil {
		t.Fatal(err)
	}
	defer tunnel.Stop()
	if tunnel.URL() != "https://one-two-three.trycloudflare.com" {
		t.Errorf("got %q", tunnel.URL())
	}
	select {
	case <-tunnel.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("the end of cloudflared was not noticed")
	}
	if tunnel.running() {
		t.Error("a tunnel that ended does not run")
	}
	if err := tunnel.Err(); err == nil || !strings.Contains(err.Error(), "connection to the edge lost") {
		t.Errorf("why it ended is what cloudflared said: %v", err)
	}
	tunnel.Stop() // Stopping a tunnel that ended changes nothing.
}

func TestATunnelThatEndsAtOnceAfterItsAddressIsNone(t *testing.T) {
	standIn(t, `echo "|  https://one-two-three.trycloudflare.com  |" >&2
exit 1
`)
	// The announcement and the exit race: either way, no tunnel that ended is handed out as one that runs.
	for range 20 {
		tunnel, err := PublishTunnel(context.Background(), 8369)
		if err != nil {
			continue
		}
		select {
		case <-tunnel.Done():
		case <-time.After(10 * time.Second):
			t.Fatal("the end of cloudflared was not noticed")
		}
		tunnel.Stop()
	}
}

func TestATunnelThatSaysNothingInTimeIsStopped(t *testing.T) {
	standIn(t, "echo 'ERR still trying' >&2\nexec sleep 30\n")
	previous := tunnelDeadline
	tunnelDeadline = 500 * time.Millisecond
	t.Cleanup(func() { tunnelDeadline = previous })
	started := time.Now()
	_, err := PublishTunnel(context.Background(), 8369)
	if !errors.Is(err, errTunnelSilent) || !strings.HasSuffix(err.Error(), "still trying") {
		t.Errorf("got %v", err)
	}
	if took := time.Since(started); took > 10*time.Second {
		t.Errorf("took %v", took)
	}
}

func TestPublishingStopsWithItsContext(t *testing.T) {
	standIn(t, "exec sleep 30\n")
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if _, err := PublishTunnel(ctx, 8369); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("got %v", err)
	}
}

func TestThereIsNoTunnelWithoutCloudflared(t *testing.T) {
	t.Setenv("VFOX_PLUS_CLOUDFLARED", filepath.Join(t.TempDir(), "missing"))
	t.Setenv("VFOX_PLUS_CLOUDFLARED_CACHE", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	if _, err := PublishTunnel(context.Background(), 8369); !errors.Is(err, ErrNoCloudflared) {
		t.Errorf("got %v", err)
	}
	var none *Tunnel
	none.Stop() // A tunnel that there is not is stopped.
}

// The log of cloudflared is read line by line, a line that is longer than is held in pieces.
func TestTheLogOfCloudflaredIsReadLineByLine(t *testing.T) {
	var lines []string
	writer := &lineWriter{line: func(line string) { lines = append(lines, line) }}
	for _, chunk := range []string{"one\r\ntw", "o\n", strings.Repeat("x", maxLine+10), "\nlast"} {
		if n, err := writer.Write([]byte(chunk)); err != nil || n != len(chunk) {
			t.Fatalf("%d, %v", n, err)
		}
	}
	writer.flush()
	writer.flush()
	var got []string
	for _, line := range lines {
		if strings.HasPrefix(line, "x") {
			line = "x*" + strconv.Itoa(len(line))
		}
		got = append(got, line)
	}
	want := "one|two|x*" + strconv.Itoa(maxLine) + "|x*10|last"
	if strings.Join(got, "|") != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
