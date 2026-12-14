---
name: agent-cli-usage
description: 使用 SuperAcademy sa2 CLI 的通用规则，执行任何 sa2 命令前先读：选择 API 环境，登录、查看身份或退出（login、whoami、logout），读取 JSON 输出和退出码，处理通用错误，写操作先预览、经用户明确同意后再提交，以及用 sa2 schema 和 sa2 skills 查询命令和业务技能。具体业务流程和业务专属错误码使用对应的 sa2-<业务> 技能。
---

<!-- Generated from sa2-shared. Update the business guide and run go run ./tools/skillcheck -sync-legacy. -->

# 使用 sa2 CLI

本技能是所有 sa2 业务技能的共同前提。业务流程、业务专属错误码和恢复方法见对应的业务技能，例如一对一课见 `sa2-book-session`。

获取 SA2 系统业务数据只通过当前身份获授权的 sa2-api 接口（可由 sa2 CLI 调用）；不要直连数据库或读取本地 API 的数据库连接信息。若接口未提供所需数据，补齐接口或报告缺口，不用 SQL 只读查询绕过。

## 查询命令和技能

- 解析技能命令的结果时，在子命令后加 `--json`，避免伪终端默认返回可读文本。
- `sa2 skills list --json` 列出与本机 CLI 同版本的业务技能及其适用范围。`sa2 skills read sa2-classes --json` 读取某个技能的正文，结果中的 `files` 列出它的引用文件；在技能名后加上引用文件路径（如 `references/errors.md`）读取该文件。宿主没有安装技能目录时，用这两条命令读取。
- `sa2 schema` 列出全部命令；`sa2 schema sessions plan create` 只看指定的命令或命令组，并附带该组的完整帮助。每条命令给出 `usage` 用法行和 `confirmation` 提交方式。参数以本机的 `schema` 或 `--help` 为准，不凭记忆拼写。
- 这两组命令离线运行，不需要登录，也不访问 API。

## 选择入口和环境

- 使用已安装的 `sa2`。使用源码时先按仓库 README 构建并使用生成的二进制。
- 使用任务授权的 SA2 API origin。优先级为 `--api-url`、`SA2_API_URL` 环境变量、用户配置目录中的 `sa2-cli/config.json`。缺少配置文件时，默认地址为 `https://sa2.mentorx.org`，并在用户配置目录中创建配置文件。HTTP 仅用于环回地址，其他地址使用 HTTPS。省略认证信息、路径、查询和片段。
- 本地开发使用 `sa2 --dev <命令>` 直连 `http://localhost:8094`，登录及后续命令都使用这个全局选项。它与 `--api-url` 互斥，本地 HTTP 使用邮箱登录。飞书扫码需要支持 `/auth/cli` 的 HTTPS 站点。
- 使用当前 OS 账户可访问的系统凭据库。Linux 无桌面宿主需要预配持久加密、已解锁的 Secret Service。

## 执行任务

- 用 `sa2 whoami` 查看当前身份的 `id`、`email` 和 `roles`。每次调用都会刷新并轮换令牌。只在任务确实需要身份检查时执行。
- 邮箱登录使用 `sa2 login --email "$SA2_ACCOUNT_EMAIL"`。有终端时由用户通过隐藏输入完成。自动化加上 `--password-stdin`，由宿主的秘密管理器把密码直接送到子进程的 stdin 并关闭该流。密码只经隐藏输入或 stdin 提供。
- 飞书登录使用 `sa2 login --feishu`。由用户在运行 CLI 的电脑上打开终端显示的链接，再用飞书 App 扫描 `sa2-ui` 页面上的二维码。完成授权后在终端查看结果。引导用户在自己的终端读取链接，避免把临时链接复制到聊天或日志。
- 用户要求结束 CLI 会话时执行 `sa2 logout`。它只删除所选环境的本地凭据，重复运行仍成功。
- 业务操作使用对应的业务技能。不确定该用哪一个时运行 `sa2 skills list`，按描述选择；描述都不适用时说明缺少的能力，不要用相近的命令代替。

## 写操作的通用规则

`sa2 schema` 中每条命令的 `confirmation` 表示提交方式：

