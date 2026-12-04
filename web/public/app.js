import { suggestRegion } from "/country.js";
import { Viewer } from "/viewer.js";
import { routingSummary, sessionRoutingLabel } from "/routing.js";
import { createAIPanel } from "/ai.js";
import { request as requestJSON, header, banner, element, defaultPreferences, loadPreferences } from "/shared.js";

const form = document.querySelector("#session-form");
const fields = document.querySelector("#session-fields");
const regionSelect = document.querySelector("#region");
const countryHint = document.querySelector("#country-hint");
const button = document.querySelector("#open-button");
const panel = document.querySelector("#session-panel");
const details = document.querySelector("#session-details");
let regions = [];
let currentUser = null;
let preferences = defaultPreferences();
const loginForm = document.querySelector('#login-form');
function showUser(user) {
  currentUser = user;
  header(user);
  loginForm.hidden = Boolean(user);
  form.hidden = !user;
  document.querySelector('#account-nav').hidden = !user;
  document.querySelector('#account-email').textContent = user ? `${user.email} · ${user.role}` : '';
  document.querySelector('#admin-link').hidden = !user || !['ADMIN', 'SUPER_ADMIN'].includes(user.role);
  fields.disabled = !user || Boolean(viewer.session);
  if (!user) { preferences = defaultPreferences(); document.querySelector('#launchpad').hidden = true; }
}
const viewer = new Viewer(requestJSON, (message) => {
  fields.disabled = !currentUser;
  details.hidden = true;
  setStatus("Closed", "Your session has ended", message);
  aiPanel.deactivate();
  renderLaunchpad();
});
const aiPanel = createAIPanel(viewer);

function renderLaunchpad() {
  const root = document.querySelector('#launchpad-destinations');
  root.replaceChildren(); document.querySelector('#launchpad').hidden = !currentUser;
  if (!preferences.destinations.length) {
    root.append(element('p', 'Save the websites and regions you use often in Settings. They’ll be ready here next time.', 'empty-state'));
    return;
  }
  for (const destination of preferences.destinations) {
    const code = destination.region || preferences.default_region;
    const region = regions.find(entry => entry.code === code && entry.enabled);
    const card = element('article', null, 'launchpad-card');
    card.append(element('span', code ? region?.name || 'Region unavailable' : 'Automatic region', 'subtle'), element('h3', destination.name), element('p', new URL(destination.url).hostname));
    const use = element('button', 'Use destination', 'secondary-button'); use.type = 'button';
    use.disabled = Boolean(viewer.session) || Boolean(code && !region);
    use.addEventListener('click', () => {
      if (!currentUser || fields.disabled || viewer.session) return;
      document.querySelector('#url').value = destination.url;
      if (code) regionSelect.value = code;
      countryHint.textContent = code ? 'Saved region selected. Routing is verified when your session starts.' : 'Using your current region selection.';
      document.querySelector('#url').focus(); form.scrollIntoView({block:'center'});
    }); card.append(use); root.append(card);
  }
}

function showSession(session) {
  const routingMessage = sessionRoutingLabel(session);
  document.querySelector('.phase-note p').textContent = routingMessage;
  document.querySelector('.session-footer').textContent = routingMessage;
  document.querySelector("#url").value = session.url;
  regionSelect.value = session.region;
  document.querySelector("#detail-url").textContent = session.url;
  const region = regions.find((entry) => entry.code === session.region);
  document.querySelector("#detail-region").textContent = `${region?.name ?? session.region} · ${session.mode} routing`;
  document.querySelector("#detail-ip").textContent = session.routing?.observed_ip || 'Unverified';
  document.querySelector("#detail-country").textContent = session.routing?.observed_region || 'Unverified';
  document.querySelector("#detail-proxy").textContent = session.routing?.proxy_configured === true ? 'Yes' : 'No';
  document.querySelector("#detail-verification").textContent = session.routing?.status === 'verified' && session.routing?.verified_by === 'chromium' ? 'VERIFIED by Chromium' : session.mode === 'local' ? 'Local routing' : 'Unverified';
  document.querySelector("#detail-id").textContent = session.id;
  document.querySelector("#detail-created").textContent = new Date(session.created_at).toLocaleString();
  details.hidden = false;
  setStatus("Ready", "Your browser is ready", routingMessage);
  aiPanel.activate();
}

function setStatus(badge, title, message, isError = false) {
  document.querySelector("#status-badge").textContent = badge;
  document.querySelector("#status-title").textContent = title;
  document.querySelector("#status-message").textContent = message;
  panel.classList.toggle("has-error", isError);
}

