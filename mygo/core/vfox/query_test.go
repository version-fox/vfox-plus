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

// silent is a vfox that answers no query until the context of the query is done,
// but the question of how long it waits for the network, which it answers with
// timeout as `vfox config plugin.http.timeout` does, and keeps what it was asked.
type silent struct {
	timeout string
	mu      sync.Mutex
	asked   []string
}

func (r *silent) Run(_ string, args []string, options core.ProcessOptions) (core.ProcessOutput, error) {
	command := strings.Join(args, " ")
	r.mu.Lock()
	r.asked = append(r.asked, command)
	r.mu.Unlock()
	if command == "config plugin.http.timeout" {
		return core.ProcessOutput{Stdout: r.timeout + "\n"}, nil
	}
	if options.Context == nil {
		return core.ProcessOutput{}, errors.New("a query without a context never ends")
	}
	<-options.Context.Done()
	return core.ProcessOutput{}, options.Context.Err()
}

func (r *silent) Start(string, []string, core.ProcessOptions, core.ProcessListener) (core.RunningProcess, error) {
	return nil, errors.New("a query does not start a process that streams")
}

// commands is what r was asked, in order.
func (r *silent) commands() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.asked)
}

// Every query of vfox has a deadline: one that never answers, such as a vfox
// that a project file keeps busy, would else hold its caller for good. Each ends
// at the default deadline, made short here, once vfox said that it waits for the
// network as long as it does by default (0s), which each query that reached its
// deadline asked once.
func TestEveryQueryHasADeadline(t *testing.T) {
	vfox.SetDefaultQueryTimeout(t, 100*time.Millisecond)
	runner := &silent{timeout: "0s"}
	cli := vfox.NewClient(runner, vfox.DefaultLaunchConfig())
	cli.SetVersion("1.1.1")
	queries := map[string]func() error{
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
	}
	for name, query := range queries {
		before := len(runner.commands())
		started := time.Now()
		err := query()
		var timeout *vfox.TimeoutError
		if !errors.As(err, &timeout) || timeout.Limit != 100*time.Millisecond {
			t.Errorf("%s: %v", name, err)
		}
		if took := time.Since(started); took > 5*time.Second {
			t.Errorf("%s ended after %v", name, took)
		}
		// A query that reached its deadline asked once for the setting of the network
		// (the installed SDKs are two queries at once).
		asked := runner.commands()[before:]
		settings := 0
		for _, command := range asked {
			if command == "config plugin.http.timeout" {
				settings++
			}
		}
		if settings == 0 || settings*2 != len(asked) {
			t.Errorf("%s asked %q, want each query and then the setting of the network", name, asked)
		}
	}
	if len(queries) != 14 {
		t.Errorf("%d queries", len(queries))
	}
}

