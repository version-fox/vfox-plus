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

package i18n

import "strings"

// The refusals of the computer, in the words of the app. The computer answers a request that it refuses, or
// that fails, with a message in English, a code that says why, and the values that the message names
// (mygo/pair/refusal.go, and "Errors" in docs/en/dev/remote-protocol.md); the app says a code that it knows in
// its own language, with those values, and shows the message of the computer for any other, such as the code
// of a computer that is newer, and for an answer that has none: what another program said, such as vfox, is
// passed on as it is. The words are those of the web interface (mygo/web/src/refusals.ts and its catalogs), so
// that the two interfaces say the same of the same refusal; a test keeps the codes the same as the computer's.

// refusalWords is the key of the message of each code, which names the values of the refusal as {name}. A code
// with no key is one whose message says all there is to say.
var refusalWords = map[string]string{
	"notPaired":              "refusalNotPaired",
	"crossSite":              "refusalCrossSite",
	"methodNotAllowed":       "refusalMethodNotAllowed",
	"noSuchEndpoint":         "refusalNoSuchEndpoint",
	"invalidRequest":         "refusalInvalidRequest",
	"requestTooLarge":        "refusalRequestTooLarge",
	"requestTooSlow":         "refusalRequestTooSlow",
	"timeout":                "refusalTimeout",
	"serverFailed":           "",
	"noPairing":              "refusalNoPairing",
	"noQuit":                 "refusalNoQuit",
	"otherDevicesOff":        "refusalOtherDevicesOff",
	"noSuchAddress":          "refusalNoSuchAddress",
	"noSuchDevice":           "refusalNoSuchDevice",
	"invalidPort":            "refusalInvalidPort",
	"portUnavailable":        "refusalPortUnavailable",
	"unknownLanguage":        "refusalUnknownLanguage",
	"vfoxOutdated":           "refusalVfoxOutdated",
	"vfoxNotFound":           "refusalVfoxNotFound",
	"environmentNotRunning":  "refusalEnvironmentNotRunning",
	"environmentUnreachable": "refusalEnvironmentUnreachable",
	"noSuchEnvironment":      "refusalNoSuchEnvironment",
	"missingFields":          "refusalMissingFields",
	"unknownOperation":       "refusalUnknownOperation",
	"scopeNotOffered":        "refusalScopeNotOffered",
	"pluginSourceRefused":    "refusalPluginSourceRefused",
	"notInRegistry":          "refusalNotInRegistry",
	"invalidPluginName":      "refusalInvalidPluginName",
	"invalidAlias":           "refusalInvalidAlias",
	"invalidVersion":         "refusalInvalidVersion",
	"linkNameInvalid":        "refusalLinkNameInvalid",
	"linkNameInstalled":      "refusalLinkNameInstalled",
	"linkNameLinked":         "refusalLinkNameLinked",
	"linkNameAlias":          "refusalLinkNameAlias",
	"noSuchTask":             "refusalNoSuchTask",
	"noTaskLog":              "refusalNoTaskLog",
	"noSuchPlugin":           "refusalNoSuchPlugin",
	"noSuchVersion":          "refusalNoSuchVersion",
	"noProfile":              "refusalNoProfile",
	"noSearchChoice":         "refusalNoSearchChoice",
	"unknownSearch":          "refusalUnknownSearch",
	"detectUnsupported":      "refusalDetectUnsupported",
	"unknownVariable":        "refusalUnknownVariable",
	"variableNotAddress":     "refusalVariableNotAddress",
	"variableNotChoice":      "refusalVariableNotChoice",
	"variableNotText":        "refusalVariableNotText",
	"uploadUnreadable":       "refusalUploadUnreadable",
	"projectNotSuggested":    "refusalProjectNotSuggested",
	"noSuchProject":          "refusalNoSuchProject",
	"noDirectory":            "refusalNoDirectory",
	"installRunning":         "refusalInstallRunning",
	"notPlanned":             "refusalNotPlanned",
	"gatewayNotPaired":       "refusalGatewayNotPaired",
	"instanceUnreachable":    "refusalInstanceUnreachable",
	"instanceCertificate":    "refusalInstanceCertificate",
	"instanceChanged":        "refusalInstanceChanged",
	"sessionRenewed":         "refusalSessionRenewed",
	"gatewayRenews":          "refusalGatewayRenews",
}

