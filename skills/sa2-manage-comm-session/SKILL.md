---
name: sa2-manage-comm-session
description: 使用 sa2 CLI 为顾问查询、准备、预约和管理名下学生的沟通课，包括导师沟通、顾问沟通、战略沟通课、查沟通课会议、改期或取消。
---

<!-- Generated from sa2-comm-sessions. Update the business guide and run go run ./tools/skillcheck -sync-legacy. -->

# 管理学生沟通课

先用 `sa2 comm-sessions --help` 核对版本能力。缺少命令时说明需要升级。若命令返回 `COMM_SESSIONS_API_NOT_DEPLOYED`，说明当前环境尚未部署顾问沟通课 API。沿用任务的 API origin 和登录身份，登录恢复见 `agent-cli-usage`。

- 已知学生 ID 时直接使用；只有姓名时从 `sa2 students list` 的名下学生中定位并检查分页。重名或同日多节时先确定目标。导师沟通属于沟通课；一对一 GAP 分析辅导使用 `sa2-book-session`，建立长期导师关系使用 `sa2-manage-student-mentors`。请求只说“导师的课”且上下文无法辨认时先确认课种。
- 查询使用 `list`、`get --id ID` 或 `categories`。创建时使用分类查询返回的 code。为其他顾问排课时，区分目标顾问与实际创建人。只在指定导师时传导师 ID。
- “准备”或“看看”止于只读预览。创建预览示例：`sa2 comm-sessions create --student-id S --mentor-id M --title '导师沟通' --start 2027-01-05T09:00:00+08:00 --timezone Asia/Shanghai`。核对人员、时间、时长及学生／导师档期影响。飞书建会和通知异步执行；系统不检查顾问日历冲突。
- 编辑与改期使用 `update --id ID`，仅传要修改的字段。取消使用 `cancel --id ID --reason TEXT`。已有分类调整走网页专门入口。具体操作获授权后，使用核对过的参数加 `--confirm` 提交一次。
- 建会进度使用 `sa2 comm-sessions wait --id ID --timeout 60s`。遇到 `COMM_WAIT_TIMEOUT` 保留原 ID 继续查询。遇到 `COMM_MEETING_FAILED` 报告失败。改期、取消回执表示本地结果，外部会议同步单独核对。
- 遇到 `COMM_SESSION_OUTCOME_UNKNOWN`，创建按学生和预约时间查列表，编辑或取消按原 ID 回查；结果未厘清时停止提交。遇到权限拒绝、目标缺失或状态冲突，报告当前身份与具体阻断。
