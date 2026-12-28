import type React from "react";
import { System, Window } from "@wailsio/runtime";

export function isMacOS(): boolean {
  if (System.IsMac()) return true;
  return (
    typeof navigator !== "undefined" &&
    /Mac/i.test(navigator.platform || navigator.userAgent)
  );
}

export function isWindowsOS(): boolean {
  if (System.IsWindows()) return true;
  return (
    typeof navigator !== "undefined" &&
    /Win/i.test(navigator.platform || navigator.userAgent)
  );
}

/**
 * Toggles window maximize/restore on double-click of empty draggable titlebar
 * areas on Windows (Wails v3 drag.js only handles dblclick automatically on macOS).
 */
export function handleWindowsTitlebarDoubleClick(
  e: React.MouseEvent<HTMLElement>,
) {
  if (!isWindowsOS()) return;
  const target = e.target as HTMLElement | null;
  if (
    target?.closest(
      ".wails-nodrag, button, input, select, textarea, a, [role='button']",
    )
  ) {
    return;
  }
  void Window.ToggleMaximise();
}
