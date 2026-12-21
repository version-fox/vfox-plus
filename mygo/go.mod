module github.com/version-fox/vfox-plus/mygo

go 1.27.5

require (
	// Reads the .vfox.toml of a project as vfox does, which reads it with the
	// same library (MIT; see docs/en/dev/architecture.md#dependencies).
	github.com/BurntSushi/toml v1.6.0
	github.com/ebitengine/purego v0.11.3
	github.com/egoist/mygo v1.0.0-beta.14
	github.com/godbus/dbus/v5 v5.2.4
	// Takes the lock of the tasks across processes, and waits for it so that
	// cancelling a task can end the wait. It meets the second rule of "Choosing
	// a dependency" (Nodra, the state library of awesomemygo.dev, depends on it),
	// not the first (775 stars); its five files start no process and open no
	// socket (BSD-3-Clause; see
	// docs/en/dev/architecture.md#choosing-a-dependency).
	github.com/gofrs/flock v0.13.2
	// Reads the QR code of a picture for the phone app to pair with (MIT; see
	// docs/en/dev/architecture.md#dependencies).
	github.com/makiuchi-d/gozxing v0.1.2-0.20250720151325-95e256b768ac
	// Validates the plugin profiles against shared/profile/schema.json in
	// `vfxtool profile lint` (core/profile/cmd/profilelint); the application
	// never builds it. It meets the first rule of "Choosing a dependency"
	// (1,304 stars, v6.0.3 released on 2026-08-06, imported by 2,581 packages
	// on pkg.go.dev and 821 more for v5); it starts no process and opens no
	// socket, and the lint lets it load no document but the schema
	// (Apache-2.0; see docs/en/dev/architecture.md#choosing-a-dependency).
	github.com/santhosh-tekuri/jsonschema/v6 v6.0.3
	// Encodes the pairing link of the settings as a QR code for the phone app
	// to scan (MIT; see docs/en/dev/architecture.md#dependencies).
	github.com/skip2/go-qrcode v0.0.0-20200617195104-da1b6568686e
	// The SSH servers of the tests, which the OpenSSH client of each system
	// signs in to; the application never builds it (BSD; same section of the
	// architecture).
	golang.org/x/crypto v0.62.0
	// The Windows calls that the standard syscall package lacks: the job
	// objects that end the processes of a task, and the registry (BSD; same
	// section of the architecture).
	golang.org/x/sys v0.51.0
)

require (
	github.com/ProtonMail/go-crypto v1.5.2 // indirect
	github.com/cloudflare/circl v1.6.5 // indirect
	github.com/dlclark/regexp2 v1.12.0 // indirect
	github.com/go-text/typesetting v0.3.5 // indirect
	github.com/go-text/typesetting-utils v0.0.0-20261009215314-bb530f4842f3 // indirect
	github.com/klauspost/compress v1.21.0 // indirect
	github.com/ulikunitz/xz v0.5.18 // indirect
	go.digitalxero.dev/rpm v0.3.4 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	golang.org/x/image v0.49.0 // indirect
	golang.org/x/net v0.65.0 // indirect
	golang.org/x/text v0.45.0 // indirect
	golang.org/x/xerrors v0.0.0-20240903120638-7835f813f4da // indirect
)

tool github.com/egoist/mygo/cmd/mygo
