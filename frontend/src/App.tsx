import { useCallback, useEffect, useMemo, useState } from "react";
import {
  AccountStatus,
  LogEvent,
  OversizedAssetPolicy,
  ProxyConfig,
  QueueStateEvent,
  RepoMapping,
  RepoPair,
  RepoVisibilityMode,
  SyncStatus,
  SyncTask,
  TaskProgressEvent,
  TaskState,
  ThemeMode,
} from "../bindings/duogit/internal/domain/models";
import {
  GetAccountOverview,
  GetAppConfig,
  TestConnection,
} from "../bindings/duogit/internal/service/accountservice";
import type {
  AccountOverviewDTO,
  RepoListResultDTO,
} from "../bindings/duogit/internal/service/models";
import {
  DeleteRepoMapping,
  ListRepos,
  RefreshRepoDetail,
  SaveRepoMapping,
  SetRepoExcluded,
} from "../bindings/duogit/internal/service/reposervice";
import {
  CancelTask,
  ClearFinishedTasks,
  GetQueueState,
  ListTasks,
  PauseQueue,
  ResumeQueue,
  RetryTask,
  SyncBatch,
  SyncRepo,
} from "../bindings/duogit/internal/service/syncservice";
import { FilterValue, Sidebar } from "./components/Sidebar";
import { RepoTable } from "./components/RepoTable";
import { RepoDetailDrawer } from "./components/RepoDetailDrawer";
import { SettingsModal } from "./components/SettingsModal";
import { DrawerTab, LogDrawer } from "./components/LogDrawer";
import {
  useLogEvent,
  useQueueStateEvent,
  useRepoUpdatedEvent,
  useTaskUpdatedEvent,
} from "./hooks/useWailsEvents";
import {
  computeOverviewStats,
  extractErrorMessage,
  STATUS_META,
} from "./utils/format";
import {
  applyThemeMode,
  loadCachedThemeMode,
  normalizeThemeMode,
  subscribeSystemTheme,
} from "./utils/theme";

const MAX_LOG_LINES = 2000;

