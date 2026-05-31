import type {
  TaskSummary,
  TaskDetail,
  PluginView,
  HealthReport,
  SummaryResponse,
  VersionInfo,
  WorkflowItem,
  WorkflowGraph,
  WorkflowProgress,
  ReviewItem,
  WatcherRule,
  TriggerRecord,
  ArtifactItem,
} from '@/types/odyssey';

const BASE = '';

function apiKey(): string {
  return localStorage.getItem('odyssey.apiKey') || '';
}

async function request<T>(path: string, options: RequestInit = {}): Promise<T> {
  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
    ...(options.headers as Record<string, string>),
  };
  const key = apiKey();
  if (key) headers['X-API-Key'] = key;

  const res = await fetch(`${BASE}${path}`, { ...options, headers });
  if (!res.ok) {
    const body = await res.json().catch(() => ({ error: res.statusText }));
    throw new Error(body.error || `HTTP ${res.status}`);
  }
  return res.json();
}

// ───── System ─────

export function getVersion(): Promise<VersionInfo> {
  return request('/api/version');
}

export function getHealth(): Promise<HealthReport> {
  return request('/health/detailed');
}

// ───── Plugins ─────

export function listPlugins(): Promise<{ plugins: PluginView[] }> {
  return request('/api/plugins');
}

// ───── Tasks ─────

export interface TaskListParams {
  status?: string;
  plugin?: string;
  limit?: number;
  offset?: number;
  sort?: string;
}

export function listTasks(params: TaskListParams = {}): Promise<{ tasks: TaskSummary[] }> {
  const qs = new URLSearchParams();
  if (params.status) qs.set('status', params.status);
  if (params.plugin) qs.set('plugin', params.plugin);
  if (params.limit) qs.set('limit', String(params.limit));
  if (params.offset) qs.set('offset', String(params.offset));
  if (params.sort) qs.set('sort', params.sort);
  const q = qs.toString();
  return request(`/api/tasks${q ? `?${q}` : ''}`);
}

export function getTaskDetail(taskId: string): Promise<TaskDetail> {
  return request(`/api/tasks/${encodeURIComponent(taskId)}`);
}

export function createTask(pluginId: string, input: Record<string, string>, run = true): Promise<TaskDetail> {
  return request('/api/tasks', {
    method: 'POST',
    body: JSON.stringify({ pluginId, input, run }),
  });
}

export function runTask(taskId: string): Promise<unknown> {
  return request(`/api/tasks/${encodeURIComponent(taskId)}/run`, { method: 'POST', body: '{}' });
}

export function resumeTask(taskId: string, reason = 'console resume'): Promise<TaskDetail> {
  return request(`/api/tasks/${encodeURIComponent(taskId)}/resume`, {
    method: 'POST',
    body: JSON.stringify({ reason }),
  });
}

export function restoreTask(taskId: string, checkpointId: string, reason = 'console restore'): Promise<TaskDetail> {
  return request(`/api/tasks/${encodeURIComponent(taskId)}/restore`, {
    method: 'POST',
    body: JSON.stringify({ checkpointId, reason }),
  });
}

export function retryTask(taskId: string, reason = 'console retry'): Promise<TaskDetail> {
  return request(`/api/tasks/${encodeURIComponent(taskId)}/retry`, {
    method: 'POST',
    body: JSON.stringify({ reason }),
  });
}

export function cancelTask(taskId: string, reason = 'console cancel'): Promise<TaskDetail> {
  return request(`/api/tasks/${encodeURIComponent(taskId)}/cancel`, {
    method: 'POST',
    body: JSON.stringify({ reason }),
  });
}

// ───── Summary ─────

export function getSummary(): Promise<SummaryResponse> {
  return request('/api/summary');
}

// ───── DLQ ─────

export function retryDLQItem(taskId: string, itemId: string, reason = 'console dlq retry'): Promise<TaskDetail> {
  return request(`/api/tasks/${encodeURIComponent(taskId)}/dlq/${encodeURIComponent(itemId)}`, {
    method: 'POST',
    body: JSON.stringify({ reason }),
  });
}

// ───── Workflows ─────

export function listWorkflows(): Promise<{ workflows: WorkflowItem[] }> {
  return request('/api/workflows');
}

export function getWorkflow(id: string): Promise<WorkflowItem> {
  return request(`/api/workflows/${encodeURIComponent(id)}`);
}

export function getWorkflowGraph(id: string): Promise<WorkflowGraph> {
  return request(`/api/workflows/${encodeURIComponent(id)}/graph`);
}

export function getWorkflowProgress(id: string): Promise<WorkflowProgress> {
  return request(`/api/workflows/${encodeURIComponent(id)}/progress`);
}

// ───── Reviews ─────

export function listReviews(): Promise<{ reviews: ReviewItem[] }> {
  return request('/api/reviews');
}

// ───── Watchers ─────

export function listWatcherRules(): Promise<{ rules: WatcherRule[] }> {
  return request('/api/watchers/rules');
}

export function listTriggers(ruleId?: string): Promise<{ triggers: TriggerRecord[]; total: number }> {
  const qs = ruleId ? `?rule=${encodeURIComponent(ruleId)}` : '';
  return request(`/api/watchers/triggers${qs}`);
}

// ───── Artifacts ─────

export function listArtifacts(taskId: string): Promise<{ artifacts: ArtifactItem[] }> {
  return request(`/api/tasks/${encodeURIComponent(taskId)}/artifacts`);
}

// ───── SSE ─────

export function createSSEConnection(): EventSource {
  const key = apiKey();
  const url = `${BASE}/api/events/stream${key ? `?api_key=${encodeURIComponent(key)}` : ''}`;
  return new EventSource(url);
}