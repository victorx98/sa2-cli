# 找学生与我的学生多维表

## 名下学生列表

问「SA 里有多少个学生」时，运行 `sa2 students count`。结果是 SA 度量视图合同数据中的去重学生数，汇报时注明有合同的学生这一口径。无合同的学生不计入此数。接口访问权限由 SA 判断。

```sh
sa2 students list --page 1 --page-size 50
sa2 students table status-summary
```

`students list` 返回当前账号名下学生的姓名和学生 ID，按 `data.totalPages` 继续用 `--page` 查剩余页。`status-summary` 返回名下学生按学生状态的人数统计，可用 `--text` 按姓名过滤。

## 我的学生多维表

和网页「我的学生」是同一张表：**一行是一个合同**，同一个学生有几个合同就有几行。列包括学生信息、合同信息、服务人员、Offer、权益余量和投递数等。

```sh
sa2 students table fields
sa2 students table views
sa2 students table default-view
sa2 students table people-options --field counselor
sa2 students table query
```

- `fields` 列出所有列：`key` 是列名，`type` 是类型，`options` 是枚举列可选的值。写筛选条件前先查这里，不要猜列名。
- `views` 是当前账号保存的视图，`default-view` 是「全部」视图。视图的 `config` 里有列、筛选、排序和分组，可以原样用在查询里。
- `people-options --field 列名` 返回人员列（如 `counselor`、`daitou`、`bd`）可选的人，用来按人员筛选。
- `query` 不带 `--input` 时按默认条件返回第一页。

按条件查询时，按 `schema --operation query` 写 JSON，再运行 `students table query --input FILE`。常用字段：

| 字段 | 用法 |
| --- | --- |
| `search` | 按学生姓名、邮箱或合同编号搜索 |
| `filters` | 筛选条件数组，每条是 `{"field":"列名","operator":"…","value":…}`；`filterMatch` 为 `and`（全部满足，默认）或 `or` |
| `statuses` | 按学生状态快速筛选，等同于网页上的状态统计栏 |
| `sorts` | `[{"field":"列名","direction":"asc"}]` |
| `columns` | 只返回需要的列，**每次都要写**，否则一行会带回上百个字段 |
| `page`、`pageSize` | `pageSize` 只能是 20、50、100、200 |

示例：查顾问是自己的合同，按姓名排序，只要姓名、邮箱、合同编号和学生状态：

```json
{
  "filters": [{"field": "counselor", "operator": "in", "value": ["me"]}],
  "columns": ["studentName", "studentEmail", "contractNumber", "studentStatus"],
  "sorts": [{"field": "studentName", "direction": "asc"}],
  "pageSize": 50
}
```

`operator` 的取值：文本用 `contains`、`notContains`、`eq`、`neq`；枚举用 `in`、`notIn`；日期用 `before`、`after`、`onOrBefore`、`onOrAfter`、`between`（值是 `[开始, 结束]`）；数字用 `eq`、`gt`、`lt`；人员列用 `in`（任一）、`notIn`（都不是）、`contains`（全部包含）、`eq`（恰好是这些人），值是人员 ID 数组，`"me"` 表示当前账号；任何列都可用 `isEmpty`、`isNotEmpty`。枚举列的值以 `fields` 返回的 `options` 或查询结果里的实际值为准，不要自己翻译。学生状态是英文值（如 `In progress`、`At risk`、`On hold`、`Completed - placed`），完整取值看查询结果的 `statusCounts`；筛选和 `statuses` 用原值，向用户汇报时可以翻成中文。

结果的 `rows` 是行，`total` 是总数，`statusCounts` 是各学生状态的合同数。超过一页时按 `page` 继续查，向用户汇报时说明总数。

多维表的视图只读：保存、改名、删除视图和调整视图顺序请用户在网页上操作。
