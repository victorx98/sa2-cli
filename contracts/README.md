# SA2 API 契约

`operations.json` 声明 CLI 消费的操作。班课、合同权益及产品、GAP 分析、岗位与投递、学生档案的操作分别位于 `classes/`、`student-contracts/`、`gap-analysis/`、`placement/` 和 `student-records/`，各自固定上游版本。`source.json` 记录来源仓库、完整提交 SHA、文档路径和 Git blob SHA。`openapi.cli.json` 是从该来源提取的操作及递归引用组件。

`internal/platform/catalog` 从内嵌快照读取请求结构。`sa2 reports monthly milestone schema` 据此输出当前版本的里程碑更新契约，离线即可使用。

月报权限使用独立的 `monthly-reports/` 快照，固定包含权限元数据的 API 提交，不改变其他业务域已有的固定版本。`sa2 schema list --service reports` 和 `sa2 schema reports.monthly.get --role student` 可离线查看接口与角色视图。

学生档案、导师关联、导师详情和学生合同的权限元数据使用独立的 `permissions/` 快照。可用 `sa2 schema list --service mentors` 浏览导师接口，或用 `sa2 schema MentorProfileController_getProfile --role Counselor` 查询导师详情的字段可见性。

从 `sa2-cli` 运行本地检查。

```sh
go run ./tools/contract -check
```

默认检查全部快照。使用 `-bundle NAME` 单独检查对应快照或部署，`go run ./tools/contract -help` 列出可选名称。

同步时先更新 `source.json` 的提交和 blob，然后导出该提交中的契约。以下命令使用仓库内的 API checkout 和临时文件。

```sh
mkdir -p .cache
api_commit=$(jq -r .commit contracts/source.json)
api_document=$(jq -r .path contracts/source.json)
git -C ../sa2-api show "$api_commit:$api_document" > .cache/api-openapi.json
go run ./tools/contract -source .cache/api-openapi.json
go run ./tools/contract -check -source .cache/api-openapi.json
```

PR 检查子集形态并运行测试。主分支 CI 默认校验仓库内的快照，日志会提示此次检查只覆盖快照。手动发布前核对目标提交的 CI 结果。更新上游版本时审查生成的差异并复验请求、响应和错误映射。

要额外核对固定 API 提交的 Git blob 和契约子集，可在 `sa2-cli` 的 GitHub Actions 仓库 Secret 中配置 `SA2_API_READ_TOKEN`。凭据只需对私有 `victorx98/sa2-api` 有 `Contents: Read` 权限。配置后，读取上游或核对契约失败会使 CI 失败。

生成班课快照时从 `contracts/classes/source.json` 读取提交和文档路径，然后使用 `go run ./tools/contract -bundle classes -source <上游文件>`。加 `-check` 可同时核对上游 Git blob 和生成结果。

合同、权益和产品快照使用 `contracts/student-contracts/source.json` 和 `-bundle student-contracts`。命令 `sa2 contracts schema` 离线读取该快照中的合同更新请求。

岗位与投递快照使用 `contracts/placement/source.json` 和 `-bundle placement`。命令 `sa2 jobs schema`、`sa2 applications schema` 以及 `referrals`、`bd`、`proxy`、`job-archive` 各组的 `schema --operation NAME` 离线读取请求结构。这四组命令的路径和查询参数也直接取自该快照，新增接口时先加入 `operations.json` 并重新生成快照。`sa2 interview-registrations` 也使用该快照，单元测试核对它调用的每个路由都已固定。

GAP 分析快照使用 `contracts/gap-analysis/source.json` 和 `-bundle gap-analysis`。命令 `sa2 gap schema --operation "eval patch-section"` 离线读取请求结构。

简历、推荐信和服务文档快照使用 `contracts/student-documents/source.json` 和 `-bundle student-documents`。`sa2 resumes`、`sa2 recomm-letters` 和 `sa2 student-files` 的单元测试据此核对每个调用的路由都已固定。

学生档案与服务记录快照使用 `contracts/student-records/source.json` 和 `-bundle student-records`。`sa2 students` 下 `table`、`profile`、`records`、`offers`、`incentives`、`feishu`、`ai-profile`、`merge` 各组的路径和查询参数直接取自该快照，`schema --operation NAME` 离线读取请求结构。新增接口时先加入 `operations.json` 并重新生成快照。合同服务设置、团队和权益仍在 `student-contracts` 快照中。

邮件快照使用 `-bundle email`。更新时将 email/source.json 的 commit 固定到包含对应 OpenAPI blob 的 sa2-api 提交。使用 `go run ./tools/contract -bundle email -check -source ../sa2-api/docs/openapi.json` 核对工作区契约。

财务与申诉使用 `-bundle financial`。计费异常的两个响应和批量已付的逐笔结果在上游文档中没有完整结构，更新快照时同时核对业务命令的响应校验与模拟测试。

笔试题库快照使用 `contracts/written-tests/source.json` 和 `-bundle written-tests`。`sa2 written-tests` 及其 `folders`、`files` 两组的单元测试核对每个调用的路由都已固定。上游文档没有描述上传 PDF 的 multipart 请求体，上传字段（`file`，类型 `application/pdf`；可选 `folderId`）以 sa2-api 控制器为准。

面经资料库快照使用 `contracts/interview-knowledge/source.json` 和 `-bundle interview-knowledge`。`sa2 interview-knowledge` 的路径和查询参数直接取自该快照，`schema --operation NAME` 离线读取导出和生成准备包的请求结构。CLI 只固定查询类接口和生成面试准备包；上传、编辑、删除面经不在快照中。
