---
name: sa2-written-tests
description: 使用 SuperAcademy sa2 CLI 管理笔试题库（网页「笔试题库」）：按文件夹浏览、按文件名搜索笔试题 PDF、获取查看或下载链接；新建、改名、移动、删除文件夹；上传笔试题 PDF，改名、移动、删除文件。面经资料不在这里；学生名下的文件使用 sa2-student-files，只上传或下载文件、不放进题库时使用 sa2-files。
---

# 笔试题库

笔试题库是全公司共用的文件夹树，里面只放 PDF。查找和下载不改数据；建、改、移、删和上传都是写操作，按下文「写操作」执行。

## 查找文件

```sh
sa2 written-tests tree
sa2 written-tests contents
sa2 written-tests contents --folder-id ID
sa2 written-tests search --keyword 'Goldman'
sa2 written-tests files download-url --file-id ID
```

- `tree` 返回全部文件夹结构。`contents` 不带 `--folder-id` 时列顶层，带上时列该文件夹。
- `contents` 返回 `currentFolder`（当前文件夹）、`breadcrumb`（所在路径）、`folders` 和 `files`。文件有 `fileName`、`fileSize`（字节）、上传人和上传时间。
- `search` 只按文件名匹配，不搜 PDF 正文，最多返回 50 条；结果带 `path`，即所在文件夹路径。找不到时换关键词，或用 `tree` 按文件夹浏览。
- `download-url` 返回的链接 1 小时内有效，可以直接发给用户打开。不要保存或转发到题库以外的地方。
- 文件夹和文件 ID 只从上面这些命令的结果里取，不要按名称猜。

## 文件夹

```sh
sa2 written-tests folders create --name '2026 秋招 OA' [--parent-id ID]
sa2 written-tests folders rename --folder-id ID --name 'Goldman Sachs'
sa2 written-tests folders move --folder-id ID --parent-id ID
sa2 written-tests folders move --folder-id ID --to-root
sa2 written-tests folders delete --folder-id ID
```

- 不带 `--parent-id` 时建在顶层。名称最多 255 个字符，不能有 `/` 或 `\`。同一位置已有同名文件夹时返回 `CONFLICT`。
- 移动文件夹会连同里面的全部内容一起移动。不能移进它自己或它的子文件夹。
- **只有空文件夹能删。**里面还有文件或子文件夹时返回 `CONFLICT`，先请用户决定这些内容移到哪里或是否删除。

## 文件

上传使用 sa2 所在机器上的本地文件：

```sh
written-tests files upload --file '/path/to/高盛 OA 2026.pdf' --folder-id ID
```

```sh
sa2 written-tests files rename --file-id ID --name 'Goldman Sachs OA 2026.pdf'
sa2 written-tests files move --file-id ID --folder-id ID
sa2 written-tests files move --file-id ID --to-root
sa2 written-tests files delete --file-id ID
```

- 上传规则与网页一致：只能是 `.pdf`，最大 50 MB，不能是空文件。不符合时 CLI 直接拒绝，不会发出请求。
- 题库里的文件名就是本地文件名。要换名字，上传后用 `files rename`。同一文件夹已有同名文件时返回 `CONFLICT`。
- 不带 `--folder-id` 时上传到顶层。用户没说放哪个文件夹时，先用 `tree` 列出文件夹请用户选。
- **删除文件会同时删掉存储里的 PDF，无法恢复。**

## 写操作

所有写操作默认只返回预览，不改数据：

1. 运行不带 `--confirm` 的命令。新建、上传、文件夹改名、移动、删除的预览里有 `current`，即目标文件夹现在的内容，用来核对位置和有没有同名项目。
2. 向用户说明要做的事：文件夹或文件名、所在路径、目标位置；预览里有 `impact` 时原样转述。
3. 用户明确同意这一笔之后，用相同参数加 `--confirm` 提交。查询、预览、「测试一下」或笼统的验证要求都不算同意。
4. 结果里 `submitted=true` 表示已经提交，`result` 是服务端返回的文件夹或文件。

## 权限

顾问、代投老师和管理员可以使用全部命令。其他身份调用会收到 `FORBIDDEN`，如实告知用户没有权限，不要换账号重试。

## 错误

| 错误码 | 含义 | 动作 |
| --- | --- | --- |
| `CONFLICT` | 同一位置已有同名项目，或要删的文件夹不是空的 | 把服务端信息转述给用户，请用户换名字或先处理文件夹里的内容 |
| `NOT_FOUND` | 文件夹或文件不存在或已删除 | 用 `contents`、`search` 重新查找 |
| `API_ERROR` | 服务端拒绝请求，例如不是 PDF、超过 50 MB、移动到自己的子文件夹 | 转述服务端信息，按信息改正 |
| `WRITTEN_TEST_OUTCOME_UNKNOWN` | 提交可能已生效，但没收到确认 | 先用 `contents` 查看目标文件夹，确认没生效后才重试 |
| `WRITTEN_TESTS_API_NOT_DEPLOYED` | 当前环境没有笔试题库接口 | 报告环境和缺少的能力 |

其他通用错误码和退出码见 `sa2-shared`。
