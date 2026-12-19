@echo off
setlocal
cd /d "%~dp0"
powershell.exe -NoProfile -NonInteractive -Command "$exe=(Resolve-Path -LiteralPath '.\RCFRP.exe').Path; Get-Process -Name RCFRP -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq $exe } | Stop-Process -Force"
