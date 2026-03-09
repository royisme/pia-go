# Spec: Image Token 估算

## 元数据
- **ID**: FEAT-004
- **难度**: 低
- **分配 Agent**: haiku-dev
- **Rust 参考**: `src/context.rs` lines 43-49
- **状态**: ready

## 背景
Go 版的 token 估算器（`agent/context.go` 中的 `DefaultContextEstimator`）对图片 content 没有专门处理，导致包含图片的对话 token 估算严重偏低，可能造成 context compaction 触发时机错误。

## 目标
在 token 估算逻辑中对 `ContentTypeImage` 做合理估算，与 Rust 版对齐。

## 功能需求
- [ ] 估算公式：`tokens = clamp(len(base64Data) * 3 / 4 / 750, 85, 16000)`
- [ ] 仅在 `Content.Type == ContentTypeImage` 时应用
- [ ] 其他 content 类型估算逻辑不变

## 不在范围内
- 实际调用 vision API 计算精确 token 数

## 接口设计
```go
// 在 estimateContentTokens 函数中添加 case：
case types.ContentTypeImage:
    dataLen := len(c.Data) // base64 string length
    tokens := dataLen * 3 / 4 / 750
    if tokens < 85 { tokens = 85 }
    if tokens > 16000 { tokens = 16000 }
    total += tokens
```

## 验收标准
- [ ] 图片 content 估算结果在 [85, 16000] 范围内
- [ ] 空 base64 data 返回最小值 85
- [ ] 单元测试覆盖图片估算逻辑
