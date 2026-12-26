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

package state

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"runtime"
	"slices"
	"strings"
	"sync"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/env"
	"github.com/version-fox/vfox-plus/mygo/core/profile"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/shells"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
)

// EnvModel is the state of one environment that vfox runs in: every controller
// of it, wired together.
//
// The model owns the Client and keeps the derived data consistent: installed
// SDKs are reloaded whenever vfox becomes usable or a task that changes them
// finishes.
type EnvModel struct {
	// Cli is the vfox client shared by the controllers of the environment.
	Cli *vfox.Client
	// Settings holds the application preferences, those of the environment among
	// them (see Preference).
	Settings *SettingsController
	// Vfox reports the availability of the vfox executable.
	Vfox *VfoxController
	// Installed lists installed plugins and their versions.
	Installed *AsyncResource[[]core.InstalledSdk]
	// Registry lists plugins available in the registry.
	Registry *AsyncResource[[]core.AvailablePlugin]
	// VfoxConfig is the vfox configuration.
	VfoxConfig *VfoxConfigController
	// Doctor reports the health of vfox and the installed SDKs (`vfox doctor
	// --json`), loaded on demand for the overview (see RefreshDoctor).
	Doctor *AsyncResource[vfox.DoctorReport]
	// System looks for the SDKs of the environment that vfox did not install, and
	// for the plugins that could be added.
	System *SystemController
	// Installer installs vfox in the environment.
	Installer *VfoxInstaller
	// Shells are the shells of the environment, whether vfox is activated in them,
	// and those that it lacks, looked for when they are shown (see ActivateShell).
	Shells *AsyncResource[shells.Detection]
	// Tasks runs the state-changing operations of the environment.
	Tasks *TaskView
	// Projects are the projects of the environment, and what vfox says of them.
	Projects *ProjectsController
	// Notices are what needs the person in the environment, and what became of it: decided from what the projects, the
	// SDKs of the system and the health of vfox say.
	Notices *Notices
	// Profiles is what the application knows about particular plugins, for the
	// platform of the environment.
	Profiles *profile.Registry

	workspace *Workspace
	id        string

	// linking orders AddAndLink with the end of the tasks that add plugins, and
	// pending is what waits for each plugin to be added, by its name.
	linking sync.Mutex
	pending map[string][]pendingLinks

	mu    sync.Mutex
	info  env.Info
	place env.Environment
	// starting reports that the environment is being started, and startFailure
	// is why the latest start of it failed.
	starting         bool
	startFailure     error
	activations      []vfox.Activation
	stops            []Unsubscribe
	lastAvailability VfoxAvailability
	applied          *settings.EnvironmentSettings
	// configuring orders what points the environment at its settings: the one that does it
	// last has read the latest, however the changes of the settings and the installation of
	// vfox, which change them and do it at once, interleave.
	configuring sync.Mutex
	// config is the configuration of vfox as it was last read, which a change of
	// it is told from; saved reports that the application wrote it since.
	config []core.ConfigEntry
	saved  bool
}

// newLocalClient creates the client of vfox on the machine of the application.
func newLocalClient(options WorkspaceOptions) *vfox.Client {
	config := vfox.DefaultLaunchConfig()
	config.BaseEnvironment = options.Environment
	if options.OS != "" {
		config.OS = options.OS
	}
	return vfox.NewClient(options.Runner, config)
}

// newLocalModel creates the model of the machine of the application, with its
// client.
func newLocalModel(w *Workspace, cli *vfox.Client) *EnvModel {
	options := w.options
	locator := options.Locator
	if locator == nil {
		locator = vfox.NewVfoxLocator(options.Environment, nil)
	}
	goos := options.OS
	if goos == "" {
		goos = runtime.GOOS
	}
	controller := NewVfoxController(cli, locator, options.Environment)
	controller.goos = goos
	m := &EnvModel{
		Cli: cli, Vfox: controller, Profiles: w.profiles, workspace: w, id: env.LocalID,
		info:        env.Info{ID: env.LocalID, Kind: env.KindLocal, Running: true},
		activations: vfox.Activations(goos, options.Environment),
		Tasks:       w.Tasks.View(env.LocalID, cli, ""),
	}
	m.wire()
	// The vfox that the application starts with, which a page may probe before
	// Start applies the settings (start): the one that they launch where they name
	// no other and give it no environment.
	controller.Configure(settings.EnvironmentSettings{})
	return m
}

