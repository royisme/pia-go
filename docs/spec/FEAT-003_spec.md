# Spec: Tool Label 方法

## 元数据
- **ID**: FEAT-003
- **难度**: 低
- **分配 Agent**: haiku-dev
- **Rust 参考**: `src/types.rs` AgentTool trait
- **状态**: ready

## 背景
Go 版 `types.AgentTool` 接口是否包含 `Label()` 方法需要确认。根据 Haiku 分析，Go 版本可能缺少，而 Rust 版 trait 明确有 `label()` 返回 UI 显示标签。需要确保接口完整，且所有内置工具都实现了该方法。

## 目标
确认并补齐 `AgentTool` 接口的 `Label()` 方法，确保所有内置工具都有有意义的 label。

## 功能需求
- [ ] `types.AgentTool` 接口包含 `Label() string` 方法
- [ ] `tools/builtin.go` 中所有工具实现 `Label()` 返回人类可读标签
- [ ] label 用于 UI 展示（如事件中的工具名显示）

## 不在范围内
- 修改事件结构（label 只是元数据）

## 接口设计
```go
type AgentTool interface {
    Name() string
    Label() string       // 人类可读名称，如 "Run Bash", "Read File"
    Description() string
    ParametersSchema() json.RawMessage
    Execute(params json.RawMessage, ctx ToolContext) (ToolResult, error)
}
```

各工具 label 参考：
- BashTool → `"Run Bash"`
- ReadFileTool → `"Read File"`
- WriteFileTool → `"Write File"`
- ListFilesTool → `"List Files"`
- SearchTool → `"Search"`

## 验收标准
- [ ] `types.AgentTool` 接口有 `Label()` 方法
- [ ] 所有内置工具实现 `Label()`
- [ ] `go build ./...` 无编译错误
