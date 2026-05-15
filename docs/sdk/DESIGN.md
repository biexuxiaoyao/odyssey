# Odyssey SDK 设计文档

## 概述

Odyssey SDK 提供对 Odyssey 任务编排引擎的编程访问，支持创建和管理任务、查询事件和检查点等功能。

SDK 提供两种官方实现：
- **Go SDK**: `github.com/odyssey-ai/odyssey/sdk/go`
- **Python SDK**: `odyssey-ai`

---

## Go SDK 设计

### 安装

```bash
go get github.com/odyssey-ai/odyssey/sdk/go
```

### 核心接口

#### 客户端配置

```go
package odyssey

import (
    "context"
    "time"
)

// Config 定义 SDK 客户端配置
type Config struct {
    // BaseURL 是 Odyssey 服务器的基础 URL
    // 例如: http://localhost:8080/api/v1
    BaseURL string

    // APIKey 用于 API 密钥认证
    APIKey string

    // Token 用于 Bearer Token 认证（JWT）
    Token string

    // Timeout 设置请求超时时间
    // 默认为 30 秒
    Timeout time.Duration

    // RetryConfig 定义重试策略
    RetryConfig *RetryConfig
}

// RetryConfig 定义重试配置
type RetryConfig struct {
    // MaxRetries 最大重试次数
    MaxRetries int

    // InitialBackoff 初始退避时间
    InitialBackoff time.Duration

    // MaxBackoff 最大退避时间
    MaxBackoff time.Duration

    // BackoffMultiplier 退避乘数
    BackoffMultiplier float64

    // RetryableStatusCodes 可重试的 HTTP 状态码
    RetryableStatusCodes []int
}
```

#### 客户端接口

```go
// Client 是 Odyssey SDK 的主接口
type Client interface {
    // Tasks 返回任务管理接口
    Tasks() TaskClient

    // Checkpoints 返回检查点管理接口
    Checkpoints() CheckpointClient

    // Events 返回事件查询接口
    Events() EventClient

    // Plugins 返回插件管理接口
    Plugins() PluginClient

    // Close 关闭客户端连接
    Close() error
}

// NewClient 创建新的 SDK 客户端
func NewClient(config Config) (Client, error)
```

#### 任务管理接口

```go
// TaskClient 提供任务管理功能
type TaskClient interface {
    // Create 创建新任务
    //
    // 示例:
    //   task, err := client.Tasks().Create(ctx, odyssey.CreateTaskRequest{
    //       PluginID: "example.hello-world",
    //       Input: map[string]string{
    //           "name": "world",
    //       },
    //   })
    Create(ctx context.Context, req CreateTaskRequest) (*Task, error)

    // Get 获取任务详情
    Get(ctx context.Context, taskID string) (*Task, error)

    // List 列出所有任务，支持过滤和分页
    List(ctx context.Context, opts ListTasksOptions) (*TaskList, error)

    // Run 执行任务
    Run(ctx context.Context, taskID string) (*RunResult, error)

    // Pause 暂停任务
    Pause(ctx context.Context, taskID string) (*Task, error)

    // Resume 恢复暂停的任务
    Resume(ctx context.Context, taskID string, reason string) (*Task, error)

    // Cancel 取消任务
    Cancel(ctx context.Context, taskID string) (*Task, error)
}

// CreateTaskRequest 创建任务请求
type CreateTaskRequest struct {
    PluginID string            `json:"pluginId"`
    Input    map[string]string `json:"input,omitempty"`
}

// Task 表示 Odyssey 任务
type Task struct {
    ID             string            `json:"id"`
    PluginID       string            `json:"pluginId"`
    PluginVersion  string            `json:"pluginVersion"`
    Status         TaskStatus        `json:"status"`
    CurrentState   string            `json:"currentState"`
    CurrentAttempt int               `json:"currentAttempt"`
    Input          map[string]string `json:"input"`
    CreatedAt      time.Time         `json:"createdAt"`
    UpdatedAt      time.Time         `json:"updatedAt"`
}

// TaskStatus 表示任务状态
type TaskStatus string

const (
    TaskStatusPending TaskStatus = "pending"
    TaskStatusRunning TaskStatus = "running"
    TaskStatusPaused  TaskStatus = "paused"
    TaskStatusFailed  TaskStatus = "failed"
    TaskStatusDone    TaskStatus = "done"
)

// ListTasksOptions 列出任务选项
type ListTasksOptions struct {
    Status string // 按状态过滤
    Limit  int    // 最大返回数量
    Offset int    // 分页偏移量
}

// TaskList 任务列表响应
type TaskList struct {
    Tasks  []Task `json:"tasks"`
    Total  int    `json:"total"`
    Limit  int    `json:"limit"`
    Offset int    `json:"offset"`
}

// RunResult 任务执行结果
type RunResult struct {
    Task        Task        `json:"task"`
    Events      []Event     `json:"events"`
    Checkpoints []Checkpoint `json:"checkpoints"`
    DLQItems    []DLQItem   `json:"dlqItems"`
}
```

