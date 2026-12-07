---
name: sa2-manage-reference-data
description: 查询或维护 SuperAcademy 的院校、专业、专业大类、学校、公司、行业、岗位类别、岗位名称、字典项和服务类型。仅管理员或系统设置员可执行新增、修改、删除；其他角色只查询。
---

# SA2 基础数据管理

适用于用户要求查询或维护上述十类基础数据。当前用户的 `sa2-api/.env` 设置 `PORT=8080`，默认使用本地 API origin `http://localhost:8080`；仅当用户明确指定其他环境时才切换，不在本地不可用时自动回退到线上。先读 [接口能力清单](references/endpoints.md)，确认目标环境实际部署的接口、字段和权限；不要把名称相近的“院校”和“学校”当成同一资源。若本地端口配置变更，以当前 `.env` 和启动日志为准。

## 权限与操作

- 使用 `sa2 --api-url http://localhost:8080 reference --help` 查看命令。所有登录、查询和写入都指定同一个 origin；`--dev` 固定连接 `8094`，不适用于当前 `8080` 配置。若本地 API 不可达，报告服务未启动，不改用线上。
- 查询：`sa2 --api-url http://localhost:8080 reference RESOURCE list`；支持 ID 查询的资源用 `get --id ID`。院校、专业、学校、公司、行业、岗位类别、岗位名称的列表支持 `--search TEXT`；除学校外的这些资源支持 `--page N --page-size N`。字典加 `--dict-type TYPE`；字典及服务类型的 `list --all` 包含停用项。CLI 沿用该 origin 的登录会话，不导出凭据。
- 新增、修改、删除：先用 `sa2 --api-url http://localhost:8080 whoami` 确认当前身份包含 `Admin` 或 `SysSettingMgr`。其他角色一律只查询。用 `reference RESOURCE create --body-file PATH`、`update --id ID --body-file PATH`、`delete --id ID` 预览；字典加 `--dict-type TYPE`。CLI 不带 `--confirm` 时不写。取得针对该具体变更的用户授权后，用相同参数加 `--confirm` 提交。
- 写入前明确目标环境、资源、唯一标识、字段和预期变化，并读取现值。遵守目标仓库的数据库写入授权规则：用户没有针对本次具体写入明确授权时，先准备可审阅的变更，再请求授权。授权后只改指定字段，读回核对结果；删除先确认是否为软删除及关联影响。
- 使用 CLI 经过认证的业务 API。接口缺失、返回 403 或能力不明确时，不通过原始 SQL、其他接口或改代码绕过；说明缺口。CLI 的角色检查与后端权限共同限制写入。
- 查询返回必要的业务字段；不要输出令牌、连接串或无关个人信息。

若任务是开发缺失的管理接口或页面，按相应仓库规则实施代码变更，并在后端落实 `Admin` / `SysSettingMgr` 写权限；不能仅依靠本 skill 实现访问控制。
