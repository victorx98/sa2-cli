---
name: sa2-manage-mentors
description: 使用 SuperAcademy sa2 CLI 管理导师资料、学生长期导师、导师入驻邀请与审核、推荐奖励、培训资料和导师资源概览。不用于导师课次预约。
---

<!-- Generated from sa2-mentor-management. Update the business guide and run go run ./tools/skillcheck -sync-legacy. -->

# 导师管理与入驻

沿用当前登录账号和 API 环境；需要登录时使用 `agent-cli-usage`。先运行 `sa2 mentors --help` 确认命令可用。权限由服务端按当前身份控制，遇到 `FORBIDDEN` 时报告权限限制。

JSON 写入命令先用 `--data FILE --out PLAN` 生成预览，再用相同操作及 ID 加 `--plan PLAN --confirm` 提交；确认时不传 `--data`。计划文件包含完整请求内容，应妥善保管。

## 导师及长期关系

- 搜索：`sa2 mentors search --text 关键词`；无条件查看最多 100 名：`sa2 mentors list`。排行榜：`sa2 mentors leaderboard --months 1`，支持 1、3、6 个月。
- 详情：`sa2 mentors profile --mentor-id ID`。修改资料：`mentors profile-update --mentor-id ID --data profile.json`；顾问备注：`mentors note-update --mentor-id ID --data note.json`。JSON 字段遵循对应 API DTO；修改前先查看现状，只传需要改的字段。
- 新建导师：`mentors create --data mentor.json`。新建含账号和密码，避免在命令行直接传敏感字段；妥善保护 JSON 文件。
- 学生长期导师查看、按目标岗位推荐和分配：使用 `sa2-manage-student-mentors` 的 `students mentors list`、`students mentors recommend`、`students mentors assign`。解除关系：`sa2 mentors unassign --student-id ID --mentor-id ID`。先核对关系和双方 ID。

## 入驻与奖励

- 邀请列表：`sa2 mentors invites --page 1 --page-size 20`，可加 `--status`、`--search`；详情：`sa2 mentors invite --invite-id ID`。
- 创建邀请：`mentors invite-create --data invite.json`；修改草稿：`mentors invite-draft --invite-id ID --data draft.json`；审核：`mentors invite-review --invite-id ID --data review.json`。审核前查看邀请详情及文件。邀请文件下载预览：`sa2 mentors invite-file --invite-id ID --file-id ID --out PATH`，不会覆盖已有文件。
- 推荐奖励：`sa2 mentors rewards`；更新状态：`mentors reward-update --id ID --data reward.json`。先核对奖励详情及状态。

## 培训资料和资源概览

- 培训资料列表：`sa2 mentors guides`；修改名称或说明：`mentors guide-update --file-id ID --data guide.json`；删除：`sa2 mentors guide-delete --file-id ID`。上传：`mentors guide-upload --file PATH`；下载预览：`sa2 mentors guide-file --file-id ID --out PATH`，不会覆盖已有文件。
- 导师资源概览：`sa2 mentors resources`。

所有写命令默认只返回请求预览。核对目标、JSON 内容和当前状态，并确认用户已授权本次写入后，给同一命令加 `--confirm` 提交。若提交结果不明，先重新查询现状，再决定是否需要进一步操作。