#### 检查点管理接口

```go
// CheckpointClient 提供检查点管理功能
type CheckpointClient interface {
    // List 列出任务的所有检查点
    List(ctx context.Context, taskID string, opts ListCheckpointsOptions) (*CheckpointList, error)

    // Get 获取检查点详情
    Get(ctx context.Context, taskID, checkpointID string) (*Checkpoint, error)

    // Restore 从检查点恢复任务
    Restore(ctx context.Context, taskID, checkpointID, reason string) (*Task, error)
}

// CheckpointType 检查点类型
type CheckpointType string

const (
    CheckpointTypeBeforeTransition CheckpointType = "before_transition"
    CheckpointTypeAfterTransition  CheckpointType = "after_transition"
)

// Checkpoint 表示任务检查点
type Checkpoint struct {
    ID          string         `json:"id"`
    TaskID      string         `json:"taskId"`
    Type        CheckpointType `json:"type"`
    State       string         `json:"state"`
    LastEventID string         `json:"lastEventId,omitempty"`
    CreatedAt   time.Time      `json:"createdAt"`
}

// ListCheckpointsOptions 列出检查点选项
type ListCheckpointsOptions struct {
    Type string // 按类型过滤
}

// CheckpointList 检查点列表响应
type CheckpointList struct {
    Checkpoints []Checkpoint `json:"checkpoints"`
}
```

#### 事件查询接口

```go
// EventClient 提供事件查询功能
type EventClient interface {
    // List 列出任务的所有事件
    List(ctx context.Context, taskID string, opts ListEventsOptions) (*EventList, error)

    // Query 查询全局事件
    Query(ctx context.Context, opts QueryEventsOptions) (*EventList, error)
}

// EventType 事件类型
type EventType string

const (
    EventTaskCreated       EventType = "task.created"
    EventTaskStarted       EventType = "task.started"
    EventTaskCompleted     EventType = "task.completed"
    EventTaskFailed        EventType = "task.failed"
    EventTaskRestored      EventType = "task.restored"
    EventTaskResumed       EventType = "task.resumed"
    EventStateTransitioned EventType = "state.transitioned"
    EventInvocationStarted EventType = "invocation.started"
    EventInvocationDone    EventType = "invocation.completed"
    EventInvocationFailed  EventType = "invocation.failed"
    EventLeaseAcquired     EventType = "lease.acquired"
    EventLeaseRenewed      EventType = "lease.renewed"
    EventLeaseReleased     EventType = "lease.released"
)

// Event 表示 Odyssey 事件
type Event struct {
        ID        string            `json:"id"`
    TaskID    string            `json:"taskId"`
    Type      EventType         `json:"type"`
    Payload   map[string]string `json:"payload"`
    CreatedAt time.Time         `json:"createdAt"`
}

// ListEventsOptions 列出事件选项
type ListEventsOptions struct {
    Type  string // 按类型过滤
    Limit int    // 最大返回数量
    After string // 分页游标
}

// QueryEventsOptions 查询事件选项
type QueryEventsOptions struct {
    StartTime time.Time // 开始时间
    EndTime   time.Time // 结束时间
    Type      string    // 按类型过滤
    Limit     int       // 最大返回数量
}

// EventList 事件列表响应
type EventList struct {
    Events     []Event `json:"events"`
    HasMore    bool    `json:"hasMore"`
    NextCursor string  `json:"nextCursor,omitempty"`
    Total      int     `json:"total,omitempty"`
}
```

