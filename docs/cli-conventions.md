# 命令开发约定

`cmd/sa2/main.go` 注入标准输入输出、配置、HTTP 客户端和系统凭据库。`cmd/sa2/commands/registry.go` 组装业务模块，生产入口和黑盒测试共用这一份命令表。

| 目录 | 职责 |
| --- | --- |
| `internal/app` | 解析全局参数，按最长命令路径分发，准备凭据、输出 JSON 和退出码，处理私有计划的预览及确认 |
| `internal/modules/<业务>` | 声明公开命令路径和帮助，校验本业务参数，执行权限检查、预览、业务请求和回读 |
| `internal/platform` | HTTP、令牌续期、钥匙串、锁、配置、参数校验、错误类型和 OpenAPI 结构查询 |
| `internal/testkit`、`test/e2e` | 模拟 HTTP 传输和独立进程回归 |
| `test/skill-evals`、`tools/skillcheck` | 验证技能示例能解析、文档引用可用及历史安装入口与业务正文一致 |

各业务模块在 `Operations` 中登记每条可执行路径，包括兼容别名。重复路径会在组装命令表时失败。`app.Direct` 用于直接执行的命令，`app.FlagConfirmation` 用于预览后加 `--confirm` 提交的命令，`app.PlanConfirmation` 要求提交时同时提供确认标志和计划文件。分发器根据解析后的参数选择预览或提交，业务模块负责权限检查、计划校验和结果回读。

`sa2 schema` 由注册表内置提供，从各模块登记的 `Operations` 和帮助中的 `sa2 …` 用法行生成命令说明，因此帮助中的用法行要以完整命令路径开头；占位符（如 `RESOURCE`）只匹配没有专属用法行的命令。`sa2 skills` 位于 `internal/modules/guides`，读取 `skills/embed.go` 打包的技能。两者都是 `app.Local` 命令。

`internal/modules/placement` 的 `referrals`、`bd`、`proxy`、`job-archive` 由操作表生成：每行声明 HTTP 方法、路径、是否写入、预览时回读的路径和影响说明，路径与查询参数及其类型、枚举取自 `contracts/placement` 快照，请求体经 `--input` 按快照校验字段。返回密码的接口在输出中隐藏密码字段，新密码只从标准输入读取。

`internal/modules/students/records` 的 `students table`、`profile`、`records`、`offers`、`incentives`、`feishu`、`ai-profile`、`merge` 按同样的方式由操作表生成，参数取自 `contracts/student-records` 快照。名称含糊的路径参数可在操作表中改用更清楚的选项名，例如飞书群绑定的 `{id}` 对应 `--binding-id`。预览回读需要请求体中的字段时（如月报月份），由操作表声明并作为查询参数发送。

`app.Authenticated` 模式在校验参数后续期一次，`app.CredentialStore` 给登录和退出等命令提供凭据库，`app.Local` 用于离线操作。

调用 `api.Client.Call` 时由模块提供方法、路径、参数和响应结构。GET 默认按读取处理，其他方法在超时、服务端异常或响应无法验证时按结果未知处理。预览接口和上传准备接口在调用处显式声明已有语义。HTTP 路由未部署、业务拒绝、提交结果未知分别沿用各命令的公开错误码。

改动前核对命令帮助、JSON 字段、错误码、退出码，以及是否需要 `--confirm` 或计划文件。服务端业务错误在 JSON 中保留 `error.httpStatus` 和有限长度的 `error.message`；提交结果不确定时仍使用专门错误码，不把它当作明确失败。写操作测试要同时观察请求次数和请求体。约课计划还要校验账号、origin、请求 ID 和版本，文件计划还要核对内容摘要。新增或变更 API 时同步[接口契约](../contracts/README.md)。
