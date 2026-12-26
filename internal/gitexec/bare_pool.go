package gitexec

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"duogit/internal/domain"
	"duogit/internal/proxy"
)

// FetchOptions configures mirroring a repository from GitHub into the local bare cache pool.
type FetchOptions struct {
	SourceURL string
	ProxyCfg  domain.ProxyConfig
	AuthHost  string
	Username  string
	Token     string
	OnLog     LogFunc
}

// PushOptions configures pushing a local bare mirror to Gitee using Gitee's own isolated proxy settings.
type PushOptions struct {
	TargetURL string
	ProxyCfg  domain.ProxyConfig
	AuthHost  string
	Username  string
	Token     string
	OnLog     LogFunc
}

// BarePool manages bare mirror repositories on disk with per-repo concurrency locks.
type BarePool struct {
	BaseDir string
	Runner  *Runner

	mu        sync.Mutex
	repoLocks map[string]*sync.Mutex
}

// NewBarePool creates a BarePool rooted at baseDir.
func NewBarePool(baseDir string, runner *Runner) *BarePool {
	if runner == nil {
		runner = NewRunner()
	}
	return &BarePool{
		BaseDir:   baseDir,
		Runner:    runner,
		repoLocks: make(map[string]*sync.Mutex),
	}
}

func (p *BarePool) lockRepo(key string) func() {
	p.mu.Lock()
	m, ok := p.repoLocks[key]
	if !ok {
		m = &sync.Mutex{}
		p.repoLocks[key] = m
	}
	p.mu.Unlock()
	m.Lock()
	return m.Unlock
}

// RepoDir returns the sanitized bare repository path for repoKey.
func (p *BarePool) RepoDir(repoKey string) string {
	safe := strings.TrimSpace(repoKey)
	safe = strings.ReplaceAll(safe, "..", "_")
	safe = strings.ReplaceAll(safe, "\\", "_")
	safe = strings.ReplaceAll(safe, "/", "__")
	safe = strings.ReplaceAll(safe, ":", "_")
	if safe == "" {
		safe = "repo"
	}
	return filepath.Join(p.BaseDir, "repos", safe+".git")
}

// FetchMirror clones (--mirror) or updates (fetch --prune) a repository into the local bare pool.
// Non-branch/tag refs such as GitHub's hidden refs/pull/* are stripped so Gitee pushes succeed.
func (p *BarePool) FetchMirror(ctx context.Context, repoKey string, opts FetchOptions) (string, error) {
	unlock := p.lockRepo(repoKey)
	defer unlock()

	bareDir := p.RepoDir(repoKey)
	if err := os.MkdirAll(filepath.Dir(bareDir), 0o700); err != nil {
		return "", fmt.Errorf("create bare pool directory: %w", err)
	}

	env, proxyArgs, err := proxy.BuildGitHubGitEnv(os.Environ(), opts.ProxyCfg)
	if err != nil {
		return "", err
	}

	var secrets []string
	if isHTTPURL(opts.SourceURL) {
		env, secrets = BuildHTTPSAuthEnv(env, opts.AuthHost, opts.Username, opts.Token)
	} else {
		env, _ = BuildHTTPSAuthEnv(env, "", "", "")
	}

	runOpts := RunOptions{
		Env:     env,
		Secrets: secrets,
		OnLog:   opts.OnLog,
	}

	headFile := filepath.Join(bareDir, "HEAD")
	if _, statErr := os.Stat(headFile); statErr != nil {
		// Remove any stale partial directory before fresh mirror clone.
		_ = os.RemoveAll(bareDir)
		args := append([]string{}, proxyArgs...)
		args = append(args, "clone", "--mirror", "--progress", opts.SourceURL, bareDir)
		res, runErr := p.Runner.Run(ctx, runOpts, args...)
		if runErr != nil {
			_ = os.RemoveAll(bareDir)
			return "", ParseGitStderr("clone", res.Stderr, runErr)
		}
	} else {
		if _, setErr := p.Runner.Run(ctx, runOpts, "--git-dir", bareDir, "remote", "set-url", "origin", opts.SourceURL); setErr != nil {
			return "", setErr
		}
		if err := p.configureMirrorRefspecs(ctx, bareDir, runOpts); err != nil {
			return "", err
		}
		args := append([]string{}, proxyArgs...)
		args = append(args, "--git-dir", bareDir, "fetch", "--prune", "--progress", "origin")
		res, runErr := p.Runner.Run(ctx, runOpts, args...)
		if runErr != nil {
			return "", ParseGitStderr("fetch", res.Stderr, runErr)
		}
	}

	if err := p.configureMirrorRefspecs(ctx, bareDir, runOpts); err != nil {
		return "", err
	}
	if err := p.stripHiddenRefs(ctx, bareDir); err != nil {
		return "", err
	}
	return bareDir, nil
}

