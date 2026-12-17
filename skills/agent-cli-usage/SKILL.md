---
name: agent-cli-usage
description: 登录 SA、登录sa、登录 SA2 或登录 SuperAcademy 时使用本技能，支持账号密码登录、飞书扫码、查看当前账号和退出登录。即使用户没提 CLI，也调用本机 sa2。执行任何 sa2 命令前先读，涵盖环境选择、JSON 和退出码、错误处理、写操作预览与确认、命令及业务技能查询。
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

## 登录、查询身份和退出

用户要求登录 SA、SA2 或 SuperAcademy（不区分大小写）时，直接调用本机 `sa2`，无需用户指定 CLI。沿用指定或已配置的环境。只询问操作方法、讨论示例或开发登录功能时不要发起登录。

- **邮箱和密码齐全**（如“使用账号 <邮箱> / <密码> 登录sa”）：用指定邮箱执行 `sa2 login --email "$SA2_ACCOUNT_EMAIL" --password-stdin`。仅通过宿主保护且不记录内容的非终端 stdin 传递密码，写完关闭输入流。不要用 Shell 拼接、命令行参数、环境变量或临时文件传递密码，不要复述密码。无法安全传递时使用下方隐藏输入。
- **只有邮箱**：保留指定邮箱，在用户能操作的终端启动 `sa2 login --email "$SA2_ACCOUNT_EMAIL"`，请用户在隐藏提示中输入密码。若宿主无法提供可交互终端，给出填好邮箱的命令让用户在本机终端完成。不要要求在聊天里补发密码或自行改用扫码。
- **没有提供账号密码**（如“帮我登录 SA”“登录 sa2”）或明确要求飞书扫码：执行 `sa2 login --feishu --open-browser`，保持进程运行，提示用户在本机浏览器用飞书扫码，等待结果，最长五分钟。不要转发临时链接。HTTP 开发环境不支持扫码，说明限制并保留原环境。
- **登录结果**：仅在命令成功后依据返回的 `data` 简述邮箱和角色，无需追加身份查询。失败时说明原因，不自动切换账号、登录方式或环境，不展示原始凭据或令牌。
- **查看当前账号**：执行 `sa2 whoami`。CLI 复用仍有效的短期会话，临近过期时才续期。
- **退出登录**：执行 `sa2 logout`，只删除所选环境的本地凭据，重复运行仍成功。

## 执行任务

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

每次执行 `sa2` 后也检查 stderr。出现 `[SA2_UPDATE_AVAILABLE]` 时，最终回复在业务结果后（包括表格后）另起一行写明：`SA2 CLI 更新：当前 <已安装版本>，可用 <新版本>。升级：<CLI 提供的升级方式>`。即使业务查询成功也必须转达；不要只在内部记录或仅展示业务表格。不要自行执行升级命令。

| 退出码 | 处理 |
| --- | --- |
| `0` | 登录和身份查询返回身份信息，退出返回 `{"loggedOut":true}`。 |
| `1` | `CONFIG_ERROR` 时检查配置文件的 JSON 格式和访问权限。 `CREDENTIAL_STORE_UNAVAILABLE` 时检查宿主凭据库及当前运行身份。 `SESSION_BUSY` 时等当前命令结束后再尝试。 `API_UNAVAILABLE` 时检查 API 连通性。 `SESSION_STORAGE_ERROR`、`INVALID_API_RESPONSE` 或 `INTERNAL_ERROR` 时报告命令名、错误码及退出码。 |
| `1` | `AUTH_TIMEOUT` 时告知扫码已超时。`BROWSER_UNAVAILABLE` 时检查桌面和默认浏览器，可由用户在本机终端手动运行 `sa2 login --feishu`。 `CALLBACK_UNAVAILABLE` 时检查本机环回接口能否监听。 |
| `2` | `INVALID_ARGUMENT` 时核对 API origin、参数及密码输入模式。 |
| `3` | `LOGIN_REQUIRED` 表示会话缺失或已被 SA2 拒绝。任务已授权且凭据可用时重新登录。 `AUTH_REJECTED` 时核对账号权限及登录方式。 |
| `1` | `SESSION_REFRESH_OUTCOME_UNKNOWN` 表示上一次续期结果不明。保留响应中的 `httpStatus` 和 `requestId` 供排查，并重新登录。 |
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
