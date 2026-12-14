# SA2 CLI v0.1.3

macOS 本机终端主动登录时可接受钥匙串授权。钥匙串错误返回操作和 OSStatus。新增 `sa2 students count`，统计 SA 合同数据中的去重学生数。

修复 `sa2 config create-app --save` 在本地 HTTP API 地址（如 `http://localhost:8080`）下提前报错的问题。现在可用 `--auth email` 选择账号密码登录，或在 HTTPS 地址用 `--auth feishu` 选择飞书授权；省略 `--auth` 时，HTTPS 地址会提示选择。登录成功后保存会话，并把缺少的 Skills 安装到当前项目的 `.agents/skills`。

此命令不会创建飞书开放平台应用。安装方式和 `v0.1.2` 相同。

CLI 的部分业务命令可能领先于 `https://sa2.mentorx.org` 当前部署的 API；可用 `--api-url` 连接兼容的部署。
