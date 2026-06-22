package internal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// Project 表示一个被监控的项目
type Project struct {
	Path                  string `json:"path"`
	LastNotifiedThreshold int    `json:"last_notified_threshold"`
	CurrentLines          int    `json:"current_lines"`
}

// Config 是持久化的配置结构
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
}

var configMu sync.Mutex

// ConfigDir 返回 ~/.review_remind 路径
func ConfigDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".review_remind"), nil
}

// ConfigPath 返回 config.json 完整路径
func ConfigPath() (string, error) {
	dir, err := ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

// DaemonPidPath 返回 daemon.pid 完整路径
func DaemonPidPath() (string, error) {
	dir, err := ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "daemon.pid"), nil
}

// LoadConfig 从磁盘读取配置，文件不存在则返回默认配置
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

// SaveConfig 将配置写入磁盘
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

// AddProject 添加项目到配置，已存在则跳过，返回是否实际添加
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

// RemoveProject 从配置中移除项目，返回是否实际移除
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

// UpdateProjectThreshold 更新指定项目的已通知阈值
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

// UpdateProjectLines 更新指定项目的当前行数
// 加一个注释让rr重载一下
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
