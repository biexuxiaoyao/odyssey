import { useState, useEffect } from 'react';
import { useAppStore } from '@/stores/appStore';
import { t } from '@/stores/i18n';
import * as api from '@/api/client';
import type { WatcherRule, TriggerRecord } from '@/types/odyssey';

export function Watchers() {
  const lang = useAppStore((s) => s.lang);
  const [rules, setRules] = useState<WatcherRule[]>([]);
  const [triggers, setTriggers] = useState<TriggerRecord[]>([]);

  useEffect(() => {
    api.listWatcherRules().then((res) => setRules(res.rules)).catch(() => {});
    api.listTriggers().then((res) => setTriggers(res.triggers)).catch(() => {});
  }, []);

  return (
    <div className="page-surface">
      <div className="surface-head">
        <h3>{t('watchers', lang)}</h3>
        <span className="pill">{rules.length} rules</span>
      </div>
      <div className="surface-body">
        {rules.length === 0 ? (
          <div className="empty-state">No watcher rules configured</div>
        ) : (
          <div className="workflow-list">
            {rules.map((rule) => (
              <div key={rule.id} className="dlq-item">
                <div className="flex items-center justify-between">
                  <strong>{rule.name}</strong>
                  <span className={`pill ${rule.status === 'enabled' ? 'running' : ''}`}>
                    {rule.status}
                  </span>
                </div>
                {rule.description && <div className="tiny muted" style={{ marginTop: 4 }}>{rule.description}</div>}
                <div className="tiny" style={{ marginTop: 4 }}>
                  Events: {rule.eventTypes.join(', ')}
                </div>
                {rule.conditions.length > 0 && (
                  <div className="tiny" style={{ marginTop: 2 }}>
                    Conditions: {rule.conditions.map((c) => `${c.field} ${c.operator} ${c.value}`).join(', ')}
                  </div>
                )}
                <div className="tiny" style={{ marginTop: 2 }}>
                  Actions: {rule.actions.map((a) => a.type).join(', ')}
                </div>
              </div>
            ))}
          </div>
        )}
      </div>

      {triggers.length > 0 && (
        <>
          <div className="surface-head" style={{ marginTop: 16 }}>
            <h3>Trigger History</h3>
            <span className="pill">{triggers.length}</span>
          </div>
          <div className="surface-body">
            <div className="timeline">
              {triggers.slice(0, 20).map((tr) => (
                <div key={tr.id} className="event-row">
                  <div className="event-time tiny">{fmtTime(tr.triggeredAt)}</div>
                  <div>
                    <div className="event-type mono">{tr.eventType}</div>
                    <div className="event-payload mono">
                      Rule: {tr.ruleName} · Actions: {tr.actionsTaken.join(', ')}
                      {tr.error && ` · Error: ${tr.error}`}
                    </div>
                  </div>
                </div>
              ))}
            </div>
          </div>
        </>
      )}
    </div>
  );
}

function fmtTime(value?: string): string {
  if (!value) return '-';
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return '-';
  return d.toLocaleString();
}