export const localRoutingMessage = 'Local routing mode — selected region does not change the external IP.';

export function routingSummary(mode) {
  if (mode === 'local') return localRoutingMessage;
  if (mode === 'webshare' || mode === 'provider') {
    return `${mode === 'webshare' ? 'Webshare' : 'Provider'} routing — selected region must pass Chromium verification.`;
  }
  return 'Routing status unavailable.';
}

export function sessionRoutingLabel(session) {
  const routing = session.routing;
  if (session.mode === 'local' && routing?.mode === 'local' && routing.status === 'local' && !routing.proxy_configured) return localRoutingMessage;
  if (['webshare', 'provider'].includes(session.mode) && routing?.mode === session.mode && routing.status === 'verified'
      && routing.proxy_configured === true && routing.verified_by === 'chromium'
      && routing.observed_region === session.region && routing.observed_ip) {
    return `${session.mode === 'webshare' ? 'Webshare' : 'Provider'} routing — ${routing.observed_region} verified`;
  }
  return 'Routing verification unavailable.';
}
