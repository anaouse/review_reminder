package internal

import (
	"fmt"

	"github.com/gen2brain/beeep"
)

const (
	appName = "Review Reminder"
	// 通知图标，空字符串表示使用系统默认图标
	appIcon = ""
)

// NotifyReview 弹出系统通知，提示用户项目代码行数已达到阈值
func NotifyReview(projectPath string, lines, threshold int) error {
	title := fmt.Sprintf("%s — 代码已达 %d 行", appName, threshold)
	msg := fmt.Sprintf("项目 %s 当前约 %d 行代码，是时候做一次 review 了。", projectPath, lines)
	return beeep.Notify(title, msg, appIcon)
}
