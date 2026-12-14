# SA2 CLI v0.1.3-rc.2

macOS 本机终端主动登录时可接受钥匙串授权。钥匙串错误返回操作和 OSStatus。新增 `sa2 students count`，统计 SA 合同数据中的去重学生数。

新增 macOS 和 Linux 一条命令安装入口。安装器会识别平台，下载 GitHub Release 归档并校验 SHA-256。

新增 `sa2 config create-app --save`：通过飞书登录 SA2，将会话保存到系统凭证库，并把内置 Skills 安装到当前项目的 `.agents/skills`。已有同名 Skills 保持原样。此命令不会创建飞书开放平台应用。

npm 项目安装方式继续可用，打包时不再包含本机下载的二进制文件。

CLI 的部分业务命令可能领先于 `https://sa2.mentorx.org` 当前部署的 API；可用 `--api-url` 连接兼容的部署。
