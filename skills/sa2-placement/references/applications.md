# 投递记录

## 查询

```sh
sa2 applications list --student-id STUDENT_ID
sa2 applications list --student-id STUDENT_ID --type proxy --status submitted,interviewed
sa2 applications list --scope mine --type referral --from 2026-11-01 --to 2026-11-30 --date-field statusChangedAt --timezone Asia/Shanghai
sa2 applications history --id ID
sa2 applications emails --id ID
```

- `--scope mine` 只看当前顾问作为主顾问的学生，`all` 看全部可见记录。`--status` 可以用逗号写多个状态。
- 列表默认省略岗位描述等长字段，需要时加 `--full`。按 `page` 和 `totalPages` 翻页。
- `history` 按时间顺序返回状态变化，含变更人、来源（`manual` 或 `ai`）和原因。
- `emails` 返回代投投递关联的发信、回信和 AI 状态建议。采纳建议见[代投](proxy.md)。

## 状态

| 状态 | 含义 | 可以改为 |
| --- | --- | --- |
| `introduced` | 已引荐 | `recommended`、`rejected`、`revoked` |
| `recommended` | 已推荐 | `interested`、`mentor_assigned`、`not_interested`、`revoked` |
| `interested` | 感兴趣 | `mentor_assigned`、`rejected`、`revoked` |
| `not_interested` | 不感兴趣 | `interested` |
| `mismatched` | 不匹配 | `recommended` |
| `mentor_assigned` | 已分配导师 | `submitted`、`rejected`、`interested` |
| `submitted` | 已投递 | `interview_scheduled`、`interviewed`、`rejected`、`got_offer`、`deleted` |
| `interview_scheduled` | 已约面试 | `interviewed`、`rejected`、`got_offer` |
| `interviewed` | 已面试 | `got_offer`、`rejected`、`submitted` |
| `got_offer` | 拿到 offer | `submitted`、`interviewed`、`rejected` |
| `rejected` | 被拒 | `submitted`、`interviewed`、`got_offer` |

其他状态（`unable_to_apply`、`revoked`、`interview_invitation`、`assessment_received`、`assessment_completed`、`interview_terminated`、`expired`、`deleted`）通常由各业务流程设置。上表来自服务端规则，以服务端的实际校验为准。`mentor_assigned` 由内推或 BD 的分配流程设置，不能用 `applications status` 设置。

## 修改状态

面试阶段的结果（约面试、已面试、OA、Offer、面试后被拒）先看[面试登记](interviews.md)。顾问、代投老师、代投主管、支持顾问和管理员在那里改，这里会返回 `USE_INTERVIEW_REGISTRATIONS`；BD 和导师仍在这里改。预览带 `route` 时，把其中的原因告诉用户。

1. 先用 `applications list` 确认学生和要改的那条投递。同一学生有多条相似投递时，列出岗位、公司和当前状态让用户选定。
2. 预览：

   ```sh
   sa2 applications status --id ID --student-id STUDENT_ID --status interested --time 2026-12-01T15:00:00+08:00
   ```

   预览返回当前状态 `from`、目标状态 `to`、`mayConsumeEntitlement`（是否会扣投递权益）和 `contractRequired`（是否缺合同）。把学生、岗位、公司、类型、状态变化、发生时间和这两项影响整理成表格给用户看。
3. 用户同意后，用相同参数加 `--from-status`（填预览中的 `from`）和 `--confirm` 提交。状态在这期间被别人改过时，CLI 返回 `STALE_APPLICATION`，需要重新预览。

补充说明：

- `--time` 填事情实际发生的时间，带时区偏移；不填则为提交时刻。服务端不接受未来时间，也不接受过早的时间。
- 内推改为 `submitted` 时必须加 `--contract-id`，合同用 `sa2 contracts list --student-id STUDENT_ID` 查找并请用户确认。代投和内推改为 `submitted` 会扣学生的投递权益，预览时说明。
- BD 或导师约面试时加 `--interview-at`（带偏移的 RFC3339）和 `--interview-timezone`（如 `Asia/Shanghai`），两者同时提供。
- 其他字段（如附件 `attachmentUrl`、简历 `resumeId`）写进 JSON 文件，用 `--input` 传入；可用字段见 `sa2 applications schema`。同一个字段不能既写在文件里又用参数指定。

### 5 天内重复投递

改为 `submitted` 时，如果该学生 5 天内已投过相同或相近的岗位，服务端返回 `DUPLICATE_JOB_APPLICATION_REVIEW_REQUIRED`，`error.details.duplicates` 列出每个候选的已投岗位（公司、岗位名、地点、链接）。

1. 把每组重复岗位展示给用户，逐个确认是否仍要继续。
2. 对确认继续的候选，原样使用返回的 `candidateKey` 和 `matchToken`，写入 JSON 文件：`{"duplicateReview":{"confirmedCandidates":[{"candidateKey":"…","matchToken":"…"}]}}`；放弃的候选写入 `skippedCandidateKeys`。
3. 用 `--input` 传入该文件，带 `--from-status` 和 `--confirm` 重新提交。

不要自己编造 `matchToken`，也不要在用户没看过重复岗位时代为确认。

## 回退状态

```sh
sa2 applications rollback --id ID --student-id STUDENT_ID --reason '状态改错了'
```

预览中的 `to` 是根据状态历史推断的上一个状态；显示 `unknown` 时说明无法确定回退结果，先用 `applications history` 核对再请用户决定。用户同意后加 `--from-status` 和 `--confirm` 提交。需要同时指定回退后的导师时加 `--mentor-id`。

## 核对结果

提交返回 `verified: true` 表示服务端返回的新状态与预期一致。为 `false` 时，用 `applications history --id ID` 查看实际结果再报告，不要再次提交。
