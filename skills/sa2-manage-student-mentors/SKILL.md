---
name: sa2-manage-student-mentors
description: 使用 SuperAcademy sa2 CLI 查询当前顾问名下的学生、查看学生已有的长期导师、按学生保存的目标岗位推荐导师，或为指定学生建立长期导师关系。预约一对一辅导使用 sa2-book-session。 沟通课使用 sa2-manage-comm-session。
---

<!-- Generated from sa2-student-records. Update the business guide and run go run ./tools/skillcheck -sync-legacy. -->

# 查询学生与长期导师

导师或顾问沟通课使用 `sa2-manage-comm-session`。仅提到“导师的课”且课种不明确时，先核对具体课次或请用户确认。

沿用当前登录账号及 API 环境。需要登录时使用 `agent-cli-usage`。先用 `sa2 students mentors --help` 确认本机版本支持这些命令。

- 查「我的学生」用 `sa2 students list`。`data.students` 返回姓名和学生 ID，按 `data.totalPages` 继续用 `--page` 查询剩余页。
- 已知学生姓名时，可用 `sa2 sessions find --kind student --text '学生姓名'` 定位可访问的学生。当前任务明确限定为名下学生时，从 `sa2 students list` 的结果中确定。重名时请用户确认。
- 查已建立的长期导师关系用 `sa2 students mentors list --student-id ID`。`data.mentors` 中的 `id` 是关系 ID，`mentorId` 是导师 ID。预约历史单独用 `sa2 sessions list` 查询。
- 按学生目标推荐用 `sa2 students mentors recommend --student-id ID`。推荐匹配档案中已保存的目标岗位，按服务端的评分和价格档位排序。需要更多候选时用 `--page` 和 `--page-size`，保留推荐顺序。预约前另核对在职状态、课型、权益和时段。

## 建立长期导师关系

用 `sa2 students mentors assign --student-id ID --mentor-id ID` 预览。核对明确的学生和导师，并遵守工作区对写入共享库的授权规则。用户明确授权这对学生和导师后，加 `--confirm` 提交。提交仅创建长期导师关系。

- `alreadyAssigned: true` 表示已有关系。`submitted: true` 表示本次创建成功。
- 遇到 `MENTOR_ASSIGNMENT_OUTCOME_UNKNOWN` 或 `CONFLICT`，先用 `list` 核对这一对关系，再报告结果。继续提交须有明确授权。
- 遇到 `FORBIDDEN` 时报告权限限制，沿用当前身份及环境。
