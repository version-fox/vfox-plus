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

package app

import (
	"context"
	"errors"
	"net/url"
	"sync"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core/notice"
	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/phone/pairing"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/phone/store"
)

// Service is the connection of the phone to its computer, and the data that the
// window shows from it.
//
// Threads. Every method may be called from any goroutine. The window calls the
// read methods on the main thread, every frame: they never wait for the network.
// A read that finds a resource out of date starts its load on a goroutine of its
// own, and the window is asked for a frame (SetNotify) when the load ends; the
// next frame reads the new value. The calls that change the computer (the methods
// that return an error) wait for the network, so they run on a goroutine: Do does
// that, and reports their errors to the window as Notices.
//
// Freshness. A resource is loaded when it is first read, and again when it is read
// after it was marked out of date: by an event of the computer, by a change that
// the phone made, or by Refresh. A failed load is not repeated by reads, which
// keeps a frame from making requests; Refresh, or an event, makes the next read
// load it again. The resource keeps its last value while it loads again.
//
// Lifecycle. Run keeps the connection while the app lives. Suspend and Resume
// follow the app going to the background and coming back: the event stream and
// the calls in flight end at Suspend, but for a renewal of the session, whose
// answer is read and saved, and Resume connects again and marks every resource
// out of date. The session at the computer is renewed when the app starts and
// every time it comes back, before the stream opens, and every six hours while it
// stays (see service_renew.go).
type Service struct {
	servers    store.ServerStore
	sessions   store.SessionStore
	retryDelay time.Duration
	// silence is how long the event stream may say nothing, zero for
	// remote.EventSilence (see Options).
	silence time.Duration

	// kick wakes the loop of Run, which looks again at the state of the connection.
	kick chan struct{}

	// storeMu makes a pairing, a disconnection and a renewal write the saved
	// computer and its session one at a time. It is taken before mu and never with
	// mu held, so that the stores are written without the lock that the window
	// reads the service by every frame.
	storeMu sync.Mutex

	// mu guards every field below. No network call is made with mu held, and the
	// window is never called with it held (see notify).
	mu sync.Mutex
	// loads is the clock of the service: it numbers the loads of the resources as they begin (see Resource), across the entries
	// that the service drops and makes again, and the writes of the computer as it takes them, and the answers of those (see tick).
	loads uint64
	// onChange asks the window for a frame; see SetNotify.
	onChange   func()
	state      Session
	cause      error
	server     store.Record
	client     *remote.Client
	foreground bool
	// reqCtx is the context of the calls and the loads. It ends when the app goes
	// to the background, which cancels them; reqCancel ends it.
	reqCtx    context.Context
	reqCancel context.CancelFunc
	// stopStream ends the event stream of the loop of Run, and is nil when there
	// is none.
	stopStream context.CancelFunc
	notices    []Notice
	// renew is the renewal of the session at the computer.
	renew renewal

	settings *entry[remote.AppSettings]
	web      *entry[remote.WebState]
	// devices are the devices that are paired with the computer, which its environments share.
	devices *entry[[]remote.Device]
	// resumes counts the times that the app came back from the background (see Resumes).
	resumes int
	// environment is the ID of the environment whose vfox the phone shows, empty
	// for the computer.
	environment string
	// computer counts the computers that the phone has shown, so that Place tells
	// one from the next.
	computer int
	// lostComputer is the computer (Place.Computer) that the phone had last, 0 before it lost one: the person left it (Disconnect), or it
	// let the phone go (dropLocked). While the phone has none, what is asked of it says which of the two (unsentLocked).
	lostComputer int
	environments *entry[remote.Environments]
	inventory    *entry[remote.Inventory]
	tasks        *entry[[]remote.Task]
	probe        *entry[Candidate]
	probeKey     string
	task         cache[int, remote.Task]
	logs         cache[int, string]
	doctors      cache[doctorKey, remote.DoctorReport]
	profiles     cache[string, *remote.Profile]
	versions     cache[versionsKey, []remote.AvailableVersion]
	aliases      cache[string, []remote.VersionAlias]
	infos        cache[string, remote.PluginInfo]
	projects     *entry[remote.Projects]
	// inventoryAnew names the sections of the inventory that the computer loads
	// again at the next read of it.
	inventoryAnew []string
	// projectsAnew says that the next read of the projects has the computer ask
	// vfox about them again (RefreshProjects).
	projectsAnew bool
	// pictures is what the pictures of the overview show.
	pictures   *entry[scene.Scene]
	detections cache[string, remote.Detection]
	// shells are the shells of the chosen environment, and system the SDKs of its
	// system; the flags have the computer look again at the next read.
	shells                 *entry[remote.Shells]
	system                 *entry[remote.System]
	shellsAnew, systemAnew bool
	// journal is what needs attention in the chosen environment, and what stopped to, as the computer lists it, and book the
	// marks of them that the computer has not answered (see service_notices.go).
	journal *entry[notice.Snapshot]
	book    *noticeBook
	// storage is where vfox installs the versions of the chosen environment.
	storage *entry[remote.Storage]
	// moves are the tasks that move the versions and have not ended, as the list of tasks had them last (see followMoves).
	moves []int
	// installers are where installing vfox stands, and offers whether the computer
	// installs it at all, by environment (see Installer and CanInstallVfox).
	installers cache[string, remote.Installer]
	offers     cache[string, bool]
	// seen are the failed tasks that the person has seen (see Unseen).
	seen map[TaskIdentity]bool
	// asking are the tasks that the phone has asked for and that the computer has not answered yet, and configWrites counts
	// the changes of the configuration of vfox that it has asked for (see Asking and ConfigWrites).
	asking       []*askedTask
	configWrites map[configKey]int
}

