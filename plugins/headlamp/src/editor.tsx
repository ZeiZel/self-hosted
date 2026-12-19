import React, { useEffect, useState } from 'react';
import { SelfhostClient } from './client';

const api = new SelfhostClient();
interface Field {
  name: string;
  type: string;
  readOnly: boolean;
  choices?: (string | number)[];
  minimum?: number;
  maximum?: number;
  value: unknown;
}
interface Settings { fields: Field[] | null; revision: string }
interface Review {
  Digest: string;
  Revision: string;
  ExpiresAt: string;
  Diff: Record<string, { before: unknown; after: unknown }>;
}

export function Editor({ id, title, editable, initial = {}, close }: {
  id: string;
  title: string;
  editable: boolean;
  initial?: Record<string, string>;
  close: () => void;
}) {
  const [settings, setSettings] = useState<Settings>();
  const [changes, setChanges] = useState<Record<string, string>>(initial);
  const [review, setReview] = useState<Review>();
  const [key, setKey] = useState('');
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState('');
  useEffect(() => {
    let current = true;
    api.get<Settings>(`/instances/${encodeURIComponent(id)}/settings`)
      .then(s => { if (current) setSettings(s); })
      .catch(e => { if (current) setMessage(String(e)); });
    return () => { current = false; };
  }, [id]);

  async function submit() {
    if (!settings || !editable || busy) return;
    setBusy(true);
    setMessage('');
    try {
      if (review) {
        const op = await api.post<{ ID: string }>('/operations', { digest: review.Digest }, key);
        setResult(`Operation ${op.ID} awaits approval. Deployment follows a separate review.`);
        return;
      }
      const payload: Record<string, unknown> = {};
      for (const [name, raw] of Object.entries(changes)) {
        const field = settings.fields?.find(f => f.name === name);
        if (!field || field.readOnly || raw === '') throw new Error(`Unavailable or locked field: ${name}`);
        payload[name] = field.type === 'boolean' ? raw === 'true'
          : ['integer', 'number'].includes(field.type) ? Number(raw) : raw;
      }
      const plan = await api.post<Review>('/plans', { target: id, action: 'configure', changes: payload, baseRevision: settings.revision });
      setKey(crypto.randomUUID());
      setReview(plan);
    } catch (e) { setMessage(String(e)); }
    finally { setBusy(false); }
  }

  return <form onSubmit={event => { event.preventDefault(); void submit(); }}>
    <fieldset disabled={busy}>
      <legend>{title}</legend>
      {message && <p role="alert">{message}</p>}
      {result ? <p role="status">{result}</p> : review ? <>
        <p>Revision <code>{review.Revision}</code></p>
        <table><thead><tr><th>Setting</th><th>Current</th><th>Proposed</th></tr></thead>
          <tbody>{Object.entries(review.Diff).map(([field, change]) => <tr key={field}>
            <td>{field}</td><td>{String(change.before ?? 'Inherited')}</td><td>{String(change.after)}</td>
          </tr>)}</tbody></table>
        <p>Review digest <code>{review.Digest}</code></p>
        <p>Expires {new Date(review.ExpiresAt).toLocaleString()}</p>
        <button type="button" onClick={() => setReview(undefined)}>Back</button>
        <button type="submit">Request approval</button>
      </> : settings ? <>
        {!settings.fields?.length && <p>No exposed settings.</p>}
        {settings.fields?.map(field => {
          const value = changes[field.name] ?? String(field.value ?? '');
          const options = field.type === 'boolean' ? ['true', 'false'] : field.choices;
          const props = { value, disabled: !editable || field.readOnly, onChange: (e: React.ChangeEvent<HTMLInputElement | HTMLSelectElement>) => {
            const updated = { ...changes, [field.name]: e.target.value };
            if (e.target.value === String(field.value ?? '')) delete updated[field.name];
            setChanges(updated);
          }};
          return <div key={field.name}><label>{field.name} {field.readOnly && '(locked) '}
            {options ? <select {...props}><option value="">Inherited</option>
              {options.map(o => <option key={String(o)} value={o}>{String(o)}</option>)}</select>
              : <input {...props} placeholder="Inherited" type={field.type === 'string' ? 'text' : 'number'}
                  min={field.minimum} max={field.maximum} step={field.type === 'integer' ? 1 : 'any'} />}
          </label></div>;
        })}
        {editable && <button type="submit" disabled={!Object.keys(changes).length}>Preview changes</button>}
      </> : !message && <p>Loading settings…</p>}
      <button type="button" onClick={close}>Close</button>
    </fieldset>
  </form>;
}
