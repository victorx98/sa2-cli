# 学生飞书群与 Mira 推送

学生的飞书群绑定到 SA 后，Mira 机器人会往群里推送这个学生的月报、海投周报和内推汇总。一个学生可以绑多个群，其中一个是**默认群**，推送都发到默认群。只有顾问、代投老师和管理员能操作。

```sh
sa2 students feishu list --student-id STUDENT_ID
```

`list` 返回已绑定的群，默认群排在最前。每条的 `id` 是**绑定 ID**（SA 里的记录），`chatId` 是飞书群 ID（`oc_` 开头），两者不要混用。

## 绑定群

1. Mira 机器人必须已经在群里，否则找不到也绑不上。请用户先在飞书里把 Mira 拉进群。
2. 找群：`sa2 students feishu candidates --student-id STUDENT_ID --keyword '群名'`。`--keyword` 可以是群名，也可以是用户粘贴的群 ID（`oc_` 开头）。有多个结果时请用户选。
3. 选学生本人：`sa2 students feishu members --student-id STUDENT_ID --chat-id oc_example`，列出群成员，请用户指认哪位是学生。推送时会 @ 这个人。
4. 按 `schema --operation bind` 写 JSON：`{"chatId": "oc_…", "studentOpenId": "ou_…"}`，运行 `students feishu bind --student-id STUDENT_ID --input FILE` 预览，用户同意后加 `--confirm`。

学生的第一个群自动成为默认群。一个群只能绑一个学生，已绑给别人的群会返回 `FEISHU_CHAT_BOUND_TO_OTHER_STUDENT`。

## 修改和解绑

- 改 @ 的学生或设为默认群：按 `schema --operation update` 写 JSON（`studentOpenId`，或 `{"isDefault": true}`），运行 `students feishu update --student-id STUDENT_ID --binding-id ID --input FILE`。
- 解绑：`sa2 students feishu unbind --student-id STUDENT_ID --binding-id ID`。解绑默认群后，剩下的第一个群自动成为默认群。
- 测试：`sa2 students feishu test-message --student-id STUDENT_ID --binding-id ID` 往群里发一张"Mira 已加入群聊"的卡片。

## 立即推送

**消息发进学生群后撤不回。** 每次推送都先预览，向用户说明发到哪个群（默认群的名称）、发什么，用户明确同意后再加 `--confirm`。不要为了"试一下"往学生群里发消息。

| 推送 | 命令 |
| --- | --- |
| 月报 | 先看内容：`sa2 students feishu monthly-report --student-id STUDENT_ID --period 2026-09`；再按 `schema --operation send-monthly-report` 写 JSON，运行 `students feishu send-monthly-report --student-id STUDENT_ID --input FILE` |
| 上周海投报告 | `sa2 students feishu send-application-digest --student-id STUDENT_ID` |
| 近 7 天内推汇总 | `sa2 students feishu send-referral-digest --student-id STUDENT_ID` |

月报推送的 JSON 字段都必填：

| 字段 | 内容 |
| --- | --- |
| `period` | 月份，如 `2026-09` |
| `language` | 整张卡片的语言：`zh` 或 `en` |
| `greeting` | @ 学生之后的开场白 |
| `stageReminder` | 当季提醒，显示在框里；不需要时填空字符串 |
| `focus` | 学生接下来要关注的事；不需要时填空字符串 |

`send-monthly-report` 的预览会附上这个月的月报卡片内容（`current`）。同一个月再推一次时，群里的旧卡片会被标记为已替代（结果里 `replacedPrevious: true`），旧消息不会删除。开场白、提醒和关注点可以先起草，但要请用户确认措辞后再发。月报本身还没生成或没通过时，用 `sa2-manage-monthly-report` 处理。
