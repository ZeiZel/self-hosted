import { Editor } from './editor';
﻿import React, { useEffect, useState } from 'react';
import { SelfhostClient } from './client';

interface WorkloadCost {
  instance?: string;
  suggestion?: string;
  measuredAt?: string;
  namespace: string;
  workload: string;
  node: string;
  window: string;
  currency: string;
  cost: number | null;
  requested: string;
  actual: string;
  p95: string;
  recommendation: string | null;
  recommendationSource: string | null;
}
const client = new SelfhostClient();
export function CostPanel({ canEdit }: { canEdit: boolean }) {
  const [picked, setPicked] = useState<WorkloadCost>();
  const [group, setGroup] = useState("workload");
  const [rows, setRows] = useState<WorkloadCost[]>();
  const [error, setError] = useState('');
  useEffect(() => {
    let active = true;
    client.cost().then(value => {
      if (!Array.isArray(value)) throw new Error('Invalid cost response');
      if (active) setRows(value as WorkloadCost[]);
    }).catch(reason => { if (active) setError(String(reason)); });
    return () => { active = false; };
  }, []);
  const totals = new Map<string, number | null>();
  rows?.forEach(row => {
    const key = group === 'node' ? row.node : group === 'namespace' ? row.namespace : row.workload;
    const previous = totals.get(key);
    totals.set(key, previous === null || row.cost === null ? null : (previous ?? 0) + row.cost);
  });
  return <section><h2>Workload cost and recommendations</h2>
    <label>Group costs by <select value={group} onChange={e => setGroup(e.target.value)}>
      <option value="workload">Workload</option><option value="node">Node</option>
      <option value="namespace">Namespace</option></select></label>
    <dl>{Array.from(totals.entries()).map(([name, value]) => <React.Fragment key={name}>
      <dt>{name}</dt><dd>{value == null ? 'No rate configured' : value.toFixed(2) + ' ' + rows?.[0]?.currency}</dd>
    </React.Fragment>)}</dl>
    {picked?.instance && picked.suggestion && <Editor key={picked.instance} id={picked.instance}
      title={picked.workload + ' · ' + picked.recommendationSource + ' · ' + picked.measuredAt}
      initial={{ memoryRequest: picked.suggestion }} editable={canEdit} close={() => setPicked(undefined)} />}
    {error ? <p role="alert">{error}</p> : !rows ? <p>Loading…</p> : <table>
      <thead><tr><th>Namespace</th><th>Workload</th><th>Node</th><th>Window</th><th>Cost</th><th>Requested</th><th>Actual</th><th>P95</th><th>Recommendation</th></tr></thead>
      <tbody>{rows.map((row, i) => <tr key={`${row.namespace}/${row.workload}/${row.node}/${row.window}/${i}`}>
        <td>{row.namespace}</td><td>{row.workload}</td><td>{row.node}</td><td>{row.window}</td>
        <td>{row.cost == null ? 'Unavailable: no configured rate' : `${row.cost} ${row.currency}`}</td>
        <td>{row.requested}</td><td>{row.actual}</td><td>{row.p95}</td>
        <td>{row.recommendation ? `${row.recommendation} (${row.recommendationSource || 'source unavailable'})` : 'Unavailable'}
          {canEdit && row.instance && row.suggestion && <button onClick={() => setPicked(row)}>Review memory request</button>}</td>
      </tr>)}</tbody>
    </table>}
  </section>;
}
