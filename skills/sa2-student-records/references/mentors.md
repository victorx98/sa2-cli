# 学生的长期导师

先用 `sa2 students mentors --help` 确认本机版本支持这些命令。

- 查已建立的长期导师关系用 `sa2 students mentors list --student-id ID`。`data.mentors` 中的 `id` 是关系 ID，`mentorId` 是导师 ID。预约历史单独用 `sa2 sessions list` 查询。
- 按学生目标推荐用 `sa2 students mentors recommend --student-id ID`。推荐匹配档案中已保存的目标岗位，按服务端的评分和价格档位排序。需要更多候选时用 `--page` 和 `--page-size`，保留推荐顺序。预约前另核对在职状态、课型、权益和时段。目标岗位不对时，先按[学生资料](profile.md)修改。

## 建立长期导师关系

用 `sa2 students mentors assign --student-id ID --mentor-id ID` 预览。核对明确的学生和导师，并遵守工作区对写入共享库的授权规则。用户明确授权这对学生和导师后，加 `--confirm` 提交。提交仅创建长期导师关系，不会预约课程。

- `alreadyAssigned: true` 表示已有关系。`submitted: true` 表示本次创建成功。
- 遇到 `MENTOR_ASSIGNMENT_OUTCOME_UNKNOWN` 或 `CONFLICT`，先用 `list` 核对这一对关系，再报告结果。继续提交须有明确授权。
- 遇到 `FORBIDDEN` 时报告权限限制，沿用当前身份及环境。