#### 插件管理接口

```go
// PluginClient 提供插件管理功能
type PluginClient interface {
    // List 列出所有已注册插件
    List(ctx context.Context) (*PluginList, error)

    // Get 获取插件详情
    Get(ctx context.Context, pluginID string) (*PluginInfo, error)
}

// PluginInfo 插件信息
type PluginInfo struct {
    Manifest   PluginManifest `json:"manifest"`
    Definition FSMDefinition  `json:"definition"`
}

// PluginManifest 插件清单
type PluginManifest struct {
    ID          string `json:"id"`
    Name        string `json:"name"`
    Version     string `json:"version"`
    Description string `json:"description,omitempty"`
}

// FSMDefinition 状态机定义
type FSMDefinition struct {
    InitialState string       `json:"initialState"`
    States       []string     `json:"states"`
    Transitions  []Transition `json:"transitions"`
}

// Transition 状态转换
type Transition struct {
    From    string `json:"from"`
    To      string `json:"to"`
    Trigger string `json:"trigger"`
}

// PluginList 插件列表响应
type PluginList struct {
    Plugins []PluginManifest `json:"plugins"`
}
```

#### DLQ 管理接口

```go
// DLQClient 提供死信队列管理功能
type DLQClient interface {
    // List 列出任务的 DLQ 项目
    List(ctx context.Context, taskID string) (*DLQList, error)

    // Retry 重试 DLQ 项目
    Retry(ctx context.Context, taskID, itemID string) (*Task, error)
}

// DLQItem 死信队列项目
type DLQItem struct {
    ID        string    `json:"id"`
    TaskID    string    `json:"taskId"`
    State     string    `json:"state"`
    Error     string    `json:"error"`
    CreatedAt time.Time `json:"createdAt"`
}

// DLQList DLQ 列表响应
type DLQList struct {
    Items []DLQItem `json:"items"`
}
```

### 错误处理

```go
package odyssey

import "fmt"

// Error 是 SDK 错误接口
type Error interface {
    error
    Code() string
    StatusCode() int
}

// APIError 表示 API 错误
type APIError struct {
    Code       string            `json:"code"`
    Message    string            `json:"message"`
    Details    map[string]interface{} `json:"details,omitempty"`
    StatusCode int               `json:"-"`
}

func (e *APIError) Error() string {
    return fmt.Sprintf("odyssey: %s: %s", e.Code, e.Message)
}

// 预定义错误代码
const (
    ErrCodeNotFound     = "NOT_FOUND"
    ErrCodeBadRequest   = "BAD_REQUEST"
    ErrCodeConflict     = "CONFLICT"
    ErrCodeUnauthorized = "UNAUTHORIZED"
    ErrCodeInternal     = "INTERNAL_ERROR"
    ErrCodeTimeout      = "TIMEOUT"
)
```

### 使用示例

```go
package main

import (
    "context"
    "fmt"
    "log"
    "time"

    "github.com/odyssey-ai/odyssey/sdk/go"
)

func main() {
    // 创建客户端
    client, err := odyssey.NewClient(odyssey.Config{
        BaseURL: "http://localhost:8080/api/v1",
        APIKey:  "your-api-key",
        Timeout: 30 * time.Second,
        RetryConfig: &odyssey.RetryConfig{
            MaxRetries:        3,
            InitialBackoff:    100 * time.Millisecond,
            MaxBackoff:        5 * time.Second,
            BackoffMultiplier: 2.0,
        },
    })
    if err != nil {
        log.Fatal(err)
    }
    defer client.Close()

    ctx := context.Background()

    // 创建任务
    task, err := client.Tasks().Create(ctx, odyssey.CreateTaskRequest{
        PluginID: "example.hello-world",
        Input: map[string]string{
            "name": "world",
        },
    })
    if err != nil {
        log.Fatal(err)
    }
    fmt.Printf("Created task: %s\n", task.ID)

    // 执行任务
    result, err := client.Tasks().Run(ctx, task.ID)
    if err != nil {
        log.Fatal(err)
    }
    fmt.Printf("Task completed with status: %s\n", result.Task.Status)

    // 查询事件
    events, err := client.Events().List(ctx, task.ID, odyssey.ListEventsOptions{
        Limit: 100,
    })
    if err != nil {
        log.Fatal(err)
    }
    fmt.Printf("Total events: %d\n", len(events.Events))

    // 列出检查点
    checkpoints, err := client.Checkpoints().List(ctx, task.ID, odyssey.ListCheckpointsOptions{})
    if err != nil {
        log.Fatal(err)
    }
    fmt.Printf("Total checkpoints: %d\n", len(checkpoints.Checkpoints))
}
```

