# Tasks: Manual CacheStrategy

## 元数据
- **Spec**: [FEAT-005_spec.md](./FEAT-005_spec.md)
- **分支**: feat/FEAT-005-manual-cache
- **分配 Agent**: haiku-dev
- **状态**: pending

## 任务列表

### T1: 添加 ManualCacheConfig 结构体和常量
- **描述**: 在 `types/types.go` 中添加 `CacheStrategyManual` 常量（若不存在）和 `ManualCacheConfig{CacheSystem, CacheTools, CacheMessages bool}` 结构体，并在 `CacheConfig` 中添加 `Manual *ManualCacheConfig` 字段
- **文件**: `types/types.go`
- **依赖**: 无
- **状态**: pending

### T2: 确认编译无误
- **描述**: 运行 `go build ./...` 确认无 breaking change，检查所有使用 `CacheConfig` 的地方是否需要更新
- **文件**: 全局
- **依赖**: T1
- **状态**: pending

## 完成标准
- [ ] `CacheStrategyManual` 存在
- [ ] `ManualCacheConfig` 结构体存在
- [ ] `CacheConfig.Manual` 字段存在
- [ ] `go build ./...` 无错误
- [ ] Code review 通过
- [ ] 合并到 main
