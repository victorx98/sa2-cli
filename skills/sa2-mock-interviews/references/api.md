# 面试接口定位

来源：相邻 `sa2-ui/openapi.json`（2026-12-07 本地快照）及相邻 `sa2-api` 的请求 DTO。以下不保证所选环境已部署。`sa2-cli` 对用户要求的五组管理操作已提供固定命令，命令与参数见 [CLI 操作表](cli-operations.md)；公开应试者的作答、开始、结束及退出问卷尚无 CLI 命令。不能从 CLI 会话中提取令牌自行调用其他接口。OpenAPI 中部分 AI DTO 的字段为空，以下 AI 字段来自服务端 DTO 实现。

## 模拟面试

| 任务 | 方法与路径 |
| --- | --- |
| 新建、列表 | `POST/GET /api/services/mock-interviews` |
| 详情、修改、删除 | `GET/PATCH/DELETE /api/services/mock-interviews/{id}` |
| 改题目 | `PATCH /api/services/mock-interviews/{id}/questions` |
| 取消、重测 | `POST /api/services/mock-interviews/{id}/cancel`、`POST /api/services/mock-interviews/{id}/reset` |
| 开始、结束 | `POST /api/services/mock-interviews/{id}/start`、`/end` |
| 重新出题、重新转写、重新评估 | `POST /api/services/mock-interviews/{id}/regenerate-questions`、`/retranscribe`、`/reevaluate` |
| 已有录音评估 | `POST /api/services/mock-interviews/upload-intent` → `/upload-file` → `/upload-complete` |
| 退出问卷 | `POST/GET /api/services/mock-interviews/{id}/exit-survey`；最近一次为 `GET .../{id}/exit-survey/latest` |
| 客户端事件 | `POST /api/services/mock-interviews/{id}/client-events` |

## AI 面试链接与作答

| 任务 | 方法与路径 |
| --- | --- |
| 已发布类型 | `GET /api/interviews/types` |
| 生成、列表 | `POST/GET /api/counselor/interviews/links` |
| 修改 | `PATCH /api/counselor/interviews/links/{id}` |
| 邀请、重置、撤销 | `POST /api/counselor/interviews/links/{id}/invite`、`/reset`、`/revoke` |
| 查看链接作答 | `GET /api/counselor/interviews/links/{id}/attempts` |
| 查看顾问面试 | `GET /api/counselor/interviews` |
| 上传材料并提取文本、创建学生 BQ 面试 | `POST /api/counselor/interviews/materials`、`/student-bq` |

### 公开链接的应试者流程

此组接口与顾问管理链接不同。只有协助用户本人应试的明确请求才进入此流程；不可代替应试者作答。

| 任务 | 方法与路径 |
| --- | --- |
| 查看链接、创建作答 | `GET /api/public/interviews/{shareToken}`、`POST /api/public/interviews/{shareToken}/attempts` |
| 开始、结束作答 | `POST /api/public/interview-attempts/{attemptId}/start`、`/end` |
| 客户端事件 | `POST /api/public/interview-attempts/{attemptId}/client-events` |
| 退出问卷 | `POST/GET /api/public/interview-attempts/{attemptId}/exit-survey`；最近一次为 `GET .../{attemptId}/exit-survey/latest` |

## 面试类型与管理员

| 任务 | 方法与路径 |
| --- | --- |
| 类型列表、AI 生成草稿 | `GET /api/admin/interview-types`、`POST /api/admin/interview-types/generate` |
| 修改、发布、归档 | `PATCH /api/admin/interview-types/{id}`、`POST /api/admin/interview-types/{id}/publish`、`/archive` |
| 提示词文件列表与上传 | `GET/POST /api/admin/interview-types/{id}/prompt-files` |
| 替换提示词文件 | `POST /api/admin/interview-types/{id}/prompt-files/{promptFileId}/replace` |
| 预览题目 | `POST /api/admin/interview-types/{id}/preview-questions` |
| 启动、查询评估预览 | `POST /api/admin/interview-types/{id}/preview-evaluation`、`GET /api/admin/interview-types/preview-evaluation/{jobId}` |
| 异常记录 | `GET /api/services/mock-interviews/anomalies` |
| 退出问卷汇总 | `GET /api/services/mock-interviews/exit-surveys/analytics` |
| 管理员作答记录 | `GET /api/admin/interview-attempts` |

## 已明确的请求字段与示例

创建模拟面试的简历来源统一转换为 `resumeText`：本地文件可用 `POST /api/intelligence/resume-job-optimizations/parse-resume`（学生、顾问、管理员；multipart 字段 `resumeFile`）或获授权顾问的 `POST /api/placement/bd-jobs/parse-jd`（multipart 字段 `file`）；系统已有简历先用 `GET /api/services/resumes/student/{studentUserId}` 列表，再用 `GET /api/services/resumes/{resumeId}/text` 取得文本。学生解析接口拒绝旧版 DOC，须转换为 DOCX 或 PDF。直接提供文本则无需额外 API。

下表只列快照中明示的必填字段。其他字段先查目标环境契约；不要把示例值直接用于真实学生。

