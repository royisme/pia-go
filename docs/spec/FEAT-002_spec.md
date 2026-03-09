# Spec: Sub-Agents

## 元数据
- **ID**: FEAT-002
- **难度**: 高
- **分配 Agent**: sonnet-dev
- **Rust 参考**: `src/sub_agent.rs`
- **状态**: ready

## 背景
Rust 原版支持将一个 Agent 作为工具（SubAgentTool）提供给父 Agent 使用，实现任务委托和分治。Go 版本完全缺失这个能力，限制了复杂工作流的构建。

## 目标
实现 `SubAgentTool`，允许父 Agent 将子 Agent 作为工具调用，子 Agent 拥有独立的 system prompt、工具集，执行完成后将结果返回给父 Agent。

## 功能需求
- [ ] `SubAgentTool` 实现 `types.AgentTool` 接口
- [ ] 构造时接受：name、description、system prompt、tools 列表、provider、model config
- [ ] 每次 Execute 创建全新的 AgentLoop 实例（无历史状态）
- [ ] 父 Agent 的 `context.Context` 取消时，子 Agent 同步取消
- [ ] 子 Agent 的 `EventAgentEnd` 事件内容作为 ToolResult 返回
- [ ] 子 Agent 不递归持有其他 SubAgentTool（防止无限委托）
- [ ] 默认最大 turn 数限制（防止失控，建议 10）
- [ ] 子 Agent 产生的中间事件通过父 AgentLoop 的 `OnProgress` 转发给上层

## 不在范围内
- 子 Agent 之间的通信
- 持久化子 Agent 状态跨多次调用
- 动态创建 provider（复用父 Agent provider）

## 接口设计
```go
type SubAgentTool struct {
    name        string
    description string
    systemPrompt string
    tools       []types.AgentTool
    provider    provider.StreamProvider
    modelConfig provider.ModelConfig
    maxTurns    int
}

func NewSubAgentTool(name, description, systemPrompt string, tools []types.AgentTool, p provider.StreamProvider, model provider.ModelConfig) *SubAgentTool

func (t *SubAgentTool) Execute(params json.RawMessage, ctx types.ToolContext) (types.ToolResult, error)
// params: { "task": "string" }  — 自然语言任务描述
```

## 验收标准
- [ ] 父 Agent 可通过工具调用触发子 Agent 执行
- [ ] 子 Agent 正常完成后结果回传给父 Agent
- [ ] 父 context 取消后子 Agent 停止
- [ ] 子 Agent 不持有 SubAgentTool
- [ ] 单元测试：正常执行、取消传播
