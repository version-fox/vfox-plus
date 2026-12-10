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

package gatewaycheck

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/interrupt"
)

// A gateway is run as its users run it: as a container of the Docker image, with a volume for what it
// remembers, or as the program itself. Either way it listens on port 8080 of its own, takes no arguments,
// prints how to pair a browser with it, and stops when it is asked to, the way docker stop asks it.

// gateway is a gateway that runs.
type gateway interface {
	// address is where a browser on this computer reaches it, host and port.
	address() string
	// output is what it has printed so far.
	output() string
	// stop asks it to stop as docker stop does, waits, and says how it ended and how long that took.
	stop() (took time.Duration, err error)
}

// program starts gateways that remember in the same place, so that one that is started again is paired still.
type program interface {
	start() (gateway, error)
	// hosts are the hosts at which a gateway may reach the application on this computer, the likeliest first:
	// addresses are the ones that the application names.
	hosts(addresses []string) []string
	// cleanup removes what the program made and what of it still runs: the gateways that were not stopped, the
	// volume. It may come from another goroutine than the one that starts the gateways, as it does when the run is
	// interrupted; a start that it meets is waited for, and no gateway is started after it.
	cleanup()
}

// warnings is where a cleanup says what it could not remove.
var warnings io.Writer = os.Stderr

// errEnding is the start of a gateway after the cleanup of its program.
var errEnding = errors.New("the run is ending: no gateway is started any more")

// bannerLink and bannerFingerprint find in what the gateway prints the link that pairs a browser and the
// fingerprint of its certificate.
var (
	bannerLink        = regexp.MustCompile(`https://localhost:\d+(/auth/connect/\S+)`)
	bannerFingerprint = regexp.MustCompile(`(?m)^  ((?:[0-9A-F]{2}:){31}[0-9A-F]{2})\s*$`)
)

// parseBanner takes the pairing path and the fingerprint out of what the gateway printed.
func parseBanner(text string) (path, fingerprint string, err error) {
	link := bannerLink.FindStringSubmatch(text)
	if link == nil {
		return "", "", errors.New("no pairing link in what the gateway printed")
	}
	found := bannerFingerprint.FindStringSubmatch(text)
	if found == nil {
		return "", "", errors.New("no fingerprint in what the gateway printed")
	}
	return link[1], found[1], nil
}

