---
name: sa2-appeals
description: 使用 SuperAcademy sa2 CLI 查询导师申诉，预览调整金额，批准、驳回、重开或重新处理申诉。
---

# 申诉处理

先读 sa2-shared。Admin、MentorManager 可处理全部，FinanceAdmin 可查看全部，Counselor 只能处理自己负责的记录。全局角色默认查全部，可用 --scope mine 缩小范围。财务结算见 sa2-finance。

```sh
sa2 appeals list --status PENDING --month 2026-11
sa2 appeals get --id A
sa2 appeals preview --id A --amount 50
sa2 appeals approve --id A --amount 50 --out approve.plan
sa2 appeals reject --id A --reason "原账款正确" --out reject.plan
sa2 appeals reopen --id A --out reopen.plan
sa2 appeals reprocess --id A --decision approve --amount 30 --out review.plan
```

申诉列表中 `settlementLocked=true` 表示该导师当月已确认或已支付，不能处理或重审。遇到 APPEAL_ALREADY_SETTLED 时请先核对结算状态。财务撤回未支付结算的导师确认后，可在「待导师确认」期间重新预览并处理申诉。

批准金额为 USD 调整差额。展示调整前后金额及权益、通知影响。重开可能冲销账款，已结算不能重开。获得明确同意后，15 分钟内用同一命令路径加 `--plan FILE --confirm` 提交。STALE_FINANCIAL_PLAN 需重新预览授权。遇到 APPEAL_REPROCESS_INCOMPLETE 或 FINANCIAL_OUTCOME_UNKNOWN 先回查；已重开的待处理申诉只重新预览批准或驳回，禁止自动重复重开。
