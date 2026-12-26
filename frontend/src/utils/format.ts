import {
  ProxyMode,
  RepoVisibilityMode,
  SyncStatus,
} from "../../bindings/duogit/internal/domain/models";

export interface StatusMeta {
  key: SyncStatus;
  label: string;
  shortLabel: string;
  dotClass: string;
  textClass: string;
}

export const STATUS_META: Record<string, StatusMeta> = {
  [SyncStatus.StatusGitHubOnly]: {
    key: SyncStatus.StatusGitHubOnly,
    label: "仅在 GitHub",
    shortLabel: "仅 GitHub",
    dotClass: "bg-zinc-400 dark:bg-zinc-500",
    textClass: "text-[var(--text-secondary)]",
  },
  [SyncStatus.StatusCodeBehind]: {
    key: SyncStatus.StatusCodeBehind,
    label: "代码落后",
    shortLabel: "代码落后",
    dotClass: "bg-sky-500 dark:bg-sky-400",
    textClass: "text-[var(--text-primary)]",
  },
  [SyncStatus.StatusMissingRelease]: {
    key: SyncStatus.StatusMissingRelease,
    label: "缺少 Release",
    shortLabel: "缺 Release",
    dotClass: "bg-violet-500 dark:bg-violet-400",
    textClass: "text-[var(--text-primary)]",
  },
  [SyncStatus.StatusRiskExceeded]: {
    key: SyncStatus.StatusRiskExceeded,
    label: "体积预警",
    shortLabel: "体积预警",
    dotClass: "bg-amber-500 dark:bg-amber-400",
    textClass: "text-amber-700 dark:text-amber-300",
  },
  [SyncStatus.StatusSynced]: {
    key: SyncStatus.StatusSynced,
    label: "已同步",
    shortLabel: "已同步",
    dotClass: "bg-emerald-500 dark:bg-emerald-400",
    textClass: "text-[var(--text-secondary)]",
  },
};

export const STATUS_FILTER_ORDER: SyncStatus[] = [
  SyncStatus.StatusGitHubOnly,
  SyncStatus.StatusCodeBehind,
  SyncStatus.StatusMissingRelease,
  SyncStatus.StatusRiskExceeded,
  SyncStatus.StatusSynced,
];

export function formatBytes(bytes?: number): string {
  if (!bytes || bytes <= 0) return "0 B";
  const kb = 1024;
  const mb = kb * 1024;
  const gb = mb * 1024;
  if (bytes >= gb) return `${(bytes / gb).toFixed(2)} GB`;
  if (bytes >= mb) return `${(bytes / mb).toFixed(1)} MB`;
  if (bytes >= kb) return `${(bytes / kb).toFixed(1)} KB`;
  return `${bytes} B`;
}

export function formatSpeed(bps?: number): string {
  if (!bps || bps <= 0) return "";
  return `${formatBytes(bps)}/s`;
}

export function formatShortDate(iso?: string): string {
  if (!iso) return "—";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const now = Date.now();
  const diffMin = Math.floor((now - d.getTime()) / 60000);
  if (diffMin >= 0 && diffMin < 1) return "刚刚";
  if (diffMin >= 1 && diffMin < 60) return `${diffMin} 分钟前`;
  const diffHr = Math.floor(diffMin / 60);
  if (diffHr >= 1 && diffHr < 24) return `${diffHr} 小时前`;
  const diffDay = Math.floor(diffHr / 24);
  if (diffDay >= 1 && diffDay < 30) return `${diffDay} 天前`;
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

export function shortSHA(sha?: string): string {
  if (!sha) return "—";
  return sha.slice(0, 7);
}

export function proxyModeLabel(mode?: ProxyMode): string {
  switch (mode) {
    case ProxyMode.ProxyHTTP:
      return "HTTP 代理";
    case ProxyMode.ProxySOCKS5:
      return "SOCKS5";
    case ProxyMode.ProxyNone:
      return "直连";
    case ProxyMode.ProxySystem:
    default:
      return "系统代理";
  }
}

export function repoVisibilityLabel(mode?: RepoVisibilityMode): string {
  switch (mode) {
    case RepoVisibilityMode.RepoVisibilityPublic:
      return "公开";
    case RepoVisibilityMode.RepoVisibilityFollowSource:
      return "跟随另一仓库";
    case RepoVisibilityMode.RepoVisibilityPrivate:
    default:
      return "私有";
  }
}

export function extractErrorMessage(err: unknown): string {
  if (!err) return "操作失败";
  if (typeof err === "string") return err;
  if (err instanceof Error) return err.message;
  if (
    typeof err === "object" &&
    "message" in err &&
    typeof (err as { message: unknown }).message === "string"
  ) {
    return (err as { message: string }).message;
  }
  return String(err);
}
