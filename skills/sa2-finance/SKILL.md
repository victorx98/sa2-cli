---
name: sa2-finance
description: 使用 SuperAcademy sa2 CLI 查财务结算、核对付款、设置汇率及扣除率、处理计费异常。
---

# 财务结算

先读 sa2-shared。仅 Admin、FinanceAdmin 使用。先确认月份，再用 `sa2 schema finance` 查看命令。仅提供脱敏数据。申诉见 sa2-appeals。

```sh
sa2 finance summary --month 2026-11
sa2 finance settlements waiting --month 2026-11
sa2 finance settlements details --month 2026-11 --mentor-id M
sa2 finance settlements ready --month 2026-11
sa2 finance settlements paid --month 2026-11
sa2 finance payment-params get --month 2026-11 --currency CNY
sa2 finance payment-params set --month 2026-11 --currency CNY --exchange-rate 7.2 --deduction-rate 0.05 --out rates.plan
sa2 finance settlements mark-paid --month 2026-11 --settlement-id S --out paid.plan
sa2 finance settlements batch-mark-paid --month 2026-11 --input batch.json --out batch.plan
sa2 finance billing-blocked list
sa2 finance billing-blocked retry --id B --out retry.plan
```

批量文件形如 `{"settlementIds":["S1","S2"]}`。核对每笔已实际支付的金额、币种、汇率、扣除率和时间。标记会记录付款并可能通知导师，不发起转账。重试可能创建应付账款。向用户展示预览并取得明确同意后，15 分钟内用同一命令路径加 `--plan FILE --confirm` 提交。STALE_FINANCIAL_PLAN 需重新预览授权。FINANCIAL_BATCH_INCOMPLETE 或 FINANCIAL_OUTCOME_UNKNOWN 时逐笔回查已付和待付或相关记录，禁止自动重试。
