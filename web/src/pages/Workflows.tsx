import { useState, useEffect } from 'react';
import { useAppStore } from '@/stores/appStore';
import { t } from '@/stores/i18n';
import * as api from '@/api/client';
import type { WorkflowItem, WorkflowGraph as WorkflowGraphType, WorkflowProgress } from '@/types/odyssey';
import { WorkflowGraphView } from '@/components/WorkflowGraph';

export function Workflows() {
  const lang = useAppStore((s) => s.lang);
  const [workflows, setWorkflows] = useState<WorkflowItem[]>([]);
  const [selectedWf, setSelectedWf] = useState<WorkflowItem | null>(null);
  const [graph, setGraph] = useState<WorkflowGraphType | null>(null);
  const [progress, setProgress] = useState<WorkflowProgress | null>(null);

  useEffect(() => {
    api.listWorkflows().then((res) => setWorkflows(res.workflows)).catch(() => {});
  }, []);

  useEffect(() => {
    if (!selectedWf) return;
    Promise.all([
      api.getWorkflowGraph(selectedWf.id).then(setGraph).catch(() => {}),
      api.getWorkflowProgress(selectedWf.id).then(setProgress).catch(() => {}),
    ]);
  }, [selectedWf]);

  return (
    <div className="page-surface">
      <div className="surface-head">
        <h3>{t('workflows', lang)}</h3>
        <span className="pill">{workflows.length}</span>
      </div>
      <div className="surface-body">
        {workflows.length === 0 ? (
          <div className="empty-state">No workflows yet</div>
        ) : (
          <div className="workflow-list">
            {workflows.map((wf) => (
              <div
                key={wf.id}
                className={`task-item ${wf.id === selectedWf?.id ? 'active' : ''}`}
                onClick={() => setSelectedWf(wf)}
              >
                <div className="task-item-info">
                  <div className="task-item-name">{wf.templateId || wf.id}</div>
                  <div className="task-item-meta tiny">
                    Status: {wf.status} · Root tasks: {wf.rootTaskIds.length}
                  </div>
                </div>
                <span className={`pill ${wf.status}`}>{wf.status}</span>
              </div>
            ))}
          </div>
        )}
      </div>

      {selectedWf && graph && (
        <div className="surface" style={{ marginTop: 16 }}>
          <div className="surface-head">
            <h3>DAG: {selectedWf.templateId || selectedWf.id}</h3>
            <span className="pill">{graph.edges.length} edges</span>
          </div>
          <div className="surface-body" style={{ padding: 12 }}>
            <WorkflowGraphView
              workflow={selectedWf}
              graph={graph}
              progress={progress}
            />
          </div>
        </div>
      )}

      {progress && (
        <div className="surface" style={{ marginTop: 16 }}>
          <div className="surface-head">
            <h3>Progress</h3>
            <span className="pill">{Math.round(progress.percentDone * 100)}%</span>
          </div>
          <div className="surface-body">
            <div className="stat-band">
              <div className="stat-inline"><strong>{progress.totalTasks}</strong><span className="tiny">Total</span></div>
              <div className="stat-inline"><strong>{progress.completedTasks}</strong><span className="tiny">Done</span></div>
              <div className="stat-inline"><strong>{progress.runningTasks}</strong><span className="tiny">Running</span></div>
              <div className="stat-inline"><strong>{progress.failedTasks}</strong><span className="tiny">Failed</span></div>
              <div className="stat-inline"><strong>{progress.blockedTasks}</strong><span className="tiny">Blocked</span></div>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}