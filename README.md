# sa2-cli

`sa2` 为 Agent 提供 SuperAcademy 的命令行入口。认证、授权和令牌轮换由 `sa2-api` 处理。

## 安装与运行

本地 API 的启动、8080 登录和 Agent 对话用法见[本地安装与使用指南](docs/local-install-and-use.md)。

### 安装并初始化新项目

**第一步：安装 CLI。**macOS（Intel 或 Apple Silicon）和 Linux x86-64 可用下面的命令。脚本会查找最新正式 GitHub Release，识别平台、校验 SHA-256，并将 `sa2` 和同版本别名 `sa2-cli` 安装到 `~/.local/bin`。更新时重跑同一命令即可。

```sh
curl -fsSL https://raw.githubusercontent.com/victorx98/sa2-cli/main/install | bash
```

如果访问 GitHub 需要本地 7897 HTTP 代理，改用下面这条命令，让脚本和发行包下载都走代理：

```sh
env HTTPS_PROXY=http://127.0.0.1:7897 HTTP_PROXY=http://127.0.0.1:7897 \
  bash -o pipefail -c 'curl -fsSL https://raw.githubusercontent.com/victorx98/sa2-cli/main/install | bash'
```

需要固定版本时，可用 `v0.1.4/install.sh`；它默认安装 `v0.1.4`，不会修改 shell 配置，支持用 `SA2_INSTALL_DIR` 指定安装目录。

Windows x64 不运行上面的 shell 安装脚本。在 PowerShell 中通过 npm 安装：

```powershell
npm install --global https://github.com/victorx98/sa2-cli/archive/refs/tags/v0.1.4.tar.gz
```

**第二步：确认运行的是新版本。**macOS/Linux 安装器会为后续启动的 zsh、bash 或 fish 配置 `PATH`。当前终端按所用 shell 运行对应命令；Windows 则使用 npm 的全局命令入口。如果系统中已有另一份 `sa2`，可用 `sa2-cli` 避免选到旧版本。

macOS/Linux 的 bash 或 zsh：

```sh
export PATH="$HOME/.local/bin:$PATH"
command -v sa2-cli
sa2-cli --version
```

macOS/Linux 的 fish：

```fish
fish_add_path --prepend $HOME/.local/bin
which sa2-cli
sa2-cli --version
```

Windows PowerShell：

```powershell
sa2-cli --version
# 如提示找不到命令，先在当前 PowerShell 会话加入 npm 全局目录：
$npmPrefix = npm prefix -g
$env:Path = "$npmPrefix;$env:Path"
sa2-cli --version
```

**第三步：进入要使用 SA2 的项目目录。**已有项目直接 `cd` 到其根目录；新项目可这样创建：

```sh
mkdir my-project
cd my-project
```

**第四步：选择一种登录方式，并安装项目 Skills。**以下三条命令只执行符合你目标环境和登录方式的一条。邮箱登录会提示输入邮箱和密码，密码输入不会显示；飞书登录会打开授权页面。

```sh
# 线上 HTTPS：飞书登录
sa2-cli --api-url https://sa2.mentorx.org config create-app --save --auth feishu

# 线上 HTTPS：邮箱和密码登录
sa2-cli --api-url https://sa2.mentorx.org config create-app --save --auth email

# 本地 8080：邮箱和密码登录（本地 HTTP 不支持飞书登录）
sa2-cli --api-url http://localhost:8080 config create-app --save --auth email
```

**第五步：验证。**`whoami` 只运行与第四步相同 API 地址的那一条；`ls` 会列出已安装到项目中的 Skills。

```sh
# 第四步使用线上 HTTPS 时
sa2-cli --api-url https://sa2.mentorx.org whoami
```

```sh
# 第四步使用本地 8080 时
sa2-cli --api-url http://localhost:8080 whoami
```

```sh
ls .agents/skills
```

项目内仍可通过公开 GitHub tag 安装 npm 包装层，无需在 npmjs.com 发布。npm 安装脚本会从同一 tag 的 Release 下载平台二进制并核对 SHA-256，并将缺少的 Skills 安装到当前项目的 `.agents/skills`。已有同名 Skills 不会被覆盖。直接安装可执行文件不会自动复制 Skills；可在项目目录运行 `sa2 config create-app --save` 完成登录和 Skills 初始化。

