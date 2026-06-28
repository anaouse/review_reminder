@echo off
setlocal

set SRC_DIR=D:\projects\review_reminder
set DST_DIR=D:\projects\global_exe

echo ========================================
echo Stopping review_reminder daemon...
echo ========================================
call rr stop 2>nul
echo.

echo ========================================
echo Tidying up dependencies...
echo ========================================
cd /d "%SRC_DIR%"
go mod tidy
echo.

echo ========================================
echo Compiling rr.exe (CLI)...
echo ========================================
go build -o rr.exe ./cmd/rr
if %errorlevel% neq 0 goto :error
echo rr.exe compiled successfully.
echo.

echo ========================================
echo Compiling rrd.exe (Daemon)...
echo ========================================
go build -ldflags="-H windowsgui" -o rrd.exe ./cmd/rrd
if %errorlevel% neq 0 goto :error
echo rrd.exe compiled successfully.
echo.

echo ========================================
echo Copying to %DST_DIR%...
echo ========================================
copy /Y "%SRC_DIR%\rr.exe" "%DST_DIR%\rr.exe"
if %errorlevel% neq 0 goto :error
copy /Y "%SRC_DIR%\rrd.exe" "%DST_DIR%\rrd.exe"
if %errorlevel% neq 0 goto :error
echo.

echo ========================================
echo All done! rr.exe and rrd.exe are ready.
echo ========================================
goto :end

:error
echo.
echo [ERROR] Build or copy failed. Check the output above.
pause
exit /b 1

:end
