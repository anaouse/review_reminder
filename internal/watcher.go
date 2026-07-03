package internal

import (
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// Watcher monitors .git/HEAD and .git/COMMIT_EDITMSG for changes
// and triggers line-count / notification checks when a commit occurs on main/master.
type Watcher struct {
	fsWatcher *fsnotify.Watcher
	mu        sync.Mutex
	// projectDirs maps project root paths -> struct{}{}
	projectDirs map[string]struct{}
	// debounce prevents rapid re-counts
	debounce  map[string]*time.Timer
	stopCh    chan struct{}
	lastDate  string // last observed date for daily snapshot (UTC+8)
}

// NewWatcher creates a Watcher. Call Run() to start the event loop.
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

// Reload synchronises the watched .git directories with the current project list.
func (w *Watcher) Reload(projects []*Project) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	newDirs := make(map[string]struct{}, len(projects))
	for _, p := range projects {
		newDirs[p.Path] = struct{}{}
	}

	// Remove .git dirs for projects that were removed from config
	for dir := range w.projectDirs {
		if _, ok := newDirs[dir]; !ok {
			w.removeGitDir(dir)
			delete(w.projectDirs, dir)
		}
	}

	// Add .git dirs for newly added projects
	for dir := range newDirs {
		if _, ok := w.projectDirs[dir]; !ok {
			if err := addGitDir(w.fsWatcher, dir); err != nil {
				log.Printf("add git watch %s: %v", dir, err)
				continue
			}
			w.projectDirs[dir] = struct{}{}
		}
	}

	return nil
}

// removeGitDir unwatches the .git directory for the given project root.
func (w *Watcher) removeGitDir(root string) {
	gitDir := filepath.Join(root, ".git")
	_ = w.fsWatcher.Remove(gitDir)
}

// Run starts the fsnotify event loop. Blocks until Stop() is called.
func (w *Watcher) Run() {
	// Seed lastDate with today so we don't record a snapshot on startup
	cst := time.FixedZone("CST", 8*3600)
	w.lastDate = time.Now().In(cst).Format("2006-01-02")

	ticker := time.NewTicker(10 * time.Minute)
	defer ticker.Stop()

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
		case <-ticker.C:
			today := time.Now().In(cst).Format("2006-01-02")
			if w.lastDate != today {
				cfg, err := LoadConfig()
				if err != nil {
					log.Printf("daily snapshot: load config: %v", err)
				} else if err := RecordDaily(w.lastDate, cfg.Projects); err != nil {
					log.Printf("daily snapshot: %v", err)
				} else {
					log.Printf("daily snapshot: recorded %s with %d projects", w.lastDate, len(cfg.Projects))
				}
				w.lastDate = today
			}
		case <-w.stopCh:
			return
		}
	}
}

// Stop shuts down the Watcher.
func (w *Watcher) Stop() {
	close(w.stopCh)
	_ = w.fsWatcher.Close()
}

// handleEvent processes a single fsnotify event.
// We only care about changes to HEAD or COMMIT_EDITMSG inside .git.
func (w *Watcher) handleEvent(event fsnotify.Event) {
	fileName := filepath.Base(event.Name)
	if fileName != "HEAD" && fileName != "COMMIT_EDITMSG" {
		return
	}

	// Determine which project this .git directory belongs to
	gitDir := filepath.Dir(event.Name) // e.g. D:\projects\foo\.git
	projectPath := filepath.Dir(gitDir) // e.g. D:\projects\foo

	w.mu.Lock()
	_, known := w.projectDirs[projectPath]
	w.mu.Unlock()
	if !known {
		return
	}

	// Debounce: reset timer on each new event, fire after 500ms of silence
	w.mu.Lock()
	if t, ok := w.debounce[projectPath]; ok {
		t.Reset(500 * time.Millisecond)
		w.mu.Unlock()
		return
	}

	w.debounce[projectPath] = time.AfterFunc(500*time.Millisecond, func() {
		w.mu.Lock()
		delete(w.debounce, projectPath)
		w.mu.Unlock()
		w.checkProject(projectPath)
	})
	w.mu.Unlock()
}

// checkProject verifies the branch, counts lines via git, and notifies if needed.
func (w *Watcher) checkProject(projectPath string) {
	// 1. Check current branch — only main / master are counted
	branch, err := GetCurrentBranch(projectPath)
	if err != nil {
		log.Printf("[%s] get branch: %v", projectPath, err)
		return
	}
	if branch != "main" && branch != "master" {
		log.Printf("[%s] branch=%s, skipping (not main/master)", projectPath, branch)
		return
	}

	// 2. Load config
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

	// 3. Count lines via git
	lines, err := GitCountLines(projectPath, cfg.Extensions)
	if err != nil {
		log.Printf("[%s] git count lines: %v", projectPath, err)
		return
	}

	// 4. Always persist current line count
	if err := UpdateProjectLines(projectPath, lines); err != nil {
		log.Printf("[%s] update lines: %v", projectPath, err)
	}

	// 5. Check threshold
	threshold := NextThreshold(lines, project.LastNotifiedThreshold)
	if threshold == 0 {
		log.Printf("[%s] branch=%s lines=%d, no threshold triggered", projectPath, branch, lines)
		return
	}

	// 6. Notify & persist
	log.Printf("[%s] branch=%s lines=%d threshold=%d → notify", projectPath, branch, lines, threshold)

	if err := NotifyReview(projectPath, lines, threshold); err != nil {
		log.Printf("notify: %v", err)
	}

	if err := UpdateProjectThreshold(projectPath, threshold); err != nil {
		log.Printf("update threshold: %v", err)
	}
}

// addGitDir adds a project's .git directory to fsnotify.
// We only watch the .git top-level directory — HEAD and COMMIT_EDITMSG live there.
func addGitDir(fw *fsnotify.Watcher, projectRoot string) error {
	gitDir := filepath.Join(projectRoot, ".git")
	if _, err := os.Stat(gitDir); os.IsNotExist(err) {
		return err
	}
	return fw.Add(gitDir)
}
