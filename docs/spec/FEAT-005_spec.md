# Spec: Manual CacheStrategy

## 元数据
- **ID**: FEAT-005
- **难度**: 低
- **分配 Agent**: haiku-dev
- **Rust 参考**: `src/types.rs` CacheStrategy enum
- **状态**: ready

## 背景
Go 版 `CacheStrategy` 只有 `auto` 和 `disabled` 两种。Rust 版还有 `Manual` 模式，支持细粒度控制哪些部分启用 cache（system prompt、tools 定义、messages）。对于需要精确控制 Anthropic prompt caching breakpoints 的场景，`auto` 模式不够灵活。

## 目标
新增 `CacheStrategyManual` 及对应配置结构，允许独立控制 system/tools/messages 三个维度的 cache。

## 功能需求
- [ ] 新增 `CacheStrategyManual CacheStrategy = "manual"`（已存在则确认）
- [ ] 新增 `ManualCacheConfig` 结构体：
  - `CacheSystem bool` — 是否对 system prompt 放 cache breakpoint
  - `CacheTools bool` — 是否对 tools 定义放 cache breakpoint
  - `CacheMessages bool` — 是否对历史 messages 放 cache breakpoint
- [ ] `CacheConfig` 新增 `Manual *ManualCacheConfig` 字段（仅在 Strategy == Manual 时生效）
- [ ] provider 层在构建请求时读取 ManualCacheConfig（Anthropic provider 已有 cache 逻辑，需扩展）

## 不在范围内
- 修改 OpenAI/Azure 的 cache 逻辑（这些 provider 的 cache 是自动的）

## 接口设计
```go
type ManualCacheConfig struct {
    CacheSystem   bool
    CacheTools    bool
    CacheMessages bool
}

type CacheConfig struct {
    Strategy CacheStrategy
    Manual   *ManualCacheConfig // 仅 Strategy == Manual 时有效
}
```

## 验收标准
- [ ] `CacheStrategyManual` 常量存在
- [ ] `ManualCacheConfig` 结构体存在
- [ ] `CacheConfig.Manual` 字段存在
- [ ] `go build ./...` 无编译错误
- [ ] 简单集成测试：构造 Manual config 不 panic
