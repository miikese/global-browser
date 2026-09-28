// A preference hint, not IP geolocation. All country mappings come from config.
export function suggestRegion(regions, defaultRegion, timezone, languages) {
  const available = regions.filter((region) => region.enabled);
  const match = available.find((region) => region.timezones?.includes(timezone));
  if (match) {
    return { code: match.code, message: `Suggested ${match.name} from your browser timezone. This is approximate; you can change it.` };
  }
  for (const language of languages ?? []) {
    try {
      // Do not maximize a language-only locale: English alone does not mean US.
      const code = new Intl.Locale(language).region;
      const region = available.find((entry) => entry.code === code);
      if (region) {
        return { code: region.code, message: `Suggested ${region.name} from your browser language preference, not your physical location. You can change it.` };
      }
    } catch {
      // Ignore malformed or unsupported browser locale values.
    }
  }
  const fallback = available.find((region) => region.code === defaultRegion) ?? available[0];
  return { code: fallback?.code ?? "", message: "No available country could be inferred from your browser settings. Please choose your region." };
}
