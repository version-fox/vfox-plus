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

//go:build unix

package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

// Quitting ends the server for other devices, and the tunnel program that publishes it, as it ends the rest. Run does not
// reach what it deferred when the window fails and it calls os.Exit, nor does the application when the system ends the
// session of the user as soon as the listeners of the quit return: what has to stop with the application is stopped there, in
// shutDown, which both run, and the tunnel is no longer left forwarding its address to whichever program listens on the port next.
func TestQuittingEndsTheServerForOtherDevicesAndTheTunnelProgram(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pid")
	program := filepath.Join(t.TempDir(), "cloudflared")
	script := "#!/bin/sh\necho $$ > " + pidFile + "\necho '|  https://one-two-three.trycloudflare.com  |' >&2\nexec sleep 120\n"
	if err := os.WriteFile(program, []byte(script), 0o700); err != nil { //nolint:gosec // A stand-in program is executable.
		t.Fatal(err)
	}
	t.Setenv("VFOX_PLUS_CLOUDFLARED", program)
	ta, _ := servingApp(t)
	if _, err := ta.web.Publish(); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(pidFile) //nolint:gosec // The file that the stand-in of the test wrote.
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(content)))
	if err != nil {
		t.Fatalf("%q: %v", content, err)
	}
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	if status := ta.web.Status(); !status.Remote || status.TunnelURL == "" {
		t.Fatalf("the server and its tunnel run before the application quits: %+v", status)
	}

	ta.app.shutDown()

	if status := ta.web.Status(); status.Remote || status.TunnelURL != "" {
		t.Errorf("nothing serves other devices once the application has quit: %+v", status)
	}
	if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
		t.Errorf("the tunnel program %d runs after the application has quit: %v", pid, err)
	}
}