```sh
npm install --save-dev https://github.com/victorx98/sa2-cli/archive/refs/tags/v0.1.4.tar.gz
npm exec -- sa2 --help
# npx sa2 --api-url http://localhost:8080 login --email '你的邮箱'
```

项目内安装后，从项目目录用 `npm exec -- sa2` 运行。全局安装可以让你在任意目录直接运行 `sa2`。

```sh
npm install --global https://github.com/victorx98/sa2-cli/archive/refs/tags/v0.1.4.tar.gz
sa2 --help
```

全局安装由 npm 创建命令入口。若终端找不到 `sa2`，用 `npm prefix -g` 查看 npm 的全局安装前缀。macOS 和 Linux 将该前缀下的 `bin` 加入 `PATH`，Windows 将前缀目录本身加入 `PATH`。

也可从发行页下载对应 macOS、Windows 或 Linux 的归档，核对 `checksums.txt` 后解压。源码构建使用 `go.mod` 指定的 Go 版本。在 macOS 上使用原生构建环境和 `CGO_ENABLED=1`，链接系统 Security framework。

发行归档支持 Linux、Windows 的 amd64（x86-64），以及 macOS 的 amd64 和 arm64（Apple Silicon）。

```sh
go build -trimpath -o sa2 ./cmd/sa2
./sa2 --help
```

Windows 源码构建使用 `go build -trimpath -o sa2.exe ./cmd/sa2`。

如果下载的发行归档附带安装脚本，核对 `checksums.txt` 后解压。Linux 和 macOS 运行 `sh install.sh`，Windows PowerShell 运行 `.\install.ps1`。归档内的脚本默认同步内置技能到 `~/.agents/skills`，保留已有同名技能。只安装 CLI 可加 `--no-skills`。

## API 地址配置

普通命令默认通过生产站点 `https://sa2.mentorx.org` 的反向代理访问 `/api/...`。首次运行普通命令时，CLI 会在当前用户的配置目录下创建 `sa2-cli/config.json`，之后可编辑该文件修改默认 API 地址。

| 系统 | 用户配置目录 |
| --- | --- |
| Linux | 设置了 `XDG_CONFIG_HOME` 时使用该目录，否则使用用户主目录下的 `.config` |
| macOS | 用户主目录下的 `Library/Application Support` |
| Windows | `%APPDATA%` |

```json
{
  "SA2_API_URL": "https://sa2.mentorx.org"
}
```

优先级从高到低为 `--api-url`、`SA2_API_URL` 环境变量、配置文件。指定 `--api-url` 时跳过配置文件。查看帮助或版本也无需读取配置。HTTP 只允许 `localhost` 或环回 IP，其他地址使用 HTTPS。地址可含端口，省略账号凭据、路径、查询和片段。

本地开发时将全局选项 `--dev` 放在子命令前，例如 `sa2 --dev whoami`。它直连 `http://localhost:8094` 的 sa2-api，跳过 `SA2_API_URL` 和用户配置文件。`--dev` 与 `--api-url` 互斥。登录和后续命令使用相同的地址，凭据按地址隔离。

## 命令示例

### 通过 Agent 登录

安装技能后，刷新宿主的技能列表或新开会话。对 Agent 说“帮我登录 SA”即可请求飞书扫码。指定邮箱时，Agent 会保留邮箱并引导你通过隐藏输入提供密码。宿主支持安全输入通道且已提供完整凭据时，可直接使用邮箱密码登录。请勿在聊天中粘贴密码。说“查看当前 SA 账号”或“退出 SA 登录”可以查询身份或退出。

### 邮箱登录

```sh
sa2 login --email 'you@example.com'
```

密码在终端提示时输入，输入内容会隐藏。自动化可从宿主秘密管理器提供的文件读取密码，`SA2_PASSWORD_FILE` 填写该文件的路径。

```sh
sa2 login --email 'you@example.com' --password-stdin < "$SA2_PASSWORD_FILE"
```

### 飞书授权及扫码登录

```sh
sa2 login --feishu
```

