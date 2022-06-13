@echo off
setlocal

echo "start cleanup"

set shutdown_code=000
:cleanup_step
if %shutdown_code% neq 202 (
	for /f %%i in ('curl -X POST -s -w "%%{http_code}" http://localhost:60001/v1/cleanup') do ( set shutdown_code=%%i )
	echo "shutdown_code: %shutdown_code%"
	ping -n 5 127.0.0.1 > nul
	goto :cleanup_step
)


set shutdown_state="RESERVED"
:shutdown_step
if %shutdown_state% neq "FINISHED" (
	for /f %%i in ('curl http://localhost:60001/v1/cleanup-state ^| jq .state') do ( set shutdown_state=%%i )
	echo %shutdown_state%
	ping -n 5 127.0.0.1 > nul
	goto :shutdown_step
)

echo "finish cleanup"