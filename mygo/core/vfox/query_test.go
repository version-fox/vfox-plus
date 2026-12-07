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

package vfox_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
)

// deadlines answers as the fixtures do, and keeps how much time each query had
// left when it ran, -1 for one without a deadline.
type deadlines struct {
	*testsupport.FakeProcessRunner
	mu   sync.Mutex
	left map[string]time.Duration
}

func (r *deadlines) Run(executable string, args []string, options core.ProcessOptions) (core.ProcessOutput, error) {
	left := time.Duration(-1)
	if options.Context != nil {
		if deadline, ok := options.Context.Deadline(); ok {
			left = time.Until(deadline)
		}
	}
	r.mu.Lock()
	r.left[strings.Join(args, " ")+" in "+options.WorkingDirectory] = left
	r.mu.Unlock()
	return r.FakeProcessRunner.Run(executable, args, options)
}

// Every query of vfox has a deadline: one that never answers, such as a vfox
// that a project file keeps busy, would else hold its caller for good.
func TestEveryQueryHasADeadline(t *testing.T) {
	runner := &deadlines{FakeProcessRunner: testsupport.FixtureRunner(), left: map[string]time.Duration{}}
	cli := vfox.NewClient(runner, vfox.DefaultLaunchConfig())
	cli.SetVersion("1.1.0")
	for name, query := range map[string]func() error{
		"version":   func() error { _, err := cli.Version(); return err },
		"installed": func() error { _, err := cli.InstalledSdks(); return err },
		"info":      func() error { _, err := cli.PluginInfo("nodejs"); return err },
		"path":      func() error { _, _, err := cli.InstallPath("nodejs", "24.11.1"); return err },
		"search":    func() error { _, err := cli.SearchVersions("java", "tem"); return err },
		"registry":  func() error { _, err := cli.AvailablePlugins(); return err },
		"config":    func() error { _, err := cli.ConfigEntries(); return err },
		"set":       func() error { return cli.SetConfig("proxy.enable", "true") },
		"unset":     func() error { return cli.UnsetConfig("proxy.enable") },
		"doctor":    func() error { _, err := cli.DoctorReport("", ""); return err },
		"aliases":   func() error { _, err := cli.Aliases("java"); return err },
		"detection": func() error { _, err := cli.Detection("java"); return err },
		"detail":    func() error { _, err := cli.VersionDetail("nodejs", ""); return err },
		"project":   func() error { _, err := cli.CurrentIn("/work/app"); return err },
	} {
		// What the fixtures do not answer fails, which does not matter here.
		before := len(runner.Invocations())
		_ = query()
		if len(runner.Invocations()) == before {
			t.Errorf("%s ran nothing", name)
		}
	}
	runner.mu.Lock()
	defer runner.mu.Unlock()
	if len(runner.left) < 15 {
		t.Errorf("only %d queries ran: %v", len(runner.left), runner.left)
	}
	for query, left := range runner.left {
		if left <= vfox.DefaultQueryTimeout-30*time.Second || left > vfox.DefaultQueryTimeout {
			t.Errorf("vfox %s had %v left", query, left)
		}
	}
}

// hanging is a vfox that does not answer the commands that it is told, until
// the context of the command is done, and answers the others as the fixtures
// do. started is told of each command that hangs.
type hanging struct {
	*testsupport.FakeProcessRunner
	hangs   []string
	started chan string
}

func (r *hanging) Run(executable string, args []string, options core.ProcessOptions) (core.ProcessOutput, error) {
	command := strings.Join(args, " ")
	if !slices.Contains(r.hangs, command) {
		return r.FakeProcessRunner.Run(executable, args, options)
	}
	if options.Context == nil {
		return core.ProcessOutput{}, errors.New("a command that hangs needs a context to end")
	}
	if r.started != nil {
		r.started <- command
	}
	<-options.Context.Done()
	return core.ProcessOutput{Stderr: "parsing\n"}, options.Context.Err()
}

// A query that vfox does not answer ends at the deadline of the launch
// configuration, and says so.
func TestAQueryThatVfoxDoesNotAnswerEndsAtItsDeadline(t *testing.T) {
	config := vfox.DefaultLaunchConfig()
	config.QueryTimeout = 200 * time.Millisecond
	cli := vfox.NewClient(&hanging{FakeProcessRunner: testsupport.FixtureRunner(), hangs: []string{"current"}}, config)
	for name, query := range map[string]func() error{
		"in a project": func() error { _, err := cli.CurrentIn("/work/app"); return err },
		"installed":    func() error { _, err := cli.InstalledSdks(); return err },
	} {
		started := time.Now()
		err := query()
		var timeout *vfox.TimeoutError
		if !errors.As(err, &timeout) || !errors.Is(err, context.DeadlineExceeded) || timeout.Limit != config.QueryTimeout ||
			!slices.Equal(timeout.Arguments, []string{"current"}) || timeout.Stderr != "parsing\n" ||
			err.Error() != "vfox did not answer `vfox current` within 200ms, and was stopped" {
			t.Errorf("%s: %#v", name, err)
		}
		if took := time.Since(started); took > 5*time.Second {
			t.Errorf("%s: ended after %v", name, took)
		}
	}
}

// A client that WithContext makes ends its queries once its context is done, as a
// load of a page that a newer one replaced does, and leaves the client that it was
// made of, with which it shares the rest, as it is.
func TestAQueryEndsWhenTheContextOfItsClientIsDone(t *testing.T) {
	runner := &hanging{FakeProcessRunner: testsupport.FixtureRunner(), hangs: []string{"current"}, started: make(chan string, 1)}
	cli := vfox.NewClient(runner, vfox.DefaultLaunchConfig())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	loading := cli.WithContext(ctx)
	done := make(chan error, 1)
	go func() {
		_, err := loading.CurrentIn("/work/app")
		done <- err
	}()
	select {
	case <-runner.started:
	case err := <-done:
		t.Fatalf("the query did not wait: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("the query did not start")
	}
	cancel()
	select {
	case err := <-done:
		var timeout *vfox.TimeoutError
		if !errors.Is(err, context.Canceled) || errors.As(err, &timeout) {
			t.Errorf("%v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the query did not end")
	}
	// The client that it was made of goes on, and what changes on it changes on the
	// other.
	if _, err := cli.ConfigEntries(); err != nil {
		t.Errorf("%v", err)
	}
	config := cli.LaunchConfig()
	config.Executable = "/opt/vfox/vfox"
	cli.SetLaunchConfig(config)
	if got := loading.LaunchConfig().Executable; got != "/opt/vfox/vfox" {
		t.Errorf("%q", got)
	}
	// One whose context is done runs nothing.
	before := len(runner.Invocations())
	if _, err := loading.ConfigEntries(); !errors.Is(err, context.Canceled) || len(runner.Invocations()) != before {
		t.Errorf("%v, %d commands", err, len(runner.Invocations())-before)
	}
}
