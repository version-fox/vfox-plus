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

package pair_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/pair"
)

// tunnelRole is set in the environment of the process that the tests below start, which is the binary of the tests again,
// to make it the application that publishes a tunnel.
const tunnelRole = "VFOX_PLUS_TEST_TUNNEL_ROLE"

// TestTunnelHelperProcess is no test: it is what the application of the tests below runs. It publishes a tunnel, says so, and
// runs until the test kills it, which gives it no chance to end the tunnel.
func TestTunnelHelperProcess(t *testing.T) {
	if os.Getenv(tunnelRole) != "application" {
		return
	}
	tunnel, err := pair.PublishTunnel(context.Background(), 8369)
	if err != nil {
		fmt.Println("error", err)
		os.Exit(2)
	}
	fmt.Println("published", tunnel.URL())
	<-tunnel.Done()
	os.Exit(0)
}

// The tunnel program ends when the application that published the tunnel is killed, which leaves the application no chance to
// end it: the address of the tunnel then forwards to 127.0.0.1 and the port, which reaches whichever program listens there next.
// The program holds the end of a pipe that writes, which the test hands to the application, and which the program inherits
// from it; the test reads the other end, which ends once no process has the first, so that it needs no process number, and
// the zombie that a process is until it is reaped does not stand for one that runs.
func TestATunnelEndsWhenTheApplicationThatPublishedItIsKilled(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skipf("%s has no way to end a process with the one that started it", runtime.GOOS)
	}
	standIn(t, "echo ready >&3\necho '|  https://one-two-three.trycloudflare.com  |' >&2\nexec sleep 120\n")
	alive, handed, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = alive.Close() }()
	cmd := exec.Command(os.Args[0], "-test.run=^TestTunnelHelperProcess$") //nolint:gosec // G204: the binary of the test itself.
	cmd.Env = append(os.Environ(), tunnelRole+"=application")
	cmd.ExtraFiles = []*os.File{handed}
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	// Only the application, and the program that it starts, have the end that writes now.
	_ = handed.Close()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})

	// The program says that it has the pipe, which it would not do without, and the application that it published the tunnel.
	reader := bufio.NewReader(alive)
	said := make(chan string, 2)
	go func() {
		line, _ := reader.ReadString('\n')
		said <- strings.TrimSpace(line)
		line, _ = bufio.NewReader(output).ReadString('\n')
		said <- strings.TrimSpace(line)
	}()
	for _, want := range []string{"ready", "published https://one-two-three.trycloudflare.com"} {
		select {
		case got := <-said:
			if got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
		case <-time.After(20 * time.Second):
			t.Fatalf("no %q from the program and the application", want)
		}
	}

	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, reader)
		close(ended)
	}()
	select {
	case <-ended:
	case <-time.After(20 * time.Second):
		t.Fatal("the tunnel program runs still, with the application that published the tunnel gone")
	}
}

// Closing the server for other devices, which quitting does, ends the tunnel program, and it is gone when Close returns.
func TestClosingTheHostEndsTheTunnelProgram(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pid")
	standIn(t, "echo $$ > "+pidFile+"\necho '|  https://one-two-three.trycloudflare.com  |' >&2\nexec sleep 120\n")
	f, _, _ := remoteHost(t)
	if _, err := f.host.Publish(); err != nil {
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
	if err := syscall.Kill(pid, 0); err != nil {
		t.Fatalf("the tunnel program does not run before the host is closed: %v", err)
	}
	f.host.Close()
	if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
		t.Errorf("the tunnel program %d runs after the host was closed: %v", pid, err)
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
}
