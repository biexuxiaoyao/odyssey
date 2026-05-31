import { useState, useEffect } from 'react';
import { useAppStore } from '@/stores/appStore';
import { t } from '@/stores/i18n';
import * as api from '@/api/client';
import type { ReviewItem } from '@/types/odyssey';

export function Reviews() {
  const lang = useAppStore((s) => s.lang);
  const [reviews, setReviews] = useState<ReviewItem[]>([]);

  useEffect(() => {
    api.listReviews().then((res) => setReviews(res.reviews)).catch(() => {});
  }, []);

  const pending = reviews.filter((r) => r.status === 'requested');

  return (
    <div className="page-surface">
      <div className="surface-head">
        <h3>{t('reviews', lang)}</h3>
        <span className="pill">{pending.length} pending</span>
      </div>
      <div className="surface-body">
        {reviews.length === 0 ? (
          <div className="empty-state">No reviews yet</div>
        ) : (
          <div className="review-list">
            {reviews.map((rev) => (
              <div key={rev.id} className="dlq-item">
                <div className="flex items-center justify-between">
                  <strong className="mono tiny">{shortId(rev.id)}</strong>
                  <span className={`pill ${rev.status === 'approved' ? 'running' : rev.status === 'rejected' ? 'failed' : ''}`}>
                    {rev.status}
                  </span>
                </div>
                <div className="tiny muted">
                  Task: {shortId(rev.taskId)}
                  {rev.requestedBy && ` · By: ${rev.requestedBy}`}
                  {rev.reviewer && ` · Reviewer: ${rev.reviewer}`}
                </div>
                {rev.reason && <div className="mono" style={{ fontSize: 12, marginTop: 4 }}>{rev.reason}</div>}
                {rev.resolution && <div className="mono" style={{ fontSize: 12, marginTop: 4, color: 'var(--muted)' }}>Resolution: {rev.resolution}</div>}
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}

function shortId(id?: string): string {
  if (!id) return '-';
  return id.length > 16 ? id.slice(0, 10) + '…' + id.slice(-4) : id;
}