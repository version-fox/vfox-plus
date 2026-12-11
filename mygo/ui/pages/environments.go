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

package pages

// The environments (docs/en/dev/ui-spec.md#environments): what each is called, which icon and which line say what it is
// and how it is, and why an SSH host cannot be reached, in a few words. The desktop reads them from its discovery and its
// models of vfox, and the phone from what the computer lists; each turns what it reads into an Environment, and says what
// is decided here in the words of the shared catalogues, so that the choice of the environment, its strip and its dialog say the
// same on both.

import (
	"strings"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// The kinds of environments, as the remote protocol names them.
const (
	EnvironmentLocal     = "local"
	EnvironmentWSL       = "wsl"
	EnvironmentContainer = "container"
	EnvironmentSSH       = "ssh"
)

// LocalEnvironment is the ID of the machine of the application among the environments.
const LocalEnvironment = "local"

// Availability is how vfox stands in an environment, as the remote protocol names it.
type Availability string

// The states of vfox in an environment.
const (
	// VfoxUnknown: nothing asked for it yet.
	VfoxUnknown  Availability = "unknown"
	VfoxChecking Availability = "checking"
	VfoxReady    Availability = "ready"
	// VfoxOutdated is a vfox that is too old to change anything with, which is only read.
	VfoxOutdated Availability = "outdated"
	VfoxNotFound Availability = "notFound"
	VfoxBroken   Availability = "broken"
	// VfoxStopped: the environment does not run.
	VfoxStopped Availability = "stopped"
)

// The reasons that an SSH host could not be reached, as the remote protocol names them. A reason that is none of these is
// SSHFailed.
const (
	SSHAuthentication = "authentication"
	SSHUnknownHostKey = "unknownHostKey"
	SSHChangedHostKey = "changedHostKey"
	SSHUnreachable    = "unreachable"
	SSHUnsupported    = "unsupported"
	SSHNoClient       = "noClient"
	SSHFailed         = "failed"
)

// Vfox is how vfox stands in an environment, once something asked for it.
type Vfox struct {
	Availability Availability
	// Version is the version of vfox there, empty where it was not read.
	Version string
}

// Environment is what the pages read of an environment: where vfox runs, other than the machine of the application, and
// how it is.
type Environment struct {
	// ID tells it from the others, and is `local` for the machine of the application, else `<kind>:<name>`.
	ID string
	// Kind is local, wsl, container or ssh, and empty for an environment that the computer no longer lists: its ID says it.
	Kind string
	// Name is what it is called (empty for the machine of the application), and Detail is the image of a container, the
	// distribution whose Docker runs it, or the destination of an SSH host.
	Name, Detail string
	// Running says that it runs, or that an SSH host is connected, and Starting that it is being started or connected to.
	Running, Starting bool
	// Failure is why an SSH host cannot be reached (SSHAuthentication and the others, or "" where it can, or where nothing
	// said): why the latest connection failed while it is not connected, or why vfox could not be checked there since.
	Failure string
	// Vfox is how vfox stands there, nil while nothing asked.
	Vfox *Vfox
}

// KindOf is the kind of the environment, which its ID still says where the computer no longer lists it.
func (e Environment) KindOf() string {
	if e.Kind != "" {
		return e.Kind
	}
	kind, _, found := strings.Cut(e.ID, ":")
	if !found {
		return EnvironmentLocal
	}
	return kind
}

// Local reports whether it is the machine of the application.
func (e Environment) Local() bool { return e.ID == LocalEnvironment }

// SSH reports whether it is an SSH host.
func (e Environment) SSH() bool { return e.KindOf() == EnvironmentSSH }

// Called is what people call the environment: the machine of the application is `environmentLocal`, and an environment
// without a name its ID.
func (e Environment) Called(text Text) string {
	switch {
	case e.Local():
		return text("environmentLocal")
	case e.Name != "":
		return e.Name
	}
	return e.ID
}

// Icon is the icon of the kind of the environment.
func (e Environment) Icon() string {
	switch e.KindOf() {
	case EnvironmentWSL:
		return "envWsl"
	case EnvironmentContainer:
		return "envContainer"
	case EnvironmentSSH:
		return "envSsh"
	}
	return "envLocal"
}

// About says what the environment is: its kind, with the image of a container, the distribution whose Docker runs it or the
// destination of an SSH host. It is empty for the machine of the application.
func (e Environment) About(text Text) string {
	var parts []string
	switch e.KindOf() {
	case EnvironmentWSL:
		parts = append(parts, text("environmentKindWsl"))
	case EnvironmentContainer:
		parts = append(parts, text("environmentKindContainer"))
	case EnvironmentSSH:
		parts = append(parts, text("environmentKindSsh"))
	}
	if e.Detail != "" {
		parts = append(parts, e.Detail)
	}
	return strings.Join(parts, " · ")
}

// State says in a few words how the environment is, with the mark that goes with it: whether it runs, is connected or being
// started, and the vfox there once something asked for it. It is empty for the machine of the application while nothing
// said how its vfox is.
func (e Environment) State(text Text) (string, kit.Health) {
	switch {
	case e.Starting && e.SSH():
		return text("environmentConnecting"), kit.HealthUnknown
	case e.Starting:
		return text("environmentStarting"), kit.HealthUnknown
	case e.SSH() && !e.Running && e.Failure != "":
		return SSHShort(text, e.Failure), kit.HealthError
	case e.SSH() && !e.Running:
		return text("environmentNotConnected"), kit.HealthOff
	case !e.Local() && !e.Running:
		return text("environmentStopped"), kit.HealthOff
	case e.Vfox == nil || e.Vfox.Availability == VfoxUnknown || e.Vfox.Availability == "":
		if e.Local() {
			return "", kit.HealthUnknown
		}
		return text("environmentRunning"), kit.HealthUnknown
	}
	switch e.Vfox.Availability {
	case VfoxReady:
		return text("homeSubtitle", "version", e.Vfox.Version), kit.HealthGood
	case VfoxOutdated:
		return text("environmentOutdated", "version", e.Vfox.Version), kit.HealthWarning
	case VfoxNotFound:
		return text("environmentNoVfox"), kit.HealthError
	case VfoxBroken:
		if e.SSH() && e.Failure != "" {
			return SSHShort(text, e.Failure), kit.HealthError
		}
		return text("environmentBroken"), kit.HealthError
	case VfoxStopped:
		return text("environmentStopped"), kit.HealthOff
	}
	return text("environmentChecking"), kit.HealthUnknown
}

// TaskPlace names the environment of a task among those of listed, for a computer with more than one; it is empty for the
// machine of the application where that is all there is. An environment that the computer no longer lists is named by what
// its ID says.
func TaskPlace(text Text, listed []Environment, id string) string {
	if id == "" {
		id = LocalEnvironment
	}
	if id == LocalEnvironment && len(listed) < 2 {
		return ""
	}
	for _, e := range listed {
		if e.ID == id {
			return e.Called(text)
		}
	}
	return Environment{ID: id}.Called(text)
}

// SSHShort is why an SSH host could not be reached, in a few words; a reason that is none of those that the protocol names
// is a failure.
func SSHShort(text Text, reason string) string {
	switch reason {
	case SSHAuthentication:
		return text("sshShortAuthentication")
	case SSHUnknownHostKey:
		return text("sshShortUnknownHostKey")
	case SSHChangedHostKey:
		return text("sshShortChangedHostKey")
	case SSHUnreachable:
		return text("sshShortUnreachable")
	case SSHUnsupported:
		return text("sshShortUnsupported")
	case SSHNoClient:
		return text("sshShortNoClient")
	}
	return text("sshShortFailed")
}

// SSHCommandHelps reports whether the command that connects to a host in a terminal helps with a failure: not where the host
// cannot be reached, where ssh does not do what the application needs, or where there is no ssh.
func SSHCommandHelps(reason string) bool {
	switch reason {
	case SSHUnreachable, SSHUnsupported, SSHNoClient:
		return false
	}
	return true
}
