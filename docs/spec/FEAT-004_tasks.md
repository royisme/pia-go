# Tasks: Image Token 估算

## 元数据
- **Spec**: [FEAT-004_spec.md](./FEAT-004_spec.md)
- **分支**: feat/FEAT-004-image-token
- **分配 Agent**: haiku-dev
- **状态**: pending

## 任务列表

### T1: 定位 token 估算函数并添加图片处理
- **描述**: 在 `agent/context.go` 中找到 content token 估算逻辑，为 `ContentTypeImage` 添加公式 `clamp(len(data)*3/4/750, 85, 16000)`
- **文件**: `agent/context.go`
- **依赖**: 无
- **状态**: pending

### T2: 单元测试
- **描述**: 添加图片 token 估算测试：正常图片（验证范围）、空 data（应返回 85）、超大图片（应返回 16000）
- **文件**: `agent/` 相关测试文件
- **依赖**: T1
- **状态**: pending

## 完成标准
- [ ] 图片估算结果在 [85, 16000] 范围内
- [ ] `go test ./agent/...` 通过
- [ ] Code review 通过
- [ ] 合并到 main
