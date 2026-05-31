import { create } from 'zustand';
import type {
  TaskSummary,
  TaskDetail,
  PluginView,
  SummaryResponse,
  HealthReport,
} from '@/types/odyssey';
import * as api from '@/api/client';
import { t } from '@/stores/i18n';

interface AppState {
  // Data
  tasks: TaskSummary[];
  plugins: PluginView[];
  selectedTaskId: string | null;
  taskDetail: TaskDetail | null;
  summary: SummaryResponse | null;
  health: HealthReport | null;

  // UI
  lang: 'zh' | 'en';
  sidebarCollapsed: boolean;
  theme: 'dark' | 'light';
  loading: Record<string, boolean>;
  toast: { message: string; visible: boolean };

  // Actions
  setLang: (lang: 'zh' | 'en') => void;
  setSidebarCollapsed: (v: boolean) => void;
  setTheme: (t: 'dark' | 'light') => void;
  showToast: (message: string) => void;
  hideToast: () => void;

  refreshSummary: () => Promise<void>;
  refreshTasks: () => Promise<void>;
  refreshPlugins: () => Promise<void>;
  refreshHealth: () => Promise<void>;
  refreshAll: () => Promise<void>;

  selectTask: (id: string) => Promise<void>;
  createAndRun: (pluginId: string, input: Record<string, string>) => Promise<void>;
  runTask: () => Promise<void>;
  resumeTask: () => Promise<void>;
  restoreTask: (checkpointId: string) => Promise<void>;
  retryTask: () => Promise<void>;
  cancelTask: () => Promise<void>;
}

export const useAppStore = create<AppState>()((set, get) => ({
  // State
  tasks: [],
  plugins: [],
  selectedTaskId: null,
  taskDetail: null,
  summary: null,
  health: null,
  lang: (localStorage.getItem('odyssey.lang') as 'zh' | 'en') || 'zh',
  sidebarCollapsed: false,
  theme: 'dark',
  loading: {},
  toast: { message: '', visible: false },

  // UI Actions
  setLang: (lang) => {
    localStorage.setItem('odyssey.lang', lang);
    set({ lang });
  },
  setSidebarCollapsed: (v) => set({ sidebarCollapsed: v }),
  setTheme: (t) => set({ theme: t }),

  showToast: (message) => {
    set({ toast: { message, visible: true } });
    setTimeout(() => get().hideToast(), 2000);
  },
  hideToast: () => set({ toast: { message: get().toast.message, visible: false } }),

  // Data Actions
  refreshSummary: async () => {
    try {
      const summary = await api.getSummary();
      set({ summary });
    } catch (err: any) {
      get().showToast(err.message);
    }
  },

  refreshTasks: async () => {
    try {
      const { tasks } = await api.listTasks();
      set({ tasks });
    } catch (err: any) {
      get().showToast(err.message);
    }
  },

  refreshPlugins: async () => {
    try {
      const { plugins } = await api.listPlugins();
      set({ plugins });
    } catch (err: any) {
      get().showToast(err.message);
    }
  },

  refreshHealth: async () => {
    try {
      const health = await api.getHealth();
      set({ health });
    } catch { /* ignore health check failures */ }
  },

  refreshAll: async () => {
    const state = get();
    await Promise.all([
      state.refreshSummary(),
      state.refreshTasks(),
      state.refreshHealth(),
    ]);
    if (state.selectedTaskId) {
      await state.selectTask(state.selectedTaskId);
    }
  },

  selectTask: async (id) => {
    set({ selectedTaskId: id, loading: { ...get().loading, taskDetail: true } });
    try {
      const detail = await api.getTaskDetail(id);
      set({ taskDetail: detail });
    } catch (err: any) {
      get().showToast(err.message);
    } finally {
      set({ loading: { ...get().loading, taskDetail: false } });
    }
  },

  createAndRun: async (pluginId, input) => {
    try {
      const detail = await api.createTask(pluginId, input, true);
      set({ selectedTaskId: detail.task.ID, taskDetail: detail });
      get().showToast(t('taskCreated', get().lang));
      await get().refreshAll();
    } catch (err: any) {
      get().showToast(err.message);
    }
  },

  runTask: async () => {
    const id = get().selectedTaskId;
    if (!id) return;
    try {
      await api.runTask(id);
      get().showToast(t('runRequested', get().lang));
      await get().refreshAll();
    } catch (err: any) {
      get().showToast(err.message);
    }
  },

  resumeTask: async () => {
    const id = get().selectedTaskId;
    if (!id) return;
    try {
      await api.resumeTask(id);
      get().showToast(t('taskResumed', get().lang));
      await get().refreshAll();
    } catch (err: any) {
      get().showToast(err.message);
    }
  },

  restoreTask: async (checkpointId) => {
    const id = get().selectedTaskId;
    if (!id) return;
    try {
      await api.restoreTask(id, checkpointId);
      get().showToast(t('taskRestored', get().lang));
      await get().refreshAll();
    } catch (err: any) {
      get().showToast(err.message);
    }
  },

  retryTask: async () => {
    const id = get().selectedTaskId;
    if (!id) return;
    try {
      await api.retryTask(id);
      get().showToast(t('retryRequested', get().lang));
      await get().refreshAll();
    } catch (err: any) {
      get().showToast(err.message);
    }
  },

  cancelTask: async () => {
    const id = get().selectedTaskId;
    if (!id) return;
    try {
      await api.cancelTask(id);
      get().showToast(t('taskCanceled', get().lang));
      await get().refreshAll();
    } catch (err: any) {
      get().showToast(err.message);
    }
  },
}));