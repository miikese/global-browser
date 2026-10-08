import {request, money, date, element, header, banner, loadPreferences} from '/shared.js';
let user = null;
let currency = 'NGN';
let pricing = null;
const status = document.querySelector('#page-status');
function details(root, entries) { root.replaceChildren(); for (const [label, value] of entries) { const row = element('div'); row.append(element('dt', label), element('dd', value)); root.append(row); } }
function renderPricing() {
  const root = document.querySelector('#pricing-plans'); root.replaceChildren();
  const plans = pricing.free ? [{name: 'Free access', description: 'A one-time welcome period for new accounts.', ...pricing.free, free: true}, ...pricing.plans] : pricing.plans;
  for (const plan of plans) {
    const card = element('article', null, 'panel price-card'); card.append(element('span', 'Available', 'status-badge'), element('h2', plan.name), element('p', plan.description));
    card.append(element('p', plan.free ? 'Free' : money(currency === 'NGN' ? plan.ngn_price : plan.usd_price, currency), 'price'));
    if (!plan.free) card.append(element('p', `Also ${money(currency === 'NGN' ? plan.usd_price : plan.ngn_price, currency === 'NGN' ? 'USD' : 'NGN')} · ${plan.billing_period.toLowerCase()} billing period`, 'subtle'));
    const list = element('ul');
    for (const benefit of [`${plan.duration_days} days of access`, `${plan.daily_sessions} browser sessions per day`, `Up to ${plan.session_minutes} minutes per session`, `${plan.concurrent_sessions} concurrent session(s)`, 'Isolated remote Chromium', 'Configured regional routing']) list.append(element('li', benefit));
    card.append(list); const link = element('a', plan.free ? 'Create an account' : user ? 'Request this plan' : 'Sign up to get started', 'button-link'); link.href = plan.free ? '/signup' : user ? `/account?plan=${encodeURIComponent(plan.id)}` : '/signup'; card.append(link); root.append(card);
  }
  if (!plans.length) root.append(element('p', 'Plans are being configured. Check back soon or contact your administrator.', 'panel info-panel'));
  document.querySelector('#currency-ngn').setAttribute('aria-pressed', String(currency === 'NGN'));
  document.querySelector('#currency-usd').setAttribute('aria-pressed', String(currency === 'USD'));
}
function notificationCard(n, interactive) {
  const card = element('article', null, `panel notification ${n.read_at ? '' : 'unread'}`);
  const heading = element('div', null, 'toolbar'); heading.append(element('h2', n.title), element('span', n.read_at ? 'Read' : 'Unread', 'status-badge')); card.append(heading, element('p', n.message), element('p', date(n.created_at), 'subtle'));
  if (interactive && !n.read_at) {
    const button = element('button', 'Mark as read'); button.type = 'button'; button.addEventListener('click', async () => { button.disabled = true; try { await request(`/api/notifications/${encodeURIComponent(n.id)}/read`, {method:'POST'}); await loadNotifications(); } catch(error) { status.textContent = error.message; button.disabled = false; } }); card.append(button);
  }
  return card;
}
async function loadNotifications() {
  const data = await request('/api/notifications'); header(user, data.unread_count);
  document.querySelector('#notification-summary').textContent = `${data.unread_count} unread · ${data.notifications.length} recent notifications`;
  document.querySelector('#mark-all-read').disabled = data.unread_count === 0;
  const root = document.querySelector('#notification-list'); root.replaceChildren(...data.notifications.map(n => notificationCard(n, true)));
  if (!data.notifications.length) root.append(element('p', 'You’re all caught up. Important account updates will appear here.'));
}
async function loadAccount() {
  const a = await request('/api/account'); header(a.user, a.unread_count); banner(a); const e = a.entitlement;
  details(document.querySelector('#account-details'), [['Email',a.user.email],['Role',a.user.role],['Account status',a.user.status],['Current plan',e.plan?.name || (a.user.role === 'USER' ? e.access_type === 'COMPLIMENTARY' ? 'Complimentary access' : 'Free access' : a.user.role)],['Access type',e.access_type],['Access state',e.state],['Free access status',a.free_status],['Free access expiry',date(a.user.free_expires_at)],['Subscription status',a.subscription_status],['Paid subscription expiry',date(a.subscriptions.find(s => s.status === 'ACTIVE')?.expires_at || a.subscriptions[0]?.expires_at)],['Days remaining',e.unlimited ? 'Unlimited' : e.expires_at ? e.days_remaining : '—'],['Account created',date(a.user.created_at)]]);
  details(document.querySelector('#account-allowance'), [['Sessions used today',a.sessions_today],['Daily allowance',e.daily_sessions || 'No application quota'],['Maximum session duration',e.session_minutes ? `${e.session_minutes} minutes` : e.unlimited ? 'No user time limit' : 'Infrastructure time limit'],['Concurrent allowance',e.concurrent_sessions || 'Infrastructure limits apply'],['Active sessions',a.active_sessions]]);
  const subscriptions = document.querySelector('#account-subscriptions'); subscriptions.replaceChildren();
  for (const s of a.subscriptions) { const row = element('article', null, 'subscription-row'); row.append(element('h3', `${s.plan.name} · ${s.status}`), element('p', `${date(s.started_at)} – ${date(s.expires_at)}`), element('p', `${money(s.amount_paid, s.currency)} recorded · ${s.payment_id ? 'Provider verified' : 'Administrator activated'} · Manual renewal`, 'subtle')); subscriptions.append(row); }
  if (!a.subscriptions.length) subscriptions.append(element('p', 'No subscription yet. Choose a plan and contact your administrator for manual activation.'));
  const notifications = document.querySelector('#account-notifications'); notifications.replaceChildren(...a.notifications.slice(0,3).map(n => notificationCard(n, false)));
  if (!a.notifications.length) notifications.append(element('p', 'No notifications yet.'));
  if (new URLSearchParams(location.search).has('plan')) status.textContent = 'Contact your administrator to activate this plan. Online payment processing is not available yet.';
}
for (const [id, value] of [['currency-ngn', 'NGN'], ['currency-usd', 'USD']]) document.querySelector(`#${id}`).addEventListener('click', () => { currency = value; renderPricing(); });
document.querySelector('#signup-form').addEventListener('submit', async event => {
  event.preventDefault(); const button = event.target.querySelector('button'); button.disabled = true; const feedback = document.querySelector('#signup-status'); feedback.textContent = 'Creating your account…';
  try { await request('/api/auth/signup', {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({email:document.querySelector('#signup-email').value, password:document.querySelector('#signup-password').value, confirm_password:document.querySelector('#signup-confirm').value})}); location.assign('/login?created=1'); }
  catch(error) { feedback.textContent = error.message; }
  finally { button.disabled = false; document.querySelector('#signup-password').value = ''; document.querySelector('#signup-confirm').value = ''; }
});
document.querySelector('#login-form').addEventListener('submit', async event => {
  event.preventDefault(); const button = document.querySelector('#login-button'); button.disabled = true; const feedback = document.querySelector('#login-status'); feedback.textContent = 'Logging in…';
  try { await request('/api/auth/login', {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({email:document.querySelector('#login-email').value,password:document.querySelector('#login-password').value})}); location.assign('/browser'); }
  catch(error) { feedback.textContent = error.message; }
  finally { button.disabled = false; document.querySelector('#login-password').value = ''; }
});
document.querySelector('#logout-button').addEventListener('click', async () => { try { await request('/api/auth/logout',{method:'POST'}); location.assign('/login'); } catch(error) { status.textContent = error.message; } });
document.querySelector('#mark-all-read').addEventListener('click', async event => { event.target.disabled = true; try { await request('/api/notifications/read-all',{method:'POST'}); await loadNotifications(); } catch(error) { status.textContent = error.message; event.target.disabled = false; } });
async function initialize() {
  try { user = (await request('/api/auth/me')).user; } catch(error) { if (error.status !== 401) throw error; } header(user);
  if (user) { try { currency = (await loadPreferences()).currency; } catch (error) { status.textContent = `Preferences could not load: ${error.message}`; } }
  const page = location.pathname.slice(1); document.title = `Global Browser · ${page === 'signup' ? 'Sign Up' : page[0].toUpperCase()+page.slice(1)}`; document.querySelector(`#${page}-page`).hidden = false;
  if (page === 'pricing') { pricing = await request('/api/pricing'); renderPricing(); }
  if (page === 'account') await loadAccount();
  if (page === 'notifications') await loadNotifications();
  if (page === 'login' && location.search.includes('created=1')) document.querySelector('#login-status').textContent = 'Account created. Log in to continue.';
}
initialize().catch(error => { if (error.status === 401) location.assign('/login'); else status.textContent = error.message; });
