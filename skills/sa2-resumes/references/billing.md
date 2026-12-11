# 计费

给导师计费表示导师修改了这份简历：从学生合同里扣 1 次简历权益（Resume），并给导师记一笔文书修改应付。开始前按[查看简历库](library.md)确认学生和目标文件。

## 计费

1. 确认导师。优先从学生的长期导师中选：`sa2 students mentors list --student-id STUDENT_ID`。不在其中时按姓名查：`sa2 sessions find --kind mentor --text '导师姓名'`。同名或信息不足时请顾问确认，不能取第一条。
2. 确认合同。用 `sa2 contracts list --student-id STUDENT_ID` 列出学生合同，权益从哪份合同扣请顾问选定；不能默认用简历上传时的合同。
3. 预览：

   ```sh
   sa2 resumes bill --student-id STUDENT_ID --resume-id ID --contract-id ID --mentor-id ID --description '修改第二版' --out bill.plan
   ```

   `--description` 可选，最多 1000 字。预览返回合同编号和产品、导师、`balanceBefore`（总数、已用、预占、可用）和 `availableAfter`。
4. 向顾问展示表格：计费导师「无 → 导师名」、合同简历权益可用次数「当前 → 当前减 1」，并说明会给导师记一笔应付。顾问同意后提交：`sa2 resumes bill --plan bill.plan --confirm`。结果里的 `balanceAfter` 是提交后的余额。

不必先设为最终版；同一岗位下的多份简历可以分别计费。一份简历同一时间只能计费给一位导师。

## 取消计费

```sh
sa2 resumes cancel-bill --student-id STUDENT_ID --resume-id ID --description '导师未完成' --out cancel-bill.plan
```

取消计费会把 1 次简历权益退回计费时的合同，并作废导师那笔应付。预览返回 `refundContractId`、当前余额和 `refundQuantity`。导师应付已经结算时会被拒绝，交财务处理，不要反复重试。

## 隐含契约

- 余额不足返回 `INSUFFICIENT_BALANCE`。请顾问确认是否换一份合同，或先在合同里补权益（`sa2-contracts`），不要擅自调整权益。
- `MENTOR_DOC_EDITING_PRICE_NOT_ACTIVE` 表示导师没有有效的文书修改价格。停止并交导师管理负责人配置，不要换导师代替。
- 计费和取消计费会影响财务数据。每一笔都要单独取得顾问同意，不能用一次同意批量处理多份简历。
