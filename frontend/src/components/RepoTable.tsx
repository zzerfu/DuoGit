import React from "react";
import {
  AlertTriangle,
  ChevronRight,
  Loader2,
  Lock,
  RefreshCw,
  Search,
  X,
} from "lucide-react";
import {
  RepoPair,
  SyncStatus,
} from "../../bindings/duogit/internal/domain/models";
import { formatShortDate, shortSHA, STATUS_META } from "../utils/format";

interface RepoTableProps {
  viewTitle: string;
  pairs: RepoPair[];
  totalPairs: number;
  activeRepoKey: string | null;
  search: string;
  onSearchChange: (val: string) => void;
  loading: boolean;
  detailSyncing: boolean;
  githubReady: boolean;
  giteeReady: boolean;
  activeRepoKeys: Set<string>;
  warningMessage?: string;
  errorMessage?: string;
  selectedKeys: Set<string>;
  onToggleSelect: (key: string) => void;
  onToggleSelectAll: () => void;
  onClearSelection: () => void;
  onRefresh: () => void;
  onSyncSingle: (repoKey: string) => void;
  onSyncBatch: (repoKeys: string[]) => void;
  onSelectRepo: (pair: RepoPair) => void;
  onOpenSettings: () => void;
}

export const RepoTable: React.FC<RepoTableProps> = ({
  viewTitle,
  pairs,
  totalPairs,
  activeRepoKey,
  search,
  onSearchChange,
  loading,
  detailSyncing,
  githubReady,
  giteeReady,
  activeRepoKeys,
  warningMessage,
  errorMessage,
  selectedKeys,
  onToggleSelect,
  onToggleSelectAll,
  onClearSelection,
  onRefresh,
  onSyncSingle,
  onSyncBatch,
  onSelectRepo,
  onOpenSettings,
}) => {
  const selectablePairs = pairs.filter((p) => !p.excluded);
  const allVisibleSelected =
    selectablePairs.length > 0 &&
    selectablePairs.every((p) => selectedKeys.has(p.key));
  const selectedCount = selectedKeys.size;

  return (
    <main className="flex-1 flex flex-col min-w-0 bg-[var(--bg-canvas)]">
      {/* Unified native macOS toolbar */}
      <header
        className="h-[48px] px-4 flex items-center justify-between gap-3 border-b shrink-0 wails-drag"
        style={{
          backgroundColor: "var(--bg-canvas)",
          borderColor: "var(--border-hairline)",
        }}
      >
        {/* Left: View title or contextual selection controls */}
        <div className="flex items-center gap-2.5 min-w-0">
          {selectedCount > 0 ? (
            <div className="flex items-center gap-2 wails-nodrag">
              <span className="text-[12.5px] font-medium tabular-nums">
                已选 {selectedCount} 项
              </span>
              <button
                disabled={!giteeReady}
                onClick={() => onSyncBatch(Array.from(selectedKeys))}
                title={!giteeReady ? "请先在偏好设置中配置 Gitee 令牌" : undefined}
                className="h-[26px] px-2.5 rounded-md text-[12px] font-medium text-white disabled:opacity-40 cursor-pointer transition-opacity"
                style={{ backgroundColor: "var(--accent)" }}
              >
                批量同步
              </button>
              <button
                onClick={onClearSelection}
                className="h-[26px] px-2 rounded-md text-[12px] text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] cursor-pointer"
              >
                取消选择
              </button>
            </div>
          ) : (
            <div className="flex items-baseline gap-2 min-w-0">
              <h1 className="text-[14px] font-semibold tracking-[-0.015em] truncate">
                {viewTitle}
              </h1>
              <span className="text-[12px] text-[var(--text-tertiary)] tabular-nums shrink-0">
                {pairs.length}
              </span>
              {detailSyncing && (
                <span className="ml-1 inline-flex items-center gap-1 text-[11px] text-[var(--text-tertiary)] shrink-0">
                  <Loader2 className="w-3 h-3 animate-spin" />
                  核对中
                </span>
              )}
            </div>
          )}
        </div>

        {/* Right: Inset search field + refresh */}
        <div className="flex items-center gap-2 shrink-0 wails-nodrag">
          <div className="relative w-[220px]">
            <Search className="w-3.5 h-3.5 absolute left-2.5 top-1/2 -translate-y-1/2 text-[var(--text-tertiary)] pointer-events-none" />
            <input
              type="text"
              value={search}
              onChange={(e) => onSearchChange(e.target.value)}
              placeholder="搜索仓库…"
              className="w-full h-[28px] pl-8 pr-7 rounded-md text-[12px] border outline-none transition-colors"
              style={{
                backgroundColor: "var(--bg-subtle)",
                borderColor: "var(--border-hairline)",
                color: "var(--text-primary)",
              }}
            />
            {search && (
              <button
                onClick={() => onSearchChange("")}
                className="absolute right-1.5 top-1/2 -translate-y-1/2 w-4 h-4 rounded flex items-center justify-center text-[var(--text-tertiary)] hover:text-[var(--text-primary)] cursor-pointer"
                title="清空搜索"
              >
                <X className="w-3 h-3" />
              </button>
            )}
          </div>

          <button
            onClick={onRefresh}
            disabled={loading}
            title="刷新双边仓库"
            className="h-[28px] px-2.5 rounded-md text-[12px] border flex items-center gap-1.5 text-[var(--text-secondary)] hover:text-[var(--text-primary)] hover:bg-[var(--bg-hover)] disabled:opacity-45 transition-colors cursor-pointer"
            style={{ borderColor: "var(--border-control)" }}
          >
            <RefreshCw
              className={`w-[13px] h-[13px] ${loading ? "animate-spin" : ""}`}
            />
            刷新
          </button>
        </div>
      </header>

      {/* Inline error / warning strip (only when present) */}
      {(errorMessage || warningMessage) && (
        <div
          className={`px-4 py-2 border-b text-[12px] flex items-center justify-between gap-3 shrink-0 ${
            errorMessage
              ? "bg-red-500/8 text-red-700 dark:text-red-300"
              : "bg-amber-500/8 text-amber-800 dark:text-amber-300"
          }`}
          style={{ borderColor: "var(--border-hairline)" }}
        >
          <span className="truncate">{errorMessage || warningMessage}</span>
          <button
            onClick={onOpenSettings}
            className="text-[11.5px] font-medium underline underline-offset-2 shrink-0 cursor-pointer"
          >
            打开设置
          </button>
        </div>
      )}

      {/* Body */}
      {!githubReady ? (
        <div className="flex-1 flex flex-col items-center justify-center p-10 text-center">
          <img
            src="/icon.png"
            alt="DuoGit"
            className="w-12 h-12 rounded-xl mb-4 opacity-90"
          />
          <h2 className="text-[15px] font-semibold tracking-[-0.015em]">
            连接 GitHub 与 Gitee
          </h2>
          <p className="mt-1.5 text-[12.5px] text-[var(--text-secondary)] max-w-xs">
            在偏好设置中填入双方令牌，即可同步代码、标签与 Release 附件。
          </p>
          <button
            onClick={onOpenSettings}
            className="mt-5 h-[32px] px-4 rounded-md text-[12.5px] font-medium text-white cursor-pointer"
            style={{ backgroundColor: "var(--accent)" }}
          >
            打开偏好设置
          </button>
        </div>
      ) : pairs.length === 0 ? (
        <div className="flex-1 flex flex-col items-center justify-center p-10 text-center text-[var(--text-secondary)]">
          <p className="text-[13px]">
            {totalPairs === 0
              ? loading
                ? "正在读取仓库列表…"
                : "暂无仓库"
              : "没有匹配的仓库"}
          </p>
          {totalPairs === 0 && !loading && (
            <button
              onClick={onRefresh}
              className="mt-3 h-[28px] px-3 rounded-md border text-[12px] cursor-pointer hover:bg-[var(--bg-hover)]"
              style={{ borderColor: "var(--border-control)" }}
            >
              重新加载
            </button>
          )}
        </div>
      ) : (
        <div className="flex-1 overflow-y-auto">
          <table className="w-full text-left border-collapse">
            <thead className="sticky top-0 z-10">
              <tr
                className="text-[11px] font-medium text-[var(--text-tertiary)] border-b"
                style={{
                  backgroundColor: "var(--bg-subtle)",
                  borderColor: "var(--border-hairline)",
                }}
              >
                <th className="w-10 pl-4 py-1.5">
                  <input
                    type="checkbox"
                    checked={allVisibleSelected}
                    disabled={selectablePairs.length === 0}
                    onChange={onToggleSelectAll}
                    title={
                      selectablePairs.length === 0
                        ? "当前无可勾选仓库"
                        : "全选当前可同步仓库（自动跳过已排除项）"
                    }
                    className="rounded accent-[var(--accent)] cursor-pointer disabled:opacity-35 disabled:cursor-not-allowed align-middle"
                  />
                </th>
                <th className="py-1.5 pr-4 font-medium">仓库</th>
                <th className="py-1.5 pr-4 font-medium">Gitee 目标</th>
                <th className="py-1.5 pr-4 font-medium w-[112px]">状态</th>
                <th className="py-1.5 pr-4 font-medium w-[136px]">Release</th>
                <th className="py-1.5 pr-4 font-medium w-[96px]">更新</th>
                <th className="py-1.5 pr-4 w-[108px]" />
              </tr>
            </thead>
            <tbody>
              {pairs.map((pair) => {
                const gh = pair.github;
                const gt = pair.gitee && pair.gitee.fullName ? pair.gitee : null;
                const activeMapping =
                  pair.mapping && pair.mapping.giteePath ? pair.mapping : null;
                const meta =
                  STATUS_META[pair.status as SyncStatus] ||
                  STATUS_META[SyncStatus.StatusGitHubOnly];
                const isExcluded = Boolean(pair.excluded);
                const selected = !isExcluded && selectedKeys.has(pair.key);
                const isInspected = activeRepoKey === pair.key;
                const isSyncing = activeRepoKeys.has(pair.key);
                const diff = pair.releaseDiff;
                const hasRisk = Boolean(
                  pair.preflight &&
                    (pair.preflight.hasGitRisk ||
                      pair.preflight.hasAssetSizeRisk ||
                      pair.preflight.hasRepoTotalSizeRisk),
                );
                const shaEqual =
                  Boolean(gh?.headSha && gt?.headSha) &&
                  gh!.headSha.toLowerCase() === gt!.headSha.toLowerCase();

                return (
                  <tr
                    key={pair.key}
                    onClick={() => onSelectRepo(pair)}
                    className={`group border-b transition-colors cursor-pointer ${
                      isExcluded ? "opacity-60" : ""
                    }`}
                    style={{
                      borderColor: "var(--border-hairline)",
                      backgroundColor: isInspected
                        ? "var(--bg-active)"
                        : selected
                          ? "var(--bg-selected)"
                          : undefined,
                    }}
                  >
                    <td
                      className="pl-4 py-2.5 align-middle"
                      onClick={(e) => e.stopPropagation()}
                    >
                      <input
                        type="checkbox"
                        checked={selected}
                        disabled={isExcluded}
                        title={isExcluded ? "该仓库已排除，无法勾选" : undefined}
                        onChange={() => {
                          if (!isExcluded) onToggleSelect(pair.key);
                        }}
                        className="rounded accent-[var(--accent)] cursor-pointer disabled:opacity-35 disabled:cursor-not-allowed align-middle"
                      />
                    </td>

                    {/* Repo name + concise description */}
                    <td className="py-2.5 pr-4 max-w-[300px]">
                      <div className="flex items-center gap-1.5 min-w-0">
                        <span className="text-[13px] font-medium truncate text-[var(--text-primary)]">
                          {gh?.name || pair.key}
                        </span>
                        {gh?.owner && (
                          <span className="text-[11.5px] text-[var(--text-tertiary)] truncate shrink-0">
                            {gh.owner}
                          </span>
                        )}
                        {gh?.private && (
                          <Lock className="w-3 h-3 shrink-0 text-[var(--text-tertiary)]" />
                        )}
                      </div>
                      <div className="text-[11.5px] text-[var(--text-tertiary)] truncate mt-0.5">
                        {gh?.description || `默认分支 ${gh?.defaultBranch || "—"}`}
                      </div>
                    </td>

                    {/* Gitee pair & SHA */}
                    <td className="py-2.5 pr-4 max-w-[210px]">
                      {gt ? (
                        <div className="min-w-0">
                          <div className="text-[12px] text-[var(--text-primary)] truncate flex items-center gap-1.5">
                            <span className="truncate">{gt.fullName}</span>
                            {activeMapping && (
                              <span className="text-[10px] text-[var(--text-tertiary)] shrink-0">
                                自定义
                              </span>
                            )}
                          </div>
                          <div className="text-[11px] font-mono tabular-nums mt-0.5 flex items-center gap-1 text-[var(--text-tertiary)]">
                            <span>{shortSHA(gh?.headSha)}</span>
                            <span
                              className={
                                shaEqual
                                  ? "opacity-50"
                                  : "text-[var(--accent)]"
                              }
                            >
                              →
                            </span>
                            <span
                              className={
                                shaEqual
                                  ? "text-[var(--text-tertiary)]"
                                  : "text-[var(--text-secondary)]"
                              }
                            >
                              {shortSHA(gt.headSha)}
                            </span>
                          </div>
                        </div>
                      ) : (
                        <span className="text-[12px] text-[var(--text-tertiary)]">
                          未创建
                        </span>
                      )}
                    </td>

                    {/* Clean dot + label status (no pill soup) */}
                    <td className="py-2.5 pr-4 whitespace-nowrap">
                      {isExcluded ? (
                        <span className="inline-flex items-center gap-1.5 text-[12px] text-[var(--text-tertiary)]">
                          <span className="w-[7px] h-[7px] rounded-full shrink-0 bg-zinc-400/60 dark:bg-zinc-600" />
                          <span>已排除</span>
                        </span>
                      ) : (
                        <span
                          className={`inline-flex items-center gap-1.5 text-[12px] ${meta.textClass}`}
                        >
                          <span
                            className={`w-[7px] h-[7px] rounded-full shrink-0 ${meta.dotClass}`}
                          />
                          <span>{meta.shortLabel}</span>
                          {hasRisk &&
                            pair.status !== SyncStatus.StatusRiskExceeded && (
                              <span
                                title="存在超限风险"
                                className="text-amber-500"
                              >
                                <AlertTriangle className="w-3 h-3" />
                              </span>
                            )}
                        </span>
                      )}
                    </td>

                    {/* Release diff summary */}
                    <td className="py-2.5 pr-4 whitespace-nowrap text-[12px] tabular-nums">
                      {!pair.detailLoaded ? (
                        <span className="text-[var(--text-tertiary)]">
                          检测中
                        </span>
                      ) : diff &&
                        (diff.missingReleases > 0 || diff.missingAssets > 0) ? (
                        <span className="text-[var(--text-secondary)]">
                          缺 {diff.missingReleases} 版 · {diff.missingAssets} 附件
                        </span>
                      ) : (
                        <span className="text-[var(--text-tertiary)]">—</span>
                      )}
                    </td>

                    {/* Relative push date */}
                    <td className="py-2.5 pr-4 whitespace-nowrap text-[12px] tabular-nums text-[var(--text-tertiary)]">
                      {formatShortDate(gh?.pushedAt)}
                    </td>

                    {/* Quiet row actions */}
                    <td
                      className="py-2.5 pr-4 text-right whitespace-nowrap"
                      onClick={(e) => e.stopPropagation()}
                    >
                      <div className="inline-flex items-center gap-1">
                        <button
                          disabled={!giteeReady || isSyncing || isExcluded}
                          onClick={() => {
                            if (!isExcluded) onSyncSingle(pair.key);
                          }}
                          title={
                            isExcluded
                              ? "该仓库已排除，无法同步"
                              : !giteeReady
                                ? "请先配置 Gitee 令牌"
                                : "同步代码、标签与 Release"
                          }
                          className="h-[25px] px-2.5 rounded-md text-[11.5px] font-medium border text-[var(--text-primary)] hover:bg-[var(--bg-hover)] disabled:opacity-40 disabled:cursor-not-allowed cursor-pointer inline-flex items-center gap-1 transition-colors"
                          style={{
                            borderColor: "var(--border-control)",
                            backgroundColor: "var(--bg-canvas)",
                          }}
                        >
                          {isExcluded ? (
                            "已排除"
                          ) : isSyncing ? (
                            <>
                              <Loader2 className="w-3 h-3 animate-spin" />
                              同步中
                            </>
                          ) : (
                            "同步"
                          )}
                        </button>
                        <button
                          onClick={() => onSelectRepo(pair)}
                          className="h-[25px] w-[24px] rounded-md flex items-center justify-center text-[var(--text-tertiary)] group-hover:text-[var(--text-primary)] hover:bg-[var(--bg-hover)] cursor-pointer transition-colors"
                          title="展开详情"
                        >
                          <ChevronRight className="w-3.5 h-3.5" />
                        </button>
                      </div>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
    </main>
  );
};
