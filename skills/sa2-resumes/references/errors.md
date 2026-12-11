# 简历库错误码

先读 stdout 的 `error.code`。本页只列简历命令的专属错误码。`FORBIDDEN`、`NOT_FOUND`、`CONFLICT`、`API_ERROR` 等通用错误码，以及退出码的含义见 `sa2-shared`。

## 提交和计划

| 错误码 | 含义 | 动作 |
| --- | --- | --- |
| `STALE_RESUME_PLAN` | 预览之后简历库或本地文件变了 | 重新 `sa2 resumes list` 核对，重新预览并重新取得同意 |
| `OUTCOME_UNKNOWN` | 提交可能已生效，但 CLI 没能读回确认。`error` 里带 `action`、`studentId` 和目标 ID | 先用 `sa2 resumes list` 读回目标，确认是否已生效再决定。上传例外：15 分钟内可用同一个计划再确认一次，不会多传一份；不要重新预览后再传 |
| `NO_CHANGE` | 目标已经是要改成的样子 | 如实告诉顾问，无需提交 |
| `RESUME_NEEDS_WEB` | 标签里有“历史最终版 · 待确认”的旧文件，或旧文件需要在网页确认最终用途 | 请顾问在网页处理，CLI 不绕过 |
| `RESUME_GROUP_CHANGED` / `RESUME_FINAL_CONFIRMATION_REQUIRED` | 提交时服务端发现该岗位的最终版刚被别人改过 | 重新读取并预览，把新的最终版情况告诉顾问 |
| `RESUMES_API_NOT_DEPLOYED` | 当前环境没有简历接口 | 报告环境和缺少的能力 |

退出码 2 的 `INVALID_RESUME_FILE` 表示本地文件不可读、为空、超过 10 MiB 或不是 `.pdf`、`.doc`、`.docx`，请求不会发到服务端。

## 对象不存在

| 错误码 | 含义 | 动作 |
| --- | --- | --- |
| `RESUME_NOT_FOUND` | 该学生没有这份有效简历 | 重新列出简历核对 ID；不要换学生查询 |
| `JOB_TITLE_NOT_FOUND` | 岗位库里没有这个有效岗位 | 用 `sa2 reference job-titles list --search 'Data Analyst'` 重查，不要自造岗位 |
| `RESUME_MARKET_JOB_NOT_FOUND` | 该市场没有这个岗位标签 | 重新列出该市场的标签 |
| `RESUME_CONTRACT_MISMATCH` | 合同不属于该学生 | 用 `sa2 contracts list --student-id STUDENT_ID` 重选 |
| `MENTOR_NOT_FOUND` | 没有这个在职导师 | 重新查导师并请顾问确认 |
| `PROXY_FILE_UNAVAILABLE` | 这份代投问卷文件不在待归类列表里，可能已归类或已失效 | 重新 `sa2 resumes proxy list` |

## 业务限制

| 错误码 | 动作 |
| --- | --- |
| `FINAL_PURPOSE_NOT_APPLICABLE` | 先给文件加上该用途，再设最终版 |
| `FINAL_PURPOSE_NOT_HELD` | 这份文件不是该用途的最终版，核对后重新选择 |
| `CANCEL_FINAL_PURPOSE_FIRST` | 先取消该用途的最终版，再去掉用途 |
| `RESUME_MARKET_REQUIRED` | 历史区的旧简历先换到国内或国外 |
| `RESUME_MARKET_FINAL` | 最终版不能换市场，先取消最终版 |
| `RESUME_IS_FINAL` | 最终版不能删除，先取消最终版 |
| `BILLED_RESUME_CANNOT_DELETE` | 已计费不能删除，先取消计费 |
| `RESUME_NOT_FINAL` | 只有当前最终版能保存 ATS 分 |
| `RESUME_TEXT_MISSING` | 简历没有可解析的文本，无法打 ATS 分；请顾问检查文件或重新上传 |
| `RESUME_ALREADY_BILLED` / `RESUME_NOT_BILLED` | 读回简历的计费状态后告诉顾问 |
| `INSUFFICIENT_BALANCE` | 合同的简历权益不足，见[计费](billing.md) |
| `ENTITLEMENT_AMBIGUOUS` | 合同里有多条简历权益，交合同负责人处理 |
| `MENTOR_DOC_EDITING_PRICE_NOT_ACTIVE` | 导师没有有效的文书修改价格，交导师管理负责人 |
| `STUDENT_JOB_TITLE_NOT_FOUND` / `MARKET_JOB_TITLE_NOT_ACTIVE` | 岗位已停用或不可用于该学生，请顾问换岗位库里的有效岗位 |
| `RESUME_UPLOAD_KEY_REUSED` / `RESUME_UPLOAD_EXPIRED` | 上传计划与暂存文件对不上或已过期，重新预览 |
| `RESUME_MANAGEMENT_JOB_IN_USE` | 新岗位在该市场已有标签，换一个岗位 |
| `RESUME_MANAGEMENT_JOB_NOT_REPLACEABLE` / `RESUME_MANAGEMENT_JOB_NOT_REMOVABLE` | 该标签当前不能更换或移除，读回标签状态后告诉顾问 |
| `RESUME_MARKET_JOB_NOT_EMPTY` | 标签下还有简历，先换市场或删除 |
| `PROXY_FILE_DUPLICATE` | 简历库里已有同一个文件，请顾问确认后用 `proxy discard-duplicate` 丢弃问卷里的重复文件 |
| `PROXY_FILE_DUPLICATE_INACTIVE` | 重复的那份简历已失效，交人工核对 |
| `PROXY_FILE_DESTINATION_CONFLICT` / `PROXY_FILE_IN_USE` / `PROXY_FILE_REFERENCED_BY_SNAPSHOT` / `PROXY_FILE_DUPLICATE_GONE` | 文件状态已变，重新列出代投材料后告诉顾问 |
| `PROXY_RESUME_MIGRATION_NOT_READY` | 当前环境还不能归类代投简历，报告后交环境维护者 |
