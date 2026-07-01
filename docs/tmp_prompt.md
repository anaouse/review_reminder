1.使用如下来获取行数，而不是遍历

bash -lc "git ls-files | xargs wc -l "
    1 .gitignore
  228 cmd/rr/main.go
  133 cmd/rrd/main.go
   31 docs/review_log.md
   20 go.mod
   35 go.sum
  193 internal/config.go
  106 internal/counter.go
   18 internal/notify.go
  235 internal/watcher.go
  140 introduction.md
   56 update_all.bat
 1196 total

2.没事，提交了然后.git文件夹发生变化再检查

3.你看看我的：

ls .git\
╭───┬─────────────────────┬──────┬────────┬────────────────╮
│ # │        name         │ type │  size  │    modified    │
├───┼─────────────────────┼──────┼────────┼────────────────┤
│ 0 │ .git\COMMIT_EDITMSG │ file │   24 B │ 3 days ago     │
│ 1 │ .git\HEAD           │ file │   21 B │ 10 minutes ago │
│ 2 │ .git\config         │ file │  130 B │ 10 minutes ago │
│ 3 │ .git\description    │ file │   73 B │ a week ago     │
│ 4 │ .git\hooks          │ dir  │ 4.0 kB │ a week ago     │
│ 5 │ .git\index          │ file │ 1.1 kB │ 3 days ago     │
│ 6 │ .git\info           │ dir  │    0 B │ a week ago     │
│ 7 │ .git\logs           │ dir  │    0 B │ a week ago     │
│ 8 │ .git\objects        │ dir  │ 8.1 kB │ 3 days ago     │
│ 9 │ .git\refs           │ dir  │    0 B │ a week ago     │
╰───┴─────────────────────┴──────┴────────┴────────────────╯

监控 .git/HEAD 和 .git/config吧

我还要说一下记得兼容目前已有的config文件，它的数据结构不要改变
