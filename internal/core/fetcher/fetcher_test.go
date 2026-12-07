package fetcher

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/skillx/skilldeck/internal/core/store"
)

func TestParseSource(t *testing.T) {
	t.Parallel()
	localDir := t.TempDir()

	tests := []struct {
		name        string
		raw         string
		wantKind    SourceKind
		wantOwner   string
		wantRepo    string
		wantRef     string
		wantSubpath string
		wantErr     bool
	}{
		{
			name:     "existing local dir",
			raw:      localDir,
			wantKind: SourceKindLocal,
		},
		{
			name:      "github root url",
			raw:       "https://github.com/acme/agent-skills",
			wantKind:  SourceKindGitHub,
			wantOwner: "acme",
			wantRepo:  "agent-skills",
		},
		{
			name:        "github tree subpath url",
			raw:         "https://github.com/acme/agent-skills/tree/main/skills/sql-tuning",
			wantKind:    SourceKindGitHub,
			wantOwner:   "acme",
			wantRepo:    "agent-skills",
			wantRef:     "main",
			wantSubpath: "skills/sql-tuning",
		},
		{
			name:        "github blob SKILL.md url normalizes to dir",
			raw:         "https://github.com/acme/agent-skills/blob/v2/tools/review/SKILL.md",
			wantKind:    SourceKindGitHub,
			wantOwner:   "acme",
			wantRepo:    "agent-skills",
			wantRef:     "v2",
			wantSubpath: "tools/review",
		},
		{
			name:      "shorthand owner/repo",
			raw:       "acme/agent-skills",
			wantKind:  SourceKindGitHub,
			wantOwner: "acme",
			wantRepo:  "agent-skills",
		},
		{
			name:     "ssh git url",
			raw:      "git@github.com:acme/private-skills.git",
			wantKind: SourceKindGit,
		},
		{
			name:    "empty source",
			raw:     "   ",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := ParseSource(tt.raw)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q", tt.raw)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseSource(%q) failed: %v", tt.raw, err)
			}
			if got.Kind != tt.wantKind {
				t.Errorf("Kind = %q, want %q", got.Kind, tt.wantKind)
			}
			if tt.wantOwner != "" && got.Owner != tt.wantOwner {
				t.Errorf("Owner = %q, want %q", got.Owner, tt.wantOwner)
			}
			if tt.wantRepo != "" && got.Repo != tt.wantRepo {
				t.Errorf("Repo = %q, want %q", got.Repo, tt.wantRepo)
			}
			if tt.wantRef != "" && got.Ref != tt.wantRef {
				t.Errorf("Ref = %q, want %q", got.Ref, tt.wantRef)
			}
			if tt.wantSubpath != "" && got.Subpath != tt.wantSubpath {
				t.Errorf("Subpath = %q, want %q", got.Subpath, tt.wantSubpath)
			}
		})
	}
}

func buildTarGz(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gzw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gzw)
	for name, content := range files {
		data := []byte(content)
		hdr := &tar.Header{
			Name: name,
			Mode: 0o644,
			Size: int64(len(data)),
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gzw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestGitHubTarballMultiSkillFetchAndSelectiveInstall(t *testing.T) {
	t.Parallel()

	archive := buildTarGz(t, map[string]string{
		"demo-repo-main/skills/alpha/SKILL.md": "---\nname: alpha\ndescription: Alpha skill\n---\n# Alpha\n",
		"demo-repo-main/skills/beta/SKILL.md":  "---\nname: beta\ndescription: Beta skill\n---\n# Beta\n",
		"demo-repo-main/skills/beta/helper.py": "print('hi')\n",
		"demo-repo-main/README.md":             "# Multi-skill repo\n",
	})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/acme/demo-repo/tar.gz/main" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(archive)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	f := New(Options{
		HTTPClient:      srv.Client(),
		CodeloadBaseURL: srv.URL,
	})

	st, err := store.New(filepath.Join(t.TempDir(), "skilldeck"))
	if err != nil {
		t.Fatal(err)
	}

	preview, err := f.Inspect(context.Background(), "https://github.com/acme/demo-repo/tree/main/skills", nil)
	if err != nil {
		t.Fatalf("Inspect failed: %v", err)
	}
	defer preview.Cleanup()

	if preview.Method != "http-tarball" {
		t.Errorf("Method = %q, want http-tarball", preview.Method)
	}
	if len(preview.Candidates) != 2 {
		t.Fatalf("expected 2 candidates, got %d (%+v)", len(preview.Candidates), preview.Candidates)
	}

	// Selectively install only "beta".
	installed, err := InstallFromPreview(st, preview, []string{"beta"}, false)
	if err != nil {
		t.Fatalf("InstallFromPreview failed: %v", err)
	}
	if len(installed) != 1 || installed[0].ID != "beta" {
		t.Fatalf("unexpected installed records: %+v", installed)
	}
	if _, err := os.Stat(filepath.Join(st.CanonicalSkillDir("beta"), "helper.py")); err != nil {
		t.Fatalf("bundled file helper.py missing after install: %v", err)
	}
	if _, err := os.Stat(st.CanonicalSkillDir("alpha")); !os.IsNotExist(err) {
		t.Fatalf("unselected skill alpha should not be installed")
	}
}

