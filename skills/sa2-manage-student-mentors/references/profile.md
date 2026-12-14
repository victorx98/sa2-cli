# 学生资料与 AI 画像

## 查看资料

```sh
sa2 students profile get --student-id STUDENT_ID
```

返回姓名、性别、国家、学生状态、客户重要度、学生分级、毕业时间、求职身份、报告语言、教育经历、目标岗位、求职国家和各类服务人员。

## 修改资料

资料按分区修改，按 `schema --operation update` 写 JSON，只放要改的分区和字段，再运行 `students profile update --student-id STUDENT_ID --input FILE` 预览：

| 分区 | 内容 |
| --- | --- |
| `basic` | `nameZh`、`nameEn`（仅管理员）、`gender`、`country`、`status`（学生状态）、`placementType`、`customerImportance`、`grades`（学生分级）、`serviceTags`、`graduateDate`、`reportLanguage`、`jobSeekingIdentity`（求职身份） |
| `educations` | `add` 新增、`update` 修改（带教育经历 `id`）、`remove` 删除（教育经历 ID 数组） |
| `jobTitles` | `add`、`delete`：岗位库 ID 数组 |
| `counselorRoles` | 主顾问、助理顾问、代投老师、合作顾问、BD、职规师、外部代投机构 |

示例：把学生状态改成 At risk，报告语言改成英文：

```json
{"basic": {"status": "At risk", "reportLanguage": "en"}}
```

能改哪些内容看身份：

- 顾问、管理员可以改所有分区。
- 代投老师、职规师、BD 只能改 `counselorRoles` 里自己那一类人员：代投老师改 `placementCounselorIds`，职规师改 `salesRepCounselorIds`，BD 改 `bdCounselorId`。带上其他分区或字段会收到 `FORBIDDEN`。
- 市场只查询，不改资料。

- 学校和专业用 ID：`sa2 reference schools list --search 'Columbia'`、`sa2 reference majors list --search 'Statistics'`。修改或删除教育经历时，先从 `profile get` 里取教育经历 `id`。
- 岗位用岗位库 ID：`sa2 reference job-titles list --search 'Data Analyst'`。找不到合适岗位时请用户确认，不要自造名称，也不要换成相近岗位。只加一个岗位时也可以用 `sa2 students profile add-job-title --student-id STUDENT_ID --job-title-id ID`。
- **`counselorRoles` 会改学生合同上的服务人员**，对应网页「学生档案」里的合作机构和人员。预览时列出每个角色改前改后的人。只换某一个合同的团队成员时用 `sa2-contracts` 的 `contracts team replace`。
- **中英文名只有管理员能改**，用[管理员操作](admin.md)里的 `students profile rename`。其他身份提交改过的名字会收到 `FORBIDDEN`；名字原样不变时不受影响。

## 求职国家

按 `schema --operation countries` 写 JSON，例如 `{"countryCodes": ["US", "CA"]}`，运行 `students profile countries --student-id STUDENT_ID --input FILE`。这是**整体替换**，要保留的国家也要写上。可选值为 `CN`、`US`、`CA`、`UK`、`AU`、`SG`、`HK`。

求职偏好（岗位类型、薪资、公司规模、地点、求职目标、代投备注）在服务记录里，见[服务记录](service-records.md)。

## AI 画像

```sh
sa2 students ai-profile get --student-id STUDENT_ID
sa2 students ai-profile overview --student-id STUDENT_ID
sa2 students ai-profile radar --student-id STUDENT_ID
sa2 students ai-profile snapshots --student-id STUDENT_ID --type monthly
```

- `get` 返回完整画像：投入度、能力评分、进展和目标匹配。`isCached` 和 `cacheAgeMs` 表示数据是否来自缓存、缓存多久了。
- `overview` 是概览加画像时间线，`radar` 是雷达图数据，`snapshots` 是历史快照（`weekly`、`monthly`、`milestone`、`on_demand`）。
- `ai-profile refresh` 用学生最新数据重新计算画像；`ai-profile create-snapshot` 把当前画像存为一份快照。两者都先预览，经用户同意后加 `--confirm`。只是查看时不需要刷新。

画像是系统根据学生数据推算的参考，向用户转述时说明这一点，不要当作导师或顾问的评价。