// The deadline of a query follows the setting of vfox: a person who has vfox wait
// longer for the network (`plugin.http.timeout`) has a query wait four times as
// long, as vfox may wait for four answers, where that is longer than the default.
// vfox is asked once the query reaches the default deadline, and not before: a
// query that answers in time costs no other process.
func TestTheDeadlineOfAQueryFollowsTheNetworkSettingOfVfox(t *testing.T) {
	vfox.SetDefaultQueryTimeout(t, 100*time.Millisecond)
	// search answers after 400 ms; with a setting of 250ms vfox may wait for
	// four answers of 250 ms, 1 s.
	slowSearch := func(after time.Duration) func(core.ProcessOptions) (core.ProcessOutput, error) {
		return func(options core.ProcessOptions) (core.ProcessOutput, error) {
			select {
			case <-time.After(after):
				return testsupport.FixtureOutput("search-java-tem", 0), nil
			case <-options.Context.Done():
				return core.ProcessOutput{Stderr: "fetching\n"}, options.Context.Err()
			}
		}
	}
	for _, c := range []struct {
		name    string
		setting string // what `vfox config plugin.http.timeout` prints, nothing for an older vfox
		after   time.Duration
		limit   time.Duration // the deadline that the search met, none when it answered
	}{
		{"a longer setting lets a slow search answer", "250ms", 400 * time.Millisecond, 0},
		{"a longer setting ends a search that never answers four answers later", "250ms", time.Hour, time.Second},
		{"the default of vfox keeps the deadline", "0s", 400 * time.Millisecond, 100 * time.Millisecond},
		{"a shorter setting keeps the deadline", "10ms", 400 * time.Millisecond, 100 * time.Millisecond},
		{"a vfox without the setting keeps the deadline", "", 400 * time.Millisecond, 100 * time.Millisecond},
		// Four times it is more than a time.Duration holds, and it must not come
		// out shorter than the default for that.
		{"a setting as long as vfox takes lets a slow search answer", "1000000h0m0s", 400 * time.Millisecond, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			runner := testsupport.FixtureRunner().
				OnRun("search java tem", slowSearch(c.after)).
				On("config plugin.http.timeout", core.ProcessOutput{Stdout: c.setting + "\n"})
			cli := vfox.NewClient(runner, vfox.DefaultLaunchConfig())
			started := time.Now()
			versions, err := cli.SearchVersions("java", "tem")
			took := time.Since(started)
			var timeout *vfox.TimeoutError
			switch {
			case c.limit == 0 && (err != nil || len(versions) == 0):
				t.Errorf("%v, %d versions", err, len(versions))
			case c.limit != 0 && (!errors.As(err, &timeout) || timeout.Limit != c.limit || timeout.Stderr != "fetching\n"):
				t.Errorf("%#v, want the deadline %v", err, c.limit)
			case c.limit != 0 && (took < c.limit || took > c.limit+5*time.Second):
				t.Errorf("ended after %v, at the deadline %v", took, c.limit)
			}
			if asked := runner.Calls("config"); len(asked) != 1 {
				t.Errorf("asked vfox %d times for its setting", len(asked))
			}
		})
	}
	// A query that answers in time asks nothing more, and neither does one whose
	// launch configuration sets its deadline.
	runner := testsupport.FixtureRunner().On("config plugin.http.timeout", core.ProcessOutput{Stdout: "250ms\n"})
	if _, err := vfox.NewClient(runner, vfox.DefaultLaunchConfig()).InstalledSdks(); err != nil {
		t.Fatal(err)
	}
	config := vfox.DefaultLaunchConfig()
	config.QueryTimeout = 100 * time.Millisecond
	runner.OnRun("search java tem", slowSearch(time.Hour))
	if _, err := vfox.NewClient(runner, config).SearchVersions("java", "tem"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("%v", err)
	}
	if asked := runner.Calls("config"); len(asked) != 0 {
		t.Errorf("asked vfox for its setting %d times", len(asked))
	}
}

// starts is a vfox that keeps the options of the commands that it starts.
type starts struct {
	*testsupport.FakeProcessRunner
	mu      sync.Mutex
	options []core.ProcessOptions
}

func (r *starts) Start(executable string, args []string, options core.ProcessOptions, listener core.ProcessListener) (core.RunningProcess, error) {
	r.mu.Lock()
	r.options = append(r.options, options)
	r.mu.Unlock()
	return r.FakeProcessRunner.Start(executable, args, options, listener)
}

// A task is not a query: an installation, which downloads for as long as the
// `plugin.http.downloadTimeout` of vfox lets it (30 minutes by default), and
// builds what its plugin builds, runs without a deadline, until vfox ends or the
// task is cancelled.
func TestATaskHasNoDeadline(t *testing.T) {
	runner := &starts{FakeProcessRunner: testsupport.FixtureRunner()}
	cli := vfox.NewClient(runner, vfox.DefaultLaunchConfig())
	cli.SetVersion("1.1.1")
	install, err := cli.Install("nodejs", "24.11.1")
	if err != nil {
		t.Fatal(err)
	}
	process, err := cli.Start(install, discardListener{})
	if err != nil {
		t.Fatal(err)
	}
	process.Wait()
	runner.mu.Lock()
	defer runner.mu.Unlock()
	if len(runner.options) != 1 || runner.options[0].Context != nil {
		t.Errorf("the installation started with %+v", runner.options)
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
