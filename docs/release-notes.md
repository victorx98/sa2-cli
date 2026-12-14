# SA2 CLI v0.1.4

macOS 和 Linux 安装器现在会同时提供 `sa2` 与 `sa2-cli` 两个命令名，运行同一个版本。npm 包也增加 `sa2-cli` 命令入口。可以在项目目录运行 `sa2-cli config create-app --save --auth email` 或 `--auth feishu` 完成登录和 Skills 初始化。

`create-app` 是 SA2 项目初始化入口，不会创建飞书开放平台应用。

CLI 的部分业务命令可能领先于 `https://sa2.mentorx.org` 当前部署的 API；可用 `--api-url` 连接兼容的部署。