// newRemoteModel creates the model of another environment. Nothing connects to it
// until vfox is checked.
func newRemoteModel(w *Workspace, place env.Environment) *EnvModel {
	m := &EnvModel{
		workspace: w, id: place.Info().ID, info: place.Info(), place: place,
		Profiles: w.profiles.ForPlatform(profile.Platform{OS: "linux", Arch: runtime.GOARCH}),
	}
	m.Vfox = newRemoteVfoxController(w.context, m.reach, m.connected)
	m.Cli = m.Vfox.cli
	m.Tasks = w.Tasks.View(m.id, m.Cli, w.lockPath(m.id))
	m.wire()
	m.configure()
	return m
}

// wire makes the controllers that every model has, and connects them.
func (m *EnvModel) wire() {
	m.Settings = m.workspace.Settings
	m.lastAvailability = VfoxUnknown
	// A load that a newer one replaces ends its queries (see AsyncResource).
	m.Installed = NewAsyncResourceContext(func(ctx context.Context) ([]core.InstalledSdk, error) {
		return m.Cli.WithContext(ctx).InstalledSdks()
	})
	m.Registry = NewAsyncResourceContext(func(ctx context.Context) ([]core.AvailablePlugin, error) {
		return m.Cli.WithContext(ctx).AvailablePlugins()
	})
	m.VfoxConfig = NewVfoxConfigController(m.Cli)
	m.Doctor = NewAsyncResourceContext(func(ctx context.Context) (vfox.DoctorReport, error) {
		return m.Cli.WithContext(ctx).DoctorReport("", "")
	})
	m.Projects = newProjectsController(m)
	m.System = newSystemController(m)
	m.Installer = newVfoxInstaller(m)
	m.Shells = NewAsyncResource(m.detectShells)
	m.Notices = newNotices(m)
	m.Notices.follow()
	m.Tasks.SetTakenReader(m.TakenBy)
	m.Tasks.SetWrittenReader(m.WrittenBy)
	m.VfoxConfig.onSaved = m.onConfigSaved
	m.stops = []Unsubscribe{
		m.Tasks.OnFinished(m.onTaskFinished),
		m.Vfox.AddListener(m.onVfoxChanged),
		m.Settings.AddListener(m.onSettingsChanged),
		m.VfoxConfig.AddListener(m.onConfigLoaded),
	}
}

// Workspace is the workspace of the model.
func (m *EnvModel) Workspace() *Workspace { return m.workspace }

// ID is the ID of the environment (see env.Info).
func (m *EnvModel) ID() string { return m.id }

// Info is what discovery said about the environment last.
func (m *EnvModel) Info() env.Info {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.info
}

// Local reports whether the environment is the machine of the application.
func (m *EnvModel) Local() bool { return m.id == env.LocalID }

// Starting reports whether the environment is being started, or an SSH host
// connected to.
func (m *EnvModel) Starting() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.starting
}

// StartFailure is why the latest start of the environment, or the latest
// connection to an SSH host, failed; nil while none did, and once the environment
// changed since.
func (m *EnvModel) StartFailure() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.startFailure
}

func (m *EnvModel) setStarting(starting bool) {
	m.mu.Lock()
	m.starting = starting
	if starting {
		m.startFailure = nil
	}
	m.mu.Unlock()
	m.Vfox.NotifyListeners()
}

// finishStart ends a start, which failed with err unless it is nil.
func (m *EnvModel) finishStart(err error) {
	m.mu.Lock()
	m.starting, m.startFailure = false, err
	m.mu.Unlock()
	m.Vfox.NotifyListeners()
}

func (m *EnvModel) environment() env.Environment {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.place
}

// reach connects to the environment.
func (m *EnvModel) reach(ctx context.Context) (*env.Connection, error) {
	return m.environment().Connect(ctx)
}

// connected takes what a connection found: the platform of the profiles, and the
// shells that activate vfox.
func (m *EnvModel) connected(connection *env.Connection) {
	activations := vfox.Activations(connection.Platform.OS, connection.Environment)
	m.mu.Lock()
	m.activations = activations
	m.mu.Unlock()
	m.Profiles.SetPlatform(connection.Platform)
}

