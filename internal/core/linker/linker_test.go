package linker

import (
	"os"
	"path/filepath"
	"testing"
)

func createSampleSkill(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "scripts", "run.sh"), []byte("#!/bin/sh\necho ok\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestCreateInspectRemoveLinkAndGuardrails(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	src := filepath.Join(root, "store", "alpha")
	createSampleSkill(t, src, "---\nname: alpha\ndescription: test\n---\nBody\n")

	dst := filepath.Join(root, "agent", "skills", "alpha")

	// Create link.
	mode, err := CreateLink(src, dst, LinkOptions{})
	if err != nil {
		t.Fatalf("CreateLink failed: %v", err)
	}
	if mode != DefaultMode() {
		t.Errorf("got mode %q, want %q", mode, DefaultMode())
	}

	// Idempotent second call pointing to the same source.
	mode2, err := CreateLink(src, dst, LinkOptions{})
	if err != nil {
		t.Fatalf("idempotent CreateLink failed: %v", err)
	}
	if mode2 != mode {
		t.Errorf("got mode %q, want %q", mode2, mode)
	}

	// Inspect should be OK.
	info, err := InspectLink(dst, src, mode, "")
	if err != nil {
		t.Fatalf("InspectLink failed: %v", err)
	}
	if info.Status != StatusOK {
		t.Errorf("InspectLink status = %q (%s), want %q", info.Status, info.Message, StatusOK)
	}

	// Foreign link conflict guardrail.
	otherSrc := filepath.Join(root, "store", "beta")
	createSampleSkill(t, otherSrc, "---\nname: beta\ndescription: other\n---\nBody\n")
	if _, err := CreateLink(otherSrc, dst, LinkOptions{}); !IsConflict(err) {
		t.Fatalf("expected ConflictError for foreign link, got: %v", err)
	}
	if err := RemoveLink(dst, mode, otherSrc); !IsConflict(err) {
		t.Fatalf("expected ConflictError removing foreign link, got: %v", err)
	}

	// Safe remove with matching expectedSrc.
	if err := RemoveLink(dst, mode, src); err != nil {
		t.Fatalf("RemoveLink failed: %v", err)
	}
	// Source files must remain untouched!
	if _, err := os.Stat(filepath.Join(src, "SKILL.md")); err != nil {
		t.Fatalf("source SKILL.md unexpectedly removed: %v", err)
	}

	// Unmanaged real directory guardrail: CreateLink and RemoveLink MUST refuse!
	unmanaged := filepath.Join(root, "agent", "skills", "unmanaged")
	createSampleSkill(t, unmanaged, "---\nname: unmanaged\ndescription: real dir\n---\nBody\n")

	if _, err := CreateLink(src, unmanaged, LinkOptions{}); !IsConflict(err) {
		t.Fatalf("expected ConflictError on unmanaged dir during CreateLink, got: %v", err)
	}
	if err := RemoveLink(unmanaged, DefaultMode(), src); !IsConflict(err) {
		t.Fatalf("expected ConflictError on unmanaged dir during RemoveLink, got: %v", err)
	}
	if _, err := os.Stat(filepath.Join(unmanaged, "SKILL.md")); err != nil {
		t.Fatalf("unmanaged dir should never be touched: %v", err)
	}
}

func TestCopyModeAndDriftDetection(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	src := filepath.Join(root, "store", "copy-skill")
	createSampleSkill(t, src, "---\nname: copy-skill\ndescription: v1\n---\nV1\n")

	dst := filepath.Join(root, "target", "copy-skill")
	mode, err := CreateLink(src, dst, LinkOptions{PreferCopy: true})
	if err != nil {
		t.Fatalf("CreateLink copy mode failed: %v", err)
	}
	if mode != ModeCopy {
		t.Fatalf("got mode %q, want %q", mode, ModeCopy)
	}

	srcHash, err := HashDir(src)
	if err != nil {
		t.Fatalf("HashDir failed: %v", err)
	}
	info, err := InspectLink(dst, src, ModeCopy, srcHash)
	if err != nil {
		t.Fatalf("InspectLink failed: %v", err)
	}
	if info.Status != StatusOK {
		t.Fatalf("expected StatusOK, got %q (%s)", info.Status, info.Message)
	}

	// Mutate copy to introduce drift.
	if err := os.WriteFile(filepath.Join(dst, "SKILL.md"), []byte("drifted"), 0o644); err != nil {
		t.Fatal(err)
	}
	info2, err := InspectLink(dst, src, ModeCopy, srcHash)
	if err != nil {
		t.Fatalf("InspectLink after drift failed: %v", err)
	}
	if info2.Status != StatusDrift {
		t.Fatalf("expected StatusDrift, got %q", info2.Status)
	}

	// ReplaceCopyDir restores sync.
	if err := ReplaceCopyDir(src, dst); err != nil {
		t.Fatalf("ReplaceCopyDir failed: %v", err)
	}
	info3, err := InspectLink(dst, src, ModeCopy, srcHash)
	if err != nil {
		t.Fatalf("InspectLink after sync failed: %v", err)
	}
	if info3.Status != StatusOK {
		t.Fatalf("expected StatusOK after ReplaceCopyDir, got %q", info3.Status)
	}
}

func TestSafeMoveDir(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	src := filepath.Join(root, "old", "skill-a")
	dst := filepath.Join(root, "store", "skill-a")
	createSampleSkill(t, src, "---\nname: skill-a\ndescription: movable\n---\nHello\n")

	beforeHash, err := HashDir(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := SafeMoveDir(src, dst); err != nil {
		t.Fatalf("SafeMoveDir failed: %v", err)
	}
	if _, err := os.Lstat(src); !os.IsNotExist(err) {
		t.Errorf("expected src to be gone, stat err = %v", err)
	}
	afterHash, err := HashDir(dst)
	if err != nil {
		t.Fatal(err)
	}
	if beforeHash != afterHash {
		t.Errorf("hash mismatch after SafeMoveDir: %s != %s", beforeHash, afterHash)
	}
}
