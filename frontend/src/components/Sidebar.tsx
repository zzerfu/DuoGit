import React from "react";
import {
  AlertTriangle,
  ArrowDownCircle,
  Ban,
  CheckCircle2,
  GitBranch,
  Layers,
  PackageOpen,
  SlidersHorizontal,
} from "lucide-react";
import {
  AccountStatus,
  ProxyConfig,
  SyncStatus,
} from "../../bindings/duogit/internal/domain/models";
import {
  proxyModeLabel,
  STATUS_FILTER_ORDER,
  STATUS_META,
} from "../utils/format";
import { handleWindowsTitlebarDoubleClick, isMacOS } from "../utils/platform";

export type FilterValue = "all" | "excluded" | SyncStatus;

interface SidebarProps {
  activeFilter: FilterValue;
  onFilterChange: (next: FilterValue) => void;
  totalCount: number;
  excludedCount: number;
  counts: Record<string, number>;
  githubAccount: AccountStatus | null;
  giteeAccount: AccountStatus | null;
  verifyingGithub?: boolean;
  verifyingGitee?: boolean;
  githubProxy: ProxyConfig | null;
  giteeProxy: ProxyConfig | null;
  onOpenSettings: () => void;
}

const FILTER_ICONS: Record<string, React.ReactNode> = {
  [SyncStatus.StatusGitHubOnly]: <GitBranch className="w-[15px] h-[15px]" />,
  [SyncStatus.StatusCodeBehind]: (
    <ArrowDownCircle className="w-[15px] h-[15px]" />
  ),
  [SyncStatus.StatusMissingRelease]: (
    <PackageOpen className="w-[15px] h-[15px]" />
  ),
  [SyncStatus.StatusRiskExceeded]: (
    <AlertTriangle className="w-[15px] h-[15px]" />
  ),
  [SyncStatus.StatusSynced]: <CheckCircle2 className="w-[15px] h-[15px]" />,
};

const isMac = isMacOS();

export const Sidebar: React.FC<SidebarProps> = ({
  activeFilter,
  onFilterChange,
  totalCount,
  excludedCount,
  counts,
  githubAccount,
  giteeAccount,
  verifyingGithub,
  verifyingGitee,
  githubProxy,
  giteeProxy,
  onOpenSettings,
}) => {
  return (
    <aside className="w-[224px] shrink-0 flex flex-col select-none bg-[var(--bg-app)]">
      {/* Safe-area drag region for macOS traffic lights (compact on Windows) */}
      <div
        className={`${isMac ? "h-[52px]" : "h-[16px]"} w-full wails-drag shrink-0`}
        onDoubleClick={handleWindowsTitlebarDoubleClick}
      />

      {/* Brand header */}
      <div
        className="px-5 pb-4 flex items-center gap-2.5 wails-drag shrink-0"
        onDoubleClick={handleWindowsTitlebarDoubleClick}
      >
        <img
          src="/icon.png"
          alt="DuoGit"
          className="w-[28px] h-[28px] rounded-[8px] shrink-0"
        />
        <div className="min-w-0">
          <div className="font-bold tracking-[-0.02em] text-[15px] leading-tight text-[var(--text-primary)]">
            DuoGit
          </div>
          <div className="text-[11px] leading-tight text-[var(--text-tertiary)] mt-0.5">
            GitHub → Gitee
          </div>
        </div>
      </div>

      {/* Navigation */}
      <nav className="flex-1 px-3 overflow-y-auto">
        <div className="px-3 pt-1 pb-1.5 text-[11px] font-medium text-[var(--text-tertiary)]">
          视图
        </div>
        <div className="space-y-0.5">
          <SourceRow
            active={activeFilter === "all"}
            label="全部仓库"
            count={totalCount}
            icon={<Layers className="w-[15px] h-[15px]" />}
            onClick={() => onFilterChange("all")}
          />
          <SourceRow
            active={activeFilter === "excluded"}
            label="已排除"
            count={excludedCount}
            icon={<Ban className="w-[15px] h-[15px]" />}
            onClick={() => onFilterChange("excluded")}
          />
        </div>

        <div className="px-3 pt-4 pb-1.5 text-[11px] font-medium text-[var(--text-tertiary)]">
          状态
        </div>
        <div className="space-y-0.5">
          {STATUS_FILTER_ORDER.map((status) => {
            const meta = STATUS_META[status];
            return (
              <SourceRow
                key={status}
                active={activeFilter === status}
                label={meta.label}
                count={counts[status] || 0}
                icon={FILTER_ICONS[status]}
                dotClass={meta.dotClass}
                onClick={() => onFilterChange(status)}
              />
            );
          })}
        </div>
      </nav>

      {/* Account status & preferences card */}
      <div className="p-3 shrink-0">
        <div className="dg-card p-1.5 space-y-0.5">
          <AccountRow
            title="GitHub"
            account={githubAccount}
            verifying={verifyingGithub}
            network={proxyModeLabel(githubProxy?.mode)}
            onClick={onOpenSettings}
          />
          <AccountRow
            title="Gitee"
            account={giteeAccount}
            verifying={verifyingGitee}
            network={proxyModeLabel(giteeProxy?.mode || ("none" as any))}
            onClick={onOpenSettings}
          />

          <div
            className="my-1 mx-2 h-px"
            style={{ backgroundColor: "var(--border-hairline)" }}
          />

          <button
            onClick={onOpenSettings}
            className="w-full h-[32px] px-2.5 rounded-[10px] flex items-center justify-between text-[12.5px] text-[var(--text-secondary)] hover:text-[var(--text-primary)] hover:bg-[var(--bg-hover)] transition-colors cursor-pointer wails-nodrag"
          >
            <span className="flex items-center gap-2">
              <SlidersHorizontal className="w-[14px] h-[14px]" />
              偏好设置…
            </span>
            <span className="text-[10.5px] font-mono text-[var(--text-tertiary)]">
              {isMac ? "⌘," : "Ctrl+,"}
            </span>
          </button>
        </div>
      </div>
    </aside>
  );
};

