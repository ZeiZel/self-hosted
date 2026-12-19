import React, { useEffect, useState } from 'react';
import { Session, SelfhostClient } from './client';

type Row = { title: string; detail: string; url?: string };
const client = new SelfhostClient();
const names: Record<string,string> = {
  vpn: 'VPN routes', ai: 'AI and personal tools', ci: 'CI and delivery',
  updates: 'Approved versions', logs: 'Logs', profiles: 'Profiles'
};

function Panel({ feature }: {feature:string}) {
  const [rows,setRows] = useState<Row[]>();
  const [error,setError] = useState('');
  useEffect(() => {
    let active = true;
    client.get<Row[]>('/panels/'+feature).then(value => { if (active) setRows(value); })
      .catch(e => { if (active) setError(String(e)); });
    return () => {active=false;};
  }, [feature]);
  return <section><h2>{names[feature]}</h2>
    {error ? <p role="alert">{error}</p> : rows === undefined ? <p>Loading…</p> :
      rows.length === 0 ? <p>No entries in this namespace.</p> :
      <ul>{rows.map((row,index) => <li key={index}>
        {row.url ? <a href={row.url} target="_blank" rel="noopener noreferrer">{row.title}</a> : <strong>{row.title}</strong>}
        {' · '}{row.detail}
      </li>)}</ul>}
  </section>;
}
export function Modules({session}:{session:Session}) {
  return <>{Object.keys(names).filter(f => session.features.includes(f) && session.permissions.includes(f+':read'))
    .map(f => <Panel key={f} feature={f}/>)}</>;
}
