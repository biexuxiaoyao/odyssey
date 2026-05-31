import { useEffect } from 'react';
import { Routes, Route, Navigate } from 'react-router-dom';
import { Layout } from './components/Layout';
import { Dashboard } from './pages/Dashboard';
import { TaskDetail } from './pages/TaskDetail';
import { Workflows } from './pages/Workflows';
import { Reviews } from './pages/Reviews';
import { Watchers } from './pages/Watchers';
import { Toast } from './components/Toast';
import { AuthDialog } from './components/AuthDialog';
import { useSSE } from './hooks/useSSE';
import { useAppStore } from './stores/appStore';

export function App() {
  const refreshAll = useAppStore((s) => s.refreshAll);
  const refreshPlugins = useAppStore((s) => s.refreshPlugins);

  useSSE();

  useEffect(() => {
    refreshPlugins();
    refreshAll();
    const interval = setInterval(refreshAll, 5000);
    return () => clearInterval(interval);
  }, []);

  return (
    <>
      <Routes>
        <Route element={<Layout />}>
          <Route index element={<Navigate to="/dashboard" replace />} />
          <Route path="/dashboard" element={<Dashboard />} />
          <Route path="/tasks/:id" element={<TaskDetail />} />
          <Route path="/workflows" element={<Workflows />} />
          <Route path="/reviews" element={<Reviews />} />
          <Route path="/watchers" element={<Watchers />} />
        </Route>
      </Routes>
      <AuthDialog />
      <Toast />
    </>
  );
}