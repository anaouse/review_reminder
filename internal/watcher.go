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

type Watcher struct {
	fsWatcher *fsnotify.Watcher
	mu        sync.Mutex
	// projectDirs monitoring projects root dir
	projectDirs map[string]struct{}
	// debounce to avoid count frequently
	debounce map[string]*time.Timer
	stopCh   chan struct{}
}

// create a Watcher，which need use Run()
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

// Reload monitoring dir when config updates
func (w *Watcher) Reload(projects []*Project) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	newDirs := make(map[string]struct{}, len(projects))
	for _, p := range projects {
		newDirs[p.Path] = struct{}{}
	}

	// use deleted root dir to remove all sub dirs of deleted dir
	for dir := range w.projectDirs {
		if _, ok := newDirs[dir]; !ok {
			w.removeProjectDirs(dir)
			delete(w.projectDirs, dir)
		}
	}

	// add new projects root dir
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

// fsnotify monitor individual dir, it is not recursive
// there are lots of paths like projectA and projectB in w.fsWatcher.WatchList()
// we just remove the dirs in root dir which do not start with ..
func (w *Watcher) removeProjectDirs(root string) {
	for _, watched := range w.fsWatcher.WatchList() {
		rel, err := filepath.Rel(root, watched)
		if err != nil {
			continue
		}

		if rel != ".." && (len(rel) < 2 || rel[:2] != "..") {
			_ = w.fsWatcher.Remove(watched)
		}
	}
}

// Run to receive events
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

// Stop the Watcher
func (w *Watcher) Stop() {
	close(w.stopCh)
	_ = w.fsWatcher.Close()
}

//  handle event from file change with debouce mechinism
func (w *Watcher) handleEvent(event fsnotify.Event) {
	w.mu.Lock()
	defer w.mu.Unlock()

	projectPath := w.findProject(event.Name)
	if projectPath == "" {
		return
	}

	// event received -> set a timer, timer end, check the project, if new event received, reset the timer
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

// event contains file path, and this function find the project path using file path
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

// add dirs to watcher recursively，ignore .git and dirs in gitignore
func addDirsRecursive(fw *fsnotify.Watcher, root string, extensions []string) error {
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

		if d.Name() == ".git" {
			return filepath.SkipDir
		}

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
