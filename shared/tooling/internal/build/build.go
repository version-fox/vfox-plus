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

// Package build implements `vfxtool build`, a port of mygo/tools/build.sh.
//
// It builds the mygo application. Run `vfxtool prepare`
// first: the application embeds what it generates.
package build

import (
	"cmp"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/interrupt"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/prepare"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/winres"
)

// config holds the parsed command line.
type config struct {
	e2e    bool
	output string
	root   string
	goos   string
	goarch string
}

// Run builds the mygo application.
//
// Usage: build [--e2e] [--root DIR] [--goos OS] [--goarch ARCH] <output>
//
// With --e2e the build links the automation plugin of mygo, which vfxtool drives
// the application through for the end-to-end scenarios, the memory measurement and
// the screenshots (MYGO_AUTOMATION names its socket); release builds must not have
// it. With --goos/--goarch the build cross-compiles, for example
// --goos windows --goarch amd64 for the MSIX packaging. A Windows executable
// carries the icon and the version of mygo/VERSION (package winres). The application is the
// only main package: it takes no arguments, and serving other devices is one of its
// settings.
func Run(args []string) error {
	cfg, err := parseArgs(args)
	if err != nil {
		return err
	}
	root, err := prepare.ResolveRoot(cfg.root)
	if err != nil {
		return err
	}
	output, err := resolveOutput(cfg.output)
	if err != nil {
		return err
	}
	buildArgs := []string{"build", "-trimpath"}
	if cfg.targetGoos() != "windows" {
		// Position-independent executables are a Linux hardening feature;
		// Windows builds omit -buildmode=pie, which that platform does not need.
		buildArgs = append(buildArgs, "-buildmode=pie")
	}
	buildArgs = append(buildArgs,
		"-tags", cfg.tags(),
		"-ldflags", cfg.ldflags(),
		"-o", output,
		".",
	)
	cmd := exec.Command("go", buildArgs...)
	cmd.Dir = root
	env := withEnv(os.Environ(), "CGO_ENABLED=0")
	if cfg.goos != "" {
		env = withEnv(env, "GOOS="+cfg.goos)
	}
	if cfg.goarch != "" {
		env = withEnv(env, "GOARCH="+cfg.goarch)
	}
	cmd.Env = env
	// The guard removes the Windows resources also where the build is interrupted: left in mygo/, a
	// later build would link them, with the version that they were written for.
	return interrupt.Guard("build", func(steps *interrupt.Cleanups) error {
		if cfg.targetGoos() == "windows" {
			if err := steps.Make(func() (func(), error) { return addWindowsResources(root, cfg.targetGoarch()) }); err != nil {
				return err
			}
		}
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("go build in %s: %w", root, err)
		}
		return nil
	})
}

// parseArgs parses [--e2e] [--root DIR] [--goos OS] [--goarch ARCH] <output>,
// keeping positional compatibility with build.sh [--e2e] <output>.
func parseArgs(args []string) (config, error) {
	var cfg config
	fs := flag.NewFlagSet("vfxtool build", flag.ContinueOnError)
	fs.BoolVar(&cfg.e2e, "e2e", false, "include the end-to-end scenarios")
	fs.StringVar(&cfg.root, "root", "", "mygo module directory (default: located from the current directory)")
	fs.StringVar(&cfg.goos, "goos", "", "target operating system for cross-compilation (default: host)")
	fs.StringVar(&cfg.goarch, "goarch", "", "target architecture for cross-compilation (default: host)")
	// Keep the usage compatible with build.sh.
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "Usage: build [--e2e] [--root DIR] [--goos OS] [--goarch ARCH] <output>\n")
	}
	if err := fs.Parse(args); err != nil {
		return config{}, err
	}
	rest := fs.Args()
	if len(rest) != 1 || rest[0] == "" {
		return config{}, errors.New("usage: build [--e2e] [--root DIR] [--goos OS] [--goarch ARCH] <output>")
	}
	cfg.output = rest[0]
	return cfg, nil
}

// targetGoos returns the effective GOOS: the --goos flag, GOOS or the host.
func (c config) targetGoos() string {
	return cmp.Or(c.goos, os.Getenv("GOOS"), runtime.GOOS)
}

// targetGoarch returns the effective GOARCH: the --goarch flag, GOARCH or the host.
func (c config) targetGoarch() string {
	return cmp.Or(c.goarch, os.Getenv("GOARCH"), runtime.GOARCH)
}

// addWindowsResources writes the icon and the version information of the executable into the
// main package of the module in root, where go build links them from, and returns what removes
// them: no generated file is kept (git ignores *.syso all the same).
func addWindowsResources(root, goarch string) (remove func(), err error) {
	version, err := os.ReadFile(filepath.Join(root, "VERSION"))
	if err != nil {
		return nil, fmt.Errorf("the version of the Windows resources: %w", err)
	}
	const company = "Han Li and contributors"
	syso, err := winres.Syso(goarch, winres.Info{
		Name:       "vfox+",
		Version:    strings.TrimSpace(string(version)),
		Company:    company,
		Copyright:  "Copyright 2026 " + company,
		Executable: "vfox-plus.exe",
	})
	if err != nil {
		return nil, err
	}
	path := filepath.Join(root, "resources_windows_"+goarch+".syso")
	if err := os.WriteFile(path, syso, 0o644); err != nil { //nolint:gosec // G306: a file of the source tree, as readable as the others.
		return nil, fmt.Errorf("write the Windows resources: %w", err)
	}
	return func() { _ = os.Remove(path) }, nil
}

// ldflags returns the -ldflags value. On Windows the application is a program of
// the window subsystem: one of the console subsystem, which is what the linker
// makes otherwise, opens a console window beside its own.
func (c config) ldflags() string {
	flags := "-s -w -X github.com/egoist/mygo.production=1"
	if c.targetGoos() == "windows" {
		flags += " -H=windowsgui"
	}
	return flags
}

// tags returns the -tags value: mygo_noinspector, which leaves the inspector of the
// native user interface out, as the releases do. With --e2e it is e2e instead,
// whose builds keep the inspector, for the automation plugin that the tests drive
// them through is left out of the builds without it.
func (c config) tags() string {
	if c.e2e {
		return "e2e"
	}
	return "mygo_noinspector"
}

// resolveOutput creates the parent directory of output and returns its
// absolute path. The output is relative to where the command was started,
// not to the module, mirroring build.sh.
func resolveOutput(output string) (string, error) {
	if output == "" {
		return "", errors.New("usage: build [--e2e] <output>")
	}
	dir := filepath.Dir(output)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o777); err != nil {
			return "", fmt.Errorf("create output directory %s: %w", dir, err)
		}
	}
	abs, err := filepath.Abs(output)
	if err != nil {
		return "", fmt.Errorf("resolve output %s: %w", output, err)
	}
	return abs, nil
}

// withEnv returns env with key=value set, replacing any existing key= entry.
func withEnv(env []string, keyValue string) []string {
	key := keyValue
	if i := strings.IndexByte(keyValue, '='); i >= 0 {
		key = keyValue[:i]
	}
	prefix := key + "="
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		if kv == key || strings.HasPrefix(kv, prefix) {
			continue
		}
		out = append(out, kv)
	}
	return append(out, keyValue)
}
