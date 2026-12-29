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

// Package display starts a virtual display with a session bus and
// smoke-tests a graphical application on it: the display the sandbox tasks
// and the `vfxtool smoke-test` command run their GUI checks on.
package display

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/interrupt"
)

const (
	// DefaultScreen is the -screen argument of Xvfb.
	DefaultScreen = "1280x800x24"
	// DefaultTimeout is how long SmokeTest waits before checking the application.
	DefaultTimeout = 15 * time.Second
	// displayFD is the file descriptor that Xvfb is given to say that it listens: the first of the extra files
	// of a command is the descriptor 3.
	displayFD = 3
	// headLimit is how much of what Xvfb printed is kept, to say why it ended.
	headLimit = 4096
	// firstDisplay is the display that the search starts at, as it is for xvfb-run: above the displays of
	// desktops and of whoever starts a server by hand.
	firstDisplay = 99
	// startAttempts is how many displays Start tries to start Xvfb on, and searchLimit how many numbers it looks at.
	startAttempts = 10
	searchLimit   = 1000
)

// How long Xvfb may take to listen, and how long a process that was asked to end has before it is killed.
// They are variables so that tests need not wait.
var (
	listenTimeout = 30 * time.Second
	stopGrace     = 5 * time.Second
)

// Where an X server leaves its lock and its socket. They are the same on every system, and variables so that tests
// can look elsewhere.
var (
	lockDir   = "/tmp"
	socketDir = "/tmp/.X11-unix"
)

// Display is a virtual display with a session bus.
type Display struct {
	// Name is the DISPLAY value, e.g. ":99".
	Name string
	// BusAddress is DBUS_SESSION_BUS_ADDRESS.
	BusAddress string

	server *server
	// busPID is the bus daemon that dbus-launch left running: it is not a child of this process, so only its
	// number is known. 0 when there is none.
	busPID   int
	stopOnce sync.Once
}

// Environ exposes the display to a child process.
func (d *Display) Environ() []string {
	return []string{"DISPLAY=" + d.Name, "DBUS_SESSION_BUS_ADDRESS=" + d.BusAddress}
}

// Stop ends everything that Start started: the bus daemon, which dbus-launch leaves running when it
// returns, and the display. A nil display is a no-op, and so is a second Stop.
func (d *Display) Stop() {
	if d == nil {
		return
	}
	d.stopOnce.Do(func() {
		if d.busPID > 1 {
			endProcess(d.busPID)
		}
		if d.server != nil {
			d.server.end()
		}
	})
}

// endProcess asks a process to end, and does not wait for it: the bus daemon is nobody's child here, so
// there is no status to read, and whoever adopted it reaps it.
func endProcess(pid int) {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return
	}
	if err := proc.Signal(syscall.SIGTERM); err != nil && !errors.Is(err, os.ErrProcessDone) {
		// A system that has no such signal (Windows) is left with the one that it has.
		_ = proc.Kill()
	}
}

// Start starts Xvfb and a session bus. Xvfb is started on the first display that is free, as `xvfb-run -a` does:
// from :99 up, over the displays whose lock or socket is there, and on to the next one when a server ends before it
// listens, which is what one does that finds its display taken. It is started once, and Start waits until it says that
// it listens, not for a time that a slow machine can overrun. launchBus runs `dbus-launch --sh-syntax` and returns its
// output; nil runs it directly. Callers that need another user pass a launcher that switches to it.
//
// A Start that fails has stopped what it started, whatever step it failed at; after one that succeeds, Stop does.
func Start(screen string, launchBus func() ([]byte, error)) (*Display, error) {
	if screen == "" {
		screen = DefaultScreen
	}
	if launchBus == nil {
		launchBus = func() ([]byte, error) {
			command := exec.Command("dbus-launch", "--sh-syntax")
			// A Ctrl-C does not end it: it leaves the daemon running, and only what it prints says which that is.
			interrupt.Shield(command)
			return command.Output()
		}
	}
	running, name, err := startServer(screen)
	if err != nil {
		return nil, err
	}
	d := &Display{Name: name, server: running}
	out, err := launchBus()
	if err != nil {
		d.Stop()
		return nil, fmt.Errorf("dbus-launch: %w", err)
	}
	// The daemon is read first: output that has no address is no use, and still has a daemon to stop.
	d.busPID = parseBusPID(out)
	d.BusAddress = parseBusAddress(out)
	if d.BusAddress == "" {
		d.Stop()
		return nil, errors.New("dbus-launch printed no DBUS_SESSION_BUS_ADDRESS")
	}
	return d, nil
}

