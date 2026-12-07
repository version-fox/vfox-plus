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

//go:build linux

package gnomesession

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func TestTheSessionIsNotStartedWithoutACommandOrWithoutTheRightToStartIt(t *testing.T) {
	if err := Run(nil); err == nil || !strings.Contains(err.Error(), "Usage: gnome-session") {
		t.Errorf("Run(nil) = %v", err)
	}
	if os.Geteuid() != 0 {
		// Not root and not in the session: the system bus of the container is not this
		// tool's to start, and the message says what to do.
		if err := Run([]string{"true"}); err == nil || !strings.Contains(err.Error(), "takes root") {
			t.Errorf("Run(true) as an ordinary user = %v", err)
		}
	}
}

func TestACommandThatFailsIsReportedWithItsStatus(t *testing.T) {
	if err := exitOf(nil); err != nil {
		t.Errorf("exitOf(nil) = %v", err)
	}
}

// fakeComputer is a machine that does nothing: which of the two parts of the command ran, and with what, is all
// that it keeps. The test must not do to the machine that it runs on what the command does to the one that it is for (it
// takes away /run/systemd/seats, where the login sessions of a machine are kept).
type fakeComputer struct {
	computer
	rootRan, sessionRan []options
}

func newFakeComputer(euid int, container bool) *fakeComputer {
	f := &fakeComputer{}
	f.computer = computer{
		euid:        func() int { return euid },
		inContainer: func() bool { return container },
		asRoot:      func(o options) error { f.rootRan = append(f.rootRan, o); return nil },
		inSession:   func(o options) error { f.sessionRan = append(f.sessionRan, o); return nil },
	}
	return f
}

// Run as root on a machine that is not a container, the command took away /run/systemd/seats and /run/systemd/sessions, where
// systemd-logind keeps the login sessions of a computer: they were no longer tracked until it restarted. It checked that the
// user was root, and nothing else. The part inside the session is no better where it runs: it sets the extensions of the shell
// in the settings of GNOME of the user.
func TestTheSessionIsStartedInAContainerOnly(t *testing.T) {
	for _, c := range []struct {
		name      string
		args      []string
		euid      int
		container bool
		wantRoot  int
		wantInner int
		wantError string
	}{
		{"root in a container", []string{"true"}, 0, true, 1, 0, ""},
		{"root on a machine", []string{"true"}, 0, false, 0, 0, "runs in a container only"},
		{"root on a machine that leaves no mark, and is told so", []string{"--in-container", "true"}, 0, false, 1, 0, ""},
		{"in the session, in a container", []string{"--in-session", "true"}, 1000, true, 0, 1, ""},
		{"in the session, on a machine", []string{"--in-session", "true"}, 1000, false, 0, 0, "runs in a container only"},
		{"in the session, on a machine that is told so", []string{"--in-session", "--in-container", "true"}, 1000, false, 0, 1, ""},
		{"in the session, as root, on a machine", []string{"--in-session", "true"}, 0, false, 0, 0, "runs in a container only"},
		{"a user of a machine, who is not root", []string{"true"}, 1000, false, 0, 0, "takes root"},
		{"a user of a container, who is not root", []string{"true"}, 1000, true, 0, 0, "takes root"},
	} {
		fake := newFakeComputer(c.euid, c.container)
		err := run(c.args, fake.computer)
		if c.wantError == "" && err != nil || c.wantError != "" && (err == nil || !strings.Contains(err.Error(), c.wantError)) {
			t.Errorf("%s: err = %v, want %q", c.name, err, c.wantError)
		}
		if len(fake.rootRan) != c.wantRoot || len(fake.sessionRan) != c.wantInner {
			t.Errorf("%s: the part of root ran %d times and the part in the session %d, want %d and %d", c.name, len(fake.rootRan), len(fake.sessionRan), c.wantRoot, c.wantInner)
		}
	}
}

// The part in the session starts in the same container, which may have none of the marks: it is told what the first part was told.
func TestTheSessionOfAContainerWithoutMarksIsToldSo(t *testing.T) {
	fake := newFakeComputer(0, false)
	if err := run([]string{"--in-container", "--user", "other", "echo", "hi"}, fake.computer); err != nil || len(fake.rootRan) != 1 {
		t.Fatalf("%v, %d", err, len(fake.rootRan))
	}
	inside := inSessionArgs(fake.rootRan[0])
	if !slices.Contains(inside, "--in-container") {
		t.Fatalf("the part in the session gets %q, without --in-container", inside)
	}
	// And it is let in, on a machine that shows no mark, as the first part was.
	again := newFakeComputer(1000, false)
	if err := run(inside[1:], again.computer); err != nil || len(again.sessionRan) != 1 {
		t.Errorf("the part in the session: %v, %d", err, len(again.sessionRan))
	}
	// Without the flag the part in the session does not carry it.
	plain, _ := parseArgs([]string{"echo"})
	if slices.Contains(inSessionArgs(plain), "--in-container") {
		t.Errorf("a command that was not told it is in a container tells so: %q", inSessionArgs(plain))
	}
}

func TestAContainerIsToldByTheFileOfItsRuntimeOrByTheVariable(t *testing.T) {
	for _, c := range []struct {
		name  string
		files []string
		env   map[string]string
		want  bool
	}{
		{"docker", []string{"/.dockerenv"}, nil, true},
		{"podman", []string{"/run/.containerenv"}, nil, true},
		{"systemd-nspawn or lxc", nil, map[string]string{"container": "lxc"}, true},
		{"podman, which does both", []string{"/run/.containerenv"}, map[string]string{"container": "podman"}, true},
		{"a machine", nil, nil, false},
		{"a machine with systemd and the files of a computer", []string{"/run/systemd/seats", "/run/dbus/system_bus_socket"}, nil, false},
		{"a variable that is empty", nil, map[string]string{"container": ""}, false},
		{"another variable", nil, map[string]string{"CONTAINER_HOST": "x", "containers": "y"}, false},
	} {
		got := inContainer(func(name string) bool { return slices.Contains(c.files, name) }, func(name string) string { return c.env[name] })
		if got != c.want {
			t.Errorf("%s: inContainer = %t, want %t", c.name, got, c.want)
		}
	}
}

// The computer of the tests is not the one that the command was written for, and has to say so for itself: what the tests
// above fake, is what the command asks of this one.
func TestTheRealComputerAsksTheSystem(t *testing.T) {
	if thisComputer.euid() != os.Geteuid() {
		t.Errorf("euid = %d", thisComputer.euid())
	}
	_, dockerenv := os.Stat("/.dockerenv")
	_, containerenv := os.Stat("/run/.containerenv")
	want := dockerenv == nil || containerenv == nil || os.Getenv("container") != ""
	if got := thisComputer.inContainer(); got != want {
		t.Errorf("inContainer = %t, want %t", got, want)
	}
}
