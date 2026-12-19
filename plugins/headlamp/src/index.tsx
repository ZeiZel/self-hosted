import { Modules } from './modules';
import { Observed } from './observed';
import React, { useEffect, useState } from 'react';
import { registerRoute, registerSidebarEntry } from '@kinvolk/headlamp-plugin/lib';
import { SelfhostClient, Session } from './client';
import { CostPanel } from './cost';
import { AccessPanel } from './access';

import { InstancePanel } from './instances';

const client = new SelfhostClient();
function DataPanel({ title, load }: { title: string; load: () => Promise<unknown> }) {
  const [data, setData] = useState<unknown>();
  const [error, setError] = useState('');
  useEffect(() => {
    let active = true;
    load().then(value => { if (active) setData(value); }).catch(reason => { if (active) setError(String(reason)); });
    return () => { active = false; };
  }, [load]);
  return <section><h2>{title}</h2>{error ? <p role="alert">{error}</p> : data === undefined ? <p>Loading…</p> : <pre>{JSON.stringify(data, null, 2)}</pre>}</section>;
}
const loadOperations = () => client.operations();
function SelfhostPage() {
  const [session, setSession] = useState<Session>();
  const [error, setError] = useState('');
  useEffect(() => { client.session().then(setSession).catch(reason => setError(String(reason))); }, []);
  if (error) return <p role="alert">{error}</p>;
  if (!session) return <p>Loading session…</p>;
  const can = (feature: string, permission: string) => session.features.includes(feature) && session.permissions.includes(permission);
  return <main><h1>Selfhost</h1><p>Environment: {session.environment} · Namespace: {session.namespace}</p>
    {can('catalog', 'catalog:read') && <InstancePanel session={session} />}
    {can('catalog', 'observed:read') && <Observed />}
    <Modules session={session} />
    {can('operations', 'operations:read') && <DataPanel title="Operations" load={loadOperations} />}
    {can('cost', 'cost:read') && <CostPanel canEdit={can('operations', 'operations:plan') && can('operations', 'operations:submit') && can('catalog', 'settings:read') && can('operations', 'instances:configure')} />}
    {can('access', 'access:read') && <AccessPanel session={session} />}
  </main>;
}
registerRoute({ path: '/selfhost', sidebar: 'selfhost', name: 'Selfhost', component: SelfhostPage });
registerSidebarEntry({ parent: null, name: 'selfhost', label: 'Selfhost', url: '/selfhost', icon: 'mdi:application-cog' });


