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
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"

	core "github.com/version-fox/vfox-plus/mygo/core"
)

// ErrNoCloudflared means that the cloudflared program is nowhere to be found.
var ErrNoCloudflared = errors.New("the tunnel program is missing")

// The ways that a tunnel ends before it has an address. The error of PublishTunnel
// adds what cloudflared said.
var (
	errTunnelStopped = errors.New("the tunnel stopped before it had an address")
	errTunnelSilent  = errors.New("the tunnel did not answer in time")
)

// announcement finds the address that cloudflared announces for the quick tunnel
// that it opened: in the box that it draws around it, or after "Visit it at". An
// address anywhere else is not one of the tunnel: an error names the host of the
// service that makes the tunnels, https://api.trycloudflare.com, which is not
// taken either way.
var announcement = regexp.MustCompile(`(?:\|\s*|Visit it at\s+)https://([a-z0-9-]+)\.trycloudflare\.com(?:\s*\||\s*$)`)

// announcedAddress is the address that a line of the log of cloudflared announces, "" when it announces none.
func announcedAddress(line string) string {
	match := announcement.FindStringSubmatch(line)
	if match == nil || match[1] == "api" {
		return ""
	}
	return "https://" + match[1] + ".trycloudflare.com"
}

// The times of a tunnel: how long cloudflared has to announce its address, and how long its output may
// take to end once it has exited, which a program that it started and left behind could keep open.
var (
	tunnelDeadline = 90 * time.Second
	tunnelDrain    = time.Second
)

// Tunnel is a quick tunnel of Cloudflare in front of the server for other
// devices: a random https address, no account, for as long as it runs, and no
// longer than the application does (core.StartBound).
type Tunnel struct {
	cancel context.CancelFunc
	// announced is closed once cloudflared has announced its address, and done once it has exited.
	announced chan struct{}
	done      chan struct{}

	mu  sync.Mutex
	url string
	// said is the last line of the log of cloudflared that says that something went wrong.
	said string
	// failure is why cloudflared ended, set before done is closed.
	failure error
}

// PublishTunnel starts cloudflared for the port that other devices connect to,
// and waits until it announces the address where it serves it. It fails at once
// when cloudflared exits first, with what cloudflared said.
func PublishTunnel(ctx context.Context, port int) (*Tunnel, error) {
	binary := CloudflaredPath()
	if binary == "" {
		return nil, ErrNoCloudflared
	}
	runCtx, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(runCtx, binary, "tunnel", "--no-autoupdate", //nolint:gosec // The binary is the tunnel program found above.
		"--url", fmt.Sprintf("https://127.0.0.1:%d", port), "--no-tls-verify")
	core.HideConsole(cmd)
	tunnel := &Tunnel{cancel: cancel, announced: make(chan struct{}), done: make(chan struct{})}
	// The address arrives in the log, on the error stream of cloudflared.
	log := &lineWriter{line: tunnel.read}
	cmd.Stderr = log
	cmd.WaitDelay = tunnelDrain
	// The tunnel ends with the application, however that ends: a tunnel that outlives it goes on forwarding its address to
	// 127.0.0.1 and the port, which reaches whichever program listens there next.
	process, err := core.StartBound(cmd)
	if err != nil {
		cancel()
		return nil, err
	}
	go func() {
		err := process.Wait()
		cancel()
		log.flush()
		tunnel.exited(err)
	}()
	timer := time.NewTimer(tunnelDeadline)
	defer timer.Stop()
	select {
	case <-tunnel.announced:
		select {
		case <-tunnel.done:
			// It announced its address and ended at once: there is no tunnel.
			return nil, tunnel.Err()
		default:
			return tunnel, nil
		}
	case <-tunnel.done:
		return nil, tunnel.Err()
	case <-ctx.Done():
		tunnel.Stop()
		return nil, ctx.Err()
	case <-timer.C:
		tunnel.Stop()
		return nil, tunnel.explain(errTunnelSilent)
	}
}

// read takes a line of the log of cloudflared.
func (t *Tunnel) read(line string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if address := announcedAddress(line); address != "" && t.url == "" {
		t.url = address
		close(t.announced)
		return
	}
	if said := complaint(line); said != "" {
		t.said = said
	}
}