interface SourceRowProps {
  active: boolean;
  label: string;
  count: number;
  icon: React.ReactNode;
  dotClass?: string;
  onClick: () => void;
}

const SourceRow: React.FC<SourceRowProps> = ({
  active,
  label,
  count,
  icon,
  dotClass,
  onClick,
}) => (
  <button
    onClick={onClick}
    className={`w-full h-[34px] px-3 rounded-[10px] flex items-center justify-between text-[13px] transition-colors cursor-pointer wails-nodrag ${
      active ? "" : "hover:bg-[var(--bg-hover)]"
    }`}
    style={{
      backgroundColor: active ? "var(--accent-soft)" : undefined,
      color: active ? "var(--accent)" : "var(--text-primary)",
      fontWeight: active ? 600 : 400,
    }}
  >
    <span className="flex items-center gap-2.5 min-w-0">
      <span
        className={
          active ? "text-[var(--accent)]" : "text-[var(--text-tertiary)]"
        }
      >
        {icon}
      </span>
      <span className="truncate">{label}</span>
    </span>
    <span className="flex items-center gap-1.5 shrink-0 pl-2">
      {dotClass && count > 0 && !active && (
        <span className={`w-[5px] h-[5px] rounded-full ${dotClass}`} />
      )}
      <span
        className={`text-[12px] tabular-nums ${
          active
            ? "font-semibold text-[var(--accent)]"
            : "text-[var(--text-tertiary)]"
        }`}
      >
        {count}
      </span>
    </span>
  </button>
);

interface AccountRowProps {
  title: string;
  account: AccountStatus | null;
  verifying?: boolean;
  network: string;
  onClick: () => void;
}

const AccountRow: React.FC<AccountRowProps> = ({
  title,
  account,
  verifying,
  network,
  onClick,
}) => {
  const configured = Boolean(account?.configured);
  const connected = Boolean(account?.connected);
  const hasError = configured && Boolean(account?.error);

  let dotClass = "bg-[var(--idle)]";
  let handle = "未配置";
  if (connected) {
    dotClass = "bg-[var(--ok)]";
    handle = account?.username ? `@${account.username}` : "已连接";
  } else if (verifying) {
    dotClass = "bg-[var(--accent)] animate-pulse";
    handle = "校验中…";
  } else if (hasError) {
    dotClass = "bg-[var(--danger)]";
    handle = "连接异常";
  } else if (configured) {
    dotClass = "bg-[var(--idle)]";
    handle = "待校验";
  }

  return (
    <button
      onClick={onClick}
      className="w-full px-2.5 py-2 rounded-[10px] flex items-center justify-between gap-2 text-left hover:bg-[var(--bg-hover)] transition-colors cursor-pointer wails-nodrag"
    >
      <span className="flex items-center gap-2.5 min-w-0">
        <span className={`w-[7px] h-[7px] rounded-full shrink-0 ${dotClass}`} />
        <span className="min-w-0">
          <span className="block text-[12.5px] font-semibold leading-tight text-[var(--text-primary)]">
            {title}
          </span>
          <span className="block text-[11px] leading-tight text-[var(--text-tertiary)] truncate mt-0.5">
            {handle}
          </span>
        </span>
      </span>
      <span className="text-[10.5px] text-[var(--text-tertiary)] shrink-0">
        {network}
      </span>
    </button>
  );
};