func TestExtractTarGzRejectsZipSlip(t *testing.T) {
	t.Parallel()
	malicious := buildTarGz(t, map[string]string{
		"repo-main/../../evil.txt": "pwned",
	})
	err := extractTarGzSafe(bytes.NewReader(malicious), t.TempDir())
	if err == nil {
		t.Fatalf("expected error extracting tar-slip archive, got nil")
	}
}

func TestGitCLICloneLocalRepo(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not available")
	}

	repoDir := filepath.Join(t.TempDir(), "remote-skill-repo")
	skillDir := filepath.Join(repoDir, "git-skill")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("---\nname: git-skill\ndescription: Cloned via git CLI\n---\n# Git\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	runGit := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = repoDir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test",
			"GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test",
			"GIT_COMMITTER_EMAIL=test@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}
	runGit("init")
	runGit("add", ".")
	runGit("commit", "-m", "init")

	f := New(Options{})
	dst := filepath.Join(t.TempDir(), "cloned")
	if err := f.cloneWithGit(context.Background(), repoDir, "", dst); err != nil {
		t.Fatalf("cloneWithGit failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "git-skill", "SKILL.md")); err != nil {
		t.Fatalf("cloned repo missing SKILL.md: %v", err)
	}
}

func TestSelectiveInstallDoesNotMatchDuplicateSuffixes(t *testing.T) {
	t.Parallel()

	archive := buildTarGz(t, map[string]string{
		"demo-main/docs/ja/skills/dup-skill/SKILL.md": "---\nname: dup-skill\ndescription: Japanese copy\n---\n# JA\n",
		"demo-main/skills/dup-skill/SKILL.md":         "---\nname: dup-skill\ndescription: English copy\n---\n# EN\n",
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/acme/demo/tar.gz/main" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(archive)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	f := New(Options{HTTPClient: srv.Client(), CodeloadBaseURL: srv.URL})
	st, err := store.New(filepath.Join(t.TempDir(), "skilldeck"))
	if err != nil {
		t.Fatal(err)
	}

	preview, err := f.Inspect(context.Background(), "https://github.com/acme/demo/tree/main", nil)
	if err != nil {
		t.Fatalf("Inspect failed: %v", err)
	}
	defer preview.Cleanup()

	installed, err := InstallFromPreview(st, preview, []string{"dup-skill"}, false)
	if err != nil {
		t.Fatalf("InstallFromPreview failed: %v", err)
	}
	if len(installed) != 1 || installed[0].ID != "dup-skill" {
		t.Fatalf("expected exactly 1 installed skill without -2 duplicate, got: %+v", installed)
	}
}

func TestExtractTarGzSubpathFiltersUnrelatedFiles(t *testing.T) {
	t.Parallel()

	files := map[string]string{
		"mono-main/skills/my-skill/SKILL.md": "---\nname: my-skill\ndescription: Inside subpath\n---\n# Body\n",
		"mono-main/unrelated/big.txt":        "ignored",
	}
	archive := buildTarGz(t, files)
	dst := t.TempDir()
	if err := extractTarGzSubpath(bytes.NewReader(archive), dst, "skills"); err != nil {
		t.Fatalf("extractTarGzSubpath failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "skills", "my-skill", "SKILL.md")); err != nil {
		t.Fatalf("expected subpath file to be extracted: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "unrelated", "big.txt")); !os.IsNotExist(err) {
		t.Fatalf("expected unrelated file outside subpath to be skipped")
	}
}
