@echo off
cd /d "%~dp0"
set "PATH=%PATH%;C:\Program Files\Go\bin"
where go >nul 2>nul
if errorlevel 1 goto utango
echo Bygger spelet...
go build -o rockspelet.exe . || (pause & exit /b 1)
goto starta

:utango
if not exist rockspelet.exe (
  echo Go saknas. Installera det fran https://go.dev/dl/ och prova igen.
  pause
  exit /b 1
)
echo Go saknas, startar det spel som redan ar byggt.

:starta
.\rockspelet.exe -oppna %*
pause
