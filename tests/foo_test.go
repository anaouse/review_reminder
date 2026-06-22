package tests

import (
	"os"
	"path/filepath"
	"testing"

	"review_remind/internal"
)

// ---------- NextThreshold ----------

func TestNextThreshold_BelowFirstThreshold(t *testing.T) {
	got := internal.NextThreshold(999, 0)
	if got != 0 {
		t.Errorf("NextThreshold(999, 0) = %d, want 0", got)
	}
}

func TestNextThreshold_Exactly1000(t *testing.T) {
	got := internal.NextThreshold(1000, 0)
	if got != 1000 {
		t.Errorf("NextThreshold(1000, 0) = %d, want 1000", got)
	}
}

func TestNextThreshold_AfterFirstNotified(t *testing.T) {
	// 已经在 1000 通知过，当前 1500，还没到 2000
	got := internal.NextThreshold(1500, 1000)
	if got != 0 {
		t.Errorf("NextThreshold(1500, 1000) = %d, want 0", got)
	}
}

func TestNextThreshold_ReachSecondThreshold(t *testing.T) {
	got := internal.NextThreshold(2050, 1000)
	if got != 2000 {
		t.Errorf("NextThreshold(2050, 1000) = %d, want 2000", got)
	}
}

func TestNextThreshold_JumpMultipleThresholds(t *testing.T) {
	// 从 0 直接跳到 3500，应该触发 3000（最高已达到的千位节点）
	got := internal.NextThreshold(3500, 0)
	if got != 3000 {
		t.Errorf("NextThreshold(3500, 0) = %d, want 3000", got)
	}
}

func TestNextThreshold_ZeroLines(t *testing.T) {
	got := internal.NextThreshold(0, 0)
	if got != 0 {
		t.Errorf("NextThreshold(0, 0) = %d, want 0", got)
	}
}

func TestNextThreshold_NegativeLines(t *testing.T) {
	got := internal.NextThreshold(-1, 0)
	if got != 0 {
		t.Errorf("NextThreshold(-1, 0) = %d, want 0", got)
	}
}

// ---------- CountLines ----------

func TestCountLines_BasicFiles(t *testing.T) {
	dir := t.TempDir()

	// 写两个 .go 文件
	writeFile(t, dir, "a.go", "line1\nline2\nline3\n")
	writeFile(t, dir, "b.go", "line1\nline2\n")

	// 非 .go 文件不统计
	writeFile(t, dir, "c.txt", "line1\nline2\nline3\nline4\n")

	lines, err := internal.CountLines(dir, []string{".go"})
	if err != nil {
		t.Fatalf("CountLines error: %v", err)
	}
	if lines != 5 {
		t.Errorf("CountLines = %d, want 5", lines)
	}
}

func TestCountLines_EmptyDir(t *testing.T) {
	dir := t.TempDir()
	lines, err := internal.CountLines(dir, []string{".go"})
	if err != nil {
		t.Fatalf("CountLines error: %v", err)
	}
	if lines != 0 {
		t.Errorf("CountLines(empty) = %d, want 0", lines)
	}
}

func TestCountLines_Recursive(t *testing.T) {
	dir := t.TempDir()

	writeFile(t, dir, "root.go", "a\nb\n")
	writeFile(t, dir, "sub/c.go", "x\ny\nz\n")
	writeFile(t, dir, "sub/deep/d.go", "1\n2\n3\n4\n5\n")

	lines, err := internal.CountLines(dir, []string{".go"})
	if err != nil {
		t.Fatalf("CountLines error: %v", err)
	}
	if lines != 10 {
		t.Errorf("CountLines = %d, want 10", lines)
	}
}

func TestCountLines_GitignoreFilter(t *testing.T) {
	dir := t.TempDir()

	// 创建 .gitignore，忽略 vendor 目录
	writeFile(t, dir, ".gitignore", "vendor/\n")
	writeFile(t, dir, "main.go", "a\nb\nc\n")
	writeFile(t, dir, "vendor/v.go", "should\nnot\ncount\n")

	lines, err := internal.CountLines(dir, []string{".go"})
	if err != nil {
		t.Fatalf("CountLines error: %v", err)
	}
	if lines != 3 {
		t.Errorf("CountLines = %d, want 3 (vendor should be ignored)", lines)
	}
}

func TestCountLines_SkipGitDir(t *testing.T) {
	dir := t.TempDir()

	writeFile(t, dir, "main.go", "a\nb\n")
	writeFile(t, dir, ".git/hook.go", "should\nnot\ncount\n")

	lines, err := internal.CountLines(dir, []string{".go"})
	if err != nil {
		t.Fatalf("CountLines error: %v", err)
	}
	if lines != 2 {
		t.Errorf("CountLines = %d, want 2 (.git should be skipped)", lines)
	}
}

func TestCountLines_ExtensionWhitelist(t *testing.T) {
	dir := t.TempDir()

	writeFile(t, dir, "a.go", "1\n2\n3\n")
	writeFile(t, dir, "b.py", "1\n2\n")
	writeFile(t, dir, "c.js", "1\n")

	// 只统计 .go 和 .py
	lines, err := internal.CountLines(dir, []string{".go", ".py"})
	if err != nil {
		t.Fatalf("CountLines error: %v", err)
	}
	if lines != 5 {
		t.Errorf("CountLines = %d, want 5", lines)
	}
}

func TestCountLines_EmptyFile(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "empty.go", "")
	writeFile(t, dir, "has.go", "a\nb\n")

	lines, err := internal.CountLines(dir, []string{".go"})
	if err != nil {
		t.Fatalf("CountLines error: %v", err)
	}
	if lines != 2 {
		t.Errorf("CountLines = %d, want 2", lines)
	}
}

// ---------- helpers ----------

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	full := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(full), err)
	}
	if err := os.WriteFile(full, []byte(content), 0644); err != nil {
		t.Fatalf("write %s: %v", full, err)
	}
}
