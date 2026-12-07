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

// texts is the catalogue of the pages: each text in English and in Simplified Chinese, with the words of the glossary of
// docs/en/dev/i18n.md. A page is in one of the two and says nothing in the other.
//
// A text is a fragment of HTML that is the program's own: it may hold <code> and <strong>, and it names the values that
// the page gives it as {name}, which are escaped when they are put in. A text for an attribute, such as a label, holds
// no markup. Keys:
//
//   - "p.CODE" is a sentence about what went wrong with something that was asked (problem.go), and "p.CODE.hint" a
//     second sentence for what to do about it;
//   - "e.CODE.title", ".body" and ".todo" are a page that says what was refused, why and what to do;
//   - the others belong to the page that their name begins with.
//
// pages_test.go sees that the two languages have the same keys, the same names of values and the same markup.
var texts = map[language]map[string]string{
	english: {
		"gateway":     "gateway",
		"language":    "Language",
		"copy":        "Copy",
		"copied":      "Copied",
		"back":        "Back to the gateway",
		"cancel":      "Cancel",
		"pair":        "Pair",
		"open":        "Open vfox+",
		"reason":      "Reason: ",
		"whatToDo":    "What to do",
		"fingerprint": "Fingerprint",

		"introTitle":     "Pair this browser",
		"introLead":      "This is the gateway of vfox+. Once this browser is paired with it, the gateway shows the web interface of one vfox+ on your network here.",
		"introLinkTitle": "Open the pairing link",
		"introLinkBody":  "The gateway printed it when it started. In a container, read it with <code>docker logs</code>; <code>docker restart</code> makes a new one. A link works once and expires after five minutes.",
		"introCertTitle": "Compare the certificate",
		"introCertBody":  "The gateway makes a certificate for itself, so your browser warns about it. Before you go on, compare this fingerprint with the one in the log.",

		"connectTitle":  "Pair this browser?",
		"connectLead":   "This link pairs the browser that you are using with the gateway of vfox+, which then shows the web interface of vfox+ here. It works once and expires after five minutes.",
		"connectButton": "Pair this browser",

		"unpairedTitle": "Pair the gateway with a vfox+",
		"unpairedLead":  "The gateway is not paired with a vfox+ yet.",
		"endedTitle":    "The session has ended",
		"endedLead":     "The session at <code>{address}</code> has ended. The gateway renews its session while it runs, so this happens when vfox+ quits or starts again, when the gateway cannot reach it for a day, or when the gateway is revoked in vfox+ (Settings → Other devices → Paired devices). Pair the gateway again with a new link.",
		"pairedTitle":   "Paired with vfox+",
		"certTitle":     "Trusted certificate",
		"inviteTitle":   "Pair another browser",
		"inviteButton":  "Make link",
		"anotherTitle":  "Pair with another vfox+",
		"forgetTitle":   "Forget this vfox+",
		"forgetButton":  "Forget…",
		"linkLabel":     "Pairing link of vfox+",
		"linkHint":      "On the computer that runs vfox+: Settings → Other devices (allow them), then Pair a phone → Show code → Copy link. The link works once and expires after five minutes.",

		"browsersTitle":  "Paired browsers",
		"browserUnnamed": "Browser",
		"browserThis":    "This browser",
		"browserSeen":    "Paired {paired} · last seen {seen}",
		"browserFrom":    "From {address}",
		"revoke":         "Revoke",
		"signOut":        "Sign out",
		"browsersNote":   "Revoking a browser ends its session at once, and the sessions of the browsers that were paired with a link that it made. Signing out does the same for this browser. Either needs a new link to be paired again.",
		"agoNow":         "just now",
		"agoMinute":      "a minute ago",
		"agoMinutes":     "{n} minutes ago",
		"agoHour":        "an hour ago",
		"agoHours":       "{n} hours ago",

		"trustTitle":   "Trust this vfox+?",
		"trustLead":    "The certificate of vfox+ at <code>{address}</code> is not signed by an authority, as the one that vfox+ makes for itself is not. Before the gateway trusts it, compare its fingerprint with the one in the settings of vfox+ (Settings → Other devices → Certificate).",
		"trustChanged": "<strong>The certificate at this address is not the one you trusted before.</strong> If you did not change the certificate of vfox+, someone else answers here.",
		"trustNow":     "Fingerprint now",
		"trustBefore":  "Fingerprint that you trusted before",
		"trustAdvice":  "If they are the same, trust it. If they are not, do not: someone else answers at this address.",
		"trustYes":     "They are the same: trust and pair",

		"inviteLead": "Open this link in the other browser. It works once and expires after five minutes.",

		"forgetPageTitle": "Forget this vfox+?",
		"forgetLead":      "The gateway will forget vfox+ at <code>{address}</code>: its address, its session and the certificate that you trusted.",
		"forgetBrowsers":  "Browsers that are paired with the gateway stay paired, but show no interface until the gateway is paired with a vfox+ again.",
		"forgetInstance":  "vfox+ is not told: it keeps listing the gateway under Paired devices until you revoke it there, or until its session ends (a day at most).",
		"forgetYes":       "Forget",

		"e.linkInvalid.title":      "This pairing link does not work",
		"e.linkInvalid.body":       "It is not valid, was used already or has expired. A link works once and expires after five minutes.",
		"e.linkInvalid.todo":       "Restart the gateway to get a new link (in a container: <code>docker restart</code>, then <code>docker logs</code>), or make one on the page of a browser that is paired already: Pair another browser.",
		"e.notPaired.title":        "This browser is not paired",
		"e.notPaired.body":         "Only a browser that is paired with the gateway can do that.",
		"e.notPaired.todo":         "Open the pairing link that the gateway printed when it started (in a container: <code>docker logs</code>).",
		"e.crossSite.title":        "That request came from another site",
		"e.crossSite.body":         "The gateway takes only what its own pages send.",
		"e.crossSite.todo":         "Open the page of the gateway yourself, and do it from there.",
		"e.tooLarge.title":         "That is too much to send",
		"e.tooLarge.body":          "The forms of the gateway take 8 KiB at most.",
		"e.tooLarge.todo":          "A pairing link is much shorter than that: check what was pasted.",
		"e.invalidRequest.title":   "The gateway could not read that",
		"e.invalidRequest.body":    "The request was cut short, or it was not sent by a form of the gateway.",
		"e.invalidRequest.todo":    "Go back to the page of the gateway and try again.",
		"e.tooSlow.title":          "That took too long to send",
		"e.tooSlow.body":           "The request did not arrive in time.",
		"e.tooSlow.todo":           "Go back to the page of the gateway and try again.",
		"e.notFound.title":         "There is no such page",
		"e.notFound.body":          "The gateway has no page at this address.",
		"e.methodNotAllowed.title": "That address is for forms",
		"e.methodNotAllowed.body":  "The gateway takes a request there only from its own forms.",

		"p.linkNotALink":             "That is not a pairing link of vfox+. It looks like <code>https://192.168.1.20:8369/auth/connect/…</code>.",
		"p.linkScheme":               "A pairing link of vfox+ begins with <code>https://</code> (or <code>http://</code> for the computer's own address).",
		"p.linkHost":                 "<code>{host}</code> is not a host name or an IP address, with a port or without one.",
		"p.linkIP":                   "<code>{host}</code> is not an IP address.",
		"p.linkPort":                 "<code>{port}</code> is not a port, which is a number from 1 to 65535.",
		"p.linkPlainHTTP":            "vfox+ serves plain HTTP only on the loopback address of its own computer. For another computer, use the pairing link for other devices, which is https.",
		"p.linkRefused":              "vfox+ refused the pairing link: it is not valid, was used already or has expired (they work once, for five minutes). Make a new one in the settings of vfox+.",
		"p.instanceUnreachable":      "Cannot reach vfox+ at <code>{address}</code>.",
		"p.instanceUnreachable.hint": "Inside a container, <code>127.0.0.1</code> is the container itself: pair the gateway with the link that the computer shows for other devices, which holds an address of the computer on the network.",
		"p.instanceCertificate":      "The certificate of vfox+ at <code>{address}</code> is not the one that was trusted: it is <code>{fingerprint}</code>, and <code>{trusted}</code> was trusted.",
		"p.pairingAnswer":            "vfox+ answered <code>{status}</code> to the pairing link, which is not what vfox+ does.",
		"p.pairingNoSession":         "vfox+ accepted the pairing link and gave the gateway no session.",
		"p.trustNotHTTPS":            "That is not a pairing link of vfox+ over https.",
		"p.trustChanged":             "The certificate at <code>{address}</code> is not the one that was shown for the comparison. Nothing was trusted; try again.",
		"p.trustNoNames":             "The certificate at <code>{address}</code> names no host and no address, so the gateway could not tell it from another: it cannot be trusted.",
		"p.failed":                   "The gateway could not do that.",
	},
	chinese: {
		"gateway":     "网关",
		"language":    "语言",
		"copy":        "复制",
		"copied":      "已复制",
		"back":        "回到网关",
		"cancel":      "取消",
		"pair":        "配对",
		"open":        "打开 vfox+",
		"reason":      "原因：",
		"whatToDo":    "怎么办",
		"fingerprint": "指纹",

		"introTitle":     "配对此浏览器",
		"introLead":      "这里是 vfox+ 网关。此浏览器与网关配对之后，网关会在这里显示你网络中某台 vfox+ 的网页界面。",
		"introLinkTitle": "打开配对链接",
		"introLinkBody":  "网关启动时会把链接打印出来。在容器里用 <code>docker logs</code> 查看；<code>docker restart</code> 会生成新的链接。链接只能用一次，五分钟后失效。",
		"introCertTitle": "核对证书",
		"introCertBody":  "网关用的是自己生成的证书，所以浏览器会给出警告。继续之前，请先把下面的指纹与日志里的核对。",

		"connectTitle":  "配对此浏览器吗？",
		"connectLead":   "这个链接会把你正在使用的浏览器与 vfox+ 网关配对，之后网关会在这里显示 vfox+ 的网页界面。链接只能用一次，五分钟后失效。",
		"connectButton": "配对此浏览器",

		"unpairedTitle": "把网关与 vfox+ 配对",
		"unpairedLead":  "网关还没有与任何 vfox+ 配对。",
		"endedTitle":    "会话已结束",
		"endedLead":     "与 <code>{address}</code> 的会话已结束。网关运行期间会自动给会话续期，所以只有在 vfox+ 退出或重新启动、网关一整天都连不上它，或者在 vfox+ 里撤销了这个网关（设置 → 其他设备 → 已配对设备）时，才会这样。请用新的配对链接重新配对。",
		"pairedTitle":   "已与 vfox+ 配对",
		"certTitle":     "信任的证书",
		"inviteTitle":   "配对另一个浏览器",
		"inviteButton":  "生成链接",
		"anotherTitle":  "与另一个 vfox+ 配对",
		"forgetTitle":   "忘记此 vfox+",
		"forgetButton":  "忘记…",
		"linkLabel":     "vfox+ 的配对链接",
		"linkHint":      "在运行 vfox+ 的电脑上：设置 → 其他设备（先允许），再依次点“配对手机”→“显示二维码”→“复制链接”。链接只能用一次，五分钟后失效。",

		"browsersTitle":  "已配对的浏览器",
		"browserUnnamed": "浏览器",
		"browserThis":    "此浏览器",
		"browserSeen":    "配对于 {paired} · 最近活动 {seen}",
		"browserFrom":    "来自 {address}",
		"revoke":         "撤销",
		"signOut":        "退出登录",
		"browsersNote":   "撤销一个浏览器会立即结束它的会话，用它生成的链接配对的浏览器的会话也一并结束。退出登录对此浏览器做同样的事。之后都需要用新链接重新配对。",
		"agoNow":         "刚刚",
		"agoMinute":      "1 分钟前",
		"agoMinutes":     "{n} 分钟前",
		"agoHour":        "1 小时前",
		"agoHours":       "{n} 小时前",

		"trustTitle":   "信任此 vfox+ 吗？",
		"trustLead":    "<code>{address}</code> 上 vfox+ 的证书没有经过机构签名，vfox+ 为自己生成的证书都是这样。网关信任它之前，请把它的指纹与 vfox+ 设置里的核对（设置 → 其他设备 → 证书）。",
		"trustChanged": "<strong>此地址上的证书与你之前信任的不是同一个。</strong>如果你没有更换 vfox+ 的证书，说明有别的主机在应答。",
		"trustNow":     "现在的指纹",
		"trustBefore":  "你之前信任的指纹",
		"trustAdvice":  "一致就信任它；不一致就不要信任，说明有别的主机在这个地址上应答。",
		"trustYes":     "一致，信任并配对",

		"inviteLead": "在另一个浏览器里打开这个链接。链接只能用一次，五分钟后失效。",

		"forgetPageTitle": "忘记此 vfox+ 吗？",
		"forgetLead":      "网关将忘记 <code>{address}</code> 上的 vfox+：它的地址、会话和你信任过的证书。",
		"forgetBrowsers":  "与网关配对的浏览器仍然保持配对，但在网关重新与某个 vfox+ 配对之前，它们看不到任何界面。",
		"forgetInstance":  "vfox+ 不会收到通知：它会一直把网关列在“已配对设备”里，直到你在那里撤销它，或者会话到期（最多一天）。",
		"forgetYes":       "忘记",

		"e.linkInvalid.title":      "这个配对链接无法使用",
		"e.linkInvalid.body":       "它无效、已经用过，或者已经过期。链接只能用一次，五分钟后失效。",
		"e.linkInvalid.todo":       "重启网关以获得新链接（在容器里：先 <code>docker restart</code>，再 <code>docker logs</code>），或者在已配对浏览器的网关页面上生成一个：“配对另一个浏览器”。",
		"e.notPaired.title":        "此浏览器尚未配对",
		"e.notPaired.body":         "只有与网关配对的浏览器才能这样做。",
		"e.notPaired.todo":         "请打开网关启动时打印的配对链接（在容器里用 <code>docker logs</code> 查看）。",
		"e.crossSite.title":        "这个请求来自另一个网站",
		"e.crossSite.body":         "网关只接受它自己的页面发出的请求。",
		"e.crossSite.todo":         "请自己打开网关的页面，再从那里操作。",
		"e.tooLarge.title":         "发送的内容太多了",
		"e.tooLarge.body":          "网关的表单最多接受 8 KiB。",
		"e.tooLarge.todo":          "配对链接要短得多：请检查粘贴进去的内容。",
		"e.invalidRequest.title":   "网关无法读取这个请求",
		"e.invalidRequest.body":    "请求中途断了，或者不是网关的表单发出的。",
		"e.invalidRequest.todo":    "请回到网关页面再试一次。",
		"e.tooSlow.title":          "请求送达得太慢了",
		"e.tooSlow.body":           "请求没有按时送达。",
		"e.tooSlow.todo":           "请回到网关页面再试一次。",
		"e.notFound.title":         "没有这个页面",
		"e.notFound.body":          "网关在这个地址上没有页面。",
		"e.methodNotAllowed.title": "这个地址只供表单使用",
		"e.methodNotAllowed.body":  "网关只接受它自己的表单发到这里的请求。",

		"p.linkNotALink":             "这不是 vfox+ 的配对链接。它应该像 <code>https://192.168.1.20:8369/auth/connect/…</code> 这样。",
		"p.linkScheme":               "vfox+ 的配对链接以 <code>https://</code> 开头（本机自己的地址则以 <code>http://</code> 开头）。",
		"p.linkHost":                 "<code>{host}</code> 既不是主机名，也不是 IP 地址（可以带端口，也可以不带）。",
		"p.linkIP":                   "<code>{host}</code> 不是 IP 地址。",
		"p.linkPort":                 "<code>{port}</code> 不是端口号；端口号是 1 到 65535 之间的数字。",
		"p.linkPlainHTTP":            "vfox+ 只在它自己那台电脑的回环地址上提供纯 HTTP。要连接其他电脑，请使用“其他设备”的配对链接，它是 https 的。",
		"p.linkRefused":              "vfox+ 拒绝了这个配对链接：它无效、已经用过，或者已经过期（链接只能用一次，五分钟后失效）。请在 vfox+ 的设置里生成一个新的。",
		"p.instanceUnreachable":      "无法连接 <code>{address}</code> 上的 vfox+。",
		"p.instanceUnreachable.hint": "在容器里，<code>127.0.0.1</code> 指的是容器本身：请用电脑为“其他设备”显示的链接来配对，那个链接里是这台电脑在网络上的地址。",
		"p.instanceCertificate":      "<code>{address}</code> 上 vfox+ 的证书不是之前信任的那个：现在是 <code>{fingerprint}</code>，之前信任的是 <code>{trusted}</code>。",
		"p.pairingAnswer":            "vfox+ 对配对链接的回答是 <code>{status}</code>，这不是 vfox+ 该有的回答。",
		"p.pairingNoSession":         "vfox+ 接受了配对链接，却没有给网关会话。",
		"p.trustNotHTTPS":            "这不是通过 https 的 vfox+ 配对链接。",
		"p.trustChanged":             "<code>{address}</code> 上的证书与核对时显示的不是同一个。没有信任任何证书，请再试一次。",
		"p.trustNoNames":             "<code>{address}</code> 上的证书没有写明主机名或地址，网关无法把它与别的证书区分开，所以不能信任它。",
		"p.failed":                   "网关没能完成这个操作。",
	},
}
