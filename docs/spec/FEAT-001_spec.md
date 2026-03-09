# Spec: Edit 工具

## 元数据
- **ID**: FEAT-001
- **难度**: 中
- **分配 Agent**: sonnet-dev
- **Rust 参考**: `src/tools/edit.rs`
- **状态**: ready

## 背景
Go 版本的内置工具集（`tools/builtin.go`）目前只有 BashTool、ReadFileTool、WriteFileTool、ListFilesTool、SearchTool。缺少 Edit 工具，导致 agent 无法对文件做精确的局部修改，只能整体覆盖写入，对 coding agent 场景代价过高。

## 目标
实现 `EditFileTool`，支持对文件指定内容做字符串替换（old_string → new_string），并加入 `tools.Globals()` 默认工具集。

## 功能需求
- [ ] 工具名称为 `edit_file`，label 为 `Edit File`
- [ ] 参数：`path` (string, required)、`old_text` (string, required)、`new_text` (string, required)
- [ ] 读取文件内容，将第一处 `old_text` 替换为 `new_text`（精确匹配，含空格和缩进）
- [ ] 若 `old_text` 不存在于文件中，尝试模糊匹配找相似片段并在错误信息中提示（hint）
- [ ] 若 `old_text` 在文件中出现多次，返回错误提示歧义（要求用户提供更多上下文）
- [ ] 写回文件，保持原有换行符风格
- [ ] 注册到 `tools.Globals()` 返回的默认工具列表

## 不在范围内
- diff/patch 格式输入
- 多处同时替换（用多次调用实现）
- 创建新文件（已有 WriteFileTool）

## 接口设计
```go
type EditFileTool struct{}

func (t *EditFileTool) Name() string        { return "edit_file" }
func (t *EditFileTool) Label() string       { return "Edit File" }
func (t *EditFileTool) Description() string { ... }
func (t *EditFileTool) ParametersSchema() json.RawMessage { ... }
func (t *EditFileTool) Execute(params json.RawMessage, ctx types.ToolContext) (types.ToolResult, error) { ... }
```

参数 schema：
```json
{
  "type": "object",
  "properties": {
    "path":       { "type": "string", "description": "文件路径" },
    "old_text": { "type": "string", "description": "要被替换的原始内容（必须精确匹配，含空格和缩进）" },
    "new_text": { "type": "string", "description": "替换后的内容" }
  },
  "required": ["path", "old_text", "new_text"]
}
```

## 验收标准
- [ ] 正常替换：文件内容正确更新
- [ ] old_string 不存在：返回清晰错误信息
- [ ] old_string 出现多次：返回歧义错误
- [ ] 单元测试覆盖以上三种场景
- [ ] `tools.Globals()` 包含该工具