---

## Python SDK 设计

### 安装

```bash
pip install odyssey-ai
```

### 核心接口

#### 客户端配置

```python
from dataclasses import dataclass
from typing import Optional, List
from datetime import timedelta


@dataclass
class RetryConfig:
    """重试配置"""
    max_retries: int = 3
    initial_backoff: timedelta = timedelta(milliseconds=100)
    max_backoff: timedelta = timedelta(seconds=5)
    backoff_multiplier: float = 2.0
    retryable_status_codes: List[int] = None

    def __post_init__(self):
        if self.retryable_status_codes is None:
            self.retryable_status_codes = [408, 429, 500, 502, 503, 504]


@dataclass
class Config:
    """Odyssey 客户端配置"""
    base_url: str  # 例如: http://localhost:8080/api/v1
    api_key: Optional[str] = None
    token: Optional[str] = None
    timeout: timedelta = timedelta(seconds=30)
    retry_config: Optional[RetryConfig] = None
```

#### 客户端类

```python
from typing import Optional
from contextlib import asynccontextmanager


class OdysseyClient:
    """Odyssey SDK 主客户端"""

    def __init__(self, config: Config):
        self._config = config
        self._tasks: Optional[TaskClient] = None
        self._checkpoints: Optional[CheckpointClient] = None
        self._events: Optional[EventClient] = None
        self._plugins: Optional[PluginClient] = None
        self._dlq: Optional[DLQClient] = None

    @property
    def tasks(self) -> "TaskClient":
        """任务管理接口"""
        if self._tasks is None:
            self._tasks = TaskClient(self)
        return self._tasks

    @property
    def checkpoints(self) -> "CheckpointClient":
        """检查点管理接口"""
        if self._checkpoints is None:
            self._checkpoints = CheckpointClient(self)
        return self._checkpoints

    @property
    def events(self) -> "EventClient":
        """事件查询接口"""
        if self._events is None:
            self._events = EventClient(self)
        return self._events

    @property
    def plugins(self) -> "PluginClient":
        """插件管理接口"""
        if self._plugins is None:
            self._plugins = PluginClient(self)
        return self._plugins

    @property
    def dlq(self) -> "DLQClient":
        """DLQ 管理接口"""
        if self._dlq is None:
            self._dlq = DLQClient(self)
        return self._dlq

    async def close(self):
        """关闭客户端连接"""
        # 清理资源
        pass

    async def __aenter__(self):
        return self

    async def __aexit__(self, exc_type, exc_val, exc_tb):
        await self.close()
```

#### 任务管理接口

```python
from dataclasses import dataclass
from datetime import datetime
from typing import Dict, List, Optional, Any
from enum import Enum


class TaskStatus(str, Enum):
    """任务状态"""
    PENDING = "pending"
    RUNNING = "running"
    PAUSED = "paused"
    FAILED = "failed"
    DONE = "done"


@dataclass
class Task:
    """Odyssey 任务"""
    id: str
    plugin_id: str
    plugin_version: str
    status: TaskStatus
    current_state: str
    current_attempt: int
    input: Dict[str, str]
    created_at: datetime
    updated_at: datetime


@dataclass
class CreateTaskRequest:
    """创建任务请求"""
    plugin_id: str
    input: Optional[Dict[str, str]] = None


@dataclass
class TaskList:
    """任务列表响应"""
    tasks: List[Task]
    total: int
    limit: int
    offset: int


@dataclass
class RunResult:
    """任务执行结果"""
    task: Task
    events: List["Event"]
    checkpoints: List["Checkpoint"]
    dlq_items: List["DLQItem"]


class TaskClient:
    """任务管理客户端"""

    def __init__(self, client: OdysseyClient):
        self._client = client

    async def create(self, request: CreateTaskRequest) -> Task:
        """创建新任务

        示例:
            task = await client.tasks.create(CreateTaskRequest(
                plugin_id="example.hello-world",
                input={"name": "world"}
            ))
        """
        pass

    async def get(self, task_id: str) -> Task:
        """获取任务详情"""
        pass

    async def list(
        self,
        status: Optional[str] = None,
        limit: int = 100,
        offset: int = 0
    ) -> TaskList:
        """列出所有任务"""
        pass

    async def run(self, task_id: str) -> RunResult:
        """执行任务"""
        pass

    async def pause(self, task_id: str) -> Task:
        """暂停任务"""
        pass

    async def resume(self, task_id: str, reason: Optional[str] = None) -> Task:
        """恢复暂停的任务"""
        pass

    async def cancel(self, task_id: str) -> Task:
        """取消任务"""
        pass
```

