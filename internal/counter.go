package internal

import (
	"bufio"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// GetCurrentBranch returns the short branch name for the git repo at projectPath.
func GetCurrentBranch(projectPath string) (string, error) {
	cmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	cmd.Dir = projectPath
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git rev-parse: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// GitCountLines counts total lines of git-tracked files, excluding certain extensions.
// It shells out to bash because xargs/wc -l requires a Unix-like environment on Windows.
func GitCountLines(projectPath string, excludeExtensions []string) (int, error) {
	excludeSet := make(map[string]struct{}, len(excludeExtensions))
	for _, e := range excludeExtensions {
		excludeSet[strings.ToLower(e)] = struct{}{}
	}

	// bash -lc ensures git and xargs are available from Git Bash's environment
	cmd := exec.Command("bash", "-lc", "git ls-files | xargs wc -l")
	cmd.Dir = projectPath
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}

	// CombinedOutput captures both stdout (wc results) and stderr (wc: ... error lines)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return 0, fmt.Errorf("git ls-files pipeline: %w\n%s", err, string(out))
	}

	totalLines := 0
	scanner := bufio.NewScanner(strings.NewReader(string(out)))

	for scanner.Scan() {
		line := scanner.Text()

		// Skip wc error messages, e.g. "wc: dist/assets/foo.js: No such file or directory"
		if strings.HasPrefix(line, "wc:") {
			continue
		}

		// Skip the summary line: "  3156 total"
		if strings.HasSuffix(line, " total") {
			continue
		}

		// Format: "<right-aligned count> <file path>"
		// Trim left whitespace, then split at first whitespace
		trimmed := strings.TrimLeft(line, " \t")
		idx := strings.IndexAny(trimmed, " \t")
		if idx < 0 {
			continue
		}

		count, err := strconv.Atoi(trimmed[:idx])
		if err != nil {
			continue
		}

		filePath := strings.TrimSpace(trimmed[idx+1:])
		ext := strings.ToLower(filepath.Ext(filePath))

		if _, excluded := excludeSet[ext]; excluded {
			continue
		}

		totalLines += count
	}

	if err := scanner.Err(); err != nil {
		return totalLines, fmt.Errorf("scan output: %w", err)
	}

	return totalLines, nil
}

// NextThreshold returns the next millenary threshold that should trigger a notification.
// Returns 0 when no new threshold has been crossed.
func NextThreshold(currentLines, lastNotifiedThreshold int) int {
	if currentLines <= 0 {
		return 0
	}
	next := ((lastNotifiedThreshold / 1000) + 1) * 1000
	if currentLines >= next {
		triggered := (currentLines / 1000) * 1000
		return triggered
	}
	return 0
}