// taken says whether a display looks used: an X server that runs leaves its lock, `.X99-lock`, and its socket, `X99`.
// What it cannot see, another server on the display answers when Xvfb starts on it: the sockets are taken.
func taken(number int) bool {
	for _, path := range []string{
		filepath.Join(lockDir, fmt.Sprintf(".X%d-lock", number)),
		filepath.Join(socketDir, fmt.Sprintf("X%d", number)),
	} {
		if _, err := os.Lstat(path); err == nil {
			return true
		}
	}
	return false
}

// errEnded is what an Xvfb that ended before it listened is: the display is taken, or Xvfb cannot start.
var errEnded = errors.New("the server Xvfb ended before it listened")

// startServer starts Xvfb on the first free display, and says which that is.
func startServer(screen string) (*server, string, error) {
	var last error
	for number, tries := firstDisplay, 0; tries < startAttempts && number < firstDisplay+searchLimit; number++ {
		if taken(number) {
			continue
		}
		tries++
		running, name, err := startOn(number, screen)
		if err == nil {
			return running, name, nil
		}
		if !errors.Is(err, errEnded) {
			return nil, "", err
		}
		last = err
	}
	if last == nil {
		return nil, "", fmt.Errorf("none of the %d displays from :%d up is free", searchLimit, firstDisplay)
	}
	// Ten ends in a row are not ten displays that are taken.
	return nil, "", fmt.Errorf("the server Xvfb did not start on any of %d displays; the last: %w", startAttempts, last)
}

// server is an Xvfb that was started.
type server struct {
	process *os.Process
	// exited is closed, and exit says how it ended, once it has ended and been reaped.
	exited chan struct{}
	exit   error
	output head
}

// startOn starts Xvfb on a display and waits until it listens. Xvfb says so by writing the number of its display to
// the descriptor of -displayfd, once it accepts connections: then the display is there, with no wait for a time that
// might be too short, and the name that it says is the one to use. A server that ends before that, or says nothing
// within listenTimeout, is an error, and is not left running.
func startOn(number int, screen string) (*server, string, error) {
	reader, writer, err := os.Pipe()
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = reader.Close() }()
	s := &server{exited: make(chan struct{})}
	xvfb := exec.Command("Xvfb", ":"+strconv.Itoa(number), "-displayfd", strconv.Itoa(displayFD), "-nolisten", "tcp", "-screen", "0", screen) //nolint:gosec // The tool of the system, with arguments of this program.
	xvfb.ExtraFiles = []*os.File{writer}
	xvfb.Stdout, xvfb.Stderr = &s.output, &s.output
	// A helper of Xvfb that keeps the pipes of its output open must not keep Wait from returning.
	xvfb.WaitDelay = time.Second
	err = xvfb.Start()
	// From here on only Xvfb holds the end that writes, so the end that reads sees the end of the file when
	// Xvfb ends.
	_ = writer.Close()
	if err != nil {
		return nil, "", fmt.Errorf("start Xvfb: %w", err)
	}
	s.process = xvfb.Process
	go func() {
		s.exit = xvfb.Wait()
		close(s.exited)
	}()
	name, err := s.listening(reader)
	if err != nil {
		s.end()
		return nil, "", err
	}
	return s, name, nil
}

