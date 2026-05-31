import { useEffect, useRef } from 'react';
import { useAppStore } from '@/stores/appStore';
import { createSSEConnection } from '@/api/client';

export function useSSE() {
  const esRef = useRef<EventSource | null>(null);

  useEffect(() => {
    function connect() {
      const es = createSSEConnection();
      esRef.current = es;

      const handlers: Record<string, () => void> = {
        'task.created': () => useAppStore.getState().refreshAll(),
        'task.completed': () => useAppStore.getState().refreshAll(),
        'task.failed': () => useAppStore.getState().refreshAll(),
        'task.resumed': () => useAppStore.getState().refreshAll(),
        'task.restored': () => useAppStore.getState().refreshAll(),
        'task.retried': () => useAppStore.getState().refreshAll(),
        'task.canceled': () => useAppStore.getState().refreshAll(),
        'task.recovered': () => useAppStore.getState().refreshAll(),
      };

      Object.entries(handlers).forEach(([event, handler]) => {
        es.addEventListener(event, () => {
          handler();
          // Also refresh task detail if viewing a task
          const state = useAppStore.getState();
          if (state.selectedTaskId) {
            state.selectTask(state.selectedTaskId);
          }
        });
      });

      es.onerror = () => {
        es.close();
        esRef.current = null;
        // Reconnect after 3s
        setTimeout(connect, 3000);
      };
    }

    connect();

    return () => {
      if (esRef.current) {
        esRef.current.close();
        esRef.current = null;
      }
    };
  }, []);
}