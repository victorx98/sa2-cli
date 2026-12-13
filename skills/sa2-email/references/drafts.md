# 草稿

用 `sa2 email drafts list` 和 `sa2 email drafts get --id ID` 核对草稿。用 `sa2 email drafts save --input FILE --out PLAN` 预览。同邮箱、收件人和主题可能覆盖已有草稿，展示 before 与修改内容。编辑指定草稿用 `sa2 email drafts update --id ID --input FILE --out PLAN`。保存和发送分别确认。发送用 `sa2 email drafts send --id ID --out PLAN`，按写信要求完整展示，同意后用相同命令路径加 --plan PLAN --confirm 替换原参数。

草稿和已发列表中 --student-id 与 --account-id 只能选一个。遇到 EMAIL_HTML_DRAFT 时请顾问在网页编辑正文，避免收件人看到旧版 HTML。仅修改主题、附件等字段时省略 bodyText。
