package updater

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestNewer(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"0.2.0", "0.1.9", true},
		{"v1.0.0", "1.0.0", false},
		{"1.0.0", "1.0.0-rc.1", true},
		{"1.0.0-rc.1", "1.0.0", false},
		{"0.1.0", "0.1.0-dev", true},
		{"1.10.0", "1.9.0", true},
		{"garbage", "1.0.0", false},
	}
	for _, c := range cases {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q,%q)=%v want %v", c.a, c.b, got, c.want)
		}
	}
}

func tarGz(t *testing.T, name string, body []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "pkg/" + name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	tw.Write(body)
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func TestCheckAndVerify(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("archive fixture is tar.gz")
	}
	archive := tarGz(t, BinaryName, []byte("new-binary"))
	sum := sha256.Sum256(archive)
	asset := fmt.Sprintf("%s_0.2.0_%s_%s.tar.gz", BinaryName, runtime.GOOS, runtime.GOARCH)
	badSum := false

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/" + Repo + "/releases/latest":
			fmt.Fprintf(w, `{"tag_name":"v0.2.0","html_url":"x","assets":[{"name":%q,"browser_download_url":%q},{"name":%q,"browser_download_url":%q}]}`,
				asset, srv.URL+"/a", asset+".sha256", srv.URL+"/s")
		case "/a":
			w.Write(archive)
		case "/s":
			if badSum {
				fmt.Fprint(w, "deadbeef  "+asset)
				return
			}
			fmt.Fprint(w, hex.EncodeToString(sum[:])+"  "+asset)
		}
	}))
	defer srv.Close()

	u := &Updater{Current: "0.1.0", APIBase: srv.URL, Client: srv.Client()}
	info, err := u.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !info.Available || !info.CanInstall || info.Latest != "0.2.0" {
		t.Fatalf("unexpected info %+v", info)
	}

	dev := &Updater{Current: "0.1.0-dev", APIBase: srv.URL, Client: srv.Client()}
	if di, _ := dev.Check(context.Background()); di.CanInstall {
		t.Fatal("dev builds must not self-update")
	}

	// Install would replace the test binary, so only exercise the checksum gate here.
	badSum = true
	if err := u.Install(context.Background(), info); err == nil {
		t.Fatal("expected checksum mismatch")
	}

	bin, err := extractBinary(archive, false)
	if err != nil || string(bin) != "new-binary" {
		t.Fatalf("extract: %q %v", bin, err)
	}
}

func TestReplaceExecutable(t *testing.T) {
	exe := filepath.Join(t.TempDir(), BinaryName)
	os.WriteFile(exe, []byte("old"), 0o755)
	if err := replaceExecutable(exe, []byte("new")); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(exe)
	if string(got) != "new" {
		t.Fatalf("got %q", got)
	}
	// Windows has no Unix execute bit.
	if fi, _ := os.Stat(exe); runtime.GOOS != "windows" && fi.Mode().Perm()&0o100 == 0 {
		t.Fatal("not executable")
	}
}
