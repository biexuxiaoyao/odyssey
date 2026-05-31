import { describe, it, expect } from 'vitest';
import { render, screen } from '@testing-library/react';
import { StatusBadge, NodeStatusBadge } from '@/components/StatusBadge';

describe('StatusBadge', () => {
  const cases = [
    { status: 'running', zh: '运行中', en: 'running' },
    { status: 'pending', zh: '待运行', en: 'pending' },
    { status: 'paused', zh: '已暂停', en: 'paused' },
    { status: 'failed', zh: '失败', en: 'failed' },
    { status: 'canceled', zh: '已取消', en: 'canceled' },
    { status: 'done', zh: '已完成', en: 'done' },
  ];

  it.each(cases)('renders $status in zh as $zh', ({ status, zh }) => {
    render(<StatusBadge status={status} lang="zh" />);
    expect(screen.getByText(zh)).toBeInTheDocument();
  });

  it.each(cases)('renders $status in en as $en', ({ status, en }) => {
    render(<StatusBadge status={status} lang="en" />);
    expect(screen.getByText(en)).toBeInTheDocument();
  });

  it('falls back to status value for unknown status', () => {
    render(<StatusBadge status="unknown_status" />);
    expect(screen.getByText('unknown_status')).toBeInTheDocument();
  });

  it('defaults to zh lang', () => {
    render(<StatusBadge status="running" />);
    expect(screen.getByText('运行中')).toBeInTheDocument();
  });

  it('renders as a span with pill class', () => {
    render(<StatusBadge status="done" />);
    const el = screen.getByText('已完成');
    expect(el.className).toContain('pill');
  });
});

describe('NodeStatusBadge', () => {
  it('renders the status text', () => {
    render(<NodeStatusBadge status="active" />);
    expect(screen.getByText('active')).toBeInTheDocument();
  });

  it('has the node-status CSS class prefix', () => {
    render(<NodeStatusBadge status="failed" />);
    const el = screen.getByText('failed');
    expect(el.className).toContain('node-failed');
  });
});
