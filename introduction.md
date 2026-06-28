# Review Reminder

A lightweight, local lines-of-code (LOC) monitoring tool. When your project's code volume crosses millenary thresholds (like 1,000 or 2,000 lines), it automatically triggers a system notification to remind you to conduct a code review, preventing codebase bloat and unverified growth.

## How It Works

The program consists of two independent executables:

* **`rr.exe`**: A command-line tool responsible for managing the watch list and starting/stopping the background process.
* **`rrd.exe`**: A background daemon that runs silently, continuously listening for file system changes and calculating line counts. （attension: while monitoring target dir, it will deny your access maybe）

The two communicate via local TCP (`127.0.0.1:57321`). When the CLI modifies the configuration, it sends a `reload` signal, triggering a hot reload of the daemon without requiring a restart.

Configurations and states are persisted to `~/.review_reminder/config.json`, while daemon logs are written to `~/.review_reminder/daemon.log`.

### LOC Counting Rules

* Only counts source code files (filtered by an extension whitelist).
* Automatically reads the `.gitignore` file in the project root directory to exclude ignored files and folders.
* Skips the `.git` directory entirely.
* Implements a 500ms debounce after file changes to prevent IDE auto-saves from triggering multiple consecutive counts.

### Notification Rules

Each project independently records its last triggered millenary threshold. For example, if a notification was sent at 1,000 lines, the next alert will not trigger until the code reaches 2,000 lines, ensuring no duplicate notifications for the same milestone.

## Technology Stack

| Library | Usage |
| --- | --- |
| [cobra](https://github.com/spf13/cobra) | CLI command framework to handle subcommands and arguments |
| [fsnotify](https://github.com/fsnotify/fsnotify) | Cross-platform file system notifications/watching |
| [go-gitignore](https://github.com/sabhiram/go-gitignore) | Parses `.gitignore` rules to filter out unwanted files |
| [beeep](https://github.com/gen2brain/beeep) | Cross-platform system notifications and alerts |

The daemon guarantees a hidden window through a dual approach: applying the `-H windowsgui` flag during compilation, and setting the Windows `CREATE_NO_WINDOW` flag upon process invocation.

## File Extension Whitelist

By default, the tool tracks files with the following extensions, which can be customized under the `extensions` field in `config.json`:

```
.go .js .ts .jsx .tsx .py .java .c .cpp .h .hpp
.cs .rb .php .swift .kt .rs .scala .vue .svelte
.css .scss .less .html .sql .sh .bash .ps1

```

## Compilation

```bash
# Fetch and tidy up dependencies
go mod tidy

# Compile the CLI
go build -o rr.exe ./cmd/rr

# Compile the Daemon (-H windowsgui hides the console window)
go build -ldflags="-H windowsgui" -o rrd.exe ./cmd/rrd

# Compile both together using Nushell
go build -ldflags="-H windowsgui" -o rrd.exe ./cmd/rrd; go build -o rr.exe ./cmd/rr

```

Place `rr.exe` and `rrd.exe` in the same directory. When `rr` starts the daemon, it will look for `rrd.exe` in its own execution path.

## Usage

### Start the Daemon

```bash
rr start

```

### Add a Project to the Watch List

```bash
# Add the current directory
rr add

# Add a specific directory
rr add D:\projects\my_app

```

### View the Watch List

```bash
rr list

```

Example Output:

```
Index   Notified Threshold   Path
------------------------------------------------------------
1       2000                 D:\projects\my_app
2       0                    D:\projects\another_project

```

### Remove a Project

```bash
# Remove the current directory
rr remove

# Remove a specific directory
rr remove D:\projects\my_app

```

### Stop the Daemon

```bash
rr stop

```

## Project Structure

```
review_reminder/
├── cmd/
│   ├── rr/
│   │   └── main.go        # CLI entry point, handles the 5 subcommands
│   └── rrd/
│       └── main.go        # Daemon entry point, handles TCP listening & event loops
├── internal/
│   ├── config.go          # Config I/O, project CRUD, threshold updates
│   ├── counter.go         # LOC counting, gitignore filtering, threshold validation
│   ├── notify.go          # System notification wrapper
│   └── watcher.go         # Multi-project fsnotify management, debounce, hot reload
├── go.mod
└── introduction.md

```
