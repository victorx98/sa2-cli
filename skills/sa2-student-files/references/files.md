# 查看学生文件

## 先确认学生

已知 student-id 时直接使用。只有姓名时运行：

```sh
sa2 sessions find --kind student --text '学生姓名' --purpose identity
```

向顾问展示候选的姓名和邮箱，优先用邮箱区分同名学生，不先列内部 ID。多个候选且信息不足时询问，不能取第一条。

## 查看

```sh
sa2 student-files list --student-id STUDENT_ID
```

返回学生名下所有未删除的文件，最新的在前。每份给出文件名、文件类型（`fileTypeCode` 和中英文名）、所属合同 `contractId`、说明、大小、上传人、上传时间和 `s3Key`。

- 只看某份合同的服务文档：加 `--contract-id ID`。结果包含这份合同的文件和不属于任何合同的学生级文件（如护照页、签证页），与网页合同页一致。
- 只看某一类：加 `--type transcript` 这样的类型代码。
- 向顾问展示时用文件名、类型和上传时间区分，不先列内部 ID。
- 下载原文件：用 `s3Key` 运行 `sa2 files download --key S3_KEY --out file.pdf`，详见 `sa2-files`。

## 文件类型

```sh
sa2 student-files types
```

列出全部启用的文件类型：代码、中英文名、大小上限 `maxSizeMb`、对学生和导师是否可见、`perContract`（是否按合同存）和 `uploadable`（CLI 能否上传）。

- `perContract=true` 的类型（成绩单、GAP 分析、Cover Letter、合同、实习证明等）上传时要选合同；学生没有合同时不选。
- 其他类型属于学生本人，上传时不能选合同。
- “简历定稿”（`final_resume`）和“推荐信”（`recommendation_letter`）是飞书迁来的存档，`uploadable=false`。新的定稿简历用 `sa2-resumes`，新的推荐信用 `sa2-recomm-letters`。
- 代投问卷里的简历（`proxy_resume`）要归入简历库时，用 `sa2-resumes` 的代投材料流程。
