# Odyssey L1 修复任务清单

**创建日期**: 2026-05-15  
**来源**: 代码评审报告 CODE_REVIEW_2025-05-15.md  
**优先级**: 阻塞 > 高优 > 中优
**状态**: 全部完成 (2026-05-17)

---

## 一、阻塞问题（必须修复）

### 🔴 BLOCK-1: 实现 Hook 回滚机制

**问题描述**: Hook 链执行失败时，已执行的 Hook 没有回滚机制，可能导致状态不一致。

**影响模块**: `internal/fsm/hook.go`

**修复方案**:
```go
// 1. 添加 HookTransaction 结构
type HookTransaction struct {
    ExecutedHooks []string
    Writes        []KnowledgeWrite
    ContextChanges map[string]interface{}
}

// 2. ExecuteFullTransition 返回 transaction
func (r *HookRegistry) ExecuteFullTransitionWithTx(...) (HookResult, *HookTransaction)

// 3. 添加回滚方法
func (tx *HookTransaction) Rollback(ctx context.Context) error
```

**验收标准**:
- [x] Hook 执行失败时，已执行的 Hook 可以回滚
- [x] 回滚后状态与执行前一致
- [x] 添加单元测试覆盖回滚场景

**预估工时**: 4-6 小时

---

### 🔴 BLOCK-2: 拆分 IntegratedRuntime 文件

**问题描述**: `internal/runtime/integrated.go` 589 行单文件，职责过多，难以维护。

**影响模块**: `internal/runtime/integrated.go`

**拆分方案**:
```
internal/runtime/
├── integrated.go              # 主入口 + Config (100 行)
├── integrated_knowledge.go    # 知识层方法 (100 行)
├── integrated_guard.go        # Guard + Hook 方法 (150 行)
├── integrated_quality.go      # QualityGate 方法 (80 行)
├── integrated_metrics.go      # Metrics + Audit 方法 (100 行)
└── integrated_sideeffect.go   # SideEffect 方法 (60 行)
```

**验收标准**:
- [x] 每个文件不超过 200 行
- [x] 功能划分清晰，无循环依赖
- [x] 所有现有测试通过

**预估工时**: 2-3 小时

---

### 🔴 BLOCK-3: 补充 IntegratedRuntime 集成测试

**问题描述**: IntegratedRuntime 本身没有测试覆盖，无法验证各模块集成正确性。

**影响模块**: `internal/runtime/integrated_test.go` (新增)

**测试用例清单**:
```go
// 1. 基础集成测试
TestIntegratedRuntime_CreateTask
TestIntegratedRuntime_RunTask

// 2. Guard + Hook 集成
TestIntegratedRuntime_GuardBlocksTransition
TestIntegratedRuntime_HookChainExecution
TestIntegratedRuntime_HookRollbackOnFailure

// 3. Quality Gate 集成
TestIntegratedRuntime_PreTransitionGateBlocks
TestIntegratedRuntime_PostTransitionGateWarning

// 4. 知识层集成
TestIntegratedRuntime_KnowledgeSnapshotOnCheckpoint
TestIntegratedRuntime_KnowledgeRollback

// 5. 审计集成
TestIntegratedRuntime_AuditLogCreated

// 6. 指标集成
TestIntegratedRuntime_MetricsRecorded

// 7. 完整流程
TestIntegratedRuntime_FullTaskLifecycle
```

**验收标准**:
- [x] 至少 10 个集成测试用例
- [x] 覆盖 Guard/Hook/QualityGate/知识层/审计/指标
- [x] 测试通过率 100%

**预估工时**: 6-8 小时

---

## 二、高优先级建议

### 🟠 HIGH-1: 添加持久化存储实现

**问题描述**: Knowledge 和 Checkpoint 只有内存实现，进程重启数据丢失。

**影响模块**:
- `internal/knowledge/file.go` (新增)
- `internal/checkpoint/file.go` (新增)

**实现方案**:
```go
// Knowledge FileStore
type FileStore struct {
    basePath string
    mu       sync.RWMutex
}

// 存储结构
// <basePath>/
//   versions/
//     <version_id>.json
//   records/
//     <version_id>/
//       <entity_type>_<entity_id>.json
```

**验收标准**:
- [x] FileStore 实现 Store 接口
- [x] 支持版本和记录的持久化
- [x] 进程重启后数据可恢复
- [x] 添加文件存储测试

