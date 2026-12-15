# SA2 CLI v0.1.5

导师详情已纳入离线权限目录。用 `sa2 schema MentorProfileController_getProfile --role Counselor` 查看邮箱、内部备注和服务评分的可见性。

macOS 主动登录会为当前安装的可执行文件保存独立钥匙串会话，并验证后台能重新读取。旧条目的信任列表无需手动修改。更换未正式签名的二进制后，可能需要重新登录一次。

macOS 和 Linux 安装器现在会同时提供 `sa2` 与 `sa2-cli` 两个命令名，运行同一个版本。npm 包也增加 `sa2-cli` 命令入口。可以在项目目录运行 `sa2-cli config create-app --save --auth email` 或 `--auth feishu` 完成登录和 Skills 初始化。

`create-app` 是 SA2 项目初始化入口，不会创建飞书开放平台应用。

CLI 的部分业务命令可能领先于 `https://sa2.mentorx.org` 当前部署的 API；可用 `--api-url` 连接兼容的部署。
