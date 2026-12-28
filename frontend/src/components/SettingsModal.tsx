import React, { useEffect, useState } from "react";
import {
  Ban,
  Check,
  CheckCircle2,
  Globe,
  KeyRound,
  Loader2,
  Monitor,
  Moon,
  Palette,
  Plus,
  SlidersHorizontal,
  Sun,
  X,
  XCircle,
} from "lucide-react";
import {
  AccountStatus,
  AppConfig,
  GitTransport,
  OversizedAssetPolicy,
  ProxyConfig,
  ProxyMode,
  RepoVisibilityMode,
  ThemeMode,
} from "../../bindings/duogit/internal/domain/models";
import {
  ClearToken,
  GetAccountOverview,
  GetAppConfig,
  SaveAppConfig,
  SaveGiteeProxyConfig,
  SaveGiteeToken,
  SaveGitHubToken,
  SaveProxyConfig,
  SaveThemeMode,
  TestConnection,
} from "../../bindings/duogit/internal/service/accountservice";
import { extractErrorMessage } from "../utils/format";
import {
  normalizeThemeMode,
  resolveEffectiveTheme,
} from "../utils/theme";

type SettingsTab = "accounts" | "network" | "sync" | "appearance";

interface SettingsModalProps {
  open: boolean;
  availableRepos: string[];
  themeMode: ThemeMode;
  onThemeModeChange: (mode: ThemeMode) => void;
  onClose: () => void;
  onUpdated: () => void;
}

const isMac =
  typeof navigator !== "undefined" &&
  /Mac/i.test(navigator.platform || navigator.userAgent);