// DefaultRetryDelay is the pause between two tries to reach the computer, after
// its event stream broke.
const DefaultRetryDelay = 3 * time.Second

// maxNotices bounds the notices that wait for the window; the oldest go first.
const maxNotices = 32

// Limits of the keyed caches: how many entries each keeps. A full log of a task is
// the largest answer of the API, so its cache is the smallest.
const (
	taskLimit     = 32
	logLimit      = 4
	doctorLimit   = 8
	profileLimit  = 32
	versionsLimit = 16
	aliasLimit    = 32
	infoLimit     = 32
	detectLimit   = 16
	// installerLimit is how many environments' installations of vfox are kept.
	installerLimit = 8
)

// doctorKey and versionsKey are the keys of the caches that depend on more than
// one name.
type doctorKey struct{ sdk, version string }

type versionsKey struct{ name, search string }

// Options configures a Service.
type Options struct {
	// Servers keeps the saved computer.
	Servers store.ServerStore
	// Sessions keeps the session of the saved computer.
	Sessions store.SessionStore
	// RetryDelay is the pause between two tries to reach the computer; zero means
	// DefaultRetryDelay.
	RetryDelay time.Duration
	// EventSilence is how long the event stream of the computer may say nothing before
	// the computer is taken for unreachable; zero means remote.EventSilence. It is for
	// the tests, which cannot wait a minute.
	EventSilence time.Duration
	// RenewEvery is how often a phone that stays in the foreground renews its
	// session at the computer; zero means DefaultRenewEvery.
	RenewEvery time.Duration
	// RenewRetry is how soon a renewal that did not work is tried again; zero
	// means DefaultRenewRetry. The tests shorten it and RenewEvery.
	RenewRetry time.Duration
}

// Status is the connection of the phone to its computer.
type Status struct {
	// Session is the state of the connection.
	Session Session
	// Server is the saved computer. It is the zero record when none is saved.
	Server store.Record
	// Cause is the error that the last try met, or nil. For a damaged saved
	// record it is the error of loading it.
	Cause error
}

// Place is the computer that the phone is paired with, and the environment of it
// that it shows: what a dialog of the window acts on. Two places are equal only
// while the phone shows the same of both: a new pairing, with the same computer
// too, the end of the connection and another environment make another place.
type Place struct {
	// Computer counts the computers that the phone has shown. It grows when the
	// phone pairs, disconnects, or the computer no longer accepts it.
	Computer int
	// Environment is the ID of the environment that is shown.
	Environment string
}

