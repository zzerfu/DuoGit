package gitexec

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"duogit/internal/domain"
)

func runLocalGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func TestBarePool_CloneFetchPruneAndMirrorPush_StripsPullRefs(t *testing.T) {
	tmp := t.TempDir()
	srcWork := filepath.Join(tmp, "src-work")
	srcBare := filepath.Join(tmp, "src.git")
	dstBare := filepath.Join(tmp, "dst.git")
	poolDir := filepath.Join(tmp, "pool")

	runLocalGit(t, "", "init", "--bare", srcBare)
	runLocalGit(t, "", "init", "--bare", dstBare)
	runLocalGit(t, "", "init", "-b", "main", srcWork)
	if err := os.WriteFile(filepath.Join(srcWork, "README.md"), []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	runLocalGit(t, srcWork, "add", ".")
	runLocalGit(t, srcWork, "commit", "-m", "initial")
	runLocalGit(t, srcWork, "tag", "v1.0.0")
	runLocalGit(t, srcWork, "checkout", "-b", "feat")
	if err := os.WriteFile(filepath.Join(srcWork, "feat.txt"), []byte("feature"), 0o644); err != nil {
		t.Fatal(err)
	}
	runLocalGit(t, srcWork, "add", ".")
	runLocalGit(t, srcWork, "commit", "-m", "feat commit")
	runLocalGit(t, srcWork, "remote", "add", "origin", srcBare)
	runLocalGit(t, srcWork, "push", "--all", "origin")
	runLocalGit(t, srcWork, "push", "--tags", "origin")

	// Inject a GitHub-style hidden PR ref on the source bare repo.
	featSHA := runLocalGit(t, srcBare, "rev-parse", "refs/heads/feat")
	runLocalGit(t, srcBare, "update-ref", "refs/pull/42/head", featSHA)

	pool := NewBarePool(poolDir, NewRunner())
	bareDir, err := pool.FetchMirror(context.Background(), "alice/demo", FetchOptions{
		SourceURL: srcBare,
		ProxyCfg:  domain.ProxyConfig{Mode: domain.ProxyNone},
	})
	if err != nil {
		t.Fatalf("FetchMirror clone failed: %v", err)
	}
	if err := pool.PushMirror(context.Background(), bareDir, PushOptions{TargetURL: dstBare}); err != nil {
		t.Fatalf("PushMirror failed: %v", err)
	}

	dstRefs := runLocalGit(t, dstBare, "for-each-ref", "--format=%(refname)")
	for _, want := range []string{"refs/heads/main", "refs/heads/feat", "refs/tags/v1.0.0"} {
		if !strings.Contains(dstRefs, want) {
			t.Errorf("expected %s on target, got:\n%s", want, dstRefs)
		}
	}
	if strings.Contains(dstRefs, "refs/pull/") {
		t.Fatalf("hidden refs/pull/* must be stripped before push, got:\n%s", dstRefs)
	}

	// Delete feat branch and add v1.1.0 tag on source, then re-fetch & mirror push.
	runLocalGit(t, srcWork, "checkout", "main")
	runLocalGit(t, srcWork, "branch", "-D", "feat")
	runLocalGit(t, srcWork, "push", "origin", "--delete", "feat")
	runLocalGit(t, srcWork, "tag", "v1.1.0")
	runLocalGit(t, srcWork, "push", "origin", "v1.1.0")

	bareDir, err = pool.FetchMirror(context.Background(), "alice/demo", FetchOptions{
		SourceURL: srcBare,
		ProxyCfg:  domain.ProxyConfig{Mode: domain.ProxyNone},
	})
	if err != nil {
		t.Fatalf("FetchMirror update failed: %v", err)
	}
	if err := pool.PushMirror(context.Background(), bareDir, PushOptions{TargetURL: dstBare}); err != nil {
		t.Fatalf("PushMirror update failed: %v", err)
	}

	dstRefs = runLocalGit(t, dstBare, "for-each-ref", "--format=%(refname)")
	if strings.Contains(dstRefs, "refs/heads/feat") {
		t.Errorf("expected pruned branch refs/heads/feat removed on target, got:\n%s", dstRefs)
	}
	if !strings.Contains(dstRefs, "refs/tags/v1.1.0") {
		t.Errorf("expected new tag refs/tags/v1.1.0 on target, got:\n%s", dstRefs)
	}
}

func TestScanOversizedBlobs(t *testing.T) {
	tmp := t.TempDir()
	work := filepath.Join(tmp, "work")
	runLocalGit(t, "", "init", "-b", "main", work)
	if err := os.WriteFile(filepath.Join(work, "small.txt"), []byte("tiny"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "big.bin"), bytes.Repeat([]byte("A"), 4096), 0o644); err != nil {
		t.Fatal(err)
	}
	runLocalGit(t, work, "add", ".")
	runLocalGit(t, work, "commit", "-m", "add files")

	gitDir := filepath.Join(work, ".git")
	blobs, err := ScanOversizedBlobs(context.Background(), NewRunner(), gitDir, 1024)
	if err != nil {
		t.Fatalf("ScanOversizedBlobs failed: %v", err)
	}
	if len(blobs) != 1 || blobs[0].Path != "big.bin" || blobs[0].Size != 4096 {
		t.Fatalf("unexpected blobs: %+v", blobs)
	}

	empty, err := ScanOversizedBlobs(context.Background(), NewRunner(), gitDir, 8192)
	if err != nil || len(empty) != 0 {
		t.Fatalf("expected no oversized blobs under 8192 limit, got %+v err=%v", empty, err)
	}
}

func TestRedactSecretsAndHTTPSAuthEnv(t *testing.T) {
	token := "ghp_super+secret/value=123"
	env, secrets := BuildHTTPSAuthEnv([]string{"PATH=/usr/bin", "GIT_CONFIG_COUNT=9", "GIT_CONFIG_KEY_0=old"}, "github.com", "alice", token)

	joined := strings.Join(env, "\n")
	if strings.Contains(joined, "GIT_CONFIG_COUNT=9") || strings.Contains(joined, "old") {
		t.Fatalf("expected previous GIT_CONFIG_* vars stripped, got:\n%s", joined)
	}
	if !strings.Contains(joined, "GIT_TERMINAL_PROMPT=0") {
		t.Fatalf("expected GIT_TERMINAL_PROMPT=0")
	}
	if !strings.Contains(joined, "GIT_CONFIG_KEY_0=credential.helper") || !strings.Contains(joined, "GIT_CONFIG_VALUE_0=") {
		t.Fatalf("expected credential.helper disabled, got:\n%s", joined)
	}
	if !strings.Contains(joined, "http.https://github.com/.extraHeader") {
		t.Fatalf("expected host-scoped extraHeader, got:\n%s", joined)
	}

	sample := "error with raw=" + token + " escaped=" + "ghp_super%2Bsecret%2Fvalue%3D123" + " b64=" + secrets[1]
	redacted := RedactSecrets(sample, secrets)
	if strings.Contains(redacted, token) || strings.Contains(redacted, secrets[1]) || strings.Contains(redacted, "ghp_super%2B") {
		t.Fatalf("secret leaked after redaction: %s", redacted)
	}
}

func TestParseGitStderr(t *testing.T) {
	cases := []struct {
		name   string
		stderr string
		want   error
	}{
		{"file limit", "remote: error: File size limit exceeded (50MB)", domain.ErrFileTooLarge},
		{"repo quota", "remote: repository size exceeds the maximum size", domain.ErrRepoLimitExceeded},
		{"auth", "fatal: Authentication failed for 'https://gitee.com/a/b.git'", domain.ErrUnauthorized},
		{"ssh auth", "Permission denied (publickey).", domain.ErrUnauthorized},
		{"not found", "ERROR: Repository not found.", domain.ErrNotFound},
		{"protected", "remote: [rejected] main -> main (pre-receive hook declined)", domain.ErrGitPushRejected},
		{"network", "fatal: unable to access: Failed to connect to gitee.com port 443", domain.ErrGitPushRejected},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			appErr := ParseGitStderr("push", tc.stderr, errors.New("exit 1"))
			if !errors.Is(appErr, tc.want) {
				t.Fatalf("expected %v, got %v", tc.want, appErr)
			}
			if appErr.UserHint == "" {
				t.Fatalf("expected non-empty UserHint for %s", tc.name)
			}
		})
	}
}

func TestRunner_ContextCancelKillsProcessGroup(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer cancel()

	// Use `sh` via Runner.GitBin to reliably simulate a hanging subprocess tree.
	runner := &Runner{GitBin: "sh"}
	start := time.Now()
	_, err := runner.Run(ctx, RunOptions{}, "-c", "sleep 30")
	elapsed := time.Since(start)

	if !errors.Is(err, domain.ErrCancelled) {
		t.Fatalf("expected ErrCancelled, got %v", err)
	}
	if elapsed > 3*time.Second {
		t.Fatalf("expected prompt cancellation, took %v", elapsed)
	}
}