| 操作 | 必填字段或参数 | 已知可选字段 |
| --- | --- | --- |
| `POST /api/services/mock-interviews` | JSON：`studentId`、`title`、`scheduledAt`（ISO 8601） | `bookingTimeZone`（受限 IANA 时区）、`durationMins`、`resumeText`（简历纯文本）、岗位及其他材料字段等 |
| `GET /api/services/mock-interviews` | 无 | `studentId`、`status`、`page`、`pageSize`、`limit`、`offset`、`hasEvaluationReport` |
| `POST .../upload-intent` | JSON：`studentId`、`originalFileName`、`mimeType`、`fileSize` | 无 |
| `POST .../upload-file` | multipart：`interviewId`、`roomName`、`recordingFileKey`、`file` | 无 |
| `POST .../upload-complete` | JSON：`interviewId`、`roomName`、`studentId`、`title`、`recordingFileKey`、`mimeType`、`fileSize` | `language`、岗位、简历及重点字段等 |
| `PATCH .../{id}/questions` | JSON 字符串数组 | 无 |
| `POST .../{id}/start` | 无 | JSON：`microphone`、`camera` |
| `POST .../{id}/end` | 无 | JSON：`durationSeconds` |
| `POST .../{id}/exit-survey` | JSON：`choices` | `detail`、`endReason` |
| `POST .../{id}/client-events` | JSON：`eventType`、`occurredAt` | 错误、连接、设备及上下文字段 |
| `GET /api/admin/interview-attempts` | 查询：`interviewTypeId`、`limit` | 无 |
| `GET /api/counselor/interviews` | 查询：`createdByMe` | 无 |
| `GET /api/public/interview-attempts/{attemptId}/exit-survey` 及 `/latest` | 查询：`attemptToken` | 无 |
| `POST /api/public/interview-attempts/{attemptId}/exit-survey` | JSON：`choices`、`attemptToken` | `detail`、`endReason` |
| `POST /api/counselor/interviews/links` | JSON：`interviewTypeId`、`title` | `durationMins`（5–120，仍受类型上限限制）、`setupInput`、`context` |
| `POST /api/counselor/interviews/links/{id}/invite` | JSON：`inviteeType`；邀请学生时使用 `sa_user` 和 `userId` | 外部邀请使用 `email`、`name`；本 CLI 只实现学生邀请 |

请求形状示例（仅展示契约，不是可执行 CLI 命令）：

```http
GET /api/services/mock-interviews?studentId=<student-id>&page=1&pageSize=20
POST /api/services/mock-interviews
Content-Type: application/json

{"studentId":"<student-id>","title":"模拟面试","scheduledAt":"2026-12-07T21:00:00+08:00","bookingTimeZone":"Asia/Shanghai","durationMins":30,"resumeText":"<从简历文件提取并核对的文本>"}
```

上述日期只是请求形状示例；实际提交时重新核对当前日期、时区和时间是否已过。`resumeText` 接收文本，不接收 DOCX 路径或文件本身。上传流程的 `interviewId`、`roomName` 和 `recordingFileKey` 必须沿用申请接口的实际响应，不能自行生成。

## 响应、权限和未定义项

- 快照为以上接口标注 bearer 安全方案，包括 `/api/public/...`；“public” 路径名不等于匿名可调用。具体角色权限、应试者授权及业务状态须以目标环境核实，不能从 bearer 标记推断。
- 模拟面试创建返回 HTTP `201`；详情、修改、取消、开始、结束和重测通常返回 `200`；重新出题、转写、评估及客户端事件返回 `202`，表示已受理而非完成。详情可能返回 `404`；创建或修改可能返回 `409`；开始、取消及异步重处理可能返回 `400`。这些状态只表示快照声明，错误体和业务码未完整定义。
- 服务端角色规则：学生可为本人创建模拟面试并进入面试；重新出题、重新评估及顾问 AI 面试链接创建不向学生开放。模拟面试详情可返回 `status`、`interviewQuestions`、`recordingStatus`、`evaluationStatus`、`evaluationId`、`evaluationReportUrl`。结束接口先将面试置为 `ending` 并异步清理、评估；不能把 `ending` 当成报告已完成。CLI 的 `wait` 是限时轮询，不是后台事件订阅。
- 列表的分页字段与响应包络没有统一契约：模拟面试列表支持 `page/pageSize` 或 `limit/offset`；问卷分析支持 `from`、`to`、`page`、`pageSize`；异常列表支持 `from`、`to`、`scope`、`type`。按实际响应读取总数，不预设字段名。
- 多个 AI 面试 DTO 在 OpenAPI 快照中是空 `properties` 对象；创建链接和邀请学生的字段已从相邻 `sa2-api` DTO 实现核对，其余操作（例如公开作答和材料上传）仍应查目标环境更完整的契约或实现。不能仅凭空对象构造请求。
- 评估预览使用 multipart，必填 `mode`、`evaluationPrompt`、`reportTemplate`；`mode=audio` 时另需 `setupInput` 和 `audio`，`mode=attempt` 时需核实 `attemptId`。任务创建返回 `201`，再按 `jobId` 查询；最终业务状态以查询响应为准。
- 创建链接与学生 BQ 接口接受可选 `X-Idempotency-Key`。超时后先查已有记录；不得随意换键重发。