export const SettingsModal: React.FC<SettingsModalProps> = ({
  open,
  availableRepos,
  themeMode,
  onThemeModeChange,
  onClose,
  onUpdated,
}) => {
  const [tab, setTab] = useState<SettingsTab>("accounts");
  const [ghToken, setGhToken] = useState("");
  const [gtToken, setGtToken] = useState("");
  const [ghStatus, setGhStatus] = useState<AccountStatus | null>(null);
  const [gtStatus, setGtStatus] = useState<AccountStatus | null>(null);
  const [config, setConfig] = useState<AppConfig | null>(null);
  const [excludeInput, setExcludeInput] = useState("");
  const [busy, setBusy] = useState<string>("");
  const [feedback, setFeedback] = useState<{
    type: "ok" | "err";
    text: string;
  } | null>(null);

  useEffect(() => {
    if (!open) return;
    setFeedback(null);
    setExcludeInput("");
    void (async () => {
      try {
        const [ov, cfg] = await Promise.all([
          GetAccountOverview(),
          GetAppConfig(),
        ]);
        setGhStatus(ov.github);
        setGtStatus(ov.gitee);
        setConfig(cfg);
      } catch (err) {
        setFeedback({ type: "err", text: extractErrorMessage(err) });
      }
    })();
  }, [open]);

  if (!open) return null;

  const updateGitHubProxy = (patch: Partial<ProxyConfig>) => {
    if (!config) return;
    setConfig(
      new AppConfig({
        ...config,
        githubProxy: new ProxyConfig({ ...config.githubProxy, ...patch }),
      }),
    );
  };

  const updateGiteeProxy = (patch: Partial<ProxyConfig>) => {
    if (!config) return;
    setConfig(
      new AppConfig({
        ...config,
        giteeProxy: new ProxyConfig({ ...config.giteeProxy, ...patch }),
      }),
    );
  };

  const excludedRepos = config?.excludedRepos || [];
  const excludedLower = new Set(excludedRepos.map((r) => r.toLowerCase()));
  const selectableRepos = availableRepos.filter(
    (repo) => !excludedLower.has(repo.toLowerCase()),
  );

  const addExcludedRepo = (raw: string) => {
    if (!config) return;
    const trimmed = raw.trim();
    if (!trimmed) return;
    if (excludedLower.has(trimmed.toLowerCase())) {
      setExcludeInput("");
      return;
    }
    setConfig(
      new AppConfig({
        ...config,
        excludedRepos: [...excludedRepos, trimmed],
      }),
    );
    setExcludeInput("");
  };

  const removeExcludedRepo = (target: string) => {
    if (!config) return;
    setConfig(
      new AppConfig({
        ...config,
        excludedRepos: excludedRepos.filter(
          (item) => item.toLowerCase() !== target.toLowerCase(),
        ),
      }),
    );
  };

  const handleSaveProxy = async () => {
    if (!config) return;
    setBusy("proxy");
    setFeedback(null);
    try {
      await SaveProxyConfig(config.githubProxy);
      await SaveGiteeProxyConfig(config.giteeProxy);
      setFeedback({ type: "ok", text: "GitHub 与 Gitee 代理配置已应用" });
      onUpdated();
    } catch (err) {
      setFeedback({ type: "err", text: extractErrorMessage(err) });
    } finally {
      setBusy("");
    }
  };

  const handleSaveGH = async () => {
    if (!ghToken.trim()) return;
    setBusy("gh-save");
    setFeedback(null);
    try {
      if (config) {
        await SaveProxyConfig(config.githubProxy);
      }
      const st = await SaveGitHubToken(ghToken.trim());
      setGhStatus(st);
      setGhToken("");
      setFeedback({
        type: st.connected ? "ok" : "err",
        text: st.connected
          ? `GitHub 已连接（@${st.username}）`
          : st.errorHint || st.error || "GitHub 校验失败",
      });
      onUpdated();
    } catch (err) {
      setFeedback({ type: "err", text: extractErrorMessage(err) });
    } finally {
      setBusy("");
    }
  };

  const handleSaveGT = async () => {
    if (!gtToken.trim()) return;
    setBusy("gt-save");
    setFeedback(null);
    try {
      if (config) {
        await SaveGiteeProxyConfig(config.giteeProxy);
      }
      const st = await SaveGiteeToken(gtToken.trim());
      setGtStatus(st);
      setGtToken("");
      setFeedback({
        type: st.connected ? "ok" : "err",
        text: st.connected
          ? `Gitee 已连接（@${st.username}）`
          : st.errorHint || st.error || "Gitee 校验失败",
      });
      onUpdated();
    } catch (err) {
      setFeedback({ type: "err", text: extractErrorMessage(err) });
    } finally {
      setBusy("");
    }
  };

  const handleTest = async (platform: "github" | "gitee") => {
    setBusy(`${platform}-test`);
    setFeedback(null);
    try {
      const st = await TestConnection(platform);
      if (platform === "github") setGhStatus(st);
      else setGtStatus(st);
      setFeedback({
        type: st.connected ? "ok" : "err",
        text: st.connected
          ? `${platform === "github" ? "GitHub" : "Gitee"} 连接正常（${st.latencyMs ?? 0}ms）`
          : st.errorHint || st.error || "连接失败",
      });
      onUpdated();
    } catch (err) {
      setFeedback({ type: "err", text: extractErrorMessage(err) });
    } finally {
      setBusy("");
    }
  };

  const handleClear = async (platform: "github" | "gitee") => {
    setBusy(`${platform}-clear`);
    setFeedback(null);
    try {
      await ClearToken(platform);
      if (platform === "github") {
        setGhStatus(
          new AccountStatus({ platform: "github" as any, configured: false }),
        );
      } else {
        setGtStatus(
          new AccountStatus({ platform: "gitee" as any, configured: false }),
        );
      }
      setFeedback({ type: "ok", text: `已清除 ${platform} 凭证` });
      onUpdated();
    } catch (err) {
      setFeedback({ type: "err", text: extractErrorMessage(err) });
    } finally {
      setBusy("");
    }
  };

  const handleSaveGeneral = async () => {
    if (!config) return;
    setBusy("general");
    setFeedback(null);
    try {
      const saved = await SaveAppConfig(config);
      setConfig(saved);
      setFeedback({ type: "ok", text: "同步设置已保存" });
      onUpdated();
    } catch (err) {
      setFeedback({ type: "err", text: extractErrorMessage(err) });
    } finally {
      setBusy("");
    }
  };

  const handleSelectTheme = async (nextMode: ThemeMode) => {
    const normalized = normalizeThemeMode(nextMode);
    const prevMode = themeMode;
    onThemeModeChange(normalized);
    if (config) {
      setConfig(new AppConfig({ ...config, themeMode: normalized }));
    }
    setFeedback(null);
    try {
      const saved = await SaveThemeMode(normalized);
      const finalMode = normalizeThemeMode(saved);
      onThemeModeChange(finalMode);
      setConfig((prev) =>
        prev ? new AppConfig({ ...prev, themeMode: finalMode }) : prev,
      );
      const label =
        finalMode === ThemeMode.ThemeLight
          ? "日间模式"
          : finalMode === ThemeMode.ThemeDark
            ? "夜间模式"
            : "跟随系统";
      setFeedback({ type: "ok", text: `已切换为${label}` });
    } catch (err) {
      onThemeModeChange(prevMode);
      setConfig((prev) =>
        prev ? new AppConfig({ ...prev, themeMode: prevMode }) : prev,
      );
      setFeedback({ type: "err", text: extractErrorMessage(err) });
    }
  };

  const effectiveTheme = resolveEffectiveTheme(themeMode);

  const visibilityValue =
    config?.newRepoVisibility ||
    (config?.createPrivateRepo === false
      ? RepoVisibilityMode.RepoVisibilityPublic
      : RepoVisibilityMode.RepoVisibilityPrivate);

  const oversizedPolicyValue =
    config?.oversizedAssetPolicy === OversizedAssetPolicy.OversizedPolicySkip ||
    (!config?.oversizedAssetPolicy && config?.skipOversizedAssets)
      ? OversizedAssetPolicy.OversizedPolicySkip
      : OversizedAssetPolicy.OversizedPolicySplit;

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center p-4 wails-nodrag"
      role="dialog"
      aria-modal="true"
      aria-label="偏好设置"
    >
      <div
        className="fixed inset-0 bg-black/20 dark:bg-black/45 animate-backdrop-in"
        onClick={onClose}
      />

      {/* Strictly fixed-size macOS Preferences window across all 3 tabs */}
      <div
        className="relative z-10 w-[600px] h-[540px] max-w-[94vw] max-h-[86vh] rounded-[20px] flex flex-col overflow-hidden animate-modal-in wails-nodrag"
        style={{
          backgroundColor: "var(--bg-app)",
          boxShadow: "var(--shadow-sheet)",
        }}
      >
        {/* Top bar with symmetric equal-width 4-column segmented control */}
        <div className="h-[56px] px-5 flex items-center justify-between gap-3 shrink-0">
          <span className="text-[15px] font-bold tracking-[-0.02em] w-[72px] text-[var(--text-primary)]">
            偏好设置
          </span>

          <div className="dg-segment grid-cols-4 w-[336px]">
            <TabButton
              active={tab === "accounts"}
              icon={<KeyRound className="w-3.5 h-3.5" />}
              label="账号"
              onClick={() => {
                setTab("accounts");
                setFeedback(null);
              }}
            />
            <TabButton
              active={tab === "network"}
              icon={<Globe className="w-3.5 h-3.5" />}
              label="网络"
              onClick={() => {
                setTab("network");
                setFeedback(null);
              }}
            />
            <TabButton
              active={tab === "sync"}
              icon={<SlidersHorizontal className="w-3.5 h-3.5" />}
              label="同步"
              onClick={() => {
                setTab("sync");
                setFeedback(null);
              }}
            />
            <TabButton
              active={tab === "appearance"}
              icon={<Palette className="w-3.5 h-3.5" />}
              label="外观"
              onClick={() => {
                setTab("appearance");
                setFeedback(null);
              }}
            />
          </div>

          <div className="w-[72px] flex justify-end">
            <button
              type="button"
              onClick={onClose}
              title="关闭 (Esc)"
              className="dg-btn dg-btn-ghost w-[28px] h-[28px] !p-0 rounded-lg"
            >
              <X className="w-4 h-4" />
            </button>
          </div>
        </div>

        {/* Fixed-frame scrollable body */}
        <div className="flex-1 min-h-0 overflow-y-auto px-5 pb-4 space-y-3">
          {tab === "accounts" && (
            <>
              {/* GitHub account */}
              <div className="dg-card p-4 space-y-3">
                <div className="flex items-center justify-between gap-2">
                  <div className="min-w-0">
                    <div className="text-[13.5px] font-semibold text-[var(--text-primary)]">
                      GitHub
                    </div>
                    <div className="dg-label truncate mt-0.5">
                      {ghStatus?.connected
                        ? `@${ghStatus.username}${ghStatus.latencyMs != null ? ` · ${ghStatus.latencyMs}ms` : ""}${ghStatus.scopes?.length ? ` · ${ghStatus.scopes.join(", ")}` : ""}`
                        : "Personal Access Token（Classic 或 Fine-grained）"}
                    </div>
                  </div>
                  <StatusText status={ghStatus} />
                </div>

                <div className="flex items-center gap-2">
                  <input
                    type="password"
                    value={ghToken}
                    onChange={(e) => setGhToken(e.target.value)}
                    placeholder={
                      ghStatus?.configured
                        ? "已存至钥匙串，输入新 Token 可覆盖"
                        : "ghp_... / github_pat_..."
                    }
                    className="dg-input flex-1"
                  />
                  <button
                    type="button"
                    onClick={handleSaveGH}
                    disabled={busy !== "" || !ghToken.trim()}
                    className="dg-btn dg-btn-primary"
                  >
                    {busy === "gh-save" && (
                      <Loader2 className="w-3 h-3 animate-spin" />
                    )}
                    保存
                  </button>
                  <button
                    type="button"
                    onClick={() => handleTest("github")}
                    disabled={busy !== "" || !ghStatus?.configured}
                    className="dg-btn"
                  >
                    测试
                  </button>
                  {ghStatus?.configured && (
                    <button
                      type="button"
                      onClick={() => handleClear("github")}
                      disabled={busy !== ""}
                      className="dg-btn dg-btn-danger"
                    >
                      清除
                    </button>
                  )}
                </div>
              </div>

              {/* Gitee account */}
              <div className="dg-card p-4 space-y-3">
                <div className="flex items-center justify-between gap-2">
                  <div className="min-w-0">
                    <div className="text-[13.5px] font-semibold text-[var(--text-primary)]">
                      Gitee
                    </div>
                    <div className="dg-label truncate mt-0.5">
                      {gtStatus?.connected
                        ? `@${gtStatus.username}${gtStatus.latencyMs != null ? ` · ${gtStatus.latencyMs}ms` : ""}`
                        : "私人令牌（需包含 projects / user_info 权限）"}
                    </div>
                  </div>
                  <StatusText status={gtStatus} />
                </div>

                <div className="flex items-center gap-2">
                  <input
                    type="password"
                    value={gtToken}
                    onChange={(e) => setGtToken(e.target.value)}
                    placeholder={
                      gtStatus?.configured
                        ? "已存至钥匙串，输入新令牌可覆盖"
                        : "粘贴 Gitee 私人令牌"
                    }
                    className="dg-input flex-1"
                  />
                  <button
                    type="button"
                    onClick={handleSaveGT}
                    disabled={busy !== "" || !gtToken.trim()}
                    className="dg-btn dg-btn-primary"
                  >
                    {busy === "gt-save" && (
                      <Loader2 className="w-3 h-3 animate-spin" />
                    )}
                    保存
                  </button>
                  <button
                    type="button"
                    onClick={() => handleTest("gitee")}
                    disabled={busy !== "" || !gtStatus?.configured}
                    className="dg-btn"
                  >
                    测试
                  </button>
                  {gtStatus?.configured && (
                    <button
                      type="button"
                      onClick={() => handleClear("gitee")}
                      disabled={busy !== ""}
                      className="dg-btn dg-btn-danger"
                    >
                      清除
                    </button>
                  )}
                </div>
              </div>
            </>
          )}

          {tab === "network" && config && (
            <>
              <div className="dg-card p-4 space-y-3">
                <div className="flex items-center justify-between gap-4">
                  <div>
                    <div className="text-[13.5px] font-semibold text-[var(--text-primary)]">
                      GitHub 代理
                    </div>
                    <div className="dg-label mt-0.5">
                      作用于 GitHub API、Release 附件下载与 Git 拉取
                    </div>
                  </div>
                  <select
                    value={config.githubProxy.mode || ProxyMode.ProxySystem}
                    onChange={(e) =>
                      updateGitHubProxy({ mode: e.target.value as ProxyMode })
                    }
                    className="dg-input min-w-[164px]"
                  >
                    <option value={ProxyMode.ProxySystem}>跟随系统代理</option>
                    <option value={ProxyMode.ProxyHTTP}>HTTP 代理</option>
                    <option value={ProxyMode.ProxySOCKS5}>SOCKS5 代理</option>
                    <option value={ProxyMode.ProxyNone}>直连</option>
                  </select>
                </div>

                {(config.githubProxy.mode === ProxyMode.ProxyHTTP ||
                  config.githubProxy.mode === ProxyMode.ProxySOCKS5) && (
                  <div className="flex items-center justify-between gap-4">
                    <span className="text-[12px] text-[var(--text-secondary)]">
                      代理地址
                    </span>
                    <input
                      type="text"
                      value={config.githubProxy.address}
                      onChange={(e) =>
                        updateGitHubProxy({ address: e.target.value })
                      }
                      placeholder={
                        config.githubProxy.mode === ProxyMode.ProxySOCKS5
                          ? "socks5://127.0.0.1:1080"
                          : "http://127.0.0.1:7890"
                      }
                      className="dg-input w-[300px] font-mono"
                    />
                  </div>
                )}
              </div>

              <div className="dg-card p-4 space-y-3">
                <div className="flex items-center justify-between gap-4">
                  <div>
                    <div className="text-[13.5px] font-semibold text-[var(--text-primary)]">
                      Gitee 代理
                    </div>
                    <div className="dg-label mt-0.5">
                      作用于 Gitee API、Release 附件上传与 Git 推送
                    </div>
                  </div>
                  <select
                    value={config.giteeProxy?.mode || ProxyMode.ProxyNone}
                    onChange={(e) =>
                      updateGiteeProxy({ mode: e.target.value as ProxyMode })
                    }
                    className="dg-input min-w-[164px]"
                  >
                    <option value={ProxyMode.ProxyNone}>直连（默认）</option>
                    <option value={ProxyMode.ProxySystem}>跟随系统代理</option>
                    <option value={ProxyMode.ProxyHTTP}>HTTP 代理</option>
                    <option value={ProxyMode.ProxySOCKS5}>SOCKS5 代理</option>
                  </select>
                </div>

                {(config.giteeProxy?.mode === ProxyMode.ProxyHTTP ||
                  config.giteeProxy?.mode === ProxyMode.ProxySOCKS5) && (
                  <div className="flex items-center justify-between gap-4">
                    <span className="text-[12px] text-[var(--text-secondary)]">
                      代理地址
                    </span>
                    <input
                      type="text"
                      value={config.giteeProxy?.address || ""}
                      onChange={(e) =>
                        updateGiteeProxy({ address: e.target.value })
                      }
                      placeholder={
                        config.giteeProxy?.mode === ProxyMode.ProxySOCKS5
                          ? "socks5://127.0.0.1:1080"
                          : "http://127.0.0.1:7890"
                      }
                      className="dg-input w-[300px] font-mono"
                    />
                  </div>
                )}
              </div>
            </>
          )}

          {tab === "sync" && config && (
            <>
              <div className="dg-group">
                {/* New Gitee repo visibility dropdown */}
                <SettingRow
                  title="新建仓库可见性"
                  subtitle="自动在 Gitee 建仓时使用的权限策略"
                >
                  <select
                    value={visibilityValue}
                    onChange={(e) => {
                      const nextMode = e.target.value as RepoVisibilityMode;
                      setConfig(
                        new AppConfig({
                          ...config,
                          newRepoVisibility: nextMode,
                          createPrivateRepo:
                            nextMode ===
                            RepoVisibilityMode.RepoVisibilityPrivate,
                        }),
                      );
                    }}
                    className="dg-input min-w-[170px]"
                  >
                    <option value={RepoVisibilityMode.RepoVisibilityPrivate}>
                      私有
                    </option>
                    <option value={RepoVisibilityMode.RepoVisibilityPublic}>
                      公开
                    </option>
                    <option value={RepoVisibilityMode.RepoVisibilityFollowSource}>
                      跟随另一仓库
                    </option>
                  </select>
                </SettingRow>

                {/* Download concurrency */}
                <SettingRow
                  title="Release 下载线程"
                  subtitle="大附件 HTTP Range 并行分片数"
                >
                  <select
                    value={config.downloadThreads || 4}
                    onChange={(e) =>
                      setConfig(
                        new AppConfig({
                          ...config,
                          downloadThreads: Number(e.target.value) || 4,
                        }),
                      )
                    }
                    className="dg-input min-w-[170px]"
                  >
                    <option value={1}>1 线程（单连接）</option>
                    <option value={2}>2 线程</option>
                    <option value={4}>4 线程（默认）</option>
                    <option value={8}>8 线程</option>
                    <option value={16}>16 线程</option>
                  </select>
                </SettingRow>

                {/* Git transport */}
                <SettingRow
                  title="Git 传输协议"
                  subtitle="拉取与镜像推送使用的协议"
                >
                  <select
                    value={config.gitTransport}
                    onChange={(e) =>
                      setConfig(
                        new AppConfig({
                          ...config,
                          gitTransport: e.target.value as GitTransport,
                        }),
                      )
                    }
                    className="dg-input min-w-[170px]"
                  >
                    <option value={GitTransport.TransportHTTPS}>HTTPS</option>
                    <option value={GitTransport.TransportSSH}>
                      SSH（~/.ssh）
                    </option>
                  </select>
                </SettingRow>

                {/* Oversized (>100MB) release asset handling policy */}
                <SettingRow
                  title="超 100MB 附件处理"
                  subtitle="Gitee 单附件超 100MB 时的自动策略"
                >
                  <select
                    value={oversizedPolicyValue}
                    onChange={(e) => {
                      const nextPolicy = e.target.value as OversizedAssetPolicy;
                      setConfig(
                        new AppConfig({
                          ...config,
                          oversizedAssetPolicy: nextPolicy,
                          skipOversizedAssets:
                            nextPolicy ===
                            OversizedAssetPolicy.OversizedPolicySkip,
                        }),
                      );
                    }}
                    className="dg-input min-w-[170px]"
                  >
                    <option value={OversizedAssetPolicy.OversizedPolicySplit}>
                      分卷压缩（95MB/卷）
                    </option>
                    <option value={OversizedAssetPolicy.OversizedPolicySkip}>
                      跳过超限附件
                    </option>
                  </select>
                </SettingRow>
              </div>

              {/* Excluded repositories */}
              <div className="dg-card p-4 space-y-2.5">
                <div className="flex items-center justify-between gap-2">
                  <div>
                    <div className="text-[13px] font-medium flex items-center gap-1.5 text-[var(--text-primary)]">
                      <Ban className="w-3.5 h-3.5 text-[var(--text-tertiary)]" />
                      排除仓库
                    </div>
                    <div className="dg-label mt-0.5">
                      排除后的仓库无法勾选且禁止同步（支持 owner/repo 或仓库名）
                    </div>
                  </div>
                  {excludedRepos.length > 0 && (
                    <span className="dg-label tabular-nums shrink-0">
                      {excludedRepos.length} 个
                    </span>
                  )}
                </div>

                {/* Quick pick from discovered repos + manual input */}
                <div className="flex items-center gap-2">
                  {selectableRepos.length > 0 && (
                    <select
                      value=""
                      onChange={(e) => {
                        if (e.target.value) {
                          addExcludedRepo(e.target.value);
                        }
                      }}
                      className="dg-input h-[30px] max-w-[200px]"
                    >
                      <option value="">从列表选择排除…</option>
                      {selectableRepos.map((repo) => (
                        <option key={repo} value={repo}>
                          {repo}
                        </option>
                      ))}
                    </select>
                  )}

                  <input
                    type="text"
                    value={excludeInput}
                    onChange={(e) => setExcludeInput(e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key === "Enter") {
                        e.preventDefault();
                        addExcludedRepo(excludeInput);
                      }
                    }}
                    placeholder="输入 owner/repo 或仓库名"
                    className="dg-input flex-1 h-[30px] font-mono"
                  />
                  <button
                    type="button"
                    onClick={() => addExcludedRepo(excludeInput)}
                    disabled={!excludeInput.trim()}
                    className="dg-btn dg-btn-sm h-[30px] shrink-0"
                  >
                    <Plus className="w-3 h-3" />
                    添加
                  </button>
                </div>

                {excludedRepos.length > 0 ? (
                  <div className="flex flex-wrap gap-1.5 pt-0.5">
                    {excludedRepos.map((repo) => (
                      <span
                        key={repo}
                        className="inline-flex items-center gap-1.5 h-[26px] pl-2.5 pr-1 rounded-lg border text-[11.5px] font-mono text-[var(--text-secondary)] bg-[var(--bg-subtle)]"
                        style={{ borderColor: "var(--border-hairline)" }}
                      >
                        <span className="max-w-[220px] truncate">{repo}</span>
                        <button
                          type="button"
                          onClick={() => removeExcludedRepo(repo)}
                          title="移出排除列表"
                          className="w-4 h-4 rounded flex items-center justify-center text-[var(--text-tertiary)] hover:text-[var(--text-primary)] hover:bg-[var(--bg-hover)] cursor-pointer"
                        >
                          <X className="w-3 h-3" />
                        </button>
                      </span>
                    ))}
                  </div>
                ) : (
                  <div className="dg-label">暂无排除仓库</div>
                )}
              </div>

              {/* Bare cache directory */}
              <div className="dg-card p-4 space-y-2">
                <div className="text-[13px] font-medium text-[var(--text-primary)]">
                  Bare 缓存目录
                </div>
                <input
                  type="text"
                  value={config.cacheDir}
                  onChange={(e) =>
                    setConfig(
                      new AppConfig({ ...config, cacheDir: e.target.value }),
                    )
                  }
                  className="dg-input w-full font-mono"
                />
              </div>
            </>
          )}

          {tab === "appearance" && (
            <div className="dg-card p-4 space-y-4">
              <div className="flex items-center justify-between gap-3">
                <div>
                  <div className="text-[13.5px] font-semibold text-[var(--text-primary)]">
                    外观模式
                  </div>
                  <div className="dg-label mt-0.5">
                    选择界面配色方案，切换后立即生效
                  </div>
                </div>
                <span className="dg-pill dg-pill-accent shrink-0">
                  当前：{effectiveTheme === "dark" ? "夜间" : "日间"}
                </span>
              </div>

              <div className="grid grid-cols-3 gap-3">
                <ThemeOptionCard
                  active={themeMode === ThemeMode.ThemeSystem}
                  variant="system"
                  icon={<Monitor className="w-3.5 h-3.5" />}
                  title="跟随系统"
                  description="自动同步系统深浅色"
                  onClick={() => void handleSelectTheme(ThemeMode.ThemeSystem)}
                />
                <ThemeOptionCard
                  active={themeMode === ThemeMode.ThemeLight}
                  variant="light"
                  icon={<Sun className="w-3.5 h-3.5" />}
                  title="日间模式"
                  description="明亮清爽的浅色界面"
                  onClick={() => void handleSelectTheme(ThemeMode.ThemeLight)}
                />
                <ThemeOptionCard
                  active={themeMode === ThemeMode.ThemeDark}
                  variant="dark"
                  icon={<Moon className="w-3.5 h-3.5" />}
                  title="夜间模式"
                  description="柔和护眼的深色界面"
                  onClick={() => void handleSelectTheme(ThemeMode.ThemeDark)}
                />
              </div>
            </div>
          )}
        </div>

        {/* Fixed bottom footer across all tabs */}
        <div
          className="h-[56px] px-5 border-t flex items-center justify-between gap-3 shrink-0"
          style={{ borderColor: "var(--border-hairline)" }}
        >
          <div className="min-w-0 text-[12px] truncate">
            {feedback ? (
              <span
                className={
                  feedback.type === "ok"
                    ? "text-[var(--ok)]"
                    : "text-[var(--danger)]"
                }
              >
                {feedback.text}
              </span>
            ) : (
              <span className="dg-label">
                {tab === "accounts"
                  ? isMac
                    ? "凭证仅存储于本机 macOS 钥匙串（Keychain）"
                    : "凭证仅存储于本机 Windows 凭据管理器"
                  : tab === "network"
                    ? "GitHub 与 Gitee 网络栈完全隔离"
                    : tab === "appearance"
                      ? "外观模式实时生效并自动保存"
                      : "修改后点击右侧按钮保存生效"}
              </span>
            )}
          </div>

          <div className="shrink-0">
            {(tab === "accounts" || tab === "appearance") && (
              <button type="button" onClick={onClose} className="dg-btn">
                完成
              </button>
            )}
            {tab === "network" && (
              <button
                type="button"
                onClick={handleSaveProxy}
                disabled={busy !== "" || !config}
                className="dg-btn dg-btn-primary"
              >
                应用网络设置
              </button>
            )}
            {tab === "sync" && (
              <button
                type="button"
                onClick={handleSaveGeneral}
                disabled={busy !== "" || !config}
                className="dg-btn dg-btn-primary"
              >
                保存同步设置
              </button>
            )}
          </div>
        </div>
      </div>
    </div>
  );
};

