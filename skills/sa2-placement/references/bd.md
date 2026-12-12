# BD 岗与保岗

BD 岗由 BD 发布，保岗岗位挂在保岗企业登记下面。顾问主要负责把合适的学生推荐到 BD 岗，并为推荐后的投递指定负责的 BD；发布和维护 BD 岗、保岗企业登记只有 BD 和管理员可以做，顾问执行会得到 `FORBIDDEN`。

写操作用 `--input` 传 JSON 文件，字段用本组的 schema 命令查看，例如 `sa2 bd schema --operation assign`。

## 顾问：推荐学生到 BD 岗

```sh
sa2 jobs list --type bd --keyword analyst
sa2 bd jobs students --job-id ID --only-unrecommended true
sa2 jobs reminders
```

1. 找到 BD 岗后，用 `bd jobs students` 查看匹配的学生；`--only-unrecommended true` 只看还没推荐过的。系统生成的推荐提醒用 `jobs reminders` 查看。
2. 按 `schema --operation recommend` 写 JSON（`jobId`、`studentIds`），运行 `bd recommend --input FILE` 预览，列出岗位和每位学生，经用户同意后加 `--confirm`。

## 顾问：指定负责的 BD

学生对 BD 岗感兴趣后，需要为这条投递指定负责的 BD，并选定合同和简历：

1. 先运行 `sa2 bd assignment-context --application-id ID`，查看已保存的指派信息、建议的视频和按岗位方向分组的简历。
2. 按 `schema --operation assign` 写 JSON，至少包含 `mentorId`（负责的 BD）、`contractId` 和 `resumeId`。合同用 `sa2 contracts list --student-id STUDENT_ID` 查找。
3. 运行 `bd assign --application-id ID --input FILE` 预览，预览附上当前的指派信息。经用户同意后加 `--confirm`，投递变为 `mentor_assigned`。

## 解析 JD

- `bd parse-jd --file FILE`：从 PDF、DOC、DOCX、TXT、Markdown 或图片中提取 JD 文本。
- `bd analyze --file FILE` 或 `bd analyze --input FILE`（JSON 含 `jdText`）：分析 JD，得到岗位字段建议。

这两个命令只返回结果，不会保存任何内容。

## 数据看板

```sh
sa2 bd analytics --period monthly --year 2026 --month 11 --timezone Asia/Shanghai
```

看板返回 BD 岗供给、转化排行和学生匹配缺口。点开某项明细时，用 `bd analytics-details` 并按 `--help` 传入 `--metric` 和 `--user-id`。

## BD 和管理员：维护 BD 岗与保岗企业

- BD 岗：`bd jobs create`、`bd jobs update`、`bd jobs expire`（下架）、`bd jobs activate`（重新上架）、`bd jobs delete`。下架和删除对所有学生生效。
- 保岗企业登记：`bd registrations list`、`get`、`jobs`（企业下的保岗岗位），以及 `create`、`create-with-jobs`（连同岗位一起建）、`update`、`status`、`delete`。`registrations parse --file FILE` 可以从企业登记文件中识别字段，只返回结果不保存。
- 修改企业资料会同步到它的保岗岗位；把企业下架会让它在架的保岗岗位全部过期，重新上架不会自动恢复这些岗位。预览时向用户说明。
