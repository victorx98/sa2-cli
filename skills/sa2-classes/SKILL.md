---
name: sa2-classes
description: 使用 SuperAcademy sa2 CLI 创建和维护班级、核对学生报名合同、安排单节班课并跟进飞书会议。一对一预约使用 sa2-sessions，顾问沟通课使用 sa2-comm-sessions。
---

# 班课运营

班级 ID 用来维护名册，课节 ID 用来改课、取消和查询会议。课种或目标不明确时先核对，再操作。提交前核对当前账号和 API 环境。用户授权须覆盖班级、课节和具体改动，查询与预览只用于核对。工作区共享数据按该工作区的测试账号和记录归属要求处理。

## 班级与成员

| 操作 | SA2 权限 |
| --- | --- |
| 开班、添加或移除班级顾问 | `admin` 或 `counselor` |
| 编辑班级、启停、维护导师、移除学生、管理课节 | `admin` 或已分配到本班的 `counselor` |
| 查报名候选、查报名产品、添加学生 | `admin`、`counselor`、`PlacementCounselor`、`PlacementCounselorManager`、`PartnerCounselor`、`SupportCounselor` |

班课读取和写入沿用 SA2 的认证，Google OAuth 审核代投账号受班课访问限制。创建班级和分配顾问分别提交，创建者需要班级顾问关系才能以普通顾问身份管理本班。`Inactive` 只改变班级状态。既有课节的取消和报名范围由各自的业务入口处理。

```sh
sa2 classes list --name '求职训练营'
sa2 classes create --name '求职训练营' --type session --start-date 2027-01-15 --total-sessions 4
sa2 classes counselors find --text '顾问姓名'
sa2 classes counselors add --class-id ID --counselor-id ID
sa2 mentors search --text '导师姓名'
sa2 classes mentors add --class-id ID --mentor-id ID --price 120
sa2 classes mentors list --class-id ID
```

导师初始单价按美元整数录入，零价会阻塞导师计费。移除导师前查本班未结课课节，结算会读取当前班级单价。已有单价调整走网页，包括已确认费用的锁定规则。移除成员是单独的写操作，预览时核对下游课节、权益和通知影响。

## 报名与权益

```sh
sa2 classes students candidates --class-id ID --text '学生姓名' --scope mine
sa2 classes students add --class-id ID --student-id ID --contract-id ID --text '学生姓名' --scope mine
sa2 classes students list --class-id ID
```

用候选返回的学生 ID 和明确选中的合同 ID。提交时沿用相同筛选和页码，已有报名保留。默认 `mine` 按 SA2 的本人学生范围，合资格的班级顾问和管理员可用 `all`。查不到候选、合同不匹配或权限拒绝时，核对范围和选项后重新预览。

`session` 和历史 `enroll` 按剩余班级课时预占 Class 权益。`internal_hours` 和 `external_hours` 按已选合同及每节实际预约时长预占对应权益，既有待上课节也可能参与核对。`no_entitlement` 仍须绑定合同。移除学生会释放适用的未消费预占，已完成课节按各自的会后记录处理。

## 排课与变更

```sh
sa2 classes sessions create --class-id ID --mentor-id ID --title '第一节' --start FUTURE_START --duration 60
sa2 classes sessions wait --id ID --timeout 60s
sa2 classes sessions update --id ID --duration 90 --out update.plan
sa2 classes sessions update --plan update.plan --confirm
sa2 classes sessions wait --id ID --for update --revision UPDATED_AT --duration 90
sa2 classes sessions cancel --id ID --reason '导师需改期' --out cancel.plan
sa2 classes sessions cancel --plan cancel.plan --confirm
sa2 classes sessions wait --id ID --for cancel --revision UPDATED_AT
```

- 从本班名册选择已分配导师。核对本地时区、起止时刻、时长及当前班级成员。开始时间用带偏移的 RFC3339，排课默认飞书和 60 分钟，最短 15 分钟。预览检查导师所有已占用时段及适用的学生合同权益。可用性最终以实际提交时的服务端校验为准。
- 开班、成员变更、报名和新排课用相同参数加 `--confirm` 提交。创建回执的 `pending_meeting` 表示课节已受理。用该 `sessionId` 等待课节排定并返回可用会议链接。
- `scheduled` 可编辑，`scheduled` 和 `pending_meeting` 可取消。改课和取消使用原课节 ID 生成私有预览文件，有效期 10 分钟。确认绑定原账号、环境、课节及版本。收到 `STALE_SESSION` 时重新读取、预览并核对差异。
- 改课和取消的回执含 `updatedAt`。用该值作为 `--revision`，改课同时传入具体预期变更。核对课节与飞书的时间和时长，取消时核对课节和已关联会议的取消状态。`no_attached_meeting` 只确认本地课节没有关联会议。日历邀请和通知送达需独立证据。
- 已完成课节的时长纠正、线下补录、结算与申诉由 SA2 的相应业务入口处理。

## 失败恢复

遇到权限拒绝、时段冲突或权益不足，先核对服务端返回的原因与受影响对象。遇到 `CLASS_WRITE_OUTCOME_UNKNOWN`，用原 ID 回查，或者分页核对原班级下匹配的导师、标题和时间。列表暂时查不到时，继续只读核对。结果仍无法确认就把班级 ID、已知课节 ID、预期时间和最后状态交人工处理。

等待超时用同一 ID 读课节和会议。建会失败、同步不一致或取消后会议仍存在时，保留原 ID 查失败通知和会议信息，必要时交人工处理。结果未明确前停止再次写入。报名名册可核对成员是否入班，合同绑定需以提交回执和业务记录为准。
