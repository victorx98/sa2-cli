---
name: sa2-manage-interviews
description: 管理 SuperAcademy 模拟面试、已有录音评估、AI 面试链接与作答、面试类型，以及管理员面试记录。适用于这些面试业务操作，不用于普通课次预约或通用文件上传。
---

<!-- Generated from sa2-mock-interviews. Update the business guide and run go run ./tools/skillcheck -sync-legacy. -->

# 模拟面试与 AI 面试

先确认使用的 SA2 环境和当前身份，沿用 `agent-cli-usage` 的登录方式。核对本机 `sa2 interviews --help`。面试的固定操作名、所需参数和角色边界见 [CLI 操作表](references/cli-operations.md)。不要读取会话密钥，或把普通 `sa2 files upload` 当成面试录音的专用上传流程。若所选环境尚未部署某接口，报告具体缺口；不能声称已执行。

获取和修改 SA2 面试业务数据的唯一途径是当前身份获授权的 sa2-api 接口；可使用只调用这些接口的 SA2 CLI。不得直连数据库、通过本地 `.env` 取连接信息，或从数据库快照绕过接口权限。本地 API 也可能连接远程共享库。若接口缺少所需能力，先补齐接口或报告缺口，不用数据库只读查询绕过。用户明确提供的本地简历文件仅用于本次上传或解析，不作为 SA2 系统数据来源。

接口、已知字段、状态码及契约缺口见 [面试接口](references/api.md)。执行时以所选环境实际部署的 OpenAPI 和响应为准，不能仅凭路径猜测请求体。管理员接口必须使用获授权的管理员身份；权限拒绝不通过切换账号或环境规避。

## 定位目标与执行

模拟面试和 AI 面试写入先核对目标并运行 CLI 只读预览；预览缺现值时从详情读取，缺目标值时读取请求文件。展示具体对象、操作及影响，按共享规则取得确认后加 `--confirm` 提交。

取消模拟面试时先取得用户给出的具体原因；未给原因就提示补充，不自动写“用户要求取消”。`mock-cancel` 使用必填 `--reason`，预览和提交使用同一原因。网页取消表单也要求填写原因。

改模拟面试题目时，用 `sa2 interviews questions --id ID` 从详情接口读取完整题目数组和 `updatedAt`；按用户指定的题目调整 JSON，提交前再读一次确认题目及更新时间未变，再用 `sa2 interviews op mock-questions --id ID --body-file PATH` 预览和提交，最后通过 `questions` 回读核对。不要直接查询或修改数据库。

AI 面试类型若要求简历，先看 `questionInputSchema.fields` 的具体 `key` 和 `type`。文本或已有简历可按上述方式取得纯文本后填入 `--setup-json` 对应键；`type=file` 的材料先预览 `sa2 interviews op ai-material --file PATH`，确认后加 `--confirm` 上传并提取文本，再把返回的材料对象填入对应键。不能把本地文件路径直接写入 `setupInput`。通用 AI 面试创建命令不自动选择简历来源。

