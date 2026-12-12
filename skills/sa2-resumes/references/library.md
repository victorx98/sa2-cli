# 查看简历库

## 先确认学生

已知 student-id 时直接使用。只有姓名时运行：

```sh
sa2 sessions find --kind student --text '学生姓名' --purpose identity
```

向顾问展示候选的姓名和邮箱，优先用邮箱区分同名学生，不先列内部 ID。多个候选且信息不足时询问，不能取第一条。零候选不代表学生不存在，报告后请顾问补充信息。

## 简历库怎么组织

- 每个学生的简历分国内（`domestic`）和国外（`overseas`）两个市场。每个市场下按岗位标签分组，岗位只能来自岗位库，不能自造名称。
- 每份简历可以有一个或多个用途：海投 `mass`、代投 `proxy`、内推 `referral`、BD `bd`。
- 同一市场、同一岗位标签下，每个用途最多一份最终版。设为最终版时，原来担任该用途的文件会自动让出这个用途。
- `history` 是没有归到市场的旧简历。要先换到国内或国外，才能设最终版或保存 ATS 分。
- 岗位标签上的 `atsScore` 是该标签当前最终版里已保存的最高 ATS 分；没有保存过就是空。

## 查看

```sh
sa2 resumes list --student-id STUDENT_ID
```

不带 `--market` 时同时返回国内、国外和历史三部分，以及当前账号的 `capabilities`。只看一个市场时加 `--market overseas`。

每个岗位标签给出 `jobTitleId`、中英文名、`groupVersion`、`atsScore` 和 `resumes`。每份简历给出 `id`、`fileName`、`status`（`uploaded` 或 `final`）、`purposes`、`finalPurposes`、上传人、合同、计费导师和计费时间，以及 `s3Key`。

- 向顾问展示时用文件名、上传时间和用途区分同名文件，不先列内部 ID。
- 标签带 `needsWeb=true` 表示里面有“历史最终版 · 待确认”的旧文件。这个标签的最终版只能在网页上确认，CLI 不处理；读取和下载不受影响。

其他只读命令：

- 读取解析后的简历文本：`sa2 resumes text --resume-id ID`。
- 下载原文件：用列表里的 `s3Key` 运行 `sa2 files download --key S3_KEY --out resume.pdf`，详见 `sa2-files`。
- 已移除或隐藏、可以用“添加岗位”恢复的标签：`sa2 resumes jobs hidden --student-id STUDENT_ID --market domestic`。
- 已保存的 ATS 分：`sa2 resumes ats get --resume-id ID`，没有保存过时 `saved` 为空。
- 现场打一次 ATS 分但不保存：`sa2 resumes ats check --resume-id ID`。会调用 AI，通常需要几秒，结果不写入系统。
- 代投问卷里还没归入简历库的简历：`sa2 resumes proxy list --student-id STUDENT_ID`。

## 隐含契约

- CLI 的学生档案不显示简历 ATS 分；需要时用本技能读取。
- 网页在合同页只显示该合同下的简历。CLI 列表返回学生全部简历，每份带自己的 `contractId`，顾问只关心某份合同时按它筛选。
