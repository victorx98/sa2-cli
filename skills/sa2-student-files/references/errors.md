# 学生文件错误码

先读 stdout 的 `error.code`。本页只列学生文件命令的专属错误码。`FORBIDDEN`、`NOT_FOUND`、`CONFLICT`、`API_ERROR` 等通用错误码，以及退出码的含义见 `sa2-shared`。

| 错误码 | 含义 | 动作 |
| --- | --- | --- |
| `STALE_STUDENT_FILE_PLAN` | 预览之后学生的文件或本地文件变了 | 重新 `sa2 student-files list` 核对，重新预览并重新取得同意 |
| `OUTCOME_UNKNOWN` | 提交可能已生效，但 CLI 没能读回确认。`error` 里带 `action`、`studentId`，删除时还有 `fileId` | 先用 `list` 读回再决定，不要直接重试 |
| `STUDENT_FILE_NOT_FOUND` | 该学生没有这份未删除的文件 | 重新列出文件核对；不要换学生查询 |
| `FILE_TYPE_NOT_FOUND` | 没有这个启用的文件类型 | 用 `sa2 student-files types` 重查 |
| `FILE_TYPE_ARCHIVED` | “简历定稿”或“推荐信”只是存档 | 新简历用 `sa2-resumes`，新推荐信用 `sa2-recomm-letters` |
| `FILE_TOO_LARGE` | 文件超过该类型的大小上限 | 请顾问压缩或换文件 |
| `CONTRACT_REQUIRED` | 该类型按合同存，学生有合同时必须选 | 用 `sa2 contracts list --student-id STUDENT_ID` 请顾问选定 |
| `CONTRACT_NOT_APPLICABLE` | 该类型属于学生本人，或学生没有合同 | 去掉 `--contract-id` |
| `STUDENT_FILE_CONTRACT_MISMATCH` | 合同不属于该学生 | 重新列出合同核对 |
| `STUDENT_FILES_API_NOT_DEPLOYED` | 当前环境没有学生文件接口 | 报告环境和缺少的能力 |

退出码 2 的 `INVALID_STUDENT_FILE` 表示本地文件不可读、为空、超过 50 MiB 或扩展名不在允许范围内，请求不会发到服务端。服务端存储另有大小上限，超出时返回 `API_ERROR`，信息说明文件过大。
