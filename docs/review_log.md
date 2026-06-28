# 1000 lines

## internal

### config.go

config file initialization and CRUD functions about the config file, use Mutex to ensure atomic

### conter.go

read .gitignore and count all files fit extensions

### notify.go

simple notify function

### watcher.go

relate to `rr add`, `rr remove` and check project

## rr

### main.go

cobra cli and communicate with daemon process

## rrd

### main.go

the daemon process which handle message form rr
