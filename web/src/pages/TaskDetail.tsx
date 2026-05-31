import { useEffect, useState } from 'react';
import { useParams } from 'react-router-dom';
import { useAppStore } from '@/stores/appStore';
import { StatusBadge } from '@/components/StatusBadge';
import { Tooltip } from '@/components/Tooltip';
import { t } from '@/stores/i18n';
import type { TaskDetail as TaskDetailType, EventItem, CheckpointItem, Invocation, SideEffect, ArtifactItem } from '@/types/odyssey';

export function TaskDetail() {
  const { id } = useParams<{ id: string }>();
  const lang = useAppStore((s) => s.lang);
  const taskDetail = useAppStore((s) => s.taskDetail);
  const selectTask = useAppStore((s) => s.selectTask);

  const [activeTab, setActiveTab] = useState<'timeline' | 'checkpoints' | 'invocations' | 'artifacts'>('timeline');

  useEffect(() => {
    if (id) selectTask(id);
  }, [id]);

  if (!taskDetail) {
    return (
      <div className="loading-state">
        <div className="spinner" />
        <span className="tiny">Loading task {id?.slice(0, 12)}…</span>
      </div>
    );
  }

  const { task, plugin, progress, nodes, events, checkpoints, dlq, invocations, sideEffects, artifacts } = taskDetail;

  return (
    <div className="task-detail">
      {/* Hero Card */}
      <section className="hero-card">
        <div className="hero-card-head">
          <div>
            <Tooltip text={t('taskNameTooltip', lang)} side="right"><h3>{task.Input?.title || task.ID}</h3></Tooltip>
            <div className="tiny muted mono">
              {task.ID} · {plugin.name}@{plugin.version}
            </div>
          </div>
          <StatusBadge status={task.Status} lang={lang} />
        </div>

        {/* Progress Bar */}
        <div className="progress-band">
          <div className="meter">
            <span style={{ width: `${Math.round(progress * 100)}%` }} />
          </div>
          <span className="tiny">
            {Math.round(progress * 100)}% · {events.length} events · {checkpoints.length} checkpoints
          </span>
        </div>

        {/* FSM Node Grid */}
        <div className="node-grid">
          {nodes.map((node) => (
            <article key={node.id} className={`node-card ${node.status}`}>
              <div className="node-card-head">
                <div className={`node-avatar ${node.avatar}`}>
                  <span />
                </div>
                <div>
                  <h4 className="node-card-title">{node.label}</h4>
                  <div className="node-card-role tiny">{node.role}</div>
                </div>
              </div>
              <p className="node-card-desc">{node.description}</p>
              <div className="node-card-foot">
                <span className={`pill node-${node.status}`}>{node.status}</span>
                <span className="pill">{node.eventCount} events</span>
                {node.durationMs != null && (
                  <span className="pill">{node.durationMs}ms</span>
                )}
              </div>
            </article>
          ))}
        </div>
      </section>

      {/* Split: Timeline + Checkpoints + Tabs */}
      <section className="split-section">
        {/* Tab Bar */}
        <div className="tab-bar">
          {(['timeline', 'checkpoints', 'invocations', 'artifacts'] as const).map((tab) => (
            <button
              key={tab}
              className={`tab-btn ${activeTab === tab ? 'active' : ''}`}
              onClick={() => setActiveTab(tab)}
            >
              {tab === 'timeline' && <Tooltip text={t('timelineTooltip', lang)} side="bottom">{`Timeline (${events.length})`}</Tooltip>}
              {tab === 'checkpoints' && <Tooltip text={t('checkpointsTooltip', lang)} side="bottom">{`Checkpoints (${checkpoints.length})`}</Tooltip>}
              {tab === 'invocations' && <Tooltip text={t('invocationsTooltip', lang)} side="bottom">{`Invocations (${invocations.length})`}</Tooltip>}
              {tab === 'artifacts' && <Tooltip text={t('artifactsTooltip', lang)} side="bottom">{`Artifacts (${artifacts.length})`}</Tooltip>}
            </button>
          ))}
        </div>

        {/* Tab Content */}
        <div className="tab-content">
          {activeTab === 'timeline' && <EventTimeline events={events} />}
          {activeTab === 'checkpoints' && <CheckpointList checkpoints={checkpoints} />}
          {activeTab === 'invocations' && <InvocationList invocations={invocations} sideEffects={sideEffects} />}
          {activeTab === 'artifacts' && <ArtifactList artifacts={artifacts} />}
        </div>
      </section>

      {/* DLQ Section */}
      {dlq.length > 0 && (
        <section className="surface">
          <div className="surface-head">
            <Tooltip text={t('dlqTooltip', lang)} side="bottom"><h3>DLQ</h3></Tooltip>
            <span className="pill failed">{dlq.length}</span>
          </div>
          <div className="surface-body">
            <div className="dlq-list">
              {dlq.map((item) => (
                <div key={item.id} className="dlq-item">
                  <div>
                    <strong className="mono tiny">{shortId(item.id)}</strong>
                    <span className="tiny muted"> · {item.state}</span>
                    <span className="tiny muted"> · {fmtTime(item.createdAt)}</span>
                  </div>
                  <div className="dlq-error mono">{item.error}</div>
                  <div className="dlq-actions">
                    <button className="btn-ghost btn-sm" onClick={() => {
                      useAppStore.getState().retryTask();
                    }}>
                      Retry
                    </button>
                  </div>
                </div>
              ))}
            </div>
          </div>
        </section>
      )}
    </div>
  );
}

