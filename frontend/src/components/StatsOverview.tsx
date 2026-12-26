import React from "react";
import { ArrowDownCircle, Layers, Loader2, PackageOpen } from "lucide-react";
import { formatBytes, OverviewStats } from "../utils/format";

interface StatsOverviewProps {
  stats: OverviewStats;
}

export const StatsOverview: React.FC<StatsOverviewProps> = ({ stats }) => {
  const pct =
    stats.active > 0 ? Math.round((stats.synced / stats.active) * 100) : 0;

  return (
    <div className="grid grid-cols-4 gap-3">
      {/* 1. Total repositories */}
      <div className="dg-card p-4 flex flex-col justify-between min-w-0">
        <div className="dg-label flex items-center gap-1.5">
          <Layers className="w-3.5 h-3.5 shrink-0" />
          <span>仓库总数</span>
        </div>
        <div className="dg-metric mt-2">{stats.total}</div>
        <div className="mt-1.5 text-[11.5px] text-[var(--text-tertiary)] tabular-nums truncate">
          可同步 {stats.active} · 已排除 {stats.excluded}
        </div>
      </div>

      {/* 2. Synced repositories + progress bar */}
      <div className="dg-card p-4 flex flex-col justify-between min-w-0">
        <div className="dg-label flex items-center gap-1.5">
          <span className="dg-dot text-[var(--ok)]" />
          <span>已同步</span>
        </div>
        <div className="mt-2 flex items-baseline">
          <span className="dg-metric">{stats.synced}</span>
          <span className="text-[13px] font-medium text-[var(--text-tertiary)] ml-1 tabular-nums">
            / {stats.active}
          </span>
        </div>
        <div className="dg-progress mt-2.5">
          <span style={{ width: `${pct}%` }} />
        </div>
        <div className="mt-1.5 text-[11.5px] text-[var(--text-tertiary)] tabular-nums">
          完成度 {pct}%
        </div>
      </div>

      {/* 3. Pending sync */}
      <div className="dg-card p-4 flex flex-col justify-between min-w-0">
        <div className="dg-label flex items-center gap-1.5">
          <ArrowDownCircle className="w-3.5 h-3.5 shrink-0" />
          <span>待同步</span>
        </div>
        <div className="dg-metric mt-2">{stats.pending}</div>
        <div className="mt-1.5 text-[11.5px] text-[var(--text-tertiary)] tabular-nums truncate">
          代码落后 {stats.codeBehind} · 仅 GitHub {stats.githubOnly}
          {stats.risk > 0 && (
            <span className="text-[var(--danger)]"> · 超限 {stats.risk}</span>
          )}
        </div>
      </div>

      {/* 4. Missing Releases */}
      <div className="dg-card p-4 flex flex-col justify-between min-w-0">
        <div className="dg-label flex items-center gap-1.5">
          <PackageOpen className="w-3.5 h-3.5 shrink-0" />
          <span>缺失 Release</span>
        </div>
        <div className="mt-2 flex items-baseline gap-1">
          <span className="dg-metric">{stats.missingReleases}</span>
          <span className="text-[13px] font-medium text-[var(--text-tertiary)]">
            版
          </span>
        </div>
        <div className="mt-1.5 text-[11.5px] text-[var(--text-tertiary)] tabular-nums truncate flex items-center gap-1">
          {stats.checking > 0 ? (
            <>
              <Loader2 className="w-3 h-3 animate-spin shrink-0" />
              <span className="truncate">核对中 {stats.checking} 个仓库</span>
            </>
          ) : (
            <span className="truncate">
              附件 {stats.missingAssets} 个 · {formatBytes(stats.pendingBytes)}
            </span>
          )}
        </div>
      </div>
    </div>
  );
};