本机 Agent 可以用 `sa2 login --feishu --open-browser`。该选项会在没有交互终端时打开默认浏览器，临时链接也不会出现在命令输出中。Linux 需要图形桌面和 `xdg-open`。启动失败时返回 `BROWSER_UNAVAILABLE`。

在新项目根目录，可用一条命令登录、保存 SA2 会话，并把内置 Skills 安装到 `.agents/skills`。本地 8080 使用账号密码：

```sh
sa2 --api-url http://localhost:8080 config create-app --save --auth email
```

线上 HTTPS 可选择飞书或账号密码：

```sh
sa2 --api-url https://sa2.mentorx.org config create-app --save --auth feishu
sa2 --api-url https://sa2.mentorx.org config create-app --save --auth email
```

省略 `--auth` 时，HTTPS 地址会提示选择登录方式，本地环回 HTTP 地址会直接提示输入 SA2 邮箱和密码。此命令不会在飞书开放平台创建新应用；`create-app` 是便于记忆的项目初始化入口。已有同名 Skill 不会被覆盖。SA2 会话仍保存在系统凭证库中；如果凭证库不可用，该命令也会失败。

飞书登录需要 HTTPS。CLI 打开同一域名上由 sa2-ui 提供的 `/auth/cli` 扫码页，收到授权码后向 sa2-api 的 `/api/auth/feishu/login` 换取会话。也可以在运行 CLI 的电脑上手动打开终端显示的链接。链接五分钟内有效，按 Ctrl+C 可取消。飞书登录沿用网页的员工账号检查。本地 HTTP 开发请使用 `sa2 --dev login --email EMAIL`。

macOS 上，主动登录会为当前安装的 `sa2` 保存独立钥匙串条目，并验证后台可以读取。出现系统授权提示时，在本机终端确认即可。更换尚未正式签名的二进制后，可能需要重新登录一次。

### 查看当前身份

```sh
sa2 whoami
```

CLI 复用仍有效的短期访问令牌，临近过期时再续期。`whoami` 返回用户 ID、邮箱和角色。续期结果不明时需要重新登录。

```json
{"data":{"id":"8b93fc3c-c385-43fd-bf90-bfe24a6c7faa","email":"you@example.com","roles":["student"]}}
```

### 查看我名下的学生

```sh
sa2 students list
sa2 students list --page 2 --page-size 50
```

使用当前登录账号及其顾问角色查询名下学生，管理员也使用个人范围。每次返回一页，默认第 1 页、每页 20 人，`--page-size` 支持 1–100。结果中的 `data.students` 包含学生 ID、中文名和英文名，分页信息位于 `data.total`、`data.page`、`data.pageSize` 和 `data.totalPages`。

### 查询、推荐及分配长期导师

```sh
sa2 students mentors list --student-id "$STUDENT_ID"
sa2 students mentors recommend --student-id "$STUDENT_ID" --page 1 --page-size 20
sa2 students mentors assign --student-id "$STUDENT_ID" --mentor-id "$MENTOR_ID"
sa2 students mentors assign --student-id "$STUDENT_ID" --mentor-id "$MENTOR_ID" --confirm
```

`list` 返回现有的导师关系。`recommend` 根据学生已保存的目标岗位匹配导师，沿用服务端的评分和价格档位排序。两者均通过 `data.mentors` 返回结果。

`assign` 先检查关系是否已存在，默认只返回预览。选定具体学生和导师后加 `--confirm` 创建长期关系。已存在的关联返回 `alreadyAssigned: true`。如遇 `MENTOR_ASSIGNMENT_OUTCOME_UNKNOWN`，先用 `list` 核对该导师是否已关联，再决定后续操作。

### 清除本地会话

```sh
sa2 logout
```

清除当前 API 地址对应的本地凭据。重复执行也会返回 `{"data":{"loggedOut":true}}`。

### 临时指定 API 地址

将示例域名替换成实际环境的 HTTPS 地址。同一环境的登录、身份查询和退出使用同一个地址。

```sh
sa2 login --feishu --api-url https://sa2-staging.example.com
sa2 whoami --api-url https://sa2-staging.example.com
sa2 logout --api-url https://sa2-staging.example.com
```

### 查看帮助和版本

