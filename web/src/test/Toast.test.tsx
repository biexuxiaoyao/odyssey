import { describe, it, expect } from 'vitest';
import { render, screen, act } from '@testing-library/react';
import { Toast } from '@/components/Toast';
import { useAppStore } from '@/stores/appStore';

describe('Toast', () => {
  it('is hidden by default', () => {
    const { container } = render(<Toast />);
    expect(container.querySelector('.show')).toBeNull();
  });

  it('shows and displays the message text', () => {
    act(() => { useAppStore.getState().showToast('测试消息'); });
    render(<Toast />);
    expect(screen.getByText('测试消息')).toBeInTheDocument();
  });

  it('hides after showToast + hideToast cycle', () => {
    const store = useAppStore.getState();
    act(() => { store.showToast('temp'); });
    const { container, rerender } = render(<Toast />);
    expect(container.querySelector('.show')).toBeInTheDocument();

    act(() => { store.hideToast(); });
    rerender(<Toast />);
    expect(container.querySelector('.show')).toBeNull();
  });

  it('supports en messages', () => {
    const store = useAppStore.getState();
    act(() => { store.setLang('en'); store.showToast('Hello'); });
    render(<Toast />);
    expect(screen.getByText('Hello')).toBeInTheDocument();
  });
});
