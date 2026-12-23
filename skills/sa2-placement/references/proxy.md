# 代投

代投是代投老师替学生投递岗位。写操作用 `--input` 传 JSON 文件，字段用本组的 schema 命令查看，例如 `sa2 proxy schema --operation "applications create"`。

## 代投学生

```sh
sa2 proxy students list --scope mine --keyword 学生姓名
sa2 proxy students get --student-id STUDENT_ID
sa2 proxy students pending-questionnaire
sa2 proxy students unassigned
```

`pending-questionnaire`（还没交问卷的学生）和 `unassigned`（还没分配代投老师的学生）只有代投管理员和管理员能查看。

## 代投多维表

```sh
sa2 proxy grid query
sa2 proxy grid views
sa2 proxy grid teacher-load
sa2 proxy grid people --field proxyTeacher
```

- `grid query` 不传 `--input` 时返回默认视图；需要搜索、筛选、排序或分组时，按 `schema --operation "grid query"` 写 JSON 传入。
- `teacher-load` 返回每位代投老师本周的工作量，分配学生前先看一眼。
- 改某个学生的一格（如代投老师、共需、分配日期、每周配额、代投状态）：用 `proxy grid cell --student-id STUDENT_ID --input FILE`，JSON 为 `{"field":"proxyTeacher","value":"…"}`。人员类字段的 `value` 是用户 ID，可从 `grid people` 查到。预览附上该学生当前的代投资料。
- 保存的视图用 `grid view-create`、`grid view-update`、`grid view-delete` 维护。

## 代投问卷

```sh
sa2 proxy questionnaires list --student-id STUDENT_ID
sa2 proxy questionnaires get --student-id STUDENT_ID --questionnaire-id ID
```

- 修改已提交的问卷：先 `get` 读出最新版本，再按 `schema --operation "questionnaires update"` 写 JSON，必须包含 `expectedRevision`（读到的版本号）、`selectedCountryCode`、`answers` 和 `touchedFields`（这次改动的字段）。版本变化时服务端会拒绝，重新读取后再改。
- 附件用 `questionnaires file-add`（需要 SA2 文件记录的 `fileId`）和 `questionnaires file-remove`。`sa2 files upload` 不会创建文件记录；拿不到 `fileId` 时说明需要在网页上传。

## 学生的代投设置

| 命令 | 作用 | JSON |
| --- | --- | --- |
| `proxy settings status` | 批量修改代投状态（`P0-Urgent`、`P1-Soon`、`P2-Normal`、`Paused`、`Completed`） | `studentIds`、`proxyStatus` |
| `proxy settings quota` | 批量修改每周代投数量 | `studentIds`、`weeklyApplicationCount` |
| `proxy settings record-access --student-id STUDENT_ID` | 学生能否看到代投记录及投递前的状态 | `recordsVisible`、`preSubmissionStatusesVisible` |
| `proxy settings external-access --student-id STUDENT_ID` | 外部代投机构能否看到该合同的记录 | `contractId`、`recordsVisible` |

批量命令会同时改动列出的所有学生，预览时逐个列出学生姓名。

## 代投投递

- **新建**：`proxy applications create`，JSON 含 `jobId`、`studentId`、`contractId`。会**扣学生一次代投权益**。出现 `DUPLICATE_JOB_APPLICATION_REVIEW_REQUIRED` 时按[投递记录](applications.md)中"5 天内重复投递"的步骤处理。
- **标记不匹配**：`proxy applications mismatch`，JSON 含 `jobId`、`studentId`，该岗位以后不再推给这个学生。
- **删除**：`sa2 proxy applications delete --application-id ID`，会把这次扣掉的代投权益**退还**给学生。
- **换学生**：`proxy applications reassign`，JSON 含 `newStudentId`、`newContractId`、`changeReason`；原学生退回一次权益，新学生扣一次。
- **采纳 AI 邮件建议**：先用 `sa2 applications emails --id ID` 查看邮件和建议，再用 `proxy applications adopt-email --application-id ID`，JSON 为 `{"emailId":"…"}`。这会按建议修改投递状态，并把邮件作为凭证。

删除、换学生和采纳建议的预览会附上投递的状态历史或邮件，用来向用户说明改动前的情况。

## 国内岗位

`proxy china action`（`action` 为 `interested`、`not_interested` 或 `mark_applied`）和 `proxy china recommend`（把多个国内岗位推荐给代投学生）只有代投老师、代投管理员和支持顾问可以使用。代投记录会扣权益。

## 代投统计

```sh
sa2 proxy stats --start-date 2026-11-01 --end-date 2026-11-30 --timezone Asia/Shanghai
sa2 proxy analytics --year 2026 --month 11
```

`proxy stats` 顾问可以查看；`proxy analytics` 和 `analytics-details` 只有代投管理员和管理员可以查看。

## 代投权限（代投管理员和管理员）

```sh
sa2 proxy permissions accounts
sa2 proxy permissions students --counselor-id ID
sa2 proxy permissions search --keyword 学生姓名 --counselor-id ID
```

- `accounts` 返回代投账号资料，**密码字段一律显示为 `[hidden]`**。不要尝试读取或转述密码。`permissions account-update` 只能修改邮箱和账号交接记录，密码请用户在网页修改。
- 给代投老师分配或移除学生：`permissions assign` 或 `permissions unassign`，JSON 含 `studentIds`。预览附上该老师当前的学生数。
- 批量重置代投账号密码：`sa2 proxy permissions reset-password --user-ids ID --password-stdin`。新密码只能由宿主的秘密管理器通过标准输入交给 CLI；**不要在对话中索取、生成或复述密码**。宿主不支持时，请用户在网页上重置。预览只列出账号，用户同意后再加 `--confirm` 执行。
