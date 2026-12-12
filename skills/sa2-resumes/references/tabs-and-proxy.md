# 岗位标签与代投材料

开始前按[查看简历库](library.md)确认学生和市场。写操作的预览、同意和提交方式见技能入口。

## 岗位标签

岗位只能来自岗位库：`sa2 reference job-titles list --search 'Data Analyst'`。

- 添加：`sa2 resumes jobs add --student-id STUDENT_ID --market overseas --job-title-id ID --out add.plan`。标签已显示时返回 `NO_CHANGE`。之前移除或隐藏过的标签会被恢复，预览的 `restoresHiddenTab=true`。
- 更换：`sa2 resumes jobs replace --student-id STUDENT_ID --market overseas --job-title-id ID --new-job-title-id ID --out replace.plan`。该标签下的简历全部转到新岗位，预览的 `movesResumes` 是转移的份数。新岗位在这个市场已有标签时返回 `RESUME_MANAGEMENT_JOB_IN_USE`。学生个人资料里的求职目标岗位不能更换，返回 `RESUME_MANAGEMENT_JOB_NOT_REPLACEABLE`。
- 移除：`sa2 resumes jobs remove --student-id STUDENT_ID --market overseas --job-title-id ID --out remove.plan`。标签下还有简历时返回 `RESUME_MARKET_JOB_NOT_EMPTY`，先把简历换市场或删除。属于个人资料求职目标的岗位只是隐藏标签，目标本身保留。

移除或隐藏的标签会出现在 `sa2 resumes jobs hidden --student-id STUDENT_ID --market overseas`，可以用“添加”恢复。

## 代投问卷里的简历

学生填代投问卷时上传的简历，可能还没进入简历库。

1. 列出：`sa2 resumes proxy list --student-id STUDENT_ID`，只返回文件 `id` 和文件名。需要看内容时请顾问在网页查看。
2. 请顾问选定市场、岗位和用途，然后预览：

   ```sh
   sa2 resumes proxy migrate --student-id STUDENT_ID --file-id ID --market overseas --job-title-id ID --purposes proxy --out migrate.plan
   ```

   `addsTab=true` 表示会新建岗位标签。提交后这个文件就成为该岗位下的一份简历，简历 ID 与原文件 ID 相同。
3. 返回 `PROXY_FILE_DUPLICATE` 表示简历库里已有同一个文件。请顾问确认后丢弃这份重复的问卷文件：

   ```sh
   sa2 resumes proxy discard-duplicate --student-id STUDENT_ID --file-id ID --out discard.plan
   ```

   丢弃只删除这份重复文件，问卷仍在引用时会被拒绝。