// update takes what a new discovery says about the environment: one that started,
// stopped or was made again is connected to anew, and vfox that did not work in a
// running one is checked again, since the discovery may be the user's look after
// repairing it.
func (m *EnvModel) update(place env.Environment) {
	info := place.Info()
	m.mu.Lock()
	changed := info.Running != m.info.Running || info.Instance != m.info.Instance
	m.info, m.place = info, place
	if changed {
		m.startFailure = nil
	}
	m.mu.Unlock()
	if changed {
		m.Vfox.Reset()
		m.Installed.Reset()
		m.Registry.Reset()
		m.VfoxConfig.AsyncResource.Reset()
		m.Doctor.Reset()
		m.Shells.Reset()
		m.Projects.reset()
		m.System.reset()
		return
	}
	if availability := m.Vfox.Availability(); info.Running && (availability == VfoxNotFound || availability == VfoxBroken) {
		go m.Vfox.Check()
	}
}

// InstalledSdk returns the installed SDK called name, if it is installed.
func (m *EnvModel) InstalledSdk(name string) (core.InstalledSdk, bool) {
	sdks, _ := m.Installed.Value()
	for _, sdk := range sdks {
		if sdk.Name == name {
			return sdk, true
		}
	}
	return core.InstalledSdk{}, false
}

// Activations are the ways to activate vfox in the shells of the environment, the
// shell of the person first; another environment than the machine of the
// application has them once vfox was checked there.
func (m *EnvModel) Activations() []vfox.Activation {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.activations)
}

// SdkDetail creates the controller for the detail view of name. Its search
// starts at the choice that the user made for the plugin, and the choices that
// they make are kept in the settings. What its plugin detects is kept by System
// as well.
func (m *EnvModel) SdkDetail(name string) *SdkDetailController {
	m.workspace.refreshCatalog()
	controller := NewSdkDetailController(m.Cli, name, m.Profiles, m.workspace)
	controller.machine = m.Vfox.Machine
	controller.look = m.System.Detect
	return controller
}

// Preference returns the settings of the environment. Its map belongs to the
// settings.
func (m *EnvModel) Preference() settings.EnvironmentSettings {
	return m.Settings.Settings().Environment(m.id)
}

// UpdatePreference applies change to a copy of the settings of the environment
// and saves them.
func (m *EnvModel) UpdatePreference(change func(settings.EnvironmentSettings) settings.EnvironmentSettings) {
	m.Settings.Update(func(current settings.AppSettings) settings.AppSettings {
		preference := current.Environment(m.id)
		preference.ExtraEnvironment = maps.Clone(preference.ExtraEnvironment)
		preference.Projects = slices.Clone(preference.Projects)
		preference.IgnoredFindings = slices.Clone(preference.IgnoredFindings)
		preference.Groups = settings.CloneGroups(preference.Groups)
		if preference.ExtraEnvironment == nil {
			preference.ExtraEnvironment = map[string]string{}
		}
		current.SetEnvironment(m.id, change(preference))
		return current
	})
}

// PluginVariable returns the value that vfox runs with for an environment
// variable of a plugin, empty when the variable is not set.
func (m *EnvModel) PluginVariable(key string) string {
	return m.Preference().ExtraEnvironment[key]
}

// SetPluginVariable sets an environment variable that the profile lists, such
// as the download mirror of Node.js, and removes it for an empty value. The
// variable joins the extra environment of the environment, which every vfox
// process there runs with, so the settings page shows it among the others, and
// it belongs to the plugin whatever name vfox knows the plugin by. It refuses a
// variable the plugin does not read, and a value the variable does not take (a
// *profile.ValueError).
//
// Variables that look like plugin settings (VFOX_*, FLUTTER_*, mirrors) are
// also accepted without a curated profile when they name the plugin, as
// generic URL settings, so that third-party plugins need no code change for
// their mirrors.
func (m *EnvModel) SetPluginVariable(p profile.Profile, key, value string) error {
	variable, ok := p.Variable(key)
	if !ok {
		generic, isGeneric := profile.GenericVariableForPlugin(p.Plugin, key)
		if !isGeneric {
			return fmt.Errorf("%s does not read %s", p.Plugin, key)
		}
		variable = generic
	}
	if err := variable.Validate(value); err != nil {
		return err
	}
	value = strings.TrimSpace(value)
	m.UpdatePreference(func(current settings.EnvironmentSettings) settings.EnvironmentSettings {
		if value == "" {
			delete(current.ExtraEnvironment, key)
		} else {
			current.ExtraEnvironment[key] = value
		}
		return current
	})
	return nil
}