// listening reads what Xvfb says when it listens: the number of its display.
func (s *server) listening(reader io.Reader) (string, error) {
	type line struct {
		text string
		err  error
	}
	said := make(chan line, 1)
	go func() {
		text, err := bufio.NewReader(reader).ReadString('\n')
		said <- line{text, err}
	}()
	timeout := time.NewTimer(listenTimeout)
	defer timeout.Stop()
	select {
	case got := <-said:
		if got.err != nil {
			return "", s.ended()
		}
		number, err := strconv.Atoi(strings.TrimSpace(got.text))
		if err != nil || number < 0 {
			return "", fmt.Errorf("the server Xvfb said %q where it should say the number of its display", strings.TrimSpace(got.text))
		}
		return ":" + strconv.Itoa(number), nil
	case <-s.exited:
		return "", s.ended()
	case <-timeout.C:
		return "", fmt.Errorf("the server Xvfb did not say that it listens within %v%s", listenTimeout, s.printed())
	}
}

// ended is the error of an Xvfb that ended before it said that it listens: how it ended, and what it printed.
func (s *server) ended() error {
	// The end of the pipe can come before Wait has returned.
	select {
	case <-s.exited:
		how := "with the status 0"
		if s.exit != nil {
			how = s.exit.Error()
		}
		return fmt.Errorf("%w (%s)%s", errEnded, how, s.printed())
	case <-time.After(time.Second):
		return fmt.Errorf("%w: it closed its display descriptor%s", errEnded, s.printed())
	}
}

// printed is what Xvfb printed, ready to follow a sentence, or nothing if it printed nothing.
func (s *server) printed() string {
	if text := s.output.String(); text != "" {
		return "; it printed:\n" + text
	}
	return ""
}

// end ends Xvfb as a person ends it, with SIGTERM, which lets it remove its sockets, and waits for it. One that does
// not end within the grace is killed.
func (s *server) end() {
	if err := s.process.Signal(syscall.SIGTERM); err != nil && !errors.Is(err, os.ErrProcessDone) {
		_ = s.process.Kill()
	}
	select {
	case <-s.exited:
	case <-time.After(stopGrace):
		_ = s.process.Kill()
		<-s.exited
	}
}

// head keeps the first part of what a process prints, where it says why it ended.
type head struct {
	mu   sync.Mutex
	data []byte
}

func (h *head) Write(p []byte) (int, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if room := headLimit - len(h.data); room > 0 {
		h.data = append(h.data, p[:min(room, len(p))]...)
	}
	return len(p), nil
}

func (h *head) String() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return strings.TrimSpace(string(h.data))
}

