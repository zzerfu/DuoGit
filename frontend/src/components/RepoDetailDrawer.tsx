import React, { useCallback, useEffect, useState } from "react";
import {
  AlertTriangle,
  Ban,
  Copy,
  FileText,
  Info,
  Link2,
  Loader2,
  Package,
  Pencil,
  RefreshCw,
  Save,
  Tag,
  Trash2,
  X,
} from "lucide-react";
import {
  BilateralReleases,
  OversizedAssetPolicy,
  Release,
  RepoMapping,
  RepoPair,
  RepoReadme,
  RepoVisibilityMode,
  SyncStatus,
  UpdateReadmeRequest,
  UpdateReleaseRequest,
  UpdateRepoInfoRequest,
} from "../../bindings/duogit/internal/domain/models";
import {
  DeleteRemoteRepo,
  DeleteRepoRelease,
  GetRepoReadme,
  ListRepoReleases,
  SaveRepoReadme,
  UpdateRepoInfo,
  UpdateRepoRelease,
} from "../../bindings/duogit/internal/service/reposervice";
import type { RepoListResultDTO } from "../../bindings/duogit/internal/service/models";
import {
  extractErrorMessage,
  formatBytes,
  formatShortDate,
  repoVisibilityLabel,
  shortSHA,
  STATUS_META,
} from "../utils/format";

type DrawerSection = "overview" | "info" | "readme" | "releases";
type EditTarget = "github" | "gitee" | "both";
type PlatformChoice = "github" | "gitee";

interface RepoDetailDrawerProps {
  pair: RepoPair | null;
  giteeReady: boolean;
  syncing: boolean;
  defaultOversizedPolicy: OversizedAssetPolicy;
  newRepoVisibility: RepoVisibilityMode;
  onClose: () => void;
  onRefreshDetail: (repoKey: string) => Promise<void>;
  onSyncRepo: (
    repoKey: string,
    taskType: "full" | "code" | "release",
    oversizedPolicy: OversizedAssetPolicy,
  ) => void;
  onSaveMapping: (mapping: RepoMapping) => Promise<void>;
  onDeleteMapping: (githubFullName: string) => Promise<void>;
  onToggleExcluded: (repoKey: string, excluded: boolean) => Promise<void>;
  onRepoListReplaced: (res: RepoListResultDTO, nextActiveKey?: string | null) => void;
}

