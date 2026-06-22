package internal

import (
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	gitignore "github.com/sabhiram/go-gitignore"
)

// Watcher 管理多个项目的文件监听
type Watcher struct {
	fsWatcher *fsnotify.Watcher
	mu        sync.Mutex
	// projectDirs 记录当前正在监听的项目根路径集合
	projectDirs map[string]struct{}
	// debounce 用于防止短时间内重复触发统计
	debounce map[string]*time.Timer
	stopCh   chan struct{}
}

// NewWatcher 创建一个 Watcher，需要调用 Run() 启动事件循环
func NewWatcher() (*Watcher, error) {
	fw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	w := &Watcher{
		fsWatcher:   fw,
		projectDirs: make(map[string]struct{}),
		debounce:    make(map[string]*time.Timer),
		stopCh:      make(chan struct{}),
	}
	return w, nil
}

// Reload 根据最新配置重新设置监听目录
func (w *Watcher) Reload(projects []*Project) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	newDirs := make(map[string]struct{}, len(projects))
	for _, p := range projects {
		newDirs[p.Path] = struct{}{}
	}

	// 移除已不在列表中的目录
	for dir := range w.projectDirs {
		if _, ok := newDirs[dir]; !ok {
			w.removeProjectDirs(dir)
			delete(w.projectDirs, dir)
		}
	}

	// 添加新目录
	cfg, err := LoadConfig()
	if err != nil {
		return err
	}
	for dir := range newDirs {
		if _, ok := w.projectDirs[dir]; !ok {
			if err := addDirsRecursive(w.fsWatcher, dir, cfg.Extensions); err != nil {
				log.Printf("add watch %s: %v", dir, err)
				continue
			}
			w.projectDirs[dir] = struct{}{}
		}
	}

	return nil
}

// removeProjectDirs 将项目下所有子目录从 fsnotify 移除
func (w *Watcher) removeProjectDirs(root string) {
	for _, watched := range w.fsWatcher.WatchList() {
		rel, err := filepath.Rel(root, watched)
		if err != nil {
			continue
		}
		// rel 不以 ".." 开头说明是该项目下的路径
		if rel != ".." && (len(rel) < 2 || rel[:2] != "..") {
			_ = w.fsWatcher.Remove(watched)
		}
	}
}

// Run 启动事件循环，阻塞直到 Stop 被调用
func (w *Watcher) Run() {
	for {
		select {
		case event, ok := <-w.fsWatcher.Events:
			if !ok {
				return
			}
			w.handleEvent(event)
		case err, ok := <-w.fsWatcher.Errors:
			if !ok {
				return
			}
			log.Printf("watcher error: %v", err)
		case <-w.stopCh:
			return
		}
	}
}

// Stop 停止 Watcher
func (w *Watcher) Stop() {
	close(w.stopCh)
	_ = w.fsWatcher.Close()
}

// handleEvent 处理文件事件，找到归属项目后触发 debounce 统计
func (w *Watcher) handleEvent(event fsnotify.Event) {
	w.mu.Lock()
	defer w.mu.Unlock()

	projectPath := w.findProject(event.Name)
	if projectPath == "" {
		return
	}

	// debounce：500ms 内同一项目只触发一次统计
	if t, ok := w.debounce[projectPath]; ok {
		t.Reset(500 * time.Millisecond)
		return
	}

	w.debounce[projectPath] = time.AfterFunc(500*time.Millisecond, func() {
		w.mu.Lock()
		delete(w.debounce, projectPath)
		w.mu.Unlock()
		w.checkProject(projectPath)
	})
}

// findProject 根据文件路径找到归属的项目根路径
func (w *Watcher) findProject(filePath string) string {
	for dir := range w.projectDirs {
		rel, err := filepath.Rel(dir, filePath)
		if err != nil {
			continue
		}
		if len(rel) >= 2 && rel[:2] == ".." {
			continue
		}
		return dir
	}
	return ""
}

// checkProject 统计项目行数，必要时发通知并更新配置
func (w *Watcher) checkProject(projectPath string) {
	cfg, err := LoadConfig()
	if err != nil {
		log.Printf("load config: %v", err)
		return
	}

	var project *Project
	for _, p := range cfg.Projects {
		if p.Path == projectPath {
			project = p
			break
		}
	}
	if project == nil {
		return
	}

	lines, err := CountLines(projectPath, cfg.Extensions)
	if err != nil {
		log.Printf("count lines %s: %v", projectPath, err)
		return
	}

	// 每次扫描都更新行数，无论是否触发阈值
	if err := UpdateProjectLines(projectPath, lines); err != nil {
		log.Printf("update lines %s: %v", projectPath, err)
	}

	threshold := NextThreshold(lines, project.LastNotifiedThreshold)
	if threshold == 0 {
		log.Printf("[%s] lines=%d, no threshold triggered", projectPath, lines)
		return
	}

	log.Printf("[%s] lines=%d threshold=%d → notify", projectPath, lines, threshold)

	if err := NotifyReview(projectPath, lines, threshold); err != nil {
		log.Printf("notify: %v", err)
	}

	if err := UpdateProjectThreshold(projectPath, threshold); err != nil {
		log.Printf("update threshold: %v", err)
	}
}

// addDirsRecursive 递归将目录及子目录加入 watcher，跳过 .git 和 gitignore 排除的目录
func addDirsRecursive(fw *fsnotify.Watcher, root string, extensions []string) error {
	// 尝试加载 .gitignore
	var ignore *gitignore.GitIgnore
	gitignorePath := filepath.Join(root, ".gitignore")
	if _, err := os.Stat(gitignorePath); err == nil {
		ignore, _ = gitignore.CompileIgnoreFile(gitignorePath)
	}

	return filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !d.IsDir() {
			return nil
		}

		// 跳过 .git
		if d.Name() == ".git" {
			return filepath.SkipDir
		}

		// gitignore 过滤目录
		if ignore != nil {
			rel, _ := filepath.Rel(root, path)
			if ignore.MatchesPath(filepath.ToSlash(rel)) {
				return filepath.SkipDir
			}
		}

		if err := fw.Add(path); err != nil {
			log.Printf("watch add dir %s: %v", path, err)
		}
		return nil
	})
}
