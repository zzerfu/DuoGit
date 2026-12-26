import React, { useEffect, useRef } from "react";
import {
  Ban,
  CheckCircle2,
  ChevronDown,
  ChevronUp,
  Clock,
  ListChecks,
  Loader2,
  Pause,
  Play,
  RotateCcw,
  Square,
  Terminal,
  Trash2,
  XCircle,
} from "lucide-react";
import {
  LogEvent,
  QueueStateEvent,
  SyncTask,
  TaskState,
  TaskType,
} from "../../bindings/duogit/internal/domain/models";
import { formatSpeed } from "../utils/format";

export type DrawerTab = "logs" | "tasks";

interface LogDrawerProps {
  open: boolean;
  onToggleOpen: () => void;
  activeTab: DrawerTab;
  onTabChange: (tab: DrawerTab) => void;
  tasks: SyncTask[];
  logs: LogEvent[];
  queueState: QueueStateEvent;
  filterTaskId: string | null;
  onFilterTaskIdChange: (taskId: string | null) => void;
  onCancelTask: (taskId: string) => void;
  onRetryTask: (taskId: string) => void;
  onTogglePause: () => void;
  onClearLogs: () => void;
  onClearFinishedTasks: () => void;
}

const STAGE_LABELS: Record<string, string> = {
  init: "等待中",
  create_repo: "建仓 / 元数据",
  git_fetch: "拉取镜像",
  preflight: "50MB 预检",
  git_push: "推送至 Gitee",
  sync_release: "同步 Release",
  split_asset: "分卷压缩",
  upload_asset: "传输附件",
  done: "已完成",
  failed: "失败",
  cancelled: "已取消",
};

const TYPE_LABELS: Record<string, string> = {
  [TaskType.TaskTypeCode]: "代码",
  [TaskType.TaskTypeRelease]: "Release",
  [TaskType.TaskTypeFull]: "全量",
};

