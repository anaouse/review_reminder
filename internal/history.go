package internal

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// HistoryRecord represents a single daily snapshot of total lines across all projects.
type HistoryRecord struct {
	Date       string `json:"date"`
	TotalLines int    `json:"total_lines"`
}

// History is the persisted daily records container.
type History struct {
	Records []HistoryRecord `json:"records"`
}

// HistoryPath returns the full data.json path.
func HistoryPath() (string, error) {
	dir, err := ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "data.json"), nil
}

// LoadHistory reads the daily history from disk; returns empty history if the file does not exist.
func LoadHistory() (*History, error) {
	path, err := HistoryPath()
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return &History{Records: []HistoryRecord{}}, nil
	}
	if err != nil {
		return nil, err
	}

	var h History
	if err := json.Unmarshal(data, &h); err != nil {
		return nil, err
	}
	if h.Records == nil {
		h.Records = []HistoryRecord{}
	}
	return &h, nil
}

// SaveHistory writes the history to disk.
func SaveHistory(h *History) error {
	dir, err := ConfigDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	path, err := HistoryPath()
	if err != nil {
		return err
	}

	data, err := json.MarshalIndent(h, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

// RecordDaily appends a daily snapshot for the given date, summing current lines from all projects.
func RecordDaily(date string, projects []*Project) error {
	h, err := LoadHistory()
	if err != nil {
		return err
	}

	// Avoid duplicate entries for the same date
	for _, r := range h.Records {
		if r.Date == date {
			return nil
		}
	}

	total := 0
	for _, p := range projects {
		total += p.CurrentLines
	}

	h.Records = append(h.Records, HistoryRecord{
		Date:       date,
		TotalLines: total,
	})
	return SaveHistory(h)
}