- 模拟面试先从列表按学生、状态等可用条件缩小范围，再读取详情。重名、同一学生有多场或记录状态不明确时，使用唯一 ID 核对。新建、修改、取消、删除、重测、改题、重新出题、重新转写、重新评估是不同动作；只执行用户明确请求的动作。重测或重新处理可能改变既有结果，提交前核对面试 ID、当前状态和影响。
- 新建模拟面试时，先在当前身份可见的学生名单中按姓名核对唯一学生。重名或只有近似匹配时，展示候选姓名与邮箱，让用户选定邮箱后以 `--student-email` 重试；候选结果不展示内部 ID，不猜测目标。找不到时停止。把“今天晚上九点”等自然语言按当前日期和明确时区转为 ISO 8601 `scheduledAt`，同时传 `bookingTimeZone` 和分钟数 `durationMins`；若时间已过，先核实用户意图。简历可从用户粘贴文本（优先保存为私有文本文件并用 `--resume-text-file`）、本地 PDF/DOC/DOCX/TXT（`--resume`）、或系统已有简历（先 `sa2 interviews resumes`，再 `--resume-id`）取得，三者只选一种。CLI 会提取文本后填入 `resumeText`，不把路径或二进制内容填进请求。学生身份上传旧版 `.doc` 会被服务端拒绝，应说明转换为 DOCX 或 PDF；文件不可读或提取为空时说明缺口。
- 使用 `sa2 interviews create --student-name 'dawei wang' --start FUTURE_START --timezone Asia/Shanghai --duration 30 --language en --resume '/path/resume.docx'` 预览；将 FUTURE_START 替换为用户选定的未来时间，使用与时区一致的 RFC3339 偏移，并核对面试语言。姓名不唯一或仅近似匹配时，展示候选邮箱，等用户选择后改用 `--student-email`。预览只展示简历字符数，不展示简历正文。确认后用相同参数加 `--confirm` 提交；成功时返回 `sessionId` 与回读状态。若结果未知，按学生及时间在网页核查，不重复提交。
- 按 `whoami` 角色选择路径：学生创建模拟面试只针对本人，省略学生参数，提交后把返回的 `interviewUrl`（默认生产站点）或 `interviewPath`（自定义 API 地址）交给本人；顾问等角色须指定学生。自定义 API 地址未必是网页站点，不能把它拼作面试网页地址。学生不能创建顾问 AI 面试链接，也不能调用重新出题或重新评估。用户没给模拟面试的开始时间、时区、时长、语言或简历来源时，逐项指出缺项；顾问未给学生时也须提示。技术模拟面试类型固定为 `tech_interview`，出题来源固定为 `jd_resume`，与 sa2-ui 一致；时长仅支持 5–30 分钟，语言用 `--language en|zh` 明确指定。标题可使用默认“模拟面试”。此出题来源必须提供简历文本，否则后端不会生成题目，重新出题也无法进行。不要猜测时间或语言。AI 面试先运行 `sa2 interviews types`，让用户选定已发布类型；缺学生、类型或标题时逐项提示。选定类型后按 `questionInputSchema.fields` 检查必填信息，缺项时用字段标签提示；用 `--setup-json` 提供所需 JSON 对象。`sa2 interviews ai-create` 默认预览，加 `--confirm` 后创建通用 AI 面试链接并邀请学生。若返回 `linkId` 但 `invited=false`，说明链接已经创建、邀请未确认，先核查该链接，不重新创建。学生 BQ 使用独立接口，不用通用 AI 链接流程替代。
- 对顾问创建的模拟面试，如需给出入口链接，先确认当前 `sa2` 使用的 API origin 和对应网页 origin，再将已核对的网页 origin 与 `/interviewSession/entry/{sessionId}` 组合。不能因为 CLI 未返回完整链接就默认使用生产站点。本工作区的 `--dev` 指向 `http://localhost:8094`，网页默认使用 `http://localhost:3000`。给出链接前核对实际网页入口。
- 对用户指定的模拟面试，先运行 `sa2 interviews get --id …` 查看 `status`、`questionsGenerated`、`recordingStatus`、`evaluationStatus`、`reportReady`。题目确实未生成时，获授权顾问可预览并确认 `regenerate-questions`；评估需要重做且录音已准备好时可预览并确认 `reevaluate`。两者返回受理后继续查询，不能把已受理说成完成。面试结束后可用 `sa2 interviews wait --id … --until end --timeout 60` 限时轮询；若要等报告，改用 `--until report`。仅在命令运行期间能获知状态变化，没有后台推送。评估报告由服务端异步生成，`reportReady=true` 后返回 `reportUrl`；不要自行编写或补填 AI 评估结论。若用户所说“填写报告”指退出问卷或学生月报，须按相应独立流程处理。
- 已有录音评估严格按 `upload-intent → upload-file → upload-complete`。使用申请返回的上传标识及目标，传输完成后才调用完成接口。完成请求结果不明时先查询面试详情，不重新申请并重复上传。录音可能含个人敏感信息，只展示完成状态和必要标识。
- AI 面试链接区分链接本身与作答记录。生成或修改链接时核对面试类型、标题及实际提供的设置字段；邀请、重置、撤销分别处理。重置会重新开放已完成链接以供新一次作答；撤销会关闭入口。面试材料接口接收文件并提取文本，不能描述为自动生成材料；学生 BQ 面试使用专用创建接口。已有作答通过链接的 attempts 查询。
- 面试类型先查管理员类型列表，使用真实类型 ID。AI 生成新类型得到草稿后核对内容；修改、发布、归档分别处理。提示词文件使用类型专用接口，不用通用文件上传代替。预览题目与预览评估是独立请求；评估预览若返回 job ID，按该 ID 查询结果，不能把任务已启动说成评估已完成。
- 管理员查看异常记录、退出问卷汇总和作答记录时，保留筛选条件、分页与总数。汇总数据和逐条记录不可互相替代；只呈现任务需要的学生数据。
- 模拟面试的开始、结束、退出问卷和客户端事件是独立接口。开始或结束须先确认对应面试及实际操作者；问卷读当前与读最近一次是不同查询。客户端事件用于上报实际发生的设备或连接事件，不根据猜测补报。
- 公开 AI 面试链接的查看、创建作答、开始、结束、事件及退出问卷属于应试者流程。只有用户明确要求协助本人作答时才处理；不代替应试者提交作答或问卷。公开路径在 OpenAPI 中仍标注 bearer，且部分请求体未定义；未核对实际部署契约和授权方式前不尝试调用。

请求超时或响应不明时，先以目标 ID 回读；无法判断结果则报告不确定性并停止重放。对异步生成、转写、评估，用返回的任务或记录 ID 跟踪最终状态。
