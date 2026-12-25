import React from "react";
import {
  AlertTriangle,
  CheckCircle2,
  GitBranch,
  Layers,
  PackageOpen,
  Settings,
  ArrowDownCircle,
} from "lucide-react";
import {
  AccountStatus,
  ProxyConfig,
  SyncStatus,
} from "../../bindings/duogit/internal/domain/models";
import { proxyModeLabel, STATUS_FILTER_ORDER, STATUS_META } from "../utils/format";

export type FilterValue = "all" | SyncStatus;

interface SidebarProps {
  activeFilter: FilterValue;
  onFilterChange: (next: FilterValue) => void;
  totalCount: number;
  counts: Record<string, number>;
  githubAccount: AccountStatus | null;
  giteeAccount: AccountStatus | null;
  verifyingGithub?: boolean;
  verifyingGitee?: boolean;
  githubProxy: ProxyConfig | null;
  onOpenSettings: () => void;
}

const FILTER_ICONS: Record<string, React.ReactNode> = {
  [SyncStatus.StatusGitHubOnly]: <GitBranch className="w-3.5 h-3.5" />,
  [SyncStatus.StatusCodeBehind]: <ArrowDownCircle className="w-3.5 h-3.5" />,
  [SyncStatus.StatusMissingRelease]: <PackageOpen className="w-3.5 h-3.5" />,
  [SyncStatus.StatusRiskExceeded]: <AlertTriangle className="w-3.5 h-3.5" />,
  [SyncStatus.StatusSynced]: <CheckCircle2 className="w-3.5 h-3.5" />,
};