var busAssignment = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)=(.*);$`)

// busVariable reads a variable from the output of `dbus-launch --sh-syntax` (`VAR='value'; export VAR;` per
// line), without the quotes.
func busVariable(out []byte, name string) (string, bool) {
	for _, line := range strings.Split(string(out), "\n") {
		m := busAssignment.FindStringSubmatch(line)
		if m == nil || m[1] != name {
			continue
		}
		value := m[2]
		if strings.HasPrefix(value, "'") && strings.HasSuffix(value, "'") && len(value) >= 2 {
			value = value[1 : len(value)-1]
		}
		return value, true
	}
	return "", false
}

// parseBusAddress reads DBUS_SESSION_BUS_ADDRESS from the output of `dbus-launch --sh-syntax`.
func parseBusAddress(out []byte) string {
	address, _ := busVariable(out, "DBUS_SESSION_BUS_ADDRESS")
	return address
}

// parseBusPID reads DBUS_SESSION_BUS_PID, the bus daemon that has to be stopped, from the output of
// `dbus-launch --sh-syntax`. It is 0 when the output has none or has something that is no process of its own:
// a signal to 1 or to a number below it would reach the init process or a whole group of processes.
func parseBusPID(out []byte) int {
	value, ok := busVariable(out, "DBUS_SESSION_BUS_PID")
	if !ok {
		return 0
	}
	pid, err := strconv.Atoi(value)
	if err != nil || pid <= 1 {
		return 0
	}
	return pid
}

// Options configures SmokeTest.
type Options struct {
	// Screen is the -screen argument of Xvfb; empty means DefaultScreen.
	Screen string
	// Timeout is how long the application may take to stay up;
	// non-positive means DefaultTimeout.
	Timeout time.Duration
	// LogPath collects the output of the application; empty discards it.
	// The content is printed when the application exits early.
	LogPath string
	// Prefix runs before the executable, for example a user switch:
	// {"runuser", "-u", "tester", "--", "env", "HOME=/home/tester"}.
	Prefix []string
	// Args are passed to the executable.
	Args []string
	// ExtraEnv adds VAR=value entries to the environment of the application.
	ExtraEnv []string
	// LaunchBus runs `dbus-launch --sh-syntax`; nil runs it directly.
	LaunchBus func() ([]byte, error)
}

// SmokeTest starts the application on a virtual display and checks that it
// still runs after the timeout. An application that already exited fails the
// test, including one that crashed immediately: the exit is observed through
// Wait, because a `kill -0` probe alone cannot tell a live process from an
// unreaped zombie.
//
// A SIGINT or a SIGTERM ends the application and stops the display, with its
// bus daemon, before it ends the process (see package interrupt).
func SmokeTest(executable string, opt Options) error {
	if opt.Screen == "" {
		opt.Screen = DefaultScreen
	}
	if opt.Timeout <= 0 {
		opt.Timeout = DefaultTimeout
	}
	return interrupt.Guard("smoke-test", func(steps *interrupt.Cleanups) (err error) {
		var d *Display
		if err := steps.Make(func() (func(), error) {
			var err error
			if d, err = Start(opt.Screen, opt.LaunchBus); err != nil {
				return nil, err
			}
			return d.Stop, nil
		}); err != nil {
			return err
		}
		log, err := logWriter(opt.LogPath)
		if err != nil {
			return err
		}
		defer func() {
			if cerr := log.Close(); cerr != nil && err == nil {
				err = fmt.Errorf("close the log: %w", cerr)
			}
		}()
		argv := append(append([]string{}, opt.Prefix...), executable)
		argv = append(argv, opt.Args...)
		cmd := exec.Command(argv[0], argv[1:]...) //nolint:gosec // Running the application that was named is what the smoke test is for.
		cmd.Env = append(os.Environ(), append(d.Environ(), opt.ExtraEnv...)...)
		cmd.Stdout = log
		cmd.Stderr = log
		// done gets the exit of the application, and reaped is closed once it has been reaped.
		done, reaped := make(chan int, 1), make(chan struct{})
		if err := steps.Make(func() (func(), error) {
			if err := cmd.Start(); err != nil {
				return nil, err
			}
			go func() {
				done <- exitCode(cmd.Wait())
				close(reaped)
			}()
			return func() {
				_ = cmd.Process.Kill()
				<-reaped
			}, nil
		}); err != nil {
			return err
		}
		select {
		case code := <-done:
			dumpLog(opt.LogPath)
			return fmt.Errorf("vfox+ exited during startup (exit status %d)", code)
		case <-time.After(opt.Timeout):
		}
		_ = cmd.Process.Kill()
		<-done // Reap the killed process.
		fmt.Println("vfox+ started: " + executable)
		return nil
	})
}

// dumpLog prints a collected application log for a failed smoke test.
func dumpLog(path string) {
	if path == "" {
		return
	}
	if data, err := os.ReadFile(path); err == nil {
		fmt.Fprint(os.Stderr, string(data))
	}
}

// exitCode maps the result of Wait to an exit code. A process killed by a
// signal has a negative status, which is a failure like any other non-zero
// code.
func exitCode(err error) int {
	if err == nil {
		return 0
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if status, ok := exit.Sys().(syscall.WaitStatus); ok {
			if status.Signaled() {
				return -int(status.Signal())
			}
			return status.ExitStatus()
		}
	}
	return 1
}

func logWriter(path string) (io.WriteCloser, error) {
	if path == "" {
		return discardCloser{}, nil
	}
	return os.Create(path)
}

// discardCloser is io.Discard with a no-op Close, for runs without --log.
type discardCloser struct{}

func (discardCloser) Write(p []byte) (int, error) { return len(p), nil }
func (discardCloser) Close() error                { return nil }
