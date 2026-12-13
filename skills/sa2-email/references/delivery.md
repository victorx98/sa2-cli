# 投递核对

用 `sa2 email sent get --id ID` 回读。sending 仅入队，scheduled 仅定时，sent 才可报告发送成功。failed 报告原因。调整时间用 `sa2 email schedule update --id ID --scheduled-send-at TIME --out PLAN`，取消用 schedule cancel 恢复草稿，立即发送用 schedule send-now。每次单独预览后确认。

delivery_unknown 先预览 `sa2 email delivery reconcile --id ID`，同意后加 --confirm。只有服务端允许且核对结果是 not_found 才能预览 `sa2 email delivery retry --id ID --acknowledge-duplicate-risk true --out PLAN`。提示可能重复送达，完整展示邮件并再次逐封确认。自定义邮箱不支持该重试。