```sh
sa2 --help
sa2 login --help
sa2 --version
```

业务命令的 stdout 是单行 JSON。成功读取 `data`，失败读取 `error.code` 和 `error.message`。退出码为 `0` 成功、`1` 运行失败、`2` 参数错误、`3` 认证被拒或需登录、`130` 取消。交互提示来自 stderr。

## 系统凭据库

| 系统 | 运行条件 |
| --- | --- |
| macOS | 当前用户的默认 Keychain 已解锁，且允许当前二进制访问其凭据项。 |
| Windows | 当前运行身份可访问 Credential Manager。通用凭据以本机范围持久化。 |
| Linux | 当前用户可访问已解锁的、持久加密的默认 Secret Service 集合。CLI 通过当前用户的 Unix session bus 连接。 |

刷新令牌和缓存的短期访问令牌只保存在系统凭据库。密码由 CLI 在进程内存中处理。应用状态目录只保存空锁文件。凭据库未配置、锁定或拒绝访问时，命令返回 `CREDENTIAL_STORE_UNAVAILABLE`。Linux SSH、容器和 CI 宿主需要预配独立 OS 账户、该账户的 Unix session bus 及持久加密的默认集合。通过 `DBUS_SESSION_BUS_ADDRESS` 指定非标准的 `unix:path=` 地址。

Go 版使用独立凭据命名空间。切换前在旧版对使用过的各 origin 执行 `logout`，再在 Go 版重新登录。回滚时用对应版本重新登录。

## Agent Skills

按业务安装下表中的目录，每个目录可以单独复制或链接到 Agent 宿主。使用与可执行文件相同版本的技能包。

npm 包包含完整 `skills/` 目录。项目内安装时自动把缺少的技能复制到 `.agents/skills`，保留已有同名技能。其他目标目录可用 `npx sa2-skills install --target <目录>` 手动安装；只有显式添加 `--force` 才会覆盖已有技能。全局安装或禁用 npm 安装脚本时不会自动复制技能。

| 业务 | 命令入口 | 技能 |
| --- | --- | --- |
| 登录与身份 | `login`、`whoami`、`logout` | [sa2-shared](skills/sa2-shared/SKILL.md) |
| 学生档案、服务记录、飞书群与长期导师 | `students`（含 `list`、`table`、`profile`、`records`、`offers`、`incentives`、`feishu`、`ai-profile`、`merge`）、`students mentors` | [sa2-student-records](skills/sa2-student-records/SKILL.md) |
| 导师资料、入驻与奖励 | `mentors` | [sa2-mentor-management](skills/sa2-mentor-management/SKILL.md) |
| 蔓藤人才档案 | `talents` | [sa2-talent-pool](skills/sa2-talent-pool/SKILL.md) |
| 一对一预约与跟进 | `sessions` | [sa2-sessions](skills/sa2-sessions/SKILL.md) |
| 班课运营 | `classes` | [sa2-classes](skills/sa2-classes/SKILL.md) |
| 顾问沟通课 | `comm-sessions` | [sa2-comm-sessions](skills/sa2-comm-sessions/SKILL.md) |
| 月报与里程碑 | `reports monthly` | [sa2-monthly-reports](skills/sa2-monthly-reports/SKILL.md) |
| GAP 记录、评估、报告与模板 | `gap` | [sa2-gap-analysis](skills/sa2-gap-analysis/SKILL.md) |
| 模拟面试与 AI 面试 | `interviews` | [sa2-mock-interviews](skills/sa2-mock-interviews/SKILL.md) |
| 文件上传与下载 | `files` | [sa2-files](skills/sa2-files/SKILL.md) |
| 顾问代投邮件 | `email` | [sa2-email](skills/sa2-email/SKILL.md) |
| 财务结算与计费异常 | `finance` | [sa2-finance](skills/sa2-finance/SKILL.md) |
| 导师申诉 | `appeals` | [sa2-appeals](skills/sa2-appeals/SKILL.md) |
| 基础数据与服务类型 | `reference`、`service-types` | [sa2-settings](skills/sa2-settings/SKILL.md) |
| 合同、学生权益与产品 SOP | `contracts`、`entitlements`、`products` | [sa2-contracts](skills/sa2-contracts/SKILL.md) |
| 岗位、投递、面试登记、内推、BD/保岗、代投与岗位归档 | `jobs`、`applications`、`interview-registrations`、`referrals`、`bd`、`proxy`、`job-archive` | [sa2-placement](skills/sa2-placement/SKILL.md) |
| 学生简历库 | `resumes` | [sa2-resumes](skills/sa2-resumes/SKILL.md) |
| 学生推荐信 | `recomm-letters` | [sa2-recomm-letters](skills/sa2-recomm-letters/SKILL.md) |
| 学生文件与服务文档 | `student-files` | [sa2-student-files](skills/sa2-student-files/SKILL.md) |
| 笔试题库 | `written-tests`（`folders`、`files`） | [sa2-written-tests](skills/sa2-written-tests/SKILL.md) |
| 面经资料库（只读，可生成面试准备包） | `interview-knowledge` | [sa2-interview-knowledge](skills/sa2-interview-knowledge/SKILL.md) |

