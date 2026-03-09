# Tasks: Tool Label 方法

## 元数据
- **Spec**: [FEAT-003_spec.md](./FEAT-003_spec.md)
- **分支**: feat/FEAT-003-tool-label
- **分配 Agent**: haiku-dev
- **状态**: pending

## 任务列表

### T1: 确认接口状态并补全 builtin 工具
- **描述**: 确认 `types.AgentTool` 接口是否已有 `Label()` 方法。若已有，逐一检查 `tools/builtin.go` 中所有工具是否实现并返回有意义的 label；若缺失则先补全接口，再实现所有工具的 label
- **文件**: `types/types.go`, `tools/builtin.go`
- **依赖**: 无
- **状态**: pending

## 完成标准
- [ ] `types.AgentTool` 接口含 `Label() string`
- [ ] 所有内置工具返回人类可读 label
- [ ] `go build ./...` 无编译错误
- [ ] Code review 通过
- [ ] 合并到 main
