module github.com/version-fox/vfox-plus/shared/tooling

go 1.27.4

require (
	// Starts Chrome and speaks the DevTools Protocol for the screenshots of
	// `vfxtool webheap` (MIT;
	// see docs/en/dev/architecture.md#dependencies).
	github.com/chromedp/cdproto v0.160.4
	github.com/chromedp/chromedp v0.24.0
	github.com/godbus/dbus/v5 v5.2.4
	github.com/google/go-github/v93 v93.0.0
	github.com/google/go-licenses/v2 v2.0.1
	github.com/goreleaser/nfpm/v2 v2.49.0
	github.com/hashicorp/go-getter/v2 v2.2.6
	// Reads the paths that a workflow runs on for `vfxtool check-ci`, which the
	// release asks for (MIT and Apache-2.0; see
	// docs/en/dev/architecture.md#dependencies).
	go.yaml.in/yaml/v3 v3.0.6
	golang.org/x/image v0.48.0
	// The Windows calls of `vfxtool sign-msix`: the token for the elevation, the
	// certificate store of the machine, the wait for the elevated copy (BSD-3-Clause;
	// see docs/en/dev/architecture.md#dependencies).
	golang.org/x/sys v0.50.0
	// The parser of the coverage profiles for `vfxtool coverage` (BSD-3-Clause;
	// same section).
	golang.org/x/tools v0.53.0
)

require (
	dario.cat/mergo v1.0.2 // indirect
	github.com/AlekSi/pointer v1.2.0 // indirect
	github.com/Masterminds/goutils v1.1.1 // indirect
	github.com/Masterminds/semver/v3 v3.5.0 // indirect
	github.com/Masterminds/sprig/v3 v3.3.0 // indirect
	github.com/Microsoft/go-winio v0.6.4 // indirect
	github.com/ProtonMail/go-crypto v1.5.2 // indirect
	github.com/ProtonMail/gopenpgp/v2 v2.11.1 // indirect
	github.com/bgentry/go-netrc v0.0.0-20140422174119-9fd32a8b3d3d // indirect
	github.com/blakesmith/ar v0.0.0-20190502131153-809d4375e1fb // indirect
	github.com/cloudflare/circl v1.6.5 // indirect
	github.com/cyphar/filepath-securejoin v0.7.0 // indirect
	github.com/davecgh/go-spew v1.1.1 // indirect
	github.com/elazarl/goproxy v1.9.4 // indirect
	github.com/emirpasic/gods v1.18.1 // indirect
	github.com/go-git/gcfg v1.5.1-0.20230307220236-3a3c6141e376 // indirect
	github.com/go-git/go-billy/v5 v5.9.2 // indirect
	github.com/go-git/go-git/v5 v5.19.3 // indirect
	github.com/go-json-experiment/json v1.27.2 // indirect
	github.com/go-logr/logr v1.4.4 // indirect
	github.com/gobwas/glob v0.2.3 // indirect
	github.com/golang/groupcache v0.0.0-20241129210726-2c02b8208cf8 // indirect
	github.com/google/go-querystring v1.2.0 // indirect
	github.com/google/licenseclassifier/v2 v2.0.0 // indirect
	github.com/google/martian/v3 v3.3.3 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/gopherjs/gopherjs v1.21.0 // indirect
	github.com/goreleaser/chglog v0.7.5 // indirect
	github.com/goreleaser/fileglob v1.4.1 // indirect
	github.com/hashicorp/errwrap v1.1.0 // indirect
	github.com/hashicorp/go-cleanhttp v0.5.2 // indirect
	github.com/hashicorp/go-multierror v1.1.1 // indirect
	github.com/hashicorp/go-safetemp v1.0.0 // indirect
	github.com/hashicorp/go-version v1.9.0 // indirect
	github.com/huandu/xstrings v1.6.3 // indirect
	github.com/jbenet/go-context v0.0.0-20150711004518-d14ea06fba99 // indirect
	github.com/kevinburke/ssh_config v1.6.0 // indirect
	github.com/klauspost/compress v1.20.4 // indirect
	github.com/mitchellh/copystructure v1.2.0 // indirect
	github.com/mitchellh/go-homedir v1.1.0 // indirect
	github.com/mitchellh/go-testing-interface v1.14.1 // indirect
	github.com/mitchellh/reflectwalk v1.0.2 // indirect
	github.com/onsi/gomega v1.44.0 // indirect
	github.com/pjbgf/sha1cd v0.7.0 // indirect
	github.com/rogpeppe/go-internal v1.16.0 // indirect
	github.com/sergi/go-diff v1.4.0 // indirect
	github.com/shopspring/decimal v1.6.0 // indirect
	github.com/skeema/knownhosts v1.3.3 // indirect
	github.com/smarty/assertions v1.16.0 // indirect
	github.com/spf13/cast v1.10.0 // indirect
	github.com/ulikunitz/xz v0.5.17 // indirect
	github.com/xanzy/ssh-agent v0.3.3 // indirect
	gitlab.com/digitalxero/go-conventional-commit v1.0.7 // indirect
	go.mozilla.org/pkcs7 v0.10.0 // indirect
	go.opencensus.io v0.24.0 // indirect
	golang.org/x/crypto v0.59.0 // indirect
	golang.org/x/mod v0.43.0 // indirect
	golang.org/x/net v0.63.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	gopkg.in/warnings.v0 v0.1.2 // indirect
	k8s.io/klog/v2 v2.140.0 // indirect
	software.sslmate.com/src/go-pkcs12 v0.7.4 // indirect
)

// gobwas/glob v1 drops the syntax packages that goreleaser/fileglob imports (through
// nfpm, for the .deb and the .msix), so `go get -u` must stop at v0.2.3. Remove these
// lines once fileglob imports a version of gobwas/glob that has them.
exclude (
	github.com/gobwas/glob v1.0.0
	github.com/gobwas/glob v1.1.0-rc.1
	github.com/gobwas/glob v1.1.0
)