const ThemeOptionCard: React.FC<{
  active: boolean;
  variant: "system" | "light" | "dark";
  icon: React.ReactNode;
  title: string;
  description: string;
  onClick: () => void;
}> = ({ active, variant, icon, title, description, onClick }) => (
  <button
    type="button"
    onClick={onClick}
    aria-pressed={active}
    className="group rounded-[14px] p-2.5 text-left transition-all cursor-pointer flex flex-col gap-2.5"
    style={{
      backgroundColor: active ? "var(--accent-soft)" : "var(--bg-subtle)",
      border: active
        ? "1.5px solid var(--accent)"
        : "1.5px solid var(--border-hairline)",
      boxShadow: active ? "0 0 0 3px var(--accent-ring)" : "none",
    }}
  >
    {/* Mini DuoGit window thumbnail */}
    <div
      className="relative h-[78px] w-full rounded-[9px] overflow-hidden border"
      style={{ borderColor: "var(--border-control)" }}
    >
      {variant === "system" ? (
        <div className="grid grid-cols-2 w-full h-full">
          <MiniThemeMock tone="light" half="left" />
          <MiniThemeMock tone="dark" half="right" />
        </div>
      ) : (
        <MiniThemeMock tone={variant} />
      )}

      {active && (
        <span
          className="absolute top-1.5 right-1.5 w-[18px] h-[18px] rounded-full flex items-center justify-center text-white shadow-sm"
          style={{ backgroundColor: "var(--accent)" }}
        >
          <Check className="w-3 h-3 stroke-[2.5]" />
        </span>
      )}
    </div>

    <div className="px-0.5">
      <div
        className="flex items-center gap-1.5 text-[12.5px] font-semibold"
        style={{
          color: active ? "var(--accent)" : "var(--text-primary)",
        }}
      >
        {icon}
        <span>{title}</span>
      </div>
      <div className="text-[11px] text-[var(--text-tertiary)] mt-0.5 leading-snug">
        {description}
      </div>
    </div>
  </button>
);

