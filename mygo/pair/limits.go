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

// What a request may keep of a server that other devices reach, that of the application and the gateway (see
// docs/en/dev/remote-protocol.md#limits).

package pair

import (
	"net/http"
	"strings"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
)

const (
	// ReadHeaderTimeout is how long the headers of a request may take to arrive, and the handshake of TLS.
	ReadHeaderTimeout = 10 * time.Second
	// IdleTimeout is how long a connection without a request stays open: longer than the clients keep their idle
	// connections, so that none of them sends a request on one that the server has just closed.
	IdleTimeout = 2 * time.Minute
)

// BodyLimits are how long the body of a request may take to arrive.
type BodyLimits struct {
	// Body is the time of a body of a few kilobytes, and Upload that of a plugin file of up to 32 MiB.
	Body, Upload time.Duration
	// Refused is the time of a body that is not read, because the request is refused: long enough for a small one that
	// is on its way, so that the connection closes cleanly.
	Refused time.Duration
}

// DefaultBodyLimits are the limits that the servers have.
var DefaultBodyLimits = BodyLimits{Body: time.Minute, Upload: 10 * time.Minute, Refused: time.Second}

// GuardBodies bounds how long the body of a request may take to arrive, and how long one that is refused unread may
// keep its connection. known says which requests are those of clients that the server knows: the body of any other is
// never waited for, since nothing that is not paired sends one, and the connection of such a request of HTTP/1 closes
// with the answer. A request without a body, such as one for the events, is left alone: ReadHeaderTimeout bounds its
// headers, and IdleTimeout the connection after it.
func GuardBodies(next http.Handler, limits BodyLimits, known func(*http.Request) bool) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.ContentLength != 0 {
			allowed := limits.Body
			switch {
			case !known(request):
				allowed = limits.Refused
				// HTTP/1 would read the rest of the body before it answers, to use the connection again.
				if request.ProtoMajor == 1 {
					writer.Header().Set("Connection", "close")
				}
			case IsUpload(request):
				allowed = limits.Upload
			}
			// A writer that cannot say it has no connection to guard, such as that of a test.
			_ = http.NewResponseController(writer).SetReadDeadline(time.Now().Add(allowed))
		}
		next.ServeHTTP(writer, request)
	})
}

// IsUpload reports whether a request adds a plugin, whose body may be the file of the plugin.
func IsUpload(request *http.Request) bool {
	path := request.URL.Path
	return request.Method == http.MethodPost &&
		(path == "/api/plugins" || strings.HasPrefix(path, "/api/environments/") && strings.HasSuffix(path, "/plugins"))
}

// maxBody is the most that the body of a request may hold, but for an upload and for an import (see maxBackup): the settings
// and the requests of tasks are a few kilobytes.
const maxBody = 1 << 20

// maxBackup is the most that the body of an import (POST /api/backup) may hold. The file of an export may have as many bytes as
// the settings read (settings.MaxExportSize). The web interface sends what the file holds as an object, but a client may send
// it as the text that holds it, as the protocol allows, in which a quote, a backslash and a line break take two characters: a
// file of JSON takes at most twice its size to be written so, and nothing else in it needs more. What is added is the few bytes of the request around the file. A file that is larger than the settings read
// is then refused by the import with the answer of any such file (400 notExport), and not by this limit with one that says no
// more than that the request is too large (413 requestTooLarge), and a file that the settings do read is never refused by it.
const maxBackup = 2*settings.MaxExportSize + 4096

// bodyLimit is the most that the body of request may hold, but for an upload (see pluginSource).
func bodyLimit(request *http.Request) int64 {
	if request.Method == http.MethodPost && request.URL.Path == "/api/backup" {
		return maxBackup
	}
	return maxBody
}

// boundBodies keeps the bodies of requests that are no upload to maxBody, or to maxBackup for an import. The upload of a plugin
// file has its own limit (see pluginSource).
func boundBodies(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.ContentLength != 0 && (!IsUpload(request) || !strings.HasPrefix(request.Header.Get("Content-Type"), "multipart/form-data")) {
			request.Body = http.MaxBytesReader(writer, request.Body, bodyLimit(request))
		}
		next.ServeHTTP(writer, request)
	})
}
