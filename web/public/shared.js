let csrfToken = null;
let csrfPending = null;
export async function request(path, options = {}) {
  const headers = new Headers(options.headers || {});
  const method = (options.method || 'GET').toUpperCase();
  if (!['GET', 'HEAD', 'OPTIONS'].includes(method)) {
    if (!csrfToken) {
      csrfPending ||= fetch('/api/auth/csrf', {credentials: 'same-origin', signal: AbortSignal.timeout(15000)}).then(async response => {
        if (!response.ok) throw new Error('Could not prepare your form. Reload and try again.');
        csrfToken = (await response.json()).csrf_token;
      }).finally(() => { csrfPending = null; });
      await csrfPending;
    }
    headers.set('X-CSRF-Token', csrfToken);
  }
  const response = await fetch(path, {...options, headers, credentials: 'same-origin', signal: options.signal || AbortSignal.timeout(220000)});
  const data = response.status === 204 ? null : await response.json();
  if (!response.ok) {
    if (data?.error?.code === 'csrf_denied') csrfToken = null;
    const error = new Error(data?.error?.message || 'The request could not be completed.');
    error.status = response.status; error.code = data?.error?.code;
    throw error;
  }
  if (data?.csrf_token) csrfToken = data.csrf_token;
  if (path === '/api/auth/logout') csrfToken = null;
  return data;
}
export function money(amount, currency) {
  const units = BigInt(amount);
  return `${currency === 'NGN' ? '₦' : '$'}${(units / 100n).toLocaleString('en-US')}.${String(units % 100n).padStart(2, '0')}`;
}
export function decimal(amount) { const n = BigInt(amount); return `${n / 100n}.${String(n % 100n).padStart(2, '0')}`; }
export function minorUnits(value) {
  if (!/^(0|[1-9]\d*)(\.\d{1,2})?$/.test(value.trim())) throw new Error('Enter a price with at most two decimal places.');
  const [whole, fraction = ''] = value.trim().split('.');
  const result = BigInt(whole) * 100n + BigInt(fraction.padEnd(2, '0'));
  if (result > 1000000000000n) throw new Error('The price is too large.');
  return Number(result);
}
export const date = value => value ? new Date(value).toLocaleString() : '—';
export function element(tag, text, className) { const node = document.createElement(tag); if (text != null) node.textContent = text; if (className) node.className = className; return node; }
export function header(user, unread = 0) {
  const publicNav = document.querySelector('#public-nav'); if (publicNav) publicNav.hidden = !!user;
  const nav = document.querySelector('#account-nav'); if (nav) nav.hidden = !user;
  const email = document.querySelector('#account-email'); if (email) email.textContent = user ? user.email : '';
  const admin = document.querySelector('#admin-link'); if (admin) admin.hidden = !user || !['ADMIN', 'SUPER_ADMIN'].includes(user.role);
  const badge = document.querySelector('#unread-count'); if (badge) { badge.textContent = String(unread); badge.hidden = unread === 0; }
}
export function banner(account) {
  const root = document.querySelector('#access-banner'); if (!root) return;
  const e = account.entitlement; root.hidden = e.can_start && e.state !== 'EXPIRING_SOON';
  root.replaceChildren();
  if (root.hidden) return;
  root.append(element('span', e.can_start ? `Your access expires in ${e.days_remaining} day(s). Renew to avoid interruption.` : e.reason));
  const link = element('a', 'View Plans', 'button-link'); link.href = '/pricing'; root.append(link);
}
export function defaultPreferences() {
  return {theme:'system', currency:'NGN', default_region:'', reduced_motion:false, compact_mode:false, destinations:[]};
}
export function applyPreferences(preferences, remember = false) {
  document.documentElement.dataset.theme = preferences.theme;
  document.documentElement.dataset.density = preferences.compact_mode ? 'compact' : 'comfortable';
  document.documentElement.dataset.motion = preferences.reduced_motion ? 'reduced' : 'system';
  if (remember) {
    try { localStorage.setItem('global-browser-theme', preferences.theme); } catch {}
  }
}
export async function loadPreferences() {
  const preferences = await request('/api/preferences');
  applyPreferences(preferences, true);
  return preferences;
}
// Only the visual theme is cached on this device; saved destinations stay account-private.
try {
  const theme = localStorage.getItem('global-browser-theme');
  document.documentElement.dataset.theme = ['system','light','dark'].includes(theme) ? theme : 'system';
} catch { document.documentElement.dataset.theme = 'system'; }
export function activeNavigation() {
  for (const link of document.querySelectorAll('.site-header a[href]')) {
    if (link.getAttribute('href') === location.pathname) link.setAttribute('aria-current', 'page');
  }
}
activeNavigation();
