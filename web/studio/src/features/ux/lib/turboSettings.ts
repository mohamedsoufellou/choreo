import { loadUxExploreSettings, saveUxExploreSettings } from "./uxExploreStorage";

/** Shared turbo flag — used by App tester and chat agent. */
export function loadTurboEnabled(): boolean {
  return loadUxExploreSettings().turbo;
}

export function saveTurboEnabled(turbo: boolean) {
  const current = loadUxExploreSettings();
  saveUxExploreSettings({ ...current, turbo });
}
