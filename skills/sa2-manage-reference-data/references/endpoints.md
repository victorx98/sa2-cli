# 当前 sa2-api 基础数据接口

以 `/Users/tiny/Desktop/sa2/sa2-api/src/api/controllers/` 下的控制器为准。以下是 2026-12-07 的本地代码快照；调用前核对目标环境是否已部署这些接口。所有列出的接口需要 JWT。

| 资源 | 查询 | 新增 | 修改 | 删除 | 当前写接口角色限制 |
| --- | --- | --- | --- | --- | --- |
| 院校 `reference/colleges` | GET 列表、`:id` | POST | PATCH `:id` | DELETE `:id` | Admin、SysSettingMgr |
| 专业 `reference/majors` | GET 列表、`:id` | POST | PATCH `:id` | DELETE `:id` | Admin、SysSettingMgr |
| 专业大类 `reference/major-categories` | GET 列表、`:id` | POST | PATCH `:id` | DELETE `:id` | Admin |
| 旧学校 `reference/schools` | GET 列表 | — | — | — | — |
| 公司 `reference/companies` | GET 列表、`:id` | POST | PUT `:id` | DELETE `:id`、`batch` | Admin、SysSettingMgr |
| 行业 `reference/industries` | GET 列表 | POST | PATCH `:id` | DELETE `:id` | Admin、SysSettingMgr |
| 岗位类别 `reference/job-categories` | GET 列表、`:id` | POST | PATCH `:id` | DELETE `:id` | Admin、SysSettingMgr |
| 岗位名称 `reference/job-titles` | GET 列表、`:id` | POST | PATCH `:id` | DELETE `:id` | Admin、SysSettingMgr |
| 字典项 `dictionaries/:dictType` | GET、`:dictType/children`、`:dictType/items`、`:dictType/items/:id` | POST `:dictType/items` | PATCH `:dictType/items/:id` | DELETE `:dictType/items/:id` | Admin |
| 服务类型 `dictionaries/service-types` | GET、`service-types/all`、`service-types/:id` | POST `service-types` | PATCH `service-types/:id` | DELETE `service-types/:id` | Admin |

路径均以 `/api/` 开头。当前学校／院校维护使用 `reference/colleges`；数据库表 `reference.colleges` 有 `college_status`，DELETE 将其设为 `inactive` 并保留 `college_i18n`。公司的 DELETE 将 `status` 设为 `deleted`，其他可删除资源将状态设为 `inactive`。旧 `reference/schools` 只有查询接口，不对应可删除的学校主表。专业大类 DELETE 将 `status` 设为 `inactive` 并保留 i18n；字典项 DELETE 将 `is_active` 设为 `false`；服务类型 DELETE 将 `status` 设为 `INACTIVE`。这三个资源的写接口只允许 Admin。若以后出现无状态字段的可删除主表，业务接口须先检查其他引用，并在同一事务中删除对应 i18n 行和主记录。此表只描述本地代码；目标环境仍须以实际部署版本为准。