`sa2 skills` 的六个子命令在终端默认显示文本，通过管道或重定向到文件时仍输出单行 JSON。脚本和 Agent 可在子命令后加 `--json` 固定格式，即使在伪终端中也能读取原有的 `data` 或 `error`。加 `--human` 可强制输出文本。两个选项互斥，退出码保持不变。

```sh
sa2 skills status                    # 终端显示状态表和汇总
sa2 skills status --json             # 始终输出 JSON
sa2 skills read sa2-shared --human > guide.md
```

已单独安装 CLI 时，使用以下离线命令管理当前用户的技能。安装后按宿主要求刷新技能列表或开启新会话。

```sh
sa2 skills install     # 安装或同步全部内置业务技能
sa2 skills status      # 只读，显示 CLI 版本、安装版本和各目录状态
sa2 skills update      # 与 install 相同，使用当前二进制内置版本
sa2 skills uninstall   # 仅卸载本工具管理且内容未改动的技能
```

每个受管目录用 `.sa2-cli.json` 记录版本与 SHA-256 摘要。同步会补齐缺失项（missing）、更新版本或内容过期项（outdated）、清理已下架项（retired），保留最新项（current）。手动新增、删除或修改文件的目录（modified）以及符号链接、无有效管理记录的目录（unmanaged）会跳过。请核对返回的状态，若要改为 CLI 管理，先将冲突目录备份并移出技能目录，再执行安装。旧版兼容名称不会重复安装。独立 ZIP 供需要手动部署的宿主使用。

可执行文件也内置了同版本的技能和命令说明，两者都离线运行，不需要登录。宿主不能安装技能目录时，Agent 可以直接读取。

```sh
sa2 skills list                                     # 列出技能及适用范围，先读 sa2-shared
sa2 skills read sa2-sessions references/errors.md   # 读取技能正文或引用文件
sa2 schema sessions plan create                     # 查看命令用法和提交方式（none、flag、plan）
```

既有安装可以继续使用原来的技能名称和目录。用 `sa2 --version` 或 `sa2 --help` 核对安装，用 `sa2 --dev whoami` 查看本地 API 会话的身份。

## 开发

命令注册、模块边界和迁移验收见[命令开发约定](docs/cli-conventions.md)。技能正文与兼容入口的维护方法见[技能维护说明](docs/skill-guide/README.md)。集成测试通过本地模拟 API 验证请求和输出。

```sh
go test ./...
go vet ./...
go run ./tools/contract -check
go run ./tools/skillcheck
```

Linux 原生凭据测试使用隔离的 D-Bus 和 GNOME Keyring。安装这两个测试依赖后，运行 `bash scripts/test-linux-keyring.sh`。CI 在 macOS 和 Windows 上也运行各自的原生凭据测试。

主分支 CI 默认校验仓库内的 OpenAPI 快照。可配置 `SA2_API_READ_TOKEN` 核对私有 API 仓库的固定提交。 [OpenAPI 契约与凭据配置](./contracts/README.md)

## 发布