| 值 | 提交方式 |
| --- | --- |
| `none` | 直接执行。不代表只读，写操作同样要先取得授权 |
| `flag` | 不带 `--confirm` 时只返回预览，用户同意后加 `--confirm` 提交 |
| `plan` | 先用 `--out FILE` 生成私有计划文件并返回预览，用户同意后用 `--plan FILE --confirm` 提交。计划绑定账号和 API origin，过期后重新预览 |

- 提交前向用户展示预览中的对象、改动和影响，取得用户对这一笔操作的明确同意。查询、预览、"测试一下"或笼统的验证要求都不构成写入授权。
- 预览之后对象、参数或影响发生变化时，重新预览并重新取得同意。
- 提交结果不明（`OUTCOME_UNKNOWN` 或以 `_OUTCOME_UNKNOWN` 结尾的错误码）时，不要换键重发，也不要另建一笔。按对应业务技能核对原操作或回读目标对象，再决定下一步。

## 读取结果

业务 stdout 是单行 JSON。成功读取 `data`，失败依据 `error.code` 选择动作。交互提示来自 stderr，帮助和版本为文本。

| 退出码 | 处理 |
| --- | --- |
| `0` | 登录和身份查询返回身份信息，退出返回 `{"loggedOut":true}`。 |
| `1` | `CONFIG_ERROR` 时检查配置文件的 JSON 格式和访问权限。 `CREDENTIAL_STORE_UNAVAILABLE` 时检查宿主凭据库及当前运行身份。 `SESSION_BUSY` 时等当前命令结束后再尝试。 `API_UNAVAILABLE` 时检查 API 连通性。 `SESSION_STORAGE_ERROR`、`INVALID_API_RESPONSE` 或 `INTERNAL_ERROR` 时报告命令名、错误码及退出码。 |
| `1` | `AUTH_TIMEOUT` 时重新运行飞书登录命令。 `CALLBACK_UNAVAILABLE` 时检查本机环回接口能否监听。 |
| `2` | `INVALID_ARGUMENT` 时核对 API origin、参数及密码输入模式。 |
| `3` | `LOGIN_REQUIRED` 表示会话缺失或无法确认续期结果。任务已授权且凭据可用时重新登录。 `AUTH_REJECTED` 时核对账号权限及登录方式。 |
| `130` | `CANCELLED`，结束当前操作。 |

## 通用业务错误（退出码 1）

业务失败也用退出码 1，但错误码来自服务端或命令本身，不是认证问题：

| 错误码 | 含义 | 动作 |
| --- | --- | --- |
| `FORBIDDEN` | 当前身份无权执行该操作 | **不要**重新登录、换账号或换环境重试；报告所缺权限 |
| `NOT_FOUND` | 对象不存在或不在授权范围 | 不要换身份扩大查询 |
| `CONFLICT` | 服务端未细分的业务冲突 | 回读目标对象的最新状态，报告冲突项 |
| `PLAN_EXPIRED` | 计划或预览已经失效 | 重新预览并重新取得授权 |
| `STALE_SESSION` | 目标对象在预览后已被修改 | 先回读最新值，再重新预览 |
| 以 `_API_NOT_DEPLOYED` 结尾 | 目标环境未部署该业务接口 | 报告环境和缺少的能力，保留已准备的信息 |
| `API_ERROR` | 服务端未提供可识别的业务错误码 | 查看 JSON 中的 `error.httpStatus` 和 `error.message`，报告状态码及服务端消息；消息缺失时说明服务端未给出原因 |

其余错误码由业务命令或服务端返回，按对应业务技能处置。

退出码 2 的 `INVALID_ARGUMENT` 表示命令参数或本地校验不通过，请求不会发到服务端；用 `sa2 schema` 或 `--help` 核对后修正。
退出码 2 的 `INVALID_PLAN_FILE` 表示计划文件不可用或与本账号、origin、动作不匹配；
`PLAN_FILE_EXISTS` 表示 `--out` 目标已存在，换新文件名重新预览。两者都只在登录成功后才会出现——
未登录时业务命令先返回退出码 3 的 `LOGIN_REQUIRED`。

汇报时只使用公开身份字段或错误码。凭据由系统凭据库和 CLI 管理。
