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

// The pairing link of a device (see docs/en/dev/remote-protocol.md#pairing).

package pair

import (
	"io"
	"net/http"
	"strings"
)

// serveConnect is the pairing link of a device, /auth/connect/<token>. A POST pairs the device that holds the link: it
// uses the token up, and answers 204 No Content with the cookie of the session. This server serves no page to send the
// device to: the interface is the gateway's.
//
// A GET and a HEAD use nothing up and set no cookie. A link-preview bot, the scanner of a mail or of a messenger and a
// browser that the link is opened in send them, and none of them may leave a device that nobody holds in the list of the
// paired ones, nor use up the link of the person who was going to use it: they get a page that says what the link is and
// where it is used, 200 while the link works and 403 once it does not, as a HEAD that checks a link is told. A POST of a
// page of another site is refused as every request that changes something is (requireSameOrigin). Any other method is
// refused.
func (s *Server) serveConnect(writer http.ResponseWriter, request *http.Request) {
	token := strings.TrimPrefix(request.URL.Path, "/auth/connect/")
	wellFormed := token != "" && !strings.Contains(token, "/")
	switch request.Method {
	case http.MethodGet, http.MethodHead:
		writeLinkPage(writer, wellFormed && s.linkWorks(token))
		return
	case http.MethodPost:
	default:
		writer.Header().Set("Allow", "GET, HEAD, POST")
		refuseMethod(writer)
		return
	}
	if !s.requireSameOrigin(writer, request) {
		return
	}
	value, ok := "", false
	if wellFormed {
		value, ok = s.redeem(token, request)
	}
	if !ok {
		http.Error(writer, "This pairing link is invalid, already used or expired. Open vfox+ on the computer, go to Settings and get a new one.", http.StatusForbidden)
		return
	}
	setSession(writer, value)
	writer.WriteHeader(http.StatusNoContent)
}

// writeLinkPage answers a GET or a HEAD of a pairing link with the page that says what the link is, for the person who
// opened it in a browser: 200 while the link works, 403 once it does not. The server knows no language of the person, who
// is paired with nothing, so the page says it in English and in Simplified Chinese, each marked with its language. It
// says nothing of the token, loads nothing, runs nothing and is not kept.
func writeLinkPage(writer http.ResponseWriter, works bool) {
	page, status := linkPage, http.StatusOK
	if !works {
		page, status = deadLinkPage, http.StatusForbidden
	}
	header := writer.Header()
	header.Set("Content-Type", "text/html; charset=utf-8")
	header.Set("Cache-Control", "no-store")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("Content-Security-Policy", "default-src 'none'; form-action 'none'; frame-ancestors 'none'; base-uri 'none'")
	writer.WriteHeader(status)
	_, _ = io.WriteString(writer, page)
}

// linkPage and deadLinkPage are the pages of a pairing link that works and of one that does not.
var (
	linkPage = pageOfLink("Pairing link of vfox+", "vfox+ 的配对链接",
		`<p>This link pairs the vfox+ app on a phone, or a gateway of vfox+, with vfox+ on a computer. Opening it in a browser does nothing.</p>
<p>On a phone, paste it on the pairing page of the vfox+ app. For a gateway, paste it on the page of the gateway.</p>
<p>The link works once and expires five minutes after it was made.</p>`,
		`<p>这个链接用于把手机上的 vfox+ 应用或 vfox+ 网关与电脑上的 vfox+ 配对。在浏览器里打开它不会有任何作用。</p>
<p>在手机上，把它粘贴到 vfox+ 应用的配对页面；对于网关，把它粘贴到网关的页面上。</p>
<p>链接只能用一次，生成五分钟后失效。</p>`)
	deadLinkPage = pageOfLink("This pairing link does not work", "这个配对链接无法使用",
		`<p>It is not valid, was used already or has expired. A link works once and expires five minutes after it was made.</p>
<p>Make a new one on the computer: in vfox+, Settings → Other devices → Pair a phone → Show code.</p>`,
		`<p>它无效、已经用过，或者已经过期。链接只能用一次，生成五分钟后失效。</p>
<p>请在电脑上的 vfox+ 里生成一个新的：设置 → 其他设备 → 配对手机 → 显示二维码。</p>`)
)

// pageOfLink is a page of a pairing link, with its title and what it says in English and in Simplified Chinese.
func pageOfLink(title, titleZH, body, bodyZH string) string {
	return `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="light dark">
<meta name="robots" content="noindex">
<title>` + title + ` · ` + titleZH + `</title>
</head>
<body>
<main>
<section>
<h1>` + title + `</h1>
` + body + `
</section>
<section lang="zh-CN">
<h1>` + titleZH + `</h1>
` + bodyZH + `
</section>
</main>
</body>
</html>
`
}
