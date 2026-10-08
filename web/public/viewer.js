// A single tab owns its temporary access token. It never appears in a URL.
import { sessionRoutingLabel } from '/routing.js';

export class Viewer {
  constructor(requestJSON, onEnd) {
    this.request = requestJSON;
    this.onEnd = onEnd;
    this.root = document.querySelector('#browser-view');
    this.canvas = document.querySelector('#browser-screen');
    this.context = this.canvas.getContext('2d', { alpha: false });
    this.address = document.querySelector('#browser-url');
    this.status = document.querySelector('#browser-status');
    this.fields = document.querySelector('#browser-controls');
    this.endButton = document.querySelector('#end-session');
    this.fullscreenButton = document.querySelector('#browser-fullscreen');
    this.bind();
  }
  persist() {
    try {
      if (this.session) sessionStorage.setItem('global-browser-session', JSON.stringify(this.session));
      else sessionStorage.removeItem('global-browser-session');
    } catch { /* Reconnection still works until this page is reloaded. */ }
  }
  async restore() {
    let saved;
    try {
      saved = JSON.parse(sessionStorage.getItem('global-browser-session'));
      if (!saved?.id || !saved?.access_token) return;
      const session = await this.request(`/api/sessions/${encodeURIComponent(saved.id)}`, { headers: { Authorization: `Bearer ${saved.access_token}` } });
      this.start({ ...session, access_token: saved.access_token });
    } catch (error) {
      if (saved?.id && saved?.access_token && ![401, 403, 404].includes(error.status)) {
        // An offline refresh is not proof that the session ended. The socket
        // still requires the account cookie and session token before controls.
        this.start(saved);
      } else { try { sessionStorage.removeItem('global-browser-session'); } catch {} }
    }
  }
  start(session) {
    this.session = session;
    this.persist();
    this.stopped = false;
    this.retries = 0;
    this.root.hidden = false;
    document.body.classList.add('browser-active');
    this.canvas.width = session.width;
    this.canvas.height = session.height;
    this.address.value = session.url;
    this.context.fillStyle = '#ffffff';
    this.context.fillRect(0, 0, this.canvas.width, this.canvas.height);
    document.querySelector('#browser-region').textContent = `${session.region} · ${session.mode} routing`;
    document.querySelector('.viewer-note').textContent = sessionRoutingLabel(session) + ' Click the display to type; Escape returns keyboard focus.';
    clearInterval(this.countdownTimer);
    const countdown = () => {
      if (session.unlimited) { document.querySelector('#browser-expires').textContent = 'Owner session · no user time limit'; return; }
      const seconds = Math.max(0, Math.ceil((new Date(session.expires_at) - Date.now()) / 1000));
      document.querySelector('#browser-expires').textContent = `${seconds < 60 ? 'Expiring soon · ' : ''}${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')} remaining`;
    };
    countdown();
    this.countdownTimer = setInterval(countdown, 1000);
    this.connect();
    clearTimeout(this.expiryTimer);
    if (!session.unlimited) this.expiryTimer = setTimeout(() => this.finish('Session expired. Open a new browser to continue.'), Math.max(0, new Date(session.expires_at) - Date.now()));
    this.root.scrollIntoView({ behavior: 'smooth', block: 'start' });
  }
  setStatus(message, error = false) {
    this.status.textContent = message;
    this.root.classList.toggle('has-error', error);
  }
  connect() {
    if (this.stopped) return;
    this.fields.disabled = true;
    this.ready = false;
    this.setStatus(this.retries ? 'Disconnected. Reconnecting…' : 'Connecting to your browser…');
    const scheme = location.protocol === 'https:' ? 'wss:' : 'ws:';
    const socket = new WebSocket(`${scheme}//${location.host}/api/sessions/${encodeURIComponent(this.session.id)}/ws`);
    socket.binaryType = 'blob';
    this.socket = socket;
    const session = this.session;
    socket.onopen = () => {
      if (this.socket === socket && !this.stopped && this.session === session) socket.send(JSON.stringify({ type: 'authenticate', token: session.access_token }));
    };
    socket.onmessage = async (event) => {
      if (this.socket !== socket || this.stopped) return;
      if (event.data instanceof Blob) {
        try {
          const bitmap = await createImageBitmap(event.data);
          if (this.socket === socket && !this.stopped) this.context.drawImage(bitmap, 0, 0);
          bitmap.close();
          if (socket.readyState === WebSocket.OPEN) socket.send(JSON.stringify({ type: 'ack' }));
        } catch {
          if (this.socket === socket && !this.stopped) {
            this.setStatus('STREAM_FAILED: Browser image could not be decoded. Reconnecting…', true);
            socket.close();
          }
        }
        return;
      }
      let message;
      try { message = JSON.parse(event.data); }
      catch { socket.close(); return; }
      if (message.type === 'ready') {
        this.ready = true;
        this.retries = 0;
        this.fields.disabled = false;
        this.endButton.disabled = false;
        this.fullscreenButton.disabled = false;
        this.setStatus('Connected · Click the display to type');
      } else if (message.type === 'state') {
        const count = message.state.tab_count || 1;
        document.querySelector('#browser-tab-next').textContent = `Tabs (${count})`;
        document.querySelector('#browser-tab-next').disabled = count < 2;
        document.querySelector('#browser-tab-close').disabled = !message.state.can_close_tab;
        const diagnostics = document.querySelector('#browser-diagnostics');
        diagnostics.replaceChildren();
        for (const item of message.state.diagnostics || []) {
          const row = document.createElement('li');
          row.textContent = `${item.category} · ${item.resource}${item.status ? ' · HTTP ' + item.status : ''}`;
          diagnostics.append(row);
        }
        if (!diagnostics.children.length) { const row = document.createElement('li'); row.textContent = 'No errors reported in this tab.'; diagnostics.append(row); }
        if (document.activeElement !== this.address) this.address.value = message.state.url;
        document.querySelector('#browser-title').textContent = message.state.title || 'Your browser';
        if (message.state.error) this.setStatus(`${message.state.error_code ? message.state.error_code + ': ' : ''}${message.state.error}`, true);
        else if (Date.now() > (this.errorUntil || 0)) this.setStatus(message.state.notice || (message.state.loading ? 'Loading page…' : 'Connected · Click the display to type'));
      } else if (message.type === 'error') {
        this.errorUntil = Date.now() + 7000;
        this.setStatus(`${message.code ? message.code + ': ' : ''}${message.message}`, true);
      } else if (message.type === 'ended') {
        const messages = { expired: 'Session expired.', crashed: 'Chromium stopped unexpectedly.', ended: 'Session ended.', disconnected: 'Session closed after disconnection.', server_stopped: 'The server stopped.', account_closed:'Account session ended.', admin_ended:'An administrator ended this session.' };
        this.finish(`${messages[message.reason] || 'Session closed.'} Open a new browser to continue.`);
      }
    };
    socket.onerror = () => {
      if (this.socket === socket && !this.stopped) this.setStatus('WEBSOCKET_FAILED: Browser connection failed. Reconnecting…', true);
    };
    socket.onclose = (event) => {
      if (this.socket !== socket || this.stopped) return;
      this.ready = false;
      this.fields.disabled = true;
      this.retries += 1;
      this.setStatus('Disconnected. Reconnecting…', true);
      // A policy close can also mean the old controller is still releasing its
      // lease during refresh. Verify through the authenticated API before
      // calling a recoverable transport interruption a closed browser.
      this.reconnect(session);
    };
  }
  async reconnect(session) {
    try {
      await this.request(`/api/sessions/${encodeURIComponent(session.id)}`, {
        headers: { Authorization: `Bearer ${session.access_token}` }, signal: AbortSignal.timeout(6000),
      });
    } catch (error) {
      if (this.stopped || this.session !== session) return;
      if ([401, 403, 404].includes(error.status)) {
        this.finish(error.status === 401 ? 'Your login ended. Log in again to continue.' : 'This browser session is no longer available. Open a new browser to continue.');
        return;
      }
      this.setStatus('Connection interrupted. Retrying while the session is available…', true);
    }
    if (this.stopped || this.session !== session) return;
    this.reconnectTimer = setTimeout(() => this.connect(), Math.min(5000, 500 * 2 ** Math.min(this.retries, 4)));
  }
  send(command) {
    if (!this.ready || this.socket?.readyState !== WebSocket.OPEN || this.socket.bufferedAmount > 65536) return;
    this.socket.send(JSON.stringify(command));
  }
  finish(message) {
    if (this.stopped && !this.session) return;
    this.stopped = true;
    this.ready = false;
    clearTimeout(this.reconnectTimer);
    clearInterval(this.countdownTimer);
    clearTimeout(this.expiryTimer);
    const socket = this.socket;
    this.socket = null;
    socket?.close();
    document.body.classList.remove('browser-active');
    if (document.fullscreenElement === this.root) document.exitFullscreen().catch(() => {});
    this.fields.disabled = true;
    this.endButton.disabled = true;
    this.fullscreenButton.disabled = true;
    this.root.hidden = true;
    this.address.value = '';
    this.context.clearRect(0, 0, this.canvas.width, this.canvas.height);
    document.querySelector('#browser-title').textContent = 'Your browser';
    document.querySelector('#browser-region').textContent = '';
    document.querySelector('#browser-expires').textContent = '';
    document.querySelector('#browser-diagnostics').replaceChildren();
    document.querySelector('#browser-tab-next').textContent = 'Tabs (0)';
    document.querySelector('#browser-tab-next').disabled = true;
    document.querySelector('#browser-tab-close').disabled = true;
    this.session = null;
    this.persist();
    this.setStatus(message);
    this.onEnd(message);
  }
  async end() {
    if (!this.session) { this.root.hidden = true; return; }
    this.endButton.disabled = true;
    try {
      await this.request(`/api/sessions/${encodeURIComponent(this.session.id)}`, { method: 'DELETE', headers: { Authorization: `Bearer ${this.session.access_token}` } });
      this.finish('Session ended. Chromium and its temporary profile have been closed.');
    } catch (error) {
      if ([401, 403, 404].includes(error.status)) this.finish('This browser session has ended.');
      else this.setStatus(error.message, true);
    }
    finally { this.endButton.disabled = !this.session; }
  }
  bind() {
    this.fullscreenButton.hidden = !document.fullscreenEnabled || !this.root.requestFullscreen;
    this.fullscreenButton.addEventListener('click', async () => {
      try {
        if (document.fullscreenElement === this.root) await document.exitFullscreen();
        else await this.root.requestFullscreen();
      } catch { this.setStatus('Fullscreen is unavailable. You can continue browsing here.', true); }
    });
    document.addEventListener('fullscreenchange', () => {
      const expanded = document.fullscreenElement === this.root;
      this.fullscreenButton.textContent = expanded ? 'Exit fullscreen' : 'Fullscreen';
      this.fullscreenButton.setAttribute('aria-label', expanded ? 'Exit fullscreen' : 'Enter fullscreen');
      this.fullscreenButton.setAttribute('aria-pressed', String(expanded));
    });
    this.endButton.addEventListener('click', () => this.end());
    document.querySelector('#navigation-form').addEventListener('submit', (event) => {
      event.preventDefault();
      this.send({ type: 'navigate', url: this.address.value.trim() });
      this.address.blur();
      this.setStatus('Loading page…');
    });
    for (const type of ['back', 'forward', 'reload']) document.querySelector(`#browser-${type}`).addEventListener('click', () => this.send({ type }));
    for (const [id, type] of [['browser-tab-next', 'tab_next'], ['browser-tab-close', 'tab_close']]) document.querySelector(`#${id}`).addEventListener('click', () => this.send({ type }));
    const modifiers = (event) => (event.altKey ? 1 : 0) | (event.ctrlKey ? 2 : 0) | (event.metaKey ? 4 : 0) | (event.shiftKey ? 8 : 0);
    const position = (event) => {
      const rect = this.canvas.getBoundingClientRect();
      return { x: Math.min(this.canvas.width - 1, Math.max(0, (event.clientX - rect.left) * this.canvas.width / rect.width)), y: Math.min(this.canvas.height - 1, Math.max(0, (event.clientY - rect.top) * this.canvas.height / rect.height)), modifiers: modifiers(event) };
    };
    let lastMove = 0;
    this.canvas.addEventListener('pointermove', (event) => {
      if (Date.now() - lastMove < 40) return;
      lastMove = Date.now();
      this.send({ type: 'mousemove', ...position(event) });
    });
    for (const [dom, type] of [['pointerdown', 'mousedown'], ['pointerup', 'mouseup']]) this.canvas.addEventListener(dom, (event) => {
      if (event.button > 2) return;
      event.preventDefault();
      this.canvas.focus();
      if (dom === 'pointerdown') this.canvas.setPointerCapture(event.pointerId);
      this.send({ type, ...position(event), button: ['left', 'middle', 'right'][event.button] });
    });
    this.canvas.addEventListener('contextmenu', (event) => event.preventDefault());
    this.canvas.addEventListener('wheel', (event) => {
      event.preventDefault();
      const scale = event.deltaMode === 1 ? 16 : event.deltaMode === 2 ? 600 : 1;
      this.send({ type: 'scroll', ...position(event), delta_x: Math.max(-2000, Math.min(2000, event.deltaX * scale)), delta_y: Math.max(-2000, Math.min(2000, event.deltaY * scale)) });
    }, { passive: false });
    for (const type of ['keydown', 'keyup']) this.canvas.addEventListener(type, (event) => {
      // Escape releases keyboard focus so the rest of the page stays reachable.
      if (event.key === 'Escape') { this.canvas.blur(); return; }
      if (event.isComposing) return;
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'v') return;
      event.preventDefault();
      this.send({ type, key: event.key, code: event.code, modifiers: modifiers(event) });
    });
    this.canvas.addEventListener('paste', (event) => {
      event.preventDefault();
      const text = event.clipboardData?.getData('text/plain');
      if (text) this.send({ type: 'text', text: text.slice(0, 512) });
    });
  }
}
