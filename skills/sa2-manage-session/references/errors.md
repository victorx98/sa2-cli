# 一对一课错误码

先读 stdout 的 `error.code`。本页只列一对一课命令的专属错误码。`FORBIDDEN`、`NOT_FOUND`、`API_ERROR` 等通用错误码，以及退出码的含义见 `agent-cli-usage`。预览阻断码（`error.blockers`）的分类处置见[准备和提交新预约](booking.md)和[跟进与变更](existing.md)。

| 错误码 | 含义 | 动作 |
| --- | --- | --- |
| `PLAN_BLOCKED` | 预览被业务阻断，`error.blockers` 列出阻断码 | 按阻断码表分类处置，不要一律重刷预览。该响应的 `requestId` 属于本次预览，不能代作已有操作的回执 ID |
| `OUTCOME_UNKNOWN` | 提交结果不明，带原 `requestId` | 用该 requestId 查 `sa2 sessions operation --request-id …`；不要换键重发，也不要另建课次 |
| `OPERATION_NOT_FOUND` | 该 requestId 尚无可见回执 | 可能原事务还没提交，按 requestId 继续只读查询；不要据此新建课次 |
| `WAIT_TIMEOUT` | 等待同步超时，带 `sessionId` 和最后状态 | 继续只读跟踪并报告标识，交人工 |
| `SYNC_FAILED` / `SYNC_NEEDS_REVIEW` | 平台写入已受理，外部会议同步失败或待人工 | 保留 `sessionId` 与 `requestId` 交人工；不要另建课次 |
| `BOOKING_API_NOT_DEPLOYED` | 目标环境未部署预约接口 | 报告该环境缺少的能力，保留已准备的信息 |
| `ORIGIN_MISMATCH` / `BOOKING_NOT_CONFIGURED` | 预约 API 的 origin 或签名环境配置不正确 | 报告环境和错误码，交环境维护者核对 |
| `CONFLICT` | 服务端未细分的业务冲突，常见于权益或财务锁类异常 | 读回课次与预览核对，报告冲突项 |
| `PLAN_EXPIRED` | 计划超过 10 分钟有效期 | 重新预览并重新取得授权 |
| `STALE_SESSION` | 课次版本已变 | 先读回最新课次再重新计划 |
| `IDEMPOTENCY_MISMATCH` | 同一 requestId 的载荷已变 | 不要换键重发；先确认是否另起一笔 |
| `PLAN_EFFECTS_CHANGED` | 预览与提交之间业务影响已变 | 重新预览并重新取得授权 |
| `INVALID_SEARCH` | 人物搜索词为空或超过 100 字符 | 缩短关键词后重试 |
| `INVALID_BOOKING_INPUT` | 服务端拒绝了请求内容，常见于标题超过 255 字符、取消原因超过 100 字符 | 按字段要求修正后重新预览 |
| `INVALID_PLAN` | 计划令牌被篡改或损坏，服务端无法校验 | 重新预览生成新计划，不要手工编辑计划文件 |

其余业务码（如 `TIME_CONFLICT`、`INSUFFICIENT_BALANCE`、`SESSION_BILLING_LOCKED`、`MENTOR_PRICE_MISSING`、`ENTITLEMENT_AMBIGUOUS` 等）可能直接出现在 `error.code`。按阻断码表处置，结果不明的提交始终先查原回执。

退出码 2 的 `INVALID_ARGUMENT` 在一对一课命令中还包括这些本地校验：ID 格式、时区白名单、时长范围、日期顺序与 7 天窗口、起始时间的偏移与 `--timezone` 不匹配。这类错误不会发到服务端，修正参数后重试。