PR 合并到 `main` 后，CI 会自动递增补丁版本，在四个平台运行测试并构建归档；全部通过后创建版本 tag 和 GitHub Release（含 `checksums.txt`）。发行 commit 只存在于版本 tag，不回写 `main`。交互式 CLI 距上次检查尝试满 30 分钟后，在下一次运行命令时检查最新稳定版；失败后最多重试三次，仍失败则等待 30 分钟。发现新版本时在终端错误输出中提示一次安装命令，检查失败不影响原命令。GitHub tag 安装不需要 npmjs.com 发布账号；npm registry 目前不自动发布。

### 手动发布备选流程

发布前从仓库根目录运行 `go run ./tools/contract -runtime https://sa2.mentorx.org`（本地改用 `http://localhost:8094`）。检查只读取公开的 `/api/docs-json`，逐项比较 CLI 使用的操作、参数与关联数据结构，同时报告全部缺失和差异。源码快照仍用 `go run ./tools/contract -check` 验证。

1. 确认目标提交的 CI 已通过，在预发布验证目标宿主的认证链路和峰值续期负载，再由维护者创建发行 tag。
2. 确认 `package.json` 的版本与 tag 去掉前缀 `v` 后一致。在 GitHub Actions 对该 tag 手动运行 `CLI checks`，通过后下载四个平台的 `sa2-*` 构建产物并将归档放入 `dist/`。也可在对应平台环境中检出同一 tag，从仓库根目录用 Bash 生成归档。

   ```bash
   set -e
   sa2_version=$(git describe --tags --exact-match)
   sa2_os=$(go env GOOS)
   sa2_arch=$(go env GOARCH)
   case "$sa2_os-$sa2_arch" in
     darwin-amd64|darwin-arm64|linux-amd64|windows-amd64) ;;
     *) exit 1 ;;
   esac
   sa2_binary=sa2
   sa2_cgo=0
   case "$sa2_os" in
     darwin) sa2_cgo=1 ;;
     windows) sa2_binary=sa2.exe ;;
     linux) ;;
     *) exit 1 ;;
   esac
   mkdir -p dist
   CGO_ENABLED="$sa2_cgo" go build -trimpath -ldflags "-X main.version=$sa2_version" -o "dist/$sa2_binary" ./cmd/sa2
   test "$(./dist/"$sa2_binary" --version | tr -d '\r')" = "$sa2_version"
   ./dist/"$sa2_binary" --help
   SA2_VERSION="$sa2_version" SA2_PLATFORM="$sa2_os-$sa2_arch" sh scripts/package.sh
   ```

3. 将四个归档汇总到同一 tag 的 `dist/`，从仓库根目录生成 Skill 归档和校验和。

   ```bash
   set -e
   sa2_version=$(git describe --tags --exact-match)
   go run ./tools/skillcheck
   git archive --format=zip --output=dist/agent-cli-usage.zip HEAD:skills -- '*/SKILL.md' '*/references/*' '*/agents/*'
   for skill in sa2-shared sa2-sessions sa2-monthly-reports sa2-files sa2-mock-interviews sa2-settings sa2-contracts sa2-gap-analysis sa2-book-session sa2-manage-session; do
     unzip -p dist/agent-cli-usage.zip "$skill/SKILL.md" | cmp - <(git show "HEAD:skills/$skill/SKILL.md")
   done
   cd dist
   sha256sum "sa2_${sa2_version}_"{linux-amd64,darwin-amd64,darwin-arm64,windows-amd64}.tar.gz agent-cli-usage.zip > checksums.txt
   ```

   macOS 可将 `sha256sum` 替换为 `shasum -a 256`。在 GitHub Releases 手动选择该 tag，上传四个二进制归档、`agent-cli-usage.zip` 和 `checksums.txt`，核对附件后发布。若还要发布 npm registry，先确认 `@mentorx` scope 的发布权限，再运行 `npm publish --access public`。

## 一对一约课

使用 `sa2 sessions --help` 查看参数。登录、预览和确认使用同一个 API 地址。生产环境默认访问 `https://sa2.mentorx.org`，由 nginx 将 `/api` 转发到 sa2-api。

本地 API 按监听端口确定预约地址，开发环境的 `.env` 无需配置 `SESSION_BOOKING_ORIGIN`。工作区使用 8094 端口，登录和预约时都加 `--dev`。如果 API 使用其他端口，例如 8080，则两步都使用 `sa2 --api-url http://localhost:8080`。以下示例中的大写 ID 为占位符。

