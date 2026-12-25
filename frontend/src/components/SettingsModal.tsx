import React, { useEffect, useState } from "react";
import {
  CheckCircle2,
  ShieldCheck,
  X,
  XCircle,
  Loader2,
} from "lucide-react";
import {
  AccountStatus,
  AppConfig,
  GitTransport,
  ProxyConfig,
  ProxyMode,
} from "../../bindings/duogit/internal/domain/models";
import {
  ClearToken,
  GetAccountOverview,
  GetAppConfig,
  SaveAppConfig,
  SaveGiteeToken,
  SaveGitHubToken,
  SaveProxyConfig,
  TestConnection,
} from "../../bindings/duogit/internal/service/accountservice";
import { extractErrorMessage } from "../utils/format";

interface SettingsModalProps {
  open: boolean;
  onClose: () => void;
  onUpdated: () => void;
}

export const SettingsModal: React.FC<SettingsModalProps> = ({
  open,
  onClose,
  onUpdated,
}) => {
  const [ghToken, setGhToken] = useState("");
  const [gtToken, setGtToken] = useState("");
  const [ghStatus, setGhStatus] = useState<AccountStatus | null>(null);
  const [gtStatus, setGtStatus] = useState<AccountStatus | null>(null);
  const [config, setConfig] = useState<AppConfig | null>(null);
  const [busy, setBusy] = useState<string>("");
  const [feedback, setFeedback] = useState<{ type: "ok" | "err"; text: string } | null>(null);

  useEffect(() => {
    if (!open) return;
    setFeedback(null);
    void (async () => {
      try {
        const [ov, cfg] = await Promise.all([GetAccountOverview(), GetAppConfig()]);
        setGhStatus(ov.github);
        setGtStatus(ov.gitee);
        setConfig(cfg);
      } catch (err) {
        setFeedback({ type: "err", text: extractErrorMessage(err) });
      }
    })();
  }, [open]);

  if (!open) return null;

  const updateProxy = (patch: Partial<ProxyConfig>) => {
    if (!config) return;
    setConfig(
      new AppConfig({
        ...config,
        githubProxy: new ProxyConfig({ ...config.githubProxy, ...patch }),
      }),
    );
  };

  const handleSaveProxy = async () => {
    if (!config) return;
    setBusy("proxy");
    setFeedback(null);
    try {
      await SaveProxyConfig(config.githubProxy);
      setFeedback({ type: "ok", text: "GitHub 独立代理配置已保存（Gitee 始终保持直连）" });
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
          ? `GitHub PAT 已存入钥匙串并校验成功（@${st.username}）`
          : st.errorHint || st.error || "GitHub 连接校验失败",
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
      const st = await SaveGiteeToken(gtToken.trim());
      setGtStatus(st);
      setGtToken("");
      setFeedback({
        type: st.connected ? "ok" : "err",
        text: st.connected
          ? `Gitee 令牌已存入钥匙串并校验成功（@${st.username}）`
          : st.errorHint || st.error || "Gitee 连接校验失败",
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
          ? `${platform === "github" ? "GitHub" : "Gitee"} 连通正常（延迟 ${st.latencyMs ?? 0}ms）`
          : st.errorHint || st.error || "连通性测试失败",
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
        setGhStatus(new AccountStatus({ platform: "github" as any, configured: false }));
      } else {
        setGtStatus(new AccountStatus({ platform: "gitee" as any, configured: false }));
      }
      setFeedback({ type: "ok", text: `已从钥匙串清除 ${platform} 凭证` });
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
      setFeedback({ type: "ok", text: "常规设置已保存" });
      onUpdated();
    } catch (err) {
      setFeedback({ type: "err", text: extractErrorMessage(err) });
    } finally {
      setBusy("");
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/35 backdrop-blur-[2px] p-4">
      <div
        className="w-full max-w-2xl max-h-[86vh] rounded-xl border shadow-2xl flex flex-col overflow-hidden"
        style={{
          backgroundColor: "var(--bg-surface)",
          borderColor: "var(--border-strong)",
        }}
      >
        <div
          className="h-12 px-5 border-b flex items-center justify-between shrink-0"
          style={{ borderColor: "var(--border-subtle)" }}
        >
          <div>
            <h2 className="text-[14px] font-semibold">账号、代理与偏好设置</h2>
          </div>
          <button
            onClick={onClose}
            className="h-7 w-7 rounded-md flex items-center justify-center hover:bg-[var(--bg-hover)] text-[var(--text-secondary)] cursor-pointer"
          >
            <X className="w-4 h-4" />
          </button>
        </div>

        <div className="flex-1 overflow-y-auto p-5 space-y-5">
          <div className="text-[11.5px] flex items-center gap-1.5 text-[var(--text-secondary)] px-3 py-2 rounded-md border" style={{ borderColor: "var(--border-subtle)", backgroundColor: "var(--bg-canvas)" }}>
            <ShieldCheck className="w-4 h-4 text-emerald-600 dark:text-emerald-400 shrink-0" />
            <span>
              GitHub PAT 与 Gitee 私人令牌仅通过 macOS 钥匙串（Keychain）安全存储，永不写入明文 JSON 配置文件。
            </span>
          </div>

          {feedback && (
            <div
              className={`px-3 py-2 rounded-md border text-[12px] ${
                feedback.type === "ok"
                  ? "border-emerald-500/25 bg-emerald-500/8 text-emerald-700 dark:text-emerald-300"
                  : "border-red-500/25 bg-red-500/8 text-red-700 dark:text-red-300"
              }`}
            >
              {feedback.text}
            </div>
          )}

          {/* GitHub Section */}
          <section
            className="p-4 rounded-lg border space-y-3"
            style={{ borderColor: "var(--border-subtle)" }}
          >
            <div className="flex items-center justify-between">
              <h3 className="text-[13px] font-semibold">GitHub 账号与独立代理</h3>
              <StatusBadge status={ghStatus} />
            </div>

            {ghStatus?.connected && (
              <div className="text-[11.5px] text-[var(--text-secondary)] space-y-0.5">
                <div>
                  用户：<span className="font-medium text-[var(--text-primary)]">@{ghStatus.username}</span>
                  {ghStatus.latencyMs != null && <span className="ml-2 text-[var(--text-tertiary)]">延迟 {ghStatus.latencyMs}ms</span>}
                </div>
                {ghStatus.scopes && ghStatus.scopes.length > 0 ? (
                  <div>权限范围：{ghStatus.scopes.join(", ")}</div>
                ) : (
                  ghStatus.scopeNote && <div className="text-[var(--text-tertiary)]">{ghStatus.scopeNote}</div>
                )}
              </div>
            )}

            <div className="flex gap-2">
              <input
                type="password"
                value={ghToken}
                onChange={(e) => setGhToken(e.target.value)}
                placeholder={ghStatus?.configured ? "已保存在钥匙串，输入新 PAT 可覆盖" : "粘贴 GitHub Personal Access Token (ghp_... / github_pat_...)"}
                className="flex-1 h-8 px-2.5 rounded-md border text-[12px] outline-none focus:border-[var(--accent)]"
                style={{
                  backgroundColor: "var(--bg-canvas)",
                  borderColor: "var(--border-subtle)",
                }}
              />
              <button
                onClick={handleSaveGH}
                disabled={busy !== "" || !ghToken.trim()}
                className="h-8 px-3 rounded-md text-[12px] font-medium text-white disabled:opacity-45 cursor-pointer flex items-center gap-1"
                style={{ backgroundColor: "var(--accent)" }}
              >
                {busy === "gh-save" && <Loader2 className="w-3 h-3 animate-spin" />}
                保存并校验
              </button>
              <button
                onClick={() => handleTest("github")}
                disabled={busy !== "" || !ghStatus?.configured}
                className="h-8 px-2.5 rounded-md border text-[12px] hover:bg-[var(--bg-hover)] disabled:opacity-45 cursor-pointer"
                style={{ borderColor: "var(--border-subtle)" }}
              >
                测试
              </button>
              {ghStatus?.configured && (
                <button
                  onClick={() => handleClear("github")}
                  disabled={busy !== ""}
                  className="h-8 px-2.5 rounded-md border text-[12px] text-red-600 dark:text-red-400 hover:bg-red-500/8 disabled:opacity-45 cursor-pointer"
                  style={{ borderColor: "var(--border-subtle)" }}
                >
                  清除
                </button>
              )}
            </div>

            {/* GitHub Proxy */}
            {config && (
              <div className="pt-2 border-t space-y-2" style={{ borderColor: "var(--border-subtle)" }}>
                <div className="text-[11.5px] font-medium text-[var(--text-secondary)]">
                  GitHub 专用代理（仅作用于 GitHub API 与 Git 拉取）
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  <select
                    value={config.githubProxy.mode}
                    onChange={(e) => updateProxy({ mode: e.target.value as ProxyMode })}
                    className="h-8 px-2 rounded-md border text-[12px] outline-none"
                    style={{
                      backgroundColor: "var(--bg-canvas)",
                      borderColor: "var(--border-subtle)",
                    }}
                  >
                    <option value={ProxyMode.ProxySystem}>跟随系统代理</option>
                    <option value={ProxyMode.ProxyHTTP}>HTTP 代理</option>
                    <option value={ProxyMode.ProxySOCKS5}>SOCKS5 代理</option>
                    <option value={ProxyMode.ProxyNone}>直连（不使用代理）</option>
                  </select>

                  {(config.githubProxy.mode === ProxyMode.ProxyHTTP ||
                    config.githubProxy.mode === ProxyMode.ProxySOCKS5) && (
                    <input
                      type="text"
                      value={config.githubProxy.address}
                      onChange={(e) => updateProxy({ address: e.target.value })}
                      placeholder={
                        config.githubProxy.mode === ProxyMode.ProxySOCKS5
                          ? "socks5://127.0.0.1:1080"
                          : "http://127.0.0.1:7890"
                      }
                      className="flex-1 min-w-[200px] h-8 px-2.5 rounded-md border text-[12px] outline-none focus:border-[var(--accent)]"
                      style={{
                        backgroundColor: "var(--bg-canvas)",
                        borderColor: "var(--border-subtle)",
                      }}
                    />
                  )}

                  <button
                    onClick={handleSaveProxy}
                    disabled={busy !== ""}
                    className="h-8 px-3 rounded-md border text-[12px] hover:bg-[var(--bg-hover)] disabled:opacity-45 cursor-pointer"
                    style={{ borderColor: "var(--border-subtle)" }}
                  >
                    应用代理
                  </button>
                </div>
              </div>
            )}
          </section>

          {/* Gitee Section */}
          <section
            className="p-4 rounded-lg border space-y-3"
            style={{ borderColor: "var(--border-subtle)" }}
          >
            <div className="flex items-center justify-between">
              <div className="flex items-center gap-2">
                <h3 className="text-[13px] font-semibold">Gitee 账号</h3>
                <span className="text-[10.5px] px-1.5 py-0.5 rounded border bg-emerald-500/8 text-emerald-700 border-emerald-500/20 dark:text-emerald-300 dark:border-emerald-400/25">
                  强制直连（Proxy: nil）
                </span>
              </div>
              <StatusBadge status={gtStatus} />
            </div>

            {gtStatus?.connected && (
              <div className="text-[11.5px] text-[var(--text-secondary)]">
                用户：<span className="font-medium text-[var(--text-primary)]">@{gtStatus.username}</span>
                {gtStatus.name ? ` (${gtStatus.name})` : ""}
                {gtStatus.latencyMs != null && <span className="ml-2 text-[var(--text-tertiary)]">延迟 {gtStatus.latencyMs}ms</span>}
              </div>
            )}

            <div className="flex gap-2">
              <input
                type="password"
                value={gtToken}
                onChange={(e) => setGtToken(e.target.value)}
                placeholder={gtStatus?.configured ? "已保存在钥匙串，输入新令牌可覆盖" : "粘贴 Gitee Private Token（需 projects / user_info 权限）"}
                className="flex-1 h-8 px-2.5 rounded-md border text-[12px] outline-none focus:border-[var(--accent)]"
                style={{
                  backgroundColor: "var(--bg-canvas)",
                  borderColor: "var(--border-subtle)",
                }}
              />
              <button
                onClick={handleSaveGT}
                disabled={busy !== "" || !gtToken.trim()}
                className="h-8 px-3 rounded-md text-[12px] font-medium text-white disabled:opacity-45 cursor-pointer flex items-center gap-1"
                style={{ backgroundColor: "var(--accent)" }}
              >
                {busy === "gt-save" && <Loader2 className="w-3 h-3 animate-spin" />}
                保存并校验
              </button>
              <button
                onClick={() => handleTest("gitee")}
                disabled={busy !== "" || !gtStatus?.configured}
                className="h-8 px-2.5 rounded-md border text-[12px] hover:bg-[var(--bg-hover)] disabled:opacity-45 cursor-pointer"
                style={{ borderColor: "var(--border-subtle)" }}
              >
                测试
              </button>
              {gtStatus?.configured && (
                <button
                  onClick={() => handleClear("gitee")}
                  disabled={busy !== ""}
                  className="h-8 px-2.5 rounded-md border text-[12px] text-red-600 dark:text-red-400 hover:bg-red-500/8 disabled:opacity-45 cursor-pointer"
                  style={{ borderColor: "var(--border-subtle)" }}
                >
                  清除
                </button>
              )}
            </div>
          </section>

            {/* General Preferences */}
          {config && (
            <section
              className="p-4 rounded-lg border space-y-3"
              style={{ borderColor: "var(--border-subtle)" }}
            >
              <h3 className="text-[13px] font-semibold">同步偏好与缓存</h3>
              <div className="grid grid-cols-2 gap-3">
                <label className="block space-y-1">
                  <span className="text-[11.5px] text-[var(--text-secondary)]">Git 传输协议</span>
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
                    className="w-full h-8 px-2 rounded-md border text-[12px] outline-none"
                    style={{
                      backgroundColor: "var(--bg-canvas)",
                      borderColor: "var(--border-subtle)",
                    }}
                  >
                    <option value={GitTransport.TransportHTTPS}>HTTPS（推荐，环境变量临时注入 Token）</option>
                    <option value={GitTransport.TransportSSH}>SSH（复用本机 ~/.ssh）</option>
                  </select>
                </label>

                <label className="block space-y-1">
                  <span className="text-[11.5px] text-[var(--text-secondary)]">Release 下载并发线程</span>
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
                    className="w-full h-8 px-2 rounded-md border text-[12px] outline-none"
                    style={{
                      backgroundColor: "var(--bg-canvas)",
                      borderColor: "var(--border-subtle)",
                    }}
                  >
                    <option value={1}>1 线程（单连接流式）</option>
                    <option value={2}>2 线程</option>
                    <option value={4}>4 线程（推荐）</option>
                    <option value={8}>8 线程</option>
                    <option value={16}>16 线程</option>
                  </select>
                </label>

                <label className="block space-y-1 col-span-2">
                  <span className="text-[11.5px] text-[var(--text-secondary)]">Bare 缓存目录</span>
                  <input
                    type="text"
                    value={config.cacheDir}
                    onChange={(e) =>
                      setConfig(new AppConfig({ ...config, cacheDir: e.target.value }))
                    }
                    className="w-full h-8 px-2.5 rounded-md border text-[12px] outline-none focus:border-[var(--accent)]"
                    style={{
                      backgroundColor: "var(--bg-canvas)",
                      borderColor: "var(--border-subtle)",
                    }}
                  />
                </label>
              </div>

              <div className="space-y-2 pt-1">
                <label className="flex items-center gap-2 text-[12px] cursor-pointer">
                  <input
                    type="checkbox"
                    checked={config.createPrivateRepo}
                    onChange={(e) =>
                      setConfig(
                        new AppConfig({
                          ...config,
                          createPrivateRepo: e.target.checked,
                        }),
                      )
                    }
                    className="rounded accent-[var(--accent)]"
                  />
                  <span>自动建仓时默认设为私有仓库</span>
                </label>
                <label className="flex items-center gap-2 text-[12px] cursor-pointer">
                  <input
                    type="checkbox"
                    checked={config.skipOversizedAssets}
                    onChange={(e) =>
                      setConfig(
                        new AppConfig({
                          ...config,
                          skipOversizedAssets: e.target.checked,
                        }),
                      )
                    }
                    className="rounded accent-[var(--accent)]"
                  />
                  <span>默认跳过超限附件（&gt;100MB 或总体积 &gt;1GB），仅同步 Release Notes</span>
                </label>
              </div>

              <div className="pt-1">
                <button
                  onClick={handleSaveGeneral}
                  disabled={busy !== ""}
                  className="h-8 px-3 rounded-md border text-[12px] font-medium hover:bg-[var(--bg-hover)] disabled:opacity-45 cursor-pointer"
                  style={{ borderColor: "var(--border-subtle)" }}
                >
                  保存偏好设置
                </button>
              </div>
            </section>
          )}
        </div>
      </div>
    </div>
  );
};

const StatusBadge: React.FC<{ status: AccountStatus | null }> = ({ status }) => {
  if (!status?.configured) {
    return <span className="text-[11px] text-[var(--text-tertiary)]">未配置</span>;
  }
  if (status.connected) {
    return (
      <span className="inline-flex items-center gap-1 text-[11px] text-emerald-700 dark:text-emerald-300">
        <CheckCircle2 className="w-3.5 h-3.5" />
        已连通
      </span>
    );
  }
  if (status.error) {
    return (
      <span className="inline-flex items-center gap-1 text-[11px] text-red-600 dark:text-red-400">
        <XCircle className="w-3.5 h-3.5" />
        异常
      </span>
    );
  }
  return <span className="text-[11px] text-amber-600 dark:text-amber-400">待校验</span>;
};