// Migrate queues `vfox migrate <directory>`, which moves the installed versions
// of the environment to directory, an absolute path there.
func (m *EnvModel) Migrate(directory string) (*VfoxTask, error) {
	command, err := m.Cli.Migrate(strings.TrimSpace(directory))
	if err != nil {
		return nil, err
	}
	return m.Run(command), nil
}

// Storage is where the versions of an environment are installed.
type Storage struct {
	// Path is the folder that vfox installs into.
	Path string `json:"path"`
	// Pending is the folder that an interrupted migration was moving them to,
	// empty where none is: running Migrate with it again finishes it.
	Pending string `json:"pending,omitempty"`
}

// Storage asks vfox where it installs the versions of the environment, until ctx
// is done.
func (m *EnvModel) Storage(ctx context.Context) (Storage, error) {
	files, goos, err := m.Vfox.Machine()
	if err != nil {
		return Storage{}, err
	}
	configured, err := m.Cli.WithContext(ctx).StoragePath()
	if err != nil {
		return Storage{}, err
	}
	root := vfox.InstallRoot(files, goos, vfox.VfoxEnvironment(m.Cli.LaunchConfig(), false), configured)
	storage := Storage{Path: root, Pending: vfox.PendingMigration(files, root)}
	// vfox writes its mark before it moves anything, and takes it away again as
	// it undoes a migration that is stopped: while a migration of the
	// application waits, runs or has not ended, none was interrupted. A task
	// that was cancelled ends once its process has, and stays listed until then.
	if slices.ContainsFunc(m.Tasks.Tasks(), func(task *VfoxTask) bool {
		return task.Command.Operation == vfox.OperationMigrate && !task.over()
	}) {
		storage.Pending = ""
	}
	return storage, nil
}

// VersionDirectories are the directories of a version that its plugin reports
// for build tools, each empty where it reports none.
type VersionDirectories struct {
	Include string `json:"include"`
	Lib     string `json:"lib"`
}

// SdkDirectories asks vfox for the include and lib directories of a version of
// sdk, which only a plugin with the Paths hook has (see
// SdkDetailController.ReportsDirectories), until ctx is done.
func (m *EnvModel) SdkDirectories(ctx context.Context, sdk, version string) (VersionDirectories, error) {
	cli := m.Cli.WithContext(ctx)
	include, err := cli.ReportedDirectory(vfox.IncludeDirectory, sdk, version)
	if err != nil {
		return VersionDirectories{}, err
	}
	lib, err := cli.ReportedDirectory(vfox.LibDirectory, sdk, version)
	if err != nil {
		return VersionDirectories{}, err
	}
	return VersionDirectories{Include: include, Lib: lib}, nil
}

// Run queues command and returns its task.
func (m *EnvModel) Run(command vfox.VfoxCommand) *VfoxTask {
	return m.Tasks.Enqueue(command)
}

// AddPluginFromSource adds a plugin from source, a URL or a `.zip` or `.lua`
// file of the machine of the application, optionally under alias.
//
// vfox reads a file of the machine of the application where it is; another
// environment gets a copy of it, which it cannot read otherwise. The copy is
// deleted once the task has finished, and a retry of the task copies the file
// again, as it is then. It returns an error if alias is not a valid plugin name,
// or if the environment cannot get the file; for another environment than the
// machine, it blocks while the file is copied.
//
// The copy is bound to the task when it is enqueued, so that a task which
// finishes immediately cannot outrun the registration of the copy.
func (m *EnvModel) AddPluginFromSource(source, alias string) (*VfoxTask, error) {
	if vfox.IsRemotePluginSource(source) {
		return m.AddPluginFromURL(source, alias)
	}
	// The alias is checked before anything is copied.
	if _, err := m.Cli.AddPlugin("", source, alias); err != nil {
		return nil, err
	}
	copyAgain := func() (vfox.VfoxCommand, func(), error) {
		files, temporary, err := m.temporaryDirectory()
		if err != nil {
			return vfox.VfoxCommand{}, nil, err
		}
		prepared, err := vfox.PreparePluginSource(files, source, temporary, !m.Local())
		if err != nil {
			return vfox.VfoxCommand{}, nil, err
		}
		command, err := m.Cli.AddPlugin("", prepared.Path, alias)
		if err != nil {
			prepared.Dispose()
			return vfox.VfoxCommand{}, nil, err
		}
		if !prepared.IsCopy() {
			return command, nil, nil
		}
		return command, prepared.Dispose, nil
	}
	command, finalizer, err := copyAgain()
	if err != nil {
		return nil, err
	}
	return m.Tasks.EnqueueWithRemake(command, finalizer, copyAgain), nil
}

