# 当前 sa2-api 基础数据接口

以 `/Users/tiny/Desktop/sa2/sa2-api/src/api/controllers/` 下的控制器为准。以下是 2026-12-07 的本地代码快照；调用前核对目标环境是否已部署这些接口。所有列出的接口需要 JWT。

| 资源 | 查询 | 新增 | 修改 | 删除 | 当前写接口角色限制 |
| --- | --- | --- | --- | --- | --- |
| 院校 `reference/colleges` | GET 列表、`:id` | POST | PATCH `:id` | DELETE `:id` | Admin、SysSettingMgr |
| 专业 `reference/majors` | GET 列表、`:id` | POST | PATCH `:id` | DELETE `:id` | Admin、SysSettingMgr |
| 专业大类 `reference/major-categories` | GET 列表、`:id` | POST | PATCH `:id` | DELETE `:id`（停用） | Admin、SysSettingMgr |
| 学校 `reference/schools` | GET 列表、`:id` | POST | PATCH `:id` | DELETE `:id` | Admin、SysSettingMgr |
| 公司 `reference/companies` | GET 列表、`:id` | POST | PUT `:id` | DELETE `:id`、`batch` | Admin、SysSettingMgr |
| 行业 `reference/industries` | GET 列表 | POST | PATCH `:id` | DELETE `:id` | Admin、SysSettingMgr |
| 岗位类别 `reference/job-categories` | GET 列表、`:id` | POST | PATCH `:id` | DELETE `:id` | Admin、SysSettingMgr |
| 岗位名称 `reference/job-titles` | GET 列表、`:id` | POST | PATCH `:id` | DELETE `:id` | Admin、SysSettingMgr |
| 字典项 `dictionaries/:dictType` | GET；`:dictType/children`；`:dictType/items`（含停用项） | POST `:dictType/items` | PATCH `:dictType/items/:id` | DELETE `:dictType/items/:id`（停用） | Admin、SysSettingMgr |
| 服务类型 `dictionaries/service-types` | GET；`/all`（含停用项）；`/:id` | POST | PATCH `:id` | DELETE `:id`（停用） | Admin、SysSettingMgr |

路径均以 `/api/` 开头。学校的 DELETE 是物理删除，若存在外键引用会返回冲突。此表只描述本地代码；目标环境仍须以实际部署版本为准。
