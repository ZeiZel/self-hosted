import React, { useEffect, useState } from 'react';
import { Session, SelfhostClient } from './client';

type User = { ID: string; DisplayName: string; Mail: string; Department: string; Source: string; MFA?: boolean };
type Role = { Resource: string; Action: string; Role: string };
type Membership = { Member: string; Group: string };
type Groups = { groups: User[]; memberships: Membership[] };
type Review = { digest: string; impact: { Subject: string; Resource: string; Action: string; Before: boolean; After: boolean; Denied: boolean }[] };
type Request = { ID: string; Requester: string; Reason: string; Role: string; Status: string; ExpiresAt: string };
type Active = { issuer: string; subject: string; lastSeen: string; suspended: boolean };
const api = new SelfhostClient();
const views = ['users', 'groups', 'directory', 'roles', 'matrix', 'service-accounts', 'databases', 'mcp', 'requests', 'sessions', 'offboard', 'audit'] as const;
type View = typeof views[number];

export function AccessPanel({ session }: { session: Session }) {
  const [view, setView] = useState<View>('users');
  const [data, setData] = useState<unknown>();
  const [base, setBase] = useState('');
  const [userDN, setUserDN] = useState('');
  const [target, setTarget] = useState('');
  const [found, setFound] = useState<{DN:string; AccountName:string}[]>([]);
  const [query, setQuery] = useState('');
  const [error, setError] = useState('');
  const [revision, refresh] = useState(0);
  const [busy, setBusy] = useState(false);
  const [selected, setSelected] = useState<string[]>([]);
  const [roles, setRoles] = useState<Role[]>([]);
  const [groups, setGroups] = useState<Groups>({ groups: [], memberships: [] });
  const [mode, setMode] = useState('grant');
  const [role, setRole] = useState('');
  const [group, setGroup] = useState('');
  const [expiry, setExpiry] = useState('');
  const [preview, setPreview] = useState<Review>();
  const [details, setDetails] = useState<unknown>();
  const [reason, setReason] = useState('');
  const [resource, setResource] = useState('');
  const [ttl, setTTL] = useState(60);
  const [instances, setInstances] = useState<{ id: string; release: string }[]>([]);
  const can = (p: string) => session.permissions.includes(p);
  useEffect(() => {
    let current = true;
    setError(''); setData(undefined); setPreview(undefined); setDetails(undefined);
    const path = view === 'audit' ? '/audit' : '/access/' + view;
    api.get<unknown>(path).then(value => { if (current) setData(value ?? []); })
      .catch(e => { if (current) setError(String(e)); });
    if (view === 'users' || view === 'groups') {
      api.get<Role[]>('/access/roles').then(v => { if (current) setRoles(v ?? []); }).catch(e => { if (current) setError(String(e)); });
      api.get<Groups>('/access/groups').then(v => { if (current) setGroups(v); }).catch(e => { if (current) setError(String(e)); });
    }
    if (view === 'requests' && can('catalog:read')) {
      api.get<{ instances: {id: string; release: string; enabled: boolean}[] }>('/instances')
        .then(v => { if (current) setInstances(v.instances.filter(i => i.enabled)); }).catch(e => { if (current) setError(String(e)); });
    }
    return () => { current = false; };
  }, [view, revision]);

  async function run(task: () => Promise<void>) {
    setBusy(true); setError('');
    try { await task(); } catch (e) { setError(String(e)); }
    finally { setBusy(false); }
  }
  async function mutate(path: string, value: unknown) {
    await api.post('/access/' + path, value);
    refresh(i => i + 1);
  }
  const picked = role ? roles[Number(role)] : undefined;
  const membership = mode === 'join' || mode === 'leave';
  function matrix() {
    return run(async () => {
      const edits = selected.map(subject => ({
        Subject: subject, ...(membership ? { Group: group } : picked),
        Remove: mode === 'remove' || mode === 'leave', Deny: mode === 'deny',
        ...(expiry ? { ExpiresAt: new Date(expiry).toISOString() } : {}),
      }));
      if (preview) {
        await mutate('matrix', { edits, digest: preview.digest });
        setSelected([]);
      } else setPreview(await api.post<Review>('/access/matrix', { edits }));
    });
  }
  const ad = data as { mode:string; readOnly:boolean; lastSync:Record<string,string>; ous?:string[]; groups?:string[] };
  const directory = view === 'users' || view === 'groups';
  const users = (directory ? view === 'groups' ? groups.groups : (data ?? []) as User[] : [])
    .filter(u => [u.ID, u.Mail, u.DisplayName, u.Department].join(' ').toLowerCase().includes(query.toLowerCase()));
  return <section><h2>Access</h2>
    <label>View <select value={view} onChange={event => {
      setSelected([]); setPreview(undefined); setData(undefined); setView(event.target.value as View);
    }}>{views.filter(v => v !== 'audit' || can('audit:read')).map(v => <option key={v}>{v}</option>)}</select></label>
    <button disabled={busy} onClick={() => refresh(i => i + 1)}>Refresh</button>
    {error && <p role="alert">{error}</p>}
    {data === undefined ? !error && <p>Loading…</p> : directory ? <>
      <label>Find <input type="search" value={query} onChange={e => setQuery(e.target.value)} /></label>
      <table><thead><tr><th>Principal</th><th>Source</th><th>Department</th><th>MFA</th><th>Direct memberships</th></tr></thead>
        <tbody>{users.map(u => <tr key={u.ID}><td><label>
          <input type="checkbox" checked={selected.includes(u.ID)} onChange={event => { setPreview(undefined); setDetails(undefined);
            setSelected(event.target.checked ? [...selected, u.ID] : selected.filter(id => id !== u.ID)); }} />
          {u.DisplayName || u.ID} {u.Mail}</label></td><td>{u.Source}</td><td>{u.Department}</td>
          <td>{u.MFA == null ? 'Unknown' : u.MFA ? 'Enabled' : 'Disabled'}</td>
          <td>{(groups.memberships || []).filter(m => m.Member === u.ID).map(m => m.Group).join(', ')}</td></tr>)}</tbody>
      </table>
      <fieldset disabled={busy} onChange={() => { setPreview(undefined); setDetails(undefined); }}>
        <legend>{selected.length} selected</legend>
        <select value={role} onChange={e => setRole(e.target.value)}><option value="">Select role and scope</option>
          {roles.map((r,i) => <option key={i} value={i}>{r.Resource} · {r.Role} · {r.Action}</option>)}</select>
        {selected.length === 1 && picked && view === 'users' && <button onClick={() => run(async () => {
          const q = new URLSearchParams({ subject: selected[0], resource: picked.Resource, action: picked.Action });
          setDetails(await api.get('/access/effective?' + q));
        })}>Explain effective access</button>}
        {can('access:manage') && <>
          <select value={mode} onChange={e => setMode(e.target.value)}>
            <option value="grant">Grant</option><option value="deny">Deny</option><option value="remove">Remove local assignment</option>
            {view === 'users' && <><option value="join">Join local group</option><option value="leave">Leave local group</option></>}
          </select>
          {membership && <select value={group} onChange={e => setGroup(e.target.value)}><option value="">Select group</option>
            {groups.groups.filter(g => g.Source === 'local').map(g => <option key={g.ID} value={g.ID}>{g.DisplayName || g.ID}</option>)}</select>}
          <label>Expiry <input type="datetime-local" value={expiry} onChange={e => setExpiry(e.target.value)} /></label>
          <button disabled={!selected.length || (membership ? !group : !picked)} onClick={matrix}>{preview ? 'Apply reviewed changes' : 'Preview impact'}</button>
        </>}
      </fieldset>
      {!!details && <pre>{JSON.stringify(details,null,2)}</pre>}
      {preview && <><p>Changes to effective access</p><ul>{(preview.impact ?? []).map((r,i) => <li key={i}>
        {r.Subject} · {r.Resource} · {r.Action} · {r.Before ? 'allowed' : 'unavailable'} → {r.Denied ? 'denied' : r.After ? 'allowed' : 'unavailable'}
      </li>)}</ul></>}
    </> : view === 'directory' ? <fieldset disabled={busy}>
      <legend>{ad.mode} · {ad.readOnly ? 'Read only' : 'Delegated writes enabled'}</legend>
      {Object.entries(ad.lastSync ?? {}).map(([source,time]) => <p key={source}>{source} · {time}</p>)}
      {ad.ous && can('directory:sync') && <>
        <button onClick={() => run(async () => setDetails(await api.post('/access/ad/test',{})))}>Test connection</button>
        <button onClick={() => run(() => mutate('ad/sync',{}))}>Sync now</button>
      </>}
      {ad.ous && can('directory:read') && <>
        <label>Organizational unit <select value={base} onChange={e => {setBase(e.target.value); setUserDN(''); setFound([]);}}>
          <option value="">Select OU</option>{ad.ous.map(dn => <option key={dn}>{dn}</option>)}</select></label>
        <label>Account <input type="search" value={query} onChange={e => { setQuery(e.target.value); setUserDN(''); setFound([]); }} /></label>
        <button disabled={!base || query.length < 2} onClick={() => run(async () => setFound(await api.post<typeof found>('/access/ad/search',{ BaseDN:base, Query:query }) ?? []))}>Search AD</button>
        <select value={userDN} onChange={e => setUserDN(e.target.value)}><option value="">Select user</option>
          {found.map(u => <option key={u.DN} value={u.DN}>{u.AccountName} · {u.DN}</option>)}</select>
        {!ad.readOnly && can('directory:membership:write') && <>
          <select value={target} onChange={e => setTarget(e.target.value)}><option value="">Select delegated group</option>
            {ad.groups?.map(dn => <option key={dn}>{dn}</option>)}</select>
          {[true,false].map(present => <button key={String(present)} disabled={!userDN || !target} onClick={() => run(async () => {
            if (window.confirm((present ? 'Add ' : 'Remove ') + userDN + (present ? ' to ' : ' from ') + target + '?')) {
              await mutate('ad/membership',{ UserDN:userDN, GroupDN:target, Present:present });
              if (can('directory:sync')) await mutate('ad/sync',{});
            }
          })}>{present ? 'Add to group' : 'Remove from group'}</button>)}
        </>}
      </>}
      {!!details && <pre>{JSON.stringify(details,null,2)}</pre>}
    </fieldset> : view === 'requests' ? <>
      {can('access:request') && <fieldset disabled={busy}><legend>Temporary restart access</legend>
        <select value={resource} onChange={e => setResource(e.target.value)}><option value="">Choose instance</option>
          {instances.map(i => <option value={i.id} key={i.id}>{i.release}</option>)}</select>
        <input placeholder="Reason" value={reason} onChange={e => setReason(e.target.value)} />
        <label>Minutes <input type="number" min={1} max={120} value={ttl} onChange={e => setTTL(Number(e.target.value))} /></label>
        <button disabled={!resource || reason.length < 3} onClick={() => run(() => mutate('requests',{ resource, role: 'instances:restart', reason, ttl: ttl * 60 }))}>Request access</button>
      </fieldset>}
      <ul>{(data as Request[]).map(r => <li key={r.ID}>{r.Requester} · {r.Role} · {r.Reason} · {r.Status} · {r.ExpiresAt}
        {can('access:approve') && ['pending','approved'].includes(r.Status) && <>
          {r.Status === 'pending' && <button disabled={busy} onClick={() => run(() => mutate('requests/'+r.ID+'/approve',{}))}>Approve</button>}
          <button disabled={busy} onClick={() => run(() => mutate('requests/'+r.ID+'/revoke',{}))}>Revoke</button>
        </>}</li>)}</ul>
    </> : view === 'sessions' ? <ul>{(data as Active[]).map(s => <li key={s.issuer + s.subject}>{s.issuer} · {s.subject} · {s.lastSeen}
      {s.suspended ? <> Suspended {can('access:onboard') && [false,true].map(activate =>
        <button key={String(activate)} disabled={busy} onClick={() => {
          const reason=window.prompt('Reason for '+(activate?'account activation':'provider provisioning'));
          if (reason) void run(() => mutate('onboard',{issuer:s.issuer,subject:s.subject,reason,activate}));
        }}>{activate?'Activate after confirmation':'Provision providers'}</button>)}</> : can('access:suspend') && <button disabled={busy} onClick={() => {
        if (window.confirm('Suspend ' + s.subject + ' and revoke provider access?')) void run(() => mutate('offboard', { issuer: s.issuer, subject: s.subject }));
      }}>Suspend and revoke</button>}</li>)}</ul> : <pre>{JSON.stringify(data,null,2)}</pre>}
  </section>;
}
