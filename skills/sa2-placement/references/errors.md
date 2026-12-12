# 岗位与投递错误码

先读 stdout 的 `error.code`。通用错误码（`FORBIDDEN`、`NOT_FOUND`、`CONFLICT`、`API_ERROR` 等）和退出码见 `sa2-shared`。

| 错误码 | 含义 | 动作 |
| --- | --- | --- |
| `PLACEMENT_OUTCOME_UNKNOWN` | 写操作已发出，但没有收到可确认的结果 | 不要重复提交。岗位用 `jobs list` 按关键词或 `--job-ids` 回查；投递用 `applications history` 查看最新状态；内推企业、保岗企业、代投学生和问卷用对应的 `get` 或 `list` 回查，再报告实际结果。批量推荐和代投投递还要核对学生的权益是否被重复扣除 |
| `STALE_APPLICATION` | 预览之后投递状态被改过，`error.lastStatus` 是现在的状态 | 重新预览，向用户说明变化并重新取得同意 |
| `APPLICATION_NOT_FOUND` | 在该学生名下找不到这条投递 | 用 `applications list --student-id` 核对学生和投递 ID；可能是学生选错或当前身份看不到 |
| `JOB_NOT_FOUND` | 该投递类型下没有这个在架岗位 | 核对岗位 ID 和 `--type`；岗位可能已经下架 |
| `JOB_ALREADY_APPLIED_WITHIN_5_DAYS` | 5 天内已投过相同或相近的岗位，`error.details.duplicates` 列出重复项 | 按[投递记录](applications.md)中"5 天内重复投递"的步骤请用户逐个确认 |
| `PLACEMENT_API_NOT_DEPLOYED` | 所选环境没有部署这个接口 | 报告环境和命令，不改用其他命令代替 |
| `CONFLICT` | 投递状态被同时修改 | 用 `applications history` 读回最新状态后重新预览 |

服务端拒绝时，`error.message` 通常会说明原因，常见的有：

- 状态不允许这样流转（如 `INVALID_STATUS_TRANSITION`、`JOB_APPLICATION_STATUS_INVALID`）：按状态表选择允许的目标状态，或告知用户当前状态不能这样改。
- 内推改为已投递缺少合同：补充 `--contract-id` 后重新预览。
- 状态时间在未来或过早：请用户提供实际发生的时间。
- `JOB_POSITION_ALREADY_EXPIRED`：岗位已经是过期状态，无需再标记。

参数格式错误返回退出码 2 的 `INVALID_ARGUMENT`，请求不会发出，按 `error.message` 修正参数即可。