#### 检查点管理接口

```python
from enum import Enum


class CheckpointType(str, Enum):
    """检查点类型"""
    BEFORE_TRANSITION = "before_transition"
    AFTER_TRANSITION = "after_transition"


@dataclass
class Checkpoint:
    """任务检查点"""
    id: str
    task_id: str
    type: CheckpointType
    state: str
    last_event_id: Optional[str]
    created_at: datetime


@dataclass
class CheckpointList:
    """检查点列表响应"""
    checkpoints: List[Checkpoint]


class CheckpointClient:
    """检查点管理客户端"""

    def __init__(self, client: OdysseyClient):
        self._client = client

    async def list(
        self,
        task_id: str,
        checkpoint_type: Optional[CheckpointType] = None
    ) -> CheckpointList:
        """列出任务的所有检查点"""
        pass

    async def get(self, task_id: str, checkpoint_id: str) -> Checkpoint:
        """获取检查点详情"""
        pass

    async def restore(
        self,
        task_id: str,
        checkpoint_id: str,
        reason: Optional[str] = None
    ) -> Task:
        """从检查点恢复任务"""
        pass
```

#### 事件查询接口

```python
from enum import Enum


class EventType(str, Enum):
    """事件类型"""
    TASK_CREATED = "task.created"
    TASK_STARTED = "task.started"
    TASK_COMPLETED = "task.completed"
    TASK_FAILED = "task.failed"
    TASK_RESTORED = "task.restored"
    TASK_RESUMED = "task.resumed"
    STATE_TRANSITIONED = "state.transitioned"
    INVOCATION_STARTED = "invocation.started"
    INVOCATION_COMPLETED = "invocation.completed"
    INVOCATION_FAILED = "invocation.failed"
    LEASE_ACQUIRED = "lease.acquired"
    LEASE_RENEWED = "lease.renewed"
    LEASE_RELEASED = "lease.released"


@dataclass
class Event:
    """Odyssey 事件"""
    id: str
    task_id: str
    type: EventType
    payload: Dict[str, str]
    created_at: datetime


@dataclass
class EventList:
    """事件列表响应"""
    events: List[Event]
    has_more: bool
    next_cursor: Optional[str]
    total: Optional[int]


class EventClient:
    """事件查询客户端"""

    def __init__(self, client: OdysseyClient):
        self._client = client

    async def list(
        self,
        task_id: str,
        event_type: Optional[EventType] = None,
        limit: int = 100,
        after: Optional[str] = None
    ) -> EventList:
        """列出任务的所有事件"""
        pass

    async def query(
        self,
        start_time: Optional[datetime] = None,
        end_time: Optional[datetime] = None,
        event_type: Optional[EventType] = None,
        limit: int = 100
    ) -> EventList:
        """查询全局事件"""
        pass
```

#### 插件管理接口

```python
@dataclass
class PluginManifest:
    """插件清单"""
    id: str
    name: str
    version: str
    description: Optional[str]


@dataclass
class Transition:
    """状态转换"""
    from_state: str
    to_state: str
    trigger: str


@dataclass
class FSMDefinition:
    """状态机定义"""
    initial_state: str
    states: List[str]
    transitions: List[Transition]


@dataclass
class PluginInfo:
    """插件信息"""
    manifest: PluginManifest
    definition: FSMDefinition


@dataclass
class PluginList:
    """插件列表响应"""
    plugins: List[PluginManifest]


class PluginClient:
    """插件管理客户端"""

    def __init__(self, client: OdysseyClient):
        self._client = client

    async def list(self) -> PluginList:
        """列出所有已注册插件"""
        pass

    async def get(self, plugin_id: str) -> PluginInfo:
        """获取插件详情"""
        pass
```