**预估工时**: 6-8 小时

---

### 🟠 HIGH-2: 添加 Rate Limiting

**问题描述**: API Key 认证没有速率限制，存在暴力破解风险。

**影响模块**:
- `internal/auth/ratelimit.go` (新增)
- `internal/auth/auth.go` (修改)

**实现方案**:
```go
// RateLimiter 接口
type RateLimiter interface {
    Allow(key string) bool
    Reset(key string)
}

// TokenBucket 实现
type TokenBucket struct {
    rate  int           // 每秒令牌数
    burst int           // 桶容量
    mu    sync.Mutex
    tokens map[string]float64
    last   map[string]time.Time
}

// 集成到 Authenticator
func (a *MemoryAuthenticator) Authenticate(ctx context.Context, key string) AuthResult {
    if !a.rateLimiter.Allow(key) {
        return AuthResult{Error: "rate limit exceeded"}
    }
    // ... 原有逻辑
}
```

**验收标准**:
- [x] RateLimiter 接口 + TokenBucket 实现
- [x] 默认 100 req/min 限制
- [x] 超出限制返回 429 Too Many Requests
- [x] 添加速率限制测试

**预估工时**: 4-6 小时

---

### 🟠 HIGH-3: 审计日志异步写入

**问题描述**: 审计日志同步写入，可能阻塞主流程。

**影响模块**:
- `internal/audit/async.go` (新增)
- `internal/audit/audit.go` (修改)

**实现方案**:
```go
// AsyncAuditor 包装同步 Auditor
type AsyncAuditor struct {
    inner   *Auditor
    queue   chan Entry
    workers int
    wg      sync.WaitGroup
}

func (a *AsyncAuditor) Start() {
    for i := 0; i < a.workers; i++ {
        a.wg.Add(1)
        go a.worker()
    }
}

func (a *AsyncAuditor) worker() {
    defer a.wg.Done()
    for entry := range a.queue {
        a.inner.Log(context.Background(), entry)
    }
}
```

**验收标准**:
- [x] 审计日志异步写入
- [x] 队列满时降级为同步（保证不丢日志）
- [x] 优雅关闭时刷出队列
- [x] 添加性能测试（对比同步/异步）

**预估工时**: 4-6 小时

---

### 🟠 HIGH-4: 进程重启恢复测试

**问题描述**: 缺少真实进程重启后的恢复测试。

**影响模块**:
- `internal/runtime/recovery_e2e_test.go` (新增)

**测试方案**:
```go
// 使用子进程模拟重启
func TestRecovery_ProcessRestart(t *testing.T) {
    // 1. 启动任务并创建检查点
    // 2. 强制终止进程（os.Exit）
    // 3. 新进程启动，从检查点恢复
    // 4. 验证状态一致性
}

// 或者使用文件锁模拟
func TestRecovery_FileLockRestart(t *testing.T) {
    // 1. 获取文件锁，写入状态
    // 2. 释放锁（模拟崩溃）
    // 3. 新进程获取锁，恢复状态
}
```

**验收标准**:
- [x] 模拟进程重启场景
- [x] 验证检查点恢复正确性
- [x] 验证事件回放一致性
- [x] CI 中可运行

**预估工时**: 6-8 小时

---

## 三、中优先级建议

### 🟡 MEDIUM-1: Prometheus Metrics Exporter

**问题描述**: Metrics 只有内存实现，无法对接监控系统。

**影响模块**:
- `internal/metrics/prometheus.go` (新增)

**实现方案**:
```go
// PrometheusExporter 实现 http.Handler
type PrometheusExporter struct {
    registry *MemoryRegistry
}

func (e *PrometheusExporter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
    // 输出 Prometheus 格式
    // # HELP odyssey_active_tasks Number of active tasks
    // # TYPE odyssey_active_tasks gauge
    // odyssey_active_tasks 42
}
```

**验收标准**:
- [x] 实现 Prometheus 文本格式输出
- [x] 支持 Counter/Gauge/Histogram
- [x] 添加 HTTP 端点 /metrics

**预估工时**: 3-4 小时

---

### 🟡 MEDIUM-2: 质量门禁历史记录

**问题描述**: QualityGate 只返回当前结果，没有历史记录。

