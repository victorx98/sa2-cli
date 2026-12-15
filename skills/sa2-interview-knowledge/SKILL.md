---
name: sa2-interview-knowledge
description: 使用 SuperAcademy sa2 CLI 查询面经资料库（网页「面经资料库」）：按公司、岗位、级别、轮次、题型等搜索真实面试经历、单道面试真题和面经资料，查看原文件，导出不含答案的题目清单，查看面试登记时上传的资料及解析进度，生成或查看某次面试的面试准备包，查看学生的面试弱项。只能查询，不能上传、编辑或删除面经。笔试题 PDF 使用 sa2-written-tests，模拟面试使用 sa2-mock-interviews，面试登记和投递状态使用 sa2-placement。
---

# 面经资料库

面经资料库由顾问在网页上传面试录音、视频、PDF 或 Word，AI 在后台拆成「面试经历」和「单道真题」。这里的命令只读；唯一的写操作是生成面试准备包，按下文「面试准备包」执行。上传、修改、删除面经，或把资料改成只存原件、分享视频，请用户在网页「面经资料库」操作。

## 搜索

三种搜索看的是同一批资料，按用户想要的粒度选：

| 命令 | 返回 | 适合 |
| --- | --- | --- |
| `questions` | 单道真题：题目、题型、难度、话题、面试日期 | 「Google 最近考过哪些 coding 题」 |
| `experiences` | 一场面试一条：公司、岗位、级别、轮次和题目顺序 | 「高盛一面一般怎么面」 |
| `materials` | 按上传的资料分组 | 「这份资料里拆出了什么」 |

```sh
sa2 interview-knowledge facets
sa2 interview-knowledge questions --companies 'Google' --question-types coding --page-size 20
sa2 interview-knowledge experiences --companies 'Goldman Sachs' --round-positions first_interview
sa2 interview-knowledge experience --experience-id ID
sa2 interview-knowledge material --source-id ID
```

- 先用 `facets` 取可选值：公司、岗位类别、岗位方向、岗位、级别、求职类型、轮次、面试阶段、题型、难度、资料等级、知识类型、上传人和年份。筛选值必须照抄这里的写法，多个值用英文逗号分隔。
- 常用筛选：`--companies`、`--job-title-ids`、`--normalized-levels`、`--round-positions`、`--interview-stages`、`--question-types`、`--difficulties`、`--knowledge-types`（`oa` 笔试，`live_interview` 面试）、`--years`、`--interview-date-from`/`--interview-date-to`（`YYYY-MM-DD`）、`--keyword`。
- `experiences` 不能按题型和难度筛选，要按这两项找题时用 `questions`。
- 结果分页，按返回的总数用 `--page` 继续翻。找不到时放宽条件（去掉级别或轮次），不要换成别的公司或岗位。
- 结果里的 `experienceId` 用于 `experience`，`sourceId` 用于 `material` 和 `media-url`。

## 资料与原文件

```sh
sa2 interview-knowledge sources --page 1
sa2 interview-knowledge media-url --source-id ID
sa2 interview-knowledge application-uploads --job-application-ids ID
```

- `sources` 列出顾问在网页上传的资料及其处理进度，不含从飞书迁移的旧资料，每页最多 100 条。
- `media-url` 返回原文件链接，15 分钟内有效，只供顾问自己查看，不要转发给学生或外部。
- `application-uploads` 返回面试登记时上传的资料、所属轮次和 AI 解析进度。`--job-application-ids` 填投递 ID，多个用逗号分隔，最多 200 个；投递 ID 用 `sa2-placement` 的 `sa2 interview-registrations list --student-id STUDENT_ID` 查。

## 导出题目

导出不含答案，按 `schema --operation export` 写 JSON，再运行（只读，不需要确认）：

```sh
interview-knowledge export --input FILE
```

- `view` 为 `questions` 时导出题目清单，为 `records` 时按场次保留轮次和题目顺序。
- 指定 `ids`（真题 ID 或面试经历 ID）时只导出这些；不指定时按 `filters` 导出，`filters` 的字段与搜索选项相同，写成驼峰名，例如 `{"view": "questions", "filters": {"companies": "Google", "questionTypes": "coding"}}`。
- 题目清单一次最多 1000 道；按场次导出时最多涉及 200 份资料。超过时服务端返回 `API_ERROR`，缩小筛选范围或改为指定 `ids`。

## 面试准备包

准备包针对某个学生的某次面试，汇总同公司、同岗位、同级别近 12 个月的真题、高频话题、学生弱项和 7 天准备计划。它由数据库规则整理，不调用 AI。

```sh
sa2 interview-knowledge prep-pack --application-id ID --target-round first_interview
sa2 interview-knowledge generate-prep-pack --application-id ID
```

- `--application-id` 是投递 ID。轮次可选 `first_interview`、`second_interview`、`third_interview`、`last_interview`、`other_interview`。
- `prep-pack` 返回该轮次最新的一版；还没有时返回 `NOT_FOUND`，可以问用户是否生成。
- 生成是写操作：先运行不带 `--confirm` 的命令预览，向用户说明学生、公司、岗位和轮次，用户明确同意后再加 `--confirm`。每生成一次保存一个新版本，旧版本保留。
- 不指定轮次时，按这条投递最近一次状态记录里的面试轮次生成。要指定时按 `schema --operation generate-prep-pack` 写 JSON，例如 `{"targetRound": "second_interview"}`，再加 `--input FILE`。
- 结果里 `coverageNotice` 不为空表示近期资料少，转述给用户时说明可信度有限。

## 学生弱项

```sh
sa2 interview-knowledge weaknesses --student-id STUDENT_ID
```

返回该学生在已上传的面试资料中暴露的弱项，按严重程度排序，附证据。适合挑模拟面试题或安排导师课的重点。

## 权限

顾问和管理员可以使用。其他身份调用会收到 `FORBIDDEN`，如实告知用户没有权限，不要换账号重试。

## 错误

| 错误码 | 含义 | 动作 |
| --- | --- | --- |
| `NOT_FOUND` | 资料、面试经历或准备包不存在，或资料已删除 | 重新搜索核对 ID；准备包不存在时可以问用户是否生成 |
| `API_ERROR` | 服务端拒绝请求，例如 ID 格式不对、投递 ID 超过 200 个、导出超过上限 | 转述服务端信息，按信息改正 |
| `INTERVIEW_PREP_PACK_OUTCOME_UNKNOWN` | 准备包可能已经生成，但没收到确认 | 先用 `prep-pack` 查看最新版本，确认没生成后才重试 |
| `INTERVIEW_KNOWLEDGE_API_NOT_DEPLOYED` | 当前环境没有面经接口 | 报告环境和缺少的能力 |

其他通用错误码和退出码见 `sa2-shared`。
