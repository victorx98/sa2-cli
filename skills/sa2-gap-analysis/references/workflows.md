# GAP 分析的角色与实现入口

| 业务与页面 | 顾问 | 纯管理员 | API 与业务规则 |
| --- | --- | --- | --- |
| GAP 记录列表 `/gap-analysis/records` | 列表、详情、删除待处理记录 | 同左 | `GET /api/counselor/gap-records` 按学生、导师、状态筛选。详情返回草稿版本与重置能力。`DELETE /api/counselor/gap-records/{id}` 只允许 `pending`，物理删除记录及关联的源报告。 |
| 三步评估 `/gap-analysis/records/{recordId}` | 选择岗位、确认模板、编辑技术、求职及行为评估、填写课程安排与综合评价，提交并生成 | 查看 | 网页角色门控位于 `unified-gap-eval-form.tsx` 和 `step-navigation.ts`。CLI 也要求顾问角色。共用 `/api/counselor/gap-records/{id}` 的岗位匹配、补模板接口与 `/api/mentor/gap-eval/{id}` 的分区写入、进度和提交接口。 |
| 源报告与预填 | 查看、下载。开放草稿可上传、预览和应用 | 查看、下载 | `SourceReportController` 用记录 ID 读取附件并签发短效下载链接。上传与预填由服务端校验角色、草稿状态和版本，预填还校验来源和上下文修订。 |
| 报告详情与编辑 | 查看、维护草稿、提交发布、导出、发起简历和求职 AI | 同左，可另外调用管理员发布 | `ReportController` 的 `/api/counselor/gap-reports/{id}` 以记录 ID 为参数。草稿提交与管理员发布均由 `ReportService.submitDraft` 校验、归档并发布。 |
| GAP 模板管理 `/counselor/gap-analysis/templates` | 查询、创建、更新、停用和批量导入 | 同左 | `GapTemplateController` 的 `/api/counselor/gap-templates` 提供分页、筛选、排序、维护和导入。删除为停用，导入返回每批结果。 |
| 生成 GAP 模板 `/system-settings/gap-template-generation` | 无入口 | 查看分类、触发批次、查询进度与日志 | `GapTemplateGenerationController` 的 `/api/admin/gap-template-generation` 对活跃叶子分类发起异步任务。幂等键按身份复用首个批次响应。批次进度可能因过期或实例切换返回 `expired: true`。 |

同时具备顾问与管理员角色的身份可编辑评估，也可使用管理员功能。具体可见记录、附件和重置资格仍由服务端判断。顾问重置通常需要分配到该学生的服务顾问身份，命令使用详情中的 `canResetDraft` 并保留服务端的最终校验。

## 评估状态

1. 在 `pending` 或 `in_progress` 且未提交时保存评估。评估版本通过 `X-Gap-Draft-Reset-Version` 发送。岗位志愿使用 `jobTitleGroups` 或旧 `jobTitles` 字段。服务端匹配主志愿模板并保留可匹配的回答。
2. 确认模板后，用 `patch-section` 提交分区。请求的 `section` 为 `technical`、`job_hunting` 或 `behavioral`。CLI 步号使用一到三，存储索引使用零到二。旧记录可用 `seed-fixed-sections` 补齐空的固定模板。
3. `submit` 先调用 `POST /api/mentor/gap-eval/{id}/submit-mentor`。服务端校验必填，写入 `mentorSubmittedAt` 并锁定评估。随后调用 `POST /api/gap-analysis/records/{id}/generate-report`。生成会完成记录、创建发布快照并触发导出。重试时服务端按当前发布版本和导出状态决定是否重新导出，支持已完成的旧记录。

## 报告和 AI

- 报告详情、草稿、发布和 PDF 由各报告接口校验权限和就绪状态。AI 状态来自记录接口，适用记录访问权限。首次打开编辑草稿会从报告与实时档案初始化内容。查看已完成的历史记录时，服务端可能补建缺失的发布快照。CLI 对这两种读取要求确认。刷新基本信息会替换草稿中的基础资料。
- 对于上传分析，先使用 `sa2 files upload --file resume.pdf --folder resumes/gap-analysis --out resume.plan`，再用同一计划确认。把返回的 `s3Key` 和原文件名传给 `resume-ai-upload`。已有学生简历可用 `resume-ai-regenerate` 和对应的简历 ID，服务端会核对学生归属与文本提取状态。
- 求职分析可能返回 `skipped` 和原因。跟踪异步分析时看 `ai-status` 的 `resume` 和 `jobHunting`。分析完成后重新打开草稿，按最新分区修改，避免旧副本覆盖 AI 更新。
- CLI 的 PDF 从 API 直接渲染。网页使用 Chromium 打印预览，版式可能不同。源报告下载跟随 API 返回的短效 HTTPS 下载地址，CLI 只输出本地路径和字节数。