func init() {
	Register(map[string][2]string{
		"refusalNotPaired": {
			"This device is not paired with vfox+. Open a pairing link again.",
			"此设备尚未与 vfox+ 配对。请重新打开配对链接。",
		},
		"refusalCrossSite": {
			"A page of another site cannot do this.",
			"其他网站的页面不能这样操作。",
		},
		"refusalMethodNotAllowed": {
			"The computer does not take that kind of request here.",
			"电脑不接受这种请求。",
		},
		"refusalNoSuchEndpoint": {
			"The computer does not know this request. Its vfox+ may be older than this page.",
			"电脑无法识别这个请求，它上面的 vfox+ 可能比此页面旧。",
		},
		"refusalInvalidRequest": {
			"The request could not be read.",
			"无法读取这个请求。",
		},
		"refusalRequestTooLarge": {
			"The request is larger than the computer takes.",
			"请求超出了电脑允许的大小。",
		},
		"refusalRequestTooSlow": {
			"The request did not arrive in time. Try again.",
			"请求没有及时送达，请重试。",
		},
		"refusalTimeout": {
			"The computer did not answer in time. What you asked for may still happen.",
			"电脑没有及时响应。你要求的操作可能仍会执行。",
		},
		"refusalNoPairing": {
			"This vfox+ cannot pair other devices.",
			"此 vfox+ 无法配对其他设备。",
		},
		"refusalNoQuit": {
			"This vfox+ cannot be ended from here.",
			"无法从这里结束此 vfox+。",
		},
		"refusalOtherDevicesOff": {
			"Other devices are not allowed to connect. Turn on Other devices in the settings first.",
			"目前不允许其他设备连接。请先在设置中开启其他设备。",
		},
		"refusalNoSuchAddress": {
			"The computer has no such address on a network.",
			"电脑在网络上没有这个地址。",
		},
		"refusalNoSuchDevice": {
			"No paired device has that ID. It may be revoked already.",
			"没有这个编号的已配对设备，它可能已被撤销。",
		},
		"refusalInvalidPort": {
			"Choose a port between {min} and {max}.",
			"请选择 {min} 到 {max} 之间的端口。",
		},
		"refusalPortUnavailable": {
			"Cannot listen on port {port}: {reason}. Nothing was changed.",
			"无法监听端口 {port}：{reason}。未作任何更改。",
		},
		"refusalUnknownLanguage": {
			"vfox+ has no such language.",
			"vfox+ 没有这种语言。",
		},
		"refusalVfoxOutdated": {
			"vfox {version} is too old for this. Version {minimum} or newer is needed.",
			"vfox {version} 版本过旧，无法这样操作。需要 {minimum} 或更新的版本。",
		},
		"refusalVfoxNotFound": {
			"vfox cannot be started: {reason}",
			"无法启动 vfox：{reason}",
		},
		"refusalEnvironmentNotRunning": {
			"The environment is not running. Start it first.",
			"该环境没有运行，请先启动它。",
		},
		"refusalEnvironmentUnreachable": {
			"The environment cannot be reached: {reason}",
			"无法连接该环境：{reason}",
		},
		"refusalNoSuchEnvironment": {
			"There is no such environment.",
			"没有这个环境。",
		},
		"refusalMissingFields": {
			"The request lacks something that it needs.",
			"请求缺少必需的内容。",
		},
		"refusalUnknownOperation": {
			"vfox+ does not know that operation.",
			"vfox+ 不认识这个操作。",
		},
		"refusalScopeNotOffered": {
			"From another device, only the global scope and the listed projects can be changed.",
			"在其他设备上，只能更改全局范围和列表中的项目。",
		},
		"refusalPluginSourceRefused": {
			"A plugin is added from the registry or a web address, not from a file of the computer.",
			"只能从插件库或网址添加插件，不能使用电脑上的文件。",
		},
		"refusalNotInRegistry": {
			"Only a plugin of the registry is added together with the installs that are linked to it.",
			"只有插件库中的插件，才能连同要链接的安装一起添加。",
		},
		"refusalInvalidPluginName": {
			"{name} is not the name of a plugin.",
			"{name} 不是插件名称。",
		},
		"refusalInvalidAlias": {
			"{alias} is not a name that an alias can have.",
			"{alias} 不能用作别名。",
		},
		"refusalInvalidVersion": {
			"vfox takes no version called {version}.",
			"vfox 不接受名为 {version} 的版本。",
		},
		"refusalLinkNameInvalid": {
			"{name} cannot be the name of a version.",
			"{name} 不能用作版本名称。",
		},
		"refusalLinkNameInstalled": {
			"A version of {sdk} called {name} is installed already.",
			"已安装了名为 {name} 的 {sdk} 版本。",
		},
		"refusalLinkNameLinked": {
			"{name} of {sdk} is linked already, to {target}.",
			"{sdk} 的 {name} 已链接到 {target}。",
		},
		"refusalLinkNameAlias": {
			"An alias of {sdk} is called {name} already, for {target}.",
			"{sdk} 已有名为 {name} 的别名，指向 {target}。",
		},
		"refusalNoSuchTask": {
			"There is no such task.",
			"没有这个任务。",
		},
		"refusalNoTaskLog": {
			"No full log was kept for this task.",
			"此任务没有保存完整日志。",
		},
		"refusalNoSuchPlugin": {
			"vfox has no plugin called {name}. Add it first.",
			"vfox 里没有名为 {name} 的插件，请先添加。",
		},
		"refusalNoSuchVersion": {
			"{name} has no installed version {version}.",
			"{name} 没有已安装的版本 {version}。",
		},
		"refusalNoProfile": {
			"vfox+ knows nothing more about {name}.",
			"vfox+ 对 {name} 没有更多了解。",
		},
		"refusalNoSearchChoice": {
			"{name} offers no choice of what it lists.",
			"{name} 没有可选择的列表范围。",
		},
		"refusalUnknownSearch": {
			"{name} does not list {value}.",
			"{name} 的列表范围里没有 {value}。",
		},
		"refusalDetectUnsupported": {
			"{name} cannot look for the installs on the computer.",
			"{name} 无法查找电脑上已有的安装。",
		},
		"refusalUnknownVariable": {
			"{name} does not read the variable {key}.",
			"{name} 不读取变量 {key}。",
		},
		"refusalVariableNotAddress": {
			"{key} must be an address that starts with http:// or https://.",
			"{key} 必须是以 http:// 或 https:// 开头的地址。",
		},
		"refusalVariableNotChoice": {
			"{key} takes one of its listed values.",
			"{key} 只能取列出的值之一。",
		},
		"refusalVariableNotText": {
			"{key} takes one line of text that is not too long.",
			"{key} 只能是一行不太长的文本。",
		},
		"refusalUploadUnreadable": {
			"The uploaded file could not be read.",
			"无法读取上传的文件。",
		},
		"refusalProjectNotSuggested": {
			"From another device, only the projects that the computer suggests can be added.",
			"在其他设备上，只能添加电脑建议的项目。",
		},
		"refusalNoSuchProject": {
			"That project is not in the list.",
			"列表中没有这个项目。",
		},
		"refusalNoDirectory": {
			"The folder {path} does not exist.",
			"文件夹 {path} 不存在。",
		},
		"refusalInstallRunning": {
			"vfox is being installed already.",
			"vfox 正在安装。",
		},
		"refusalNotPlanned": {
			"The release to install is not the one that was planned. Look for it again.",
			"要安装的版本与之前计划的不同，请重新查找。",
		},
		"refusalGatewayNotPaired": {
			"The gateway is not paired with a vfox+. Open its page and pair it.",
			"网关尚未与 vfox+ 配对。请打开网关的页面进行配对。",
		},
		"refusalInstanceUnreachable": {
			"The gateway cannot reach vfox+ at {address}: {reason}",
			"网关无法连接 {address} 上的 vfox+：{reason}",
		},
		"refusalInstanceCertificate": {
			"The certificate of vfox+ at {address} is not the one that was trusted: it is {fingerprint}, and {trusted} was trusted.",
			"{address} 上 vfox+ 的证书不是之前信任的那个：现在是 {fingerprint}，之前信任的是 {trusted}。",
		},
		"refusalInstanceChanged": {
			"The gateway was paired with another vfox+ while this was under way.",
			"进行期间，网关改为与另一个 vfox+ 配对了。",
		},
		"refusalSessionRenewed": {
			"The gateway renewed its session meanwhile. Try again.",
			"网关刚刚更新了会话，请重试。",
		},
		"refusalGatewayRenews": {
			"The gateway renews its session at vfox+ itself.",
			"网关会自行更新它在 vfox+ 的会话。",
		},
	})
}

// Refusal says why the computer refused a request, in the current language: the words of code, with the
// values of params put where the message names them. The values are put as they are, whatever they look
// like. It is false for a code that the app has no words for, and for one whose message names a value that
// params lacks, as a computer that names fewer values than the words need: the caller then shows the message
// of the computer, which is better than a gap.
func Refusal(code string, params map[string]string) (string, bool) {
	key := refusalWords[code]
	if key == "" {
		return "", false
	}
	var said strings.Builder
	for rest := Text(key); rest != ""; {
		open := strings.IndexByte(rest, '{')
		if open < 0 {
			said.WriteString(rest)
			break
		}
		length := strings.IndexByte(rest[open:], '}')
		if length < 0 {
			said.WriteString(rest)
			break
		}
		value, named := params[rest[open+1:open+length]]
		if !named {
			return "", false
		}
		said.WriteString(rest[:open])
		said.WriteString(value)
		rest = rest[open+length+1:]
	}
	return said.String(), true
}