**影响模块**:
- `internal/quality/history.go` (新增)

**实现方案**:
```go
type HistoryStore interface {
    Record(ctx context.Context, result GateResult) error
    Query(ctx context.Context, gateName string, limit int) ([]GateResult, error)
}

type MemoryHistoryStore struct {
    mu      sync.RWMutex
    history map[string][]GateResult // gateName -> results
}
```

**验收标准**:
- [x] 记录每次 QualityGate 评估结果
- [x] 支持按门禁名称查询历史
- [x] 支持时间范围过滤

**预估工时**: 3-4 小时

---

### 🟡 MEDIUM-3: SideEffect TTL 清理

**问题描述**: SideEffect 记录无限增长，需要过期清理。

**影响模块**:
- `internal/idempotency/ttl.go` (新增)

**实现方案**:
```go
// TTLCleaner 定期清理过期 SideEffect
type TTLCleaner struct {
    store   SideEffectStore
    ttl     time.Duration // 默认 30 天
    ticker  *time.Ticker
}

func (c *TTLCleaner) Start() {
    for range c.ticker.C {
        c.clean()
    }
}

func (c *TTLCleaner) clean() {
    // 删除 CreatedAt < now - ttl 的记录
}
```

**验收标准**:
- [x] 支持配置 TTL（默认 30 天）
- [x] 定期清理过期记录
- [x] 保留 Failed 状态记录（用于对账）

**预估工时**: 2-3 小时

---

### 🟡 MEDIUM-4: RBAC 策略缓存

**问题描述**: RBAC 每次评估都遍历所有策略，性能差。

**影响模块**:
- `internal/auth/rbac.go` (修改)

**实现方案**:
```go
type MemoryEnforcer struct {
    // ... 原有字段
    cache      map[string]AccessResult // key: principal:resource:action
    cacheMu    sync.RWMutex
    cacheTTL   time.Duration
}

func (e *MemoryEnforcer) Enforce(principal, resource, action string) AccessResult {
    key := fmt.Sprintf("%s:%s:%s", principal, resource, action)
    
    // 读缓存
    e.cacheMu.RLock()
    if result, ok := e.cache[key]; ok && time.Since(result.Timestamp) < e.cacheTTL {
        e.cacheMu.RUnlock()
        return result
    }
    e.cacheMu.RUnlock()
    
    // 评估并缓存
    result := e.evaluate(principal, resource, action)
    e.cacheMu.Lock()
    e.cache[key] = result
    e.cacheMu.Unlock()
    
    return result
}
```

**验收标准**:
- [x] 策略评估结果缓存
- [x] 缓存 TTL 支持（默认 5 分钟）
- [x] 策略变更时清除缓存

**预估工时**: 2-3 小时

---

## 四、任务汇总

### 按优先级统计

| 优先级 | 数量 | 总工时 |
|--------|------|--------|
| 阻塞 | 3 | 12-17 小时 |
| 高优 | 4 | 20-28 小时 |
| 中优 | 4 | 10-14 小时 |
| **总计** | **11** | **42-59 小时** |

### 建议执行顺序

```
第 1 周（阻塞问题）:
  - BLOCK-2: 拆分 IntegratedRuntime（2-3h）
  - BLOCK-3: 补充集成测试（6-8h）
  - BLOCK-1: Hook 回滚机制（4-6h）

第 2 周（高优先级）:
  - HIGH-2: Rate Limiting（4-6h）
  - HIGH-3: 审计异步写入（4-6h）
  - HIGH-1: 持久化存储（6-8h）
  - HIGH-4: 进程重启测试（6-8h）

第 3 周（中优先级）:
  - MEDIUM-1: Prometheus Exporter（3-4h）
  - MEDIUM-2: 质量门禁历史（3-4h）
  - MEDIUM-3: SideEffect TTL（2-3h）
  - MEDIUM-4: RBAC 缓存（2-3h）
```

---

## 五、验收标准

所有阻塞问题修复后，项目达到 **L1 Production Ready** 标准：

- [x] 所有阻塞问题修复并通过测试
- [x] 集成测试覆盖率 > 80%
- [ ] 30 天稳定性测试通过
- [x] 文档更新完成

---

**任务清单完成**  
**创建人**: AI Task Manager  
**日期**: 2026-05-15
