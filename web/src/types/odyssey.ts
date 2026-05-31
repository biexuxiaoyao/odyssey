// ───── Core Domain Types ─────

export type TaskStatus = 'pending' | 'running' | 'paused' | 'failed' | 'canceled' | 'done' | 'archived';
export type NodeStatus = 'waiting' | 'active' | 'done' | 'failed' | 'canceled';
export type PluginStatus = 'enabled' | 'disabled';

export interface Task {
  ID: string;
  PluginID: string;
  PluginVersion: string;
  Status: TaskStatus;
  CurrentState: string;
  CurrentAttempt: number;
  Input: Record<string, string>;
  WorkflowID: string;
  Context: Record<string, unknown>;
  CurrentCheckpointID: string;
  CreatedAt: string;
  UpdatedAt: string;
}

export interface TaskSummary {
  ID: string;
  PluginID: string;
  PluginVersion: string;
  Status: TaskStatus;
  CurrentState: string;
  CurrentAttempt: number;
  Input: Record<string, string>;
  WorkflowID: string;
  CreatedAt: string;
  UpdatedAt: string;
  eventCount: number;
  checkpointCount: number;
  dlqCount: number;
  lastEventType: string;
  lastEventAt: string;
  progress: number;
}

export interface FSMDefinition {
  InitialState: string;
  States: string[];
  Transitions: Transition[];
  Version: string;
}

export interface Transition {
  From: string;
  To: string;
  Trigger: string;
  GuardNames: string[];
  Description: string;
}

export interface PluginView {
  id: string;
  name: string;
  version: string;
  description: string;
  definition: FSMDefinition;
}

export interface NodeView {
  id: string;
  label: string;
  role: string;
  avatar: string;
  description: string;
  status: NodeStatus;
  eventCount: number;
  startedAt: string | null;
  endedAt: string | null;
  durationMs: number | null;
}

export interface EdgeView {
  from: string;
  to: string;
  trigger: string;
  active: boolean;
}

export interface EventItem {
  ID: string;
  TaskID: string;
  Type: string;
  Payload: Record<string, string>;
  CausationID: string;
  CorrelationID: string;
  EventVersion: number;
  TraceID: string;
  ActorType: string;
  ActorID: string;
  CreatedAt: string;
}

export interface CheckpointItem {
  id: string;
  taskId: string;
  type: 'before_transition' | 'after_transition';
  state: string;
  lastEventId: string;
  lastSequenceNo: number;
  fsmVersion: string;
  pluginId: string;
  pluginVersion: string;
  knowledgeVersion: string;
  checksum: string;
  createdBy: string;
  createdAt: string;
}

export interface DLQItem {
  id: string;
  taskId: string;
  state: string;
  error: string;
  retryCount: number;
  owner: string;
  checkpointId: string;
  suggestedActions: SuggestedAction[];
  createdAt: string;
}

export interface SuggestedAction {
  action: 'retry' | 'pause' | 'cancel' | 'restore' | 'resolve';
  label: string;
  description: string;
}

export interface Invocation {
  Key: string;
  TaskID: string;
  State: string;
  Operation: string;
  InputHash: string;
  OutputHash: string;
  Status: 'started' | 'completed' | 'failed';
  Error: string;
  CreatedAt: string;
  CompletedAt: string;
}

export interface SideEffect {
  ID: string;
  InvocationKey: string;
  TaskID: string;
  Provider: string;
  OperationType: string;
  OperationName: string;
  Status: 'pending' | 'committed' | 'failed' | 'reconciled';
  ExternalRef: string;
  CreatedAt: string;
  CompletedAt: string | null;
}

export interface ArtifactItem {
  id: string;
  taskId: string;
  workflowId: string;
  type: 'json' | 'document' | 'code_patch' | 'image' | 'audio' | 'video' | 'binary' | 'other';
  name: string;
  path: string;
  checksum: string;
  sizeBytes: number;
  createdAt: string;
}

// ───── API Response Types ─────

export interface TaskDetail {
  task: Task;
  plugin: PluginView;
  progress: number;
  nodes: NodeView[];
  edges: EdgeView[];
  events: EventItem[];
  checkpoints: CheckpointItem[];
  dlq: DLQItem[];
  invocations: Invocation[];
  sideEffects: SideEffect[];
  artifacts: ArtifactItem[];
  eventCounts: Record<string, number>;
  stageStats: Record<string, StageStats>;
  designPackage: DesignDispatchPackage;
  run: RunInfo | null;
  generatedAt: string;
}