function App() {
  const [pairs, setPairs] = useState<RepoPair[]>([]);
  const [githubAccount, setGithubAccount] = useState<AccountStatus | null>(
    null,
  );
  const [giteeAccount, setGiteeAccount] = useState<AccountStatus | null>(null);
  const [verifyingGithub, setVerifyingGithub] = useState(false);
  const [verifyingGitee, setVerifyingGitee] = useState(false);
  const [githubProxy, setGithubProxy] = useState<ProxyConfig | null>(null);
  const [giteeProxy, setGiteeProxy] = useState<ProxyConfig | null>(null);
  const [githubReady, setGithubReady] = useState(false);
  const [giteeReady, setGiteeReady] = useState(false);
  const [defaultOversizedPolicy, setDefaultOversizedPolicy] =
    useState<OversizedAssetPolicy>(OversizedAssetPolicy.OversizedPolicySplit);
  const [newRepoVisibility, setNewRepoVisibility] =
    useState<RepoVisibilityMode>(RepoVisibilityMode.RepoVisibilityPrivate);
  const [themeMode, setThemeMode] = useState<ThemeMode>(() =>
    loadCachedThemeMode(),
  );

  useEffect(() => {
    applyThemeMode(themeMode);
    return subscribeSystemTheme(themeMode);
  }, [themeMode]);

  const [filter, setFilter] = useState<FilterValue>("all");
  const [search, setSearch] = useState("");
  const [selectedKeys, setSelectedKeys] = useState<Set<string>>(new Set());
  const [activeRepoKey, setActiveRepoKey] = useState<string | null>(null);

  const [loading, setLoading] = useState(false);
  const [detailSyncing, setDetailSyncing] = useState(false);
  const [warningMessage, setWarningMessage] = useState<string | undefined>();
  const [errorMessage, setErrorMessage] = useState<string | undefined>();
  const [settingsOpen, setSettingsOpen] = useState(false);

  // Task queue & log drawer state
  const [tasks, setTasks] = useState<SyncTask[]>([]);
  const [logs, setLogs] = useState<LogEvent[]>([]);
  const [queueState, setQueueState] = useState<QueueStateEvent>(
    new QueueStateEvent({ paused: false, runningCount: 0, pendingCount: 0 }),
  );
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [drawerTab, setDrawerTab] = useState<DrawerTab>("tasks");
  const [filterTaskId, setFilterTaskId] = useState<string | null>(null);

  // Native macOS keyboard shortcuts: Cmd+, opens preferences, Esc dismisses top overlay.
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key === ",") {
        e.preventDefault();
        setSettingsOpen(true);
        return;
      }
      if (e.key === "Escape") {
        if (settingsOpen) {
          e.preventDefault();
          setSettingsOpen(false);
        } else if (activeRepoKey) {
          e.preventDefault();
          setActiveRepoKey(null);
        }
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [settingsOpen, activeRepoKey]);

  const loadOverview = useCallback(async () => {
    try {
      const [ov, cfg] = await Promise.all([
        GetAccountOverview(),
        GetAppConfig(),
      ]);
      setGithubAccount(ov.github);
      setGiteeAccount(ov.gitee);
      setGithubProxy(ov.githubProxy);
      setGiteeProxy(ov.giteeProxy);
      setGithubReady(ov.github.configured);
      setGiteeReady(ov.gitee.configured);
      setDefaultOversizedPolicy(
        cfg.oversizedAssetPolicy === OversizedAssetPolicy.OversizedPolicySkip ||
          (!cfg.oversizedAssetPolicy && cfg.skipOversizedAssets)
          ? OversizedAssetPolicy.OversizedPolicySkip
          : OversizedAssetPolicy.OversizedPolicySplit,
      );
      setNewRepoVisibility(
        cfg.newRepoVisibility || RepoVisibilityMode.RepoVisibilityPrivate,
      );
      setThemeMode(normalizeThemeMode(cfg.themeMode));
      return ov;
    } catch (err) {
      setErrorMessage(extractErrorMessage(err));
      return null;
    }
  }, []);

  const verifyConfiguredAccounts = useCallback(
    (ov: AccountOverviewDTO | null) => {
      if (!ov) return;
      if (ov.github.configured && !ov.github.connected) {
        setVerifyingGithub(true);
        void TestConnection("github")
          .then((st) => setGithubAccount(st))
          .catch(() => {})
          .finally(() => setVerifyingGithub(false));
      }
      if (ov.gitee.configured && !ov.gitee.connected) {
        setVerifyingGitee(true);
        void TestConnection("gitee")
          .then((st) => setGiteeAccount(st))
          .catch(() => {})
          .finally(() => setVerifyingGitee(false));
      }
    },
    [],
  );

  const refreshRepos = useCallback(async () => {
    setLoading(true);
    setErrorMessage(undefined);
    try {
      const res = await ListRepos();
      setPairs(res.pairs || []);
      setGithubReady(res.githubReady);
      setGiteeReady(res.giteeReady);
      setWarningMessage(res.warningMessage || undefined);
      setDetailSyncing(Boolean(res.detailSyncing));
    } catch (err) {
      setErrorMessage(extractErrorMessage(err));
      setDetailSyncing(false);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void (async () => {
      const ov = await loadOverview();
      verifyConfiguredAccounts(ov);
      const [existingTasks, qState] = await Promise.all([
        ListTasks().catch(() => []),
        GetQueueState().catch(() => null),
      ]);
      if (existingTasks.length > 0) setTasks(existingTasks);
      if (qState) setQueueState(qState);
      if (ov?.github.configured) {
        await refreshRepos();
      }
    })();
  }, [loadOverview, verifyConfiguredAccounts, refreshRepos]);

  // Stream Stage B enrichment updates from Go into the table in real time.
  const handleRepoUpdated = useCallback((updated: RepoPair) => {
    setPairs((prev) => {
      const next = prev.map((p) => (p.key === updated.key ? updated : p));
      if (next.every((p) => p.detailLoaded)) {
        setDetailSyncing(false);
      }
      return next;
    });
  }, []);

  const handleTaskUpdated = useCallback((ev: TaskProgressEvent) => {
    const incoming = ev.task;
    if (!incoming?.id) return;
    setTasks((prev) => {
      const idx = prev.findIndex((t) => t.id === incoming.id);
      if (idx === -1) return [incoming, ...prev];
      const next = [...prev];
      next[idx] = incoming;
      return next;
    });
  }, []);

  const handleLog = useCallback((entry: LogEvent) => {
    setLogs((prev) => {
      if (prev.length >= MAX_LOG_LINES) {
        return [...prev.slice(prev.length - MAX_LOG_LINES + 1), entry];
      }
      return [...prev, entry];
    });
  }, []);

  const handleQueueState = useCallback((st: QueueStateEvent) => {
    setQueueState(st);
  }, []);

  useRepoUpdatedEvent(handleRepoUpdated);
  useTaskUpdatedEvent(handleTaskUpdated);
  useLogEvent(handleLog);
  useQueueStateEvent(handleQueueState);

  const activeRepoKeys = useMemo(() => {
    const set = new Set<string>();
    for (const t of tasks) {
      if (
        t.state === TaskState.TaskPending ||
        t.state === TaskState.TaskRunning ||
        t.state === TaskState.TaskPaused
      ) {
        set.add(t.repoKey);
      }
    }
    return set;
  }, [tasks]);

  // Prune any excluded repos out of selection immediately.
  useEffect(() => {
    const excludedSet = new Set(
      pairs.filter((p) => p.excluded).map((p) => p.key),
    );
    if (excludedSet.size === 0) return;
    setSelectedKeys((prev) => {
      let changed = false;
      const next = new Set<string>();
      for (const k of prev) {
        if (excludedSet.has(k)) {
          changed = true;
        } else {
          next.add(k);
        }
      }
      return changed ? next : prev;
    });
  }, [pairs]);

  const excludedCount = useMemo(
    () => pairs.filter((p) => p.excluded).length,
    [pairs],
  );

  const overviewStats = useMemo(() => computeOverviewStats(pairs), [pairs]);

  const counts = useMemo(() => {
    const out: Record<string, number> = {
      [SyncStatus.StatusGitHubOnly]: 0,
      [SyncStatus.StatusCodeBehind]: 0,
      [SyncStatus.StatusMissingRelease]: 0,
      [SyncStatus.StatusRiskExceeded]: 0,
      [SyncStatus.StatusSynced]: 0,
    };
    for (const p of pairs) {
      if (p.excluded) continue;
      const labels =
        p.statuses && p.statuses.length > 0 ? p.statuses : [p.status];
      for (const st of labels) {
        if (st in out) {
          out[st] += 1;
        }
      }
    }
    return out;
  }, [pairs]);

  const filteredPairs = useMemo(() => {
    const q = search.trim().toLowerCase();
    return pairs.filter((p) => {
      if (filter === "excluded") {
        if (!p.excluded) return false;
      } else if (filter !== "all") {
        if (p.excluded) return false;
        const labels =
          p.statuses && p.statuses.length > 0 ? p.statuses : [p.status];
        if (!labels.includes(filter)) return false;
      }
      if (q) {
        const hay = [
          p.key,
          p.github?.description || "",
          p.gitee?.fullName || "",
          p.mapping?.giteePath || "",
        ]
          .join(" ")
          .toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });
  }, [pairs, filter, search]);

  const activePair = useMemo(
    () =>
      activeRepoKey ? pairs.find((p) => p.key === activeRepoKey) || null : null,
    [pairs, activeRepoKey],
  );

  const viewTitle =
    filter === "all"
      ? "全部仓库"
      : filter === "excluded"
        ? "已排除仓库"
        : STATUS_META[filter]?.label || "仓库";

  const handleToggleSelect = (key: string) => {
    const target = pairs.find((p) => p.key === key);
    if (target?.excluded) return;
    setSelectedKeys((prev) => {
      const next = new Set(prev);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      return next;
    });
  };

  const handleToggleSelectAll = () => {
    const selectable = filteredPairs.filter((p) => !p.excluded);
    if (selectable.length === 0) return;
    setSelectedKeys((prev) => {
      const allSelected = selectable.every((p) => prev.has(p.key));
      if (allSelected) {
        const next = new Set(prev);
        for (const p of selectable) next.delete(p.key);
        return next;
      }
      const next = new Set(prev);
      for (const p of selectable) next.add(p.key);
      return next;
    });
  };

  const handleSyncRepo = async (
    repoKey: string,
    taskType: "full" | "code" | "release",
    oversizedPolicy: OversizedAssetPolicy,
  ) => {
    const target = pairs.find((p) => p.key === repoKey);
    if (target?.excluded) {
      setErrorMessage(`仓库 ${repoKey} 已被排除，无法同步`);
      return;
    }
    setErrorMessage(undefined);
    try {
      const task = await SyncRepo(repoKey, taskType, oversizedPolicy);
      setDrawerOpen(true);
      setDrawerTab("tasks");
      setFilterTaskId(task.id);
    } catch (err) {
      setErrorMessage(extractErrorMessage(err));
    }
  };

  const handleSyncBatch = async (repoKeys: string[]) => {
    const excludedSet = new Set(
      pairs.filter((p) => p.excluded).map((p) => p.key),
    );
    const eligible = repoKeys.filter((k) => !excludedSet.has(k));
    if (eligible.length === 0) return;
    setErrorMessage(undefined);
    try {
      await SyncBatch(eligible, "full", defaultOversizedPolicy);
      setSelectedKeys(new Set());
      setDrawerOpen(true);
      setDrawerTab("tasks");
      setFilterTaskId(null);
    } catch (err) {
      setErrorMessage(extractErrorMessage(err));
    }
  };

  const handleCancelTask = async (taskId: string) => {
    try {
      await CancelTask(taskId);
    } catch (err) {
      setErrorMessage(extractErrorMessage(err));
    }
  };

  const handleRetryTask = async (taskId: string) => {
    setErrorMessage(undefined);
    try {
      const updated = await RetryTask(taskId);
      setTasks((prev) => {
        const idx = prev.findIndex((t) => t.id === updated.id);
        if (idx === -1) return [updated, ...prev];
        const next = [...prev];
        next[idx] = updated;
        return next;
      });
      setDrawerOpen(true);
      setDrawerTab("tasks");
    } catch (err) {
      setErrorMessage(extractErrorMessage(err));
    }
  };

  const handleTogglePause = async () => {
    try {
      const st = queueState.paused ? await ResumeQueue() : await PauseQueue();
      setQueueState(st);
    } catch (err) {
      setErrorMessage(extractErrorMessage(err));
    }
  };

  const handleClearFinishedTasks = async () => {
    try {
      const remaining = await ClearFinishedTasks();
      setTasks(remaining || []);
    } catch (err) {
      setErrorMessage(extractErrorMessage(err));
    }
  };

  const handleRefreshDetail = async (repoKey: string) => {
    const updated = await RefreshRepoDetail(repoKey);
    handleRepoUpdated(updated);
  };

  const handleSaveMapping = async (mapping: RepoMapping) => {
    const res = await SaveRepoMapping(mapping);
    setPairs(res.pairs || []);
    setDetailSyncing(Boolean(res.detailSyncing));
  };

  const handleDeleteMapping = async (githubFullName: string) => {
    const res = await DeleteRepoMapping(githubFullName);
    setPairs(res.pairs || []);
    setDetailSyncing(Boolean(res.detailSyncing));
  };

  const handleToggleExcluded = async (repoKey: string, excluded: boolean) => {
    const updated = await SetRepoExcluded(repoKey, excluded);
    handleRepoUpdated(updated);
    if (excluded) {
      setSelectedKeys((prev) => {
        if (!prev.has(repoKey)) return prev;
        const next = new Set(prev);
        next.delete(repoKey);
        return next;
      });
    }
  };

  const handleRepoListReplaced = useCallback(
    (res: RepoListResultDTO, nextActiveKey?: string | null) => {
      setPairs(res.pairs || []);
      setGithubReady(res.githubReady);
      setGiteeReady(res.giteeReady);
      setWarningMessage(res.warningMessage || undefined);
      setDetailSyncing(Boolean(res.detailSyncing));
      if (nextActiveKey !== undefined) {
        setActiveRepoKey(nextActiveKey);
      }
    },
    [],
  );

  const handleSettingsUpdated = () => {
    void (async () => {
      const ov = await loadOverview();
      verifyConfiguredAccounts(ov);
      if (ov?.github.configured) {
        await refreshRepos();
      } else {
        setPairs([]);
      }
    })();
  };

  return (
    <div className="h-screen w-screen flex overflow-hidden bg-[var(--bg-app)]">
      <Sidebar
        activeFilter={filter}
        onFilterChange={setFilter}
        totalCount={pairs.length}
        excludedCount={excludedCount}
        counts={counts}
        githubAccount={githubAccount}
        giteeAccount={giteeAccount}
        verifyingGithub={verifyingGithub}
        verifyingGitee={verifyingGitee}
        githubProxy={githubProxy}
        giteeProxy={giteeProxy}
        onOpenSettings={() => setSettingsOpen(true)}
      />

      <div className="flex-1 flex flex-col min-w-0 min-h-0 overflow-hidden">
        <div className="flex-1 flex min-h-0 overflow-hidden">
          <RepoTable
            viewTitle={viewTitle}
            pairs={filteredPairs}
            totalPairs={pairs.length}
            stats={overviewStats}
            activeRepoKey={activeRepoKey}
            search={search}
            onSearchChange={setSearch}
            loading={loading}
            detailSyncing={detailSyncing}
            githubReady={githubReady}
            giteeReady={giteeReady}
            activeRepoKeys={activeRepoKeys}
            warningMessage={warningMessage}
            errorMessage={errorMessage}
            selectedKeys={selectedKeys}
            onToggleSelect={handleToggleSelect}
            onToggleSelectAll={handleToggleSelectAll}
            onClearSelection={() => setSelectedKeys(new Set())}
            onRefresh={() => void refreshRepos()}
            onSyncSingle={(k) =>
              void handleSyncRepo(k, "full", defaultOversizedPolicy)
            }
            onSyncBatch={(keys) => void handleSyncBatch(keys)}
            onSelectRepo={(p) => setActiveRepoKey(p.key)}
            onOpenSettings={() => setSettingsOpen(true)}
          />
        </div>

        <LogDrawer
          open={drawerOpen}
          onToggleOpen={() => setDrawerOpen((v) => !v)}
          activeTab={drawerTab}
          onTabChange={setDrawerTab}
          tasks={tasks}
          logs={logs}
          queueState={queueState}
          filterTaskId={filterTaskId}
          onFilterTaskIdChange={setFilterTaskId}
          onCancelTask={(id) => void handleCancelTask(id)}
          onRetryTask={(id) => void handleRetryTask(id)}
          onTogglePause={() => void handleTogglePause()}
          onClearLogs={() => setLogs([])}
          onClearFinishedTasks={() => void handleClearFinishedTasks()}
        />
      </div>

      {/* Overlay repository detail drawer (takes zero layout space) */}
      <RepoDetailDrawer
        pair={activePair}
        giteeReady={giteeReady}
        syncing={activePair ? activeRepoKeys.has(activePair.key) : false}
        defaultOversizedPolicy={defaultOversizedPolicy}
        newRepoVisibility={newRepoVisibility}
        onClose={() => setActiveRepoKey(null)}
        onRefreshDetail={handleRefreshDetail}
        onSyncRepo={(k, type, policy) => void handleSyncRepo(k, type, policy)}
        onSaveMapping={handleSaveMapping}
        onDeleteMapping={handleDeleteMapping}
        onToggleExcluded={handleToggleExcluded}
        onRepoListReplaced={handleRepoListReplaced}
      />

      <SettingsModal
        open={settingsOpen}
        availableRepos={pairs.map((p) => p.key)}
        themeMode={themeMode}
        onThemeModeChange={setThemeMode}
        onClose={() => setSettingsOpen(false)}
        onUpdated={handleSettingsUpdated}
      />
    </div>
  );
}

export default App;
