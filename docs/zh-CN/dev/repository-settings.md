# 仓库的设置

> [English](../../en/dev/repository-settings.md)

[发布](contributing.md#发布)依赖 GitHub 上仓库的一些设置，而仓库里没有任何文件保存它们：谁来批准发布；发起发布的人不能同时批准它；没有管理员能绕过批准；哪些分支与标签可以使用保存发布 secret 的环境；以及 `main` 保住它的历史。本文写明它们必须是什么样。改动这些设置要由仓库管理员在 GitHub 上进行，本文与下面的检查随之一起改，放在同一个 Pull Request 里。

`vfxtool check-settings` 读取这些设置并与本文对照，[`settings.yml`](../../../.github/workflows/settings.yml) 每周一运行它，也可以手动发起。它用 GET 请求和本次运行的令牌读取：这个令牌能读这些设置，却一项也改不了。有设置与应有的不符时它就失败，逐项指出是哪一项、该怎么改，于是设置的改动会显示为一次失败的运行。Pull Request 改不了设置，所以这个工作流不在 Pull Request 上运行。

## 发布的环境

`release` 环境（Settings、Environments、`release`）保存发布的 secret 与它在 Azure 中的身份；负责签名的任务 `sign-windows` 是唯一指定它的任务。一次发布在这里等待批准。

| 设置 | 必须是 | 原因 |
| --- | --- | --- |
| Required reviewers | 团队 `@version-fox/vfox-maintainers` 与 `@version-fox/vfox-committers` | 运行在给包签名之前，要由其中一个团队的成员批准，发布随后进行 |
| Prevent self-review（`prevent_self_review`） | 开 | 发起发布的人不是批准它的人：签名与发布之前有第二个人看过这次运行 |
| Allow administrators to bypass configured protection rules（`can_admins_bypass`） | 关 | 管理员也要等待批准 |
| Deployment branches and tags | 选定的：分支 `main` 与标签 `v*`，别无其他 | 只有 `main` 或某个版本标签的运行能拿到 secret；Azure 的联合凭据绑定在这个环境上（见[发布的签名](packaging-windows.md#发布的签名)） |

## main 分支

发布的 publish 任务把设置版本的提交推到 `main`，发布的门禁（`vfxtool check-ci`）与对那个提交的检查（`vfxtool check-version-commit`）都基于 `main` 的历史作判断。必须有一个处于启用状态、以 `main` 为目标的规则集（Settings、Rules、Rulesets），含有：

| 规则 | API 中的类型 | 原因 |
| --- | --- | --- |
| Restrict deletions | `deletion` | `main` 不能被删除 |
| Block force pushes | `non_fast_forward` | 门禁读取、发布在其上推送的 `main` 的历史不会被改写 |

这两条都不妨碍发布推送：发布用本次运行的令牌把 `main` 快进，既不强推也不删除。要求推送到 `main` 之前先有 Pull Request 或先有通过的检查的规则，会拒绝这次推送，因为发布做的提交两者都没有；所以只要发布还是自己推送它的提交，规则集就不含这样的规则。规则集所要求的检查还必须在每个 Pull Request 上运行，而 `mygo.yml` 与 `phone.yml` 只在它们的路径有改动时才运行。

检查读取作用于 `main` 的规则（`GET /repos/{owner}/{repo}/rules/branches/main`），即仓库与组织的规则集里的规则，这是运行的令牌读得到的；分支的经典保护的设置只有管理员的令牌才能读，所以这些规则须来自规则集。

## 智能体的规则

在仓库里用 [OpenCode](https://opencode.ai) 工作的智能体受 [`opencode.jsonc`](../../../opencode.jsonc) 约束，这个文件就在仓库里，并在仓库里测试：它让智能体推送自己的分支、开 Pull Request 并在上面评论，而拒绝强推、删除、推到 `main` 或推送标签的推送，无论用户自己的规则如何。vfxtool 的一个测试按 OpenCode 的方式读取这些规则，并用它们应当允许与拒绝的命令来约束它们。模式无法穷尽一条命令的所有写法，所以真正守住 `main` 的是它的规则集。

## 检查设置

```sh
go -C shared/tooling run ./cmd/vfxtool check-settings
```

公开仓库的设置不用令牌也能读。没有令牌时，GitHub 对一台计算机每小时只回答 60 个请求，而检查要发三个；设置了 `GH_TOKEN` 时，检查会带上这个令牌，限额就是令牌的限额。`--repository OWNER/NAME` 检查另一个仓库（默认是 `GITHUB_REPOSITORY`，或 `version-fox/vfox-plus`）。这些设置本身在 `ReleaseSettings` 里（[`shared/tooling/internal/release/settings.go`](../../../shared/tooling/internal/release/settings.go)）。
