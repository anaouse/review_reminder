package internal

import (
	"bufio"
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
			return nil // 跳过无法访问的路径
		}

		// 计算相对路径用于 gitignore 匹配
		rel, err := filepath.Rel(projectPath, path)
		if err != nil {
			return nil
		}
		// 统一用正斜杠（gitignore 规范）
		relSlash := filepath.ToSlash(rel)

		// 跳过 .git 目录
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}

		// gitignore 过滤
		if ignore != nil && ignore.MatchesPath(relSlash) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		if d.IsDir() {
			return nil
		}

		// 检查扩展名白名单
		ext := strings.ToLower(filepath.Ext(path))
		if _, ok := extSet[ext]; !ok {
			return nil
		}

		// 统计行数
		n, err := countFileLines(path)
		if err != nil {
			return nil // 跳过无法读取的文件
		}
		totalLines += n
		return nil
	})

	return totalLines, err
}

// countFileLines 统计单个文件的行数
func countFileLines(path string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	count := 0
	scanner := bufio.NewScanner(f)
	// 调大 buffer 应对超长行
	buf := make([]byte, 1024*1024)
	scanner.Buffer(buf, len(buf))
	for scanner.Scan() {
		count++
	}
	return count, scanner.Err()
}

// NextThreshold 根据当前行数和上次已通知的阈值，返回需要触发通知的阈值
// 如果当前行数没有超过下一个千位节点，返回 0 表示不需要通知
func NextThreshold(currentLines, lastNotifiedThreshold int) int {
	if currentLines <= 0 {
		return 0
	}
	// 下一个应该触发的阈值 = lastNotifiedThreshold + 1000
	next := ((lastNotifiedThreshold / 1000) + 1) * 1000
	if currentLines >= next {
		// 找到当前行数对应的最高千位节点
		triggered := (currentLines / 1000) * 1000
		return triggered
	}
	return 0
}
