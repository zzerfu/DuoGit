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
| **macOS** | ✅ 已支持（v0.1.0 首版） | Apple Silicon (`arm64`)，macOS 12.0+，非沙盒 `.app` / `.dmg` |
| **Windows** | 🚧 计划中 | 底层已按跨平台分层设计，Windows 版本将在后续版本支持 |

> **下载安装**：前往 [Releases](https://github.com/zzerfu/DuoGit/releases) 下载 `DuoGit-0.1.0-arm64.dmg`。  
> 首次打开若遇到 macOS 提示“无法验证开发者”，可在终端执行：
> ```bash
> xattr -cr /Applications/DuoGit.app
> ```

---

## 核心特性

- **双端严格网络隔离**
  - **GitHub 端**：支持独立配置 HTTP / SOCKS5 代理，或自动识别 macOS 系统代理（含 `scutil --proxy` 解析），同时作用于 REST API、Release 附件下载与 `git` 拉取命令。
  - **Gitee 端**：HTTP Client 显式设置 `Proxy: nil`，Git 推送显式清空全部代理环境变量并传入 `-c http.proxy= -c https.proxy=`，始终强制直连，互不干扰。
- **凭证安全存储**
  - GitHub PAT 与 Gitee Private Token 统一通过系统钥匙串（macOS Keychain / `go-keyring`）托管，绝不落盘明文文件，日志流自动脱敏，跨主机重定向自动剥离 `Authorization` 请求头。
- **双边仓库对照面板**
  - 并发拉取双边仓库全部分页，自动按同名/自定义路径配对，并计算 `仅在 GitHub` / `代码落后` / `缺少 Release` / `存在超限风险` / `已完全同步` 等状态标签；支持筛选、搜索、单仓同步与批量同步。
- **系统 Git 镜像引擎（Bare 缓存池）**
  - 基于本机 `git` CLI（`git clone --mirror` / `git fetch --prune` / `git push --mirror`）完整镜像全部分支与 Tags，自动建仓（默认私有）并同步仓库描述等元数据；推送前自动预检 Gitee 单文件 50MB 限制。
- **历史 Release 与多线程附件同步**
  - 按 `tag_name` 精确比对双边 Releases 与二进制附件，支持从最新版本开始串行同步（相邻写操作节流 1.5–2.0s）与已有 Release 增量补传。
  - 支持 **HTTP Range 动态分片多线程下载**（默认 4 线程，可在设置中调整 1–16 线程，服务端不支持 Range 时无损回退单流）、单分片自动重试与流式上传。
  - 内置 100MB 单附件与 1GB 单仓总附件预检，支持「跳过超限附件，仅同步 Release Notes」。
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
