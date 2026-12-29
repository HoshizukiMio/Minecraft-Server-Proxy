@echo off
setlocal
pushd "%~dp0"
powershell.exe -NoProfile -Command "$ErrorActionPreference='Stop'; $pw=Read-Host 'Choose an API password for this run (16+ characters)' -AsSecureString; if ($pw.Length -lt 16) {throw 'Use at least 16 characters'}; $env:MSP_ADMIN_PASSWORD=[System.Net.NetworkCredential]::new('', $pw).Password; & '.\Minecraft-Server-Proxy.exe'; exit $LASTEXITCODE"
popd
pause
endlocal
