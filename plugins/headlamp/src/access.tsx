import React, { useEffect, useState } from 'react';

const views = ['users', 'groups', 'directory', 'roles', 'matrix', 'service-accounts', 'databases', 'mcp', 'requests', 'sessions', 'audit'] as const;
type View = typeof views[number];
export function AccessPanel() {
  const [view, setView] = useState<View>('users');
  const [data, setData] = useState<unknown>();
  const [error, setError] = useState('');
  useEffect(() => {
    const controller = new AbortController();
    setData(undefined); setError('');
    fetch(view === "audit" ? "/selfhost/api/v1/audit" : `/selfhost/api/v1/access/${view}`, { credentials: 'same-origin', cache: 'no-store', signal: controller.signal, headers: { Accept: 'application/json' } })
      .then(response => { if (!response.ok) throw new Error(`Access API returned ${response.status}`); return response.json(); })
      .then(setData).catch(reason => { if (!controller.signal.aborted) setError(String(reason)); });
    return () => controller.abort();
  }, [view]);
  return <section><h2>Access</h2><label>View <select value={view} onChange={event => setView(event.target.value as View)}>{views.map(item => <option key={item} value={item}>{item}</option>)}</select></label>
    {error ? <p role="alert">{error}</p> : data === undefined ? <p>Loading…</p> : <pre>{JSON.stringify(data, null, 2)}</pre>}
  </section>;
}
