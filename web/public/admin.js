let actor;
const status = document.querySelector('#admin-status');
async function request(path, options = {}) {
  const response = await fetch(path, {...options, signal: AbortSignal.timeout(30000)});
  const data = response.status === 204 ? null : await response.json();
  if (!response.ok) {
    if (response.status === 401) location.assign('/');
    throw new Error(data?.error?.message || 'Request failed.');
  }
  return data;
}
const date = value => value ? new Date(value).toLocaleString() : '—';
function cell(row, value) { const td = document.createElement('td'); td.textContent = value; row.append(td); return td; }
function action(container, label, run) {
  const button = document.createElement('button'); button.type = 'button'; button.textContent = label;
  button.addEventListener('click', async () => {button.disabled = true; try {await run(); await refresh();} catch(error) {status.textContent = error.message;} finally {button.disabled = false;}});
  container.append(button);
}
async function refresh() {
  const account = await request('/api/auth/me'); actor = account.user;
  if (!['ADMIN','SUPER_ADMIN'].includes(actor.role)) {location.assign('/'); return;}
  document.querySelector('#admin-account').textContent = `${actor.email} · ${actor.role}`;
  document.querySelector('#new-admin-role').disabled = actor.role !== 'SUPER_ADMIN';
  const [accounts, sessions, system] = await Promise.all([request('/api/admin/users'),request('/api/admin/sessions'),request('/api/admin/system')]);
  const userRows = document.querySelector('#admin-users'); userRows.replaceChildren();
  for (const user of accounts.users) {
    const row = document.createElement('tr'); row.dataset.userId = user.id;
    for (const value of [user.email,user.role,user.status,date(user.created_at),date(user.last_login),user.total_sessions,user.active_sessions]) cell(row,value);
    const controls = cell(row,'');
    const permitted = user.id !== actor.id && !user.protected_owner && user.role !== 'SUPER_ADMIN' && (actor.role === 'SUPER_ADMIN' || user.role === 'USER');
    if (permitted) {
      const update = change => request(`/api/admin/users/${encodeURIComponent(user.id)}`, {method:'PATCH',headers:{'Content-Type':'application/json'},body:JSON.stringify(change)});
      action(controls,user.status === 'ENABLED' ? 'Disable' : 'Enable',()=>update({status:user.status === 'ENABLED' ? 'DISABLED' : 'ENABLED'}));
      if (actor.role === 'SUPER_ADMIN') action(controls,user.role === 'USER' ? 'Promote to ADMIN' : 'Demote to USER',()=>update({role:user.role === 'USER' ? 'ADMIN' : 'USER'}));
    } else controls.textContent = user.protected_owner ? 'Protected owner' : '—';
    userRows.append(row);
  }
  const sessionRows = document.querySelector('#admin-sessions'); sessionRows.replaceChildren();
  const usersByID = new Map(accounts.users.map(user=>[user.id,user]));
  for (const session of sessions.sessions || []) {
    const row = document.createElement('tr'); row.dataset.sessionId = session.id;
    const owner = usersByID.get(session.owner_id);
    for (const value of [owner?.email || 'Unavailable',session.region,session.status,date(session.created_at),session.unlimited ? 'No user time limit' : date(session.expires_at),session.active ? 'Active' : `Closed · ${session.close_reason}`]) cell(row,value);
    const controls = cell(row,'');
    if (session.active && (actor.role === 'SUPER_ADMIN' || owner?.role === 'USER')) action(controls,'Terminate',()=>request(`/api/admin/sessions/${encodeURIComponent(session.id)}`,{method:'DELETE'}));
    sessionRows.append(row);
  }
  document.querySelector('#admin-system').textContent = `Server: ${system.server_health} · Active sessions: ${system.active_sessions} · Per-user ceiling: ${system.limits.per_user} · Global ceiling: ${system.limits.global}`;
  document.querySelector('#admin-regions').textContent = system.regions.filter(region=>region.enabled).map(region=>region.code).join(' · ') || 'No routes configured';
  document.querySelector('#admin-routing').textContent = `${system.routing_mode} routing. ${system.routing_health}`;
  status.textContent = 'Updated.';
}
document.querySelector('#admin-refresh').addEventListener('click',()=>refresh().catch(error=>{status.textContent=error.message;}));
document.querySelector('#admin-logout').addEventListener('click',async()=>{try{await request('/api/auth/logout',{method:'POST'});location.assign('/');}catch(error){status.textContent=error.message;}});
document.querySelector('#admin-create-user').addEventListener('submit',async event=>{
  event.preventDefault();const button=event.target.querySelector('button');button.disabled=true;
  try {await request('/api/admin/users',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({email:document.querySelector('#new-email').value,password:document.querySelector('#new-password').value,role:document.querySelector('#new-role').value})});event.target.reset();await refresh();}
  catch(error){status.textContent=error.message;}
  finally{document.querySelector('#new-password').value='';button.disabled=false;}
});
refresh().catch(error=>{status.textContent=error.message;});
