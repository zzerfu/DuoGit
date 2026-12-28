import { Window } from "@wailsio/runtime";
import { ThemeMode } from "../../bindings/duogit/internal/domain/models";
import { isWindowsOS } from "./platform";

export type EffectiveTheme = "light" | "dark";

const THEME_STORAGE_KEY = "duogit:theme-mode";

export function normalizeThemeMode(raw?: string | null): ThemeMode {
  switch (raw) {
    case ThemeMode.ThemeLight:
      return ThemeMode.ThemeLight;
    case ThemeMode.ThemeDark:
      return ThemeMode.ThemeDark;
    case ThemeMode.ThemeSystem:
    default:
      return ThemeMode.ThemeSystem;
  }
}

export function loadCachedThemeMode(): ThemeMode {
  try {
    return normalizeThemeMode(window.localStorage.getItem(THEME_STORAGE_KEY));
  } catch {
    return ThemeMode.ThemeSystem;
  }
}

export function prefersSystemDark(): boolean {
  if (typeof window === "undefined" || !window.matchMedia) return false;
  return window.matchMedia("(prefers-color-scheme: dark)").matches;
}

export function resolveEffectiveTheme(mode: ThemeMode): EffectiveTheme {
  const normalized = normalizeThemeMode(mode);
  if (normalized === ThemeMode.ThemeLight) return "light";
  if (normalized === ThemeMode.ThemeDark) return "dark";
  return prefersSystemDark() ? "dark" : "light";
}

export function applyThemeMode(mode: ThemeMode): EffectiveTheme {
  const normalized = normalizeThemeMode(mode);
  const effective = resolveEffectiveTheme(normalized);

  if (typeof document !== "undefined") {
    document.documentElement.dataset.theme = effective;
  }
  try {
    window.localStorage.setItem(THEME_STORAGE_KEY, normalized);
  } catch {
    // Ignore storage failures in restricted contexts.
  }

  // Keep native Windows frameless background color in sync so there is no light/dark seam.
  if (isWindowsOS()) {
    if (effective === "dark") {
      void Window.SetBackgroundColour(0x12, 0x13, 0x16, 0xff).catch(() => {});
    } else {
      void Window.SetBackgroundColour(0xf3, 0xf4, 0xf6, 0xff).catch(() => {});
    }
  }

  return effective;
}

export function subscribeSystemTheme(
  mode: ThemeMode,
  onChange?: (effective: EffectiveTheme) => void,
): () => void {
  if (
    normalizeThemeMode(mode) !== ThemeMode.ThemeSystem ||
    typeof window === "undefined" ||
    !window.matchMedia
  ) {
    return () => {};
  }

  const media = window.matchMedia("(prefers-color-scheme: dark)");
  const handler = () => {
    const next = applyThemeMode(ThemeMode.ThemeSystem);
    onChange?.(next);
  };
  media.addEventListener("change", handler);
  return () => media.removeEventListener("change", handler);
}