// ───── Event Timeline ─────

function EventTimeline({ events }: { events: EventItem[] }) {
  const recent = [...events].reverse().slice(0, 80);
  return (
    <div className="timeline">
      {recent.length === 0 ? (
        <div className="empty-state">No events yet</div>
      ) : (
        recent.map((evt) => (
          <div key={evt.ID} className="event-row">
            <div className="event-time tiny">{fmtTime(evt.CreatedAt)}</div>
            <div>
              <div className="event-type mono">{evt.Type}</div>
              <div className="event-payload mono">
                {JSON.stringify(evt.Payload)}
              </div>
            </div>
          </div>
        ))
      )}
    </div>
  );
}

// ───── Checkpoint List ─────

function CheckpointList({ checkpoints }: { checkpoints: CheckpointItem[] }) {
  const recent = [...checkpoints].reverse().slice(0, 40);
  return (
    <div className="timeline">
      {recent.length === 0 ? (
        <div className="empty-state">No checkpoints</div>
      ) : (
        recent.map((cp) => (
          <div key={cp.id} className="event-row">
            <div className="event-time tiny">{fmtTime(cp.createdAt)}</div>
            <div>
              <div className="event-type mono">
                {cp.state} · {cp.type}
              </div>
              <div className="event-payload mono">
                checkpoint={shortId(cp.id)} last_event={shortId(cp.lastEventId)}
                {cp.checksum && ` · checksum=${cp.checksum.slice(0, 12)}`}
              </div>
            </div>
          </div>
        ))
      )}
    </div>
  );
}

// ───── Invocation + SideEffect List ─────

function InvocationList({ invocations, sideEffects }: { invocations: Invocation[]; sideEffects: SideEffect[] }) {
  return (
    <div className="split-inline">
      <div>
        <h4 className="section-subhead">Invocations ({invocations.length})</h4>
        <div className="timeline">
          {invocations.length === 0 ? (
            <div className="empty-state">No invocations</div>
          ) : (
            [...invocations].reverse().slice(0, 40).map((inv) => (
              <div key={inv.Key} className="event-row">
                <div className="event-time tiny">{fmtTime(inv.CreatedAt)}</div>
                <div>
                  <div className="event-type mono">{inv.Operation}</div>
                  <div className="event-payload mono">
                    {inv.State} · {inv.Status}
                    {inv.Error && ` · error: ${inv.Error}`}
                  </div>
                </div>
              </div>
            ))
          )}
        </div>
      </div>
      <div>
        <h4 className="section-subhead">Side Effects ({sideEffects.length})</h4>
        <div className="timeline">
          {sideEffects.length === 0 ? (
            <div className="empty-state">No side effects</div>
          ) : (
            sideEffects.slice(0, 20).map((se) => (
              <div key={se.ID} className="event-row">
                <div className="event-time tiny">{fmtTime(se.CreatedAt)}</div>
                <div>
                  <div className="event-type mono">{se.OperationType}</div>
                  <div className="event-payload mono">
                    {se.Provider} · {se.Status}
                    {se.ExternalRef && ` · ${se.ExternalRef}`}
                  </div>
                </div>
              </div>
            ))
          )}
        </div>
      </div>
    </div>
  );
}

