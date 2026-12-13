# 分析

用 `sa2 email inbox list --tab ai_result --email-type interview_invitation` 查已分析的面邀。每日汇总同时检查 source 中未完成分析的邮件，笔试可能归入其他类型。核对原文，按截止时间排序并保留原时区，缺失或冲突时提示顾问。用 `sa2 email analysis get --id ID` 查看证据与建议。重新分析会重置原建议，预览 `sa2 email analysis run --id ID` 后取得同意再加 --confirm。用 `sa2 email analysis wait --id ID` 查询，超时不重发。
