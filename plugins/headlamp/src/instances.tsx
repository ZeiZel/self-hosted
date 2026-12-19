import React, { useEffect, useState } from 'react';
import { SelfhostClient, Session } from './client';

interface Instance {
  id: string;
  release: string;
  namespace: string;
  packageRef: string;
  version: string;
  enabled: boolean;
}
interface Inventory { revision: string; instances: Instance[] }
interface Plan { Digest: string; ExpiresAt: string; RetainedData: string[]; Revision: string }
interface Pending { instance: Instance; plan: Plan; key: string }
const client = new SelfhostClient();

export function InstancePanel({ session }: { session: Session }) {
  const [inventory, setInventory] = useState<Inventory>();
  const [pending, setPending] = useState<Pending>();
  const [error, setError] = useState('');
  const [result, setResult] = useState('');
  const [busy, setBusy] = useState(false);
  const [settings, setSettings] = useState<{ release: string; values: Record<string, unknown> }>();
  const allowed = (permission: string) => session.permissions.includes(permission);
  const restart = ['operations:plan', 'operations:submit', 'instances:restart'].every(allowed);

  useEffect(() => {
    let active = true;
    client.catalog().then(value => {
      if (active) setInventory(value as Inventory);
    }).catch(err => { if (active) setError(String(err)); });
    return () => { active = false; };
  }, []);

  async function run(action: () => Promise<void>) {
    setBusy(true);
    setError('');
    setResult('');
    try { await action(); } catch (err) { setError(String(err)); }
    finally { setBusy(false); }
  }

  return <section><h2>Instances</h2>
    {error && <p role="alert">{error}</p>}
    {result && <p role="status">{result}</p>}
    {inventory && <><p>Desired state at <code>{inventory.revision}</code></p>
      <table><thead><tr><th>Release</th><th>Package</th><th>Desired state</th><th>Actions</th></tr></thead>
        <tbody>{inventory.instances.map(i => <tr key={i.id}>
          <td>{i.namespace}/{i.release}</td><td>{i.packageRef} {i.version}</td>
          <td>{i.enabled ? 'Enabled' : 'Disabled'}</td>
          <td>{allowed('settings:read') && <button disabled={busy} onClick={() => run(async () => {
            const response = await client.get<{ values: Record<string, unknown> }>(`/instances/${encodeURIComponent(i.id)}/settings`);
            setSettings({ release: i.release, values: response.values });
          })}>Settings</button>}
          {restart && i.enabled && <button disabled={busy || !!pending} onClick={() => run(async () => {
            const plan = await client.post<Plan>('/plans', { target: i.id, action: 'restart', baseRevision: inventory.revision });
            setPending({ instance: i, plan, key: crypto.randomUUID() });
          })}>Plan restart</button>}</td>
        </tr>)}</tbody></table>
      {!inventory.instances.length && <p>No desired instances in this namespace.</p>}</>}
    {settings && <><h3>Settings for {settings.release}</h3>
      <dl>{Object.entries(settings.values).map(([field, value]) => <React.Fragment key={field}>
        <dt>{field}</dt><dd><code>{JSON.stringify(value)}</code></dd></React.Fragment>)}</dl></>}
    {pending && <fieldset><legend>Rolling restart</legend>
      <p>{session.environment} / {pending.instance.namespace} / {pending.instance.release}</p>
      <p>Retained data includes {pending.plan.RetainedData.join(', ')}.</p>
      <p>Revision <code>{pending.plan.Revision}</code></p>
      <p>Review digest <code>{pending.plan.Digest}</code></p>
      <p>Expires {new Date(pending.plan.ExpiresAt).toLocaleString()}</p>
      <button disabled={busy} onClick={() => setPending(undefined)}>Cancel</button>
      <button disabled={busy} onClick={() => run(async () => {
        const op = await client.post<{ ID: string }>('/operations', { digest: pending.plan.Digest }, pending.key);
        setResult(`Operation ${op.ID} awaits local approval.`);
        setPending(undefined);
      })}>Request approval</button>
    </fieldset>}
  </section>;
}
