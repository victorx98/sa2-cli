---
name: sa2-manage-student-mentors
description: 使用 SuperAcademy sa2 CLI 查询和维护学生档案：找学生、我的学生多维表；学生详情页「基本信息」「学生档案」「求职设置」中能手动修改的字段，包括姓名、教育经历、目标岗位、求职国家、联系方式、登录邮箱、护照签证、求职偏好、Offer 和服务激励；服务记录、投递统计、费用合计、结案问卷、历史月报；学生飞书群的绑定和 Mira 推送；学生 AI 画像；合并重复学生；学生的长期导师。合同服务设置、团队和权益使用 sa2-contracts，一对一课使用 sa2-book-session，沟通课使用 sa2-manage-comm-session。
---

<!-- Generated from sa2-student-records. Update the business guide and run go run ./tools/skillcheck -sync-legacy. -->

# 学生档案与服务记录

先读 `agent-cli-usage`：环境、登录、输出、通用错误和写操作的确认方式都以它为准。

## 先分清要做什么

| 用户的意图 | 读这份说明 |
| --- | --- |
| 学生人数、找学生、名下学生列表、我的学生多维表（按条件筛选、看已保存的视图） | [找学生与多维表](references/students.md) |
| 姓名、性别、学生状态、教育经历、目标岗位、求职国家、合作机构；AI 画像 | [学生资料与 AI 画像](references/profile.md) |
| 联系方式、生日、时区、MBTI、登录邮箱、护照签证、求职偏好、第三人称介绍；服务记录、投递统计、费用、结案问卷、历史月报；Offer；服务激励 | [服务记录、Offer 与激励](references/service-records.md) |
| 绑定或解绑学生飞书群，立即推送月报、海投周报、内推汇总 | [飞书群与 Mira 推送](references/feishu.md) |
| 学生的长期导师：查看、推荐、建立关系 | [长期导师](references/mentors.md) |
| 改学生中英文名、合并重复学生（仅管理员） | [管理员操作](references/admin.md) |
| 命令返回错误 | [错误码](references/errors.md) |

不属于本技能的：

- 合同服务设置（备注、SOP、结案日期、月报开关、签约条款）、合同团队、权益数量：用 `sa2-contracts`。
- 代投和内推开关、代投问卷：用 `sa2-placement`。服务文件和 Offer 附件的上传：用 `sa2-student-files`。
- 月报的内容和里程碑：用 `sa2-manage-monthly-report`，本技能只负责把月报推到飞书群。
- 一对一课用 `sa2-book-session`，沟通课用 `sa2-manage-comm-session`。只提到"导师的课"且课种不明确时，先核对具体课次或请用户确认。

用 `sa2 schema` 加命令组名（如 `sa2 schema students records`）核对本机实际提供的命令和参数。要提交 JSON 的命令，用该组的 `schema --operation NAME` 查看字段，例如 `sa2 students records schema --operation basic-info`。不确定字段含义时先查 schema，不要猜。

## 以学生为主体，还是以合同为主体

一个学生可以有多个合同。改之前先分清改的是哪一层：

| 层级 | 内容 | 需要的 ID |
| --- | --- | --- |
| 学生 | 基本信息、教育经历、登录邮箱、护照签证、求职偏好、目标岗位、求职国家、合作机构、飞书群、AI 画像 | 学生 ID |
| 学生，挂在某个合同下 | Offer：录入时选一个合同，编号按合同和类型排 | 学生 ID，正文里的 `contractId` |
| 合同 | 服务激励、费用、结案问卷；合同服务设置、团队、权益（在 `sa2-contracts`） | 学生 ID 和合同 ID |

合同 ID 用 `sa2 contracts list --student-id STUDENT_ID` 查。学生有多个合同而用户没说是哪个时，列出合同编号、产品和状态请用户选，不要默认第一个。「我的学生」多维表一行是一个合同。

## 页面和命令的对照

| 学生详情页 | 命令 |
| --- | --- |
| 基本信息 | `students records basic-info`、`students records email`、`students records identity`、`students profile update`（性别、状态、教育经历；改姓名见管理员操作） |
| 学生档案 | `students offers`、`students incentives`、`students records costs`、`students records closing-surveys`、`students records basic-info`（第三人称介绍）、`students profile update`（合作机构）；合同卡片上的设置和团队用 `sa2-contracts` |
| 求职设置 | `students records job-preferences`、`students profile countries`、`students profile update`（目标岗位、求职身份）；代投和内推设置用 `sa2-placement` |
| 投递统计 | `students records application-stats`、`students records application-records` |

## 定位学生

- 已知学生 ID 时直接使用。只有姓名时，名下学生用 `sa2 students list` 或 `sa2 students table query` 查找；不限名下时用 `sa2 sessions find --kind student --text '学生姓名' --purpose identity`。
- 同名或只有近似匹配时，向用户列出姓名和邮箱，请用户选定，不能取第一条。查不到时如实说明，不换身份扩大查询。

## 权限

权限由服务端按当前身份判断，遇到 `FORBIDDEN` 时报告当前身份无权执行，不换账号重试。大致分工：

| 操作 | 可以使用的人 |
| --- | --- |
| 查服务记录、投递统计、结案问卷、历史月报 | 顾问、代投老师、代投管理员、支持顾问、职规师、市场、BD、管理员（财务不行） |
| 改基本信息、登录邮箱、护照签证、求职偏好、Offer | 顾问、管理员 |
| 费用合计 | 顾问、管理员 |
| 申请或撤回服务激励 | 该合同的顾问、管理员 |
| 我的学生多维表 | 顾问、代投老师、代投管理员、支持顾问、职规师、市场、BD、管理员 |
| 查看学生资料、AI 画像 | 顾问、代投老师、代投管理员、支持顾问、职规师、市场、BD、管理员 |
| 改学生资料（状态、教育经历、目标岗位、合作机构） | 顾问、管理员 |
| 只改自己那一类服务人员 | 代投老师、职规师、BD |
| 求职国家、飞书群和推送 | 顾问、代投老师、管理员 |
| 改中英文名、合并学生 | 管理员 |

## 写操作

所有写操作默认只返回预览。预览带有 `current`（当前数据）时，用它和要提交的内容整理成「字段｜当前｜改后」表格，写明学生姓名、合同编号和影响；带有 `impact` 时原样转述。用户明确同意这一笔之后，才用相同参数加 `--confirm` 提交。

JSON 只写要改的字段，没写的字段保持不变。清空可空字段按 schema 的说明用 `null` 或空字符串。

以下操作影响较大，预览时要特别说明：

- 发到学生飞书群的消息（月报、海投周报、内推汇总、测试消息）：发出后撤不回。
- 改登录邮箱：学生之后要用新邮箱登录。
- 申请服务激励：会往飞书激励表里加一行；撤回只恢复按钮，飞书里那一行不会删。
- 改合作机构或 `counselorRoles`：会改学生合同上的顾问、BD、职规师等人员。
- 删除 Offer、合并学生（不可撤销）。

提交结果不明时按[错误码](references/errors.md)核对，不要重复提交。
