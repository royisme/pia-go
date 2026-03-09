# Tasks: Edit 工具

## 元数据
- **Spec**: [FEAT-001_spec.md](./FEAT-001_spec.md)
- **分支**: feat/FEAT-001-edit-tool
- **分配 Agent**: sonnet-dev
- **状态**: pending

## 任务列表

### T1: 实现 EditFileTool
- **描述**: 在 `tools/builtin.go` 中新增 `EditFileTool` 结构体，实现 `AgentTool` 接口，包含参数解析、文件读取、唯一性校验、替换写回逻辑
- **文件**: `tools/builtin.go`
- **依赖**: 无
- **状态**: pending

### T2: 注册到 Globals
- **描述**: 将 `EditFileTool` 加入 `tools.Globals()` 返回的工具列表
- **文件**: `tools/builtin.go`
- **依赖**: T1
- **状态**: pending

### T3: 单元测试
- **描述**: 在 `tools/tools_test.go` 中添加测试：正常替换、old_string 不存在、old_string 重复三种场景
- **文件**: `tools/tools_test.go`
- **依赖**: T1
- **状态**: pending

## 完成标准
- [ ] 所有子任务完成
- [ ] `go test ./tools/...` 全部通过
- [ ] Code review 通过
- [ ] 合并到 main
