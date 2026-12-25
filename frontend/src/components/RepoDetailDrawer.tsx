import React, { useEffect, useState } from "react";
import {
  AlertTriangle,
  Link2,
  Loader2,
  Package,
  RefreshCw,
  Trash2,
  X,
} from "lucide-react";
import {
  RepoMapping,
  RepoPair,
  SyncStatus,
} from "../../bindings/duogit/internal/domain/models";
import {
  formatBytes,
  formatShortDate,
  shortSHA,
  STATUS_META,
} from "../utils/format";

interface RepoDetailDrawerProps {
  pair: RepoPair | null;
  giteeReady: boolean;
  syncing: boolean;
  defaultSkipOversized: boolean;
  onClose: () => void;
  onRefreshDetail: (repoKey: string) => Promise<void>;
  onSyncRepo: (repoKey: string, taskType: "full" | "code" | "release", skipOversized: boolean) => void;
  onSaveMapping: (mapping: RepoMapping) => Promise<void>;
  onDeleteMapping: (githubFullName: string) => Promise<void>;
}

export const RepoDetailDrawer: React.FC<RepoDetailDrawerProps> = ({
  pair,
  giteeReady,
  syncing,
  defaultSkipOversized,
  onClose,
  onRefreshDetail,
  onSyncRepo,
  onSaveMapping,
  onDeleteMapping,
}) => {
  const [refreshing, setRefreshing] = useState(false);
  const [savingMap, setSavingMap] = useState(false);
  const [giteeOwner, setGiteeOwner] = useState("");
  const [giteePath, setGiteePath] = useState("");
  const [skipOversized, setSkipOversized] = useState(defaultSkipOversized);
  const [error, setError] = useState("");

  useEffect(() => {
    setSkipOversized(defaultSkipOversized);
  }, [defaultSkipOversized, pair?.key]);

  useEffect(() => {
    if (!pair) return;
    const validMapping =
      pair.mapping && pair.mapping.giteePath ? pair.mapping : null;
    const validGitee = pair.gitee && pair.gitee.fullName ? pair.gitee : null;
    setGiteeOwner(validMapping?.giteeOwner || validGitee?.owner || "");
    setGiteePath(validMapping?.giteePath || validGitee?.path || pair.github?.name || "");
    setError("");
  }, [pair?.key, pair?.mapping?.giteeOwner, pair?.mapping?.giteePath, pair?.gitee?.fullName, pair?.gitee?.owner, pair?.gitee?.path, pair?.github?.name]);

  if (!pair || !pair.github) return null;

  const gh = pair.github;
  const gt = pair.gitee && pair.gitee.fullName ? pair.gitee : null;
  const activeMapping = pair.mapping && pair.mapping.giteePath ? pair.mapping : null;
  const meta = STATUS_META[pair.status as SyncStatus] || STATUS_META[SyncStatus.StatusGitHubOnly];
  const diff = pair.releaseDiff;
  const preflight = pair.preflight;

  const handleRefresh = async () => {
    setRefreshing(true);
    setError("");
    try {
      await onRefreshDetail(pair.key);
    } catch (err) {
      setError(String(err));
    } finally {
      setRefreshing(false);
    }
  };

  const handleSaveMapping = async (e: React.FormEvent) => {
    e.preventDefault();
    setSavingMap(true);
    setError("");
    try {
      await onSaveMapping(
        new RepoMapping({
          githubFullName: pair.key,
          giteeOwner: giteeOwner.trim(),
          giteePath: giteePath.trim(),
          disabled: false,
        }),
      );
    } catch (err) {
      setError(String(err));
    } finally {
      setSavingMap(false);
    }
  };

  const handleResetMapping = async () => {
    setSavingMap(true);
    setError("");
    try {
      await onDeleteMapping(pair.key);
    } catch (err) {
      setError(String(err));
    } finally {
      setSavingMap(false);
    }
  };

  return (
    <aside
      className="w-[420px] shrink-0 border-l flex flex-col h-full overflow-hidden"
      style={{
        backgroundColor: "var(--bg-surface)",
        borderColor: "var(--border-subtle)",
      }}
    >
      {/* Header */}
      <div
        className="h-[48px] px-4 border-b flex items-center justify-between gap-2 shrink-0"
        style={{ borderColor: "var(--border-subtle)" }}
      >
        <div className="min-w-0">
          <div className="text-[13px] font-semibold truncate">{pair.key}</div>
        </div>
        <div className="flex items-center gap-1 shrink-0">
          <button
            onClick={() => onSyncRepo(pair.key, "full", skipOversized)}
            disabled={!giteeReady || syncing}
            className="h-7 px-2.5 rounded-md text-[11.5px] font-medium text-white flex items-center gap-1 disabled:opacity-45 disabled:cursor-not-allowed cursor-pointer"
            style={{ backgroundColor: "var(--accent)" }}
            title={!giteeReady ? "请先配置 Gitee 私人令牌" : "一键同步代码、Tags 与 Releases"}
          >
            {syncing && <Loader2 className="w-3 h-3 animate-spin" />}
            {syncing ? "同步中" : "一键全量同步"}
          </button>
          <button
            onClick={handleRefresh}
            disabled={refreshing}
            className="h-7 px-2 rounded-md border text-[11.5px] flex items-center gap-1 hover:bg-[var(--bg-hover)] disabled:opacity-50 cursor-pointer"
            style={{ borderColor: "var(--border-subtle)" }}
          >
            <RefreshCw className={`w-3 h-3 ${refreshing ? "animate-spin" : ""}`} />
            刷新
          </button>
          <button
            onClick={onClose}
            className="h-7 w-7 rounded-md flex items-center justify-center hover:bg-[var(--bg-hover)] text-[var(--text-secondary)] cursor-pointer"
          >
            <X className="w-4 h-4" />
          </button>
        </div>
      </div>

      {/* Scrollable body */}
      <div className="flex-1 overflow-y-auto p-4 space-y-4">
        {error && (
          <div className="p-2.5 rounded-md border border-red-500/25 bg-red-500/8 text-red-700 dark:text-red-300 text-[12px]">
            {error}
          </div>
        )}

        {/* Status pills */}
        <div className="flex flex-wrap gap-1.5">
          {(pair.statuses || [pair.status]).map((st) => {
            const m = STATUS_META[st as SyncStatus] || meta;
            return (
              <span
                key={st}
                className={`inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[11px] font-medium border ${m.badgeClass}`}
              >
                <span className={`w-1.5 h-1.5 rounded-full ${m.dotClass}`} />
                {m.label}
              </span>
            );
          })}
        </div>

        {/* Granular sync actions & skip-oversized toggle */}
        <div
          className="p-2.5 rounded-lg border space-y-2"
          style={{ borderColor: "var(--border-subtle)" }}
        >
          <div className="flex items-center gap-2">
            <button
              onClick={() => onSyncRepo(pair.key, "code", skipOversized)}
              disabled={!giteeReady || syncing}
              className="flex-1 h-7 px-2 rounded-md border text-[11.5px] font-medium hover:bg-[var(--bg-hover)] disabled:opacity-45 disabled:cursor-not-allowed cursor-pointer"
              style={{ borderColor: "var(--border-subtle)" }}
            >
              仅同步代码与 Tags
            </button>
            <button
              onClick={() => onSyncRepo(pair.key, "release", skipOversized)}
              disabled={!giteeReady || !gt || syncing}
              title={!gt ? "目标 Gitee 仓库尚不存在，请先同步代码建仓" : "按发布时间从新到旧串行补齐缺失 Releases 与附件"}
              className="flex-1 h-7 px-2 rounded-md border text-[11.5px] font-medium hover:bg-[var(--bg-hover)] disabled:opacity-45 disabled:cursor-not-allowed cursor-pointer"
              style={{ borderColor: "var(--border-subtle)" }}
            >
              仅同步 Release
            </button>
          </div>
          <label className="flex items-center gap-2 text-[11.5px] text-[var(--text-secondary)] cursor-pointer">
            <input
              type="checkbox"
              checked={skipOversized}
              onChange={(e) => setSkipOversized(e.target.checked)}
              className="rounded accent-[var(--accent)]"
            />
            <span>跳过超限附件（&gt;100MB 或总计 &gt;1GB），仅同步 Release Notes</span>
          </label>
        </div>

        {/* Preflight warnings */}
        {preflight && preflight.warnings && preflight.warnings.length > 0 && (
          <div className="p-3 rounded-lg border border-amber-500/30 bg-amber-500/10 text-amber-900 dark:text-amber-200 space-y-1.5">
            <div className="text-[12px] font-medium flex items-center gap-1.5">
              <AlertTriangle className="w-3.5 h-3.5 shrink-0" />
              体积预检预警
            </div>
            <ul className="text-[11.5px] space-y-1 list-disc pl-4">
              {preflight.warnings.map((w, i) => (
                <li key={i}>{w}</li>
              ))}
            </ul>
            {preflight.oversizedBlobs && preflight.oversizedBlobs.length > 0 && (
              <div className="pt-1.5 border-t border-amber-500/20 space-y-1">
                <div className="text-[11px] font-medium">超 50MB Git 历史对象：</div>
                <ul className="space-y-0.5 text-[11px] font-mono">
                  {preflight.oversizedBlobs.map((b) => (
                    <li key={b.sha} className="flex items-center justify-between gap-2">
                      <span className="truncate">
                        {b.path || shortSHA(b.sha)} ({shortSHA(b.sha)})
                      </span>
                      <span className="shrink-0 tabular-nums">{formatBytes(b.size)}</span>
                    </li>
                  ))}
                </ul>
              </div>
            )}
            <p className="text-[11px] opacity-80">
              预计总附件体积：{formatBytes(preflight.projectedTotalBytes)}
            </p>
          </div>
        )}

        {/* Side-by-side comparison */}
        <div className="grid grid-cols-2 gap-2.5">
          <div
            className="p-3 rounded-lg border space-y-1.5"
            style={{
              backgroundColor: "var(--bg-canvas)",
              borderColor: "var(--border-subtle)",
            }}
          >
            <div className="text-[11px] font-medium text-[var(--text-tertiary)] uppercase">
              GitHub 源仓库
            </div>
            <div className="text-[12px] font-medium truncate">{gh.fullName}</div>
            <div className="text-[11px] text-[var(--text-secondary)] space-y-0.5">
              <div>分支：{gh.defaultBranch || "—"}</div>
              <div className="font-mono">HEAD：{shortSHA(gh.headSha)}</div>
              <div>推送：{formatShortDate(gh.pushedAt)}</div>
              <div>可见性：{gh.private ? "私有" : "公开"}</div>
            </div>
          </div>

          <div
            className="p-3 rounded-lg border space-y-1.5"
            style={{
              backgroundColor: "var(--bg-canvas)",
              borderColor: "var(--border-subtle)",
            }}
          >
            <div className="text-[11px] font-medium text-[var(--text-tertiary)] uppercase">
              Gitee 目标仓库
            </div>
            {gt ? (
              <>
                <div className="text-[12px] font-medium truncate">{gt.fullName}</div>
                <div className="text-[11px] text-[var(--text-secondary)] space-y-0.5">
                  <div>分支：{gt.defaultBranch || "—"}</div>
                  <div className="font-mono">HEAD：{shortSHA(gt.headSha)}</div>
                  <div>推送：{formatShortDate(gt.pushedAt)}</div>
                  <div>可见性：{gt.private ? "私有" : "公开"}</div>
                </div>
              </>
            ) : (
              <div className="text-[11.5px] text-[var(--text-tertiary)] pt-1">
                尚未在 Gitee 找到对应仓库。同步时将按配置自动建仓（默认私有），也可在下方绑定自定义路径。
              </div>
            )}
          </div>
        </div>

        {/* Custom mapping form */}
        <form
          onSubmit={handleSaveMapping}
          className="p-3 rounded-lg border space-y-2.5"
          style={{ borderColor: "var(--border-subtle)" }}
        >
          <div className="flex items-center justify-between">
            <span className="text-[12px] font-medium flex items-center gap-1.5">
              <Link2 className="w-3.5 h-3.5 text-[var(--text-secondary)]" />
              自定义 Gitee 仓库映射
            </span>
            {activeMapping && (
              <button
                type="button"
                onClick={handleResetMapping}
                disabled={savingMap}
                className="text-[11px] text-red-600 dark:text-red-400 flex items-center gap-1 cursor-pointer hover:underline"
              >
                <Trash2 className="w-3 h-3" />
                恢复自动匹配
              </button>
            )}
          </div>
          <div className="grid grid-cols-2 gap-2">
            <label className="block space-y-1">
              <span className="text-[11px] text-[var(--text-tertiary)]">Owner（可选）</span>
              <input
                type="text"
                value={giteeOwner}
                onChange={(e) => setGiteeOwner(e.target.value)}
                placeholder="默认自动匹配"
                className="w-full h-7 px-2 rounded border text-[12px] outline-none focus:border-[var(--accent)]"
                style={{
                  backgroundColor: "var(--bg-canvas)",
                  borderColor: "var(--border-subtle)",
                }}
              />
            </label>
            <label className="block space-y-1">
              <span className="text-[11px] text-[var(--text-tertiary)]">仓库 Path</span>
              <input
                type="text"
                value={giteePath}
                onChange={(e) => setGiteePath(e.target.value)}
                placeholder="如 my-repo"
                className="w-full h-7 px-2 rounded border text-[12px] outline-none focus:border-[var(--accent)]"
                style={{
                  backgroundColor: "var(--bg-canvas)",
                  borderColor: "var(--border-subtle)",
                }}
              />
            </label>
          </div>
          <button
            type="submit"
            disabled={savingMap || !giteePath.trim()}
            className="h-7 px-3 rounded-md border text-[11.5px] font-medium hover:bg-[var(--bg-hover)] disabled:opacity-45 cursor-pointer"
            style={{ borderColor: "var(--border-subtle)" }}
          >
            {savingMap ? "保存中..." : "保存映射并重新配对"}
          </button>
        </form>

        {/* Release diff section */}
        <div className="space-y-2">
          <div className="flex items-center justify-between">
            <span className="text-[12px] font-medium flex items-center gap-1.5">
              <Package className="w-3.5 h-3.5 text-[var(--text-secondary)]" />
              Release 与附件差异（新 → 旧）
            </span>
            {diff && diff.skippedDrafts > 0 && (
              <span className="text-[11px] text-[var(--text-tertiary)]">
                已跳过 {diff.skippedDrafts} 个草稿
              </span>
            )}
          </div>

          {!pair.detailLoaded ? (
            <div className="text-[12px] text-[var(--text-tertiary)] py-2">
              正在拉取 Release 与附件列表...
            </div>
          ) : !diff || diff.items.length === 0 ? (
            <div
              className="p-3 rounded-lg border text-[12px] text-[var(--text-secondary)]"
              style={{ borderColor: "var(--border-subtle)" }}
            >
              两端 Release 与二进制附件已一致，无待同步项。
            </div>
          ) : (
            <div className="space-y-2">
              {diff.items.map((item) => (
                <div
                  key={item.tagName}
                  className="p-2.5 rounded-lg border space-y-1.5"
                  style={{
                    backgroundColor: "var(--bg-canvas)",
                    borderColor: "var(--border-subtle)",
                  }}
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-[12px] font-medium font-mono">
                      {item.tagName}
                    </span>
                    <span className="text-[10.5px] px-1.5 py-0.5 rounded border border-[var(--border-subtle)] text-[var(--text-secondary)]">
                      {item.action === "create_release" ? "新建 Release" : "增量补传附件"}
                    </span>
                  </div>
                  <div className="text-[11px] text-[var(--text-tertiary)]">
                    发布时间：{formatShortDate(item.githubRelease.publishedAt || item.githubRelease.createdAt)}
                  </div>
                  {item.missingAssets && item.missingAssets.length > 0 && (
                    <ul className="space-y-1 pt-1 border-t" style={{ borderColor: "var(--border-subtle)" }}>
                      {item.missingAssets.map((ad) => (
                        <li
                          key={ad.asset.name}
                          className="flex items-center justify-between gap-2 text-[11px]"
                        >
                          <span className="truncate flex items-center gap-1">
                            {ad.oversized && (
                              <AlertTriangle className="w-3 h-3 text-amber-500 shrink-0" />
                            )}
                            <span className="truncate">{ad.asset.name}</span>
                          </span>
                          <span
                            className={`shrink-0 tabular-nums ${
                              ad.oversized ? "text-amber-600 dark:text-amber-400 font-medium" : "text-[var(--text-tertiary)]"
                            }`}
                          >
                            {formatBytes(ad.asset.size)}
                          </span>
                        </li>
                      ))}
                    </ul>
                  )}
                </div>
              ))}
            </div>
          )}
        </div>
      </div>
    </aside>
  );
};
