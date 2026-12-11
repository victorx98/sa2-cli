---
name: sa2-gap-analysis
description: 使用 SuperAcademy sa2 CLI 按顾问和管理员权限查询 GAP 记录、维护评估及源报告、发布和导出报告、维护及批量生成 GAP 模板。
---

# GAP 分析

使用当前授权环境和已登录的顾问或管理员身份。GAP 课次由一对一预约流程建立，记录 ID 从 GAP 记录列表取得。角色权限、页面和 API 的对应关系见[业务流程](references/workflows.md)。

## 查询与评估

```sh
sa2 gap records list --student-id "$STUDENT_ID" --page 1 --page-size 20
sa2 gap records get --record-id ID
sa2 gap schema --operation "eval job-titles"
sa2 gap eval job-titles --record-id ID --draft-version 0 --input job-titles.json
sa2 gap eval translate --input translation.json
sa2 gap eval patch-section --record-id ID --draft-version 0 --input section.json
sa2 gap eval set-step --record-id ID --draft-version 0 --step 3
sa2 gap eval submit --record-id ID --draft-version 0
```

示例中的草稿版本 `0` 需替换为详情返回的 `draftResetVersion`，旧记录缺少该字段时用 `0`。顾问可以保存评估步骤，纯管理员可以查看评估。写入命令先返回预览，核对目标及拟提交的内容后，再用相同参数加 `--confirm`。翻译返回待保存的条目，可用评估分区命令保存。遇到 `GAP_DRAFT_RESET_STALE` 时重新读取，核对本次修改和当前草稿再提交。需要查找岗位 ID 时使用 `sa2 reference job-titles list`。

提交会锁定评估并生成报告。收到 `GAP_MENTOR_PREREQUISITES_INCOMPLETE` 时，按 `error.fields` 补齐评估。若错误带有 `assessmentSubmitted: true`，先查看记录和报告。若导出缺失或仍指向旧版本，顾问使用 `sa2 gap eval generate-report --record-id ID` 预览恢复操作。

## 源报告与 AI 预填

```sh
sa2 gap source-report get --record-id ID
sa2 gap source-report download --record-id ID --out source.pdf
sa2 gap source-report upload --record-id ID --draft-version 0 --file source.pdf
sa2 gap source-report prefill-preview --record-id ID --draft-version 0 --locale zh
sa2 gap source-report prefill-apply --record-id ID --draft-version 0 --input reviewed-prefill.json
```

源报告可用 PDF 或 DOCX。上传会替换当前附件。预填输出包含候选值和证据，核对 `data.review` 后选定 `data.draft` 中要应用的内容。应用 JSON 包含 `sourceReportId`、`baseRevision`、`contextRevision` 和 `draft`。保留预览的标识和草稿版本。遇到 `GAP_PREFILL_STALE` 时重新预览。

## 报告与模板

```sh
sa2 gap reports get --record-id ID --confirm
sa2 gap reports draft --record-id ID --confirm
sa2 gap reports save --record-id ID --input report-sections.json
sa2 gap reports submit --record-id ID
sa2 gap reports download --record-id ID --out gap-report.pdf
sa2 gap reports ai-status --record-id ID
sa2 gap templates list --status active --types technical_skills
sa2 gap templates create --input template.json
sa2 gap templates import --input template-import.json
sa2 gap templates generate categories
sa2 gap templates generate start --job-category-ids ID --idempotency-key gap-batch-example
sa2 gap templates generate status --batch-id ID
```

查看历史报告时可能补建发布快照，首次打开编辑草稿时可能创建草稿。这两项命令加 `--confirm` 才会请求报告。报告保存按所给分区替换，编辑某一分区前先读回该分区。提交会发布当前草稿，管理员还可使用 `sa2 gap reports publish --record-id ID`。发布后可回读最新版本。报告的 AI 命令返回请求是否受理，用 `ai-status` 跟踪。已上传的简历以 `resumes/gap-analysis/` 下的文件键和原文件名发起分析。

批量生成需要管理员权限。先查可选岗位分类，明确选择分类或全量生成。遇到 `OUTCOME_UNKNOWN`，先回读目标。批量生成可以用同一幂等键和原请求参数恢复批次 ID，再查询进度。文件下载写入新路径。