// ScanOversizedBlobs scans the local bare repository for blobs strictly exceeding maxBytes.
func (p *BarePool) ScanOversizedBlobs(ctx context.Context, bareDir string, maxBytes int64) ([]domain.OversizedBlob, error) {
	return ScanOversizedBlobs(ctx, p.Runner, bareDir, maxBytes)
}

// PushMirror pushes all branches and tags from bareDir to Gitee with all proxy variables
// stripped and ephemeral HTTPS auth (or ~/.ssh for SSH URLs).
func (p *BarePool) PushMirror(ctx context.Context, bareDir string, opts PushOptions) error {
	if err := p.stripHiddenRefs(ctx, bareDir); err != nil {
		return err
	}

	refsRes, err := p.Runner.Run(ctx, RunOptions{}, "--git-dir", bareDir, "for-each-ref", "--format=%(refname)", "refs/heads", "refs/tags")
	if err != nil {
		return err
	}
	if strings.TrimSpace(refsRes.Stdout) == "" {
		if opts.OnLog != nil {
			opts.OnLog("stdout", "源仓库为空（无分支或标签），跳过镜像推送。")
		}
		return nil
	}

	// Apply Gitee's own isolated proxy config (defaults to ProxyNone / direct).
	env, proxyArgs, err := proxy.BuildGiteeGitEnvWithProxy(os.Environ(), opts.ProxyCfg)
	if err != nil {
		return err
	}
	var secrets []string
	if isHTTPURL(opts.TargetURL) {
		env, secrets = BuildHTTPSAuthEnv(env, opts.AuthHost, opts.Username, opts.Token)
	} else {
		env, _ = BuildHTTPSAuthEnv(env, "", "", "")
	}

	args := append([]string{}, proxyArgs...)
	args = append(args, "--git-dir", bareDir, "push", "--mirror", "--progress", opts.TargetURL)
	res, runErr := p.Runner.Run(ctx, RunOptions{
		Env:     env,
		Secrets: secrets,
		OnLog:   opts.OnLog,
	}, args...)
	if runErr != nil {
		return ParseGitStderr("push", res.Stderr, runErr)
	}
	return nil
}

// configureMirrorRefspecs restricts future fetches to branches and tags only so
// hidden refs like refs/pull/* are never fetched into the mirror cache.
func (p *BarePool) configureMirrorRefspecs(ctx context.Context, bareDir string, opts RunOptions) error {
	if _, err := p.Runner.Run(ctx, opts, "--git-dir", bareDir, "config", "--replace-all", "remote.origin.fetch", "+refs/heads/*:refs/heads/*"); err != nil {
		return err
	}
	if _, err := p.Runner.Run(ctx, opts, "--git-dir", bareDir, "config", "--add", "remote.origin.fetch", "+refs/tags/*:refs/tags/*"); err != nil {
		return err
	}
	return nil
}

// stripHiddenRefs deletes any refs outside refs/heads/* and refs/tags/* (such as refs/pull/*)
// using a single batched git update-ref --stdin call.
func (p *BarePool) stripHiddenRefs(ctx context.Context, bareDir string) error {
	res, err := p.Runner.Run(ctx, RunOptions{}, "--git-dir", bareDir, "for-each-ref", "--format=%(refname)")
	if err != nil {
		return err
	}
	var cmds bytes.Buffer
	for _, line := range strings.Split(res.Stdout, "\n") {
		ref := strings.TrimSpace(line)
		if ref == "" {
			continue
		}
		if strings.HasPrefix(ref, "refs/heads/") || strings.HasPrefix(ref, "refs/tags/") {
			continue
		}
		fmt.Fprintf(&cmds, "delete %s\n", ref)
	}
	if cmds.Len() == 0 {
		return nil
	}

	cmd := exec.CommandContext(ctx, p.Runner.gitBinary(), "--git-dir", bareDir, "update-ref", "--stdin")
	configureProcessGroup(cmd)
	cmd.Stdin = bytes.NewReader(cmds.Bytes())
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return domain.ErrCancelled
		}
		return fmt.Errorf("strip hidden refs failed: %w (%s)", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

func isHTTPURL(raw string) bool {
	low := strings.ToLower(strings.TrimSpace(raw))
	return strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://")
}
