// AI summary panel. All traffic is same-origin to /api/ai; no provider keys
// ever reach this file. Session Bearer token authorizes page extraction.
import { request } from '/shared.js';

export function createAIPanel(viewer) {
  const panel = document.querySelector('#ai-panel');
  const button = document.querySelector('#ai-summarize');
  const focus = document.querySelector('#ai-focus');
  const status = document.querySelector('#ai-status');
  const result = document.querySelector('#ai-result');
  const summary = document.querySelector('#ai-summary');
  const sources = document.querySelector('#ai-sources');
  const usage = document.querySelector('#ai-usage');
  let enabled = false;

  function show(message, isError = false) {
    status.textContent = message;
    status.classList.toggle('error-copy', isError);
  }

  async function refreshUsage() {
    try {
      const data = await request('/api/ai/usage');
      if (!data.enabled) {
        enabled = false;
        panel.hidden = true;
        return;
      }
      enabled = true;
      panel.hidden = !viewer.session;
      usage.textContent = `${data.today}/${data.daily_limit} today`;
    } catch {
      enabled = false;
      panel.hidden = true;
    }
  }

  async function summarize() {
    const session = viewer.session;
    if (!session || !enabled) return;
    button.disabled = true;
    result.hidden = true;
    show('Reading this page and asking the model…');
    try {
      const data = await request(`/api/ai/sessions/${encodeURIComponent(session.id)}/summarize`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          Authorization: `Bearer ${session.access_token}`,
        },
        body: JSON.stringify(focus.value.trim() ? { focus: focus.value.trim() } : {}),
      });
      summary.textContent = data.summary;
      sources.replaceChildren();
      for (const source of data.sources || []) {
        const item = document.createElement('li');
        const link = document.createElement('a');
        link.href = source.url;
        link.target = '_blank';
        link.rel = 'noopener noreferrer';
        link.textContent = source.title || source.url;
        item.append(link);
        sources.append(item);
      }
      result.hidden = false;
      usage.textContent = `${data.usage.today}/${data.usage.daily_limit} today`;
      show('Summary ready. Sources list only the page you are viewing.');
    } catch (error) {
      show(error.message, true);
    } finally {
      button.disabled = false;
    }
  }

  button.addEventListener('click', summarize);
  focus.addEventListener('keydown', (event) => {
    if (event.key === 'Enter') { event.preventDefault(); summarize(); }
  });

  return {
    async activate() {
      panel.hidden = true;
      result.hidden = true;
      show('');
      await refreshUsage();
    },
    deactivate() {
      panel.hidden = true;
      result.hidden = true;
      focus.value = '';
      show('');
    },
  };
}
