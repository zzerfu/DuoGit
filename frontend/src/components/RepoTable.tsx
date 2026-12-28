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
import {
  formatShortDate,
  OverviewStats,
  shortSHA,
  STATUS_META,
} from "../utils/format";
import { StatsOverview } from "./StatsOverview";
import { WindowControls } from "./WindowControls";
import {
  handleWindowsTitlebarDoubleClick,
  isWindowsOS,
} from "../utils/platform";

interface RepoTableProps {
  viewTitle: string;
  pairs: RepoPair[];
  totalPairs: number;
  stats: OverviewStats;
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
  stats,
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
  const isWin = isWindowsOS();

  return (
    <main className="flex-1 flex flex-col min-w-0 min-h-0 bg-[var(--bg-app)]">
      {/* Lightweight borderless header */}
      <header
        className={`h-[60px] ${isWin ? "pl-6 pr-4" : "px-6"} flex items-center justify-between gap-3 shrink-0 wails-drag`}
        onDoubleClick={handleWindowsTitlebarDoubleClick}
      >
        {/* Left: View title or contextual selection controls */}
        <div className="flex items-center gap-3 min-w-0">
          {selectedCount > 0 ? (
            <div className="flex items-center gap-2 wails-nodrag">
              <span className="text-[13px] font-semibold tabular-nums text-[var(--text-primary)]">
                已选 {selectedCount} 项
              </span>
              <button
                disabled={!giteeReady}
                onClick={() => onSyncBatch(Array.from(selectedKeys))}
                title={!giteeReady ? "请先在偏好设置中配置 Gitee 令牌" : undefined}
                className="dg-btn dg-btn-primary dg-btn-sm"
              >
                批量同步
              </button>
              <button
                onClick={onClearSelection}
                className="dg-btn dg-btn-ghost dg-btn-sm"
              >
                取消选择
              </button>
            </div>
          ) : (
            <div className="flex items-baseline gap-2.5 min-w-0">
              <h1 className="text-[20px] font-bold tracking-[-0.02em] truncate text-[var(--text-primary)]">
                {viewTitle}
              </h1>
              <span className="text-[13px] text-[var(--text-tertiary)] tabular-nums shrink-0">
                {pairs.length}
              </span>
              {detailSyncing && (
                <span className="ml-1 inline-flex items-center gap-1 text-[11.5px] text-[var(--text-tertiary)] shrink-0">
                  <Loader2 className="w-3 h-3 animate-spin" />
                  核对中
                </span>
              )}
            </div>
          )}
        </div>

        {/* Right: Search field + refresh (+ embedded Windows caption controls) */}
        <div className="flex items-center gap-2 shrink-0 wails-nodrag">
          <div
            className={`relative ${isWin ? "w-[200px] min-[1100px]:w-[240px]" : "w-[240px]"}`}
          >
            <Search className="w-3.5 h-3.5 absolute left-3 top-1/2 -translate-y-1/2 text-[var(--text-tertiary)] pointer-events-none" />
            <input
              type="text"
              value={search}
              onChange={(e) => onSearchChange(e.target.value)}
              placeholder="搜索仓库…"
              className="dg-input w-full pl-8 pr-7"
            />
            {search && (
              <button
                onClick={() => onSearchChange("")}
                className="absolute right-2 top-1/2 -translate-y-1/2 w-4 h-4 rounded flex items-center justify-center text-[var(--text-tertiary)] hover:text-[var(--text-primary)] cursor-pointer"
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
            className="dg-btn"
          >
            <RefreshCw
              className={`w-[13.5px] h-[13.5px] ${loading ? "animate-spin" : ""}`}
            />
            刷新
          </button>

          <WindowControls />
        </div>
      </header>

      {/* Fixed flex dashboard layout so table card keeps rounded corners and gap above LogDrawer */}
      <div className="flex-1 min-h-0 flex flex-col px-6 pb-4 gap-4">
        {/* Inline error / warning banner (only when present) */}
        {(errorMessage || warningMessage) && (
          <div
            className={`shrink-0 rounded-xl px-4 py-2.5 text-[12px] flex items-center justify-between gap-3 ${
              errorMessage
                ? "bg-[var(--danger-soft)] text-[var(--danger)]"
                : "bg-[var(--accent-soft)] text-[var(--accent)]"
            }`}
          >
            <span className="truncate">{errorMessage || warningMessage}</span>
            <button
              onClick={onOpenSettings}
              className="text-[12px] font-medium underline underline-offset-2 shrink-0 cursor-pointer"
            >
              打开设置
            </button>
          </div>
        )}

        {/* Key metrics row */}
        {githubReady && totalPairs > 0 && (
          <div className="shrink-0">
            <StatsOverview stats={stats} />
          </div>
        )}

        {/* Main repository card (inner scroll container preserves 16px rounded corners & sticky thead) */}
        {!githubReady ? (
          <div className="dg-card flex-1 min-h-0 flex flex-col items-center justify-center p-8 text-center">
            <img
              src="/icon.png"
              alt="DuoGit"
              className="w-14 h-14 rounded-2xl mb-4"
            />
            <h2 className="text-[16px] font-semibold tracking-[-0.015em] text-[var(--text-primary)]">
              连接 GitHub 与 Gitee
            </h2>
            <p className="mt-1.5 text-[12.5px] text-[var(--text-secondary)] max-w-xs">
              在偏好设置中填入双方令牌，即可同步代码、标签与 Release 附件。
            </p>
            <button
              onClick={onOpenSettings}
              className="dg-btn dg-btn-primary mt-5"
            >
              打开偏好设置
            </button>
          </div>
        ) : pairs.length === 0 ? (
          <div className="dg-card flex-1 min-h-0 flex flex-col items-center justify-center p-8 text-center">
            <p className="text-[13.5px] text-[var(--text-secondary)]">
              {totalPairs === 0
                ? loading
                  ? "正在读取仓库列表…"
                  : "暂无仓库"
                : "没有匹配的仓库"}
            </p>
            {totalPairs === 0 && !loading && (
              <button onClick={onRefresh} className="dg-btn mt-4">
                重新加载
              </button>
            )}
          </div>
        ) : (
          <div className="dg-card flex-1 min-h-0 flex flex-col overflow-hidden">
            <div className="flex-1 min-h-0 overflow-y-auto">
              <table className="w-full text-left border-collapse">
              <thead>
                <tr className="text-[11.5px] font-medium text-[var(--text-tertiary)]">
                  <th
                    className="sticky top-0 z-10 w-11 pl-5 py-3 border-b rounded-tl-[16px]"
                    style={{
                      backgroundColor: "var(--bg-card)",
                      borderColor: "var(--border-hairline)",
                    }}
                  >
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
                      className="rounded cursor-pointer disabled:opacity-35 disabled:cursor-not-allowed align-middle"
                    />
                  </th>
                  <th
                    className="sticky top-0 z-10 py-3 pr-4 font-medium border-b"
                    style={{
                      backgroundColor: "var(--bg-card)",
                      borderColor: "var(--border-hairline)",
                    }}
                  >
                    仓库
                  </th>
                  <th
                    className="sticky top-0 z-10 py-3 pr-4 font-medium border-b"
                    style={{
                      backgroundColor: "var(--bg-card)",
                      borderColor: "var(--border-hairline)",
                    }}
                  >
                    Gitee 目标
                  </th>
                  <th
                    className="sticky top-0 z-10 py-3 pr-4 font-medium w-[124px] border-b"
                    style={{
                      backgroundColor: "var(--bg-card)",
                      borderColor: "var(--border-hairline)",
                    }}
                  >
                    状态
                  </th>
                  <th
                    className="sticky top-0 z-10 py-3 pr-4 font-medium w-[144px] border-b"
                    style={{
                      backgroundColor: "var(--bg-card)",
                      borderColor: "var(--border-hairline)",
                    }}
                  >
                    Release
                  </th>
                  <th
                    className="sticky top-0 z-10 py-3 pr-4 font-medium w-[96px] border-b"
                    style={{
                      backgroundColor: "var(--bg-card)",
                      borderColor: "var(--border-hairline)",
                    }}
                  >
                    更新
                  </th>
                  <th
                    className="sticky top-0 z-10 py-3 pr-5 w-[112px] border-b rounded-tr-[16px]"
                    style={{
                      backgroundColor: "var(--bg-card)",
                      borderColor: "var(--border-hairline)",
                    }}
                  />
                </tr>
              </thead>
              <tbody>
                {pairs.map((pair, idx) => {
                  const gh = pair.github;
                  const gt =
                    pair.gitee && pair.gitee.fullName ? pair.gitee : null;
                  const activeMapping =
                    pair.mapping && pair.mapping.giteePath
                      ? pair.mapping
                      : null;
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
                  const isLast = idx === pairs.length - 1;

                  return (
                    <tr
                      key={pair.key}
                      onClick={() => onSelectRepo(pair)}
                      className={`group border-b last:border-b-0 transition-colors cursor-pointer ${
                        isInspected || selected
                          ? ""
                          : "hover:bg-[var(--bg-subtle)]"
                      } ${isExcluded ? "opacity-55" : ""}`}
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
                        className={`pl-5 py-3.5 align-middle ${
                          isLast ? "rounded-bl-[16px]" : ""
                        }`}
                        onClick={(e) => e.stopPropagation()}
                      >
                        <input
                          type="checkbox"
                          checked={selected}
                          disabled={isExcluded}
                          title={
                            isExcluded ? "该仓库已排除，无法勾选" : undefined
                          }
                          onChange={() => {
                            if (!isExcluded) onToggleSelect(pair.key);
                          }}
                          className="rounded cursor-pointer disabled:opacity-35 disabled:cursor-not-allowed align-middle"
                        />
                      </td>

                      {/* Repo name + concise description */}
                      <td className="py-3.5 pr-4 max-w-[300px]">
                        <div className="flex items-center gap-1.5 min-w-0">
                          <span className="text-[13.5px] font-semibold truncate text-[var(--text-primary)]">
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
                          {gh?.description ||
                            `默认分支 ${gh?.defaultBranch || "—"}`}
                        </div>
                      </td>

                      {/* Gitee pair & SHA */}
                      <td className="py-3.5 pr-4 max-w-[210px]">
                        {gt ? (
                          <div className="min-w-0">
                            <div className="text-[12.5px] text-[var(--text-primary)] truncate flex items-center gap-1.5">
                              <span className="truncate">{gt.fullName}</span>
                              {activeMapping && (
                                <span className="text-[10.5px] text-[var(--text-tertiary)] shrink-0">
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

                      {/* Soft tinted status pill */}
                      <td className="py-3.5 pr-4 whitespace-nowrap">
                        {isExcluded ? (
                          <span className="dg-pill dg-pill-idle">
                            <span className="dg-dot text-[var(--idle)]" />
                            <span>已排除</span>
                          </span>
                        ) : (
                          <span className="inline-flex items-center gap-1.5">
                            <span className={`dg-pill ${meta.pillClass}`}>
                              <span className="dg-dot" />
                              <span>{meta.shortLabel}</span>
                            </span>
                            {hasRisk &&
                              pair.status !== SyncStatus.StatusRiskExceeded && (
                                <span
                                  title="存在超限风险"
                                  className="text-[var(--danger)]"
                                >
                                  <AlertTriangle className="w-3.5 h-3.5" />
                                </span>
                              )}
                          </span>
                        )}
                      </td>

                      {/* Release diff summary with numeric hierarchy */}
                      <td className="py-3.5 pr-4 whitespace-nowrap text-[11.5px] tabular-nums text-[var(--text-tertiary)]">
                        {!pair.detailLoaded ? (
                          <span>检测中</span>
                        ) : diff &&
                          (diff.missingReleases > 0 ||
                            diff.missingAssets > 0) ? (
                          <span>
                            缺{" "}
                            <b className="text-[13px] font-semibold text-[var(--text-primary)]">
                              {diff.missingReleases}
                            </b>{" "}
                            版 ·{" "}
                            <b className="text-[13px] font-semibold text-[var(--text-primary)]">
                              {diff.missingAssets}
                            </b>{" "}
                            附件
                          </span>
                        ) : (
                          <span>—</span>
                        )}
                      </td>

                      {/* Relative push date */}
                      <td className="py-3.5 pr-4 whitespace-nowrap text-[12px] tabular-nums text-[var(--text-tertiary)]">
                        {formatShortDate(gh?.pushedAt)}
                      </td>

                      {/* Quiet row actions */}
                      <td
                        className={`py-3.5 pr-5 text-right whitespace-nowrap ${
                          isLast ? "rounded-br-[16px]" : ""
                        }`}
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
                            className="dg-btn dg-btn-sm hover:text-[var(--accent)]"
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
                            className="dg-btn dg-btn-ghost w-[28px] h-[28px] !p-0 rounded-lg"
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
          </div>
        )}
      </div>
    </main>
  );
};
