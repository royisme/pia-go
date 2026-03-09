# Feature Development Process

本文档描述 yoagent 项目的 feature 开发工作流，适用于所有 FEAT-XXX 任务。

## 角色分工

| 角色 | 职责 |
|------|------|
| 协调者（主 Claude）| 创建 worktree、分配任务、code review、merge、流程守门 |
| sonnet-dev | 中/高难度实现任务 |
| haiku-dev | 低难度/分析任务 |
| code-reviewer | 每个 feature 合并前的代码审查 |

---

## 完整工作流

### 0. 前置检查点（开 worktree 之前必做）

```bash
golangci-lint run ./... --timeout 120s   # 必须 0 issues
go test ./...                            # 必须全绿
git status                               # 必须干净（无未提交修改）
```

**如果 main 不干净，先提交或清理，再继续。** 这一步跳过会导致 worktree 携带历史债务，放大后续修复成本。

### 1. 创建 Worktree

```bash
git worktree add .worktrees/FEAT-XXX-name -b feat/FEAT-XXX-name
```

### 2. 分配 Subagent

将 spec 内容 + tasks 内容 + **Subagent Prompt 尾部模板**（见 TEMPLATE_tasks.md）一起发给 subagent。

关键点：
- 告知工作目录为 `.worktrees/FEAT-XXX-name/`
- 告知 lint 命令为 `golangci-lint run --new-from-rev=main --timeout 120s`
- 要求 subagent 自行完成 commit（pre-commit hook 通过才算完）
- 要求 subagent 输出完整摘要（文件、lint、test、commit hash）

### 3. 验证 Subagent 输出

Subagent 完成后检查：
- 是否有完整摘要输出？（无输出 → 手动 `git diff --stat`）
- commit 是否存在？（`git log --oneline -3`）
- lint 是否干净？（重新跑一次 `golangci-lint run --new-from-rev=main`）

### 4. Code Review

```
分配 code-reviewer subagent，提供：
- 分支名
- 工作目录
- spec 的验收标准
- 重点关注：逻辑正确性、错误处理、测试覆盖、接口一致性
```

### 5. 修复 Review 问题

- **阻断性问题**：协调者或 subagent 修复，重新跑 lint + test + commit
- **可选改进**：记录到 spec 的「未来改进」，不阻断合并

### 6. 合并

```bash
# 确保在 main 分支
git merge feat/FEAT-XXX-name --no-ff -m "Merge feat/FEAT-XXX-name: [简短描述]"
```

合并时如有冲突：通常是两边都修了同一行，选择更干净/更新的版本。

### 7. 清理

```bash
git worktree remove .worktrees/FEAT-XXX-name
git branch -d feat/FEAT-XXX-name
```

更新对应 tasks 文件的状态为 `merged`。

---

## 已知问题 & 对策

| 问题 | 对策 |
|------|------|
| Worktree 从脏 main 分出 → 历史 lint 债务 + 合并冲突 | 步骤 0 前置检查点 |
| Subagent 无输出 | Prompt 尾部模板中强制要求摘要输出 |
| Subagent 只跑 build/test，不跑 lint | Prompt 明确要求 lint 0 issues 才算完成 |
| pre-commit 全项目扫描放大历史债务 | feature 分支用 `--new-from-rev=main` |
| 合并冲突（两边都改了同一行） | 保持 main 干净（步骤 0），减少重叠修改 |

---

## Spec & Tasks 文件约定

- `FEAT-XXX_spec.md`：功能背景、需求、接口设计、验收标准
- `FEAT-XXX_tasks.md`：子任务分解、分配 agent、完成状态
- 状态流转：`pending` → `in-progress` → `review` → `merged`