async function initialize() {
  try {
    const data = await requestJSON("/api/regions");
    regions = data.regions;
    const routingMessage = routingSummary(data.mode);
    document.querySelector('.phase-note p').textContent = routingMessage;
    document.querySelector('.session-footer').textContent = routingMessage;
    document.querySelector('.viewer-note').textContent = routingMessage + ' Click the display to type; Escape returns keyboard focus.';
    const available = regions.filter((region) => region.enabled);
    if (available.length === 0) throw new Error("No regions are enabled. Check the server configuration.");
    regionSelect.replaceChildren();
    for (const region of regions) {
      const option = document.createElement("option");
      option.value = region.code;
      option.textContent = `${region.name} (${region.code})${region.enabled ? '' : ' — Not configured'}`;
      option.disabled = !region.enabled;
      regionSelect.append(option);
    }
    let timezone = "";
    try { timezone = Intl.DateTimeFormat().resolvedOptions().timeZone; } catch { /* Use locale fallback. */ }
    const suggestion = suggestRegion(regions, data.default_region, timezone, navigator.languages ?? [navigator.language]);
    regionSelect.value = suggestion.code;
    countryHint.textContent = suggestion.message;
    document.querySelector("#region-count").textContent = `${available.length} configured`;
    try {
      const account = await requestJSON('/api/auth/me');
      showUser(account.user);
      const detail = await requestJSON("/api/account");
      header(account.user, detail.unread_count); banner(detail);
      try {
        preferences = await loadPreferences();
        if (regions.some(region => region.enabled && region.code === preferences.default_region)) {
          regionSelect.value = preferences.default_region;
          countryHint.textContent = 'Your preferred region. You can change it before starting.';
        }
      } catch (error) { countryHint.textContent = `Preferences could not load: ${error.message}`; }
      await viewer.restore();
      if (viewer.session) showSession(viewer.session);
      fields.disabled = Boolean(viewer.session);
      renderLaunchpad();
    } catch (error) {
      showUser(null);
      if (error.status !== 401) document.querySelector('#login-status').textContent = error.message;
    }
  } catch (error) {
    regionSelect.replaceChildren(new Option("Regions unavailable", ""));
    countryHint.textContent = "Reload this page after the server is available.";
    setStatus("Unavailable", "Could not load regions", error.message, true);
  }
}

regionSelect.addEventListener("change", () => {
  countryHint.textContent = "Region selected manually. Routing status will be shown for your session.";
});

form.addEventListener("submit", async (event) => {
  event.preventDefault();
  if (!currentUser || fields.disabled || viewer.session) return;
  const request = { url: document.querySelector("#url").value.trim(), region: regionSelect.value };
  fields.disabled = true;
  panel.setAttribute("aria-busy", "true");
  button.textContent = "Validating destination…";
  details.hidden = true;
  setStatus("Creating", "Checking your destination", "Checking the destination and starting your isolated Chromium browser.");
  try {
    const session = await requestJSON("/api/sessions", {
      method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(request),
    });
    // Destination content is streamed as pixels; it never runs inside this page.
    showSession(session);
    viewer.start(session);
    renderLaunchpad();
    const account = await requestJSON("/api/account"); header(currentUser, account.unread_count); banner(account);
  } catch (error) {
    setStatus("Unable to create", "Let’s check that destination", error.message, true);
  } finally {
    fields.disabled = Boolean(viewer.session);
    button.textContent = "Open Browser ↗";
    panel.setAttribute("aria-busy", "false");
  }
});

loginForm.addEventListener('submit', async (event) => {
  event.preventDefault();
  const loginButton = document.querySelector('#login-button');
  loginButton.disabled = true;
  document.querySelector('#login-status').textContent = 'Logging in…';
  try {
    const data = await requestJSON('/api/auth/login', {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({email:document.querySelector('#login-email').value, password:document.querySelector('#login-password').value})});
    document.querySelector('#login-password').value = '';
    showUser(data.user);
    await initialize();
  } catch (error) {
    document.querySelector('#login-password').value = '';
    document.querySelector('#login-status').textContent = error.message;
  } finally { loginButton.disabled = false; }
});
document.querySelector('#logout-button').addEventListener('click', async () => {
  try {
    await requestJSON('/api/auth/logout', {method:'POST'});
    viewer.finish('Logged out. Your browser sessions have closed.');
    viewer.root.hidden = true;
    showUser(null);
    document.querySelector('#login-status').textContent = 'Logged out.';
  } catch (error) { setStatus('Unavailable', 'Logout could not complete', error.message, true); }
});

initialize();