```sh
sa2 sessions find --kind student --text '学生姓名'
sa2 sessions find --kind mentor --text '导师姓名'
sa2 sessions options --student-id S --mentor-id M --contract-id C
sa2 sessions slots --student-id S --mentor-id M --from 2026-12-01 --to 2026-12-08 --timezone America/New_York --duration 90
sa2 sessions plan create --student-id S --mentor-id M --contract-id C --type-id T --entitlement External --start 2026-12-02T09:00:00-05:00 --timezone America/New_York --duration 90 --title '简历辅导' --out booking.plan
sa2 sessions create --plan booking.plan --confirm
sa2 sessions wait --request-id K --timeout 60s
```

每次预览须为 `--out` 指定新文件名。预览被阻止时命令以非零状态退出，并报告阻止原因。成功的预览返回权益来源、日历及会议影响。确认前核对时区、备注可见性和权益。改期和取消同样需要生成计划。计划文件仅当前系统用户可读，绑定账号、origin、请求标识及有效期。业务提交超时后用原 requestId 执行 `sa2 sessions operation`，外部结果需要人工核对时保留原标识。

Agent 指引见[一对一预约与跟进](skills/sa2-sessions/SKILL.md)。

## 月报查询与里程碑提取

需要具有学生查询、月报读取权限的登录账号。以下 ID 为占位符。

```sh
sa2 sessions find --kind student --text '学生姓名'
sa2 reports monthly get --student-id S --period 2026-11
sa2 reports monthly latest --student-id S --section milestones
sa2 reports monthly latest --student-id S --through 2026-11 --lookback 24 --section milestones
```

`latest` 从当前本地月份（或 `--through`）向前查找月份最近的已保存月报，默认含截止月回查 24 个月，可设为 1–120 个月；不按编辑时间排序，也不查询截止月份之后的月报。返回 `data.report` 和 `data.search`（from、through、checkedMonths）。`get` 返回 `data`。`--section milestones` 仅输出标识、月份、更新时间和里程碑数组。

未生成月份的默认模板不作为已有月报返回；指定月份或搜索范围内没有记录时返回 `REPORT_NOT_FOUND`。认证、权限或连接失败会立即停止，不作为无月报处理。读取命令不生成或刷新月报。单项更新见下文。

Agent 指引见 [月报查询](skills/sa2-monthly-reports/SKILL.md)。例如：“找到 francetest 学生本月及之前最近的已有月报，提取里程碑内容。”匹配多名学生时先确定目标。

### 精准更新单个里程碑

此功能需要目标环境部署单项 PATCH 接口。用 `schema` 查看随 CLI 打包的 OpenAPI 请求结构，无需登录：

```sh
sa2 reports monthly milestone schema
sa2 reports monthly get --student-id S --period 2026-06 --section milestones
sa2 reports monthly milestone update --student-id S --period 2026-06 --report-id R --key first_counselor_strategy_meeting --expected-updated-at 2026-08-05T23:18:49.843Z --notes-file notes.html
```

ID、key、时间为占位示例，必须使用 GET 返回的实际值。最后一条命令默认只读预览；在用户已授权具体变更后，原命令增加 `--confirm` 提交一次并回读核验。省略 `--status` 保留状态；省略备注选项保留备注；`--clear-notes` 明确清空，与 `--notes-file` 互斥。至少指定状态或备注。备注文件为 UTF-8 富文本 HTML（或不含标记的文本），上限 100000 个 UTF-16 单元；已有读取接口会修剪首尾空白。

状态只支持 `not_started`、`done`、`on_track`、`needs_attention`、`at_risk`、`critical`，不接受 `—`。“系统默认”等含糊指令需由用户明确。只按已有且唯一的 key 更新，不改名称、排序，不创建或删除里程碑，不替换整个数组。

