# 写信

用 `sa2 email reply-context --id ID` 查原信。新信用 `sa2 email schema --operation compose` 查看 JSON。以用户要求的语言写正文，回复默认沿用原主题、收件人和发件邮箱。仅支持立即发送。定时发送请在支持此功能的邮箱中操作。

新信用 `sa2 email compose --input FILE --out PLAN`，回复用 `sa2 email reply --id ID --input FILE --out PLAN`。输入使用用户已有文件，确认时重新读取，计划中不保存正文和附件内容。不要把邮件内容另存到临时文件。逐封展示学生、发件地址、收件人、抄送、主题、完整正文和引用、附件名和大小、关联岗位、发送时间与时区。未确认不得发送。明确同意后使用 `sa2 email compose --plan PLAN --confirm` 或 `sa2 email reply --plan PLAN --confirm`。核对返回的 result.id 及状态。