// Candidate is a computer that the user is about to pair with: the link that
// names it, and the certificate that it presents now, with its fingerprint. The
// user compares the fingerprint with the one that the computer shows, before Pair
// trusts the certificate.
type Candidate struct {
	Link        pairing.Link
	Fingerprint string
	// Certificate is the DER encoding of the certificate that has the fingerprint:
	// the one that Pair trusts, when the user has compared it, and no other.
	Certificate []byte
	// SystemTrusted reports whether the system's roots verify the certificate for
	// the address. A desktop's own certificate is not, so the user's comparison of
	// the fingerprint is what decides, and Pair pins the certificate. One that the
	// roots vouch for is not pinned: it may be renewed, and the roots go on
	// vouching for the renewal.
	SystemTrusted bool
}

// Notice is the error of a call that Do ran in the background, for the window to
// show to the user.
type Notice struct {
	Kind Kind
	Err  error
}

// NewService returns the service of the saved computer. It reads the saved record
// and session, and decides the first state from them, without a network call: a
// saved computer with a session is Connecting, which Run checks; a saved computer
// without one needs pairing; nothing saved is Unpaired.
func NewService(opts Options) (*Service, error) {
	if opts.Servers == nil || opts.Sessions == nil {
		return nil, errors.New("the service needs a store of the computer and one of the session")
	}
	delay := opts.RetryDelay
	if delay <= 0 {
		delay = DefaultRetryDelay
	}
	s := &Service{
		servers:    opts.Servers,
		sessions:   opts.Sessions,
		retryDelay: delay,
		silence:    opts.EventSilence,
		kick:       make(chan struct{}, 1),
		state:      Unpaired,
		foreground: true,
		renew:      newRenewal(opts),
	}
	s.reqCtx, s.reqCancel = context.WithCancel(context.Background())
	s.resetCachesLocked()
	s.restore()
	return s, nil
}

// restore decides the first state from what is saved. It runs before the service
// is shared, so it does not take the lock.
func (s *Service) restore() {
	record, err := s.servers.Load()
	switch {
	case err == nil:
	case errors.Is(err, store.ErrNoRecord), errors.Is(err, store.ErrCorrupt):
		// A session without its computer is of no use: the next pairing saves a new
		// one. A damaged record is replaced by the next save, as an empty one is.
		_ = s.sessions.Forget()
		if errors.Is(err, store.ErrCorrupt) {
			s.cause = err
		}
		return
	default:
		s.cause = err
		return
	}
	s.server = record
	session, err := s.sessions.Load()
	if err != nil {
		// The computer is saved, so the pairing page can offer it, but no session is.
		s.state = NeedsPairing
		if !errors.Is(err, store.ErrNoSession) {
			s.cause = err
		}
		return
	}
	base, err := url.Parse(record.Base)
	var client *remote.Client
	if err == nil {
		var pinned []byte
		if pinned, err = record.PinnedCertificate(); err == nil {
			client, err = remote.New(base, pinned, session)
		}
	}
	if err != nil {
		s.state, s.cause = NeedsPairing, err
		return
	}
	s.client, s.state = s.silent(client), Connecting
}

// silent gives client the silence of the event stream that the service was made with.
func (s *Service) silent(client *remote.Client) *remote.Client {
	if s.silence > 0 {
		return client.WithEventSilence(s.silence)
	}
	return client
}

// SetNotify sets the function that asks the window for a frame after the state
// changed. It is called from the goroutines that make the change, never with the
// lock of the service held, so it must be safe to call from any goroutine: the
// window's Invalidate is. A nil function sets none.
func (s *Service) SetNotify(notify func()) {
	s.mu.Lock()
	s.onChange = notify
	s.mu.Unlock()
}

// notify asks the window for a frame. The caller does not hold s.mu.
func (s *Service) notify() {
	s.mu.Lock()
	notify := s.onChange
	s.mu.Unlock()
	if notify != nil {
		notify()
	}
}

// Status returns the connection of the phone. The window reads it each frame.
func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Status{Session: s.state, Server: s.server, Cause: s.cause}
}