// ───── Artifact List ─────

function ArtifactList({ artifacts }: { artifacts: ArtifactItem[] }) {
  return (
    <div className="timeline">
      {artifacts.length === 0 ? (
        <div className="empty-state">No artifacts</div>
      ) : (
        artifacts.map((art) => (
          <div key={art.id} className="event-row">
            <div className="event-time tiny">{fmtTime(art.createdAt)}</div>
            <div>
              <div className="event-type">{art.name}</div>
              <div className="event-payload mono">
                {art.type} · {art.sizeBytes} bytes · {shortId(art.checksum)}
              </div>
            </div>
          </div>
        ))
      )}
    </div>
  );
}

// ───── Inspector (exported for right panel) ─────

export function TaskInspector({ detail }: { detail: TaskDetailType }) {
  const lang = useAppStore((s) => s.lang);
  const { task } = detail;

  return (
    <div className="inspector">
      <div className="panel">
        <div className="panel-header">
          <Tooltip text={t('taskFieldsTooltip', lang)} side="bottom"><span className="panel-title">Task Fields</span></Tooltip>
        </div>
        <div className="kv-panel">
          <KVRow label="ID" value={task.ID} mono tooltip={t('fieldIdTooltip', lang)} />
          <KVRow label="Plugin" value={`${task.PluginID}@${task.PluginVersion}`} mono tooltip={t('fieldPluginTooltip', lang)} />
          <KVRow label="Status" value={task.Status} tooltip={t('fieldStatusTooltip', lang)} />
          <KVRow label="State" value={task.CurrentState} mono tooltip={t('fieldStateTooltip', lang)} />
          <KVRow label="Attempt" value={String(task.CurrentAttempt)} mono tooltip={t('fieldAttemptTooltip', lang)} />
          <KVRow label="Created" value={fmtTime(task.CreatedAt)} tooltip={t('fieldCreatedTooltip', lang)} />
          <KVRow label="Updated" value={fmtTime(task.UpdatedAt)} tooltip={t('fieldUpdatedTooltip', lang)} />
          {task.WorkflowID && <KVRow label="Workflow" value={task.WorkflowID} mono />}
        </div>
      </div>

      <div className="panel">
        <div className="panel-header">
          <Tooltip text={t('designDispatchTooltip', lang)} side="bottom"><span className="panel-title">Design Handoff</span></Tooltip>
        </div>
        <pre className="codebox">
          {JSON.stringify(detail.designPackage, null, 2)}
        </pre>
      </div>

      <div className="panel">
        <div className="panel-header">
          <Tooltip text={t('dlqInspectorTooltip', lang)} side="bottom"><span className="panel-title">DLQ</span></Tooltip>
        </div>
        <pre className="codebox">
          {detail.dlq.length > 0
            ? JSON.stringify(detail.dlq.map((i) => ({ id: i.id, state: i.state, error: i.error })), null, 2)
            : '[]'}
        </pre>
      </div>
    </div>
  );
}

function KVRow({ label, value, mono, tooltip }: { label: string; value: string; mono?: boolean; tooltip?: string }) {
  return (
    <div className="kv-row">
      <span className="tiny">{tooltip ? <Tooltip text={tooltip} side="left">{label}</Tooltip> : label}</span>
      <span className={mono ? 'mono' : ''}>{value}</span>
    </div>
  );
}

// ───── Utility ─────

function shortId(id?: string): string {
  if (!id) return '-';
  return id.length > 16 ? id.slice(0, 10) + '…' + id.slice(-4) : id;
}

function fmtTime(value?: string): string {
  if (!value) return '-';
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return '-';
  return d.toLocaleString();
}