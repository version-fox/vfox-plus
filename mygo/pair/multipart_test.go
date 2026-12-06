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

package pair_test

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
)

// A plugin file larger than 32 MiB is kept by a form in a file of the temporary
// directory while it is read, which nothing may leave behind, whichever route
// took it: that of the environment reads it from a clone of the request.
func TestAnUploadLeavesNoTemporaryFileBehind(t *testing.T) {
	temporary := t.TempDir()
	t.Setenv("TMPDIR", temporary)
	t.Setenv("TMP", temporary)
	t.Setenv("TEMP", temporary)
	model := testModel(t, testsupport.FixtureRunner())
	server := webServer(t, model)
	session := webSession(t, server)
	var file bytes.Buffer
	writer := multipart.NewWriter(&file)
	part, err := writer.CreateFormFile("file", "big.lua")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte(strings.Repeat("-- a long comment\n", (32<<20+(512<<10))/18))); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/plugins", "/api/environments/local/plugins"} {
		request, err := http.NewRequest(http.MethodPost, server.BaseURL()+path, bytes.NewReader(file.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		request.AddCookie(&http.Cookie{Name: "vfox-plus-session", Value: session, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		request.Header.Set("Content-Type", writer.FormDataContentType())
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(response.Body)
		_ = response.Body.Close()
		if err != nil || response.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %s %v", path, response.StatusCode, content, err)
		}
		// The server answers first and removes the files of the form after that, when the handler is done
		// with its connection: a file that is still there a moment later is the one that is left behind.
		var left []string
		for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
			left, err = filepath.Glob(filepath.Join(temporary, "multipart-*"))
			if err != nil || len(left) == 0 || time.Now().After(deadline) {
				break
			}
		}
		if err != nil || len(left) != 0 {
			t.Errorf("%s left %v in the temporary directory (%v)", path, left, err)
			for _, name := range left {
				_ = os.Remove(name)
			}
		}
	}
}
