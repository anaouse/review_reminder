package main

import (
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"review_reminder/internal"
)

const daemonPort = "57321"

func main() {
	// 设置日志输出到文件
	if err := setupLogger(); err != nil {
		fmt.Fprintf(os.Stderr, "setup logger: %v\n", err)
	}

	// 写入 PID 文件
	if err := writePid(); err != nil {
		log.Fatalf("write pid: %v", err)
	}
	defer removePid()

	// 初始化 watcher
	watcher, err := internal.NewWatcher()
	if err != nil {
		log.Fatalf("new watcher: %v", err)
	}

	// 加载配置，初始化监听
	cfg, err := internal.LoadConfig()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	if err := watcher.Reload(cfg.Projects); err != nil {
		log.Printf("initial reload: %v", err)
	}
	log.Printf("daemon started, watching %d project(s)", len(cfg.Projects))

	// 启动 TCP 服务，接收 CLI 的 reload 信号
	go listenReload(watcher)

	// 启动文件监听事件循环（goroutine）
	go watcher.Run()

	// 等待系统信号退出
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("daemon stopping...")
	watcher.Stop()
}

// listenReload 监听 CLI 发来的 reload 指令
func listenReload(watcher *internal.Watcher) {
	ln, err := net.Listen("tcp", "127.0.0.1:"+daemonPort)
	if err != nil {
		log.Fatalf("listen reload port: %v", err)
	}
	defer ln.Close()

	buf := make([]byte, 64)
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		n, _ := conn.Read(buf)
		msg := string(buf[:n])
		conn.Close()

		if msg == "reload" {
			cfg, err := internal.LoadConfig()
			if err != nil {
				log.Printf("reload config: %v", err)
				continue
			}
			if err := watcher.Reload(cfg.Projects); err != nil {
				log.Printf("reload watcher: %v", err)
				continue
			}
			log.Printf("reloaded, watching %d project(s)", len(cfg.Projects))
		}

		if msg == "stop" {
			log.Println("received stop signal")
			watcher.Stop()
			removePid()
			ln.Close()
			os.Exit(0)
		}
	}
}

// writePid 将当前进程 PID 写入 daemon.pid
func writePid() error {
	path, err := internal.DaemonPidPath()
	if err != nil {
		return err
	}
	return os.WriteFile(path, []byte(fmt.Sprintf("%d", os.Getpid())), 0644)
}

// removePid 删除 daemon.pid 文件
func removePid() {
	path, _ := internal.DaemonPidPath()
	_ = os.Remove(path)
}

// setupLogger write daemon process log to ~/.review_reminder/daemon.log
func setupLogger() error {
	dir, err := internal.ConfigDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	logPath := filepath.Join(dir, "daemon.log")
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	log.SetOutput(f)
	log.SetFlags(log.LstdFlags | log.Lshortfile)
	return nil
}