// Refresh marks every resource out of date: each is loaded again the next time it
// is read, and the computer asks vfox again about the installed plugins and the
// projects. A connection that broke is tried again at once. The window uses it for
// its refresh buttons.
func (s *Service) Refresh() { s.refresh("installed") }

// RefreshRegistry is Refresh, with the computer reading the plugin registry again
// as well.
func (s *Service) RefreshRegistry() { s.refresh("installed", "registry") }

func (s *Service) refresh(sections ...string) {
	s.mu.Lock()
	s.markAllLocked()
	s.inventoryAnew, s.projectsAnew, s.shellsAnew = sections, true, true
	s.kickLocked()
	s.mu.Unlock()
	s.notify()
}

// RefreshDetection has the computer look again for what the plugin name finds.
func (s *Service) RefreshDetection(name string) {
	s.touch(func() { s.detections.mark(func(key string) bool { return key == name }) })
}

// undoTimeout is how long the calls of an Undo have, all of them together: the computer gives any one of them two minutes.
const undoTimeout = 5 * time.Minute

// DoUndo is Do for an Undo, which goes on while the app is in the background, unlike the other calls: the person may leave as
// soon as they have pressed it, and what was not written then would be left as it is, and what the computer did not take back
// unsaid, without a word. Its context ends after undoTimeout. A computer that the phone has left is sent nothing all the same
// (see callThere).
func (s *Service) DoUndo(fn func(ctx context.Context) error) {
	s.mu.Lock()
	calls := s.reqCtx
	s.mu.Unlock()
	go func() {
		ctx, cancel := undoContext(calls)
		defer cancel()
		s.report(fn(ctx))
	}()
}

// undoContext is the context of an Undo that is made while calls is the one of the other calls: it is not cancelled with them,
// as Suspend cancels them, and it is over after undoTimeout.
func undoContext(calls context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(calls), undoTimeout)
}

// Do runs fn on a goroutine, with the request context of the service, and reports
// its error to the window as a Notice. It is for the calls that change the
// computer, which wait for the network. The error of a call that the app's
// suspension cancelled is not reported.
func (s *Service) Do(fn func(ctx context.Context) error) {
	s.mu.Lock()
	ctx := s.reqCtx
	s.mu.Unlock()
	go func() { s.report(fn(ctx)) }()
}

// report makes the error of a call a Notice for the window to show, unless the call did not fail or the app's suspension
// cancelled it.
func (s *Service) report(err error) {
	kind := KindOf(err)
	if err == nil || kind == KindCanceled {
		return
	}
	s.mu.Lock()
	s.notices = append(s.notices, Notice{Kind: kind, Err: err})
	if len(s.notices) > maxNotices {
		s.notices = s.notices[len(s.notices)-maxNotices:]
	}
	s.mu.Unlock()
	s.notify()
}

// TakeNotices returns the notices that Do made, oldest first, and forgets them.
// The window takes them on the main thread, once a frame.
func (s *Service) TakeNotices() []Notice {
	s.mu.Lock()
	defer s.mu.Unlock()
	notices := s.notices
	s.notices = nil
	return notices
}

// Run keeps the connection to the computer while ctx lasts. It checks a saved
// session once, follows the events of the computer, and when the stream breaks,
// tries again after the retry delay. It waits while the app is in the background
// or the phone has no computer, and it returns when ctx ends, which also ends the
// calls in flight. Run is called once, on a goroutine of its own.
func (s *Service) Run(ctx context.Context) {
	defer s.stop()
	s.mu.Lock()
	s.renew.app = ctx
	s.mu.Unlock()
	for ctx.Err() == nil {
		s.renewBeforeStream(ctx)
		client, stream, cancel := s.beginStream(ctx)
		if client == nil {
			s.wait(ctx, 0)
			continue
		}
		err := s.follow(client, stream)
		// The stream is judged before it is cancelled here: a stream that ended on its
		// own must not look as if it was stopped on purpose.
		retry := s.lost(client, err, stream)
		cancel()
		s.endStream()
		if retry {
			s.wait(ctx, s.retryDelay)
		}
	}
}

