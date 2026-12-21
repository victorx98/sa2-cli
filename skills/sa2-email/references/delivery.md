# 投递核对

用 `sa2 email sent get --id ID` 回读。仅 sent 表示发送成功。failed 报告失败。sending 或 delivery_unknown 请先核对原邮箱的已发送记录，避免重复投递。按请求 ID 查询用 `sa2 email operations get --request-id ID`。CLI 不从本地记录重发或定时发送。
