import { useCallback, useEffect, useMemo, useState } from "react";
import {
  AccountStatus,
  LogEvent,
  ProxyConfig,
  QueueStateEvent,
  RepoMapping,
  RepoPair,
  SyncStatus,
  SyncTask,
  TaskProgressEvent,
  TaskState,
} from "../bindings/duogit/internal/domain/models";
import {
  GetAccountOverview,
  GetAppConfig,
  TestConnection,
} from "../bindings/duogit/internal/service/accountservice";
import type { AccountOverviewDTO } from "../bindings/duogit/internal/service/models";
import {
  DeleteRepoMapping,
  ListRepos,
  RefreshRepoDetail,
  SaveRepoMapping,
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
import { extractErrorMessage } from "./utils/format";

const MAX_LOG_LINES = 2000;

function App() {
  const [pairs, setPairs] = useState<RepoPair[]>([]);
  const [githubAccount, setGithubAccount] = useState<AccountStatus | null>(null);
  const [giteeAccount, setGiteeAccount] = useState<AccountStatus | null>(null);
  const [verifyingGithub, setVerifyingGithub] = useState(false);
  const [verifyingGitee, setVerifyingGitee] = useState(false);
  const [githubProxy, setGithubProxy] = useState<ProxyConfig | null>(null);
  const [githubReady, setGithubReady] = useState(false);
  const [giteeReady, setGiteeReady] = useState(false);
  const [defaultSkipOversized, setDefaultSkipOversized] = useState(false);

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
  const [drawerTab, setDrawerTab] = useState<DrawerTab>("logs");
  const [filterTaskId, setFilterTaskId] = useState<string | null>(null);

  const loadOverview = useCallback(async () => {
    try {
      const [ov, cfg] = await Promise.all([GetAccountOverview(), GetAppConfig()]);
      setGithubAccount(ov.github);
      setGiteeAccount(ov.gitee);
      setGithubProxy(ov.githubProxy);
      setGithubReady(ov.github.configured);
      setGiteeReady(ov.gitee.configured);
      setDefaultSkipOversized(Boolean(cfg.skipOversizedAssets));
      return ov;
    } catch (err) {
      setErrorMessage(extractErrorMessage(err));
      return null;
    }
  }, []);

  const verifyConfiguredAccounts = useCallback((ov: AccountOverviewDTO | null) => {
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
  }, []);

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

  const counts = useMemo(() => {
    const out: Record<string, number> = {
      [SyncStatus.StatusGitHubOnly]: 0,
      [SyncStatus.StatusCodeBehind]: 0,
      [SyncStatus.StatusMissingRelease]: 0,
      [SyncStatus.StatusRiskExceeded]: 0,
      [SyncStatus.StatusSynced]: 0,
    };
    for (const p of pairs) {
      const labels = p.statuses && p.statuses.length > 0 ? p.statuses : [p.status];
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
      if (filter !== "all") {
        const labels = p.statuses && p.statuses.length > 0 ? p.statuses : [p.status];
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
    () => (activeRepoKey ? pairs.find((p) => p.key === activeRepoKey) || null : null),
    [pairs, activeRepoKey],
  );

  const handleToggleSelect = (key: string) => {
    setSelectedKeys((prev) => {
      const next = new Set(prev);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      return next;
    });
  };

  const handleToggleSelectAll = () => {
    setSelectedKeys((prev) => {
      const allSelected =
        filteredPairs.length > 0 && filteredPairs.every((p) => prev.has(p.key));
      if (allSelected) {
        const next = new Set(prev);
        for (const p of filteredPairs) next.delete(p.key);
        return next;
      }
      const next = new Set(prev);
      for (const p of filteredPairs) next.add(p.key);
      return next;
    });
  };

  const handleSyncRepo = async (
    repoKey: string,
    taskType: "full" | "code" | "release",
    skipOversized: boolean,
  ) => {
    setErrorMessage(undefined);
    try {
      const task = await SyncRepo(repoKey, taskType, skipOversized);
      setDrawerOpen(true);
      setDrawerTab("tasks");
      setFilterTaskId(task.id);
    } catch (err) {
      setErrorMessage(extractErrorMessage(err));
    }
  };

  const handleSyncBatch = async (repoKeys: string[]) => {
    if (repoKeys.length === 0) return;
    setErrorMessage(undefined);
    try {
      await SyncBatch(repoKeys, "full", defaultSkipOversized);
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
    <div className="h-screen w-screen flex overflow-hidden">
      <Sidebar
        activeFilter={filter}
        onFilterChange={setFilter}
        totalCount={pairs.length}
        counts={counts}
        githubAccount={githubAccount}
        giteeAccount={giteeAccount}
        verifyingGithub={verifyingGithub}
        verifyingGitee={verifyingGitee}
        githubProxy={githubProxy}
        onOpenSettings={() => setSettingsOpen(true)}
      />

      <div className="flex-1 flex flex-col min-w-0 overflow-hidden">
        <div className="flex-1 flex min-h-0 overflow-hidden">
          <RepoTable
            pairs={filteredPairs}
            totalPairs={pairs.length}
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
            onRefresh={() => void refreshRepos()}
            onSyncSingle={(k) => void handleSyncRepo(k, "full", defaultSkipOversized)}
            onSyncBatch={(keys) => void handleSyncBatch(keys)}
            onSelectRepo={(p) => setActiveRepoKey(p.key)}
            onOpenSettings={() => setSettingsOpen(true)}
          />

          {activePair && (
            <RepoDetailDrawer
              pair={activePair}
              giteeReady={giteeReady}
              syncing={activeRepoKeys.has(activePair.key)}
              defaultSkipOversized={defaultSkipOversized}
              onClose={() => setActiveRepoKey(null)}
              onRefreshDetail={handleRefreshDetail}
              onSyncRepo={(k, type, skip) => void handleSyncRepo(k, type, skip)}
              onSaveMapping={handleSaveMapping}
              onDeleteMapping={handleDeleteMapping}
            />
          )}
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

      <SettingsModal
        open={settingsOpen}
        onClose={() => setSettingsOpen(false)}
        onUpdated={handleSettingsUpdated}
      />
    </div>
  );
}

export default App;
