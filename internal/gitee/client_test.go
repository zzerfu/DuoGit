package gitee

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"duogit/internal/domain"
)

func mustReadFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return b
}

func TestListRepos_TotalPagePagination(t *testing.T) {
	page1 := mustReadFixture(t, "repos_page1.json")
	page2 := mustReadFixture(t, "repos_page2.json")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("access_token") != "" {
			t.Errorf("token must not be sent in query string")
		}
		if r.Header.Get("Authorization") != "token gitee_secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Total-Page", "2")
		if r.URL.Query().Get("page") == "2" {
			_, _ = w.Write(page2)
			return
		}
		_, _ = w.Write(page1)
	}))
	defer srv.Close()

	repos, err := NewClient(srv.URL, "gitee_secret", srv.Client()).ListRepos(context.Background())
	if err != nil {
		t.Fatalf("ListRepos error: %v", err)
	}
	if len(repos) != 2 || repos[0].Path != "duogit-cli" || repos[1].Path != "notes" {
		t.Fatalf("unexpected repos: %+v", repos)
	}
}

func TestListRepos_FallbackStopWhenNoTotalPage(t *testing.T) {
	page1 := mustReadFixture(t, "repos_page1.json")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(page1)
	}))
	defer srv.Close()

	repos, err := NewClient(srv.URL, "tok", srv.Client()).ListRepos(context.Background())
	if err != nil || len(repos) != 1 {
		t.Fatalf("expected 1 repo stopping via len<perPage, got %d err=%v", len(repos), err)
	}
}

func TestCreateRepo_DefaultsAndHeaderAuth(t *testing.T) {
	var gotBody CreateRepoRequest
	var gotQueryToken string
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQueryToken = r.URL.Query().Get("access_token")
		gotAuth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_, _ = w.Write([]byte(`{"id":301,"name":"demo","path":"demo","full_name":"alice/demo","private":true,"owner":{"login":"alice"},"namespace":{"path":"alice"}}`))
	}))
	defer srv.Close()

	repo, err := NewClient(srv.URL, "gt_tok", srv.Client()).CreateRepo(context.Background(), CreateRepoRequest{
		Name:        "demo",
		Description: "test repo",
		Private:     true,
		AutoInit:    false,
	})
	if err != nil {
		t.Fatalf("CreateRepo error: %v", err)
	}
	if gotQueryToken != "" || gotAuth != "token gt_tok" {
		t.Fatalf("unexpected auth: query=%q header=%q", gotQueryToken, gotAuth)
	}
	if !gotBody.Private || gotBody.AutoInit || gotBody.Path != "demo" || repo.Path != "demo" {
		t.Fatalf("unexpected create payload/response: req=%+v resp=%+v", gotBody, repo)
	}
}

func TestReleasesAndAttachFilesAndEmptyBodyFallback(t *testing.T) {
	relsFixture := mustReadFixture(t, "releases.json")
	attachFixture := mustReadFixture(t, "attach_files.json")

	var gotCreate CreateReleaseRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/attach_files"):
			_, _ = w.Write(attachFixture)
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/releases"):
			_, _ = w.Write(relsFixture)
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/releases"):
			_ = json.NewDecoder(r.Body).Decode(&gotCreate)
			_, _ = w.Write([]byte(`{"id":7002,"tag_name":"v1.1.0","name":"v1.1.0","body":"-","created_at":"2026-12-02T00:00:00+08:00"}`))
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "tok", srv.Client())
	rels, err := c.ListReleases(context.Background(), "alice", "duogit-cli")
	if err != nil || len(rels) != 1 {
		t.Fatalf("ListReleases failed: %+v err=%v", rels, err)
	}
	files, err := c.ListAttachFiles(context.Background(), "alice", "duogit-cli", 7001)
	if err != nil || len(files) != 1 || files[0].Name != "duogit-darwin-arm64.zip" {
		t.Fatalf("ListAttachFiles failed: %+v err=%v", files, err)
	}
	created, err := c.CreateRelease(context.Background(), "alice", "duogit-cli", CreateReleaseRequest{
		TagName: "v1.1.0",
	})
	if err != nil || created.ID != 7002 {
		t.Fatalf("CreateRelease failed: %+v err=%v", created, err)
	}
	if gotCreate.Name != "v1.1.0" || gotCreate.Body != "-" {
		t.Fatalf("expected fallbacks for empty name/body, got %+v", gotCreate)
	}
}