const MiniThemeMock: React.FC<{
  tone: "light" | "dark";
  half?: "left" | "right";
}> = ({ tone, half }) => {
  const isDark = tone === "dark";
  const bg = isDark ? "#121316" : "#f3f4f6";
  const card = isDark ? "#1b1c20" : "#ffffff";
  const border = isDark ? "rgba(255,255,255,0.08)" : "rgba(17,24,39,0.08)";
  const line = isDark ? "rgba(255,255,255,0.16)" : "rgba(17,24,39,0.14)";
  const subtle = isDark ? "rgba(255,255,255,0.08)" : "rgba(17,24,39,0.07)";
  const accent = isDark ? "#4c82ff" : "#2f6bff";

  if (half === "left") {
    return (
      <div
        className="h-full p-2 flex flex-col gap-1.5"
        style={{ backgroundColor: bg }}
      >
        <div className="flex items-center gap-1">
          <span
            className="w-2.5 h-2.5 rounded-[3px]"
            style={{ backgroundColor: accent }}
          />
          <span
            className="h-1.5 w-7 rounded-full"
            style={{ backgroundColor: line }}
          />
        </div>
        <div
          className="h-2.5 w-full rounded-[4px]"
          style={{ backgroundColor: "rgba(47,107,255,0.16)" }}
        />
        <div
          className="h-1.5 w-9 rounded-full"
          style={{ backgroundColor: subtle }}
        />
        <div
          className="h-1.5 w-7 rounded-full"
          style={{ backgroundColor: subtle }}
        />
      </div>
    );
  }

  if (half === "right") {
    return (
      <div
        className="h-full p-2 flex flex-col gap-1.5 border-l"
        style={{ backgroundColor: bg, borderColor: border }}
      >
        <div className="flex items-center justify-end gap-1">
          <span
            className="w-1.5 h-1.5 rounded-full"
            style={{ backgroundColor: line }}
          />
          <span
            className="w-1.5 h-1.5 rounded-full"
            style={{ backgroundColor: line }}
          />
        </div>
        <div
          className="flex-1 rounded-[5px] border p-1.5 flex flex-col gap-1"
          style={{ backgroundColor: card, borderColor: border }}
        >
          <span
            className="h-1.5 w-8 rounded-full"
            style={{ backgroundColor: line }}
          />
          <span
            className="h-1.5 w-full rounded-full"
            style={{ backgroundColor: subtle }}
          />
          <span
            className="mt-auto h-2.5 w-7 rounded-[3px]"
            style={{ backgroundColor: accent }}
          />
        </div>
      </div>
    );
  }

  return (
    <div
      className="h-full w-full p-2 flex gap-1.5"
      style={{ backgroundColor: bg }}
    >
      {/* Mini sidebar */}
      <div className="w-[34%] flex flex-col gap-1.5 pt-0.5">
        <div className="flex items-center gap-1">
          <span
            className="w-2.5 h-2.5 rounded-[3px] shrink-0"
            style={{ backgroundColor: accent }}
          />
          <span
            className="h-1.5 flex-1 rounded-full"
            style={{ backgroundColor: line }}
          />
        </div>
        <span
          className="h-2.5 w-full rounded-[4px]"
          style={{
            backgroundColor: isDark
              ? "rgba(76,130,255,0.22)"
              : "rgba(47,107,255,0.14)",
          }}
        />
        <span
          className="h-1.5 w-[78%] rounded-full"
          style={{ backgroundColor: subtle }}
        />
        <span
          className="h-1.5 w-[64%] rounded-full"
          style={{ backgroundColor: subtle }}
        />
      </div>

      {/* Mini content card */}
      <div className="flex-1 flex flex-col gap-1.5">
        <div className="flex items-center justify-between">
          <span
            className="h-1.5 w-8 rounded-full"
            style={{ backgroundColor: line }}
          />
          <div className="flex items-center gap-0.5">
            <span
              className="w-1.5 h-1.5 rounded-full"
              style={{ backgroundColor: subtle }}
            />
            <span
              className="w-1.5 h-1.5 rounded-full"
              style={{ backgroundColor: subtle }}
            />
            <span
              className="w-1.5 h-1.5 rounded-full"
              style={{ backgroundColor: subtle }}
            />
          </div>
        </div>
        <div
          className="flex-1 rounded-[5px] border p-1.5 flex flex-col justify-center items-center gap-1.5"
          style={{ backgroundColor: card, borderColor: border }}
        >
          <span
            className="h-1.5 w-11 rounded-full"
            style={{ backgroundColor: line }}
          />
          <span
            className="h-2.5 w-9 rounded-[4px]"
            style={{ backgroundColor: accent }}
          />
        </div>
      </div>
    </div>
  );
};

