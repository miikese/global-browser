import { suggestRegion } from "/country.js";

const form = document.querySelector("#session-form");
const fields = document.querySelector("#session-fields");
const regionSelect = document.querySelector("#region");
const countryHint = document.querySelector("#country-hint");
const button = document.querySelector("#open-button");
const panel = document.querySelector("#session-panel");
const details = document.querySelector("#session-details");
let regions = [];

function setStatus(badge, title, message, isError = false) {
  document.querySelector("#status-badge").textContent = badge;
  document.querySelector("#status-title").textContent = title;
  document.querySelector("#status-message").textContent = message;
  panel.classList.toggle("has-error", isError);
}

async function requestJSON(path, options = {}) {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), 15000);
  try {
    const response = await fetch(path, { ...options, signal: controller.signal });
    const data = await response.json();
    if (!response.ok) throw new Error(data.error?.message ?? "The request could not be completed.");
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
    const available = regions.filter((region) => region.enabled);
    if (available.length === 0) throw new Error("No regions are enabled. Check the server configuration.");
    regionSelect.replaceChildren();
    for (const region of available) {
      const option = document.createElement("option");
      option.value = region.code;
      option.textContent = `${region.name} (${region.code})`;
      regionSelect.append(option);
    }
    let timezone = "";
    try { timezone = Intl.DateTimeFormat().resolvedOptions().timeZone; } catch { /* Use locale fallback. */ }
    const suggestion = suggestRegion(regions, data.default_region, timezone, navigator.languages ?? [navigator.language]);
    regionSelect.value = suggestion.code;
    countryHint.textContent = suggestion.message;
    document.querySelector("#region-count").textContent = `${available.length} configured`;
    fields.disabled = false;
  } catch (error) {
    regionSelect.replaceChildren(new Option("Regions unavailable", ""));
    countryHint.textContent = "Reload this page after the server is available.";
    setStatus("Unavailable", "Could not load regions", error.message, true);
  }
}

regionSelect.addEventListener("change", () => {
  countryHint.textContent = "Region selected manually. Routing is simulated in Phase 1.";
});

form.addEventListener("submit", async (event) => {
  event.preventDefault();
  if (fields.disabled) return;
  const request = { url: document.querySelector("#url").value.trim(), region: regionSelect.value };
  fields.disabled = true;
  panel.setAttribute("aria-busy", "true");
  button.textContent = "Validating destination…";
  details.hidden = true;
  setStatus("Creating", "Checking your destination", "Validating the URL and its DNS addresses before creating a mock session.");
  try {
    const session = await requestJSON("/api/sessions", {
      method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(request),
    });
    // Render untrusted URL text safely; never open or embed the supplied website.
    document.querySelector("#detail-url").textContent = session.url;
    const region = regions.find((entry) => entry.code === session.region);
    document.querySelector("#detail-region").textContent = `${region?.name ?? session.region} · simulated`;
    document.querySelector("#detail-id").textContent = session.id;
    document.querySelector("#detail-created").textContent = new Date(session.created_at).toLocaleString();
    details.hidden = false;
    setStatus("Mock ready", "Your mock session is ready", session.message);
  } catch (error) {
    setStatus("Unable to create", "Let’s check that destination", error.message, true);
  } finally {
    fields.disabled = false;
    button.textContent = "Open Browser ↗";
    panel.setAttribute("aria-busy", "false");
  }
});

initialize();