// logPrefix is the time and the level that the lines of the log of cloudflared begin with.
var logPrefix = regexp.MustCompile(`^(?:\d{4}-\d{2}-\d{2}T[0-9:.]+(?:Z|[+-]\d{2}:?\d{2})\s+)?(?:(TRC|DBG|INF|WRN|ERR|FTL|PNC)\s+)?`)

// complaint is what a line of the log of cloudflared says of a failure: "" for a blank line and
// for one that only informs or warns, such as INF. The errors of the program that ends have neither
// time nor level.
func complaint(line string) string {
	line = strings.TrimSpace(line)
	match := logPrefix.FindStringSubmatch(line)
	switch match[1] {
	case "TRC", "DBG", "INF", "WRN":
		return ""
	}
	text := strings.TrimSpace(line[len(match[0]):])
	// A line without a level is a complaint only when it says something: a border of a box, such as +----+, is not
	// why the tunnel ended.
	if match[1] == "" && !wordOrDigit.MatchString(text) {
		return ""
	}
	return text
}

// wordOrDigit is a letter or a digit, which a line of text has when it says something.
var wordOrDigit = regexp.MustCompile(`[\p{L}\p{N}]`)

// exited records that cloudflared has ended, with why: what it said, or how it ended.
func (t *Tunnel) exited(err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	status := "exit status 0"
	if err != nil {
		status = err.Error()
	}
	switch {
	case t.url == "" && t.said != "":
		// What it said last, before it ever had an address, is why it ended.
		t.failure = fmt.Errorf("%w: %s", errTunnelStopped, t.said)
	case t.url == "":
		t.failure = fmt.Errorf("%w: %s", errTunnelStopped, status)
	case t.said != "":
		t.failure = fmt.Errorf("cloudflared ended (%s): %s", status, t.said)
	default:
		t.failure = fmt.Errorf("cloudflared ended (%s)", status)
	}
	close(t.done)
}

// explain is err with what cloudflared said last that went wrong, if it said anything.
func (t *Tunnel) explain(err error) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.said == "" {
		return err
	}
	return fmt.Errorf("%w: %s", err, t.said)
}

// Done is closed once cloudflared has exited: the tunnel is gone, and its address with it.
func (t *Tunnel) Done() <-chan struct{} { return t.done }

// Err is why cloudflared exited, nil while it runs.
func (t *Tunnel) Err() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.failure
}

// running reports whether cloudflared runs.
func (t *Tunnel) running() bool {
	select {
	case <-t.done:
		return false
	default:
		return true
	}
}

// URL is the address that the tunnel serves, like https://one-two-three.trycloudflare.com.
func (t *Tunnel) URL() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.url
}

// Stop ends the tunnel, and the public address with it, and waits until cloudflared has exited.
func (t *Tunnel) Stop() {
	if t == nil {
		return
	}
	t.cancel()
	<-t.done
}

// lineWriter hands what is written to it to line, a line at a time. A line longer than maxLine is
// handed over in pieces: a log that has one must not grow the memory without bound.
type lineWriter struct {
	line func(string)
	mu   sync.Mutex
	rest []byte
}

// maxLine is the most of a line of the log that is held.
const maxLine = 64 << 10

// Write implements io.Writer. It never fails, so that cloudflared is never stopped for what it says.
func (w *lineWriter) Write(data []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.rest = append(w.rest, data...)
	for {
		end := bytes.IndexByte(w.rest, '\n')
		if end < 0 {
			if len(w.rest) <= maxLine {
				break
			}
			end = maxLine - 1
		}
		w.line(strings.TrimRight(string(w.rest[:end+1]), "\r\n"))
		w.rest = w.rest[end+1:]
	}
	return len(data), nil
}

// flush hands over what is left of a log that did not end with a new line.
func (w *lineWriter) flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.rest) > 0 {
		w.line(strings.TrimRight(string(w.rest), "\r\n"))
		w.rest = nil
	}
}

// isTunnelAddress reports whether address is one that a quick tunnel serves.
func isTunnelAddress(address string) bool {
	return strings.HasSuffix(strings.TrimRight(address, "/"), ".trycloudflare.com")
}