版本或原数组在读取后有变化时返回 `STALE_REPORT`，需重新核对；不自动改版本重试。`MILESTONE_API_NOT_DEPLOYED` 表示需先部署 API，不回退旧 PUT。`UPDATE_OUTCOME_UNKNOWN` 表示可能已写入，先回读；`UPDATE_VERIFICATION_FAILED` 表示需要核对最终状态，不盲目重放。成功返回 `submitted=true`、`verified=true`、before/after 及回读版本。原网页整段 PUT 的并发行为未改变。

## 班课运营

```sh
sa2 classes list --name '求职训练营'
sa2 classes students candidates --class-id "$CLASS_ID" --scope mine
sa2 classes sessions list --class-id "$CLASS_ID"
sa2 classes sessions wait --id "$SESSION_ID" --timeout 60s
```

开班、成员维护、报名和新排课默认预览。改课和取消用 `--out` 保存预览，再用 `--plan` 和 `--confirm` 提交原预览。完整流程见[班课操作指引](skills/sa2-classes/SKILL.md)。

## 顾问沟通课

```sh
sa2 comm-sessions categories
sa2 comm-sessions list --student-id "$STUDENT_ID"
sa2 comm-sessions get --id "$SESSION_ID"
sa2 comm-sessions create --student-id "$STUDENT_ID" --title '顾问沟通' --start 2027-01-05T09:00:00+08:00 --timezone Asia/Shanghai
sa2 comm-sessions wait --id "$SESSION_ID" --timeout 60s
sa2 comm-sessions update --id "$SESSION_ID" --duration 30
sa2 comm-sessions cancel --id "$SESSION_ID" --reason '学生要求取消'
```

创建、编辑、取消默认输出预览，核对后用相同参数加 `--confirm` 提交。创建回执里的 `sessionId` 可直接用于等待建会。结果未知时按学生和时间或原 ID 回查。列表日期按 UTC 左闭右开。沟通课不扣合同权益。

## 代投邮件

顾问登录后用 `sa2 skills read sa2-email` 读取操作流程，`sa2 schema email` 列出本机命令和确认方式。默认使用名下学生视图。邮箱绑定及凭据维护请在网页完成。

```sh
sa2 email students
sa2 email inbox list --tab source --is-read false
sa2 email inbox get --id EMAIL_ID
sa2 email schema --operation reply
sa2 email reply --id EMAIL_ID --input reply.json --out reply.plan
```

回复输入至少提供 bodyText。完整展示预览并获得顾问对该封邮件的明确同意后才可执行 `sa2 email reply --plan reply.plan --confirm`。私有计划含邮件内容，15 分钟有效。提交异常先用 `sa2 email operations get --request-id REQUEST_ID` 核对原请求。用 `sa2 email sent get --id RECORD_ID` 确认实际状态。sending 表示已经入队。

## 财务结算与导师申诉

Admin、FinanceAdmin 使用 [finance](skills/sa2-finance/SKILL.md) 核对月度应付、查询服务明细、设置付款参数、标记已付和重试计费异常。仅输出脱敏 JSON。标记已付前须确认已完成实际付款。

仅 Admin、FinanceAdmin 可撤回「待支付」结算的导师确认。先核对预览中的月份、导师、结算 ID 和金额，取得明确同意后再确认。已支付不可撤回。撤回后回到「待导师确认」，顾问可继续或重新处理申诉，导师重新确认后才能支付。

Admin、MentorManager 可处理全部[申诉](skills/sa2-appeals/SKILL.md)，FinanceAdmin 可查看全部，Counselor 可处理本人负责的记录。批准金额为 USD 调整差额。CLI 不提供导师自助操作。

```sh
sa2 finance summary --month 2026-11
sa2 finance settlements ready --month 2026-11
sa2 finance settlements withdraw-confirmation --month 2026-11 --settlement-id S --out withdraw.plan
sa2 finance settlements withdraw-confirmation --plan withdraw.plan --confirm
sa2 appeals list --status PENDING
sa2 appeals preview --id A --amount 50
sa2 appeals approve --id A --amount 50 --out approve.plan
sa2 appeals approve --plan approve.plan --confirm
```

## 测试版本提示，是否在新版本发布之后旧版本有提示 测试v 0.1.11 to 0.1.12

写操作均须先预览，核对影响并取得授权后在 15 分钟内确认。批量付款可能部分成功，重审可能停在已重开状态，遇到未确认结果请先回查。