export const Sidebar: React.FC<SidebarProps> = ({
  activeFilter,
  onFilterChange,
  totalCount,
  counts,
  githubAccount,
  giteeAccount,
  verifyingGithub,
  verifyingGitee,
  githubProxy,
  onOpenSettings,
}) => {
  return (
    <aside
      className="w-60 shrink-0 flex flex-col border-r"
      style={{
        backgroundColor: "var(--bg-sidebar)",
        borderColor: "var(--border-subtle)",
      }}
    >
      {/* Dedicated safe-area spacer for macOS traffic-light buttons (px avoids 13px root rem scaling) */}
      <div className="h-[52px] w-full wails-drag shrink-0" />

      {/* Brand header positioned cleanly below the traffic lights */}
      <div className="px-3.5 pb-3 flex items-center gap-2.5 wails-drag shrink-0">
        <img src="/icon.png" alt="DuoGit" className="w-[26px] h-[26px] rounded-[6px] shadow-xs shrink-0" />
        <div className="min-w-0 leading-tight">
          <div className="font-semibold tracking-tight text-[13.5px]">DuoGit</div>
          <div className="text-[10.5px] text-[var(--text-tertiary)] truncate">GitHub ↔ Gitee</div>
        </div>
      </div>

      {/* Navigation Filters */}
      <nav className="flex-1 px-2.5 py-2 space-y-0.5 overflow-y-auto">
        <div className="px-2.5 pb-1.5 text-[11px] font-medium uppercase tracking-wider text-[var(--text-tertiary)]">
          仓库状态
        </div>

        <FilterRow
          active={activeFilter === "all"}
          label="全部仓库"
          count={totalCount}
          icon={<Layers className="w-3.5 h-3.5" />}
          onClick={() => onFilterChange("all")}
        />

        <div className="h-2" />

        {STATUS_FILTER_ORDER.map((status) => {
          const meta = STATUS_META[status];
          return (
            <FilterRow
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
      </nav>

      {/* Bottom account cards & settings trigger */}
      <div
        className="p-2.5 border-t space-y-1.5"
        style={{ borderColor: "var(--border-subtle)" }}
      >
        <AccountCard
          title="GitHub"
          account={githubAccount}
          verifying={verifyingGithub}
          networkBadge={proxyModeLabel(githubProxy?.mode)}
          onClick={onOpenSettings}
        />
        <AccountCard
          title="Gitee"
          account={giteeAccount}
          verifying={verifyingGitee}
          networkBadge="强制直连"
          badgeHighlight
          onClick={onOpenSettings}
        />

        <button
          onClick={onOpenSettings}
          className="w-full flex items-center justify-center gap-1.5 px-3 py-1.5 mt-1 rounded-md text-[12px] font-medium border transition-colors hover:bg-[var(--bg-hover)] cursor-pointer"
          style={{
            borderColor: "var(--border-subtle)",
            color: "var(--text-secondary)",
          }}
        >
          <Settings className="w-3.5 h-3.5" />
          账号与代理设置
        </button>
      </div>
    </aside>
  );
};

interface FilterRowProps {
  active: boolean;
  label: string;
  count: number;
  icon: React.ReactNode;
  dotClass?: string;
  onClick: () => void;
}

const FilterRow: React.FC<FilterRowProps> = ({
  active,
  label,
  count,
  icon,
  dotClass,
  onClick,
}) => (
  <button
    onClick={onClick}
    className="w-full flex items-center justify-between px-2.5 py-1.5 rounded-md text-[12.5px] transition-colors cursor-pointer"
    style={{
      backgroundColor: active ? "var(--bg-active)" : "transparent",
      color: active ? "var(--accent)" : "var(--text-primary)",
      fontWeight: active ? 500 : 400,
    }}
  >
    <span className="flex items-center gap-2 truncate">
      <span className={active ? "text-[var(--accent)]" : "text-[var(--text-secondary)]"}>
        {icon}
      </span>
      <span className="truncate">{label}</span>
    </span>
    <span className="flex items-center gap-1.5 shrink-0">
      {dotClass && count > 0 && !active && (
        <span className={`w-1.5 h-1.5 rounded-full ${dotClass}`} />
      )}
      <span
        className="text-[11px] tabular-nums px-1.5 py-0.5 rounded"
        style={{
          color: active ? "var(--accent)" : "var(--text-tertiary)",
        }}
      >
        {count}
      </span>
    </span>
  </button>
);

interface AccountCardProps {
  title: string;
  account: AccountStatus | null;
  verifying?: boolean;
  networkBadge: string;
  badgeHighlight?: boolean;
  onClick: () => void;
}

const AccountCard: React.FC<AccountCardProps> = ({
  title,
  account,
  verifying,
  networkBadge,
  badgeHighlight,
  onClick,
}) => {
  const configured = Boolean(account?.configured);
  const connected = Boolean(account?.connected);
  const hasError = configured && Boolean(account?.error);

  let dotColor = "bg-zinc-400";
  let subText = "未配置 Token";
  if (connected) {
    dotColor = "bg-emerald-500";
    subText = account?.username ? `@${account.username}` : "已连接";
  } else if (verifying) {
    dotColor = "bg-[var(--accent)] animate-pulse";
    subText = "校验中...";
  } else if (hasError) {
    dotColor = "bg-red-500";
    subText = "连接异常";
  } else if (configured) {
    dotColor = "bg-amber-500";
    subText = "待校验";
  }

  return (
    <button
      onClick={onClick}
      className="w-full text-left px-2.5 py-2 rounded-md border transition-colors hover:bg-[var(--bg-hover)] cursor-pointer"
      style={{
        backgroundColor: "var(--bg-surface)",
        borderColor: "var(--border-subtle)",
      }}
    >
      <div className="flex items-center justify-between gap-2">
        <span className="flex items-center gap-1.5 text-[12px] font-medium">
          <span className={`w-1.5 h-1.5 rounded-full ${dotColor}`} />
          {title}
        </span>
        <span
          className={`text-[10px] px-1.5 py-0.5 rounded border ${
            badgeHighlight
              ? "bg-emerald-500/8 text-emerald-700 border-emerald-500/20 dark:text-emerald-300 dark:border-emerald-400/25"
              : "bg-black/4 text-[var(--text-secondary)] border-[var(--border-subtle)] dark:bg-white/6"
          }`}
        >
          {networkBadge}
        </span>
      </div>
      <div className="mt-0.5 text-[11px] truncate text-[var(--text-tertiary)] pl-3">
        {subText}
      </div>
    </button>
  );
};
