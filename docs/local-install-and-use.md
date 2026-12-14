# 在本地项目安装和使用 sa2-cli

本文以 GitHub 正式版 `v0.1.1` 和本地 `sa2-api` 的 `8080` 端口为例。CLI、API 和 Agent 是三个部分：API 提供业务接口，CLI 调用接口，Agent 可通过技能理解并调用 CLI。

## 1. 在项目中安装 CLI

在要使用 CLI 的项目根目录执行：

```sh
npm install --save-dev https://github.com/victorx98/sa2-cli/archive/refs/tags/v0.1.1.tar.gz
npx sa2 --version
```

预期版本为 `v0.1.1`。此安装方式从公开 GitHub tag 获取 npm 包装层，并从同版本 GitHub Release 下载对应系统的可执行文件；无需 npmjs.com 账号。安装脚本会将缺少的 SA2 skills 复制到当前项目的 `.agents/skills`，已有同名技能保持原样。发行页提供 macOS Intel、macOS Apple Silicon、Linux x64 和 Windows x64 的归档及校验和。

## 2. 启动和登录：本地 8080 与默认线上环境

**本地 8080：终端 A 手动启动 API。**在 `sa2-api/.env` 中确认 `PORT=8080`，然后执行：

```sh
cd /Users/tiny/Desktop/sa2/sa2-api
npm run start:dev
```

等待日志出现 `Application is running on: http://localhost:8080`。CLI 不负责启动 API；运行 CLI 的终端和 API 终端都应保持可用。

**本地 8080：终端 B 在已安装 CLI 的项目目录登录并使用。**

```sh
curl -i http://localhost:8080/api/docs-json
npx sa2 --api-url http://localhost:8080 login --email '你的邮箱'
npx sa2 --api-url http://localhost:8080 whoami
```

**默认线上环境：无需在本机启动 API。**在已安装 CLI 的项目目录直接运行：

```sh
npx sa2 login --email '你的邮箱'
npx sa2 whoami
```

登录时在终端的隐藏输入提示中输入密码，不要把密码直接写进命令或聊天。本地连接的 `--api-url` 是全局参数，必须放在 `login`、`whoami` 等子命令之前；URL 只填写服务根地址，不加 `/api`。后续业务命令也使用同一个 `--api-url`。默认线上地址为 `https://sa2.mentorx.org`，CLI 按 API 地址隔离登录会话。

如果本地 `curl` 连接失败，说明 8080 尚未监听或 API 实际运行在其他端口。若能连通但登录仍失败，请查看 API 终端日志；文档接口可用并不保证登录所需的数据库连接可用。

`--dev` 固定连接 `http://localhost:8094`，不适用于 8080，也不能与 `--api-url` 同时使用。

## 3. 查询命令和执行操作

帮助、命令结构和技能说明可离线查看：

```sh
npx sa2 --help
npx sa2 schema
npx sa2 skills list
npx sa2 skills read sa2-shared
```

例如查询导师模块的命令结构：

```sh
npx sa2 schema mentors
npx sa2 --api-url http://localhost:8080 mentors --help
```

以 `sa2 schema` 或具体命令的 `--help` 显示的参数为准。业务写操作先读取现值并预览实际变更，再按当前项目的确认规则提交。

## 4. 让 Agent 通过对话使用 CLI

CLI 本身不是聊天程序。项目内安装时，SA2 skills 已自动复制到 `.agents/skills`。如需安装到其他目录，可运行：

```sh
npx sa2-skills install --target .agents/skills
```

如目标目录已有同名技能，手动安装命令会停止；确认要替换后才加 `--force`。让 Agent 加载项目技能后，可以直接说：“使用本地 `http://localhost:8080` 的 SA2，先查询我当前的身份”，或提出具体业务查询。全局安装或使用 `--ignore-scripts` 时不会自动复制技能。有关通用操作规则，先读 [sa2-shared](../skills/sa2-shared/SKILL.md)。

## 常见问题

| 现象 | 检查方法 |
| --- | --- |
| `API_UNAVAILABLE` | 先请求 `http://localhost:8080/api/docs-json`；连接失败时检查 API 是否启动和实际监听端口。若接口可达，查看 API 日志中的 `/api/auth/login` 错误及数据库连接。 |
| `LOGIN_REQUIRED` | 对当前 `--api-url` 重新登录；不同 API 地址的会话互不通用。 |
| `AUTH_REJECTED` | 核对邮箱、隐藏输入的密码和目标 API 环境。 |
| Agent 找不到 SA2 技能 | 检查 `.agents/skills` 是否已安装，并按所用 Agent 的规则重新加载项目技能。 |

更多安装、配置和发行信息见仓库 [README](../README.md)。
