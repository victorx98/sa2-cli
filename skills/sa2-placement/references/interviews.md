# 面试登记

面试登记记录真实公司的面试：面邀、OA、一面、二面、终面、Offer，以及每一步的时间、截图和学生是否参与。一条登记就是一条进入面试阶段的投递，`--id` 一律填投递 ID。

## 该用哪组命令

面试状态有两组命令能改，写的是同一份状态历史。按"谁在改"选，不按用户从哪个页面说起：

| 当前身份 | 改面试结果 |
| --- | --- |
| 管理员、顾问、代投老师、代投主管、支持顾问 | `sa2 interview-registrations` |
| BD、导师 | `sa2 applications status`，见[投递记录](applications.md) |

- 同时有两种身份的人由 CLI 按这条投递判断：学生归自己管就走面试登记；学生不归自己管、但自己是这条投递的负责 BD 或导师，就走 `applications status`。不用问用户"现在是哪个身份"。
- `applications status` 返回 `USE_INTERVIEW_REGISTRATIONS` 时，改用本页命令：`registered` 为 `false` 先 `register`，为 `true` 用 `round`、`offer` 或 `status`。
- 没进面试就被拒、感兴趣、已投递、回退改错的状态，仍用 `applications`。
- 采纳代投邮件里的 AI 状态建议仍用 `proxy applications adopt-email`；采纳后缺轮次或时间，再到这里补。

## 查询

```sh
sa2 interview-registrations list --student-id STUDENT_ID
sa2 interview-registrations list --search 学生姓名
sa2 interview-registrations list --status interview_scheduled --from 2026-12-01 --to 2026-12-31 --date-field firstInterviewAt
sa2 interview-registrations list --filter firstParticipation:isEmpty --filter offerAccepted:in:yes
sa2 interview-registrations list --from 2026-11-01 --to 2026-11-30 --group-by proxyTeacher --timezone Asia/Shanghai
sa2 interview-registrations get --student-id STUDENT_ID --id ID
```

- 顾问和代投老师只看得到自己的学生，管理员、代投主管和支持顾问看得到全部。
- 时间默认按美东显示和筛选。按北京时间统计时加 `--timezone Asia/Shanghai`，并在回复里写明时区。
- `--date-field` 默认是 `receiveInterviewTime`（首次收到面邀的时间）。没有专门参数的条件用 `--filter 字段:运算[:值]`，字段见 `sa2 interview-registrations fields`。
- `--group-by` 时 `groups` 是每组条数，统计用它，不要自己数当前页。
- `get` 返回每一步的历史和附件。附件有 `key` 时可以下载，例如 `sa2 files download --key interview-registrations/ID/offer.png --out offer.png`。

## 登记一次新的面试

1. 先找学生有没有这条投递：

   ```sh
   sa2 interview-registrations candidates --student-id STUDENT_ID --search 'Acme Analyst'
   sa2 interview-registrations candidates --student-id STUDENT_ID --job-link https://example.com/jobs/1
   ```

   默认只列最近 3 个月，加 `--all` 查全部。`registered: true` 表示已经登记过，直接更新，不要再登记。有多条相似的，列出公司、岗位和投递时间请用户选。
2. 有投递就挂上去，原来的代投老师不变：

   ```sh
   sa2 interview-registrations register --student-id STUDENT_ID --id ID --stage interview_invitation --received-at 2026-12-01T10:00:00-05:00 --file invitation.png --out register.plan
   ```

3. 确实没有投递才新建：去掉 `--id`，改填 `--type`、`--company`、`--job-title`、`--job-link`（没有链接用 `--job-description`）。代投、内推和 BD 还要 `--contract-id`；内推还要 `--mentor-id` 和 `--job-type`。代投不填 `--proxy-teacher-id` 时用学生当前的代投老师。预览里 `similarApplications` 不为空时，先请用户确认不是重复。

