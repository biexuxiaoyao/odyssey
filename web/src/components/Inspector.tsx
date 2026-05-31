import { useAppStore } from '@/stores/appStore';
import { TaskInspector } from '@/pages/TaskDetail';

export function Inspector() {
  const taskDetail = useAppStore((s) => s.taskDetail);

  if (!taskDetail) {
    return (
      <div className="inspector-empty">
        <div className="panel-header">
          <span className="panel-title">Inspector</span>
        </div>
        <div className="empty-state">No detail loaded</div>
      </div>
    );
  }

  return <TaskInspector detail={taskDetail} />;
}