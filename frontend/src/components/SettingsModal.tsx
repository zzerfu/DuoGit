import React, { useEffect, useState } from "react";
import {
  Ban,
  CheckCircle2,
  Globe,
  KeyRound,
  Loader2,
  Plus,
  SlidersHorizontal,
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
  TestConnection,
} from "../../bindings/duogit/internal/service/accountservice";
import { extractErrorMessage } from "../utils/format";

type SettingsTab = "accounts" | "network" | "sync";

interface SettingsModalProps {
  open: boolean;
  availableRepos: string[];
  onClose: () => void;
  onUpdated: () => void;
}

export const SettingsModal: React.FC<SettingsModalProps> = ({
  open,
  availableRepos,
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
        className="fixed inset-0 bg-black/28 dark:bg-black/52 animate-backdrop-in"
        onClick={onClose}
      />

      {/* Strictly fixed-size macOS Preferences window across all 3 tabs */}
      <div
        className="relative z-10 w-[600px] h-[540px] max-w-[94vw] max-h-[86vh] rounded-xl flex flex-col overflow-hidden animate-modal-in wails-nodrag"
        style={{
          backgroundColor: "var(--bg-elevated)",
          boxShadow: "var(--shadow-sheet)",
        }}
      >
        {/* Top bar with symmetric equal-width 3-column segmented control */}
        <div
          className="h-[52px] px-4 border-b flex items-center justify-between gap-3 shrink-0"
          style={{
            backgroundColor: "var(--bg-subtle)",
            borderColor: "var(--border-hairline)",
          }}
        >
          <span className="text-[13.5px] font-semibold tracking-[-0.015em] w-[72px]">
            偏好设置
          </span>

          <div
            className="grid grid-cols-3 w-[252px] p-0.5 rounded-lg border"
            style={{
              backgroundColor: "var(--bg-canvas)",
              borderColor: "var(--border-hairline)",
            }}
          >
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
          </div>

          <div className="w-[72px] flex justify-end">
            <button
              type="button"
              onClick={onClose}
              title="关闭 (Esc)"
              className="h-[26px] w-[26px] rounded-md flex items-center justify-center text-[var(--text-secondary)] hover:text-[var(--text-primary)] hover:bg-[var(--bg-hover)] cursor-pointer"
            >
              <X className="w-4 h-4" />
            </button>
          </div>
        </div>

        {/* Fixed-frame scrollable body */}
        <div className="flex-1 min-h-0 overflow-y-auto px-5 py-4">
          {tab === "accounts" && (
            <div className="divide-y divide-[var(--border-hairline)]">
              {/* GitHub account */}
              <div className="pb-5 space-y-2.5">
                <div className="flex items-center justify-between gap-2">
                  <div className="min-w-0">
                    <div className="text-[13px] font-medium">GitHub</div>
                    <div className="text-[11.5px] text-[var(--text-tertiary)] truncate">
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
                    className="flex-1 h-[30px] px-2.5 rounded-md border text-[12px]"
                    style={{
                      backgroundColor: "var(--bg-subtle)",
                      borderColor: "var(--border-control)",
                    }}
                  />
                  <button
                    type="button"
                    onClick={handleSaveGH}
                    disabled={busy !== "" || !ghToken.trim()}
                    className="h-[30px] px-3 rounded-md text-[12px] font-medium text-white disabled:opacity-40 cursor-pointer inline-flex items-center gap-1"
                    style={{ backgroundColor: "var(--accent)" }}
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
                    className="h-[30px] px-2.5 rounded-md border text-[12px] hover:bg-[var(--bg-hover)] disabled:opacity-40 cursor-pointer"
                    style={{ borderColor: "var(--border-control)" }}
                  >
                    测试
                  </button>
                  {ghStatus?.configured && (
                    <button
                      type="button"
                      onClick={() => handleClear("github")}
                      disabled={busy !== ""}
                      className="h-[30px] px-2.5 rounded-md text-[12px] text-red-600 dark:text-red-400 hover:bg-red-500/8 disabled:opacity-40 cursor-pointer"
                    >
                      清除
                    </button>
                  )}
                </div>
              </div>

              {/* Gitee account */}
              <div className="pt-5 pb-3 space-y-2.5">
                <div className="flex items-center justify-between gap-2">
                  <div className="min-w-0">
                    <div className="text-[13px] font-medium">Gitee</div>
                    <div className="text-[11.5px] text-[var(--text-tertiary)] truncate">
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
                    className="flex-1 h-[30px] px-2.5 rounded-md border text-[12px]"
                    style={{
                      backgroundColor: "var(--bg-subtle)",
                      borderColor: "var(--border-control)",
                    }}
                  />
                  <button
                    type="button"
                    onClick={handleSaveGT}
                    disabled={busy !== "" || !gtToken.trim()}
                    className="h-[30px] px-3 rounded-md text-[12px] font-medium text-white disabled:opacity-40 cursor-pointer inline-flex items-center gap-1"
                    style={{ backgroundColor: "var(--accent)" }}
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
                    className="h-[30px] px-2.5 rounded-md border text-[12px] hover:bg-[var(--bg-hover)] disabled:opacity-40 cursor-pointer"
                    style={{ borderColor: "var(--border-control)" }}
                  >
                    测试
                  </button>
                  {gtStatus?.configured && (
                    <button
                      type="button"
                      onClick={() => handleClear("gitee")}
                      disabled={busy !== ""}
                      className="h-[30px] px-2.5 rounded-md text-[12px] text-red-600 dark:text-red-400 hover:bg-red-500/8 disabled:opacity-40 cursor-pointer"
                    >
                      清除
                    </button>
                  )}
                </div>
              </div>
            </div>
          )}

          {tab === "network" && config && (
            <div className="divide-y divide-[var(--border-hairline)]">
              <div className="pb-5 space-y-3">
                <div className="flex items-center justify-between gap-4">
                  <div>
                    <div className="text-[13px] font-medium">GitHub 代理</div>
                    <div className="text-[11.5px] text-[var(--text-tertiary)]">
                      作用于 GitHub API、Release 附件下载与 Git 拉取
                    </div>
                  </div>
                  <select
                    value={config.githubProxy.mode || ProxyMode.ProxySystem}
                    onChange={(e) =>
                      updateGitHubProxy({ mode: e.target.value as ProxyMode })
                    }
                    className="h-[30px] px-2.5 rounded-md border text-[12px] min-w-[156px]"
                    style={{
                      backgroundColor: "var(--bg-subtle)",
                      borderColor: "var(--border-control)",
                    }}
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
                      className="w-[300px] h-[30px] px-2.5 rounded-md border text-[12px] font-mono"
                      style={{
                        backgroundColor: "var(--bg-subtle)",
                        borderColor: "var(--border-control)",
                      }}
                    />
                  </div>
                )}
              </div>

              <div className="pt-5 space-y-3">
                <div className="flex items-center justify-between gap-4">
                  <div>
                    <div className="text-[13px] font-medium">Gitee 代理</div>
                    <div className="text-[11.5px] text-[var(--text-tertiary)]">
                      作用于 Gitee API、Release 附件上传与 Git 推送
                    </div>
                  </div>
                  <select
                    value={config.giteeProxy?.mode || ProxyMode.ProxyNone}
                    onChange={(e) =>
                      updateGiteeProxy({ mode: e.target.value as ProxyMode })
                    }
                    className="h-[30px] px-2.5 rounded-md border text-[12px] min-w-[156px]"
                    style={{
                      backgroundColor: "var(--bg-subtle)",
                      borderColor: "var(--border-control)",
                    }}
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
                      className="w-[300px] h-[30px] px-2.5 rounded-md border text-[12px] font-mono"
                      style={{
                        backgroundColor: "var(--bg-subtle)",
                        borderColor: "var(--border-control)",
                      }}
                    />
                  </div>
                )}
              </div>
            </div>
          )}

          {tab === "sync" && config && (
            <div className="divide-y divide-[var(--border-hairline)]">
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
                          nextMode === RepoVisibilityMode.RepoVisibilityPrivate,
                      }),
                    );
                  }}
                  className="h-[30px] px-2.5 rounded-md border text-[12px] min-w-[160px]"
                  style={{
                    backgroundColor: "var(--bg-subtle)",
                    borderColor: "var(--border-control)",
                  }}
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
                  className="h-[30px] px-2.5 rounded-md border text-[12px] min-w-[160px]"
                  style={{
                    backgroundColor: "var(--bg-subtle)",
                    borderColor: "var(--border-control)",
                  }}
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
                  className="h-[30px] px-2.5 rounded-md border text-[12px] min-w-[160px]"
                  style={{
                    backgroundColor: "var(--bg-subtle)",
                    borderColor: "var(--border-control)",
                  }}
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
                  className="h-[30px] px-2.5 rounded-md border text-[12px] min-w-[160px]"
                  style={{
                    backgroundColor: "var(--bg-subtle)",
                    borderColor: "var(--border-control)",
                  }}
                >
                  <option value={OversizedAssetPolicy.OversizedPolicySplit}>
                    分卷压缩（95MB/卷）
                  </option>
                  <option value={OversizedAssetPolicy.OversizedPolicySkip}>
                    跳过超限附件
                  </option>
                </select>
              </SettingRow>

              {/* Excluded repositories */}
              <div className="py-3 space-y-2.5">
                <div className="flex items-center justify-between gap-2">
                  <div>
                    <div className="text-[12.5px] font-medium flex items-center gap-1.5">
                      <Ban className="w-3.5 h-3.5 text-[var(--text-tertiary)]" />
                      排除仓库
                    </div>
                    <div className="text-[11.5px] text-[var(--text-tertiary)]">
                      排除后的仓库无法勾选且禁止同步（支持 owner/repo 或仓库名）
                    </div>
                  </div>
                  {excludedRepos.length > 0 && (
                    <span className="text-[11px] text-[var(--text-tertiary)] tabular-nums shrink-0">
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
                      className="h-[28px] px-2 rounded-md border text-[12px] max-w-[200px]"
                      style={{
                        backgroundColor: "var(--bg-subtle)",
                        borderColor: "var(--border-control)",
                      }}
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
                    className="flex-1 h-[28px] px-2.5 rounded-md border text-[12px] font-mono"
                    style={{
                      backgroundColor: "var(--bg-subtle)",
                      borderColor: "var(--border-control)",
                    }}
                  />
                  <button
                    type="button"
                    onClick={() => addExcludedRepo(excludeInput)}
                    disabled={!excludeInput.trim()}
                    className="h-[28px] px-2.5 rounded-md border text-[12px] hover:bg-[var(--bg-hover)] disabled:opacity-40 cursor-pointer inline-flex items-center gap-1 shrink-0"
                    style={{ borderColor: "var(--border-control)" }}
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
                        className="inline-flex items-center gap-1.5 h-[24px] pl-2 pr-1 rounded-md border text-[11.5px] font-mono text-[var(--text-secondary)]"
                        style={{
                          backgroundColor: "var(--bg-subtle)",
                          borderColor: "var(--border-hairline)",
                        }}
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
                  <div className="text-[11.5px] text-[var(--text-tertiary)]">
                    暂无排除仓库
                  </div>
                )}
              </div>

              {/* Bare cache directory */}
              <div className="py-3 space-y-1.5">
                <div className="text-[12.5px] font-medium">Bare 缓存目录</div>
                <input
                  type="text"
                  value={config.cacheDir}
                  onChange={(e) =>
                    setConfig(
                      new AppConfig({ ...config, cacheDir: e.target.value }),
                    )
                  }
                  className="w-full h-[30px] px-2.5 rounded-md border text-[12px] font-mono"
                  style={{
                    backgroundColor: "var(--bg-subtle)",
                    borderColor: "var(--border-control)",
                  }}
                />
              </div>
            </div>
          )}
        </div>

        {/* Fixed bottom footer across all 3 tabs */}
        <div
          className="h-[52px] px-5 border-t flex items-center justify-between gap-3 shrink-0"
          style={{
            backgroundColor: "var(--bg-subtle)",
            borderColor: "var(--border-hairline)",
          }}
        >
          <div className="min-w-0 text-[12px] truncate">
            {feedback ? (
              <span
                className={
                  feedback.type === "ok"
                    ? "text-emerald-600 dark:text-emerald-400"
                    : "text-red-600 dark:text-red-400"
                }
              >
                {feedback.text}
              </span>
            ) : (
              <span className="text-[var(--text-tertiary)] text-[11.5px]">
                {tab === "accounts"
                  ? "凭证仅存储于本机 macOS 钥匙串（Keychain）"
                  : tab === "network"
                    ? "GitHub 与 Gitee 网络栈完全隔离"
                    : "修改后点击右侧按钮保存生效"}
              </span>
            )}
          </div>

          <div className="shrink-0">
            {tab === "accounts" && (
              <button
                type="button"
                onClick={onClose}
                className="h-[30px] px-4 rounded-md border text-[12px] font-medium text-[var(--text-primary)] hover:bg-[var(--bg-hover)] cursor-pointer"
                style={{ borderColor: "var(--border-control)" }}
              >
                完成
              </button>
            )}
            {tab === "network" && (
              <button
                type="button"
                onClick={handleSaveProxy}
                disabled={busy !== "" || !config}
                className="h-[30px] px-4 rounded-md text-[12px] font-medium text-white disabled:opacity-40 cursor-pointer"
                style={{ backgroundColor: "var(--accent)" }}
              >
                应用网络设置
              </button>
            )}
            {tab === "sync" && (
              <button
                type="button"
                onClick={handleSaveGeneral}
                disabled={busy !== "" || !config}
                className="h-[30px] px-4 rounded-md text-[12px] font-medium text-white disabled:opacity-40 cursor-pointer"
                style={{ backgroundColor: "var(--accent)" }}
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

const TabButton: React.FC<{
  active: boolean;
  icon: React.ReactNode;
  label: string;
  onClick: () => void;
}> = ({ active, icon, label, onClick }) => (
  <button
    type="button"
    onClick={onClick}
    className="h-[26px] w-full rounded-md text-[12px] font-medium inline-flex items-center justify-center gap-1.5 transition-colors cursor-pointer"
    style={{
      backgroundColor: active ? "var(--bg-active)" : "transparent",
      color: active ? "var(--accent)" : "var(--text-secondary)",
    }}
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
  <div className="py-3 first:pt-0 flex items-center justify-between gap-4">
    <div className="min-w-0">
      <div className="text-[12.5px] font-medium">{title}</div>
      <div className="text-[11.5px] text-[var(--text-tertiary)]">
        {subtitle}
      </div>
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
      <span className="inline-flex items-center gap-1 text-[11.5px] text-emerald-600 dark:text-emerald-400 shrink-0">
        <CheckCircle2 className="w-3.5 h-3.5" />
        已连接
      </span>
    );
  }
  if (status.error) {
    return (
      <span className="inline-flex items-center gap-1 text-[11.5px] text-red-600 dark:text-red-400 shrink-0">
        <XCircle className="w-3.5 h-3.5" />
        异常
      </span>
    );
  }
  return (
    <span className="text-[11.5px] text-amber-600 dark:text-amber-400 shrink-0">
      待校验
    </span>
  );
};
