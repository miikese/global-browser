import { suggestRegion } from "/country.js";
import { Viewer } from "/viewer.js";

const form = document.querySelector("#session-form");
const fields = document.querySelector("#session-fields");
const regionSelect = document.querySelector("#region");
const countryHint = document.querySelector("#country-hint");
const button = document.querySelector("#open-button");
const panel = document.querySelector("#session-panel");
const details = document.querySelector("#session-details");
let regions = [];
let currentUser = null;
const loginForm = document.querySelector('#login-form');
function showUser(user) {
  currentUser = user;
  loginForm.hidden = Boolean(user);
  form.hidden = !user;
  document.querySelector('#account-nav').hidden = !user;
  document.querySelector('#account-email').textContent = user ? `${user.email} · ${user.role}` : '';
  document.querySelector('#admin-link').hidden = !user || !['ADMIN', 'SUPER_ADMIN'].includes(user.role);
  fields.disabled = !user || Boolean(viewer.session);
}
const viewer = new Viewer(requestJSON, (message) => {
  fields.disabled = false;
  setStatus("Closed", "Your session has ended", message);
});

function setStatus(badge, title, message, isError = false) {
  document.querySelector("#status-badge").textContent = badge;
  document.querySelector("#status-title").textContent = title;
  document.querySelector("#status-message").textContent = message;
  panel.classList.toggle("has-error", isError);
}

async function requestJSON(path, options = {}) {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), 220000);
  try {
    const response = await fetch(path, { ...options, signal: controller.signal });
    const data = response.status === 204 ? null : await response.json();
    if (!response.ok) {
      const error = new Error(data.error?.message ?? "The request could not be completed.");
      error.status = response.status;
      throw error;
    }
    return data;
  } catch (error) {
    if (error.name === "AbortError") throw new Error("The server took too long to respond. Please try again.");
    if (error instanceof TypeError || error instanceof SyntaxError) throw new Error("Could not reach the server. Check that it is running and try again.");
    throw error;
  } finally {
    clearTimeout(timer);
  }
}

async function initialize() {
  try {
    const data = await requestJSON("/api/regions");
    regions = data.regions;
    const routingMessage = data.mode === 'webshare' ? 'Webshare routing — selected region must pass outbound verification.' : data.mode === 'provider' ? 'Provider routing — selected region must pass outbound verification.' : 'Local routing mode — selected region does not change the external IP.';
    document.querySelector('.phase-note p').textContent = routingMessage;
    document.querySelector('.session-footer').textContent = routingMessage;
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
      await viewer.restore();
      fields.disabled = Boolean(viewer.session);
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
    document.querySelector("#detail-url").textContent = session.url;
    const region = regions.find((entry) => entry.code === session.region);
    document.querySelector("#detail-region").textContent = `${region?.name ?? session.region} · ${session.mode} routing`;
    document.querySelector("#detail-ip").textContent = session.routing?.observed_ip || 'Unverified';
    document.querySelector("#detail-country").textContent = session.routing?.observed_region || 'Unverified';
    document.querySelector("#detail-verification").textContent = session.routing?.status === 'verified' ? 'VERIFIED' : 'Local routing';
    document.querySelector("#detail-id").textContent = session.id;
    document.querySelector("#detail-created").textContent = new Date(session.created_at).toLocaleString();
    details.hidden = false;
    setStatus("Ready", "Your browser is ready", session.message);
    viewer.start(session);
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

const theme = document.querySelector('#theme');
try { theme.value = localStorage.getItem('global-browser-theme') || 'system'; } catch {}
function applyTheme() { document.documentElement.dataset.theme = theme.value; }
theme.addEventListener('change', () => { applyTheme(); try { localStorage.setItem('global-browser-theme', theme.value); } catch {} });
applyTheme();
