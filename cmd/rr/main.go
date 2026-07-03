package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"review_reminder/internal"

	"github.com/spf13/cobra"
)

const (
	daemonPort      = "57321"
	createNoWindow  = 0x08000000 // Windows CREATE_NO_WINDOW flag
)

func main() {
	root := &cobra.Command{
		Use:   "rr",
		Short: "Review Reminder CLI",
	}

	root.AddCommand(
		cmdAdd(),
		cmdRemove(),
		cmdList(),
		cmdStart(),
		cmdStop(),
	)

	if err := root.Execute(); err != nil {
		os.Exit(1)
	}
}

// cmdAdd 添加项目到监控列表
func cmdAdd() *cobra.Command {
	return &cobra.Command{
		Use:   "add [path]",
		Short: "添加项目到监控列表（省略 path 则使用当前目录）",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := "."
			if len(args) > 0 {
				path = args[0]
			}
			added, err := internal.AddProject(path)
			if err != nil {
				return fmt.Errorf("add project: %w", err)
			}
			absPath, _ := filepath.Abs(path)
			if !added {
				fmt.Printf("已在监控列表中: %s\n", absPath)
				return nil
			}
			fmt.Printf("已添加: %s\n", absPath)
			sendReload()
			return nil
		},
	}
}

// cmdRemove 从监控列表中移除项目
func cmdRemove() *cobra.Command {
	return &cobra.Command{
		Use:   "remove [path]",
		Short: "从监控列表中移除项目（省略 path 则使用当前目录）",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := "."
			if len(args) > 0 {
				path = args[0]
			}
			removed, err := internal.RemoveProject(path)
			if err != nil {
				return fmt.Errorf("remove project: %w", err)
			}
			absPath, _ := filepath.Abs(path)
			if !removed {
				fmt.Printf("不在监控列表中: %s\n", absPath)
				return nil
			}
			fmt.Printf("已移除: %s\n", absPath)
			sendReload()
			return nil
		},
	}
}

// cmdList 列出所有监控项目
func cmdList() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "列出所有监控中的项目",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := internal.LoadConfig()
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}
			if len(cfg.Projects) == 0 {
				fmt.Println("暂无监控项目，使用 rr add 添加。")
				return nil
			}
			fmt.Printf("%-6s  %-10s  %-10s  %-20s  %s\n", "序号", "当前行数", "已通知阈值", "最近更新时间", "路径")
			fmt.Println(strings.Repeat("-", 90))
			for i, p := range cfg.Projects {
				lastUpdated := p.LastUpdated
				if lastUpdated == "" {
					lastUpdated = "从未"
				}
				fmt.Printf("%-6d  %-10d  %-10d  %-20s  %s\n", i+1, p.CurrentLines, p.LastNotifiedThreshold, lastUpdated, p.Path)
			}
			return nil
		},
	}
}

// cmdStart 启动 daemon（隐藏窗口）
func cmdStart() *cobra.Command {
	return &cobra.Command{
		Use:   "start",
		Short: "启动后台 daemon",
		RunE: func(cmd *cobra.Command, args []string) error {
			if isDaemonRunning() {
				fmt.Println("daemon 已在运行中。")
				return nil
			}

			// 找到 rrd.exe 的路径：与 rr.exe 同目录
			exe, err := os.Executable()
			if err != nil {
				return fmt.Errorf("get executable path: %w", err)
			}
			rrdPath := filepath.Join(filepath.Dir(exe), "rrd.exe")

			// CREATE_NO_WINDOW 使 daemon 在后台运行，不弹出控制台窗口
			daemonCmd := exec.Command(rrdPath)
			daemonCmd.SysProcAttr = &syscall.SysProcAttr{
				CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP | createNoWindow,
			}

			if err := daemonCmd.Start(); err != nil {
				return fmt.Errorf("start daemon: %w", err)
			}

			// 等待 daemon 写入 PID 文件（最多 3 秒）
			for i := 0; i < 30; i++ {
				time.Sleep(100 * time.Millisecond)
				if isDaemonRunning() {
					fmt.Printf("daemon 已启动 (PID: %d)\n", daemonCmd.Process.Pid)
					return nil
				}
			}

			fmt.Printf("daemon 已启动 (PID: %d)\n", daemonCmd.Process.Pid)
			return nil
		},
	}
}

// cmdStop 停止 daemon
func cmdStop() *cobra.Command {
	return &cobra.Command{
		Use:   "stop",
		Short: "停止后台 daemon",
		RunE: func(cmd *cobra.Command, args []string) error {
			if !isDaemonRunning() {
				fmt.Println("daemon 未在运行。")
				return nil
			}
			if err := sendSignal("stop"); err != nil {
				return fmt.Errorf("send stop signal: %w", err)
			}
			fmt.Println("已发送停止信号。")
			return nil
		},
	}
}

// isDaemonRunning 检查 daemon.pid 是否存在且进程仍在运行
func isDaemonRunning() bool {
	pidPath, err := internal.DaemonPidPath()
	if err != nil {
		return false
	}
	data, err := os.ReadFile(pidPath)
	if err != nil {
		return false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		return false
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	// Windows 上 FindProcess 总是成功，用 OpenProcess 检查进程是否真的存在
	handle, err := syscall.OpenProcess(syscall.PROCESS_QUERY_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	syscall.CloseHandle(handle)
	_ = proc
	return true
}

// sendReload 通知 daemon 重新加载配置，daemon 未运行时静默跳过
func sendReload() {
	if !isDaemonRunning() {
		return
	}
	_ = sendSignal("reload")
}

// sendSignal 向 daemon 发送指令
func sendSignal(msg string) error {
	conn, err := net.DialTimeout("tcp", "127.0.0.1:"+daemonPort, 2*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	_, err = conn.Write([]byte(msg))
	return err
}
