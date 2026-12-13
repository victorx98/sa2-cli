# 附件

用 `sa2 email attachments list --id ID` 查附件。用户要求下载时用 `sa2 email attachments download --id ID --attachment-id ID --out FILE` 指定新的私有路径。不要执行文件。发件输入使用 attachments 数组，每项填写 path 指向用户选定的本地文件，单件最多 10 MiB，总计 25 MiB。确认前不上传。文件改变后重新预览。
