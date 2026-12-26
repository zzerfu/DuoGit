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
  [SyncStatus.StatusGitHubOnly]: <GitBranch className="w-[14px] h-[14px]" />,
  [SyncStatus.StatusCodeBehind]: <ArrowDownCircle className="w-[14px] h-[14px]" />,
  [SyncStatus.StatusMissingRelease]: <PackageOpen className="w-[14px] h-[14px]" />,
  [SyncStatus.StatusRiskExceeded]: <AlertTriangle className="w-[14px] h-[14px]" />,
  [SyncStatus.StatusSynced]: <CheckCircle2 className="w-[14px] h-[14px]" />,
};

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
    <aside
      className="w-[216px] shrink-0 flex flex-col border-r select-none"
      style={{
        backgroundColor: "var(--bg-sidebar)",
        borderColor: "var(--border-hairline)",
      }}
    >
      {/* Safe-area drag region for macOS traffic lights */}
      <div className="h-[52px] w-full wails-drag shrink-0" />

      {/* Minimal brand title */}
      <div className="px-4 pb-3 flex items-center gap-2 wails-drag shrink-0">
        <img
          src="/icon.png"
          alt="DuoGit"
          className="w-[22px] h-[22px] rounded-[5px] shrink-0"
        />
        <span className="font-semibold tracking-[-0.015em] text-[13.5px] text-[var(--text-primary)]">
          DuoGit
        </span>
      </div>

      {/* macOS Source List navigation */}
      <nav className="flex-1 px-2.5 py-1 overflow-y-auto">
        <div className="px-2 pb-1 text-[11px] font-medium text-[var(--text-tertiary)]">
          仓库视图
        </div>

        <SourceRow
          active={activeFilter === "all"}
          label="全部仓库"
          count={totalCount}
          icon={<Layers className="w-[14px] h-[14px]" />}
          onClick={() => onFilterChange("all")}
        />

        <div
          className="my-2 mx-2 h-px"
          style={{ backgroundColor: "var(--border-hairline)" }}
        />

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

        <div
          className="my-2 mx-2 h-px"
          style={{ backgroundColor: "var(--border-hairline)" }}
        />

        <SourceRow
          active={activeFilter === "excluded"}
          label="已排除"
          count={excludedCount}
          icon={<Ban className="w-[14px] h-[14px]" />}
          onClick={() => onFilterChange("excluded")}
        />
      </nav>

      {/* Quiet hairline-divided account status & preferences footer */}
      <div
        className="px-2.5 py-2 border-t space-y-0.5"
        style={{ borderColor: "var(--border-hairline)" }}
      >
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

        <div className="pt-1.5">
          <button
            onClick={onOpenSettings}
            className="w-full h-[30px] px-2.5 rounded-md flex items-center justify-between text-[12px] text-[var(--text-secondary)] hover:text-[var(--text-primary)] hover:bg-[var(--bg-hover)] transition-colors cursor-pointer wails-nodrag"
          >
            <span className="flex items-center gap-2">
              <SlidersHorizontal className="w-[13px] h-[13px]" />
              偏好设置…
            </span>
            <span className="text-[10.5px] font-mono text-[var(--text-tertiary)]">
              ⌘,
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
    className="w-full h-[30px] px-2 rounded-md flex items-center justify-between text-[12.5px] transition-colors cursor-pointer wails-nodrag"
    style={{
      backgroundColor: active ? "var(--bg-active)" : "transparent",
      color: active ? "var(--accent)" : "var(--text-primary)",
      fontWeight: active ? 500 : 400,
    }}
  >
    <span className="flex items-center gap-2 min-w-0">
      <span
        className={
          active
            ? "text-[var(--accent)]"
            : "text-[var(--text-tertiary)]"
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
        className="text-[11px] tabular-nums"
        style={{
          color: active ? "var(--accent)" : "var(--text-tertiary)",
        }}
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

  let dotClass = "bg-zinc-400/70";
  let handle = "未配置";
  if (connected) {
    dotClass = "bg-emerald-500";
    handle = account?.username ? `@${account.username}` : "已连接";
  } else if (verifying) {
    dotClass = "bg-[var(--accent)] animate-pulse";
    handle = "校验中…";
  } else if (hasError) {
    dotClass = "bg-red-500";
    handle = "连接异常";
  } else if (configured) {
    dotClass = "bg-amber-500";
    handle = "待校验";
  }

  return (
    <button
      onClick={onClick}
      className="w-full px-2 py-1.5 rounded-md flex items-center justify-between gap-2 text-left hover:bg-[var(--bg-hover)] transition-colors cursor-pointer wails-nodrag"
    >
      <span className="flex items-center gap-2 min-w-0">
        <span className={`w-[6px] h-[6px] rounded-full shrink-0 ${dotClass}`} />
        <span className="min-w-0">
          <span className="block text-[12px] font-medium leading-tight text-[var(--text-primary)]">
            {title}
          </span>
          <span className="block text-[11px] leading-tight text-[var(--text-tertiary)] truncate">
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
