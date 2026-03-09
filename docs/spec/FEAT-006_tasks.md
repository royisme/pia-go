# Tasks: Retry 日志

## 元数据
- **Spec**: [FEAT-006_spec.md](./FEAT-006_spec.md)
- **分支**: feat/FEAT-006-retry-log
- **分配 Agent**: haiku-dev
- **状态**: pending

## 任务列表

### T1: 在 retry 循环中添加日志
- **描述**: 在 `agent/agent_loop.go` 的 retry 逻辑中（重试前），添加 `log.Printf("Retry attempt %d/%d after %v: %v", attempt, cfg.MaxRetries, delay, err)`
- **文件**: `agent/agent_loop.go`
- **依赖**: 无
- **状态**: pending

## 完成标准
- [ ] 重试时有日志输出含 attempt/max/delay/error
- [ ] `go build ./...` 无错误
- [ ] Code review 通过
- [ ] 合并到 main
