import { useAppStore } from '@/stores/appStore';
import { t } from '@/stores/i18n';
import { useNavigate } from 'react-router-dom';
import { Tooltip } from '@/components/Tooltip';

export function Dashboard() {
  const lang = useAppStore((s) => s.lang);
  const summary = useAppStore((s) => s.summary);
  const health = useAppStore((s) => s.health);
  const tasks = useAppStore((s) => s.tasks);
  const selectTask = useAppStore((s) => s.selectTask);
  const navigate = useNavigate();

  const counts = summary?.statusCount ?? {};
  const healthStatus = health?.status ?? 'unknown';

  return (
    <div className="dashboard">
      {/* Summary Band */}
      <section className="summary-band">
        <Tooltip text={t('statTotal', lang)} side="bottom">
          <div className="stat-card">
            <strong>{summary?.taskCount ?? 0}</strong>
            <span className="tiny">{t('tasksLower', lang)}</span>
          </div>
        </Tooltip>
        <Tooltip text={t('statRunning', lang)} side="bottom">
          <div className="stat-card">
            <strong style={{ color: 'var(--green)' }}>{counts.running ?? 0}</strong>
            <span className="tiny">{t('runningLower', lang)}</span>
          </div>
        </Tooltip>
        <Tooltip text={t('statDone', lang)} side="bottom">
          <div className="stat-card">
            <strong style={{ color: 'var(--green)' }}>{counts.done ?? 0}</strong>
            <span className="tiny">{t('doneLower', lang)}</span>
          </div>
        </Tooltip>
        <Tooltip text={t('statFailed', lang)} side="bottom">
          <div className="stat-card">
            <strong style={{ color: 'var(--red)' }}>{counts.failed ?? 0}</strong>
            <span className="tiny">{t('failedLower', lang)}</span>
          </div>
        </Tooltip>
      </section>

      {/* Health + Recent Tasks */}
      <div className="dashboard-grid">
        <section className="surface">
          <div className="surface-head">
            <h3>{t('tasks', lang)}</h3>
            <span className="pill">{tasks.length}</span>
          </div>
          <div className="surface-body">
            {tasks.length === 0 ? (
              <div className="empty-state">{t('emptyWorkspace', lang)}</div>
            ) : (
              <table className="task-table">
                <thead>
                  <tr>
                    <th><Tooltip text={t('thId', lang)} side="bottom">ID</Tooltip></th>
                    <th><Tooltip text={t('thTitle', lang)} side="bottom">{t('taskTitle', lang)}</Tooltip></th>
                    <th><Tooltip text={t('thPlugin', lang)} side="bottom">{t('plugin', lang)}</Tooltip></th>
                    <th><Tooltip text={t('thStatus', lang)} side="bottom">Status</Tooltip></th>
                    <th><Tooltip text={t('thState', lang)} side="bottom">State</Tooltip></th>
                    <th><Tooltip text={t('thEvents', lang)} side="bottom">Events</Tooltip></th>
                    <th><Tooltip text={t('thCheckpoints', lang)} side="bottom">CP</Tooltip></th>
                    <th><Tooltip text={t('thDlq', lang)} side="bottom">DLQ</Tooltip></th>
                  </tr>
                </thead>
                <tbody>
                  {tasks.slice(0, 20).map((task) => (
                    <tr
                      key={task.ID}
                      onClick={() => {
                        selectTask(task.ID);
                        navigate(`/tasks/${task.ID}`);
                      }}
                      className="task-row"
                    >
                      <td className="mono">{task.ID.slice(0, 12)}</td>
                      <td>{task.Input?.title || '-'}</td>
                      <td className="tiny">{task.PluginID}</td>
                      <td><StatusBadgeInline status={task.Status} /></td>
                      <td className="mono tiny">{task.CurrentState}</td>
                      <td className="mono tiny">{task.eventCount}</td>
                      <td className="mono tiny">{task.checkpointCount}</td>
                      <td className="mono tiny" style={{ color: task.dlqCount > 0 ? 'var(--red)' : undefined }}>
                        {task.dlqCount}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </div>
        </section>

        <section className="surface">
          <div className="surface-head">
            <Tooltip text={t('healthChecks', lang)} side="bottom"><h3>{t('health', lang)}</h3></Tooltip>
            <span className={`pill ${healthStatus === 'healthy' ? 'running' : 'failed'}`}>
              {healthStatus}
            </span>
          </div>
          <div className="surface-body">
            <div className="kv-panel">
              <div className="kv-row">
                <span>{t('tasksLower', lang)}</span>
                <span className="mono">{health?.tasks ?? '-'}</span>
              </div>
              <div className="kv-row">
                <span>{t('runningLower', lang)}</span>
                <span className="mono">{health?.activeRuns ?? '-'}</span>
              </div>
              <div className="kv-row">
                <span>{t('plugin', lang)}</span>
                <span className="mono">{health?.registered ?? '-'}</span>
              </div>
            </div>
            {health?.checks?.map((check) => (
              <div key={check.Name} className="health-check">
                <span className="tiny">{check.Name}</span>
                <span className={`pill ${check.Status === 'healthy' ? 'running' : 'failed'}`} style={{ fontSize: 10 }}>
                  {check.Status}
                </span>
              </div>
            ))}
          </div>
        </section>
      </div>
    </div>
  );
}

function StatusBadgeInline({ status }: { status: string }) {
  const colors: Record<string, string> = {
    running: 'var(--green)',
    pending: 'var(--muted)',
    paused: 'var(--amber)',
    failed: 'var(--red)',
    canceled: 'var(--muted)',
    done: 'var(--green)',
  };
  return (
    <span className="pill" style={{
      borderColor: colors[status] || 'var(--line)',
      color: colors[status] || 'var(--muted)',
      fontSize: 11,
    }}>
      {status}
    </span>
  );
}