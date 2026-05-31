import { useAppStore } from '@/stores/appStore';
import { t } from '@/stores/i18n';

export function TopBar() {
  const lang = useAppStore((s) => s.lang);
  const setLang = useAppStore((s) => s.setLang);
  const taskDetail = useAppStore((s) => s.taskDetail);
  const task = taskDetail?.task;
  const checkpoints = taskDetail?.checkpoints ?? [];
  const showToast = useAppStore((s) => s.showToast);

  const displayName = task?.Input?.title || task?.ID?.slice(0, 16) || t('runtimeOverview', lang);

  return (
    <header className="topbar">
      <div className="topbar-left">
        <h2 className="topbar-title">
          {task ? (
            <>
              <span className="mono" style={{ color: 'var(--muted)', fontSize: 13, fontWeight: 400 }}>
                {task.ID.slice(0, 8)}…
              </span>
              <span style={{ marginLeft: 8 }}>{displayName}</span>
            </>
          ) : (
            t('runtimeOverview', lang)
          )}
        </h2>
        {task && (
          <span className="tiny topbar-sub">
            {task.PluginID} · {task.CurrentState}
            <StatusBadgeInLine status={task.Status} />
          </span>
        )}
      </div>

      <div className="topbar-right">
        {task && (
          <div className="topbar-actions">
            {task.Status === 'pending' && (
              <button className="btn-primary" onClick={() => useAppStore.getState().runTask()}>
                {t('runSelected', lang)}
              </button>
            )}
            {task.Status === 'paused' && (
              <button className="btn-primary" onClick={() => useAppStore.getState().resumeTask()}>
                {t('resumeSelected', lang)}
              </button>
            )}
            {checkpoints.length > 0 && task.Status !== 'running' && (
              <button
                className="btn-ghost"
                onClick={() => {
                  const cp = checkpoints[checkpoints.length - 1];
                  if (cp) useAppStore.getState().restoreTask(cp.id);
                  else showToast(t('checkpointRequired', lang));
                }}
              >
                {t('restoreSelected', lang)}
              </button>
            )}
            {task.Status === 'failed' && (
              <button className="btn-ghost" onClick={() => useAppStore.getState().retryTask()}>
                {t('retrySelected', lang)}
              </button>
            )}
            {['pending', 'paused', 'failed'].includes(task.Status) && (
              <button className="btn-ghost" style={{ borderColor: 'var(--red)', color: 'var(--red)' }}
                onClick={() => useAppStore.getState().cancelTask()}>
                {t('cancelSelected', lang)}
              </button>
            )}
          </div>
        )}

        <select
          className="lang-switch"
          value={lang}
          onChange={(e) => setLang(e.target.value as 'zh' | 'en')}
          aria-label="Language"
        >
          <option value="zh">中文</option>
          <option value="en">English</option>
        </select>
      </div>
    </header>
  );
}

function StatusBadgeInLine({ status }: { status: string }) {
  const colors: Record<string, string> = {
    running: 'var(--green)',
    pending: 'var(--muted)',
    paused: 'var(--amber)',
    failed: 'var(--red)',
    canceled: 'var(--muted)',
    done: 'var(--green)',
  };
  return (
    <span className="pill" style={{ borderColor: 'transparent', background: colors[status] || 'transparent', color: status === 'running' || status === 'done' ? '#07120d' : undefined, marginLeft: 8 }}>
      {status}
    </span>
  );
}