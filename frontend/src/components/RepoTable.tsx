import React from "react";
import {
  AlertTriangle,
  ChevronRight,
  Loader2,
  Lock,
  RefreshCw,
  Search,
  Settings,
} from "lucide-react";
import { RepoPair, SyncStatus } from "../../bindings/duogit/internal/domain/models";
import { formatShortDate, shortSHA, STATUS_META } from "../utils/format";

interface RepoTableProps {
  pairs: RepoPair[];
  totalPairs: number;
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
  onRefresh: () => void;
  onSyncSingle: (repoKey: string) => void;
  onSyncBatch: (repoKeys: string[]) => void;
  onSelectRepo: (pair: RepoPair) => void;
  onOpenSettings: () => void;
}

export const RepoTable: React.FC<RepoTableProps> = ({
  pairs,
  totalPairs,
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
  onRefresh,
  onSyncSingle,
  onSyncBatch,
  onSelectRepo,
  onOpenSettings,
}) => {
  const allVisibleSelected =
    pairs.length > 0 && pairs.every((p) => selectedKeys.has(p.key));
  const selectedCount = selectedKeys.size;

  return (
    <main className="flex-1 flex flex-col min-w-0 bg-[var(--bg-canvas)]">
      {/* Top toolbar (acts as drag handle where empty) */}
      <header
        className="h-[48px] px-4 flex items-center gap-3 border-b shrink-0 wails-drag"
        style={{
          backgroundColor: "var(--bg-surface)",
          borderColor: "var(--border-subtle)",
        }}
      >
        <div className="relative flex-1 max-w-sm wails-nodrag">
          <Search className="w-3.5 h-3.5 absolute left-2.5 top-1/2 -translate-y-1/2 text-[var(--text-tertiary)] pointer-events-none" />
          <input
            type="text"
            value={search}
            onChange={(e) => onSearchChange(e.target.value)}
            placeholder="搜索仓库名称、描述或映射路径..."
            className="w-full h-7 pl-8 pr-3 rounded-md text-[12px] border outline-none transition-colors focus:border-[var(--accent)]"
            style={{
              backgroundColor: "var(--bg-canvas)",
              borderColor: "var(--border-subtle)",
              color: "var(--text-primary)",
            }}
          />
        </div>

        <div className="flex items-center gap-2 ml-auto wails-nodrag">
          {detailSyncing && (
            <span className="text-[11px] text-[var(--text-tertiary)] flex items-center gap-1.5 mr-1">
              <RefreshCw className="w-3 h-3 animate-spin" />
              正在核对分支与 Release 差异...
            </span>
          )}

          <button
            onClick={onRefresh}
            disabled={loading}
            className="h-7 px-2.5 rounded-md text-[12px] font-medium border flex items-center gap-1.5 transition-colors hover:bg-[var(--bg-hover)] disabled:opacity-50 cursor-pointer"
            style={{
              borderColor: "var(--border-subtle)",
              color: "var(--text-primary)",
            }}
          >
            <RefreshCw className={`w-3.5 h-3.5 ${loading ? "animate-spin" : ""}`} />
            刷新双边
          </button>

          <button
            disabled={selectedCount === 0 || !giteeReady}
            onClick={() => onSyncBatch(Array.from(selectedKeys))}
            title={
              !giteeReady
                ? "请先在设置中配置 Gitee 私人令牌"
                : selectedCount === 0
                  ? "请先勾选要同步的仓库"
                  : "批量同步所选仓库的代码、Tags 与 Releases"
            }
            className="h-7 px-3 rounded-md text-[12px] font-medium disabled:opacity-45 disabled:cursor-not-allowed cursor-pointer text-white transition-opacity"
            style={{ backgroundColor: "var(--accent)" }}
          >
            {selectedCount > 0 ? `批量同步 (${selectedCount})` : "批量同步"}
          </button>
        </div>
      </header>

      {/* Banners */}
      {(warningMessage || errorMessage) && (
        <div className="px-4 pt-3 space-y-2 shrink-0">
          {errorMessage && (
            <div className="px-3 py-2 rounded-md border border-red-500/25 bg-red-500/8 text-red-700 dark:text-red-300 text-[12px] flex items-center justify-between gap-2">
              <span className="truncate">{errorMessage}</span>
              <button
                onClick={onOpenSettings}
                className="underline shrink-0 cursor-pointer"
              >
                检查设置
              </button>
            </div>
          )}
          {!errorMessage && warningMessage && (
            <div className="px-3 py-2 rounded-md border border-amber-500/25 bg-amber-500/8 text-amber-800 dark:text-amber-300 text-[12px] flex items-center justify-between gap-2">
              <span className="flex items-center gap-1.5 truncate">
                <AlertTriangle className="w-3.5 h-3.5 shrink-0" />
                {warningMessage}
              </span>
              <button
                onClick={onOpenSettings}
                className="underline shrink-0 cursor-pointer"
              >
                去配置
              </button>
            </div>
          )}
        </div>
      )}

      {/* Batch notice bar when rows selected */}
      {selectedCount > 0 && (
        <div
          className="mx-4 mt-3 px-3 py-1.5 rounded-md border text-[12px] flex items-center justify-between"
          style={{
            backgroundColor: "var(--bg-active)",
            borderColor: "var(--border-subtle)",
            color: "var(--accent)",
          }}
        >
          <span>已勾选 {selectedCount} 个仓库，点击右上角「批量同步」一键镜像代码与 Release（并发 ≤ 2）</span>
          <button
            onClick={onToggleSelectAll}
            className="text-[11px] underline cursor-pointer"
          >
            {allVisibleSelected ? "取消当前页全选" : "全选当前筛选"}
          </button>
        </div>
      )}

      {/* Empty states */}
      {!githubReady ? (
        <div className="flex-1 flex flex-col items-center justify-center p-8 text-center">
          <div
            className="w-12 h-12 rounded-xl border flex items-center justify-center mb-3"
            style={{
              backgroundColor: "var(--bg-surface)",
              borderColor: "var(--border-subtle)",
            }}
          >
            <Settings className="w-5 h-5 text-[var(--text-secondary)]" />
          </div>
          <h2 className="text-[14px] font-semibold">欢迎使用 DuoGit</h2>
          <p className="mt-1 text-[12px] text-[var(--text-secondary)] max-w-sm">
            所有凭证均安全存储于本机 macOS 钥匙串（Keychain），GitHub 与 Gitee 网络完全隔离。请先配置 Token 并校验连通性。
          </p>
          <button
            onClick={onOpenSettings}
            className="mt-4 h-8 px-4 rounded-md text-[12px] font-medium text-white cursor-pointer"
            style={{ backgroundColor: "var(--accent)" }}
          >
            配置 GitHub / Gitee 账号
          </button>
        </div>
      ) : pairs.length === 0 ? (
        <div className="flex-1 flex flex-col items-center justify-center p-8 text-center text-[var(--text-secondary)]">
          <p className="text-[13px] font-medium">
            {totalPairs === 0
              ? loading
                ? "正在并发拉取双边仓库..."
                : "暂无可显示的仓库"
              : "没有符合当前筛选条件的仓库"}
          </p>
          {totalPairs === 0 && !loading && (
            <button
              onClick={onRefresh}
              className="mt-3 h-7 px-3 rounded-md border text-[12px] cursor-pointer hover:bg-[var(--bg-hover)]"
              style={{ borderColor: "var(--border-subtle)" }}
            >
              重新拉取
            </button>
          )}
        </div>
      ) : (
        <div className="flex-1 overflow-auto p-4">
          <div
            className="rounded-lg border overflow-hidden"
            style={{
              backgroundColor: "var(--bg-surface)",
              borderColor: "var(--border-subtle)",
            }}
          >
            <table className="w-full text-left border-collapse">
              <thead>
                <tr
                  className="text-[11px] font-medium text-[var(--text-tertiary)] border-b"
                  style={{ borderColor: "var(--border-subtle)" }}
                >
                  <th className="w-9 pl-3 py-2">
                    <input
                      type="checkbox"
                      checked={allVisibleSelected}
                      onChange={onToggleSelectAll}
                      className="rounded accent-[var(--accent)] cursor-pointer"
                    />
                  </th>
                  <th className="py-2 pr-3">GitHub 仓库</th>
                  <th className="py-2 pr-3">Gitee 配对</th>
                  <th className="py-2 pr-3">同步状态</th>
                  <th className="py-2 pr-3">Release 差异</th>
                  <th className="py-2 pr-3">最近推送</th>
                  <th className="py-2 pr-3 text-right">操作</th>
                </tr>
              </thead>
              <tbody>
                {pairs.map((pair) => {
                  const gh = pair.github;
                  const gt = pair.gitee && pair.gitee.fullName ? pair.gitee : null;
                  const activeMapping =
                    pair.mapping && pair.mapping.giteePath ? pair.mapping : null;
                  const primaryMeta = STATUS_META[pair.status as SyncStatus] || STATUS_META[SyncStatus.StatusGitHubOnly];
                  const selected = selectedKeys.has(pair.key);
                  const diff = pair.releaseDiff;
                  const hasRisk = Boolean(
                    pair.preflight &&
                      (pair.preflight.hasGitRisk ||
                        pair.preflight.hasAssetSizeRisk ||
                        pair.preflight.hasRepoTotalSizeRisk),
                  );

                  return (
                    <tr
                      key={pair.key}
                      onClick={() => onSelectRepo(pair)}
                      className="border-b last:border-b-0 transition-colors hover:bg-[var(--bg-hover)] cursor-pointer"
                      style={{ borderColor: "var(--border-subtle)" }}
                    >
                      <td
                        className="pl-3 py-2.5 align-middle"
                        onClick={(e) => e.stopPropagation()}
                      >
                        <input
                          type="checkbox"
                          checked={selected}
                          onChange={() => onToggleSelect(pair.key)}
                          className="rounded accent-[var(--accent)] cursor-pointer"
                        />
                      </td>

                      <td className="py-2.5 pr-3 max-w-[260px]">
                        <div className="flex items-center gap-1.5 font-medium text-[12.5px] truncate">
                          <span className="truncate">{pair.key}</span>
                          {gh?.private && (
                            <Lock className="w-3 h-3 shrink-0 text-[var(--text-tertiary)]" />
                          )}
                        </div>
                        <div className="text-[11px] text-[var(--text-tertiary)] truncate">
                          {gh?.description || `默认分支 ${gh?.defaultBranch || "—"}`}
                        </div>
                      </td>

                      <td className="py-2.5 pr-3 max-w-[200px]">
                        {gt ? (
                          <div>
                            <div className="text-[12px] truncate flex items-center gap-1">
                              <span className="truncate">{gt.fullName}</span>
                              {activeMapping && (
                                <span className="text-[10px] px-1 rounded border border-[var(--border-subtle)] text-[var(--text-tertiary)] shrink-0">
                                  映射
                                </span>
                              )}
                            </div>
                            <div className="text-[11px] text-[var(--text-tertiary)] font-mono">
                              {shortSHA(gh?.headSha)} → {shortSHA(gt.headSha)}
                            </div>
                          </div>
                        ) : (
                          <span className="text-[11.5px] text-[var(--text-tertiary)]">
                            未创建 / 未配对
                          </span>
                        )}
                      </td>

                      <td className="py-2.5 pr-3 whitespace-nowrap">
                        <div className="flex items-center gap-1">
                          <span
                            className={`inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[11px] font-medium border ${primaryMeta.badgeClass}`}
                          >
                            <span className={`w-1.5 h-1.5 rounded-full ${primaryMeta.dotClass}`} />
                            {primaryMeta.label}
                          </span>
                          {hasRisk && pair.status !== SyncStatus.StatusRiskExceeded && (
                            <span
                              title="存在超限风险"
                              className="text-amber-600 dark:text-amber-400"
                            >
                              <AlertTriangle className="w-3.5 h-3.5" />
                            </span>
                          )}
                        </div>
                      </td>

                      <td className="py-2.5 pr-3 whitespace-nowrap text-[11.5px] text-[var(--text-secondary)]">
                        {!pair.detailLoaded ? (
                          <span className="text-[var(--text-tertiary)]">待检测</span>
                        ) : diff && (diff.missingReleases > 0 || diff.missingAssets > 0) ? (
                          <span>
                            缺 {diff.missingReleases} 版 / {diff.missingAssets} 附件
                          </span>
                        ) : (
                          <span className="text-[var(--text-tertiary)]">一致</span>
                        )}
                      </td>

                      <td className="py-2.5 pr-3 whitespace-nowrap text-[11.5px] text-[var(--text-tertiary)]">
                        {formatShortDate(gh?.pushedAt)}
                      </td>

                      <td
                        className="py-2.5 pr-3 text-right whitespace-nowrap"
                        onClick={(e) => e.stopPropagation()}
                      >
                        <div className="inline-flex items-center gap-1">
                          <button
                            disabled={!giteeReady || activeRepoKeys.has(pair.key)}
                            onClick={() => onSyncSingle(pair.key)}
                            title={
                              !giteeReady
                                ? "请先配置 Gitee 私人令牌"
                                : "一键同步代码、Tags 与 Releases（自动建仓默认私有）"
                            }
                            className="h-6 px-2 rounded text-[11px] border hover:bg-[var(--bg-hover)] disabled:opacity-45 disabled:cursor-not-allowed cursor-pointer inline-flex items-center gap-1"
                            style={{ borderColor: "var(--border-subtle)" }}
                          >
                            {activeRepoKeys.has(pair.key) ? (
                              <>
                                <Loader2 className="w-3 h-3 animate-spin" />
                                同步中
                              </>
                            ) : (
                              "一键同步"
                            )}
                          </button>
                          <button
                            onClick={() => onSelectRepo(pair)}
                            className="h-6 w-6 rounded flex items-center justify-center hover:bg-[var(--bg-hover)] text-[var(--text-tertiary)] cursor-pointer"
                            title="查看详情"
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
    </main>
  );
};
