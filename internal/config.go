package internal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// Project represents a monitored project
type Project struct {
	Path                  string `json:"path"`
	LastNotifiedThreshold int    `json:"last_notified_threshold"`
	CurrentLines          int    `json:"current_lines"`
}

// Config is the persistent configuration structure
type Config struct {
	Projects   []*Project `json:"projects"`
	Extensions []string   `json:"extensions"`
}

var defaultExtensions = []string{
	".go", ".js", ".ts", ".jsx", ".tsx",
	".py", ".java", ".c", ".cpp", ".h", ".hpp",
	".cs", ".rb", ".php", ".swift", ".kt", ".rs",
	".scala", ".vue", ".svelte", ".css", ".scss",
	".less", ".html", ".sql", ".sh", ".bash", ".ps1",
	".bat",
}

var configMu sync.Mutex

// ConfigDir returns the ~/.review_reminder path
func ConfigDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".review_reminder"), nil
}

// ConfigPath returns the full config.json path
func ConfigPath() (string, error) {
	dir, err := ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

// DaemonPidPath returns the full daemon.pid path
func DaemonPidPath() (string, error) {
	dir, err := ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "daemon.pid"), nil
}

// LoadConfig reads configuration from disk; returns default config if the file does not exist
func LoadConfig() (*Config, error) {
	configMu.Lock()
	defer configMu.Unlock()

	path, err := ConfigPath()
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return &Config{
			Projects:   []*Project{},
			Extensions: defaultExtensions,
		}, nil
	}
	if err != nil {
		return nil, err
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	if len(cfg.Extensions) == 0 {
		cfg.Extensions = defaultExtensions
	}
	return &cfg, nil
}

// SaveConfig writes configuration to disk
func SaveConfig(cfg *Config) error {
	configMu.Lock()
	defer configMu.Unlock()

	dir, err := ConfigDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	path, err := ConfigPath()
	if err != nil {
		return err
	}

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

// AddProject adds a project to the config; skips if already present; returns whether it was actually added
func AddProject(path string) (bool, error) {
	cfg, err := LoadConfig()
	if err != nil {
		return false, err
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return false, err
	}
	for _, p := range cfg.Projects {
		if p.Path == absPath {
			return false, nil
		}
	}
	cfg.Projects = append(cfg.Projects, &Project{
		Path:                  absPath,
		LastNotifiedThreshold: 0,
	})
	return true, SaveConfig(cfg)
}

// RemoveProject removes a project from the config; returns whether it was actually removed
func RemoveProject(path string) (bool, error) {
	cfg, err := LoadConfig()
	if err != nil {
		return false, err
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return false, err
	}
	newList := make([]*Project, 0, len(cfg.Projects))
	found := false
	for _, p := range cfg.Projects {
		if p.Path == absPath {
			found = true
			continue
		}
		newList = append(newList, p)
	}
	if !found {
		return false, nil
	}
	cfg.Projects = newList
	return true, SaveConfig(cfg)
}

// UpdateProjectThreshold updates the notified threshold for the specified project
func UpdateProjectThreshold(path string, threshold int) error {
	cfg, err := LoadConfig()
	if err != nil {
		return err
	}
	for _, p := range cfg.Projects {
		if p.Path == path {
			p.LastNotifiedThreshold = threshold
			return SaveConfig(cfg)
		}
	}
	return nil
}

// UpdateProjectLines updates the current line count for the specified project
func UpdateProjectLines(path string, lines int) error {
	cfg, err := LoadConfig()
	if err != nil {
		return err
	}
	for _, p := range cfg.Projects {
		if p.Path == path {
			p.CurrentLines = lines
			return SaveConfig(cfg)
		}
	}
	return nil
}
