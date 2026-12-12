# 内推

内推的写操作都用 `--input` 传 JSON 文件，字段用本组的 schema 命令查看，例如 `sa2 referrals schema --operation manual`。不确定字段含义时先查 schema，不要猜。

## 内推企业

```sh
sa2 referrals companies list --keyword Google --country-code US
sa2 referrals companies get --id ID
```

列表返回企业和可内推的导师。新建、修改和删除企业，以及给企业添加、修改、移除导师，分别用 `companies create`、`companies update`、`companies delete`、`companies mentor-add`、`companies mentor-update`、`companies mentor-remove`。修改类命令的预览会附上企业当前的资料（`current`），用它做「字段｜当前｜改后」对照表。导师用 `sa2 mentors search --text 导师姓名` 查到 ID 后再填写。

## 给学生推荐内推岗

1. 用 `sa2 jobs list --type referral --student-id STUDENT_ID` 找学生还没投过的内推岗，请用户选定岗位。
2. 查冲突：`sa2 referrals precheck --student-ids STUDENT_ID --job-ids ID`。返回的是已经存在的学生和岗位组合，这些组合要从推荐中去掉。
3. 按 `schema --operation recommend` 写 JSON（`studentIds`、`jobs`），运行 `referrals recommend --input FILE` 预览，向用户列出每个学生会被推荐哪些岗位。
4. 用户同意后加 `--confirm`。整批在一个事务里执行，任一组合失败则全部不生效；出现重复岗位审核时按[投递记录](applications.md)中"5 天内重复投递"的步骤处理。

## 手工内推

岗位不在系统里、但导师已经帮学生投递时使用。它会直接生成一条"已投递"的内推记录，**扣学生的内推权益并开始导师计费**，是影响最大的内推操作。

1. 准备学生、导师、合同（`sa2 contracts list --student-id STUDENT_ID`）、岗位名、公司、岗位类型、链接和投递日期。没有真实岗位链接时，用 `sa2 referrals virtual-job-link` 生成一个唯一的虚拟链接。
2. 运行 `referrals manual --input FILE` 预览，逐项向用户确认，并明确说明会扣权益和开始计费。
3. 用户同意后加 `--confirm`。

## 分配导师

内推投递到"感兴趣"之后，用 `referrals assign-mentor --application-id ID --input FILE` 指定导师，JSON 为 `{"mentorId":"…"}`。预览附上这条投递的状态历史；提交后投递变为 `mentor_assigned`。这是设置该状态的唯一入口，不要用 `applications status` 代替。

## 学生的内推设置

- `referrals access --student-id STUDENT_ID --input FILE`：修改学生能看到哪些内推记录、是否开启自动内推推荐、自动推荐的岗位级别和内推备注。只写要改的字段。
- `sa2 referrals access-recommend --student-id STUDENT_ID`：把最新的匹配内推岗一次性推荐给学生。预览后经用户同意再加 `--confirm`。
