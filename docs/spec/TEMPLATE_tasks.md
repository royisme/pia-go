# Tasks: [功能名称]

## 元数据
- **Spec**: [FEAT-XXX_spec.md](./FEAT-XXX_spec.md)
- **分支**: feat/FEAT-XXX-xxx
- **分配 Agent**: haiku-dev / sonnet-dev
- **状态**: pending / in-progress / review / merged

## 任务列表

### T1: [子任务标题]
- **描述**: 具体做什么
- **文件**: 涉及的文件路径
- **依赖**: 无 / T0
- **状态**: pending

### T2: [子任务标题]
- **描述**: 具体做什么
- **文件**: 涉及的文件路径
- **依赖**: T1
- **状态**: pending

## Subagent Prompt 尾部模板（每次分配 subagent 时附加）

```
## 完成标准（必须全部满足才算完成）
- [ ] go build ./... 无错误
- [ ] golangci-lint run --new-from-rev=main --timeout 120s → 0 issues
- [ ] go test ./... 全部通过
- [ ] git add + git commit 已执行（pre-commit hook 通过）

## 必须输出的摘要
完成后输出以下内容，不可省略：
1. 新增/修改的文件列表（含行数变化）
2. golangci-lint 结果（issue 数，若有请列出）
3. go test 结果（哪些包 pass/fail）
4. commit hash 和 commit message
```

## 完成标准（协调者检查）
- [ ] 所有子任务完成
- [ ] subagent 输出了完整摘要（文件、lint、test、commit）
- [ ] `git log --oneline -3` 确认 commit 存在
- [ ] Code review 通过（无阻断性问题）
- [ ] 合并到 main（merge commit 通过 pre-commit）
- [ ] worktree 和 feature branch 已清理