// ErrNotURL reports that a plugin source is not a URL.
var ErrNotURL = errors.New("the plugin source is not a URL")

// AddPluginFromURL adds the plugin that vfox downloads from the URL source,
// optionally under alias. It reads no file of any machine, which is why the
// requests of other devices add plugins through it.
func (m *EnvModel) AddPluginFromURL(source, alias string) (*VfoxTask, error) {
	if !vfox.IsRemotePluginSource(source) {
		return nil, ErrNotURL
	}
	command, err := m.Cli.AddPlugin("", source, alias)
	if err != nil {
		return nil, err
	}
	return m.Run(command), nil
}

// maxKeptUpload is the largest plugin file that a task keeps, so that a retry of
// it can write the file again; the tasks that finished are kept too, up to fifty.
const maxKeptUpload = 4 << 20

// AddPluginUpload adds the plugin whose file, called name, holds content,
// optionally under alias, such as a file that a browser sent. vfox reads it from
// a new directory of its temporary directory, which is deleted once the task has
// finished; a retry of the task writes the file again, if it is no larger than
// maxKeptUpload.
func (m *EnvModel) AddPluginUpload(name string, content []byte, alias string) (*VfoxTask, error) {
	if _, err := m.Cli.AddPlugin("", core.CopyName(name), alias); err != nil {
		return nil, err
	}
	writeAgain := func() (vfox.VfoxCommand, func(), error) {
		files, temporary, err := m.temporaryDirectory()
		if err != nil {
			return vfox.VfoxCommand{}, nil, err
		}
		path, dispose, err := files.TemporaryCopy(temporary, name, content)
		if err != nil {
			return vfox.VfoxCommand{}, nil, fmt.Errorf("Cannot write the plugin file: %w", err) //nolint:staticcheck // Shown to the user as it is.
		}
		command, err := m.Cli.AddPlugin("", path, alias)
		if err != nil {
			dispose()
			return vfox.VfoxCommand{}, nil, err
		}
		return command, dispose, nil
	}
	command, finalizer, err := writeAgain()
	if err != nil {
		return nil, err
	}
	if len(content) > maxKeptUpload {
		// Too much to keep for a retry: the person sends it again.
		content = nil
		return m.Tasks.EnqueueWithRemake(command, finalizer, func() (vfox.VfoxCommand, func(), error) {
			return vfox.VfoxCommand{}, nil, errors.New("The plugin file is too large to keep for another try: send it again") //nolint:staticcheck // Shown to the user as it is.
		}), nil
	}
	return m.Tasks.EnqueueWithRemake(command, finalizer, writeAgain), nil
}

// temporaryDirectory is the temporary directory of vfox in the environment, with
// the files that it is in.
func (m *EnvModel) temporaryDirectory() (core.Files, string, error) {
	files, goos, err := m.Vfox.Machine()
	if err != nil {
		return nil, "", err
	}
	return files, vfox.VfoxTemporaryDirectory(files, goos, vfox.VfoxEnvironment(m.Cli.LaunchConfig(), false)), nil
}

func (m *EnvModel) onVfoxChanged() {
	// A probe that runs says when it ends what the data is to be read from.
	if m.Vfox.Checking() {
		return
	}
	availability := m.Vfox.Availability()
	m.mu.Lock()
	changed := availability != m.lastAvailability
	m.lastAvailability = availability
	if changed {
		// Another vfox, or another configuration of it, may answer now.
		m.config = nil
	}
	m.mu.Unlock()
	if !changed {
		return
	}
	// What was found was found by the vfox that was there.
	m.System.reset()
	if availability != VfoxReady {
		// Nor is a vfox that cannot be used, or is too old, asked for its report.
		m.Doctor.Reset()
	}
	if !availability.Usable() {
		return
	}
	m.Installed.Load()
	if m.Registry.HasValue() || m.Registry.Error() != nil {
		m.Registry.Load()
	}
	if m.VfoxConfig.HasValue() || m.VfoxConfig.Error() != nil {
		m.VfoxConfig.Load()
	}
	m.reloadDoctor()
	// The activation of Nushell puts the vfox in use on its PATH.
	m.RefreshShells()
	m.Projects.reload()
}