`--stage`：`interview_invitation` 面邀，`assessment_received` 收到 OA，`first_interview` / `second_interview` / `final_interview` 一面、二面、终面，`got_offer` Offer。`--received-at` 是收到通知的时间；登记某一轮时再加 `--interview-at`（面试时间）。内推只能从某一轮或 Offer 开始登记。

## 更新已登记的面试

| 要做的事 | 命令 |
| --- | --- |
| 约了下一轮、改面试时间、已面试、面后被拒或终止、学生是否参与 | `round` |
| 收到 Offer，或更正 Offer 的时间和附件 | `offer` |
| 补面邀或 OA、完成 OA、没面就被拒或终止 | `status` |
| 备注、公司、岗位、链接、代投老师、是否接受 Offer、团队自定义字段 | `update` |
| 更正首次面邀时间或 Offer 时间 | `correct-time` |

```sh
sa2 interview-registrations round --student-id STUDENT_ID --id ID --round first_interview --status interviewed --participation yes --out round.plan
sa2 interview-registrations round --student-id STUDENT_ID --id ID --round second_interview --status interview_scheduled --interview-at 2026-12-20T14:00:00-05:00 --out round.plan
sa2 interview-registrations offer --student-id STUDENT_ID --id ID --at 2026-12-21T09:00:00-05:00 --file offer.png --out offer.plan
sa2 interview-registrations status --student-id STUDENT_ID --id ID --status assessment_completed --at 2026-12-03T20:00:00-05:00 --out status.plan
sa2 interview-registrations update --student-id STUDENT_ID --id ID --field interviewRemarks --value '学生要求改期' --out update.plan
sa2 interview-registrations correct-time --student-id STUDENT_ID --id ID --field receiveInterviewTime --at 2026-12-01T10:00:00-05:00 --out time.plan
```

- 只有最新一轮能改状态，更早的轮次只能改时间和是否参与。
- 是否参与由顾问、支持顾问或管理员填写，代投老师不能改。`pending`（待确认）只用于一面，一面还没登记时也可以单独先填；`clear` 清空。
- 面后被拒或终止可以用 `--result-at` 填发生时间；终止必须写 `--reason`。
- `update` 的字段和可选值以 `fields` 为准，`editWith` 写明该用哪条命令。代投老师的值是用户 ID，用 `sa2 interview-registrations people --field proxyTeacher --search 姓名` 查。不能新建字段。

## 截图

代投、海投和 BD 的面邀、OA、Offer，以及内推的"已面试"和 Offer，必须有凭证：`--file`（图片、PDF 或 Word，最大 10 MiB）或 `--attachment-url`（网页链接）。用户没给就向用户要，不要拿别的文件顶替。

## 撤销登记

只有管理员和代投主管可以做，内推和 BD 的投递不能撤。`--id` 可以用逗号写同一学生的多条，最多 20 条。

```sh
sa2 interview-registrations remove --student-id STUDENT_ID --id ID --out remove.plan
sa2 interview-registrations remove --student-id STUDENT_ID --id ID --with-application --out remove.plan
```

- 默认只撤登记：各轮、OA、Offer 和截图记录被移除，投递保留，退回面试前的状态。
- `--with-application` 连投递一起删除，会退还代投权益并删掉飞书工作项。只有用户明确说投递本身也是重复或错的才用。
- 两种在网页上都不能恢复。提交前逐条列出学生、公司、岗位和状态，单独取得同意。

## 提交

本组写操作用计划文件：加 `--out FILE` 得到预览，用户同意后运行同一条命令加 `--plan FILE --confirm`，例如 `sa2 interview-registrations round --plan round.plan --confirm`。

- 预览有 `impact` 时原样说明，例如内推改成"已面试"会给导师计费，登记时新建的代投和内推投递，在"已面试"或 Offer 时会扣一次投递权益。
- 返回 `verified: true` 表示已经读回核对。为 `false` 时用 `get` 查看实际结果再报告，不要重复提交。