func TestUploadAttachFile_ExactContentLengthMultipart(t *testing.T) {
	payload := []byte("hello-release-binary-content")
	var gotCL int64
	var gotContentLengthHeader int64
	var gotBodyLen int64
	var gotFileBytes []byte
	var gotFileName string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCL = r.ContentLength
		if raw := r.Header.Get("Content-Length"); raw != "" {
			gotContentLengthHeader, _ = strconv.ParseInt(raw, 10, 64)
		}
		rawBody, _ := io.ReadAll(r.Body)
		gotBodyLen = int64(len(rawBody))
		r.Body = io.NopCloser(bytes.NewReader(rawBody))

		f, fh, err := r.FormFile("file")
		if err != nil {
			t.Errorf("FormFile(file) error: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		defer f.Close()
		gotFileName = fh.Filename
		gotFileBytes, _ = io.ReadAll(f)
		_, _ = w.Write([]byte(`{"id":99,"name":"app.bin","size":28,"browser_download_url":"https://gitee.com/dl/99"}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "tok", srv.Client())
	if c.uploadClient.Timeout != 0 || c.uploadClient.Transport != c.httpClient.Transport {
		t.Fatalf("expected uploadClient to share direct transport with Timeout=0")
	}
	asset, err := c.UploadAttachFile(
		context.Background(), "alice", "duogit-cli", 7001, "app.bin", int64(len(payload)), bytes.NewReader(payload),
	)
	if err != nil {
		t.Fatalf("UploadAttachFile error: %v", err)
	}
	if gotCL <= 0 || gotCL != gotBodyLen || gotContentLengthHeader != gotBodyLen {
		t.Fatalf("expected exact Content-Length=%d, got req.CL=%d header=%d", gotBodyLen, gotCL, gotContentLengthHeader)
	}
	if gotFileName != "app.bin" || !bytes.Equal(gotFileBytes, payload) {
		t.Fatalf("unexpected uploaded file: name=%q bytes=%q", gotFileName, string(gotFileBytes))
	}
	if asset.ID != 99 {
		t.Fatalf("unexpected asset response: %+v", asset)
	}
}

func TestNormalizeRepo_FallbackWhenCloneURLOmittedAndGetRepoAnd422Parsing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/user/repos":
			// Mimic real Gitee API v5 response omitting clone_url and placing .git in html_url.
			_, _ = w.Write([]byte(`{"id":501,"name":"filo","path":"filo","full_name":"zzerfu/filo","html_url":"https://gitee.com/zzerfu/filo.git","private":true,"owner":{"login":"zzerfu"},"namespace":{"path":"zzerfu"}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/repos/zzerfu/filo":
			_, _ = w.Write([]byte(`{"id":501,"name":"filo","path":"filo","full_name":"zzerfu/filo","html_url":"https://gitee.com/zzerfu/filo.git","private":true,"owner":{"login":"zzerfu"},"namespace":{"path":"zzerfu"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/repos/err":
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = w.Write([]byte(`{"error":{"base":["已存在同地址仓库（忽略大小写） "]}}`))
		default:
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = w.Write([]byte(`{"error":{"base":["已存在同地址仓库（忽略大小写） "]}}`))
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "tok", srv.Client())
	created, err := c.CreateRepo(context.Background(), CreateRepoRequest{Name: "filo", Private: true})
	if err != nil {
		t.Fatalf("CreateRepo error: %v", err)
	}
	if created.CloneURL != "https://gitee.com/zzerfu/filo.git" {
		t.Fatalf("expected fallback CloneURL, got %q", created.CloneURL)
	}
	if created.SSHURL != "git@gitee.com:zzerfu/filo.git" {
		t.Fatalf("expected fallback SSHURL, got %q", created.SSHURL)
	}
	if created.HTMLURL != "https://gitee.com/zzerfu/filo" {
		t.Fatalf("expected stripped HTMLURL, got %q", created.HTMLURL)
	}

	got, err := c.GetRepo(context.Background(), "zzerfu", "filo")
	if err != nil || got.CloneURL != "https://gitee.com/zzerfu/filo.git" {
		t.Fatalf("GetRepo unexpected: %+v err=%v", got, err)
	}

	_, err = c.UpdateRepo(context.Background(), "zzerfu", "dup", UpdateRepoRequest{Name: "dup"})
	if !errors.Is(err, domain.ErrValidationFailed) || !strings.Contains(err.Error(), "已存在同地址仓库") {
		t.Fatalf("expected parsed 422 ErrValidationFailed, got %v", err)
	}
}

func TestGiteeManageReadmeReleaseAndDeleteRepo(t *testing.T) {
	var (
		readmeMethods []string
		deletedRel    bool
		deletedRepo   bool
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/repos/alice/demo/readme":
			enc := base64.StdEncoding.EncodeToString([]byte("# Gitee README"))
			_, _ = fmt.Fprintf(w, `{"path":"README.md","sha":"gt-sha-1","encoding":"base64","content":%q}`, enc)
		case (r.Method == http.MethodPut || r.Method == http.MethodPost) && r.URL.Path == "/repos/alice/demo/contents/README.md":
			readmeMethods = append(readmeMethods, r.Method)
			_, _ = w.Write([]byte(`{"content":{"path":"README.md","sha":"gt-sha-2"}}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/repos/alice/demo/releases/99":
			_, _ = w.Write([]byte(`{"id":99,"tag_name":"v1.0.0","name":"v1.0.0","body":"Gitee updated","prerelease":false}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/repos/alice/demo/releases/99":
			deletedRel = true
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodDelete && r.URL.Path == "/repos/alice/demo":
			deletedRepo = true
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "gt_tok", srv.Client())
	rm, err := c.GetReadme(context.Background(), "alice", "demo")
	if err != nil || !rm.Exists || rm.Content != "# Gitee README" {
		t.Fatalf("GetReadme failed: %+v err=%v", rm, err)
	}
	// Update existing README uses PUT; creating new uses POST.
	if _, err := c.UpdateReadme(context.Background(), "alice", "demo", domain.UpdateReadmeRequest{
		Path: "README.md", SHA: "gt-sha-1", Content: "v2",
	}); err != nil {
		t.Fatalf("UpdateReadme PUT failed: %v", err)
	}
	if _, err := c.UpdateReadme(context.Background(), "alice", "demo", domain.UpdateReadmeRequest{
		Path: "README.md", SHA: "", Content: "new",
	}); err != nil {
		t.Fatalf("UpdateReadme POST failed: %v", err)
	}
	if len(readmeMethods) != 2 || readmeMethods[0] != http.MethodPut || readmeMethods[1] != http.MethodPost {
		t.Fatalf("expected PUT then POST, got %v", readmeMethods)
	}

	rel, err := c.UpdateRelease(context.Background(), "alice", "demo", 99, domain.UpdateReleaseRequest{
		TagName: "v1.0.0", Name: "v1.0.0", Body: "Gitee updated",
	})
	if err != nil || rel.Body != "Gitee updated" {
		t.Fatalf("UpdateRelease failed: %+v err=%v", rel, err)
	}
	if err := c.DeleteRelease(context.Background(), "alice", "demo", 99); err != nil || !deletedRel {
		t.Fatalf("DeleteRelease failed: %v", err)
	}
	if err := c.DeleteRepo(context.Background(), "alice", "demo"); err != nil || !deletedRepo {
		t.Fatalf("DeleteRepo failed: %v", err)
	}
}
