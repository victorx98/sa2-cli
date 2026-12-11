# 岗位

## 找岗位

查岗位必须指定投递类型 `--type`（`direct`、`proxy`、`referral` 或 `bd`）。

```sh
sa2 jobs list --type referral --keyword 'data analyst' --country US
sa2 jobs list --type direct --title 'Data Analyst,Business Analyst' --job-type full-time --level entry_level
sa2 jobs list --type proxy --student-id STUDENT_ID --page 2
sa2 jobs total --type direct --keyword analyst
```

- 默认只查在架岗位（`--status active`）。`--company`、`--title`、`--category` 可以用逗号写多个值。
- 给某个学生找岗位时加 `--student-id`，结果会排除该学生已经投过的岗位。
- 列表默认不返回岗位描述和公司介绍。用户要看 JD 时，用 `--job-ids` 指定岗位并加 `--full`。
- 按 `page` 和 `totalPages` 翻页。只需要数量时用 `jobs total`。
- 展示结果时列出岗位名、公司、地点、类型和链接，不要原样贴 JSON。

## 学生已关联的岗位

```sh
sa2 jobs student-jobs --student-id STUDENT_ID
```

返回三组岗位 ID：`placementJobIds`（已有代投或海投记录）、`recommendedJobIds`（已推荐过）、`notInterestedJobIds`（学生标记了不感兴趣或不匹配）。推荐前用它避免重复推荐，或避开学生明确不要的岗位。

## 招聘市场与推荐提醒

```sh
sa2 jobs market
sa2 jobs market --period 2026-11
sa2 jobs market --title-key KEY
sa2 jobs reminders
```

`jobs market` 返回美国在招岗位按职位的月度统计，`--title-key` 取自总览结果中的 `titleKey`，返回该职位的分布和趋势。数据按月采集，说明所用的月份。`jobs reminders` 返回系统为当前顾问生成的 BD 岗推荐提醒，含岗位和匹配的学生。

## 新建岗位

1. 先用 `sa2 jobs list --type direct --keyword '公司或岗位名'` 查重，避免建出重复岗位。
2. 用 `sa2 jobs schema` 查看可填字段。写一个 JSON 文件，至少包含 `jobTitle`、`companyName`，以及 `source`（`web` 或 `bd`）；`jobApplicationType` 决定岗位出现在哪种类型的列表里。
3. 运行 `jobs create --input job.json` 预览，向用户展示字段表格。
4. 用户同意后，加 `--confirm` 提交。返回的 `job.id` 是新岗位 ID。

## 标记过期或无法投递

```sh
sa2 jobs expire --id ID --type proxy
sa2 jobs unable-to-apply --id ID --type direct
```

- `--type` 用找到该岗位时的投递类型，CLI 用它读出岗位做预览。返回 `JOB_NOT_FOUND` 表示该类型下没有这个在架岗位，可能已经下架。
- 这两个操作对所有学生生效，不只是当前学生。预览时说明这一点。
- 某条投递的岗位链接失效时，可以加 `--application-id` 指定那条投递，服务端会核对它的链接；该投递本身不会被修改。
- 用户同意后加 `--confirm` 提交。
