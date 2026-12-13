# 收件箱

用 `sa2 email students` 查学生，`sa2 email accounts --search NAME` 查发件邮箱。用 `sa2 email inbox list --tab source --is-read false --page 1 --page-size 50` 查原始邮件。按需加 --student-id、--date-from、--date-to 或 --keyword。翻页直到覆盖总数，报告范围和未查完的部分。详情和会话用 `sa2 email inbox get --id ID` 和 `sa2 email inbox thread --id ID`，不改变已读。

用 `sa2 email sync start --student-id ID --scope all` 预览同步，同意后加 --confirm。用 `sa2 email sync wait --id ID` 等待 jobId。超时继续查原任务。

用 `sa2 email inbox set-read --id ID --value true` 设置已读。星标用 set-flag。先查 `sa2 email categories list --student-id ID` 再用 `sa2 email inbox categorize --ids ID --category-id ID`，null 移回未分类。上述写入同意后加 --confirm。软删除用 `sa2 email inbox delete --ids ID --out FILE` 固定逐封清单，同意后用同命令加 --plan FILE --confirm 替代原参数。禁止删除草稿或发件记录。
