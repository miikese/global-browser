import {request as api, money, decimal, minorUnits, date, element, loadPreferences} from '/shared.js';
let actor, settings, users = [], plans = [], selectedID = '', editingPlan = '';
const status = document.querySelector('#admin-status');
const input = id => document.querySelector(`#${id}`);
const permitted = user => user.id !== actor.id && !user.protected_owner && user.role !== 'SUPER_ADMIN' && (actor.role === 'SUPER_ADMIN' || user.role === 'USER');
async function request(path, options = {}) { try { return await api(path, options); } catch(error) { if (error.status === 401) location.assign('/login'); throw error; } }
const send = (path, method, body) => request(path, {method, headers:{'Content-Type':'application/json'}, body:JSON.stringify(body)});
function cell(row, value) { const td = element('td', value); row.append(td); return td; }
function action(root, label, run) {
  const button = element('button', label); button.type = 'button';
  button.addEventListener('click', async () => { button.disabled = true; status.textContent = 'Saving…'; try { await run(); await refresh(); } catch(error) { status.textContent = error.message; } finally { button.disabled = false; } }); root.append(button);
}
function renderUsers() {
  const query = input('user-search').value.trim().toLowerCase(); const root = input('admin-users'); root.replaceChildren();
  for (const user of users.filter(u => u.email.toLowerCase().includes(query) || u.id.includes(query))) {
    const row = element('tr'); row.dataset.userId = user.id;
    for (const value of [user.email,user.role,user.status,date(user.created_at),date(user.last_login),user.total_sessions,user.active_sessions]) cell(row,value);
    const controls = cell(row,''); action(controls, 'View account', async () => { selectedID = user.id; await loadSelected(); input('user-detail').scrollIntoView({block:'start'}); });
    if (permitted(user)) {
      const update = change => send(`/api/admin/users/${encodeURIComponent(user.id)}`,'PATCH',change);
      action(controls, user.status === 'DISABLED' ? 'Enable' : 'Disable', () => update({status:user.status === 'DISABLED' ? 'ENABLED' : 'DISABLED'}));
      action(controls, user.status === 'SUSPENDED' ? 'Restore' : 'Suspend', () => update({status:user.status === 'SUSPENDED' ? 'ENABLED' : 'SUSPENDED'}));
      if (actor.role === 'SUPER_ADMIN') action(controls,user.role === 'USER' ? 'Promote to ADMIN' : 'Demote to USER',() => update({role:user.role === 'USER' ? 'ADMIN' : 'USER'}));
    } else controls.append(element('p',user.protected_owner ? 'Protected owner' : 'Read only','subtle'));
    root.append(row);
  }
}
async function loadSelected() {
  if (!selectedID) return;
  const a = await request(`/api/admin/users/${encodeURIComponent(selectedID)}`); const e = a.entitlement;
  input('user-detail').hidden = false; input('selected-user').textContent = a.user.email; input('user-management').hidden = !permitted(a.user);
  const details = input('selected-details'); details.replaceChildren();
  for (const [label,value] of [['Account',a.user.status],['Role',a.user.role],['Access',`${e.access_type} · ${e.state}`],['Free status',a.free_status],['Free expiry',date(a.user.free_expires_at)],['Access expiry',date(e.expires_at)],['Days remaining',e.unlimited ? 'Unlimited' : e.days_remaining],['Sessions today',a.sessions_today],['Active sessions',a.active_sessions],['Plan',e.plan?.name || '—'],['Created',date(a.user.created_at)]]) { const row = element('div'); row.append(element('dt',label),element('dd',value)); details.append(row); }
  const root = input('selected-subscriptions'); root.replaceChildren();
  for (const sub of a.subscriptions) {
    const row = element('article', null, 'subscription-row'); row.append(element('h3',`${sub.plan.name} · ${sub.status}`),element('p',`${date(sub.started_at)} – ${date(sub.expires_at)} · ${money(sub.amount_paid,sub.currency)} recorded`));
    if (permitted(a.user)) {
      const change = value => send(`/api/admin/users/${encodeURIComponent(selectedID)}/subscriptions/${encodeURIComponent(sub.id)}`,'PATCH',{status:value});
      if (sub.status === 'ACTIVE') { action(row,'Cancel subscription',() => change('CANCELLED')); action(row,'Suspend subscription',() => change('SUSPENDED')); }
      if (['CANCELLED','SUSPENDED'].includes(sub.status) && new Date(sub.expires_at) > new Date()) action(row,'Restore subscription',() => change('ACTIVE'));
    }
    root.append(row);
  }
  if (!a.subscriptions.length) root.append(element('p','No subscriptions.'));
  const select = input('subscription-plan'); const previous = select.value; select.replaceChildren(...plans.filter(p => p.enabled).map(p => new Option(`${p.name} (${p.duration_days} days)`,p.id))); if ([...select.options].some(o => o.value === previous)) select.value = previous;
  input('subscription-form').querySelector('button').disabled = select.options.length === 0;
}
function planFields(p) { return {name:p.name,description:p.description,duration_days:p.duration_days,billing_period:p.billing_period,enabled:p.enabled,ngn_price:p.ngn_price,usd_price:p.usd_price,daily_sessions:p.daily_sessions,session_minutes:p.session_minutes,concurrent_sessions:p.concurrent_sessions}; }
function editPlan(p) {
  editingPlan = p.id; input('plan-form-title').textContent = `Edit ${p.name}`;
  for (const [id,value] of [['plan-name',p.name],['plan-description',p.description],['plan-days',p.duration_days],['plan-period',p.billing_period],['plan-ngn',decimal(p.ngn_price)],['plan-usd',decimal(p.usd_price)],['plan-daily',p.daily_sessions],['plan-minutes',p.session_minutes],['plan-concurrent',p.concurrent_sessions]]) input(id).value = value;
  input('plan-enabled').checked = p.enabled; input('plan-form').scrollIntoView({block:'start'});
}
function renderPlans() {
  const root = input('admin-plans'); root.replaceChildren();
  for (const plan of plans) {
    const card = element('article', null, 'price-card'); card.append(element('h3',plan.name),element('p',`${money(plan.ngn_price,'NGN')} · ${money(plan.usd_price,'USD')}`),element('p',`${plan.duration_days} days · ${plan.daily_sessions} sessions/day · ${plan.session_minutes} min · ${plan.concurrent_sessions} concurrent`),element('p',plan.enabled ? 'Enabled' : 'Disabled','status-badge'));
    action(card,'Edit',async () => editPlan(plan)); action(card,plan.enabled ? 'Disable plan' : 'Enable plan',() => send(`/api/admin/plans/${encodeURIComponent(plan.id)}`,'PUT',{...planFields(plan),enabled:!plan.enabled})); root.append(card);
  }
  if (!plans.length) root.append(element('p','Create your first plan below. Prices are set independently for each currency.'));
}
async function refresh() {
  actor = (await request('/api/auth/me')).user;
  await loadPreferences();
  if (!['ADMIN','SUPER_ADMIN'].includes(actor.role)) { location.assign('/account'); return; }
  input('admin-account').textContent = `${actor.email} · ${actor.role}`; input('new-admin-role').disabled = actor.role !== 'SUPER_ADMIN';
  const [accounts,sessions,system,overview,planData,configuration,audit] = await Promise.all([request('/api/admin/users'),request('/api/admin/sessions'),request('/api/admin/system'),request('/api/admin/overview'),request('/api/admin/plans'),request('/api/admin/settings'),request('/api/admin/audit')]);
  users = accounts.users; plans = planData.plans; settings = configuration; renderUsers(); renderPlans();
  const metrics = input('admin-overview'); metrics.replaceChildren();
  for (const [key,n] of Object.entries(overview)) { const card = element('div',null,'metric'); card.append(element('strong',String(n)),element('span',key.replaceAll('_',' '))); metrics.append(card); }
  input('free-enabled').checked = settings.free_mode_enabled;
  for (const [id,key] of [['free-days','free_access_days'],['free-daily','free_daily_sessions'],['free-minutes','free_session_minutes'],['free-concurrent','free_concurrent_sessions']]) input(id).value = settings[key];
  input('reminder-enabled').checked = settings.reminder_enabled; input('reminder-intervals').value = settings.reminder_intervals.join(', '); input('expiration-enabled').checked = settings.expiration_notifications;
  const rows = input('admin-sessions'); rows.replaceChildren(); const byID = new Map(users.map(u => [u.id,u]));
  for (const session of sessions.sessions || []) {
    const row = element('tr'); row.dataset.sessionId = session.id; const owner = byID.get(session.owner_id);
    for (const value of [owner?.email || 'Unavailable',session.region,session.status,date(session.created_at),session.unlimited ? 'No user time limit' : date(session.expires_at),session.active ? 'Active' : `Closed · ${session.close_reason}`]) cell(row,value);
    const controls = cell(row,''); if (session.active && (actor.role === 'SUPER_ADMIN' || owner?.role === 'USER')) action(controls,'Terminate',() => request(`/api/admin/sessions/${encodeURIComponent(session.id)}`,{method:'DELETE'})); rows.append(row);
  }
  input('admin-system').textContent = `Server: ${system.server_health} · Active sessions: ${system.active_sessions} · Per-user infrastructure ceiling: ${system.limits.per_user} · Global ceiling: ${system.limits.global}`;
  input('admin-regions').textContent = `Configured regions: ${system.regions.filter(r => r.enabled).map(r => r.code).join(' · ') || 'None'}`;
  input('admin-routing').textContent = `${system.routing_mode === 'webshare' ? 'Webshare' : system.routing_mode === 'provider' ? 'Provider' : 'Local'} routing. ${system.routing_health}`;
  input('proxy-health').replaceChildren(...(system.proxy_health || []).map(p => element('p',`${p.region}: ${p.status}${p.checked_at ? ` · last checked ${date(p.checked_at)}` : ''}`)));
  const log = input('admin-audit'); log.replaceChildren();
  for (const entry of audit.entries) { const row = element('tr'); for (const value of [date(entry.created_at),byID.get(entry.admin_user_id)?.email || entry.admin_user_id,entry.action,entry.target]) cell(row,value); const change = cell(row,''); const details = element('details'); details.append(element('summary','View change'),element('pre',JSON.stringify({before:entry.old_value,after:entry.new_value},null,2))); change.append(details); log.append(row); }
  await loadSelected(); status.textContent = 'Updated.';
}
function form(id, run) { input(id).addEventListener('submit', async event => { event.preventDefault(); const button = event.target.querySelector('button[type="submit"]'); button.disabled = true; status.textContent = 'Saving…'; try { await run(); await refresh(); } catch(error) { status.textContent = error.message; } finally { button.disabled = false; } }); }
form('admin-create-user', async () => { try { await send('/api/admin/users','POST',{email:input('new-email').value,password:input('new-password').value,role:input('new-role').value}); input('admin-create-user').reset(); } finally { input('new-password').value = ''; } });
form('plan-form', async () => { await send(editingPlan ? `/api/admin/plans/${encodeURIComponent(editingPlan)}` : '/api/admin/plans', editingPlan ? 'PUT' : 'POST', {name:input('plan-name').value,description:input('plan-description').value,duration_days:Number(input('plan-days').value),billing_period:input('plan-period').value,enabled:input('plan-enabled').checked,ngn_price:minorUnits(input('plan-ngn').value),usd_price:minorUnits(input('plan-usd').value),daily_sessions:Number(input('plan-daily').value),session_minutes:Number(input('plan-minutes').value),concurrent_sessions:Number(input('plan-concurrent').value)}); editingPlan = ''; input('plan-form').reset(); input('plan-form-title').textContent = 'Create a plan'; });
form('free-form', () => send('/api/admin/settings','PUT',{...settings,free_mode_enabled:input('free-enabled').checked,free_access_days:Number(input('free-days').value),free_daily_sessions:Number(input('free-daily').value),free_session_minutes:Number(input('free-minutes').value),free_concurrent_sessions:Number(input('free-concurrent').value)}));
form('reminder-form', () => { const raw = input('reminder-intervals').value.trim(); const intervals = raw ? raw.split(',').map(v => { if (!/^\d+$/.test(v.trim())) throw new Error('Use whole days separated by commas.'); return Number(v.trim()); }) : []; return send('/api/admin/settings','PUT',{...settings,reminder_enabled:input('reminder-enabled').checked,reminder_intervals:intervals,expiration_notifications:input('expiration-enabled').checked}); });
form('access-form', () => { const exact = input('access-method').value === 'exact'; if (exact && !input('access-expiry').value) throw new Error('Choose an exact expiry.'); return send(`/api/admin/users/${encodeURIComponent(selectedID)}/access`,'POST',{kind:input('access-kind').value,days:exact ? 0 : Number(input('access-days').value),expires_at:exact ? new Date(input('access-expiry').value).toISOString() : null,complimentary:input('access-kind').value === 'FREE' && input('access-complimentary').checked}); });
form('subscription-form', () => send(`/api/admin/users/${encodeURIComponent(selectedID)}/subscriptions`,'POST',{plan_id:input('subscription-plan').value,currency:input('subscription-currency').value,amount_paid:minorUnits(input('subscription-amount').value),reference:input('subscription-reference').value}));
input('plan-reset').addEventListener('click', () => { editingPlan = ''; input('plan-form').reset(); input('plan-form-title').textContent = 'Create a plan'; });
input('user-search').addEventListener('input',renderUsers);
input('admin-refresh').addEventListener('click', () => refresh().catch(error => { status.textContent = error.message; }));
input('admin-logout').addEventListener('click', async () => { try { await request('/api/auth/logout',{method:'POST'}); location.assign('/login'); } catch(error) { status.textContent = error.message; } });
refresh().catch(error => { status.textContent = error.message; });
