---
name: sa2-manage-reference-data
description: 独立查询或维护 SuperAcademy 的院校、专业、行业、岗位等基础数据目录。人才档案填写时选取参考项使用 sa2-manage-talents；基础数据写入按接口角色限制。
---

<!-- Generated from sa2-settings. Update the business guide and run go run ./tools/skillcheck -sync-legacy. -->

# SA2 基础数据管理

适用于用户独立查询或维护上述基础数据目录。若任务是在蔓藤人才档案中选取院校、专业、行业或职位，使用 `sa2-manage-talents` 的人才选项搜索；只有该流程确实需要新增且人才接口不提供时，才按本 skill 的权限与二次确认流程调用 `reference` 新建。沿用用户指定的环境。同一任务的登录、查询、预览和确认使用同一 API origin。先读 [接口能力清单](references/endpoints.md)，确认目标环境实际部署的接口、字段和权限。当前学校／院校维护使用 `reference/colleges`；旧 `reference/schools` 仅用于查询。

## 权限与操作

专业大类、字典项和服务类型的新增、修改、删除只允许 `Admin`；删除分别将 `status` 设为 `inactive`、`is_active` 设为 `false`、`status` 设为 `INACTIVE`。这些资源使用现有的预览、变更表和二次确认流程。

`reference` 写操作的 CLI 预览返回 `table` 和 `changes`。确认前直接把 `table` 渲染为 Markdown 表格，显示「字段｜旧值｜新值」；不要把请求 JSON、字段清单或表单样式当作变更预览。若预览读取现值失败，不提交写入。只有用户看到表格并明确确认后，才用相同命令加 `--confirm`。

- 使用 `sa2 --dev reference --help` 查看命令。所有登录、查询和写入都指定同一个 origin；`--dev` 对应 `http://localhost:8094`，自定义地址使用 `--api-url ORIGIN`。若本地 API 不可达，报告服务未启动，不改用线上。
- 查询：`sa2 --dev reference RESOURCE list`；支持 ID 查询的资源用 `get --id ID`。院校、专业、学校、公司、行业、岗位类别、岗位名称的列表支持 `--search TEXT`；除学校外的这些资源支持 `--page N --page-size N`。字典加 `--dict-type TYPE`；字典及服务类型的 `list --all` 包含停用项。CLI 沿用该 origin 的登录会话，不导出凭据。
- 展示基础数据查询结果时使用 Markdown 表格，至少列出 `ID`、`中文名称`、`英文名称`；任一记录返回 `status` 时增加 `status` 列。中文和英文名称优先取各记录的 `nameZh`、`nameEn`，字典等结构不同的资源按实际响应字段对应；接口未返回或值为空时填“—”，不要把另一语言、通用 `name` 或启用标志推断为缺失的名称或 status。保留接口原始 status 值，不擅自翻译或合并状态。列表有分页信息时一并说明当前页和总数；只展示本次实际查询到的记录。
- 新增、修改、删除：先用 `sa2 --dev whoami` 确认当前身份包含 `Admin` 或 `SysSettingMgr`。其他角色一律只查询。用 `reference RESOURCE create --body-file PATH`、`update --id ID --body-file PATH`、`delete --id ID` 预览；字典加 `--dict-type TYPE`。CLI 不带 `--confirm` 时不写。在询问确认之前，展示目标环境、资源、唯一标识、删除影响及仅含变更字段的 Markdown 表格，列为「字段｜旧值｜新值」；新增的旧值写“无”，删除的新值写“无”。然后明确询问用户是否执行。必须等用户看到表格后再次明确确认，才用相同参数加 `--confirm` 提交；最初的增删改请求、笼统授权或沉默都不算二次确认。目标或内容变化时重新预览并再次确认。查询行业、学校等只读操作无需二次确认。
- 写入前明确目标环境、资源、唯一标识、字段和预期变化，并读取现值。确认后只改指定字段，读回核对结果；删除先确认是否为软删除及关联影响。
- 删除命令只传目标 `--id`，不传 `--body-file`，也不要求用户补中英文名称。名称只用于确认表格中识别目标；软删除时把实际状态字段的旧值和接口目标值（公司为 `deleted`，学院等为 `inactive`）列为变更，其他字段保持原值。若目标接口是物理删除，明确展示整条记录将被删除及关联影响。
- 删除前按目标环境实际表结构核对状态列。有状态列时按该接口的软删除语义展示状态变化；没有状态列时按物理删除展示整条记录及关联影响，不虚构状态字段。物理删除时先核对其他引用，并由业务接口在同一事务中删除对应 i18n 记录与主记录；任何一步失败都回滚，不留下孤立翻译。当前 `reference.colleges` 的状态列名为 `college_status`，接口返回字段名为 `status`；学院／学校／院校通过 `reference/colleges` 软删除，保留 `college_i18n`。对其他资源按各自表和接口核对，不仅凭列名 `status` 判断。
- 使用 CLI 经过认证的业务 API。接口缺失、返回 403 或能力不明确时，不通过原始 SQL、其他接口或改代码绕过；说明缺口。CLI 的角色检查与后端权限共同限制写入。
- 查询返回必要的业务字段；不要输出令牌、连接串或无关个人信息。

若任务是开发缺失的管理接口或页面，按相应仓库规则实施代码变更，并在后端落实 `Admin` / `SysSettingMgr` 写权限；不能仅依靠本 skill 实现访问控制。
