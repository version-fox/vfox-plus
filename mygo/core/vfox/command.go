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

package vfox

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
)

// VfoxOperation is the kind of state-changing operation the application
// performs:
//
//   - OperationInstall: `vfox install --yes <name>@<version>`
//   - OperationInstallUse: `vfox install --yes --use <name>@<version>`
//   - OperationUninstall: `vfox uninstall <name>@<version>`
//   - OperationUse: `vfox use --global|--project <name>@<version>`
//   - OperationUnuse: `vfox unuse --global|--project <name>`
//   - OperationAddPlugin: `vfox add [--source <url>] [--alias <alias>] <name>`
//   - OperationRemovePlugin: `vfox remove --yes <name>`
//   - OperationUpdatePlugin: `vfox update <name>`
//   - OperationUpdateAllPlugins: `vfox update --all`
//   - OperationLink: `vfox link <name>@<version> <path>`
//   - OperationLinkDetect: `vfox link --detect <name>`
//   - OperationAliasSet: `vfox alias set <name> <alias> <version>`
//   - OperationAliasUnset: `vfox alias unset <name> <alias>`
//   - OperationDoctorAdopt: `vfox doctor --adopt [<name>[@<version>]]`
//   - OperationMigrate: `vfox migrate <path>`
type VfoxOperation string

// The state-changing operations.
const (
	OperationInstall          VfoxOperation = "install"
	OperationInstallUse       VfoxOperation = "installUse"
	OperationUninstall        VfoxOperation = "uninstall"
	OperationUse              VfoxOperation = "use"
	OperationUnuse            VfoxOperation = "unuse"
	OperationAddPlugin        VfoxOperation = "addPlugin"
	OperationRemovePlugin     VfoxOperation = "removePlugin"
	OperationUpdatePlugin     VfoxOperation = "updatePlugin"
	OperationUpdateAllPlugins VfoxOperation = "updateAllPlugins"
	OperationLink             VfoxOperation = "link"
	OperationLinkDetect       VfoxOperation = "linkDetect"
	OperationAliasSet         VfoxOperation = "aliasSet"
	OperationAliasUnset       VfoxOperation = "aliasUnset"
	OperationDoctorAdopt      VfoxOperation = "doctorAdopt"
	OperationMigrate          VfoxOperation = "migrate"
)

// Operations are all the state-changing operations, in the order of the constants. A test keeps it to them, so that a place
// that has to know every operation, such as the family that the picture of the overview gives each (core/scene), can be held
// to it: a new operation that is added here and given no family fails there.
var Operations = [...]VfoxOperation{
	OperationInstall, OperationInstallUse, OperationUninstall, OperationUse, OperationUnuse,
	OperationAddPlugin, OperationRemovePlugin, OperationUpdatePlugin, OperationUpdateAllPlugins,
	OperationLink, OperationLinkDetect, OperationAliasSet, OperationAliasUnset, OperationDoctorAdopt, OperationMigrate,
}

// VfoxCommand is a state-changing vfox invocation.
//
// Commands are values: they are built by Client, queued and executed by the
// task queue, and can be retried by running them again.
type VfoxCommand struct {
	// What the command does.
	Operation VfoxOperation
	// Arguments passed to the vfox executable.
	Arguments []string
	// The plugin the command acts on, if any.
	Sdk string
	// The SDK version the command acts on, if any.
	Version string
	// Directory to run in. Empty means a neutral directory, so that no
	// project configuration is picked up.
	WorkingDirectory string
	// Unlink asks a project use to keep the value without making a symlink.
	Unlink bool
	// Whether vfox must believe that it runs inside an activated shell.
	//
	// `vfox use` refuses to run on Unix without shell integration, but with
	// `--global` or `--project` it only edits `.vfox.toml` and symlinks,
	// which is exactly what a GUI needs. See docs/en/dev/vfox-cli-contract.md.
	RequiresHookEnvironment bool
	// DataLock has the runner of another environment hold the locks of the data
	// directories of vfox there while the command runs (see
	// core.ProcessOptions.DataLock). The task queue sets it as it starts a task
	// of another environment than the computer, whose locks it takes itself.
	DataLock bool
}

// TakesAway reports whether the command takes a value away that an Undo can
// write back: a global version given up, an alias unset, or a tool removed from
// a project. It is false for every command that only writes a value or leaves
// these alone, so that running one needs no read of the computer for an Undo.
func (c VfoxCommand) TakesAway() bool {
	return c.Operation == OperationUnuse || c.Operation == OperationAliasUnset
}

// IsInstall reports whether the command installs a version.
func (c VfoxCommand) IsInstall() bool {
	return c.Operation == OperationInstall || c.Operation == OperationInstallUse
}

// Subject is the SDK and version as `name@version`, or just the name.
func (c VfoxCommand) Subject() string {
	if c.Sdk != "" && c.Version != "" {
		return c.Sdk + "@" + c.Version
	}
	return c.Sdk
}

// CopyOf is the version that a task of `vfox install --as` copies, under the
// name that Version holds, and "" for every other command.
func (c VfoxCommand) CopyOf() string {
	if !c.IsInstall() || !slices.Contains(c.Arguments, "--as") {
		return ""
	}
	_, version, _ := strings.Cut(c.Arguments[len(c.Arguments)-1], "@")
	return version
}

// Alias is the alias that a task of `vfox alias set` or `vfox alias unset` names,
// and "" for every other command.
func (c VfoxCommand) Alias() string {
	if c.Operation != OperationAliasSet && c.Operation != OperationAliasUnset {
		return ""
	}
	// vfox alias set|unset <sdk> <alias> [<version>]
	if len(c.Arguments) < 4 {
		return ""
	}
	return c.Arguments[3]
}

// CommandLine is the command line, as shown in the task output.
func (c VfoxCommand) CommandLine() string {
	return "vfox " + strings.Join(c.Arguments, " ")
}

// OutdatedError reports that vfox is older than MinimumVfoxVersion, which the
// application reads from but changes nothing with.
type OutdatedError struct {
	// Version is the version of vfox.
	Version string
}

func (e *OutdatedError) Error() string {
	return "vfox " + e.Version + " is too old to make changes: upgrade it to vfox " + MinimumVfoxVersion + " or later"
}

// VfoxError reports that a vfox invocation failed.
type VfoxError struct {
	Message string
	// The arguments vfox was started with.
	Arguments []string
	// The exit code, or -1 if the process never ran.
	ExitCode int
	// Standard output of the failed process.
	Stdout string
	// Standard error of the failed process.
	Stderr string
}

func (e *VfoxError) Error() string { return e.Message }

// TimeoutError reports that vfox did not answer a query within its limit (see
// VfoxLaunchConfig.QueryTimeout), and was ended with what it started. It is a
// context.DeadlineExceeded.
type TimeoutError struct {
	// The arguments of the query.
	Arguments []string
	// How long it was waited for.
	Limit time.Duration
	// What vfox wrote to standard error until then.
	Stderr string
}

func (e *TimeoutError) Error() string {
	return fmt.Sprintf("vfox did not answer `vfox %s` within %s, and was stopped", strings.Join(e.Arguments, " "), e.Limit)
}

func (e *TimeoutError) Unwrap() error { return context.DeadlineExceeded }

// VfoxNotFoundError reports that the vfox executable could not be started.
type VfoxNotFoundError struct {
	// The path or name that could not be executed.
	Executable string
	Err        error
}

// Error is the message of the operating system, which names the executable.
func (e *VfoxNotFoundError) Error() string { return e.Err.Error() }

func (e *VfoxNotFoundError) Unwrap() error { return e.Err }
