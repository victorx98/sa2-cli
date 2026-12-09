---
name: sa2-manage-talents
description: 使用 SuperAcademy sa2 CLI 查询和维护蔓藤人才档案，并在填写档案时查找或补建院校、专业、行业、职位选项。独立维护基础数据目录使用 sa2-manage-reference-data。
---

<!-- Generated from sa2-talent-pool. Update the business guide and run go run ./tools/skillcheck -sync-legacy. -->

# 蔓藤人才库

沿用当前 SA2 身份和 API 环境；需要登录时使用 `agent-cli-usage`。运行 `sa2 talents --help` 核对本机版本。人才库接口仅对服务端授权角色开放，遇到 `FORBIDDEN` 时报告权限限制。

## 人才档案

- 列表与搜索：`sa2 talents list --keyword 王 --page 1 --page-size 20`，可加 `--status`。详情：`sa2 talents get --id ID`。重名时查看详情并确认 ID。
- 新建：`talents create --data talent.json`。更新基本信息、评估、合作、状态、联系记录分别用 `talents basic`、`talents assessment`、`talents cooperation`、`talents status`、`talents contacts`，并附 `--id ID --data FILE`。联系记录接口会替换整个记录列表，修改前先读取当前详情并保留仍需存在的记录。
- JSON 文件采用 API 对应 DTO 字段；只提交目标操作需要的字段。先读详情，确认归属与当前状态。

## 子记录

教育、工作经历、亮点、亲属、合作偏好分别使用前缀 `education`、`work`、`highlight`、`relative`、`preference`：

- 新增：`talents education-add --id ID --data FILE` 等。
- 修改：`talents education-update --id ID --item-id ID --data FILE` 等。
- 删除：`talents education-delete --id ID --item-id ID` 等。`--item-id` 是子记录 ID，先从人才详情中核对。

## LinkedIn 与档案选项

- 对已有档案预览补全：`talents linkedin-preview --id ID --data FILE`；对尚未保存的草稿预览：`talents linkedin-draft-preview --data FILE`。JSON 至少包含 `linkedinUrl`，草稿可附 `draft`。这两个命令仅返回建议，不写入人才档案；外部补全服务可能产生调用费用。
- 填写人才档案时先搜索已有选项，确认无匹配后才考虑新建。独立查询、改名或停用基础数据目录使用 `sa2-manage-reference-data`。人才专用写接口允许 `Admin` 或 `TalentAdmin`；`reference` 写入按其 `Admin` 或 `SysSettingMgr` 权限执行。两套专业和行业接口写入的是同一套参考数据，避免重复创建。
- 院校、专业：`sa2 talents colleges --text Harvard`、`sa2 talents majors --text Computer`。行业、职位类别、职位：`sa2 talents industries --text Technology`、`sa2 talents job-categories --text Engineering`、`sa2 talents job-titles --text Engineer`。已有 ID 可用 `--lookup-id ID` 核对。
- 人才表单无匹配选项时，新建专业用 `talents major-create --data FILE`，新建行业用 `talents industry-create --data FILE`。行业修改、软删除用 `talents industry-update --id ID --data FILE`、`talents industry-delete --id ID`。院校和职位类别／职位没有人才专用新建接口，需按 `sa2-manage-reference-data` 的 `reference colleges|job-categories|job-titles create` 和对应权限处理；权限不足时报告限制。

所有新增、修改、删除使用两步确认：第一次提供目标 ID、`--data FILE`（删除无需）及 `--out PLAN`，CLI 读取当前服务端值并返回 `table`、`changes`，生成仅限当前账号与 API 环境使用的私有计划文件。**确认前把 `table` 原样展示为「字段｜旧值｜新值」Markdown 表格**，并说明目标人才 ID、子记录 ID、API 环境及删除影响；不要只展示 JSON、字段名或笼统摘要。院校、专业、公司、行业、职位等选项 ID 在表中显示可查到的中文名、英文名及 ID；名称查询失败时预览会中止，不把裸 ID 当作可确认的名称。技术记录 ID 用于核对目标，不充当业务名称。新建逐字段显示旧值“无”，删除逐字段显示新值“无”，行业软删除显示状态变为 `inactive`。只有用户看过表格并明确确认这次具体变更后，才用同一动作和 ID 加 `--plan PLAN --confirm` 正式提交。提交前 CLI 再次核对旧值；若数据已变化，重新预览并重新确认。结果不明时先查询详情或列表核对，不直接重复提交。
