import React, { useEffect, useState } from 'react';
import { SelfhostClient } from './client';

interface WorkloadCost {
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
export function CostPanel() {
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
  return <section><h2>Workload cost and recommendations</h2>
    {error ? <p role="alert">{error}</p> : !rows ? <p>Loading…</p> : <table>
      <thead><tr><th>Namespace</th><th>Workload</th><th>Node</th><th>Window</th><th>Cost</th><th>Requested</th><th>Actual</th><th>P95</th><th>Recommendation</th></tr></thead>
      <tbody>{rows.map((row, i) => <tr key={`${row.namespace}/${row.workload}/${row.node}/${row.window}/${i}`}>
        <td>{row.namespace}</td><td>{row.workload}</td><td>{row.node}</td><td>{row.window}</td>
        <td>{row.cost == null ? 'Unavailable: no configured rate' : `${row.cost} ${row.currency}`}</td>
        <td>{row.requested}</td><td>{row.actual}</td><td>{row.p95}</td>
        <td>{row.recommendation ? `${row.recommendation} (${row.recommendationSource || 'source unavailable'})` : 'Unavailable'}</td>
      </tr>)}</tbody>
    </table>}
  </section>;
}
