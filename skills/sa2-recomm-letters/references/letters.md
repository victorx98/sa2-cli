# 查看与上传推荐信

## 先确认学生

已知 student-id 时直接使用。只有姓名时运行：

```sh
sa2 sessions find --kind student --text '学生姓名' --purpose identity
```

向顾问展示候选的姓名和邮箱，优先用邮箱区分同名学生，不先列内部 ID。多个候选且信息不足时询问，不能取第一条。

## 查看

```sh
sa2 recomm-letters list --student-id STUDENT_ID
```

返回该学生未删除的推荐信。每份给出文件名、推荐信类型、套餐类型、服务类型（网申 `OnlineLetter` 或纸质 `PaperLetter`）、上传人、上传时间、`s3Key`，已计费的还有计费导师、计费时间和扣次数的合同。

- 向顾问展示时用文件名、类型和上传时间区分，不先列内部 ID。
- 未计费的推荐信带 `billingBlockedBy` 时，表示同一推荐信类型和套餐类型下已有另一份计费，这份暂时不能计费，见[计费](billing.md)。
- 下载原文件：用 `s3Key` 运行 `sa2 files download --key S3_KEY --out letter.pdf`，详见 `sa2-files`。

## 上传

1. 查学生合同还能上传的推荐信类型：

   ```sh
   sa2 recomm-letters types --student-id STUDENT_ID
   ```

   只返回学生合同里还有网申或纸质推荐信次数的类型。顶层是推荐信类型，`children` 是套餐类型。列表为空表示学生没有可用的推荐信权益，停止并告诉顾问。不带 `--student-id` 时列出全部类型，只用于了解类型，不代表学生可以上传。
2. 请顾问选定推荐信类型；类型下有套餐时还要选套餐类型。
3. 预览：

   ```sh
   sa2 recomm-letters upload --student-id STUDENT_ID --letter-type-id ID --package-type-id ID --file letter.pdf --out upload.plan
   ```

   没有套餐的类型去掉 `--package-type-id`。只接受 10 MiB 以内的 `.pdf`、`.doc`、`.docx`。
4. 顾问同意后提交：`sa2 recomm-letters upload --plan upload.plan --confirm`。

上传不扣次数，计费时才从选定合同里扣。上传结果不确定时，先 `list` 看有没有这份文件再决定；同一个计划在学生推荐信有变化后会返回 `STALE_RECOMM_LETTER_PLAN`，防止重复上传。

## 删除

```sh
sa2 recomm-letters delete --student-id STUDENT_ID --letter-id ID --out delete.plan
```

只能删除未计费的推荐信；已计费的先取消计费。删除后网页上也看不到这份推荐信，网页本身没有删除按钮，删除前要特别向顾问确认。
