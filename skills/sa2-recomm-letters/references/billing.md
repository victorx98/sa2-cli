# 推荐信计费

给导师计费表示导师写了这封推荐信：从学生合同里扣 1 次对应的推荐信权益（网申 `OnlineLetter` 或纸质 `PaperLetter`），并给导师记一笔推荐信应付。开始前按[查看与上传](letters.md)确认学生和目标推荐信。

## 计费

1. 确认导师。优先从学生的长期导师中选：`sa2 students mentors list --student-id STUDENT_ID`。不在其中时按姓名查：`sa2 sessions find --kind mentor --text '导师姓名'`。同名或信息不足时请顾问确认，不能取第一条。
2. 确认合同。用 `sa2 contracts list --student-id STUDENT_ID` 列出学生合同，次数从哪份合同扣请顾问选定。
3. 预览：

   ```sh
   sa2 recomm-letters bill --student-id STUDENT_ID --letter-id ID --contract-id ID --mentor-id ID --description '导师已完成' --out bill.plan
   ```

   `--description` 是备注，可选，最多 1000 字。预览返回合同编号和产品、导师、`balanceBefore`（总数、已用、预占、可用）和 `availableAfter`。
4. 向顾问展示表格：计费对象「无 → 导师名」、合同推荐信可用次数「当前 → 当前减 1」，并说明会给导师记一笔应付。顾问同意后提交：`sa2 recomm-letters bill --plan bill.plan --confirm`。结果里的 `balanceAfter` 是提交后的余额。

同一推荐信类型和套餐类型下，同一时间只能有一份计费，与网页一致。

## 取消计费

```sh
sa2 recomm-letters cancel-bill --student-id STUDENT_ID --letter-id ID --description '导师未完成' --out cancel-bill.plan
```

取消计费会把 1 次权益退回计费时的合同，并作废导师那笔应付。预览返回 `refundContract`、当前余额和退回后的 `availableAfter`。

## 隐含契约

- 导师必须有该推荐信类型（含套餐）的有效价格，否则返回 `RECOMM_LETTER_MENTOR_PRICE_NOT_CONFIGURED`，什么都不会写入。请顾问换一位有该价格的导师，或交导师管理负责人配置价格。
- 余额不足返回 `INSUFFICIENT_BALANCE`。请顾问确认是否换一份合同，或先在合同里补权益（`sa2-contracts`），不要擅自调整权益。
- 计费和取消计费都会把推荐信的备注换成本次的 `--description`，不填就清空原备注，包括从飞书迁来的历史记录。顾问想保留原备注时，把原文一并填进 `--description`。
- 计费和取消计费会影响财务数据。每一笔都要单独取得顾问同意，不能用一次同意批量处理多封推荐信。