// onConfigSaved notes that the application wrote the configuration of vfox, so
// that the load that follows counts as a change.
func (m *EnvModel) onConfigSaved() {
	m.mu.Lock()
	m.saved = true
	m.mu.Unlock()
}

// onConfigLoaded looks again at what the configuration of vfox changes, such as
// the findings that are ignored and where the SDKs are kept, once it changed.
func (m *EnvModel) onConfigLoaded() {
	if m.VfoxConfig.IsLoading() {
		return
	}
	entries, ok := m.VfoxConfig.Value()
	if !ok {
		return
	}
	m.mu.Lock()
	changed := m.saved || m.config != nil && !slices.Equal(m.config, entries)
	m.config, m.saved = slices.Clone(entries), false
	m.mu.Unlock()
	if changed {
		m.reloadDoctor()
		m.System.invalidate()
	}
}

func (m *EnvModel) onSettingsChanged() {
	current := m.Preference()
	m.mu.Lock()
	previous := m.applied
	m.mu.Unlock()
	// Before the first apply, Start applies the settings itself.
	if previous == nil || previous.SameLaunch(current) {
		return
	}
	go m.applySettings()
}

// start applies the settings of the machine of the application as Workspace.Start
// loads them. A page may have probed vfox before, as the window opens while Start
// runs: it probed the vfox that the application starts with (newLocalModel), which
// the settings launch too where they name no other and give it no environment.
// What that probe found then stays, with what was read of that vfox: the probe and
// the reads, the looks for the SDKs of the system among them, ran again else, and
// what the window showed of them went and came back. Where the settings launch
// another vfox, or launch it otherwise, that one is probed at once, as for a change
// of them: what the probe before found would else stay, such as a vfox that is not
// installed, until the person checked it again.
func (m *EnvModel) start() {
	probed := m.Vfox.Availability() != VfoxUnknown
	if probed && m.Preference().SameLaunch(settings.EnvironmentSettings{}) {
		m.configuring.Lock()
		defer m.configuring.Unlock()
		current := m.Preference()
		current.ExtraEnvironment = maps.Clone(current.ExtraEnvironment)
		m.mu.Lock()
		m.applied = &current
		m.mu.Unlock()
		return
	}
	m.configure()
	if probed {
		go m.Vfox.Check()
	}
}

func (m *EnvModel) applySettings() {
	m.configure()
	// The executable or the environment may have changed: re-probe at once. The
	// first probe, by contrast, waits for the first page that needs vfox, and so
	// does that of an environment that nothing was asked of yet.
	if m.Local() || m.Vfox.Availability() != VfoxUnknown {
		m.Vfox.Check()
	}
}

// configure points the vfox client at the stored settings. It never spawns
// vfox: locating the executable only searches the file system.
func (m *EnvModel) configure() {
	m.configuring.Lock()
	defer m.configuring.Unlock()
	current := m.Preference()
	current.ExtraEnvironment = maps.Clone(current.ExtraEnvironment)
	m.mu.Lock()
	m.applied = &current
	// Force a reload of the dependent data even if vfox stays available.
	m.lastAvailability = VfoxUnknown
	m.mu.Unlock()
	m.Vfox.Configure(current)
}

func (m *EnvModel) onTaskFinished(task *VfoxTask) {
	defer m.linkPending(task)
	if task.Status() == TaskCancelled {
		if _, started := task.StartedAt(); !started {
			return
		}
	}
	// The list is read before what else the task changed, which waits for it.
	m.Installed.Load()
	m.System.taskFinished(task.Command)
	m.reloadDoctor()
	m.Projects.reload()
	// A migration writes storage.sdkPath.
	if task.Command.Operation == vfox.OperationMigrate && (m.VfoxConfig.HasValue() || m.VfoxConfig.Error() != nil) {
		m.VfoxConfig.Load()
	}
}

func (m *EnvModel) dispose() {
	for _, stop := range m.stops {
		stop()
	}
	m.Installed.Dispose()
	m.Registry.Dispose()
	m.VfoxConfig.Dispose()
	m.Doctor.Dispose()
	m.Shells.Dispose()
	m.Projects.dispose()
	m.System.dispose()
	m.Installer.Dispose()
	m.Notices.dispose()
	m.Vfox.Dispose()
}
