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

package gateway

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

// webappHTML is the page of the web interface: the single file that the build of the web interface
// writes (mygo/web, npm run build). The instance serves its API; the page is served here, and the
// routes that the page calls are the instance's, forwarded.
//
//go:embed webapp.html
var webappHTML []byte

// The page around its two placeholders: the favicon link in the head, and the
// icon in the brand mark of the navigation rail. The page is written in
// pieces, so that serving it copies nothing.
var (
	webappHead, webappRest, _   = bytes.Cut(webappHTML, []byte(faviconPlaceholder))
	webappMiddle, webappTail, _ = bytes.Cut(webappRest, []byte(logoPlaceholder))
)

// writeWebapp writes the page of the interface, in its pieces.
func writeWebapp(out io.Writer) {
	_, _ = out.Write(webappHead)
	_, _ = io.WriteString(out, faviconLink)
	_, _ = out.Write(webappMiddle)
	_, _ = io.WriteString(out, faviconURI)
	_, _ = out.Write(webappTail)
}

// webappLength is how long the page of the interface is, as it is written.
func webappLength() int {
	return len(webappHead) + len(faviconLink) + len(webappMiddle) + len(faviconURI) + len(webappTail)
}

// webappGzip is the page of the interface compressed with gzip, which a browser that takes it is sent. It is made once, as the first of them
// asks for the page, and not for each request: the page is a single file of nearly a megabyte that no browser keeps (it is sent with
// no-store), so that each visit of a device sends it again, over a link that may be a phone's, and its gzip is a third of its size. The best
// level is worth its time here, as the time is spent once. The page holds nothing of the session and nothing that a person sends, so that
// compressing it gives the attack of BREACH nothing to find.
var webappGzip = sync.OnceValue(func() []byte {
	var packed bytes.Buffer
	writer, err := gzip.NewWriterLevel(&packed, gzip.BestCompression)
	if err != nil {
		return nil
	}
	writeWebapp(writer)
	if err := writer.Close(); err != nil {
		return nil
	}
	return packed.Bytes()
})

// takesGzip says whether the browser that sent these headers takes the page compressed with gzip, as RFC 9110 (12.5.3) has the header
// Accept-Encoding say it: the codings are listed with a weight each (`q`, from 0 to 1, and 1 where none is said), `x-gzip` is gzip, `*`
// stands for each that is not listed, and a weight of 0 says that it is not acceptable. The page as it is (identity) is acceptable unless the
// header excludes it; it weighs what the header says of it, or else of `*`, and least where the header says nothing of either, so that a
// browser that lists gzip is sent it, whatever the weight. Of the two the browser is sent the one that it weighs more: gzip where they weigh
// the same, as it is the smaller. A weight that cannot be read is 0. The lines of a header that was sent in more than one are one list.
func takesGzip(header http.Header) bool {
	const unsaid = -1.0
	gzipped, plain, star := unsaid, unsaid, unsaid
	for _, line := range header.Values("Accept-Encoding") {
		for _, item := range strings.Split(line, ",") {
			parts := strings.Split(item, ";")
			coding := strings.ToLower(strings.TrimSpace(parts[0]))
			if coding == "" {
				continue
			}
			weight := 1.0
			for _, parameter := range parts[1:] {
				if value, found := strings.CutPrefix(strings.ToLower(strings.TrimSpace(parameter)), "q="); found {
					weight = qvalue(value)
				}
			}
			switch coding {
			case "gzip", "x-gzip":
				gzipped = max(gzipped, weight)
			case "identity":
				plain = weight
			case "*":
				star = weight
			}
		}
	}
	if gzipped == unsaid {
		gzipped = max(star, 0)
	}
	if plain == unsaid {
		plain = max(star, 0)
	}
	return gzipped > 0 && gzipped >= plain
}

// qvalue reads the weight of a coding as the grammar of RFC 9110 (12.4.2) has it: 0 or 1, with up to three decimals after a point, which are
// all zeros after the 1. A weight that is not one is 0: it accepts nothing.
func qvalue(text string) float64 {
	whole, fraction, _ := strings.Cut(text, ".")
	if (whole != "0" && whole != "1") || len(fraction) > 3 {
		return 0
	}
	for _, digit := range fraction {
		if digit < '0' || digit > '9' || (whole == "1" && digit != '0') {
			return 0
		}
	}
	if fraction == "" {
		return float64(whole[0] - '0')
	}
	value, err := strconv.ParseFloat(whole+"."+fraction, 64)
	if err != nil {
		return 0
	}
	return value
}

// servePage answers the page of the interface to a browser that is paired with the gateway, while the
// gateway holds a session at the instance. Any other browser is sent to the page of the gateway. The
// page is answered without a request to the instance, which the page then makes by the routes of /api.
//
// The page holds what ends the application, revokes the devices and changes the settings, so no page may frame it: the
// cookie of the session is SameSite=Lax, which keeps it out of a frame of another site, but not out of one of the same
// site, such as another port of the host. Its policy says only that (frame-ancestors), as one that allowed its inline
// script and style would need their hashes. Its type is not sniffed, and it sends no Referer to the sites that its links
// open. (The pages of the gateway keep theirs: a browser that sends no Sec-Fetch-Site says where a form comes from by
// its Origin, which is null on a page without a Referer, and the gateway would refuse the form.) The page sends its own
// requests with fetch, which sends the Origin whatever the policy.
//
// A browser that takes gzip (Accept-Encoding) is sent the page compressed, which is a third of its size, and the answer says so
// (Content-Encoding). Any other is sent the page as it is, in its pieces, so that serving it copies nothing. The answer of each says that
// it differs with that header (Vary), and has the length that it is sent in.
func (g *Gateway) servePage(writer http.ResponseWriter, request *http.Request) {
	if !g.paired(request) || !g.current().connected() {
		http.Redirect(writer, request, "/", http.StatusFound)
		return
	}
	header := writer.Header()
	header.Set("Content-Type", "text/html; charset=utf-8")
	header.Set("Cache-Control", "no-store")
	header.Set("Content-Security-Policy", "frame-ancestors 'none'")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Referrer-Policy", "no-referrer")
	header.Add("Vary", "Accept-Encoding")
	if takesGzip(request.Header) {
		if packed := webappGzip(); len(packed) > 0 {
			header.Set("Content-Encoding", "gzip")
			header.Set("Content-Length", strconv.Itoa(len(packed)))
			_, _ = writer.Write(packed)
			return
		}
	}
	header.Set("Content-Length", strconv.Itoa(webappLength()))
	writeWebapp(writer)
}
