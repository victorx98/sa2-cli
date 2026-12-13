# 服务记录、Offer 与服务激励

服务记录是员工专用的学生档案，学生、导师和外部机构看不到。

## 查看

```sh
sa2 students records get --student-id STUDENT_ID
sa2 students records application-stats --student-id STUDENT_ID
sa2 students records application-records --student-id STUDENT_ID --kind interviews --channel proxy
sa2 students records costs --student-id STUDENT_ID
sa2 students records closing-surveys --student-id STUDENT_ID
sa2 students records monthly-reports --student-id STUDENT_ID
```

| 命令 | 内容 |
| --- | --- |
| `records get` | `basicInfo`（联系方式、生日、时区、MBTI、年级、录播课账号、第三人称介绍）、`jobPreferences`（求职偏好）、`identityDocument`（护照号、护照和签证到期日）、`contracts`（每个合同的服务设置和团队）、`offers` |
| `application-stats` | 按海投、代投、BD、内推统计投递数和面试数，口径和月报一致。要限定区间时 `--start-at`、`--end-at` 必须同时给，用 RFC3339 时间；都不给时统计全部 |
| `application-records` | 某个统计数字背后的记录，最新的在前。`--kind` 为 `applications`（投递）或 `interviews`（面试），`--channel` 为 `direct`、`proxy`、`bd`、`referral`，用 `--offset`、`--limit` 翻页 |
| `costs` | 每个合同的费用合计：导师应付加已审批的渠道费，以美元计。只有顾问和管理员能看 |
| `closing-surveys` | 每个合同的结案问卷：是否到期、已发送、已打开、已提交及答案 |
| `monthly-reports` | 以飞书文档保存的历史月报。当前月报用 `sa2-manage-monthly-report` |

## 修改学生层面的信息

都按对应的 `schema --operation` 写 JSON，只放要改的字段。预览附上当前的服务记录（`current`），用它做「字段｜当前｜改后」对照表。

| 命令 | 可改的字段 |
| --- | --- |
| `students records basic-info --student-id STUDENT_ID --input FILE` | `phone`、`wechat`、`linkedin`、`recordedCourseAccount`、`birthYear`、`birthMonth`、`birthDay`、`mbtiType`、`timeZone`、`currentGrade`、`thirdPersonIntro`（第三人称介绍） |
| `students records email --student-id STUDENT_ID --input FILE` | `email`：学生的登录邮箱 |
| `students records identity --student-id STUDENT_ID --input FILE` | `passportNumber`、`passportExpiryDate`、`visaExpiryDate` |
| `students records job-preferences --student-id STUDENT_ID --input FILE` | `placementType`、`salaryRequirement`、`companySizeRequirement`、`locationPreferences`、`jobSearchGoal`、`recruitTypes`、`companyNatures`、`proxyNotes`（代投学生的代投备注） |

- **改登录邮箱会同时改登录账号和资料里的邮箱**，学生之后要用新邮箱登录。预览时向用户说清楚，并核对新邮箱拼写。邮箱已被别的账号使用时会返回 `CONFLICT`。
- 姓名、性别、学生状态、教育经历、目标岗位、求职身份在学生资料里改，见[学生资料](profile.md)。
- 求职偏好里的 `recruitTypes`、`companyNatures` 也是国内岗位看板的默认筛选。

## Offer

```sh
sa2 students offers schema --operation add
```

- 新增：按 schema 写 JSON，`offerType` 必填（`internship` 实习或 `fulltime` 全职），`contractId` 填这份 Offer 属于的合同。运行 `students offers add --student-id STUDENT_ID --input FILE` 预览。
- 修改：`students offers update --student-id STUDENT_ID --offer-id ID --input FILE`，只写要改的字段。换类型或合同后，Offer 会在新的合同和类型下重新编号。
- 删除：`sa2 students offers delete --student-id STUDENT_ID --offer-id ID`。Offer 的附件仍留在学生文件里。
- Offer ID 和现有内容从 `records get` 的 `offers` 里取。
- 附件 `attachmentFileIds` 是学生文件中类型为 `offer` 的文件 ID，**会整体替换**原有附件列表。先用 `sa2-student-files` 上传文件拿到 ID。
- `salary` 是数字字符串（如 `"120000"`），币种写在 `salaryCurrency`。

## 服务激励

服务激励按合同申请，分开始服务（`start`）、中间阶段（`mid`，仅 VIP 和 Pro）和结束服务（`end`）。只有**该合同的顾问**或管理员能申请和撤回。

```sh
sa2 students incentives list --student-id STUDENT_ID --contract-id ID
sa2 students incentives schema --operation apply
```

`list` 返回 `canApply`（当前账号能否申请）、`department`（激励表：出口或背提）、`types`（这个合同用到的激励及是否已申请）、`form`（表单默认值）、`offers` 和 `synced`（将同步到飞书的 SA 数据）。申请前先读它，判断哪些激励可以申请、需要填什么。

申请：按 schema 写 JSON，运行 `students incentives apply --student-id STUDENT_ID --contract-id ID --input FILE` 预览。各类型的必填项：

| 类型 | 必填 | 说明 |
| --- | --- | --- |
| `start` | `birthDate`、`passportNumber`（`YYYY-MM-DD`、护照号） | 出口表还可填 `serviceStartDate`、`counselingPlanUrl`、每周海投/代投/BD 预估数、理想面试数、实习全职次数。出生日期和护照号会同时保存到基本信息和护照信息 |
| `mid` | 无 | 仅 VIP 和 Pro 合同有 |
| `end` | `serviceEndDate` | 这就是合同的结案日期，会保存到合同。SOP 要求 Offer 时，填 `offerId`（该合同下、公司职位薪资币种都填全的 Offer）或 `noOffer: true` |

- **申请会往飞书激励表（出口或背提）里加一行**，并把日期、护照号、规划方案链接保存回 SA。预览时向用户逐项列出将写入的内容。
- 已申请过的激励要先撤回才能再申请。撤回：`sa2 students incentives revoke --student-id STUDENT_ID --contract-id ID --incentive-type start`。**撤回只恢复按钮，飞书表里那一行不会删**，需要删时请用户在飞书里处理。
- 合同还没设置 SOP 流程时不能申请，请用户先在 `sa2-contracts` 或网页上设置 SOP。