// beginStream returns the client to follow with the context of its stream, and the
// function that ends the stream. The stream ends with ctx, and when a suspension or
// a new pairing stops it (stopStreamLocked). It returns a nil client when there is
// nothing to follow: no computer, or the app is in the background.
func (s *Service) beginStream(ctx context.Context) (*remote.Client, context.Context, context.CancelFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.client == nil || !s.foreground {
		return nil, nil, nil
	}
	stream, cancel := context.WithCancel(ctx)
	s.stopStream = cancel
	return s.client, stream, cancel
}

// endStream forgets the stream that ended, which the loop of Run started.
func (s *Service) endStream() {
	s.mu.Lock()
	s.stopStream = nil
	s.mu.Unlock()
}

// follow checks a saved computer that has not been checked yet, and then follows
// its events until the stream ends. It returns the error that ended the stream,
// nil when the computer closed it.
func (s *Service) follow(client *remote.Client, stream context.Context) error {
	s.mu.Lock()
	checking := s.state == Connecting && s.client == client
	s.mu.Unlock()
	if checking {
		settings, err := client.Settings(stream)
		if err != nil {
			return err
		}
		s.mu.Lock()
		if s.client == client {
			// These are the computer's settings, which another environment chosen
			// meanwhile does not show.
			if s.environment == "" {
				set(s.settings, settings)
			}
			s.state, s.cause = Paired, nil
		}
		s.mu.Unlock()
		s.notify()
	}
	return client.Events(stream, func(kind, environment string) { s.onEvent(client, kind, environment) })
}

// lost reports whether the loop tries again after the stream of client ended with
// err. A stream that was stopped on purpose, by a suspension or a new pairing, broke
// nothing. A computer that refuses the session or changed its certificate is not
// tried again on a timer: its state says what is wrong. Any other end makes the
// phone Unreachable.
func (s *Service) lost(client *remote.Client, err error, stream context.Context) bool {
	s.mu.Lock()
	retry := false
	if stream.Err() == nil && s.client == client {
		s.observeLocked(client, err)
		if s.client == client {
			s.state, s.cause = Unreachable, err
			retry = true
		}
	}
	s.mu.Unlock()
	s.notify()
	return retry
}

// wait returns when ctx ends, when the loop is kicked, or after delay, which is no
// wait at all when it is zero.
func (s *Service) wait(ctx context.Context, delay time.Duration) {
	var later <-chan time.Time
	if delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		later = timer.C
	}
	select {
	case <-ctx.Done():
	case <-s.kick:
	case <-later:
	}
}

// stop ends the calls and the stream: the app is leaving.
func (s *Service) stop() {
	s.mu.Lock()
	s.reqCancel()
	s.stopStreamLocked()
	s.stopRenewalLocked()
	s.mu.Unlock()
}

// Suspend is called when the app goes to the background. The event stream ends and
// the calls in flight are cancelled, but for those of an Undo (DoUndo); the loads that they were are read again after
// Resume, when the resources are read next. A renewal of the session that is under
// way goes on, as the computer has replaced the session already (see
// service_renew.go).
func (s *Service) Suspend() {
	s.mu.Lock()
	s.foreground = false
	s.reqCancel()
	s.stopStreamLocked()
	s.stopRenewalLocked()
	s.kickLocked()
	s.mu.Unlock()
}

// Resume is called when the app comes back to the foreground. The connection is
// made again, with a session that is renewed first, and every resource is marked
// out of date, since events may have been missed while the app was away.
func (s *Service) Resume() {
	s.mu.Lock()
	if !s.foreground {
		s.foreground = true
		s.resumes++
		s.reqCtx, s.reqCancel = context.WithCancel(context.Background())
		s.renew.wanted = true
	}
	s.markAllLocked()
	s.kickLocked()
	s.mu.Unlock()
	s.notify()
}

// Resumes counts the times that the app came back from the background, which Resume does. The resources that the app's going
// there cancelled are loaded again by themselves, as Resume marks them out of date; what a screen asked for in a call of its own, as a
// dialog that has the computer make a link, is asked for again by the screen once the count has grown.
func (s *Service) Resumes() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.resumes
}

