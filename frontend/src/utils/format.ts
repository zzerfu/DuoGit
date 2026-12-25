import { SyncStatus, ProxyMode } from "../../bindings/duogit/internal/domain/models";

export interface StatusMeta {
  key: SyncStatus;
  label: string;
  badgeClass: string;
  dotClass: string;
}

export const STATUS_META: Record<string, StatusMeta> = {
  [SyncStatus.StatusGitHubOnly]: {
    key: SyncStatus.StatusGitHubOnly,
    label: "仅在 GitHub",
    badgeClass:
      "bg-slate-500/10 text-slate-700 border-slate-500/20 dark:bg-slate-400/15 dark:text-slate-200 dark:border-slate-400/25",
    dotClass: "bg-slate-500 dark:bg-slate-400",
  },
  [SyncStatus.StatusCodeBehind]: {
    key: SyncStatus.StatusCodeBehind,
    label: "代码落后",
    badgeClass:
      "bg-blue-500/10 text-blue-700 border-blue-500/20 dark:bg-blue-400/15 dark:text-blue-300 dark:border-blue-400/25",
    dotClass: "bg-blue-500 dark:bg-blue-400",
  },
  [SyncStatus.StatusMissingRelease]: {
    key: SyncStatus.StatusMissingRelease,
    label: "缺少 Release",
    badgeClass:
      "bg-indigo-500/10 text-indigo-700 border-indigo-500/20 dark:bg-indigo-400/15 dark:text-indigo-300 dark:border-indigo-400/25",
    dotClass: "bg-indigo-500 dark:bg-indigo-400",
  },
  [SyncStatus.StatusRiskExceeded]: {
    key: SyncStatus.StatusRiskExceeded,
    label: "存在超限风险",
    badgeClass:
      "bg-amber-500/12 text-amber-800 border-amber-500/25 dark:bg-amber-400/15 dark:text-amber-300 dark:border-amber-400/30",
    dotClass: "bg-amber-500 dark:bg-amber-400",
  },
  [SyncStatus.StatusSynced]: {
    key: SyncStatus.StatusSynced,
    label: "已完全同步",
    badgeClass:
      "bg-emerald-500/10 text-emerald-700 border-emerald-500/20 dark:bg-emerald-400/15 dark:text-emerald-300 dark:border-emerald-400/25",
    dotClass: "bg-emerald-500 dark:bg-emerald-400",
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
      return "跟随系统";
  }
}

export function extractErrorMessage(err: unknown): string {
  if (!err) return "操作失败";
  if (typeof err === "string") return err;
  if (err instanceof Error) return err.message;
  if (typeof err === "object" && "message" in err && typeof (err as { message: unknown }).message === "string") {
    return (err as { message: string }).message;
  }
  return String(err);
}
