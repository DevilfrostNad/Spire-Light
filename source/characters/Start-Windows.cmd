@echo off
setlocal
pushd "%~dp0" || exit /b 1
if exist "source\characters\window.py" cd source\characters
where py >nul 2>nul
if errorlevel 1 (
    python -B window.py
) else (
    py -3 -B window.py
)
if errorlevel 1 (
    echo Spire Light needs Python 3.11 or newer with Tcl/Tk.
    pause
    popd
    exit /b 1
)
popd