export interface StageStats {
  events: number;
  invocations: number;
  checkpoints: number;
  dlq: number;
  startedAt: string | null;
  endedAt: string | null;
}

export interface DesignDispatchPackage {
  taskId: string;
  pluginId: string;
  currentNode: string;
  brief: string;
  nodes: DesignNodeBrief[];
  tokens: Record<string, string>;
}

export interface DesignNodeBrief {
  id: string;
  role: string;
  status: string;
}

export interface RunInfo {
  taskId: string;
  startedAt: string;
  endedAt: string;
  status: 'running' | 'failed' | 'completed';
  error?: string;
}

export interface HealthReport {
  status: 'healthy' | 'degraded' | 'unhealthy';
  checks: HealthCheck[];
  tasks: number;
  registered: number;
  activeRuns: number;
  generatedAt: string;
  serverStarted: string;
}

export interface HealthCheck {
  Name: string;
  Status: string;
  Message: string;
  Duration: number;
  Timestamp: string;
}

export interface VersionInfo {
  version: string;
  buildTime: string;
  gitCommit: string;
  startedAt: string;
  uptimeSec: number;
  plugins: number;
  activeRuns: number;
  authRequired: boolean;
}

export interface SummaryResponse {
  taskCount: number;
  statusCount: Record<string, number>;
  activeRuns: number;
  plugins: number;
  updatedAt: string;
}

// ───── Workflow Types ─────

export interface WorkflowItem {
  id: string;
  templateId: string;
  status: 'pending' | 'running' | 'blocked' | 'completed' | 'failed' | 'canceled';
  rootTaskIds: string[];
  createdBy: string;
  createdAt: string;
  updatedAt: string;
}

export interface WorkflowEdge {
  id: string;
  workflowId: string;
  fromTaskId: string;
  toTaskId: string;
  type: 'depends_on' | 'produces_for' | 'review_blocks' | 'fallback_to';
  createdAt: string;
}

export interface WorkflowGraph {
  workflowId: string;
  edges: WorkflowEdge[];
}

export interface WorkflowProgress {
  workflowId: string;
  totalTasks: number;
  pendingTasks: number;
  runningTasks: number;
  completedTasks: number;
  failedTasks: number;
  blockedTasks: number;
  percentDone: number;
}

// ───── Review Types ─────

export interface ReviewItem {
  id: string;
  taskId: string;
  workflowId: string;
  status: 'requested' | 'approved' | 'rejected' | 'needs_revision' | 'expired' | 'cancelled';
  reviewer: string;
  reason: string;
  requestedBy: string;
  requestedAt: string;
  resolvedAt: string | null;
  resolvedBy: string;
  resolution: string;
}

// ───── Watcher Types ─────

export interface WatcherRule {
  id: string;
  name: string;
  description: string;
  eventTypes: string[];
  conditions: WatcherCondition[];
  actions: WatcherAction[];
  status: 'enabled' | 'disabled';
  createdAt: string;
  updatedAt: string;
}

export interface WatcherCondition {
  field: string;
  operator: 'equals' | 'not_equals' | 'contains' | 'regex';
  value: string;
}

export interface WatcherAction {
  type: 'create_task' | 'run_task' | 'request_review' | 'emit_notification';
  config: Record<string, string>;
}

export interface TriggerRecord {
  id: string;
  ruleId: string;
  ruleName: string;
  eventId: string;
  taskId: string;
  eventType: string;
  actionsTaken: string[];
  status: 'success' | 'failed' | 'error';
  error: string;
  triggeredAt: string;
}

// ───── SSE Event Types ─────

export type SSEEventType =
  | 'task.created'
  | 'task.completed'
  | 'task.failed'
  | 'task.resumed'
  | 'task.restored'
  | 'task.retried'
  | 'task.canceled'
  | 'task.recovered'
  | 'state.transitioned'
  | 'connected'
  | 'heartbeat';

export interface SSEEvent {
  event: SSEEventType;
  data: Record<string, string>;
}