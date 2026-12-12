# 简历文件操作

开始前按[查看简历库](library.md)确认学生和目标文件。写操作的预览、同意和提交方式见技能入口。

## 上传简历

1. 岗位用岗位库 ID。按名称查找：`sa2 reference job-titles list --search 'Data Analyst'`，找不到合适岗位时请顾问确认，不要自造名称，也不要换用相近岗位。
2. 合同用学生名下的合同：`sa2 contracts list --student-id STUDENT_ID`。学生有多份合同时请顾问选定。
3. 用途至少选一个，问清楚这份简历给海投、代投、内推还是 BD 用。
4. 预览：

   ```sh
   sa2 resumes upload --student-id STUDENT_ID --contract-id ID --market overseas --job-title-id ID --purposes mass,proxy --file resume.pdf --out upload.plan
   ```

   只接受 10 MiB 以内的 `.pdf`、`.doc`、`.docx`。预览返回学生、市场、岗位、合同、用途、文件名和大小；`addsTab=true` 表示该市场还没有这个岗位标签，提交时会一并创建。
5. 顾问同意后提交：`sa2 resumes upload --plan upload.plan --confirm`。提交前 CLI 会再核对本地文件，文件改过会返回 `STALE_RESUME_PLAN`。

上传时 CLI 会先暂存文件，再登记到简历库，两步共用同一个幂等键。同一个计划重复确认只会得到同一份简历，不会多传一份。

## 用途

```sh
sa2 resumes purposes --student-id STUDENT_ID --resume-id ID --add referral --remove mass --out purposes.plan
```

`--add` 和 `--remove` 至少给一个，可以各自写多个用途，用逗号分隔。预览的 `purposesAfter` 是改完后的用途。某个用途正担任最终版时，先取消该用途的最终版再去掉。

## 设为或取消最终版

```sh
sa2 resumes set-final --student-id STUDENT_ID --resume-id ID --purposes mass --out final.plan
sa2 resumes cancel-final --student-id STUDENT_ID --resume-id ID --purposes mass --out cancel.plan
```

- 只能对文件已有的用途设最终版；缺用途时先按上一节添加。
- 预览的 `replaces` 列出会让出用途的原最终版文件。表格里写明“海投最终版：旧文件 → 新文件”，请顾问确认。
- 取消最终版只取消列出的用途；文件没有任何最终版用途后，状态回到 `uploaded`。
- 标签带 `needsWeb=true` 时返回 `RESUME_NEEDS_WEB`，请顾问在网页上处理，不要尝试绕过。

## 换市场

```sh
sa2 resumes move --student-id STUDENT_ID --resume-id ID --market domestic --out move.plan
```

只适用于还不是最终版的上传文件，文件连同岗位一起换到另一个市场，目标市场没有该岗位标签时会自动创建。历史区的旧简历也用这条命令归到国内或国外；历史区里状态为最终版的旧文件会返回 `RESUME_NEEDS_WEB`。

## 删除

```sh
sa2 resumes delete --student-id STUDENT_ID --resume-id ID --out delete.plan
```

最终版和已计费的简历不能删：先取消最终版或取消计费。删除后文件从简历库消失，网页也看不到。

## 保存 ATS 分

```sh
sa2 resumes ats save --student-id STUDENT_ID --resume-id ID --out ats.plan
```

只能保存当前最终版文件的分数。提交时系统会重新打分再保存，覆盖这份简历原来保存的分数。预览的 `currentSaved` 是目前保存的分数，提交结果的 `saved` 是新分数。保存后，岗位标签的 `atsScore` 取当前最终版的最高分。
