import { Outlet, useLocation } from 'react-router-dom';
import { useAppStore } from '@/stores/appStore';
import { Sidebar } from './Sidebar';
import { TopBar } from './TopBar';
import { Inspector } from './Inspector';

export function Layout() {
  const taskDetail = useAppStore((s) => s.taskDetail);
  const location = useLocation();

  const showRightbar = taskDetail != null && location.pathname.includes('/tasks/');

  return (
    <div className="app-layout">
      <Sidebar />
      <div className="app-main">
        <TopBar />
        <main className="app-content">
          <Outlet />
        </main>
      </div>
      {showRightbar && (
        <aside className="app-rightbar">
          <Inspector />
        </aside>
      )}
    </div>
  );
}