const TabButton: React.FC<{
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

const SettingRow: React.FC<{
  title: string;
  subtitle: string;
  children: React.ReactNode;
}> = ({ title, subtitle, children }) => (
  <div className="px-4 py-3 flex items-center justify-between gap-4">
    <div className="min-w-0">
      <div className="text-[13px] font-medium text-[var(--text-primary)]">
        {title}
      </div>
      <div className="dg-label mt-0.5">{subtitle}</div>
    </div>
    <div className="shrink-0">{children}</div>
  </div>
);

const StatusText: React.FC<{ status: AccountStatus | null }> = ({ status }) => {
  if (!status?.configured) {
    return (
      <span className="text-[11.5px] text-[var(--text-tertiary)] shrink-0">
        未配置
      </span>
    );
  }
  if (status.connected) {
    return (
      <span className="inline-flex items-center gap-1 text-[11.5px] text-[var(--ok)] shrink-0">
        <CheckCircle2 className="w-3.5 h-3.5" />
        已连接
      </span>
    );
  }
  if (status.error) {
    return (
      <span className="inline-flex items-center gap-1 text-[11.5px] text-[var(--danger)] shrink-0">
        <XCircle className="w-3.5 h-3.5" />
        异常
      </span>
    );
  }
  return (
    <span className="text-[11.5px] text-[var(--text-tertiary)] shrink-0">
      待校验
    </span>
  );
};
