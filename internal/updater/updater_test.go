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
	"reflect"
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

type tarEntry struct {
	name     string
	body     []byte
	mode     int64
	typeflag byte
	linkname string
}

func makeTarGz(t *testing.T, entries []tarEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		tf := e.typeflag
		if tf == 0 {
			tf = tar.TypeReg
		}
		mode := e.mode
		if mode == 0 {
			if tf == tar.TypeDir {
				mode = 0o755
			} else {
				mode = 0o644
			}
		}
		hdr := &tar.Header{
			Name:     e.name,
			Mode:     mode,
			Typeflag: tf,
			Linkname: e.linkname,
		}
		if tf == tar.TypeReg {
			hdr.Size = int64(len(e.body))
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if tf == tar.TypeReg && len(e.body) > 0 {
			if _, err := tw.Write(e.body); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func validAppBundleTarGz(t *testing.T, version, iconContent, binContent string) []byte {
	t.Helper()
	return makeTarGz(t, []tarEntry{
		{name: "SkillDeck.app/", typeflag: tar.TypeDir, mode: 0o755},
		{name: "SkillDeck.app/Contents/", typeflag: tar.TypeDir, mode: 0o755},
		{name: "SkillDeck.app/Contents/Info.plist", body: []byte("<plist>" + version + "</plist>"), mode: 0o644},
		{name: "SkillDeck.app/Contents/MacOS/", typeflag: tar.TypeDir, mode: 0o755},
		{name: "SkillDeck.app/Contents/MacOS/" + BinaryName, body: []byte(binContent), mode: 0o755},
		{name: "SkillDeck.app/Contents/Resources/", typeflag: tar.TypeDir, mode: 0o755},
		{name: "SkillDeck.app/Contents/Resources/icon.icns", body: []byte(iconContent), mode: 0o644},
		{name: "SkillDeck.app/Contents/_CodeSignature/", typeflag: tar.TypeDir, mode: 0o755},
		{name: "SkillDeck.app/Contents/_CodeSignature/CodeResources", body: []byte("sig-" + version), mode: 0o644},
	})
}

func TestAppBundlePath(t *testing.T) {
	cases := []struct {
		exe  string
		want string
	}{
		{filepath.Join("/Applications", "SkillDeck.app", "Contents", "MacOS", BinaryName), filepath.Join("/Applications", "SkillDeck.app")},
		{filepath.Join("/Users", "me", "Applications", "Custom Name.app", "Contents", "MacOS", BinaryName), filepath.Join("/Users", "me", "Applications", "Custom Name.app")},
		{filepath.Join("/usr", "local", "bin", BinaryName), ""},
		{filepath.Join("/Applications", ".app", "Contents", "MacOS", BinaryName), ""},
		{"", ""},
	}
	for _, c := range cases {
		if got := appBundlePath(c.exe); got != c.want {
			t.Errorf("appBundlePath(%q) = %q, want %q", c.exe, got, c.want)
		}
	}
}

func TestRestartCommand(t *testing.T) {
	bundle := filepath.Join("/Applications", "SkillDeck.app")
	exeInBundle := filepath.Join(bundle, "Contents", "MacOS", BinaryName)

	cmd := restartCommand("darwin", exeInBundle, []string{"-psn_0_12345", "--home", "/tmp/sd"})
	if cmd.Path != "/usr/bin/open" {
		t.Fatalf("expected /usr/bin/open, got %q", cmd.Path)
	}
	wantArgs := []string{"/usr/bin/open", "-n", bundle, "--args", "--home", "/tmp/sd"}
	if !reflect.DeepEqual(cmd.Args, wantArgs) {
		t.Fatalf("args = %v, want %v", cmd.Args, wantArgs)
	}

	cmdNoArgs := restartCommand("darwin", exeInBundle, []string{"-psn_0_99"})
	wantNoArgs := []string{"/usr/bin/open", "-n", bundle}
	if !reflect.DeepEqual(cmdNoArgs.Args, wantNoArgs) {
		t.Fatalf("args = %v, want %v", cmdNoArgs.Args, wantNoArgs)
	}

	bare := filepath.Join("/usr", "local", "bin", BinaryName)
	cmdBare := restartCommand("darwin", bare, []string{"--web"})
	if !reflect.DeepEqual(cmdBare.Args, []string{bare, "--web"}) {
		t.Fatalf("bare args = %v", cmdBare.Args)
	}
}

func TestCheckAndInstallAppBundle(t *testing.T) {
	appsDir := t.TempDir()
	bundleDir := filepath.Join(appsDir, "SkillDeck.app")
	oldExe := filepath.Join(bundleDir, "Contents", "MacOS", BinaryName)
	oldIcon := filepath.Join(bundleDir, "Contents", "Resources", "icon.icns")
	oldPlist := filepath.Join(bundleDir, "Contents", "Info.plist")

	for _, d := range []string{filepath.Dir(oldExe), filepath.Dir(oldIcon)} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(oldExe, []byte("old-bin"), 0o755)
	os.WriteFile(oldIcon, []byte("old-icon"), 0o644)
	os.WriteFile(oldPlist, []byte("<plist>0.1.1</plist>"), 0o644)

	appArchive := validAppBundleTarGz(t, "0.2.0", "new-forward-fan-icon", "new-bin-0.2.0")
	appSum := sha256.Sum256(appArchive)
	binArchive := tarGz(t, BinaryName, []byte("bare-bin-0.2.0"))
	binSum := sha256.Sum256(binArchive)

	appAsset := "SkillDeck_0.2.0_darwin_arm64.app.tar.gz"
	binAsset := BinaryName + "_0.2.0_darwin_arm64.tar.gz"

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/" + Repo + "/releases/latest":
			fmt.Fprintf(w, `{"tag_name":"v0.2.0","html_url":"x","assets":[
				{"name":%q,"browser_download_url":%q},
				{"name":%q,"browser_download_url":%q},
				{"name":%q,"browser_download_url":%q},
				{"name":%q,"browser_download_url":%q}
			]}`,
				binAsset, srv.URL+"/bin", binAsset+".sha256", srv.URL+"/bin.sha256",
				appAsset, srv.URL+"/app", appAsset+".sha256", srv.URL+"/app.sha256")
		case "/app":
			w.Write(appArchive)
		case "/app.sha256":
			fmt.Fprint(w, hex.EncodeToString(appSum[:])+"  "+appAsset)
		case "/bin":
			w.Write(binArchive)
		case "/bin.sha256":
			fmt.Fprint(w, hex.EncodeToString(binSum[:])+"  "+binAsset)
		}
	}))
	defer srv.Close()

	refreshed := ""
	u := &Updater{
		Current:       "0.1.1",
		APIBase:       srv.URL,
		Client:        srv.Client(),
		goos:          "darwin",
		goarch:        "arm64",
		exePath:       func() (string, error) { return oldExe, nil },
		refreshBundle: func(dir string) { refreshed = dir },
	}

	info, err := u.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !info.CanInstall || !info.isAppBundle || info.assetName != appAsset {
		t.Fatalf("expected app bundle asset %q, got %+v", appAsset, info)
	}

	if err := u.Install(context.Background(), info); err != nil {
		t.Fatal(err)
	}
	if refreshed != bundleDir {
		t.Fatalf("refreshBundle called with %q, want %q", refreshed, bundleDir)
	}

	checkContent := func(path, want string) {
		t.Helper()
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		if string(got) != want {
			t.Fatalf("%s = %q, want %q", path, got, want)
		}
	}
	checkContent(oldExe, "new-bin-0.2.0")
	checkContent(oldIcon, "new-forward-fan-icon")
	checkContent(oldPlist, "<plist>0.2.0</plist>")
	checkContent(filepath.Join(bundleDir, "Contents", "_CodeSignature", "CodeResources"), "sig-0.2.0")

	if fi, err := os.Stat(oldExe); err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm()&0o100 == 0) {
		t.Fatalf("updated binary not executable: err=%v mode=%v", err, fi.Mode())
	}

	// Ensure no leftover staging or .old directories remain in appsDir.
	entries, err := os.ReadDir(appsDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "SkillDeck.app" {
		t.Fatalf("unexpected leftover entries in %s: %v", appsDir, entries)
	}

	// Bare binary on darwin should pick the binary archive, not the .app archive.
	uBare := &Updater{
		Current: "0.1.1",
		APIBase: srv.URL,
		Client:  srv.Client(),
		goos:    "darwin",
		goarch:  "arm64",
		exePath: func() (string, error) { return filepath.Join(appsDir, BinaryName), nil },
	}
	bareInfo, err := uBare.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !bareInfo.CanInstall || bareInfo.isAppBundle || bareInfo.assetName != binAsset {
		t.Fatalf("expected bare binary asset %q, got %+v", binAsset, bareInfo)
	}
}

