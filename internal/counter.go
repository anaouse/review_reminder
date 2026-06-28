package internal

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"

	gitignore "github.com/sabhiram/go-gitignore"
)

// CountLines 统计项目目录下所有代码文件的总行数
// 根据项目根目录的 .gitignore 过滤文件，只统计 extensions 白名单内的文件
func CountLines(projectPath string, extensions []string) (int, error) {
	extSet := make(map[string]struct{}, len(extensions))
	for _, e := range extensions {
		extSet[strings.ToLower(e)] = struct{}{}
	}

	// 尝试加载 .gitignore，不存在则忽略
	var ignore *gitignore.GitIgnore
	gitignorePath := filepath.Join(projectPath, ".gitignore")
	if _, err := os.Stat(gitignorePath); err == nil {
		ignore, _ = gitignore.CompileIgnoreFile(gitignorePath)
	}

	totalLines := 0

	err := filepath.WalkDir(projectPath, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}

		// use relative path to fit .gitignore
		rel, err := filepath.Rel(projectPath, path)
		if err != nil {
			return nil
		}
		// use slash / to fit .gitignore
		relSlash := filepath.ToSlash(rel)

		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}

		if ignore != nil && ignore.MatchesPath(relSlash) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		if d.IsDir() {
			return nil
		}

		ext := strings.ToLower(filepath.Ext(path))
		if _, ok := extSet[ext]; !ok {
			return nil
		}

		n, err := countFileLines(path)
		if err != nil {
			return nil // ignore files without permission
		}
		totalLines += n
		return nil
	})

	return totalLines, err
}

func countFileLines(path string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	count := 0
	buf := make([]byte, 32*1024)
	for {
		n, err := f.Read(buf)
		count += bytes.Count(buf[:n], []byte{'\n'})
		if err != nil {
			if err == io.EOF {
				return count, nil
			}
			return count, err
		}
	}
}

// return 0 means there is no need to notice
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
