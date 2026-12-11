---
name: sa2-book-session
description: 使用 SuperAcademy sa2 CLI 准备或创建一对一导师课次，核对合同权益、时段和会议结果。
---

<!-- Generated from sa2-sessions. Update the business guide and run go run ./tools/skillcheck -sync-legacy. -->

# 一对一导师课

新预约时，按[准备和提交新预约](references/booking.md)核对合同权益、双方时段、计划和提交结果。

查找已有课次、跟进建会、改期或课前取消时，按[跟进与变更](references/existing.md)核对课次、原操作和会议状态。

命令返回错误时，按[错误码处置](references/errors.md)判断下一步；通用错误和退出码见 `agent-cli-usage`。

每份计划绑定账号和 API origin。提交结果未知时按原请求 ID 核对。顾问沟通课使用 `sa2-manage-comm-session`。
