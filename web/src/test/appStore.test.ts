import { describe, it, expect, beforeEach } from 'vitest';
import { useAppStore } from '@/stores/appStore';

describe('appStore', () => {
  beforeEach(() => {
    useAppStore.setState({
      tasks: [],
      plugins: [],
      selectedTaskId: null,
      taskDetail: null,
      summary: null,
      health: null,
      lang: 'zh',
      sidebarCollapsed: false,
      loading: {},
      toast: { message: '', visible: false },
    });
    localStorage.clear();
  });

  it('has initial state', () => {
    const state = useAppStore.getState();
    expect(state.tasks).toEqual([]);
    expect(state.plugins).toEqual([]);
    expect(state.selectedTaskId).toBeNull();
    expect(state.taskDetail).toBeNull();
  });

  it('setLang updates language and persists to localStorage', () => {
    const store = useAppStore.getState();
    store.setLang('en');
    expect(useAppStore.getState().lang).toBe('en');
    expect(localStorage.getItem('odyssey.lang')).toBe('en');
  });

  it('setLang persists zh', () => {
    useAppStore.getState().setLang('zh');
    expect(localStorage.getItem('odyssey.lang')).toBe('zh');
  });

  it('setSidebarCollapsed updates state', () => {
    useAppStore.getState().setSidebarCollapsed(true);
    expect(useAppStore.getState().sidebarCollapsed).toBe(true);

    useAppStore.getState().setSidebarCollapsed(false);
    expect(useAppStore.getState().sidebarCollapsed).toBe(false);
  });

  it('showToast sets message and visible true', () => {
    useAppStore.getState().showToast('操作成功');
    const toast = useAppStore.getState().toast;
    expect(toast.message).toBe('操作成功');
    expect(toast.visible).toBe(true);
  });

  it('hideToast sets visible false', () => {
    useAppStore.getState().showToast('test');
    useAppStore.getState().hideToast();
    expect(useAppStore.getState().toast.visible).toBe(false);
  });
});
