import { useAppStore } from '@/stores/appStore';

export function Toast() {
  const toast = useAppStore((s) => s.toast);
  return (
    <div className={`toast ${toast.visible ? 'show' : ''}`}>
      {toast.message}
    </div>
  );
}