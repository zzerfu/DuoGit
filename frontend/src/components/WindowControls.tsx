import React, { useCallback, useEffect, useState } from "react";
import { Events, Window } from "@wailsio/runtime";
import { isWindowsOS } from "../utils/platform";

/**
 * Embedded Windows window caption controls (Minimize, Maximize/Restore, Close)
 * designed to sit inline inside the frameless app header with DuoGit's visual language.
 * Renders nothing on macOS/Linux.
 */
export const WindowControls: React.FC = () => {
  const isWin = isWindowsOS();
  const [maximised, setMaximised] = useState(false);

  const syncMaximised = useCallback(() => {
    void Window.IsMaximised()
      .then((val) => setMaximised(Boolean(val)))
      .catch(() => {});
  }, []);

  useEffect(() => {
    if (!isWin) return;

    syncMaximised();

    const offMax = Events.On(Events.Types.Common.WindowMaximise, () => {
      setMaximised(true);
    });
    const offUnmax = Events.On(Events.Types.Common.WindowUnMaximise, () => {
      setMaximised(false);
    });
    const offRestore = Events.On(Events.Types.Common.WindowRestore, () => {
      syncMaximised();
    });
    const offWinMax = Events.On(Events.Types.Windows.WindowMaximise, () => {
      setMaximised(true);
    });
    const offWinUnmax = Events.On(Events.Types.Windows.WindowUnMaximise, () => {
      setMaximised(false);
    });
    const offWinRestore = Events.On(Events.Types.Windows.WindowRestore, () => {
      syncMaximised();
    });

    const onResize = () => syncMaximised();
    window.addEventListener("resize", onResize);

    return () => {
      offMax();
      offUnmax();
      offRestore();
      offWinMax();
      offWinUnmax();
      offWinRestore();
      window.removeEventListener("resize", onResize);
    };
  }, [isWin, syncMaximised]);

  if (!isWin) return null;

  return (
    <div
      className="flex items-center shrink-0 wails-nodrag"
      onMouseDown={(e) => e.stopPropagation()}
    >
      {/* Visual divider separating toolbar actions from embedded window controls */}
      <div
        className="h-4 w-px ml-1 mr-3 shrink-0"
        style={{ backgroundColor: "var(--border-control)" }}
        aria-hidden="true"
      />

      <div className="flex items-center gap-1">
        <button
          type="button"
          onClick={() => void Window.Minimise()}
          title="最小化"
          aria-label="最小化"
          className="w-[34px] h-[32px] rounded-[8px] flex items-center justify-center text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)] active:opacity-80 transition-colors cursor-pointer"
        >
          <svg
            width="10"
            height="10"
            viewBox="0 0 10 10"
            fill="none"
            aria-hidden="true"
          >
            <path
              d="M1.25 5h7.5"
              stroke="currentColor"
              strokeWidth="1.2"
              strokeLinecap="round"
            />
          </svg>
        </button>

        <button
          type="button"
          onClick={() => {
            void Window.ToggleMaximise().then(syncMaximised);
          }}
          title={maximised ? "还原" : "最大化"}
          aria-label={maximised ? "还原" : "最大化"}
          className="w-[34px] h-[32px] rounded-[8px] flex items-center justify-center text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)] active:opacity-80 transition-colors cursor-pointer"
        >
          {maximised ? (
            <svg
              width="10"
              height="10"
              viewBox="0 0 10 10"
              fill="none"
              aria-hidden="true"
            >
              <rect
                x="1.4"
                y="3.1"
                width="5.5"
                height="5.5"
                rx="1"
                stroke="currentColor"
                strokeWidth="1.15"
              />
              <path
                d="M3.2 3.1V2.2a.9.9 0 0 1 .9-.9h3.6a.9.9 0 0 1 .9.9v3.6a.9.9 0 0 1-.9.9h-.8"
                stroke="currentColor"
                strokeWidth="1.15"
                strokeLinecap="round"
              />
            </svg>
          ) : (
            <svg
              width="10"
              height="10"
              viewBox="0 0 10 10"
              fill="none"
              aria-hidden="true"
            >
              <rect
                x="1.5"
                y="1.5"
                width="7"
                height="7"
                rx="1.2"
                stroke="currentColor"
                strokeWidth="1.15"
              />
            </svg>
          )}
        </button>

        <button
          type="button"
          onClick={() => void Window.Close()}
          title="关闭"
          aria-label="关闭"
          className="w-[34px] h-[32px] rounded-[8px] flex items-center justify-center text-[var(--text-secondary)] hover:bg-[#e81123] hover:text-white active:bg-[#c50f1f] transition-colors cursor-pointer"
        >
          <svg
            width="10"
            height="10"
            viewBox="0 0 10 10"
            fill="none"
            aria-hidden="true"
          >
            <path
              d="M2 2l6 6M8 2L2 8"
              stroke="currentColor"
              strokeWidth="1.25"
              strokeLinecap="round"
            />
          </svg>
        </button>
      </div>
    </div>
  );
};
