<p align="center">
  <img src="build/appicon.png" width="112" height="112" alt="DuoGit Logo" />
</p>

<h1 align="center">DuoGit</h1>

<p align="center">
  纯本地运行的 GitHub ↔ Gitee 仓库与 Release 镜像同步桌面工具<br/>
  无中转服务端 · 双端独立网络隔离 · 钥匙串安全托管凭证
</p>

---

## 平台支持

| 平台 | 状态 | 说明 |
| --- | --- | --- |
| **macOS** | ✅ 已支持（最新 v0.1.2） | Apple Silicon (`arm64`)，macOS 12.0+，非沙盒 `.app` / `.dmg` |
| **Windows** | ✅ 已支持（最新 v0.1.2） | `x86_64 (amd64)` 单文件便携版 `.exe`，Windows 10/11（需 WebView2 Runtime 与本机 Git） |

> **下载安装**：前往 [Releases](https://github.com/zzerfu/DuoGit/releases) 下载 `DuoGit-0.1.2-arm64.dmg`（macOS）或 `DuoGit-0.1.2-windows-x64-portable.exe`（Windows 便携版）。  
> 首次打开若遇到 macOS 提示“无法验证开发者”，可在终端执行：
> ```bash
> xattr -cr /Applications/DuoGit.app
> ```

---

## 核心特性

- **双端严格网络隔离（GitHub / Gitee 均支持独立代理）**
  - **GitHub 端**：默认跟随 macOS 系统代理（含 `scutil --proxy` 解析），也可独立配置 HTTP / SOCKS5 代理或直连，统一作用于 API、Release 附件下载与 `git` 拉取。
  - **Gitee 端**：默认强制直连（HTTP `Proxy: nil` + 清空 Git 代理变量），同时支持独立配置系统代理 / HTTP / SOCKS5 代理，与 GitHub 网络栈完全隔离、互不干扰。
- **凭证安全存储**
  - GitHub PAT 与 Gitee Private Token 统一通过系统钥匙串（macOS Keychain / `go-keyring`）托管，绝不落盘明文文件，日志流自动脱敏，跨主机重定向自动剥离 `Authorization` 请求头。
- **双边仓库对照与快速管理**
  - 并发拉取双边仓库全部分页，自动按同名/自定义路径配对，支持筛选、搜索、排除仓库（排除后禁止勾选与同步）、单仓与批量一键同步。
  - 悬浮详情抽屉支持双边快速编辑仓库名称、About（简介/主页/可见性）、README 文档与 Releases 发行说明，以及删除仓库与删除 Release（含二次确认）。
- **系统 Git 镜像引擎（Bare 缓存池）**
  - 基于本机 `git` CLI（`git clone --mirror` / `git fetch --prune` / `git push --mirror`）完整镜像全部分支与 Tags，自动建仓支持选择「私有 / 公开 / 跟随另一仓库」，推送前自动预检 Gitee 单文件 50MB 限制。
- **历史 Release、多线程下载与超 100MB 分卷压缩**
  - 按 `tag_name` 精确比对双边 Releases 与二进制附件，从最新版本开始串行同步（相邻写操作节流 1.5–2.0s）并支持已有 Release 增量补传。
  - 支持 **HTTP Range 动态分片多线程下载**（默认 4 线程，可配置 1–16 线程，不支持 Range 时自动回退单流）与流式上传。
  - 针对 Gitee 单附件 100MB 上限，支持在设置页与单仓抽屉选择 **自动分卷压缩（95MB/卷，支持断点续传）** 或 **跳过超限附件**。
- **有界任务队列与可视化终端日志**
  - Git 并发 `<= 2`、Gitee 写 API 并发 `<= 2`，支持单任务取消（进程组级终止）、全局暂停/恢复、原地重试以及实时脱敏日志抽屉。

---

## 技术栈与架构分层

- **后端**：Go 1.26+ · Wails v3 · `go-keyring` · 系统 `git` CLI
- **前端**：React · TypeScript · Tailwind CSS（跟随系统浅色/深色模式）
- **模块边界**：
  ```text
  main.go -> internal/service -> internal/syncer -> {github, gitee, gitexec, store, proxy} -> internal/domain
  ```
  核心业务逻辑完全与 GUI 解耦，可独立运行单元测试。

---

## 本地开发与构建（macOS）

### 前置依赖
- Go 1.26+
- Node.js 20+ / npm
- Wails v3 CLI (`wails3`)
- Git

### 运行测试
```bash
go vet ./...
go test -race ./...
```

### 打包 macOS `.app` 与 `.dmg`
```bash
# 打包 .app（自动递增 build/BUILD_NUMBER 与 CFBundleVersion）
wails3 task darwin:package

# 生成 .dmg
wails3 task darwin:create:dmg
```

---

## License

[MIT](./LICENSE) © 2026 zzerfu