// waitForBanner waits until the gateway has printed how to pair a browser with it.
func waitForBanner(g gateway, timeout time.Duration) (path, fingerprint string, err error) {
	deadline := time.Now().Add(timeout)
	for {
		if path, fingerprint, err := parseBanner(g.output()); err == nil {
			return path, fingerprint, nil
		}
		if time.Now().After(deadline) {
			return "", "", fmt.Errorf("the gateway printed no link to pair a browser with in %v; it printed:\n%s", timeout, strings.TrimSpace(g.output()))
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// ---- the Docker image

// image is a gateway that runs as a container of an image, with a volume of its own.
type image struct {
	name   string
	volume string

	// mu keeps a start and a cleanup apart: a cleanup that comes while a container starts waits for it, and removes
	// that container too.
	mu         sync.Mutex
	made       bool                // whether the volume has been made
	containers map[*container]bool // the containers that were started and not stopped
	runs       int                 // how many containers were run, for their names
	closed     bool                // whether the cleanup has run
}

func newImage(name string) *image {
	return &image{name: name, volume: fmt.Sprintf("vfox-plus-gateway-check-%d", os.Getpid())}
}

// volumeGrace is how long the cleanup waits for the volume to be free. Docker removes a container that runs with --rm
// a moment after it has stopped (Docker 29 took about half a second), and refuses to remove a volume that a
// container still uses. It is a variable so that tests need not wait.
var volumeGrace = 30 * time.Second

// hostGateway is a name that a container gets for the computer it runs on (docker run --add-host).
const hostGateway = "host.docker.internal"

// slirpHost is how the container of a Docker without privileges reaches the computer: slirp4netns names the
// loopback interface of the computer so.
const slirpHost = "10.0.2.2"

// hosts are the addresses that the application names (the computer is reached through the network of the
// container as any computer on it), and the names that a container has for the computer it runs on.
func (*image) hosts(addresses []string) []string {
	return append(append([]string{}, addresses...), hostGateway, slirpHost)
}

// dockerCommand is a command of Docker. A Ctrl-C does not end it: what it makes, the interrupted run removes once it
// has ended, and would not find where the client ended before it said what it had made.
func dockerCommand(ctx context.Context, args ...string) *exec.Cmd {
	command := exec.CommandContext(ctx, "docker", args...) //nolint:gosec // The tool of the system, with arguments of this program.
	interrupt.Shield(command)
	return command
}

// docker runs the Docker command and returns what it printed, and for the logs of a container what it
// printed on both of its outputs: a container keeps them apart.
func docker(ctx context.Context, args ...string) (stdout, stderr string, err error) {
	command := dockerCommand(ctx, args...)
	var out, errOut bytes.Buffer
	command.Stdout, command.Stderr = &out, &errOut
	if err := command.Run(); err != nil {
		return out.String(), errOut.String(), fmt.Errorf("docker %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(errOut.String()))
	}
	return out.String(), errOut.String(), nil
}

// dockerLater starts a Docker command, and returns what waits for it to end and gives what it printed. The command is
// waited for once, also when ctx ended it.
func dockerLater(ctx context.Context, args ...string) (wait func() (string, error)) {
	command := dockerCommand(ctx, args...)
	var out, errOut bytes.Buffer
	command.Stdout, command.Stderr = &out, &errOut
	if err := command.Start(); err != nil {
		return func() (string, error) { return "", fmt.Errorf("docker %s: %w", strings.Join(args, " "), err) }
	}
	return func() (string, error) {
		if err := command.Wait(); err != nil {
			return out.String(), fmt.Errorf("docker %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(errOut.String()))
		}
		return out.String(), nil
	}
}

func (i *image) start() (gateway, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.closed {
		return nil, errEnding
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if !i.made {
		if _, _, err := docker(ctx, "volume", "create", i.volume); err != nil {
			// Docker may have made it all the same.
			_, _, _ = docker(context.Background(), "volume", "rm", "--force", i.volume)
			return nil, err
		}
		i.made = true
	}
	// --rm: Docker removes the container once it has stopped, also when nothing is left of this run to remove it. The
	// name is how a container that Docker made, but did not say the ID of, is removed.
	i.runs++
	name := fmt.Sprintf("%s-%d", i.volume, i.runs)
	id, _, err := docker(ctx, "run", "--detach", "--rm", "--name", name, "--publish", "127.0.0.1::8080",
		"--add-host", hostGateway+":host-gateway", "--volume", i.volume+":/home/vfoxplus/.config/vfox-plus-gateway", i.name)
	if err != nil {
		_, _, _ = docker(context.Background(), "rm", "--force", name)
		return nil, err
	}
	c := &container{id: strings.TrimSpace(id), image: i}
	published, _, err := docker(ctx, "port", c.id, "8080/tcp")
	if err != nil {
		c.remove()
		return nil, err
	}
	// "127.0.0.1:49153", and a line for each family of addresses that it is published on.
	line, _, _ := strings.Cut(strings.TrimSpace(published), "\n")
	_, port, err := net.SplitHostPort(strings.TrimSpace(line))
	if err != nil {
		c.remove()
		return nil, fmt.Errorf("the port of the container (%q): %w", published, err)
	}
	c.host = net.JoinHostPort("127.0.0.1", port)
	if i.containers == nil {
		i.containers = map[*container]bool{}
	}
	i.containers[c] = true
	return c, nil
}

// cleanup removes the containers that were not stopped, and then the volume.
func (i *image) cleanup() {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.closed = true
	for c := range i.containers {
		c.remove()
	}
	i.containers = nil
	if i.made {
		i.removeVolume()
		i.made = false
	}
}

// removeVolume removes the volume. A container that has just stopped, or been removed, may still use it for a moment,
// until Docker has removed it: that is waited for, up to volumeGrace. A volume that is left is said.
func (i *image) removeVolume() {
	deadline := time.Now().Add(volumeGrace)
	for {
		_, _, err := docker(context.Background(), "volume", "rm", "--force", i.volume)
		if err == nil {
			return
		}
		if !strings.Contains(err.Error(), "in use") || time.Now().After(deadline) {
			_, _ = fmt.Fprintf(warnings, "vfxtool gateway-check: the volume %s is left, remove it with docker volume rm: %v\n", i.volume, err)
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// forget is told that a container has stopped, which Docker then removes.
func (i *image) forget(c *container) {
	i.mu.Lock()
	defer i.mu.Unlock()
	delete(i.containers, c)
}

// container is a running container of the image.
type container struct {
	id    string
	host  string
	image *image

	mu      sync.Mutex
	printed string // what it had printed when it was last asked
}

func (c *container) address() string { return c.host }

// output is what the container has printed. A container that has ended is gone, with its logs (--rm): what it had
// printed when it was last asked is what there is, and it says why a gateway that did not start ended.
func (c *container) output() string {
	out, errOut, err := docker(context.Background(), "logs", c.id)
	c.mu.Lock()
	defer c.mu.Unlock()
	if err == nil {
		c.printed = out + errOut
	}
	return c.printed
}

// stop is docker stop, and the code that the container ended with is 0 when the gateway ended as it should. Docker
// removes the container once it has stopped (--rm), and its code with it, so the code is asked for first, with docker
// wait, which gives it when the container stops.
func (c *container) stop() (time.Duration, error) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	exitCode := dockerLater(ctx, "wait", c.id)
	start := time.Now()
	if _, _, err := docker(context.Background(), "stop", "--time", "10", c.id); err != nil {
		cancel()
		_, _ = exitCode()
		// The container may still run: the cleanup of the image removes it.
		return time.Since(start), err
	}
	took := time.Since(start)
	if c.image != nil {
		c.image.forget(c)
	}
	code, err := exitCode()
	if err != nil {
		return took, fmt.Errorf("the code that the container ended with is not known: %w", err)
	}
	if strings.TrimSpace(code) != "0" {
		return took, fmt.Errorf("the container ended with the code %s, want 0", strings.TrimSpace(code))
	}
	return took, nil
}

// remove removes the container at once, whether it runs or not.
func (c *container) remove() { _, _, _ = docker(context.Background(), "rm", "--force", c.id) }

// ---- the program

// binary is a gateway that runs as the program itself, with a home directory of its own.
type binary struct {
	path string
	home string

	// mu keeps a start and a cleanup apart, as it does for an image.
	mu      sync.Mutex
	running map[*process]bool // the programs that were started and not stopped
	closed  bool              // whether the cleanup has run
}

// hosts are the addresses that the application names: the gateway is on the computer that it is on.
func (*binary) hosts(addresses []string) []string { return addresses }

// cleanup stops the programs that were not stopped.
func (b *binary) cleanup() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closed = true
	for p := range b.running {
		_, _ = p.end()
	}
	b.running = nil
}

// forget is told that a program has been stopped.
func (b *binary) forget(p *process) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.running, p)
}

func (b *binary) start() (gateway, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil, errEnding
	}
	// The gateway listens on port 8080 and cannot be told another; see that it is free, to say so if it is not.
	listener, err := net.Listen("tcp", ":8080") //nolint:gosec // To see that the port of the gateway is free.
	if err != nil {
		return nil, fmt.Errorf("the gateway listens on port 8080 and cannot be told another: %w", err)
	}
	_ = listener.Close()
	if err := os.MkdirAll(b.home, 0o700); err != nil {
		return nil, err
	}
	log, err := os.CreateTemp(b.home, "gateway-*.log")
	if err != nil {
		return nil, err
	}
	command := exec.Command(b.path) //nolint:gosec // The program that this tool was given to check.
	command.Env = append(os.Environ(), "HOME="+b.home, "XDG_CONFIG_HOME="+filepath.Join(b.home, ".config"))
	command.Stdout, command.Stderr = log, log
	if err := command.Start(); err != nil {
		_ = log.Close()
		return nil, err
	}
	p := &process{command: command, log: log.Name(), program: b, exited: make(chan struct{})}
	go func() {
		p.exit = command.Wait()
		_ = log.Close()
		close(p.exited)
	}()
	if b.running == nil {
		b.running = map[*process]bool{}
	}
	b.running[p] = true
	return p, nil
}

// process is a running gateway.
type process struct {
	command *exec.Cmd
	log     string
	program *binary
	// exited is closed, and exit says how the program ended, once it has ended.
	exited chan struct{}
	exit   error
}

func (*process) address() string { return "127.0.0.1:8080" }

func (p *process) output() string {
	content, _ := os.ReadFile(p.log) //nolint:gosec // The log of the program that was started.
	return string(content)
}

func (p *process) stop() (time.Duration, error) {
	took, err := p.end()
	if p.program != nil {
		p.program.forget(p)
	}
	return took, err
}

// end asks the program to end, as docker stop asks a container, and kills it when it has not ended ten seconds
// later. It may be called more than once, and at the same time.
func (p *process) end() (time.Duration, error) {
	start := time.Now()
	_ = p.command.Process.Signal(syscall.SIGTERM)
	select {
	case <-p.exited:
		return time.Since(start), p.exit
	case <-time.After(10 * time.Second):
		_ = p.command.Process.Kill()
		<-p.exited
		return time.Since(start), fmt.Errorf("the gateway did not stop when it was asked to; it was killed: %w", p.exit)
	}
}