export const LogDrawer: React.FC<LogDrawerProps> = ({
  open,
  onToggleOpen,
  activeTab,
  onTabChange,
  tasks,
  logs,
  queueState,
  filterTaskId,
  onFilterTaskIdChange,
  onCancelTask,
  onRetryTask,
  onTogglePause,
  onClearLogs,
  onClearFinishedTasks,
}) => {
  const scrollRef = useRef<HTMLDivElement | null>(null);

  const runningTask = tasks.find((t) => t.state === TaskState.TaskRunning);
  const activeCount = tasks.filter(
    (t) =>
      t.state === TaskState.TaskRunning ||
      t.state === TaskState.TaskPending ||
      t.state === TaskState.TaskPaused,
  ).length;

  const visibleLogs = filterTaskId
    ? logs.filter((l) => l.taskId === filterTaskId)
    : logs;

  const latestLog = logs.length > 0 ? logs[logs.length - 1] : null;

  useEffect(() => {
    if (open && activeTab === "logs" && scrollRef.current) {
      scrollRef.current.scrollTop = scrollRef.current.scrollHeight;
    }
  }, [visibleLogs.length, open, activeTab]);

  return (
    <section
      className="mx-6 mb-4 shrink-0 dg-card flex flex-col overflow-hidden transition-[height] duration-150"
      style={{
        height: open ? 280 : 44,
      }}
    >
      {/* Floating card header bar */}
      <div
        className="h-[44px] px-4 flex items-center justify-between gap-3 shrink-0 cursor-pointer select-none"
        style={{
          borderBottom: open ? "1px solid var(--border-hairline)" : "none",
        }}
        onClick={onToggleOpen}
      >
        <div className="flex items-center gap-3 min-w-0">
          <div className="dg-segment" onClick={(e) => e.stopPropagation()}>
            <button
              className="dg-segment-item"
              data-active={open && activeTab === "tasks"}
              onClick={() => {
                onTabChange("tasks");
                if (!open) onToggleOpen();
              }}
            >
              <ListChecks className="w-3.5 h-3.5" />
              <span>任务</span>
              {tasks.length > 0 && (
                <span className="text-[10.5px] opacity-75 tabular-nums">
                  {tasks.length}
                </span>
              )}
            </button>
            <button
              className="dg-segment-item"
              data-active={open && activeTab === "logs"}
              onClick={() => {
                onTabChange("logs");
                if (!open) onToggleOpen();
              }}
            >
              <Terminal className="w-3.5 h-3.5" />
              <span>日志</span>
              {logs.length > 0 && (
                <span className="text-[10.5px] opacity-75 tabular-nums">
                  {logs.length}
                </span>
              )}
            </button>
          </div>

          {queueState.paused ? (
            <span className="inline-flex items-center gap-1.5 text-[11.5px] text-[var(--text-secondary)] shrink-0">
              <Pause className="w-3 h-3" />
              队列已暂停
            </span>
          ) : runningTask ? (
            <span className="inline-flex items-center gap-1.5 text-[12px] text-[var(--text-secondary)] truncate">
              <Loader2 className="w-3.5 h-3.5 animate-spin text-[var(--accent)] shrink-0" />
              <span className="font-semibold text-[var(--text-primary)] shrink-0">
                {runningTask.repoKey}
              </span>
              <span className="font-semibold tabular-nums shrink-0 text-[var(--text-primary)]">
                {Math.round(runningTask.progress || 0)}%
              </span>
              {runningTask.speedBps > 0 && (
                <span className="font-mono tabular-nums text-[var(--accent)] shrink-0">
                  {formatSpeed(runningTask.speedBps)}
                </span>
              )}
              <span className="truncate text-[var(--text-tertiary)]">
                {runningTask.message}
              </span>
            </span>
          ) : activeCount > 0 ? (
            <span className="inline-flex items-center gap-1.5 text-[12px] text-[var(--text-secondary)] shrink-0">
              <Loader2 className="w-3 h-3 animate-spin" />
              {activeCount} 个任务排队中
            </span>
          ) : (
            !open &&
            latestLog && (
              <span className="text-[11.5px] font-mono text-[var(--text-tertiary)] truncate">
                {latestLog.repoKey} · {latestLog.line}
              </span>
            )
          )}
        </div>

        <div
          className="flex items-center gap-1 shrink-0"
          onClick={(e) => e.stopPropagation()}
        >
          {(activeCount > 0 || queueState.paused) && (
            <button
              onClick={onTogglePause}
              className="dg-btn dg-btn-ghost dg-btn-sm"
              title={queueState.paused ? "恢复队列" : "暂停队列"}
            >
              {queueState.paused ? (
                <>
                  <Play className="w-3 h-3" />
                  恢复
                </>
              ) : (
                <>
                  <Pause className="w-3 h-3" />
                  暂停
                </>
              )}
            </button>
          )}

          {open && activeTab === "logs" && filterTaskId && (
            <button
              onClick={() => onFilterTaskIdChange(null)}
              className="dg-btn dg-btn-ghost dg-btn-sm"
            >
              显示全部日志
            </button>
          )}
          {open && activeTab === "logs" && logs.length > 0 && (
            <button
              onClick={onClearLogs}
              className="dg-btn dg-btn-ghost dg-btn-sm"
            >
              <Trash2 className="w-3 h-3" />
              清空
            </button>
          )}
          {open && activeTab === "tasks" && tasks.length > 0 && (
            <button
              onClick={onClearFinishedTasks}
              className="dg-btn dg-btn-ghost dg-btn-sm"
            >
              <Trash2 className="w-3 h-3" />
              清理已结束
            </button>
          )}
          <button
            onClick={onToggleOpen}
            className="dg-btn dg-btn-ghost w-[28px] h-[28px] !p-0 rounded-lg"
            title={open ? "收起面板" : "展开面板"}
          >
            {open ? (
              <ChevronDown className="w-4 h-4" />
            ) : (
              <ChevronUp className="w-4 h-4" />
            )}
          </button>
        </div>
      </div>

      {/* Console logs */}
      {open && activeTab === "logs" && (
        <div className="flex-1 min-h-0 p-3 flex">
          <div
            ref={scrollRef}
            className="flex-1 overflow-y-auto rounded-xl bg-[var(--bg-subtle)] px-3.5 py-2.5 font-mono text-[11px] leading-[1.65] select-text"
          >
            {visibleLogs.length === 0 ? (
              <div className="text-[var(--text-tertiary)] py-8 text-center font-sans text-[12px]">
                暂无日志输出
              </div>
            ) : (
              visibleLogs.map((entry, idx) => (
                <div
                  key={idx}
                  className="flex gap-2 whitespace-pre-wrap break-all"
                >
                  <span className="text-[var(--text-tertiary)] shrink-0 tabular-nums">
                    {formatClock(entry.timestamp)}
                  </span>
                  <span className="text-[var(--text-tertiary)] shrink-0">
                    {entry.source}
                  </span>
                  <span className="text-[var(--text-secondary)] shrink-0">
                    {entry.repoKey}
                  </span>
                  <span className={logLevelColor(entry.level)}>
                    {entry.line}
                  </span>
                </div>
              ))
            )}
          </div>
        </div>
      )}

      {/* Task rows */}
      {open && activeTab === "tasks" && (
        <div className="flex-1 overflow-y-auto divide-y divide-[var(--border-hairline)]">
          {tasks.length === 0 ? (
            <div className="text-[var(--text-tertiary)] py-10 text-center text-[12.5px]">
              暂无同步任务
            </div>
          ) : (
            tasks.map((task) => {
              const isActive =
                task.state === TaskState.TaskRunning ||
                task.state === TaskState.TaskPending ||
                task.state === TaskState.TaskPaused;
              const canRetry =
                task.state === TaskState.TaskFailed ||
                task.state === TaskState.TaskCancelled;
              const speedLabel = formatSpeed(task.speedBps);

              const barColor =
                task.state === TaskState.TaskFailed
                  ? "var(--danger)"
                  : task.state === TaskState.TaskCancelled ||
                      task.state === TaskState.TaskPaused
                    ? "var(--idle)"
                    : task.state === TaskState.TaskSucceeded
                      ? "var(--ok)"
                      : "var(--accent)";

              return (
                <div key={task.id} className="px-4 py-3 space-y-2">
                  <div className="flex items-center justify-between gap-3">
                    <div className="flex items-center gap-2 min-w-0">
                      <TaskStateIcon state={task.state} />
                      <span className="text-[13px] font-semibold truncate text-[var(--text-primary)]">
                        {task.repoKey}
                      </span>
                      <span className="text-[11.5px] text-[var(--text-tertiary)] shrink-0">
                        {TYPE_LABELS[task.type] || task.type} ·{" "}
                        {STAGE_LABELS[task.stage] || task.stage}
                      </span>
                      {task.retryCount > 0 && (
                        <span className="text-[11px] text-[var(--text-tertiary)] shrink-0">
                          #{task.retryCount}
                        </span>
                      )}
                    </div>

                    <div className="flex items-center gap-2 shrink-0">
                      {speedLabel && (
                        <span className="text-[11.5px] font-mono tabular-nums text-[var(--accent)]">
                          {speedLabel}
                        </span>
                      )}
                      <span className="text-[15px] font-bold tabular-nums text-[var(--text-primary)] w-11 text-right">
                        {Math.round(task.progress || 0)}%
                      </span>
                      <button
                        onClick={() => {
                          onFilterTaskIdChange(task.id);
                          onTabChange("logs");
                        }}
                        className="dg-btn dg-btn-ghost dg-btn-sm"
                      >
                        日志
                      </button>
                      {canRetry && (
                        <button
                          onClick={() => onRetryTask(task.id)}
                          className="dg-btn dg-btn-sm"
                        >
                          <RotateCcw className="w-3 h-3" />
                          重试
                        </button>
                      )}
                      {isActive && (
                        <button
                          onClick={() => onCancelTask(task.id)}
                          className="dg-btn dg-btn-sm dg-btn-danger"
                        >
                          <Square className="w-2.5 h-2.5 fill-current" />
                          取消
                        </button>
                      )}
                    </div>
                  </div>

                  {/* Progress track */}
                  <div className="dg-progress">
                    <span
                      style={{
                        width: `${Math.max(0, Math.min(100, task.progress || 0))}%`,
                        backgroundColor: barColor,
                      }}
                    />
                  </div>

                  <div className="text-[11.5px] text-[var(--text-secondary)] flex items-center justify-between gap-2">
                    <span className="truncate">{task.message}</span>
                    {task.currentItem && (
                      <span className="font-mono text-[11px] text-[var(--text-tertiary)] truncate shrink-0">
                        {task.currentItem}
                      </span>
                    )}
                  </div>

                  {task.skippedAssets && task.skippedAssets.length > 0 && (
                    <div className="text-[11.5px] text-[var(--text-secondary)]">
                      已跳过超限附件 ({task.skippedAssets.length})：
                      {task.skippedAssets.join("、")}
                    </div>
                  )}

                  {task.error && (
                    <div className="text-[11.5px] text-[var(--danger)] space-y-0.5 pt-0.5">
                      <div className="break-all font-mono">{task.error}</div>
                      {task.errorHint && (
                        <div className="text-[var(--text-secondary)]">
                          {task.errorHint}
                        </div>
                      )}
                    </div>
                  )}
                </div>
              );
            })
          )}
        </div>
      )}
    </section>
  );
};

