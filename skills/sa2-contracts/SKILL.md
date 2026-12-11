---
name: sa2-contracts
description: Use the SuperAcademy sa2 CLI as a counselor or administrator to read student contracts, balances and service ledgers, maintain contract service settings and teams, adjust entitlement totals, and manage product SOPs as an administrator.
---

# SA2 合同、学生权益与产品

使用当前授权的 SA2 环境和已登录身份。命令接受 `counselor` 或 `admin` 角色，产品 SOP 命令要求 `admin`。完整角色权限、代码入口和业务边界见[业务流程](references/workflows.md)。

## 查询

先确认目标学生的 UUID，再从合同列表确认目标合同。

```sh
sa2 contracts list --student-id "$STUDENT_ID"
sa2 contracts get --student-id "$STUDENT_ID" --contract-id "$CONTRACT_ID"
sa2 entitlements balance --student-id "$STUDENT_ID" --contract-id "$CONTRACT_ID" --service-type External
sa2 entitlements ledger --student-id "$STUDENT_ID" --type adjustment
sa2 products list --page 1 --page-size 20
sa2 products get --product-id "$PRODUCT_ID"
sa2 products sop-mappings list --sop-pending=true
sa2 products sop-templates list
```

合同列表返回签约、到期和当前服务状态。合同档案返回目标合同的设置、团队和权益总量。余额返回总量、已用、预占和可用。流水按学生查询，支持服务类型、流水类型、起止日期和分页。目录详情显示产品当前配置，学生实际获授的数量以合同权益为准。

## 预览与确认

所有写入先预览。计划文件有效期为 15 分钟，绑定账号、API 地址和命令。核对 `data.before`、`data.proposed` 和目标，再在同一环境运行相应命令。将计划文件存放在本机私有目录。路径已存在时换一个新文件名。

```sh
sa2 contracts schema
sa2 contracts update --student-id "$STUDENT_ID" --contract-id "$CONTRACT_ID" --input patch.json --out contract.plan
sa2 contracts update --confirm --plan contract.plan
sa2 contracts team replace --student-id "$STUDENT_ID" --contract-id "$CONTRACT_ID" --role daitou --user-ids "$USER_ID" --out team.plan
sa2 contracts team replace --confirm --plan team.plan
sa2 entitlements set-total --student-id "$STUDENT_ID" --contract-id "$CONTRACT_ID" --service-type External --total 12.5 --out total.plan
sa2 entitlements set-total --confirm --plan total.plan
```

合同更新 JSON 只提供要修改的字段。按 `schema` 的说明使用 `null` 清空可空字段。结案可能需要提交 `closingSurvey` 决策。若返回 `CLOSING_SURVEY_DECISION_REQUIRED`，获取用户的发送决定，再用新计划提交。团队替换传入该角色的完整成员列表，多个 UUID 用逗号分隔。核对增加和移除的成员。确需清空时用 `--clear`。调额填写新总量，预览显示目标合同的余额，权益行缺失时显示 `exists: false`。若收到 `ENTITLEMENT_BELOW_USAGE`，查已用和预占后重新核对数量。

```sh
sa2 products sop-mappings set --product-id "$PRODUCT_ID" --sop-template-id "$SOP_TEMPLATE_ID" --out mapping.plan
sa2 products sop-mappings set --confirm --plan mapping.plan
sa2 products sop-templates create --code example_sop --name "Example SOP" --out create-sop.plan
sa2 products sop-templates update --sop-template-id "$SOP_TEMPLATE_ID" --monthly-report-required=true --out update-sop.plan
sa2 products sop-templates set-active --sop-template-id "$SOP_TEMPLATE_ID" --active=false --out active-sop.plan
```

分配产品 SOP 前核对预览里的全部同名产品。确认时产品名称或组成员已变化，服务端会拒绝写入。模板写入用对应命令和 `--confirm --plan` 提交。模板停用受兜底模板和产品引用检查约束。

遇到 `STALE_CONTRACT_PLAN` 或团队冲突，先读回并重新预览。遇到 `OUTCOME_UNKNOWN`，先查询同一合同、权益、团队或 SOP 模板，再判断是否还需修改。收到 `FORBIDDEN` 时报告当前权限。收到 `CONTRACTS_API_NOT_DEPLOYED` 时记录环境和命令。