#### DLQ 管理接口

```python
@dataclass
class DLQItem:
    """死信队列项目"""
    id: str
    task_id: str
    state: str
    error: str
    created_at: datetime


@dataclass
class DLQList:
    """DLQ 列表响应"""
    items: List[DLQItem]


class DLQClient:
    """DLQ 管理客户端"""

    def __init__(self, client: OdysseyClient):
        self._client = client

    async def list(self, task_id: str) -> DLQList:
        """列出任务的 DLQ 项目"""
        pass

    async def retry(self, task_id: str, item_id: str) -> Task:
        """重试 DLQ 项目"""
        pass
```

### 错误处理

```python
class OdysseyError(Exception):
    """Odyssey SDK 基础错误"""

    def __init__(self, message: str, code: str, status_code: int = None):
        super().__init__(message)
        self.code = code
        self.status_code = status_code


class NotFoundError(OdysseyError):
    """资源不存在错误"""

    def __init__(self, message: str):
        super().__init__(message, "NOT_FOUND", 404)


class BadRequestError(OdysseyError):
    """请求参数错误"""

    def __init__(self, message: str):
        super().__init__(message, "BAD_REQUEST", 400)


class ConflictError(OdysseyError):
    """资源冲突错误"""

    def __init__(self, message: str):
        super().__init__(message, "CONFLICT", 409)


class UnauthorizedError(OdysseyError):
    """未授权错误"""

    def __init__(self, message: str):
        super().__init__(message, "UNAUTHORIZED", 401)


class TimeoutError(OdysseyError):
    """请求超时错误"""

    def __init__(self, message: str):
        super().__init__(message, "TIMEOUT", 408)
```

### 使用示例

```python
import asyncio
from datetime import timedelta
from odyssey_ai import OdysseyClient, Config, RetryConfig, CreateTaskRequest


async def main():
    # 创建客户端
    config = Config(
        base_url="http://localhost:8080/api/v1",
        api_key="your-api-key",
        timeout=timedelta(seconds=30),
        retry_config=RetryConfig(
            max_retries=3,
            initial_backoff=timedelta(milliseconds=100),
        )
    )

    async with OdysseyClient(config) as client:
        # 创建任务
        task = await client.tasks.create(CreateTaskRequest(
            plugin_id="example.hello-world",
            input={"name": "world"}
        ))
        print(f"Created task: {task.id}")

        # 执行任务
        result = await client.tasks.run(task.id)
        print(f"Task completed with status: {result.task.status}")

        # 查询事件
        events = await client.events.list(task.id, limit=100)
        print(f"Total events: {len(events.events)}")

        # 列出检查点
        checkpoints = await client.checkpoints.list(task.id)
        print(f"Total checkpoints: {len(checkpoints.checkpoints)}")


if __name__ == "__main__":
    asyncio.run(main())
```

---

## 设计原则

1. **一致性**: Go 和 Python SDK 保持相似的 API 结构和命名约定
2. **类型安全**: 使用强类型定义，提供编译时/静态类型检查
3. **错误处理**: 提供详细的错误信息和错误分类
4. **可扩展性**: 设计支持未来功能扩展的接口
5. **性能**: 支持连接池、异步操作和流式处理
6. **可观测性**: 内置日志、指标和追踪支持

---

## 版本策略

SDK 版本遵循 [Semantic Versioning](https://semver.org/) 规范：

- **主版本号**: 不兼容的 API 更改
- **次版本号**: 向后兼容的功能添加
- **修订号**: 向后兼容的问题修复

SDK 版本与 Odyssey 服务器 API 版本的对应关系：

| SDK 版本 | API 版本 | 兼容性 |
|---------|---------|--------|
| 0.1.x   | 0.1.0   | 完全兼容 |
| 0.2.x   | 0.1.0   | 向后兼容 |