import { Link, useLocation, useNavigate } from 'react-router-dom';
import { useAppStore } from '@/stores/appStore';
import { t } from '@/stores/i18n';
import { StatusBadge } from './StatusBadge';
import { Tooltip } from './Tooltip';
import { useEffect, useState } from 'react';

const navItems = [
  { path: '/dashboard', icon: '◉', key: 'overview' },
  { path: '/workflows', icon: '⊞', key: 'workflows' },
  { path: '/reviews', icon: '◎', key: 'reviews' },
  { path: '/watchers', icon: '◈', key: 'watchers' },
];

export function Sidebar() {
  const location = useLocation();
  const navigate = useNavigate();
  const lang = useAppStore((s) => s.lang);
  const tasks = useAppStore((s) => s.tasks);
  const selectedTaskId = useAppStore((s) => s.selectedTaskId);
  const plugins = useAppStore((s) => s.plugins);
  const selectTask = useAppStore((s) => s.selectTask);
  const createAndRun = useAppStore((s) => s.createAndRun);
  const showToast = useAppStore((s) => s.showToast);

  const [pluginId, setPluginId] = useState('');
  const [title, setTitle] = useState('');
  const [failAt, setFailAt] = useState('');

  useEffect(() => {
    if (plugins.length > 0 && !pluginId) {
      setPluginId(plugins[0].id);
      setTitle(t('defaultTaskName', lang));
    }
  }, [plugins]);

  const handleCreate = () => {
    const input: Record<string, string> = { title, message: title };
    if (failAt) input.fail_at = failAt;
    createAndRun(pluginId, input);
  };

  return (
    <aside className="sidebar">
      {/* Brand */}
      <div className="sidebar-brand">
        <Link to="/dashboard" className="sidebar-logo">
          <span className="brand-mark">O</span>
          <div>
            <h1>{t('brandTitle', lang)}</h1>
            <p className="tiny">{t('brandSubtitle', lang)}</p>
          </div>
        </Link>
      </div>

      {/* Nav */}
      <nav className="sidebar-nav">
        {navItems.map((item) => (
          <Tooltip key={item.path} text={
            item.path === '/dashboard' ? t('navOverview', lang) :
            item.path === '/workflows' ? t('navWorkflows', lang) :
            item.path === '/reviews' ? t('navReviews', lang) :
            t('navWatchers', lang)
          } side="right">
            <Link
              to={item.path}
              className={`sidebar-nav-item ${location.pathname.startsWith(item.path) ? 'active' : ''}`}
            >
              <span className="nav-icon">{item.icon}</span>
              <span>{t(item.key, lang)}</span>
            </Link>
          </Tooltip>
        ))}
      </nav>

      {/* Create Task Panel */}
      <div className="sidebar-panel">
        <div className="panel-header">
          <span className="panel-title">{t('launch', lang)}</span>
          <span className="pill" id="activeRuns">
            {t('activeRuns', lang, { count: 0 })}
          </span>
        </div>

        <div className="field">
          <label className="field-label">{t('plugin', lang)}</label>
          <select
            value={pluginId}
            onChange={(e) => setPluginId(e.target.value)}
          >
            {plugins.map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}
              </option>
            ))}
          </select>
        </div>

        <div className="field">
          <label className="field-label">{t('taskTitle', lang)}</label>
          <input
            value={title}
            onChange={(e) => setTitle(e.target.value)}
          />
        </div>

        <div className="field">
          <label className="field-label">{t('failAtState', lang)}</label>
          <input
            value={failAt}
            onChange={(e) => setFailAt(e.target.value)}
            placeholder="running / batch_0050"
          />
        </div>

        <div className="sidebar-actions">
          <button className="btn-primary" onClick={handleCreate}>
            {t('createRun', lang)}
          </button>
          <button className="btn-ghost" onClick={() => {
            useAppStore.getState().refreshAll();
            showToast(t('refreshed', lang));
          }}>
            {t('refresh', lang)}
          </button>
        </div>
      </div>

      {/* Task List */}
      <div className="sidebar-panel grow">
        <div className="panel-header">
          <span className="panel-title">{t('tasks', lang)}</span>
          <span className="pill">{tasks.length}</span>
        </div>
        <div className="task-list">
          {tasks.length === 0 ? (
            <div className="empty-state">{t('noTasks', lang)}</div>
          ) : (
            tasks.map((task) => (
              <button
                key={task.ID}
                className={`task-item ${task.ID === selectedTaskId ? 'active' : ''}`}
                onClick={() => {
                  selectTask(task.ID);
                  navigate(`/tasks/${task.ID}`);
                }}
              >
                <div className="task-item-info">
                  <div className="task-item-name truncate">
                    {task.Input?.title || task.ID.slice(0, 12)}
                  </div>
                  <div className="task-item-meta tiny truncate">
                    <span className="mono">{shortId(task.ID)}</span>
                    <span> · {task.CurrentState}</span>
                    <span> · {Math.round(task.progress * 100)}%</span>
                  </div>
                </div>
                <StatusBadge status={task.Status} />
              </button>
            ))
          )}
        </div>
      </div>

      {/* API Key Management */}
      <div className="sidebar-panel" style={{ borderTop: '1px solid var(--line)', borderBottom: 'none' }}>
        <div className="panel-header">
          <span className="panel-title">API Key</span>
          <span
            className="pill"
            style={{ cursor: 'pointer' }}
            onClick={() => {
              localStorage.removeItem('odyssey.apiKey');
              showToast(t('apiKeyCleared', lang));
            }}
            title={t('clearKey', lang)}
          >
            ✕
          </span>
        </div>
        <AuthKeyInput />
      </div>
    </aside>
  );
}

function shortId(id: string): string {
  if (!id) return '-';
  return id.length > 16 ? id.slice(0, 10) + '…' + id.slice(-4) : id;
}

function AuthKeyInput() {
  const [key, setKey] = useState(() => {
    try { return localStorage.getItem('odyssey.apiKey') || ''; } catch { return ''; }
  });

  return (
    <div style={{ display: 'flex', gap: 6, alignItems: 'center' }}>
      <input
        type="text"
        value={key}
        onChange={(e) => {
          const val = e.target.value;
          setKey(val);
          const trimmed = val.trim();
          if (trimmed) localStorage.setItem('odyssey.apiKey', trimmed);
          else localStorage.removeItem('odyssey.apiKey');
        }}
        placeholder="odk_..."
        style={{
          flex: 1, minHeight: 28, fontSize: 10, fontFamily: 'var(--font-mono)',
          border: '1px solid var(--line)', borderRadius: 5,
          background: 'var(--ink)', color: 'var(--paper)',
          padding: '0 8px', outline: 'none',
        }}
      />
    </div>
  );
}