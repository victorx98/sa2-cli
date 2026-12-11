# 维护业务技能

README 的[业务技能表](../../README.md#agent-skills)列出各业务的维护目录。新增技能时，在 `skills/embed.go` 登记目录，并在 `test/skill-evals` 补充相应业务场景。检查工具会核对实际发布目录。每个 `SKILL.md` 的第一行用 `---` 开启 frontmatter，声明与目录一致的 `name` 和适用任务 `description`，再用单独一行 `---` 结束。

`sa2-shared` 只写所有业务通用的规则：环境与登录、输出与退出码、通用错误码、写操作的确认方式。业务专属的错误码和恢复方法写在本业务技能中，例如一对一课的 `references/errors.md`。命令参数以 `sa2 schema` 和 `--help` 为准，技能中不复制参数清单或 HTTP 接口表。新增技能登记到 `skills/embed.go` 后，`sa2 skills list` 和 `sa2 skills read` 会随可执行文件发布该技能。

同一业务有多个流程时，把详细步骤放入本目录的 `references/`。例如，一对一课共用一个技能入口，新预约和已有课次的操作指引分别维护。写操作的说明要和命令实际使用的确认方式、结果未知时的恢复方法一致。

正文可以用行内代码提及命令或命令组。命令示例带上完整的必填参数，检查工具会将文档占位符替换为测试值，再交给 CLI 本身解析。改动业务指南后，从仓库根目录同步兼容入口并验证。

```sh
go run ./tools/skillcheck -sync-legacy
go run ./tools/skillcheck
go test ./test/skill-evals ./test/e2e
```

历史技能目录作为独立安装包分发，包含本技能所需的全部引用文件。检查工具会从业务指南生成这些文件，将描述、正文和引用中的技能名映射到原有安装名，并在兼容副本偏离时报告文件路径。源码安装和 ZIP 安装使用相同布局。
