import { api } from "./api.js";
import presets from "../../../core/themes.json";

export const defaultColors = presets[0].colors;
export const themeTokens = Object.keys(defaultColors);

export const themeState = $state({ instance: null, personal: null, preview: null });

export function choices(scope) {
  const scoped = (s) => (themeState[s]?.themes || []).map((t) => ({ ...t, key: `${s}:${t.key}` }));
  return [...presets, ...scoped("instance"), ...(scope === "personal" ? scoped("personal") : [])];
}

export function setThemes(result) {
  themeState.instance = result.instance;
  themeState.personal = result.personal;
}

export async function loadThemes() {
  setThemes(await api.getThemes());
}

export function currentTheme() {
  const all = choices("personal");
  return themeState.preview || all.find((t) => t.key === themeState.personal?.selected)
    || all.find((t) => t.key === themeState.instance?.selected) || presets[0];
}

export function applyTheme(theme) {
  for (const [token, color] of Object.entries({ ...defaultColors, ...theme.colors })) {
    document.documentElement.style.setProperty(`--${token}`, color);
  }
}
