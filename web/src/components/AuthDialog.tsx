import { useState, useEffect } from 'react';
import { useAppStore } from '@/stores/appStore';
import { getVersion } from '@/api/client';
import { t } from '@/stores/i18n';

export function AuthDialog() {
  const lang = useAppStore((s) => s.lang);
  const showToast = useAppStore((s) => s.showToast);

  const [open, setOpen] = useState(false);
  const [keyInput, setKeyInput] = useState('');
  const [checking, setChecking] = useState(true);

  // On mount, detect if auth is needed
  useEffect(() => {
    (async () => {
      try {
        const info = await getVersion();
        if (info.authRequired) {
          const existing = localStorage.getItem('odyssey.apiKey');
          const skipped = localStorage.getItem('odyssey.authSkipped');
          if (!existing && !skipped) {
            setOpen(true);
          }
        }
      } catch {
        // Server not reachable — don't show dialog yet
      } finally {
        setChecking(false);
      }
    })();
  }, []);

  const handleSave = () => {
    const trimmed = keyInput.trim();
    if (!trimmed) return;
    localStorage.setItem('odyssey.apiKey', trimmed);
    setOpen(false);
    // Refresh all data now that we have a key
    useAppStore.getState().refreshAll();
    showToast(t('apiKeySaved', lang));
  };

  const handleSkip = () => {
    setOpen(false);
    localStorage.setItem('odyssey.authSkipped', 'true');
  };

  if (checking || !open) return null;

  return (
    <div className="auth-overlay">
      <div className="auth-dialog">
        <div className="auth-dialog-header">
          <span className="brand-mark" style={{ width: 40, height: 40, fontSize: 20 }}>O</span>
          <h2>Odyssey</h2>
        </div>

        <p className="auth-dialog-desc">
          {t('authRequired', lang)}
        </p>

        <div className="auth-dialog-hint">
          <span className="tiny" style={{ color: 'var(--amber)', fontFamily: 'var(--font-mono)' }}>
            {t('authHint', lang)}
            <br />
            <code>auth: development API key: odk_...</code>
          </span>
        </div>

        <div className="field-group" style={{ marginTop: 12 }}>
          <label className="field-label">API Key</label>
          <input
            type="text"
            value={keyInput}
            onChange={(e) => setKeyInput(e.target.value)}
            placeholder="odk_..."
            onKeyDown={(e) => e.key === 'Enter' && handleSave()}
            autoFocus
          />
        </div>

        <div className="auth-dialog-actions">
          <button className="btn-primary" onClick={handleSave} disabled={!keyInput.trim()}>
            {t('saveKey', lang)}
          </button>
          <button className="btn-ghost" onClick={handleSkip}>
            {t('skipNow', lang)}
          </button>
        </div>
      </div>
    </div>
  );
}