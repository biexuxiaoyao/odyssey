import { t } from '@/stores/i18n';

export function StatusBadge({ status, lang = 'zh' }: { status: string; lang?: 'zh' | 'en' }) {
  const key = 'status' + status.charAt(0).toUpperCase() + status.slice(1);
  const label = t(key, lang);
  return (
    <span className={`pill ${status}`}>
      {label !== key ? label : status}
    </span>
  );
}

export function NodeStatusBadge({ status }: { status: string }) {
  return <span className={`pill node-${status}`}>{status}</span>;
}