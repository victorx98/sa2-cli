# 推荐信错误码

先读 stdout 的 `error.code`。本页只列推荐信命令的专属错误码。`FORBIDDEN`、`NOT_FOUND`、`CONFLICT`、`API_ERROR` 等通用错误码，以及退出码的含义见 `sa2-shared`。

| 错误码 | 含义 | 动作 |
| --- | --- | --- |
| `STALE_RECOMM_LETTER_PLAN` | 预览之后学生的推荐信、余额或本地文件变了 | 重新 `sa2 recomm-letters list` 核对，重新预览并重新取得同意 |
| `OUTCOME_UNKNOWN` | 提交可能已生效，但 CLI 没能读回确认。`error` 里带 `action`、`studentId` 和 `letterId` | 先用 `list` 读回再决定，不要直接重试 |
| `RECOMM_LETTER_NOT_FOUND` | 该学生没有这封未删除的推荐信 | 重新列出推荐信核对；不要换学生查询 |
| `RECOMM_LETTER_TYPE_UNAVAILABLE` | 学生合同里没有这个推荐信类型的可用次数，或它不是顶层推荐信类型 | 用 `sa2 recomm-letters types --student-id STUDENT_ID` 重查 |
| `PACKAGE_TYPE_REQUIRED` / `PACKAGE_TYPE_NOT_APPLICABLE` | 该类型必须选套餐，或套餐不属于该类型 | 按 `types` 返回的 `children` 重选 |
| `RECOMM_LETTER_ALREADY_BILLED` / `RECOMM_LETTER_NOT_BILLED` | 计费状态与操作不符 | 读回推荐信后告诉顾问 |
| `RECOMM_LETTER_TYPE_ALREADY_BILLED` | 同类型同套餐下已有另一封计费，`billingBlockedBy` 指向它 | 告诉顾问；确需改计这封，先取消那一封的计费 |
| `BILLED_RECOMM_LETTER_CANNOT_DELETE` | 已计费不能删除 | 先取消计费 |
| `RECOMM_LETTER_CONTRACT_MISMATCH` | 合同不属于该学生 | 用 `sa2 contracts list --student-id STUDENT_ID` 重选 |
| `INSUFFICIENT_BALANCE` / `ENTITLEMENT_AMBIGUOUS` | 合同推荐信次数不足，或有多条同类权益 | 见[计费](billing.md)；多条权益交合同负责人 |
| `MENTOR_NOT_FOUND` | 没有这个在职导师 | 重新查导师并请顾问确认 |
| `RECOMM_LETTER_MENTOR_PRICE_NOT_CONFIGURED` | 导师没有该推荐信类型的有效价格 | 见[计费](billing.md) |
| `RECOMM_LETTERS_API_NOT_DEPLOYED` | 当前环境没有推荐信接口 | 报告环境和缺少的能力 |

退出码 2 的 `INVALID_RECOMM_LETTER_FILE` 表示本地文件不可读、为空、超过 10 MiB 或不是 `.pdf`、`.doc`、`.docx`，请求不会发到服务端。

用 `sa2 files download` 下载 `s3Key` 以 `recomm-letters/` 开头的推荐信时，如果返回 `API_ERROR` 且信息为 `Invalid S3 key`，表示当前服务端还不允许下载这个目录，网页同样打不开。如实告诉顾问并交系统管理员，不要换目录重新上传。
