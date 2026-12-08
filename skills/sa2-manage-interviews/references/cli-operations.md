# 面试 CLI 操作表

运行 `sa2 interviews --help` 核对本机版本。`sa2 interviews op ACTION` 只允许下列固定动作，不接受任意 API 路径。只读操作直接执行；写入操作默认预览，核对后加 `--confirm` 提交一次。需 JSON 请求体的动作使用 `--body-file PATH`，文件内容须符合目标环境服务端 DTO；列表筛选用可重复的 `--query key=value`。`--id` 是目标面试、链接或类型的 ID，`types-preview-result` 则是 job ID。

`op` 原样发送 `--body-file`，不会补上 sa2-ui 表单的默认值。生成面试类型时，sa2-ui 表单预选英语；使用 `types-generate` 时应在 JSON 中明确写出所需语言。学生 BQ 的 sa2-ui 固定选择某个面试类型，使用 `ai-student-bq` 时须先核对当前环境的类型 ID，不能沿用网页里的固定 ID。

| 范围 | ACTION | 参数 |
| --- | --- | --- |
| 模拟面试 | `mock-list` | `--query studentId=...`、`--query page=...` 等 |
| 模拟面试 | `mock-update`、`mock-questions` | `--id`、`--body-file`、提交时 `--confirm` |
| 模拟面试 | `questions` | `sa2 interviews questions --id ID`，通过详情接口只读题目数组、状态和更新时间 |
| 模拟面试 | `mock-cancel` | `--id`、必填 `--reason`、提交时 `--confirm` |
| 模拟面试 | `mock-delete`、`mock-reset`、`mock-retranscribe` | `--id`、提交时 `--confirm` |
| AI 面试链接 | `ai-links`、`ai-interviews` | 无；`ai-interviews` 可用 `--query createdByMe=false` |
| AI 面试链接 | `ai-link-update`、`ai-invite` | `--id`、`--body-file`、提交时 `--confirm` |
| AI 面试链接 | `ai-reset`、`ai-revoke` | `--id`、提交时 `--confirm` |
| AI 面试链接 | `ai-attempts` | `--id` |
| AI 面试材料 | `ai-material` | `--file`、提交时 `--confirm`；上传并提取文本，不自动创作材料 |
| 学生 BQ | `ai-student-bq` | `--body-file`、提交时 `--confirm`；JSON 至少含 `studentId`、`interviewTypeId`、`title` |
| 面试类型 | `types-admin-list` | 无 |
| 面试类型 | `types-generate`、`types-update` | `--body-file`；修改另需 `--id`，提交时 `--confirm` |
| 面试类型 | `types-publish`、`types-archive` | `--id`、提交时 `--confirm` |
| 提示词文件 | `types-prompt-files` | `--id` |
| 提示词文件 | `types-prompt-upload` | `--id`、`--file`、`--scope question|evaluation|both`、提交时 `--confirm` |
| 提示词文件 | `types-prompt-replace` | `--id`、`--prompt-file-id`、`--file`、提交时 `--confirm` |
| 预览 | `types-preview-questions` | `--id`、`--body-file`；请求本身即预览 |
| 预览 | `types-preview-evaluation` | `--id`、`--body-file`；文件中用字符串字段给 `mode`、`evaluationPrompt`、`reportTemplate` 等，`mode=audio` 时另给 `--file`；启动后记下 job ID |
| 预览 | `types-preview-result` | `--id JOB_ID`，反复查询至 `done` 或 `failed` |
| 管理员 | `admin-anomalies`、`admin-exit-surveys`、`admin-attempts` | 用 `--query key=value` 保留筛选与分页 |

已有录音评估使用 `sa2 interviews recording-evaluate --student-id ID --file PATH --title TITLE` 预览，确认后加 `--confirm`。CLI 依次调用 `upload-intent`、专用 multipart `upload-file` 和 `upload-complete`。可选 `--mime-type` 与 `--body-file`；后者仅接受完成阶段的 `language`、`companyName`、`jobTitle`、`jobDescription`、`resumeText`、`focusAreas`。如果某步结果不明，输出 `interviewId` 与阶段，先核查记录，不重头上传。

示例：

```sh
sa2 interviews op mock-list --query studentId=STUDENT_ID --query page=1
sa2 interviews op mock-cancel --id INTERVIEW_ID --reason '学生要求取消'
sa2 interviews op mock-cancel --id INTERVIEW_ID --reason '学生要求取消' --confirm
sa2 interviews op ai-attempts --id LINK_ID
sa2 interviews op types-preview-result --id JOB_ID
```

顾问 AI 链接的创建仍可用 `sa2 interviews ai-create`；创建并邀请是两个服务端动作。学生自己创建模拟面试用 `sa2 interviews create`。各接口的字段与返回值见 [面试接口](api.md)。

创建模拟面试时可用 `--resume-text`、`--resume-text-file`、`--resume` 或 `--resume-id` 四选一。`sa2 interviews resumes [--student-id ID]` 查看已有简历；学生省略 ID 查询本人，顾问指定学生。`--resume` 支持 PDF、DOC、DOCX、TXT 文件解析，但学生身份的服务端解析接口拒绝旧版 DOC。简历文本不在预览中回显，仅显示字符数。
