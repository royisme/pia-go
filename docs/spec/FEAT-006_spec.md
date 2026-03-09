# Spec: Retry 日志

## 元数据
- **ID**: FEAT-006
- **难度**: 低
- **分配 Agent**: haiku-dev
- **Rust 参考**: `src/agent_loop.rs` retry logging
- **状态**: ready

## 背景
Go 版有完整的 retry 逻辑和退避算法，但重试时没有打印日志，导致调试时无法观察到重试行为（第几次重试、等待多久、什么错误）。

## 目标
在 agent loop 重试时输出结构化日志，与 Rust 版行为对齐。

## 功能需求
- [ ] 每次重试前打印日志，包含：attempt 序号、max retries、delay 时长、error 摘要
- [ ] 使用标准库 `log` 包（与现有代码一致）
- [ ] 日志格式：`Retry attempt %d/%d after %v: %v`
- [ ] 不改变现有 retry 逻辑和退避算法

## 不在范围内
- 引入新的日志库
- 修改 RetryConfig 结构

## 接口设计
在 `agent/agent_loop.go` 的 retry 循环中，重试前添加：
```go
log.Printf("Retry attempt %d/%d after %v: %v", attempt, cfg.MaxRetries, delay, err)
```

## 验收标准
- [ ] 重试时有日志输出
- [ ] 日志包含 attempt、max、delay、error 信息
- [ ] `go build ./...` 无编译错误
