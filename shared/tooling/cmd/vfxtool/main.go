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

// Command vfxtool replaces the Python and shell tools of the repository
// (shared/tools/*.py, shared/tools/*.sh, mygo/tools/*, shared/e2e/run.sh,
// shared/fixtures/*, shared/packaging/linux/build-deb.sh,
// .github/scripts/*.py and .github/actions/install-linux-packages/*.sh)
// with a single Go program. Run `vfxtool <command> --help` for each one.
//
// When executed under the file name "vfox" (vfox.exe on Windows), it answers vfox commands
// like the fake vfox instead: the end-to-end tools install a copy of this binary under that
// name as the stand-in for vfox. Under any other name than its own, with VFOX_PLUS_FAKE_LAUNCH_LOG
// set, it is the stand-in for a terminal or an editor, which records how it was started and ends
// (see package fakelaunch).
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/fakelaunch"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/fakevfox"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/release"
)

// isFakeVfox tells whether the program was started as vfox: under that name, with the
// extension that Windows gives executables or without it.
func isFakeVfox(program string) bool {
	name := filepath.Base(program)
	if strings.EqualFold(filepath.Ext(name), ".exe") {
		name = name[:len(name)-len(filepath.Ext(name))]
	}
	return name == "vfox"
}

func main() {
	if isFakeVfox(os.Args[0]) {
		if err := fakevfox.Run(os.Args[1:]); err != nil {
			fmt.Fprintf(os.Stderr, "vfox: %v\n", err)
			os.Exit(1)
		}
		return
	}
	if fakelaunch.IsStandIn(os.Args[0]) {
		if err := fakelaunch.Run(os.Args[0], os.Args[1:]); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", fakelaunch.Name(os.Args[0]), err)
			os.Exit(1)
		}
		return
	}
	os.Exit(run(os.Args[1:]))
}

// isHelp reports whether an argument asks for help, as the flag package takes it: -h or -help, with one dash or two.
func isHelp(arg string) bool {
	switch arg {
	case "-h", "--h", "-help", "--help":
		return true
	}
	return false
}

// run runs the command that args name, and returns the status that vfxtool ends with. A request for help, as the
// first argument after the name of a command, is answered here, before the command runs: each command is asked for
// its help only where it reads its arguments with a flag set, which answers it and does nothing else, and the others,
// which would take it for an operand (a directory, the name of a package, a profile), never see it.
func run(args []string) int {
	if len(args) == 0 {
		usage(os.Stderr)
		return 2
	}
	name, rest := args[0], args[1:]
	if isHelp(name) || name == "help" {
		usage(os.Stdout)
		return 0
	}
	c, ok := lookup(name)
	if !ok {
		fmt.Fprintf(os.Stderr, "vfxtool: unknown command %q\n\n", name)
		usage(os.Stderr)
		return 2
	}
	if len(rest) > 0 && isHelp(rest[0]) && c.usage != "" {
		fmt.Fprintf(os.Stdout, "Usage: vfxtool %s\n\n%s\n", c.usage, c.summary)
		return 0
	}
	if err := c.run(rest); err != nil {
		// A request for help is not a failure: the flag set of the command has printed its usage.
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		// A release command has written its error as an annotation already.
		if !errors.Is(err, release.ErrReported) {
			fmt.Fprintf(os.Stderr, "vfxtool %s: %v\n", name, err)
		}
		return 1
	}
	return 0
}

// usage lists the commands, as commands has them.
func usage(w io.Writer) {
	fmt.Fprint(w, "Usage: vfxtool <command> [options]\n\nCommands:\n")
	for _, c := range commands {
		fmt.Fprintf(w, "  %-19s %s\n", c.name, c.summary)
	}
	fmt.Fprint(w, "\nRun `vfxtool <command> --help` for the options of each one.\n")
}
