import {request, element, header, date, defaultPreferences, applyPreferences, loadPreferences} from '/shared.js';

const status = document.querySelector('#settings-status');
const form = document.querySelector('#settings-form');
const fields = document.querySelector('#settings-fields');
const input = id => document.querySelector(`#${id}`);
let regions = [];

function regionOptions(select, selected, automaticLabel) {
  select.replaceChildren(new Option(automaticLabel, ''));
  for (const region of regions) {
    if (region.enabled || region.code === selected) {
      const option = new Option(`${region.name} (${region.code})${region.enabled ? '' : ' — unavailable'}`, region.code);
      option.disabled = !region.enabled;
      select.append(option);
    }
  }
  if (selected && !regions.some(region => region.code === selected)) {
    const missing = new Option(`${selected} — unavailable`, selected); missing.disabled = true; select.append(missing);
  }
  select.value = selected;
}

function readForm() {
  return {
    theme: input('setting-theme').value,
    currency: input('setting-currency').value,
    default_region: input('setting-region').value,
    reduced_motion: input('setting-motion').checked,
    compact_mode: input('setting-compact').checked,
    destinations: [...document.querySelectorAll('.destination-row')].map(row => ({
      name: row.querySelector('[data-field="name"]').value.trim(),
      url: row.querySelector('[data-field="url"]').value.trim(),
      region: row.querySelector('[data-field="region"]').value,
    })),
  };
}

function renderDestinations(destinations) {
  const root = input('destination-editor');
  root.replaceChildren();
  if (!destinations.length) root.append(element('p', 'Your launchpad is empty. Add a website you return to often.', 'empty-state'));
  destinations.forEach((destination, index) => {
    const row = element('article', null, 'destination-row');
    const heading = element('div', null, 'toolbar');
    const remove = element('button', 'Remove', 'text-button'); remove.type = 'button';
    remove.setAttribute('aria-label', `Remove destination ${index + 1}`);
    remove.addEventListener('click', () => {
      const items = readForm().destinations; items.splice(index, 1); renderDestinations(items);
      input('add-destination').focus(); status.textContent = 'Destination removed. Save changes to update your launchpad.';
    });
    heading.append(element('h3', `Destination ${String(index + 1).padStart(2, '0')}`), remove); row.append(heading);
    const grid = element('div', null, 'form-grid');
    for (const [field, label, type, value] of [['name','Name','text',destination.name],['url','Website URL','url',destination.url]]) {
      const group = element('div'); const id = `destination-${index}-${field}`;
      const control = element('input'); control.id = id; control.type = type; control.dataset.field = field;
      control.value = value; control.required = true; control.maxLength = field === 'name' ? 60 : 2048;
      control.autocomplete = 'off'; if (field === 'url') { control.placeholder = 'https://example.com'; control.spellcheck = false; }
      const caption = element('label', label); caption.htmlFor = id; group.append(caption, control); grid.append(group);
    }
    row.append(grid);
    const label = element('label', 'Region'); label.htmlFor = `destination-${index}-region`;
    const select = element('select'); select.id = label.htmlFor; select.dataset.field = 'region';
    regionOptions(select, destination.region, 'Use my preferred region'); row.append(label, select); root.append(row);
  });
  input('add-destination').disabled = destinations.length >= 8;
}

function render(preferences) {
  input('setting-theme').value = preferences.theme;
  input('setting-currency').value = preferences.currency;
  input('setting-motion').checked = preferences.reduced_motion;
  input('setting-compact').checked = preferences.compact_mode;
  regionOptions(input('setting-region'), preferences.default_region, 'Automatic suggestion');
  renderDestinations(preferences.destinations);
  applyPreferences(preferences);
}

form.addEventListener('change', () => {
  applyPreferences(readForm());
  status.textContent = 'Previewing your changes. Save when you’re ready.';
});
input('add-destination').addEventListener('click', () => {
  const items = readForm().destinations;
  if (items.length >= 8) return;
  items.push({name:'', url:'', region:''}); renderDestinations(items);
  input(`destination-${items.length - 1}-name`).focus();
  status.textContent = 'New destination added. Enter its details, then save changes.';
});
input('reset-settings').addEventListener('click', () => {
  render(defaultPreferences()); status.textContent = 'Defaults restored in the form. Save changes to apply them to your account.';
});
form.addEventListener('submit', async event => {
  event.preventDefault();
  const preferences = readForm(); fields.disabled = true; status.textContent = 'Saving your settings…';
  try {
    const saved = await request('/api/preferences', {method:'PUT', headers:{'Content-Type':'application/json'}, body:JSON.stringify(preferences)});
    render(saved); applyPreferences(saved, true); status.textContent = 'Your settings are saved.';
    input('settings-save-note').textContent = 'Saved to your account.';
  } catch (error) {
    if (error.status === 401) location.assign('/login'); else status.textContent = error.message;
  } finally { fields.disabled = false; }
});
input('logout-button').addEventListener('click', async event => {
  event.target.disabled = true;
  try { await request('/api/auth/logout', {method:'POST'}); location.assign('/login'); }
  catch (error) { status.textContent = error.message; event.target.disabled = false; }
});

async function initialize() {
  const account = await request('/api/account'); header(account.user, account.unread_count);
  const [data, preferences] = await Promise.all([request('/api/regions'), loadPreferences()]);
  regions = data.regions; render(preferences); fields.disabled = false; status.textContent = '';
  const modes = {webshare:'Webshare routing', provider:'Provider routing', local:'Local routing'};
  input('settings-routing').textContent = `${modes[data.mode] || 'Configured routing'}. ${data.mode === 'local' ? 'Choosing a region does not change your external IP in local mode.' : 'Every new session must verify its selected country before opening.'}`;
  const details = input('settings-account-details');
  for (const [label, value] of [['Email', account.user.email], ['Role', account.user.role], ['Status', account.user.status], ['Joined', date(account.user.created_at)]]) {
    const row = element('div'); row.append(element('dt', label), element('dd', value)); details.append(row);
  }
}
initialize().catch(error => {
  if (error.status === 401) location.assign('/login'); else status.textContent = error.message;
});
