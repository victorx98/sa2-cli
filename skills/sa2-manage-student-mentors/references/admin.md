# 管理员操作

以下命令只有管理员能用，其他身份会收到 `FORBIDDEN`。

## 改学生中英文名

按 `schema --operation rename` 写 JSON，如 `{"nameZh": "陈晓", "nameEn": "Alex Chen"}`，只写要改的名字，运行 `students profile rename --student-id STUDENT_ID --input FILE` 预览。预览附上学生当前的资料，确认后加 `--confirm`。

## 合并重复学生

同一个人有两个学生账号时，把"次账号"的数据并入"主账号"，然后**删除次账号。合并不可撤销。**

1. 用 `sa2 sessions find --kind student --text '学生姓名' --purpose identity` 找到两个账号，分别用 `sa2 students records get --student-id STUDENT_ID` 和 `sa2 contracts list --student-id STUDENT_ID` 核对合同、Offer 和服务记录，请用户确认哪个保留（主账号）、哪个删除（次账号）。
2. 按 `schema --operation preview` 写 JSON：

   | 字段 | 内容 |
   | --- | --- |
   | `primaryStudentId` | 保留的学生 ID |
   | `secondaryStudentId` | 合并后删除的学生 ID |
   | `finalEmail` | 合并后的登录邮箱，必须是两个账号之一的邮箱 |
   | `proxyConflictPolicy` | 两边的代投设置冲突时以谁为准：`primary` 或 `secondary` |

3. 运行 `students merge preview --input FILE`。这一步只做检查，不改数据。向用户说明 `blockingConflicts`（阻止合并的冲突）和将要迁移的内容；`canExecute` 为 `false` 时不能合并，按冲突说明先处理。
4. 可以合并时，在同一份 JSON 里加上预览返回的 `confirmationToken`，运行 `students merge execute --input FILE` 再看一次预览，用户明确同意后加 `--confirm`。

`confirmationToken` 绑定预览时的数据。预览之后两个账号的数据有变化，执行会返回 `CONFLICT`，这时重新预览、重新取得同意。合并被冲突阻止时返回 `API_ERROR`，按 `error.message` 向用户说明原因。
