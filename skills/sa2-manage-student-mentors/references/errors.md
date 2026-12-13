# 学生档案错误码

先读 stdout 的 `error.code`。通用错误码（`FORBIDDEN`、`NOT_FOUND`、`CONFLICT`、`API_ERROR` 等）和退出码见 `agent-cli-usage`。

| 错误码 | 含义 | 动作 |
| --- | --- | --- |
| `STUDENT_RECORD_OUTCOME_UNKNOWN` | 写操作已发出，但没有收到可确认的结果 | 不要重复提交。资料用 `students profile get`、服务记录和 Offer 用 `students records get`、激励用 `students incentives list`、飞书群用 `students feishu list` 回查，再报告实际结果。飞书推送结果不明时，请用户在群里确认消息是否已发出，**不要再发一次** |
| `STUDENT_RECORDS_API_NOT_DEPLOYED` | 所选环境没有部署这个接口 | 报告环境和命令，不改用其他命令代替 |
| `MENTOR_ASSIGNMENT_OUTCOME_UNKNOWN` | 建立长期导师关系的结果不明 | 用 `students mentors list` 核对这一对关系 |
| `CONFLICT` | 登录邮箱已被别的账号使用；激励已申请过；合并预览之后数据有变化 | 邮箱：请用户确认其他邮箱。激励：先撤回再申请。合并：重新预览 |
| `FEISHU_CHAT_NOT_ACCESSIBLE` | Mira 机器人不在这个群里 | 请用户先把 Mira 拉进群，再重新查找 |
| `FEISHU_CHAT_ID_INVALID` | 群 ID 格式不对 | 群 ID 以 `oc_` 开头；不确定时用 `students feishu candidates` 按群名查 |
| `FEISHU_CHAT_ALREADY_BOUND` | 这个群已经绑给了该学生 | 用 `students feishu list` 查看，无需再绑 |
| `FEISHU_CHAT_BOUND_TO_OTHER_STUDENT` | 这个群已经绑给了别的学生 | 告诉用户；一个群只能绑一个学生 |
| `FEISHU_MEMBER_NOT_IN_CHAT` | 选的学生不在群里 | 用 `students feishu members` 重新选 |
| `FEISHU_CHAT_BINDING_NOT_FOUND` | 绑定 ID 不存在 | 用 `students feishu list` 取 `id`（绑定 ID），不要用 `chatId` |
| `FEISHU_CHAT_NOT_LINKED` | 学生还没有绑定群 | 先按[飞书群](feishu.md)绑定 |
| `MIRA_GROUP_NOTIFICATION_DISABLED` | 系统设置里关闭了 Mira 群通知 | 报告给用户，由管理员决定是否开启；不要换方式推送 |
| `MONTHLY_REPORT_NOT_FOUND` | 这个月份没有可推送的月报 | 用 `sa2-manage-monthly-report` 核对月报 |
| `MONTHLY_REPORT_CARD_TOO_LARGE` | 月报卡片超出飞书的长度限制 | 请用户精简开场白、提醒或关注点后重新预览 |
| `FEISHU_SEND_FAILED`、`FEISHU_TEST_MESSAGE_FAILED`、`FEISHU_API_FAILED` | 飞书接口失败 | 先用 `students feishu list` 和群里的消息确认是否已发出，再决定是否重试 |

服务端拒绝时，`error.message` 通常会说明原因，常见的有：

- 激励 `Required: …`：缺少列出的必填项，按[服务激励](service-records.md)补齐。
- `Set the contract's SOP flow before applying`：合同还没设置 SOP 流程。
- `This SOP flow needs a … offer`：结束服务激励需要指定类型的 Offer，或填 `noOffer: true`。
- `Fill in the offer's company, job title, salary and currency`：先把 Offer 的公司、职位、薪资和币种补全。
- `Only the contract's counselor or an admin can apply`：只有该合同的顾问或管理员能申请，报告给用户。

参数格式错误返回退出码 2 的 `INVALID_ARGUMENT`，请求不会发出，按 `error.message` 修正参数即可。