export const RepoDetailDrawer: React.FC<RepoDetailDrawerProps> = ({
  pair,
  giteeReady,
  syncing,
  defaultOversizedPolicy,
  newRepoVisibility,
  onClose,
  onRefreshDetail,
  onSyncRepo,
  onSaveMapping,
  onDeleteMapping,
  onToggleExcluded,
  onRepoListReplaced,
}) => {
  const [section, setSection] = useState<DrawerSection>("overview");
  const [refreshing, setRefreshing] = useState(false);
  const [savingMap, setSavingMap] = useState(false);
  const [togglingExclude, setTogglingExclude] = useState(false);
  const [giteeOwner, setGiteeOwner] = useState("");
  const [giteePath, setGiteePath] = useState("");
  const [oversizedPolicy, setOversizedPolicy] = useState<OversizedAssetPolicy>(
    defaultOversizedPolicy,
  );
  const [feedback, setFeedback] = useState<{
    type: "ok" | "err";
    text: string;
  } | null>(null);

  // Info / About / Rename / Delete Repo state
  const [infoTarget, setInfoTarget] = useState<EditTarget>("github");
  const [editName, setEditName] = useState("");
  const [editPath, setEditPath] = useState("");
  const [editDescription, setEditDescription] = useState("");
  const [editHomepage, setEditHomepage] = useState("");
  const [editPrivate, setEditPrivate] = useState(false);
  const [savingInfo, setSavingInfo] = useState(false);
  const [confirmDeletePlatform, setConfirmDeletePlatform] =
    useState<PlatformChoice | null>(null);
  const [deleteConfirmInput, setDeleteConfirmInput] = useState("");
  const [deletingRepo, setDeletingRepo] = useState(false);

  // README editor state
  const [readmePlatform, setReadmePlatform] = useState<PlatformChoice>("github");
  const [readmeMeta, setReadmeMeta] = useState<RepoReadme | null>(null);
  const [readmeContent, setReadmeContent] = useState("");
  const [readmeMessage, setReadmeMessage] = useState("docs: update README.md");
  const [loadingReadme, setLoadingReadme] = useState(false);
  const [savingReadme, setSavingReadme] = useState(false);

  // Releases manager state
  const [releasePlatform, setReleasePlatform] =
    useState<PlatformChoice>("github");
  const [releasesData, setReleasesData] = useState<BilateralReleases | null>(
    null,
  );
  const [loadingReleases, setLoadingReleases] = useState(false);
  const [editingReleaseId, setEditingReleaseId] = useState<number | null>(null);
  const [relTag, setRelTag] = useState("");
  const [relName, setRelName] = useState("");
  const [relBody, setRelBody] = useState("");
  const [relPrerelease, setRelPrerelease] = useState(false);
  const [savingRelease, setSavingRelease] = useState(false);
  const [confirmDeleteReleaseId, setConfirmDeleteReleaseId] = useState<
    number | null
  >(null);
  const [deletingReleaseId, setDeletingReleaseId] = useState<number | null>(
    null,
  );

  const pairKey = pair?.key || "";
  const gh = pair?.github || null;
  const gt = pair?.gitee && pair.gitee.fullName ? pair.gitee : null;
  const activeMapping =
    pair?.mapping && pair.mapping.giteePath ? pair.mapping : null;

  // Reset per-repo UI state whenever switching inspected repo.
  useEffect(() => {
    setOversizedPolicy(defaultOversizedPolicy);
    setSection("overview");
    setFeedback(null);
    setConfirmDeletePlatform(null);
    setDeleteConfirmInput("");
    setReadmePlatform("github");
    setReadmeMeta(null);
    setReadmeContent("");
    setReleasePlatform("github");
    setReleasesData(null);
    setEditingReleaseId(null);
    setConfirmDeleteReleaseId(null);
  }, [defaultOversizedPolicy, pairKey]);

  useEffect(() => {
    if (!pair) return;
    setGiteeOwner(activeMapping?.giteeOwner || gt?.owner || "");
    setGiteePath(activeMapping?.giteePath || gt?.path || gh?.name || "");
  }, [
    pairKey,
    activeMapping?.giteeOwner,
    activeMapping?.giteePath,
    gt?.owner,
    gt?.path,
    gh?.name,
  ]);

  // Populate Info editor fields whenever target platform or repo metadata changes.
  useEffect(() => {
    if (!gh) return;
    if (infoTarget === "gitee" && !gt) {
      setInfoTarget("github");
      return;
    }
    const src = infoTarget === "gitee" && gt ? gt : gh;
    setEditName(src.name || "");
    setEditPath((gt?.path || gh.name || "").trim());
    setEditDescription(src.description || "");
    setEditHomepage(src.homepage || "");
    setEditPrivate(Boolean(src.private));
  }, [
    pairKey,
    infoTarget,
    gh?.name,
    gh?.description,
    gh?.homepage,
    gh?.private,
    gt?.name,
    gt?.path,
    gt?.description,
    gt?.homepage,
    gt?.private,
  ]);

  const loadReadme = useCallback(
    async (platform: PlatformChoice) => {
      if (!pairKey) return;
      setLoadingReadme(true);
      setFeedback(null);
      try {
        const res = await GetRepoReadme(pairKey, platform);
        setReadmeMeta(res);
        setReadmeContent(res.content || "");
        setReadmeMessage(`docs: update ${res.path || "README.md"}`);
      } catch (err) {
        setFeedback({ type: "err", text: extractErrorMessage(err) });
      } finally {
        setLoadingReadme(false);
      }
    },
    [pairKey],
  );

  const loadReleases = useCallback(async () => {
    if (!pairKey) return;
    setLoadingReleases(true);
    setFeedback(null);
    try {
      const res = await ListRepoReleases(pairKey);
      setReleasesData(res);
    } catch (err) {
      setFeedback({ type: "err", text: extractErrorMessage(err) });
    } finally {
      setLoadingReleases(false);
    }
  }, [pairKey]);

  useEffect(() => {
    if (!pairKey) return;
    if (section === "readme") {
      if (readmePlatform === "gitee" && !gt) {
        setReadmePlatform("github");
        return;
      }
      void loadReadme(readmePlatform);
    } else if (section === "releases") {
      if (releasePlatform === "gitee" && !gt) {
        setReleasePlatform("github");
      }
      void loadReleases();
    }
  }, [section, readmePlatform, pairKey, gt?.fullName, loadReadme, loadReleases]);

  if (!pair || !gh) return null;

  const isExcluded = Boolean(pair.excluded);
  const meta =
    STATUS_META[pair.status as SyncStatus] ||
    STATUS_META[SyncStatus.StatusGitHubOnly];
  const diff = pair.releaseDiff;
  const preflight = pair.preflight;

  const effectiveCreateVisibility =
    newRepoVisibility === RepoVisibilityMode.RepoVisibilityFollowSource
      ? gh.private
        ? "私有（跟随源仓）"
        : "公开（跟随源仓）"
      : repoVisibilityLabel(newRepoVisibility);

  const handleRefresh = async () => {
    setRefreshing(true);
    setFeedback(null);
    try {
      await onRefreshDetail(pair.key);
      if (section === "readme") await loadReadme(readmePlatform);
      if (section === "releases") await loadReleases();
    } catch (err) {
      setFeedback({ type: "err", text: extractErrorMessage(err) });
    } finally {
      setRefreshing(false);
    }
  };

  const handleSaveMapping = async (e: React.FormEvent) => {
    e.preventDefault();
    setSavingMap(true);
    setFeedback(null);
    try {
      await onSaveMapping(
        new RepoMapping({
          githubFullName: pair.key,
          giteeOwner: giteeOwner.trim(),
          giteePath: giteePath.trim(),
          disabled: false,
        }),
      );
      setFeedback({ type: "ok", text: "映射路径已保存" });
    } catch (err) {
      setFeedback({ type: "err", text: extractErrorMessage(err) });
    } finally {
      setSavingMap(false);
    }
  };

  const handleResetMapping = async () => {
    setSavingMap(true);
    setFeedback(null);
    try {
      await onDeleteMapping(pair.key);
      setFeedback({ type: "ok", text: "已恢复默认自动匹配" });
    } catch (err) {
      setFeedback({ type: "err", text: extractErrorMessage(err) });
    } finally {
      setSavingMap(false);
    }
  };

  const handleToggleExclude = async () => {
    setTogglingExclude(true);
    setFeedback(null);
    try {
      await onToggleExcluded(pair.key, !isExcluded);
    } catch (err) {
      setFeedback({ type: "err", text: extractErrorMessage(err) });
    } finally {
      setTogglingExclude(false);
    }
  };

  const handleSaveInfo = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!editName.trim()) {
      setFeedback({ type: "err", text: "仓库名称不能为空" });
      return;
    }
    setSavingInfo(true);
    setFeedback(null);
    try {
      const nextKey =
        infoTarget === "github" || infoTarget === "both"
          ? `${gh.owner}/${editName.trim()}`
          : pair.key;
      const res = await UpdateRepoInfo(
        pair.key,
        infoTarget,
        new UpdateRepoInfoRequest({
          name: editName.trim(),
          path: editPath.trim(),
          description: editDescription,
          homepage: editHomepage.trim(),
          private: editPrivate,
        }),
      );
      onRepoListReplaced(res, nextKey);
      setFeedback({
        type: "ok",
        text:
          infoTarget === "both"
            ? "已同步更新 GitHub 与 Gitee 仓库信息"
            : `已更新 ${infoTarget === "github" ? "GitHub" : "Gitee"} 仓库信息`,
      });
    } catch (err) {
      setFeedback({ type: "err", text: extractErrorMessage(err) });
    } finally {
      setSavingInfo(false);
    }
  };

  const handleConfirmDeleteRepo = async () => {
    if (!confirmDeletePlatform) return;
    setDeletingRepo(true);
    setFeedback(null);
    try {
      const res = await DeleteRemoteRepo(pair.key, confirmDeletePlatform);
      setConfirmDeletePlatform(null);
      setDeleteConfirmInput("");
      if (confirmDeletePlatform === "github") {
        onRepoListReplaced(res, null);
        onClose();
      } else {
        onRepoListReplaced(res, pair.key);
        setInfoTarget("github");
        setFeedback({ type: "ok", text: "已删除 Gitee 仓库" });
      }
    } catch (err) {
      setFeedback({ type: "err", text: extractErrorMessage(err) });
    } finally {
      setDeletingRepo(false);
    }
  };

  const handleSaveReadme = async () => {
    setSavingReadme(true);
    setFeedback(null);
    try {
      const saved = await SaveRepoReadme(
        pair.key,
        readmePlatform,
        new UpdateReadmeRequest({
          path: readmeMeta?.path || "README.md",
          sha: readmeMeta?.sha || "",
          content: readmeContent,
          message:
            readmeMessage.trim() ||
            `docs: update ${readmeMeta?.path || "README.md"}`,
          branch:
            readmePlatform === "github"
              ? gh.defaultBranch || ""
              : gt?.defaultBranch || "",
        }),
      );
      setReadmeMeta(saved);
      setFeedback({
        type: "ok",
        text: `已提交 ${saved.path} 至 ${readmePlatform === "github" ? "GitHub" : "Gitee"}`,
      });
    } catch (err) {
      setFeedback({ type: "err", text: extractErrorMessage(err) });
    } finally {
      setSavingReadme(false);
    }
  };

  const handleCopyOtherReadme = async () => {
    const other: PlatformChoice =
      readmePlatform === "github" ? "gitee" : "github";
    setLoadingReadme(true);
    setFeedback(null);
    try {
      const src = await GetRepoReadme(pair.key, other);
      setReadmeContent(src.content || "");
      setFeedback({
        type: "ok",
        text: `已从 ${other === "github" ? "GitHub" : "Gitee"} 载入内容（点击「提交保存」生效）`,
      });
    } catch (err) {
      setFeedback({ type: "err", text: extractErrorMessage(err) });
    } finally {
      setLoadingReadme(false);
    }
  };

  const beginEditRelease = (rel: Release) => {
    setEditingReleaseId(rel.id);
    setConfirmDeleteReleaseId(null);
    setRelTag(rel.tagName);
    setRelName(rel.name || rel.tagName);
    setRelBody(rel.body || "");
    setRelPrerelease(Boolean(rel.prerelease));
    setFeedback(null);
  };

  const handleSaveRelease = async () => {
    if (editingReleaseId == null) return;
    setSavingRelease(true);
    setFeedback(null);
    try {
      await UpdateRepoRelease(
        pair.key,
        releasePlatform,
        editingReleaseId,
        new UpdateReleaseRequest({
          tagName: relTag,
          name: relName,
          body: relBody,
          prerelease: relPrerelease,
        }),
      );
      setEditingReleaseId(null);
      await loadReleases();
      setFeedback({ type: "ok", text: `已更新 Release ${relTag}` });
    } catch (err) {
      setFeedback({ type: "err", text: extractErrorMessage(err) });
    } finally {
      setSavingRelease(false);
    }
  };

  const handleDeleteRelease = async (rel: Release) => {
    setDeletingReleaseId(rel.id);
    setFeedback(null);
    try {
      await DeleteRepoRelease(pair.key, releasePlatform, rel.id);
      setConfirmDeleteReleaseId(null);
      if (editingReleaseId === rel.id) setEditingReleaseId(null);
      await loadReleases();
      setFeedback({
        type: "ok",
        text: `已删除 ${releasePlatform === "github" ? "GitHub" : "Gitee"} Release ${rel.tagName}`,
      });
    } catch (err) {
      setFeedback({ type: "err", text: extractErrorMessage(err) });
    } finally {
      setDeletingReleaseId(null);
    }
  };

  const deleteTargetName =
    confirmDeletePlatform === "gitee"
      ? gt?.path || gt?.name || ""
      : gh.name || "";
  const ghReleases = releasesData?.github || [];
  const gtReleases = releasesData?.gitee || [];
  const activeReleases =
    releasePlatform === "github" ? ghReleases : gtReleases;

  return (
    <div
      className="fixed inset-0 z-40 flex justify-end wails-nodrag"
      role="dialog"
      aria-modal="true"
      aria-label={pair.key}
    >
      {/* Dimming backdrop */}
      <div
        className="fixed inset-0 bg-black/20 dark:bg-black/45 animate-backdrop-in"
        onClick={onClose}
      />

      {/* Floating inspector sheet (zero layout shift on main table) */}
      <aside
        className="relative z-10 w-[560px] max-w-[94vw] my-3 mr-3 rounded-[20px] flex flex-col overflow-hidden animate-drawer-in wails-nodrag"
        style={{
          backgroundColor: "var(--bg-app)",
          boxShadow: "var(--shadow-sheet)",
        }}
      >
        {/* Top title bar */}
        <div className="px-5 pt-4 pb-3 flex items-center justify-between gap-3 shrink-0">
          <div className="min-w-0">
            <div className="text-[17px] font-bold tracking-[-0.02em] truncate text-[var(--text-primary)]">
              {gh.name || pair.key}
            </div>
            <div className="mt-1 flex items-center gap-2 text-[12px] text-[var(--text-tertiary)]">
              <span className="truncate">{pair.key}</span>
              {isExcluded ? (
                <span className="dg-pill dg-pill-idle shrink-0">
                  <span className="dg-dot text-[var(--idle)]" />
                  已排除
                </span>
              ) : (
                <span className={`dg-pill ${meta.pillClass} shrink-0`}>
                  <span className="dg-dot" />
                  {meta.label}
                </span>
              )}
            </div>
          </div>

          <div className="flex items-center gap-1 shrink-0">
            <button
              type="button"
              onClick={handleRefresh}
              disabled={refreshing}
              title="刷新详情"
              className="dg-btn dg-btn-ghost w-[30px] h-[30px] !p-0 rounded-lg"
            >
              <RefreshCw
                className={`w-[14px] h-[14px] ${refreshing ? "animate-spin" : ""}`}
              />
            </button>
            <button
              type="button"
              onClick={onClose}
              title="关闭抽屉 (Esc)"
              className="dg-btn dg-btn-ghost w-[30px] h-[30px] !p-0 rounded-lg"
            >
              <X className="w-[15px] h-[15px]" />
            </button>
          </div>
        </div>

        {/* 4-segment inspector navigation */}
        <div className="px-5 pb-3 shrink-0">
          <div className="dg-segment w-full grid-cols-4">
            <DrawerTabButton
              active={section === "overview"}
              icon={<Package className="w-3.5 h-3.5" />}
              label="概览"
              onClick={() => {
                setSection("overview");
                setFeedback(null);
              }}
            />
            <DrawerTabButton
              active={section === "info"}
              icon={<Info className="w-3.5 h-3.5" />}
              label="信息"
              onClick={() => {
                setSection("info");
                setFeedback(null);
              }}
            />
            <DrawerTabButton
              active={section === "readme"}
              icon={<FileText className="w-3.5 h-3.5" />}
              label="README"
              onClick={() => {
                setSection("readme");
                setFeedback(null);
              }}
            />
            <DrawerTabButton
              active={section === "releases"}
              icon={<Tag className="w-3.5 h-3.5" />}
              label="Releases"
              onClick={() => {
                setSection("releases");
                setFeedback(null);
              }}
            />
          </div>
        </div>

        {/* Feedback banner */}
        {feedback && (
          <div
            className={`mx-5 mb-2 rounded-xl px-3 py-2 text-[12px] flex items-center justify-between gap-2 shrink-0 ${
              feedback.type === "ok"
                ? "bg-[var(--ok-soft)] text-[var(--ok)]"
                : "bg-[var(--danger-soft)] text-[var(--danger)]"
            }`}
          >
            <span className="truncate">{feedback.text}</span>
            <button
              type="button"
              onClick={() => setFeedback(null)}
              className="opacity-65 hover:opacity-100 cursor-pointer shrink-0"
            >
              <X className="w-3.5 h-3.5" />
            </button>
          </div>
        )}

        {/* Scrollable body */}
        <div className="flex-1 min-h-0 overflow-y-auto px-5 pb-5">
          {/* TAB 1: OVERVIEW & SYNC */}
          {section === "overview" && (
            <div className="space-y-3">
              <section className="dg-card p-4 space-y-3">
                {isExcluded && (
                  <div className="px-3 py-2 rounded-xl bg-[var(--bg-subtle)] flex items-center justify-between gap-2 text-[12px]">
                    <span className="inline-flex items-center gap-1.5 text-[var(--text-secondary)]">
                      <Ban className="w-3.5 h-3.5 text-[var(--text-tertiary)] shrink-0" />
                      该仓库已排除，无法勾选或同步
                    </span>
                    <button
                      type="button"
                      disabled={togglingExclude}
                      onClick={handleToggleExclude}
                      className="text-[11.5px] font-medium text-[var(--accent)] hover:underline shrink-0 cursor-pointer disabled:opacity-45"
                    >
                      取消排除
                    </button>
                  </div>
                )}

                <div className="flex items-center gap-2">
                  <button
                    type="button"
                    onClick={() =>
                      onSyncRepo(pair.key, "full", oversizedPolicy)
                    }
                    disabled={!giteeReady || syncing || isExcluded}
                    className="dg-btn dg-btn-primary flex-1"
                  >
                    {syncing && <Loader2 className="w-3.5 h-3.5 animate-spin" />}
                    {isExcluded ? "已排除同步" : syncing ? "同步中…" : "全量同步"}
                  </button>
                  <button
                    type="button"
                    onClick={() =>
                      onSyncRepo(pair.key, "code", oversizedPolicy)
                    }
                    disabled={!giteeReady || syncing || isExcluded}
                    className="dg-btn"
                  >
                    仅代码
                  </button>
                  <button
                    type="button"
                    onClick={() =>
                      onSyncRepo(pair.key, "release", oversizedPolicy)
                    }
                    disabled={!giteeReady || !gt || syncing || isExcluded}
                    title={
                      isExcluded
                        ? "该仓库已排除"
                        : !gt
                          ? "目标仓库尚未创建，请先同步代码"
                          : undefined
                    }
                    className="dg-btn"
                  >
                    仅 Release
                  </button>
                </div>

                <div className="flex items-center justify-between gap-2 text-[11.5px] text-[var(--text-secondary)]">
                  <label className="inline-flex items-center gap-2 min-w-0">
                    <span className="shrink-0">超 100MB 附件</span>
                    <select
                      value={oversizedPolicy}
                      disabled={isExcluded}
                      onChange={(e) =>
                        setOversizedPolicy(
                          e.target.value as OversizedAssetPolicy,
                        )
                      }
                      className="dg-input h-[28px] text-[12px] cursor-pointer"
                    >
                      <option value={OversizedAssetPolicy.OversizedPolicySplit}>
                        分卷压缩（95MB/卷）
                      </option>
                      <option value={OversizedAssetPolicy.OversizedPolicySkip}>
                        跳过超限附件
                      </option>
                    </select>
                  </label>
                  {!isExcluded && (
                    <button
                      type="button"
                      disabled={togglingExclude || syncing}
                      onClick={handleToggleExclude}
                      className="dg-btn dg-btn-ghost dg-btn-sm"
                    >
                      <Ban className="w-3 h-3" />
                      排除同步
                    </button>
                  )}
                </div>
              </section>

              {/* Per-repo quick metrics */}
              <div className="grid grid-cols-3 gap-3">
                <div className="dg-card p-3.5">
                  <div className="dg-label">缺失版本</div>
                  <div className="dg-metric-sm mt-1.5">
                    {pair.detailLoaded ? diff?.missingReleases ?? 0 : "—"}
                  </div>
                </div>
                <div className="dg-card p-3.5">
                  <div className="dg-label">缺失附件</div>
                  <div className="dg-metric-sm mt-1.5">
                    {pair.detailLoaded ? diff?.missingAssets ?? 0 : "—"}
                  </div>
                </div>
                <div className="dg-card p-3.5">
                  <div className="dg-label">待传体积</div>
                  <div className="dg-metric-sm mt-1.5">
                    {pair.detailLoaded
                      ? formatBytes(diff?.pendingAssetSum)
                      : "—"}
                  </div>
                </div>
              </div>

              {preflight && preflight.warnings && preflight.warnings.length > 0 && (
                <section className="rounded-[16px] p-4 bg-[var(--danger-soft)] text-[var(--danger)] space-y-1.5">
                  <div className="text-[12.5px] font-semibold flex items-center gap-1.5">
                    <AlertTriangle className="w-3.5 h-3.5 shrink-0" />
                    体积预警
                  </div>
                  <ul className="text-[11.5px] space-y-0.5 pl-5 list-disc">
                    {preflight.warnings.map((w, i) => (
                      <li key={i}>{w}</li>
                    ))}
                  </ul>
                  {preflight.oversizedBlobs &&
                    preflight.oversizedBlobs.length > 0 && (
                      <ul className="pt-1 space-y-0.5 text-[11px] font-mono tabular-nums">
                        {preflight.oversizedBlobs.map((b) => (
                          <li
                            key={b.sha}
                            className="flex items-center justify-between gap-2"
                          >
                            <span className="truncate">
                              {b.path || shortSHA(b.sha)}
                            </span>
                            <span className="shrink-0 tabular-nums">
                              {formatBytes(b.size)}
                            </span>
                          </li>
                        ))}
                      </ul>
                    )}
                </section>
              )}

              <section className="dg-card p-4 space-y-3">
                <div className="grid grid-cols-2 gap-4">
                  <div className="space-y-1.5 min-w-0">
                    <div className="dg-label font-medium">GitHub 源仓库</div>
                    <div className="text-[13px] font-semibold truncate text-[var(--text-primary)]">
                      {gh.fullName}
                    </div>
                    <dl className="text-[11.5px] space-y-1 text-[var(--text-secondary)]">
                      <MetaRow label="分支" value={gh.defaultBranch || "—"} />
                      <MetaRow label="HEAD" value={shortSHA(gh.headSha)} mono />
                      <MetaRow
                        label="推送"
                        value={formatShortDate(gh.pushedAt)}
                      />
                      <MetaRow
                        label="可见"
                        value={gh.private ? "私有" : "公开"}
                      />
                    </dl>
                  </div>

                  <div
                    className="space-y-1.5 min-w-0 pl-4 border-l"
                    style={{ borderColor: "var(--border-hairline)" }}
                  >
                    <div className="dg-label font-medium">Gitee 目标仓库</div>
                    {gt ? (
                      <>
                        <div className="text-[13px] font-semibold truncate text-[var(--text-primary)]">
                          {gt.fullName}
                        </div>
                        <dl className="text-[11.5px] space-y-1 text-[var(--text-secondary)]">
                          <MetaRow
                            label="分支"
                            value={gt.defaultBranch || "—"}
                          />
                          <MetaRow
                            label="HEAD"
                            value={shortSHA(gt.headSha)}
                            mono
                          />
                          <MetaRow
                            label="推送"
                            value={formatShortDate(gt.pushedAt)}
                          />
                          <MetaRow
                            label="可见"
                            value={gt.private ? "私有" : "公开"}
                          />
                        </dl>
                      </>
                    ) : (
                      <p className="text-[12px] text-[var(--text-tertiary)] pt-0.5 leading-relaxed">
                        尚未创建。同步时将按设置自动新建（{effectiveCreateVisibility}）。
                      </p>
                    )}
                  </div>
                </div>
              </section>

              <form onSubmit={handleSaveMapping} className="dg-card p-4 space-y-3">
                <div className="flex items-center justify-between">
                  <span className="dg-section-title flex items-center gap-1.5">
                    <Link2 className="w-3.5 h-3.5 text-[var(--text-tertiary)]" />
                    自定义映射路径
                  </span>
                  {activeMapping && (
                    <button
                      type="button"
                      onClick={handleResetMapping}
                      disabled={savingMap}
                      className="text-[11.5px] text-[var(--danger)] inline-flex items-center gap-1 hover:underline cursor-pointer"
                    >
                      <Trash2 className="w-3 h-3" />
                      恢复默认
                    </button>
                  )}
                </div>

                <div className="flex items-end gap-2">
                  <label className="flex-1 min-w-0 space-y-1">
                    <span className="dg-label">Owner（可选）</span>
                    <input
                      type="text"
                      value={giteeOwner}
                      onChange={(e) => setGiteeOwner(e.target.value)}
                      placeholder="自动匹配"
                      className="dg-input w-full h-[30px]"
                    />
                  </label>
                  <label className="flex-1 min-w-0 space-y-1">
                    <span className="dg-label">仓库 Path</span>
                    <input
                      type="text"
                      value={giteePath}
                      onChange={(e) => setGiteePath(e.target.value)}
                      placeholder="repo-path"
                      className="dg-input w-full h-[30px]"
                    />
                  </label>
                  <button
                    type="submit"
                    disabled={savingMap || !giteePath.trim()}
                    className="dg-btn dg-btn-sm h-[30px] shrink-0"
                  >
                    {savingMap ? "保存中" : "应用"}
                  </button>
                </div>
              </form>

              <section className="dg-card p-4 space-y-3">
                <div className="flex items-center justify-between">
                  <span className="dg-section-title">
                    待同步 Release 差异（新 → 旧）
                  </span>
                  {diff && diff.skippedDrafts > 0 && (
                    <span className="dg-label">
                      跳过 {diff.skippedDrafts} 个草稿
                    </span>
                  )}
                </div>

                {!pair.detailLoaded ? (
                  <div className="text-[12px] text-[var(--text-tertiary)] py-1">
                    正在读取 Release 差异…
                  </div>
                ) : !diff || diff.items.length === 0 ? (
                  <div className="text-[12px] text-[var(--text-tertiary)] py-1">
                    双边 Release 与附件已一致。
                  </div>
                ) : (
                  <div className="divide-y divide-[var(--border-hairline)]">
                    {diff.items.map((item) => (
                      <div
                        key={item.tagName}
                        className="py-2.5 first:pt-0 last:pb-0 space-y-1"
                      >
                        <div className="flex items-center justify-between gap-2">
                          <div className="flex items-center gap-2 min-w-0">
                            <span className="text-[13px] font-semibold font-mono truncate text-[var(--text-primary)]">
                              {item.tagName}
                            </span>
                            <span className="text-[11px] text-[var(--text-tertiary)] shrink-0">
                              {formatShortDate(
                                item.githubRelease.publishedAt ||
                                  item.githubRelease.createdAt,
                              )}
                            </span>
                          </div>
                          <span className="dg-pill dg-pill-accent shrink-0">
                            {item.action === "create_release"
                              ? "新建版本"
                              : "补传附件"}
                          </span>
                        </div>

                        {item.missingAssets &&
                          item.missingAssets.length > 0 && (
                            <ul className="space-y-1 pl-2.5 border-l border-[var(--border-hairline)]">
                              {item.missingAssets.map((ad) => (
                                <li
                                  key={ad.asset.name}
                                  className="flex items-center justify-between gap-2 text-[11.5px]"
                                >
                                  <span className="truncate flex items-center gap-1 text-[var(--text-secondary)]">
                                    {ad.oversized && (
                                      <AlertTriangle className="w-3 h-3 text-[var(--danger)] shrink-0" />
                                    )}
                                    <span className="truncate">
                                      {ad.asset.name}
                                    </span>
                                  </span>
                                  <span
                                    className={`shrink-0 tabular-nums font-mono text-[11px] ${
                                      ad.oversized
                                        ? "text-[var(--danger)] font-medium"
                                        : "text-[var(--text-tertiary)]"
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
              </section>
            </div>
          )}

          {/* TAB 2: INFO / ABOUT / RENAME / DELETE REPO */}
          {section === "info" && (
            <div className="space-y-3">
              <form onSubmit={handleSaveInfo} className="dg-card p-4 space-y-3">
                <div className="flex items-center justify-between gap-2">
                  <span className="dg-section-title">编辑目标</span>
                  <div className="dg-segment">
                    <PlatformPill
                      active={infoTarget === "github"}
                      label="GitHub"
                      onClick={() => setInfoTarget("github")}
                    />
                    <PlatformPill
                      active={infoTarget === "gitee"}
                      disabled={!gt}
                      label="Gitee"
                      onClick={() => setInfoTarget("gitee")}
                    />
                    <PlatformPill
                      active={infoTarget === "both"}
                      disabled={!gt}
                      label="双端同步"
                      onClick={() => setInfoTarget("both")}
                    />
                  </div>
                </div>

                <label className="block space-y-1">
                  <span className="dg-label">仓库名称</span>
                  <input
                    type="text"
                    value={editName}
                    onChange={(e) => setEditName(e.target.value)}
                    placeholder="repository-name"
                    className="dg-input w-full"
                  />
                </label>

                {infoTarget === "gitee" && (
                  <label className="block space-y-1">
                    <span className="dg-label">Gitee 仓库路径（Path）</span>
                    <input
                      type="text"
                      value={editPath}
                      onChange={(e) => setEditPath(e.target.value)}
                      placeholder="gitee-path"
                      className="dg-input w-full font-mono"
                    />
                  </label>
                )}

                <label className="block space-y-1">
                  <span className="dg-label">仓库简介（About）</span>
                  <textarea
                    rows={3}
                    value={editDescription}
                    onChange={(e) => setEditDescription(e.target.value)}
                    placeholder="填写仓库简介描述…"
                    className="dg-input w-full resize-y"
                  />
                </label>

                <div className="grid grid-cols-2 gap-3">
                  <label className="block space-y-1">
                    <span className="dg-label">主页链接（Website）</span>
                    <input
                      type="text"
                      value={editHomepage}
                      onChange={(e) => setEditHomepage(e.target.value)}
                      placeholder="https://..."
                      className="dg-input w-full"
                    />
                  </label>

                  <label className="block space-y-1">
                    <span className="dg-label">仓库可见性</span>
                    <select
                      value={editPrivate ? "private" : "public"}
                      onChange={(e) =>
                        setEditPrivate(e.target.value === "private")
                      }
                      className="dg-input w-full"
                    >
                      <option value="public">公开</option>
                      <option value="private">私有</option>
                    </select>
                  </label>
                </div>

                <div className="flex justify-end pt-1">
                  <button
                    type="submit"
                    disabled={savingInfo || !editName.trim()}
                    className="dg-btn dg-btn-primary"
                  >
                    {savingInfo ? (
                      <Loader2 className="w-3.5 h-3.5 animate-spin" />
                    ) : (
                      <Save className="w-3.5 h-3.5" />
                    )}
                    保存仓库信息
                  </button>
                </div>
              </form>

              {/* Danger Zone: Delete Repository */}
              <section className="dg-card p-4 space-y-3">
                <div>
                  <div className="dg-section-title text-[var(--danger)]">
                    危险操作 · 删除远程仓库
                  </div>
                  <div className="dg-label mt-0.5">
                    删除后远程代码、Tags 与 Releases 均不可恢复，请谨慎操作。
                  </div>
                </div>

                <div className="flex items-center gap-2">
                  <button
                    type="button"
                    onClick={() => {
                      setConfirmDeletePlatform("github");
                      setDeleteConfirmInput("");
                    }}
                    className="dg-btn dg-btn-danger dg-btn-sm"
                  >
                    <Trash2 className="w-3.5 h-3.5" />
                    删除 GitHub 仓库
                  </button>

                  {gt && (
                    <button
                      type="button"
                      onClick={() => {
                        setConfirmDeletePlatform("gitee");
                        setDeleteConfirmInput("");
                      }}
                      className="dg-btn dg-btn-danger dg-btn-sm"
                    >
                      <Trash2 className="w-3.5 h-3.5" />
                      删除 Gitee 仓库
                    </button>
                  )}
                </div>

                {confirmDeletePlatform && (
                  <div className="rounded-xl p-3 bg-[var(--danger-soft)] space-y-2.5">
                    <div className="text-[12px] text-[var(--danger)]">
                      即将永久删除{" "}
                      <span className="font-semibold">
                        {confirmDeletePlatform === "github"
                          ? `GitHub (${gh.fullName})`
                          : `Gitee (${gt?.fullName})`}
                      </span>
                      ，请输入{" "}
                      <code className="font-mono px-1 py-0.5 rounded bg-[var(--bg-card)]">
                        {deleteTargetName}
                      </code>{" "}
                      确认：
                    </div>
                    <div className="flex items-center gap-2">
                      <input
                        type="text"
                        value={deleteConfirmInput}
                        onChange={(e) => setDeleteConfirmInput(e.target.value)}
                        placeholder={deleteTargetName}
                        className="dg-input flex-1 h-[30px] font-mono"
                      />
                      <button
                        type="button"
                        disabled={
                          deletingRepo ||
                          deleteConfirmInput.trim() !== deleteTargetName
                        }
                        onClick={handleConfirmDeleteRepo}
                        className="dg-btn dg-btn-danger-solid dg-btn-sm"
                      >
                        {deletingRepo && (
                          <Loader2 className="w-3 h-3 animate-spin" />
                        )}
                        确认永久删除
                      </button>
                      <button
                        type="button"
                        onClick={() => {
                          setConfirmDeletePlatform(null);
                          setDeleteConfirmInput("");
                        }}
                        className="dg-btn dg-btn-ghost dg-btn-sm"
                      >
                        取消
                      </button>
                    </div>
                  </div>
                )}
              </section>
            </div>
          )}

          {/* TAB 3: README EDITOR */}
          {section === "readme" && (
            <div className="dg-card p-4 flex flex-col gap-3 min-h-full">
              <div className="flex items-center justify-between gap-2 shrink-0">
                <div className="flex items-center gap-2">
                  <div className="dg-segment">
                    <PlatformPill
                      active={readmePlatform === "github"}
                      label="GitHub"
                      onClick={() => setReadmePlatform("github")}
                    />
                    <PlatformPill
                      active={readmePlatform === "gitee"}
                      disabled={!gt}
                      label="Gitee"
                      onClick={() => setReadmePlatform("gitee")}
                    />
                  </div>
                  <span className="dg-label font-mono">
                    {readmeMeta?.path || "README.md"}
                    {readmeMeta && !readmeMeta.exists ? "（新建）" : ""}
                  </span>
                </div>

                <div className="flex items-center gap-1.5">
                  {gt && (
                    <button
                      type="button"
                      disabled={loadingReadme}
                      onClick={handleCopyOtherReadme}
                      className="dg-btn dg-btn-sm"
                      title={`从 ${readmePlatform === "github" ? "Gitee" : "GitHub"} 读取 README 填入编辑器`}
                    >
                      <Copy className="w-3 h-3" />
                      从{readmePlatform === "github" ? " Gitee " : " GitHub "}载入
                    </button>
                  )}
                  <button
                    type="button"
                    disabled={loadingReadme}
                    onClick={() => void loadReadme(readmePlatform)}
                    className="dg-btn dg-btn-ghost w-[28px] h-[28px] !p-0 rounded-lg"
                    title="重新拉取 README"
                  >
                    <RefreshCw
                      className={`w-3.5 h-3.5 ${loadingReadme ? "animate-spin" : ""}`}
                    />
                  </button>
                </div>
              </div>

              {loadingReadme ? (
                <div className="flex-1 flex items-center justify-center text-[12px] text-[var(--text-tertiary)] gap-2 min-h-[260px]">
                  <Loader2 className="w-4 h-4 animate-spin" />
                  正在读取 README…
                </div>
              ) : (
                <textarea
                  value={readmeContent}
                  onChange={(e) => setReadmeContent(e.target.value)}
                  placeholder="# 项目标题&#10;&#10;在此直接编辑 Markdown 内容…"
                  className="dg-input flex-1 min-h-[300px] w-full font-mono text-[12px] resize-none select-text"
                />
              )}

              <div className="flex items-center gap-2 shrink-0">
                <input
                  type="text"
                  value={readmeMessage}
                  onChange={(e) => setReadmeMessage(e.target.value)}
                  placeholder="Commit 信息（如 docs: update README.md）"
                  className="dg-input flex-1 font-mono"
                />
                <button
                  type="button"
                  disabled={savingReadme || loadingReadme}
                  onClick={handleSaveReadme}
                  className="dg-btn dg-btn-primary shrink-0"
                >
                  {savingReadme ? (
                    <Loader2 className="w-3.5 h-3.5 animate-spin" />
                  ) : (
                    <Save className="w-3.5 h-3.5" />
                  )}
                  提交保存
                </button>
              </div>
            </div>
          )}

          {/* TAB 4: RELEASES EDITOR & DELETE */}
          {section === "releases" && (
            <div className="space-y-3">
              <div className="flex items-center justify-between gap-2">
                <div className="dg-segment">
                  <PlatformPill
                    active={releasePlatform === "github"}
                    label={`GitHub (${ghReleases.length})`}
                    onClick={() => {
                      setReleasePlatform("github");
                      setEditingReleaseId(null);
                      setConfirmDeleteReleaseId(null);
                    }}
                  />
                  <PlatformPill
                    active={releasePlatform === "gitee"}
                    disabled={!gt}
                    label={`Gitee (${gtReleases.length})`}
                    onClick={() => {
                      setReleasePlatform("gitee");
                      setEditingReleaseId(null);
                      setConfirmDeleteReleaseId(null);
                    }}
                  />
                </div>

                <button
                  type="button"
                  disabled={loadingReleases}
                  onClick={() => void loadReleases()}
                  className="dg-btn dg-btn-sm"
                >
                  <RefreshCw
                    className={`w-3 h-3 ${loadingReleases ? "animate-spin" : ""}`}
                  />
                  刷新
                </button>
              </div>

              <div className="dg-card">
                {loadingReleases ? (
                  <div className="py-12 flex items-center justify-center gap-2 text-[12px] text-[var(--text-tertiary)]">
                    <Loader2 className="w-4 h-4 animate-spin" />
                    正在读取 Releases…
                  </div>
                ) : activeReleases.length === 0 ? (
                  <div className="py-12 text-center text-[12px] text-[var(--text-tertiary)]">
                    {releasePlatform === "github" ? "GitHub" : "Gitee"} 暂无 Release 记录
                  </div>
                ) : (
                  <div className="divide-y divide-[var(--border-hairline)]">
                    {activeReleases.map((rel) => {
                      const isEditing = editingReleaseId === rel.id;
                      const isConfirmingDelete =
                        confirmDeleteReleaseId === rel.id;
                      const isDeleting = deletingReleaseId === rel.id;

                      return (
                        <div key={rel.id} className="p-4 space-y-2.5">
                          <div className="flex items-start justify-between gap-2">
                            <div className="min-w-0">
                              <div className="flex items-center gap-1.5 flex-wrap">
                                <span className="text-[13px] font-semibold font-mono text-[var(--text-primary)]">
                                  {rel.tagName}
                                </span>
                                {rel.name && rel.name !== rel.tagName && (
                                  <span className="text-[12px] text-[var(--text-secondary)] truncate">
                                    {rel.name}
                                  </span>
                                )}
                                {rel.prerelease && (
                                  <span className="dg-pill dg-pill-idle">
                                    预发布
                                  </span>
                                )}
                                {rel.draft && (
                                  <span className="dg-pill dg-pill-idle">
                                    草稿
                                  </span>
                                )}
                              </div>
                              <div className="mt-0.5 dg-label tabular-nums">
                                {formatShortDate(
                                  rel.publishedAt || rel.createdAt,
                                )}{" "}
                                · {rel.assets?.length || 0} 个附件
                              </div>
                            </div>

                            <div className="flex items-center gap-1 shrink-0">
                              {isConfirmingDelete ? (
                                <>
                                  <button
                                    type="button"
                                    disabled={isDeleting}
                                    onClick={() => void handleDeleteRelease(rel)}
                                    className="dg-btn dg-btn-danger-solid dg-btn-sm"
                                  >
                                    {isDeleting && (
                                      <Loader2 className="w-3 h-3 animate-spin" />
                                    )}
                                    确认删除
                                  </button>
                                  <button
                                    type="button"
                                    onClick={() =>
                                      setConfirmDeleteReleaseId(null)
                                    }
                                    className="dg-btn dg-btn-ghost dg-btn-sm"
                                  >
                                    取消
                                  </button>
                                </>
                              ) : (
                                <>
                                  <button
                                    type="button"
                                    onClick={() =>
                                      isEditing
                                        ? setEditingReleaseId(null)
                                        : beginEditRelease(rel)
                                    }
                                    className="dg-btn dg-btn-sm"
                                  >
                                    <Pencil className="w-3 h-3" />
                                    {isEditing ? "收起" : "编辑"}
                                  </button>
                                  <button
                                    type="button"
                                    onClick={() => {
                                      setConfirmDeleteReleaseId(rel.id);
                                      setEditingReleaseId(null);
                                    }}
                                    className="dg-btn dg-btn-ghost w-[28px] h-[28px] !p-0 rounded-lg hover:text-[var(--danger)] hover:bg-[var(--danger-soft)]"
                                    title="删除 Release"
                                  >
                                    <Trash2 className="w-3.5 h-3.5" />
                                  </button>
                                </>
                              )}
                            </div>
                          </div>

                          {isEditing ? (
                            <div className="p-3 rounded-xl bg-[var(--bg-subtle)] space-y-2.5">
                              <label className="block space-y-1">
                                <span className="dg-label">发行标题</span>
                                <input
                                  type="text"
                                  value={relName}
                                  onChange={(e) => setRelName(e.target.value)}
                                  className="dg-input w-full h-[30px]"
                                />
                              </label>

                              <label className="block space-y-1">
                                <span className="dg-label">
                                  发行说明（Markdown）
                                </span>
                                <textarea
                                  rows={6}
                                  value={relBody}
                                  onChange={(e) => setRelBody(e.target.value)}
                                  className="dg-input w-full font-mono text-[11.5px] resize-y select-text"
                                />
                              </label>

                              <div className="flex items-center justify-between gap-2">
                                <label className="inline-flex items-center gap-1.5 text-[11.5px] text-[var(--text-secondary)] cursor-pointer">
                                  <input
                                    type="checkbox"
                                    checked={relPrerelease}
                                    onChange={(e) =>
                                      setRelPrerelease(e.target.checked)
                                    }
                                    className="rounded"
                                  />
                                  <span>预发布版本（Pre-release）</span>
                                </label>

                                <div className="flex items-center gap-1.5">
                                  <button
                                    type="button"
                                    onClick={() => setEditingReleaseId(null)}
                                    className="dg-btn dg-btn-ghost dg-btn-sm"
                                  >
                                    取消
                                  </button>
                                  <button
                                    type="button"
                                    disabled={savingRelease}
                                    onClick={handleSaveRelease}
                                    className="dg-btn dg-btn-primary dg-btn-sm"
                                  >
                                    {savingRelease && (
                                      <Loader2 className="w-3 h-3 animate-spin" />
                                    )}
                                    保存
                                  </button>
                                </div>
                              </div>
                            </div>
                          ) : (
                            rel.body && (
                              <p className="text-[11.5px] text-[var(--text-secondary)] line-clamp-3 whitespace-pre-wrap break-words">
                                {rel.body}
                              </p>
                            )
                          )}
                        </div>
                      );
                    })}
                  </div>
                )}
              </div>
            </div>
          )}
        </div>
      </aside>
    </div>
  );
};

const DrawerTabButton: React.FC<{
  active: boolean;
  icon: React.ReactNode;
  label: string;
  onClick: () => void;
}> = ({ active, icon, label, onClick }) => (
  <button
    type="button"
    onClick={onClick}
    data-active={active}
    className="dg-segment-item w-full"
  >
    {icon}
    {label}
  </button>
);

const PlatformPill: React.FC<{
  active: boolean;
  disabled?: boolean;
  label: string;
  onClick: () => void;
}> = ({ active, disabled, label, onClick }) => (
  <button
    type="button"
    disabled={disabled}
    onClick={onClick}
    data-active={active}
    className="dg-segment-item"
  >
    {label}
  </button>
);

const MetaRow: React.FC<{ label: string; value: string; mono?: boolean }> = ({
  label,
  value,
  mono,
}) => (
  <div className="flex items-center justify-between gap-2">
    <dt className="text-[var(--text-tertiary)]">{label}</dt>
    <dd
      className={`truncate text-[var(--text-primary)] ${
        mono ? "font-mono tabular-nums" : "tabular-nums"
      }`}
    >
      {value}
    </dd>
  </div>
);
