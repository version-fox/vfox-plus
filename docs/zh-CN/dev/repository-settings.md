# 仓库的设置

> [English](../../en/dev/repository-settings.md)

[发布](contributing.md#发布)依赖 GitHub 上仓库的一些设置，而仓库里没有任何文件保存它们。本文是它们的记录：每项设置是什么，为什么是这样。仓库只有一位维护者，每次发布都由这位维护者发起并批准，所以这些设置让一个人就能完成发布，不等第二个人。改动这些设置要由仓库管理员在 GitHub 上进行，本文与下面的检查随之一起改，放在同一个 Pull Request 里。

发布依赖两件事：

- **`release` 环境里的一次批准。** 这个环境设有必需的审核者（required reviewers）：发布的运行在 `sign-windows`（读取发布的 secret 并签名的任务）之前停下，直到一位审核者批准；发布随后进行，不再等第二次批准。
- **版本提交及其标签的推送。** `publish` 任务用工作流的令牌（`GITHUB_TOKEN`，以 GitHub Actions 应用的身份推送）把设置版本的提交推到 `main`，然后推送标签 `v<版本>`。这次推送把 `main` 快进一个新提交，这个提交不经任何 Pull Request、没有跑过任何检查、也没有签名：`main` 上要求其中任何一样的规则都会拒绝它，限制谁能创建标签、或要求其中任何一样的标签规则也会拒绝标签，发布就会在一切签好之后停下。

`vfxtool check-settings` 读取这些设置并与本记录对照，[`settings.yml`](../../../.github/workflows/settings.yml) 每周一运行它，也可以手动发起。它用 GET 请求和本次运行的令牌读取：这个令牌能读这些设置，却一项也改不了。设置与记录不符时，无论是更严还是更松，它都报告，于是每次改动都会显示为一次失败的运行：要么把设置改回去，要么让本记录随之改动。它还单独报告无论记录怎么写都会让发布失败的情况：运行不等任何批准，以及 `main` 上的规则或保护、版本标签上的规则拒绝 `publish` 推送的内容。Pull Request 改不了设置，所以这个工作流不在 Pull Request 上运行。

## 发布的环境

`release` 环境（Settings、Environments、`release`）保存发布的 secret 与它在 Azure 中的身份；负责签名的任务 `sign-windows` 是唯一指定它的任务。一次发布在这里等待批准。

| 设置 | 是 | 原因 |
| --- | --- | --- |
| Required reviewers | 团队 `@version-fox/vfox-maintainers` 与 `@version-fox/vfox-committers` | 运行在给包签名之前，要由其中一个团队的成员批准，发布随后进行；没有必需的审核者，运行就会签名并发布没有任何人批准过的东西 |
| Prevent self-review（`prevent_self_review`） | 关 | 发起发布的维护者自己批准它；打开这项设置后，发起运行的人不能批准它，发布就要等第二个人，而只有一位维护者的仓库没有这个人 |
| Allow administrators to bypass configured protection rules（`can_admins_bypass`） | 开，即 GitHub 的默认值 | 管理员可以不经批准就让等待批准的运行继续（*Start all waiting jobs*）；只有一位维护者、且这位维护者本来就批准自己发起的运行时，这做不到维护者的批准做不到的事。组织的所有者也是仓库的管理员 |
| Deployment branches and tags | 选定的：分支 `main` 与标签 `v*`，别无其他 | 只有 `main` 或某个版本标签的运行能拿到 secret；Azure 的联合凭据绑定在这个环境上（见[发布的签名](packaging-windows.md#发布的签名)） |

所以这次批准并没有给发布带来第二个人：它是维护者看过构建之后，放运行去签名与发布的那一步。能发起发布、却不在这两个团队里的人，仍要等其中一个团队的成员批准。

## main 分支

`main` 没有规则集（Settings、Rules、Rulesets），也没有经典的分支保护（Settings、Branches）：没有禁止删除它或强推的规则，也没有必需的状态检查。仓库只有一位维护者，由这位维护者合并 Pull Request、制作发布。发布不依赖 `main` 的任何规则，而它推送版本提交，恰恰依赖 `main` 上没有拒绝这次推送的规则。

必需的状态检查（required status check）是分支的规则点名的检查，例如某个工作流的某个任务：只有这个检查在某个提交上通过之后，GitHub 才让这个提交进入该分支，在那之前 Pull Request 不能合并，推送也会被拒绝。`main` 没有这样的检查，因为发布用不着：它在构建之前运行 `vfxtool check-ci`，除非发布所用提交的 `mygo`、`phone` 与 `repository` 都已通过，否则就停下（见[发布](contributing.md#发布)）。必需的检查会拒绝版本提交（它上面没有跑过任何检查），还会卡住每个没有改动 `mygo.yml` 或 `phone.yml` 所关心路径的 Pull Request，因为这些检查在那里永远不会报告结果。

检查读取仓库与组织里处于启用状态的规则集作用于 `main` 的规则（`GET /repos/{owner}/{repo}/rules/branches/main`），以及分支本身（`GET /repos/{owner}/{repo}/branches/main`）：后者说明是否开启了经典保护、它要求哪些状态检查；经典保护的其他设置只有管理员的令牌才能读。`main` 上的任何规则或保护都是与本记录的偏差，而它对版本提交的推送做什么，决定它是否也会让发布失败：

- 限制创建、删除或标签名称、禁止强推、要求线性历史，或只对 Pull Request 提要求（Copilot 的审查，或代码质量、代码覆盖率、许可证合规的结果）的规则，放行这次推送；
- 限制更新，或要求 Pull Request、状态检查、签名的提交、部署、工作流或合并队列的规则，拒绝这次推送；
- 限制提交的元数据、分支名称或推送的文件，或要求代码扫描结果的规则，是否拒绝取决于它的具体设置；检查不认识的规则，以及不要求任何状态检查的经典保护，也是如此：检查把它们都算作会让发布失败。

谁可以绕过一个规则集，检查看不到：GitHub 只把这一点展示给管理员。如果 `main` 将来要加保护，请用检查读得到的规则集，而不要用经典保护。

## 版本标签

没有任何规则集作用于版本标签 `v*`（Settings、Rules、Rulesets，仓库与组织里针对标签的规则集）：发布在版本提交之后推送标签 `v<版本>`，不能有任何东西拒绝它。API 只列出作用于分支的规则，不列出作用于标签的规则，因此检查读取针对标签的规则集（`GET /repos/{owner}/{repo}/rulesets?targets=tag`）以及其中处于启用状态的每一个（`GET /repos/{owner}/{repo}/rulesets/{id}`），取其中名称范围可能包含版本标签的那些。其中的任何规则都是与本记录的偏差，而它对标签推送做什么，决定它是否也会让发布失败：

- 限制更新或删除、禁止强推、要求线性历史的规则放行新标签；
- 限制创建，或要求状态检查、部署、签名提交的规则拒绝它；
- 限制标签名或提交元数据的规则是否拒绝取决于它的设置，检查不认识的规则也一样。

## 智能体的规则

在仓库里用 [OpenCode](https://opencode.ai) 工作的智能体受 [`opencode.jsonc`](../../../opencode.jsonc) 约束，这个文件就在仓库里，并在仓库里测试：它让智能体推送自己的分支、开 Pull Request 并在上面评论，而拒绝强推、删除、推到 `main` 或推送标签的推送，无论用户自己的规则如何。vfxtool 的一个测试按 OpenCode 的方式读取这些规则，并用它们应当允许与拒绝的命令来约束它们。模式无法穷尽一条命令的所有写法，而 `main` 上没有规则集来拒绝模式放过的推送：GitHub 把智能体的推送当作它所用凭据的那个人的推送。

## 检查设置

```sh
go -C shared/tooling run ./cmd/vfxtool check-settings
```

公开仓库的设置不用令牌也能读。没有令牌时，GitHub 对一台计算机每小时只回答 60 个请求，而检查要发五个请求，每个生效的标签规则集再加一个；设置了 `GH_TOKEN` 时，检查会带上这个令牌，限额就是令牌的限额。`--repository OWNER/NAME` 检查另一个仓库（默认是 `GITHUB_REPOSITORY`，或 `version-fox/vfox-plus`）。检查用来对照 GitHub 的记录是 `ReleaseSettings`（[`shared/tooling/internal/release/settings.go`](../../../shared/tooling/internal/release/settings.go)），它随本文一起改。
