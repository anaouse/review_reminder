# Review Reminder

一个轻量的本地代码行数监控工具。当你的项目代码量越过 1000、2000 这样的千位节点时，自动弹出系统通知提醒你做一次 code review，防止代码在没有审查的情况下野蛮生长。

## 工作原理

程序分为两个独立的可执行文件：

- **`rr.exe`**：命令行工具，负责管理监控列表、启动/停止后台进程
- **`rrd.exe`**：后台 daemon，隐藏运行，持续监听文件变化并统计行数

两者通过本地 TCP（`127.0.0.1:57321`）通信。CLI 修改配置后发送 `reload` 信号，daemon 热重载，无需重启。

配置和状态持久化到 `~/.review_remind/config.json`，daemon 日志写到 `~/.review_remind/daemon.log`。

### 行数统计规则

- 只统计代码文件（按后缀名白名单过滤）
- 自动读取项目根目录的 `.gitignore`，排除忽略的文件和目录
- 跳过 `.git` 目录
- 文件变化后 500ms debounce，避免保存时 IDE 连续触发多次统计

### 通知触发规则

每个项目独立记录上次触发的千位节点。比如在 1000 行时通知过，下次就等到 2000 行再通知，不会重复触发同一节点。

## 技术选型

| 库 | 用途 |
|---|---|
| [cobra](https://github.com/spf13/cobra) | CLI 命令框架，处理子命令和参数 |
| [fsnotify](https://github.com/fsnotify/fsnotify) | 跨平台文件系统监听 |
| [go-gitignore](https://github.com/sabhiram/go-gitignore) | 解析 `.gitignore` 规则，过滤不需要统计的文件 |
| [beeep](https://github.com/gen2brain/beeep) | 跨平台系统通知弹窗 |

daemon 隐藏窗口通过两层保证：编译时加 `-H windowsgui` flag，启动时设置 Windows `CREATE_NO_WINDOW` 标志。

## 代码文件后缀白名单

默认统计以下后缀的文件，可在 `config.json` 的 `extensions` 字段中自定义：

```
.go .js .ts .jsx .tsx .py .java .c .cpp .h .hpp
.cs .rb .php .swift .kt .rs .scala .vue .svelte
.css .scss .less .html .sql .sh .bash .ps1
```

## 编译

```bash
# 拉取依赖
go mod tidy

# 编译 CLI
go build -o rr.exe ./cmd/rr

# 编译 Daemon（-H windowsgui 隐藏控制台窗口）
go build -ldflags="-H windowsgui" -o rrd.exe ./cmd/rrd

# nushell 一起编译
go build -ldflags="-H windowsgui" -o rrd.exe ./cmd/rrd; go build -o rr.exe ./cmd/rr
```

将 `rr.exe` 和 `rrd.exe` 放在同一目录下，rr 启动 daemon 时会在自身所在目录寻找 `rrd.exe`。

## 使用方式

### 启动 daemon

```bash
rr start
```

### 添加项目到监控

```bash
# 添加当前目录
rr add

# 添加指定目录
rr add D:\projects\my_app
```

### 查看监控列表

```bash
rr list
```

输出示例：

```
序号    已通知阈值  路径
------------------------------------------------------------
1       2000        D:\projects\my_app
2       0           D:\projects\another_project
```

### 移除项目

```bash
# 移除当前目录
rr remove

# 移除指定目录
rr remove D:\projects\my_app
```

### 停止 daemon

```bash
rr stop
```

## 项目结构

```
review_remind/
├── cmd/
│   ├── rr/
│   │   └── main.go        # CLI 入口，五个子命令
│   └── rrd/
│       └── main.go        # Daemon 入口，TCP 监听 + 事件循环
├── internal/
│   ├── config.go          # 配置读写、项目增删、阈值更新
│   ├── counter.go         # 行数统计、gitignore 过滤、阈值判断
│   ├── notify.go          # 系统通知封装
│   └── watcher.go         # fsnotify 多项目管理、debounce、热重载
├── go.mod
└── introduction.md
```
