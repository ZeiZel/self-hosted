import React, { useEffect, useState } from 'react';
import { SelfhostClient } from './client';

type Snapshot = {
  observedAt: string; stale: boolean;
  items: { uid: string; name: string; release: string; kind: string; nodePool?: string;
    ready?: number; desired?: number; observedGeneration?: number; generation?: number }[];
};
const api = new SelfhostClient();
export function Observed() {
  const [snapshot, setSnapshot] = useState<Snapshot>();
  const [error, setError] = useState('');
  useEffect(() => {
    let active = true;
    api.get<Snapshot>('/observed').then(v => { if (active) setSnapshot(v); })
      .catch(e => { if (active) setError(String(e)); });
    return () => { active = false; };
  }, []);
  if (!snapshot) return <p>{error || 'Loading observations…'}</p>;
  return <section><h2>Workloads</h2>
    <p>{snapshot.stale && 'Stale · '}{new Date(snapshot.observedAt).toLocaleString()}</p>
    <table><thead><tr><th>Release</th><th>Workload</th><th>Node pool</th><th>Ready</th><th>Reconciliation</th></tr></thead>
      <tbody>{snapshot.items.map(i => <tr key={i.uid}><td>{i.release}</td>
        <td>{i.kind}/{i.name}</td><td>{i.nodePool || 'Unspecified'}</td>
        <td>{i.ready ?? '?'} / {i.desired ?? '?'}</td>
        <td>{!i.observedGeneration ? 'Unknown' : i.generation === i.observedGeneration ? 'Observed' : 'Pending'}</td>
      </tr>)}</tbody>
    </table>
  </section>;
}
