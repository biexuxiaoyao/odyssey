import { describe, it, expect } from 'vitest';
import { t } from '@/stores/i18n';

describe('i18n', () => {
  it('returns zh translation for existing key', () => {
    expect(t('brandTitle', 'zh')).toBe('Odyssey 平台控制台');
    expect(t('overview', 'zh')).toBe('总览');
    expect(t('healthy', 'zh')).toBe('健康');
  });

  it('returns en translation for existing key', () => {
    expect(t('brandTitle', 'en')).toBe('Odyssey Platform Console');
    expect(t('overview', 'en')).toBe('Overview');
    expect(t('healthy', 'en')).toBe('healthy');
  });

  it('returns key itself for unknown keys', () => {
    expect(t('nonexistent.key', 'zh')).toBe('nonexistent.key');
    expect(t('totally.missing', 'en')).toBe('totally.missing');
  });

  it('interpolates variables', () => {
    expect(t('activeRuns', 'zh', { count: 5 })).toBe('5 个运行中');
    expect(t('activeRuns', 'en', { count: 3 })).toBe('3 active');
  });
});
