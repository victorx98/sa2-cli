# 岗位归档（仅管理员）

过期且没人投递的推荐岗位会占用数据库空间。管理员按"岗位类别 + 过期周"把这些数据导出保存，再从数据库中删除。删除**不可恢复**，每一步都要管理员明确同意。

```sh
sa2 job-archive weeks
sa2 job-archive table-stats
sa2 job-archive download --id ID --part 1 --out part-1.csv.gz
```

1. `weeks` 列出可归档的类别和过期周，`table-stats` 列出占用最大的表。请管理员选定类别和周。
2. 按 `sa2 job-archive schema --operation export` 写 JSON（`category`、`weekStart`，周一的日期 YYYY-MM-DD），运行 `job-archive export --input FILE` 预览，经同意后加 `--confirm`。返回导出 ID 和分片数。
3. 用 `download` 逐个下载分片到新文件（gzip 压缩的 CSV），核对每个文件都已保存且大小不为 0。
4. 所有分片都保存好后，运行 `job-archive mark-saved --id ID` 预览，经同意后加 `--confirm`。
5. 运行 `job-archive delete --id ID` 预览，经同意后加 `--confirm`。每次只删除下一批，按返回结果重复执行，直到没有剩余；每一批都要重新确认，或由管理员明确授权连续执行到删完为止。

任何一步结果不明时，先停下来用 `weeks` 和 `table-stats` 核对，不要重复导出或删除。
