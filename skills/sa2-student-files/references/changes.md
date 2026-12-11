# 上传与删除

开始前按[查看文件](files.md)确认学生、文件类型和合同。写操作的预览、同意和提交方式见技能入口。

## 上传

1. 用 `sa2 student-files types` 找到类型代码，请顾问确认类型；问不清楚时不要猜。
2. 类型 `perContract=true` 且学生有合同时，用 `sa2 contracts list --student-id STUDENT_ID` 列出合同，请顾问选定。
3. 预览：

   ```sh
   sa2 student-files upload --student-id STUDENT_ID --type transcript --contract-id ID --description '大三成绩单' --file transcript.pdf --out upload.plan
   ```

   学生级类型去掉 `--contract-id`。`--description` 是可选说明。只接受 `.pdf`、`.doc`、`.docx`、`.txt`、`.png`、`.jpg`、`.jpeg`，大小不超过该类型的上限。预览返回类型、是否对学生和导师可见、合同和文件信息。
4. 对学生可见的类型，提醒顾问学生会在自己的页面看到这份文件。顾问同意后提交：`sa2 student-files upload --plan upload.plan --confirm`。

上传结果不确定时，先 `list` 看有没有这份文件再决定。同一个计划在学生文件有变化后会返回 `STALE_STUDENT_FILE_PLAN`，防止重复上传。

上传“代投简历”（`proxy_resume`）时，服务端会用 AI 解析简历，需要多等一会儿。

## 删除

```sh
sa2 student-files delete --student-id STUDENT_ID --file-id ID --out delete.plan
```

删除后网页上也看不到这份文件。预览会返回文件名、类型和合同，向顾问逐项确认后再提交。代投问卷里与简历库重复的文件，用 `sa2-resumes` 的 `proxy discard-duplicate` 处理，不在这里删。