func TestCheckAppBundleFallbackToBinary(t *testing.T) {
	binAsset := BinaryName + "_0.2.0_darwin_arm64.tar.gz"
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"tag_name":"v0.2.0","html_url":"x","assets":[{"name":%q,"browser_download_url":%q},{"name":%q,"browser_download_url":%q}]}`,
			binAsset, srv.URL+"/bin", binAsset+".sha256", srv.URL+"/sum")
	}))
	defer srv.Close()

	u := &Updater{
		Current: "0.1.1",
		APIBase: srv.URL,
		Client:  srv.Client(),
		goos:    "darwin",
		goarch:  "arm64",
		exePath: func() (string, error) {
			return filepath.Join("/Applications", "SkillDeck.app", "Contents", "MacOS", BinaryName), nil
		},
	}
	info, err := u.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !info.CanInstall || info.isAppBundle || info.assetName != binAsset {
		t.Fatalf("expected fallback to binary asset %q, got %+v", binAsset, info)
	}
}

func TestExtractAppBundleGuardrails(t *testing.T) {
	cases := []struct {
		name    string
		entries []tarEntry
	}{
		{
			name: "tar slip",
			entries: []tarEntry{
				{name: "SkillDeck.app/Contents/../../evil", body: []byte("x")},
			},
		},
		{
			name: "absolute path",
			entries: []tarEntry{
				{name: "/etc/passwd", body: []byte("x")},
			},
		},
		{
			name: "non app root",
			entries: []tarEntry{
				{name: "NotAnApp/Contents/Info.plist", body: []byte("x")},
			},
		},
		{
			name: "missing Info.plist",
			entries: []tarEntry{
				{name: "SkillDeck.app/Contents/MacOS/" + BinaryName, body: []byte("bin"), mode: 0o755},
			},
		},
		{
			name: "non-executable binary",
			entries: []tarEntry{
				{name: "SkillDeck.app/Contents/Info.plist", body: []byte("p"), mode: 0o644},
				{name: "SkillDeck.app/Contents/MacOS/" + BinaryName, body: []byte("bin"), mode: 0o644},
			},
		},
		{
			name: "symlink escapes bundle",
			entries: []tarEntry{
				{name: "SkillDeck.app/Contents/Info.plist", body: []byte("p"), mode: 0o644},
				{name: "SkillDeck.app/Contents/MacOS/" + BinaryName, body: []byte("bin"), mode: 0o755},
				{name: "SkillDeck.app/Contents/escape", typeflag: tar.TypeSymlink, linkname: "../../outside"},
			},
		},
		{
			name: "absolute symlink",
			entries: []tarEntry{
				{name: "SkillDeck.app/Contents/Info.plist", body: []byte("p"), mode: 0o644},
				{name: "SkillDeck.app/Contents/MacOS/" + BinaryName, body: []byte("bin"), mode: 0o755},
				{name: "SkillDeck.app/Contents/abs", typeflag: tar.TypeSymlink, linkname: "/tmp/outside"},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			archive := makeTarGz(t, tc.entries)
			if _, err := extractAppBundle(archive, t.TempDir()); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if runtime.GOOS != "windows" {
		t.Run("chained symlink escape", func(t *testing.T) {
			archive := makeTarGz(t, []tarEntry{
				{name: "SkillDeck.app/Contents/", typeflag: tar.TypeDir, mode: 0o755},
				{name: "SkillDeck.app/Contents/DirLink", typeflag: tar.TypeSymlink, linkname: ".."},
				{name: "SkillDeck.app/Contents/DirLink/Esc", typeflag: tar.TypeSymlink, linkname: ".."},
				{name: "SkillDeck.app/Contents/Info.plist", body: []byte("p"), mode: 0o644},
				{name: "SkillDeck.app/Contents/MacOS/" + BinaryName, body: []byte("bin"), mode: 0o755},
			})
			if _, err := extractAppBundle(archive, t.TempDir()); err == nil {
				t.Fatal("expected error for chained symlink escape, got nil")
			}
		})
	}
}