// observeLocked ends the connection when the answer of the computer says that it
// no longer accepts the phone, or that its certificate is not the paired one. The
// record stays saved. client is the connection that made the call, and an answer
// about a connection that was replaced is no news. The caller holds s.mu.
func (s *Service) observeLocked(client *remote.Client, err error) {
	if err == nil || client == nil || client != s.client {
		return
	}
	switch {
	case errors.Is(err, remote.ErrUnpaired):
		s.dropLocked(NeedsPairing, err)
	case errors.Is(err, remote.ErrCertificateChanged):
		s.dropLocked(CertificateChanged, err)
	}
}

// dropLocked forgets the client and ends its stream. The caller holds s.mu.
func (s *Service) dropLocked(state Session, cause error) {
	s.stopStreamLocked()
	s.stopRenewalLocked()
	s.client = nil
	s.lostComputer = s.computer
	s.computer++
	s.state, s.cause = state, cause
	s.kickLocked()
}

// stopStreamLocked ends the event stream, if there is one. The caller holds s.mu.
func (s *Service) stopStreamLocked() {
	if s.stopStream != nil {
		s.stopStream()
		s.stopStream = nil
	}
}

// kickLocked wakes the loop of Run, without waiting. The caller holds s.mu.
func (s *Service) kickLocked() {
	select {
	case s.kick <- struct{}{}:
	default:
	}
}

// resetCachesLocked forgets every resource, and chooses the computer. The
// resources of one computer are not those of another, which is another Place. The
// caller holds s.mu, or the service is not shared yet.
func (s *Service) resetCachesLocked() {
	s.computer++
	s.environment = ""
	s.web = &entry[remote.WebState]{}
	s.devices = &entry[[]remote.Device]{}
	s.environments = &entry[remote.Environments]{}
	s.tasks = &entry[[]remote.Task]{}
	s.task = newCache[int, remote.Task](taskLimit)
	s.logs = newCache[int, string](logLimit)
	s.installers = newCache[string, remote.Installer](installerLimit)
	s.offers = newCache[string, bool](installerLimit)
	s.seen = map[TaskIdentity]bool{}
	s.resetEnvironmentLocked()
}

// resetEnvironmentLocked forgets the resources of an environment: another one has
// others. The caller holds s.mu, or the service is not shared yet.
func (s *Service) resetEnvironmentLocked() {
	s.settings = &entry[remote.AppSettings]{}
	s.inventory = &entry[remote.Inventory]{}
	s.doctors = newCache[doctorKey, remote.DoctorReport](doctorLimit)
	s.profiles = newCache[string, *remote.Profile](profileLimit)
	s.versions = newCache[versionsKey, []remote.AvailableVersion](versionsLimit)
	s.aliases = newCache[string, []remote.VersionAlias](aliasLimit)
	s.infos = newCache[string, remote.PluginInfo](infoLimit)
	s.projects = &entry[remote.Projects]{}
	s.pictures = &entry[scene.Scene]{}
	s.detections = newCache[string, remote.Detection](detectLimit)
	s.shells, s.system = &entry[remote.Shells]{}, &entry[remote.System]{}
	s.shellsAnew, s.systemAnew = false, false
	// The marks that wait for the computer, of the environment that was shown, go on with their own book: what they were
	// made for does not show any more.
	s.journal, s.book = &entry[notice.Snapshot]{}, &noticeBook{}
	s.storage = &entry[remote.Storage]{}
}

// markAllLocked marks every resource out of date. The caller holds s.mu.
func (s *Service) markAllLocked() {
	s.settings.dirty = true
	s.web.dirty = true
	s.devices.dirty = true
	s.environments.dirty = true
	s.inventory.dirty = true
	s.tasks.dirty = true
	s.task.mark(nil)
	s.logs.mark(nil)
	s.doctors.mark(nil)
	s.profiles.mark(nil)
	s.versions.mark(nil)
	s.aliases.mark(nil)
	s.infos.mark(nil)
	s.projects.dirty = true
	s.pictures.dirty = true
	s.detections.mark(nil)
	s.shells.dirty = true
	s.system.dirty = true
	s.journal.dirty = true
	s.storage.dirty = true
	s.installers.mark(nil)
	s.offers.mark(nil)
}