const TaskStateIcon: React.FC<{ state: TaskState }> = ({ state }) => {
  switch (state) {
    case TaskState.TaskRunning:
      return (
        <Loader2 className="w-3.5 h-3.5 text-[var(--accent)] animate-spin shrink-0" />
      );
    case TaskState.TaskPending:
      return (
        <Clock className="w-3.5 h-3.5 text-[var(--text-tertiary)] shrink-0" />
      );
    case TaskState.TaskPaused:
      return (
        <Pause className="w-3.5 h-3.5 text-[var(--text-tertiary)] shrink-0" />
      );
    case TaskState.TaskSucceeded:
      return (
        <CheckCircle2 className="w-3.5 h-3.5 text-[var(--ok)] shrink-0" />
      );
    case TaskState.TaskFailed:
      return (
        <XCircle className="w-3.5 h-3.5 text-[var(--danger)] shrink-0" />
      );
    case TaskState.TaskCancelled:
    default:
      return <Ban className="w-3.5 h-3.5 text-[var(--idle)] shrink-0" />;
  }
};

function logLevelColor(level: string): string {
  switch (level) {
    case "error":
      return "text-[var(--danger)]";
    case "warn":
      return "text-[var(--text-primary)] font-medium";
    case "stderr":
      return "text-[var(--text-secondary)]";
    case "info":
      return "text-[var(--ok)]";
    default:
      return "text-[var(--text-primary)]";
  }
}

function formatClock(iso?: string): string {
  if (!iso) return "--:--:--";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "--:--:--";
  return d.toTimeString().slice(0, 8);
}
