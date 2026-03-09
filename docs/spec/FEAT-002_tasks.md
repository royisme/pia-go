# Tasks: Sub-Agents

## 元数据
- **Spec**: [FEAT-002_spec.md](./FEAT-002_spec.md)
- **分支**: feat/FEAT-002-sub-agents
- **分配 Agent**: sonnet-dev
- **状态**: pending

## 任务列表

### T1: SubAgentTool 结构体与接口
- **描述**: 在 `agent/sub_agent.go` 新建文件，定义 `SubAgentTool` 结构体，实现 `Name/Label/Description/ParametersSchema`，参数 schema 只有一个 `prompt` 字段
- **文件**: `agent/sub_agent.go`
- **依赖**: 无
- **状态**: pending

### T2: Execute 实现
- **描述**: 实现 `Execute` 方法：创建 AgentLoop、注入 context 取消、运行、收集 EventAgentEnd 结果作为 ToolResult 返回
- **文件**: `agent/sub_agent.go`
- **依赖**: T1
- **状态**: pending

### T3: 事件转发
- **描述**: 子 Agent 执行过程中的流式事件通过父 ToolContext.OnProgress 向上转发，格式为 `[sub-agent: {name}] {event}`
- **文件**: `agent/sub_agent.go`
- **依赖**: T2
- **状态**: pending

### T4: 单元测试
- **描述**: 在 `agent/sub_agent_test.go` 添加测试：正常执行（用 mock provider）、context 取消传播
- **文件**: `agent/sub_agent_test.go`
- **依赖**: T2
- **状态**: pending

## 完成标准
- [ ] 所有子任务完成
- [ ] `go test ./agent/...` 全部通过
- [ ] Code review 通过
- [ ] 合并到 main
