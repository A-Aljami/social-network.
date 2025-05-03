@echo off
echo Starting S-Network Frontend...

:: No need to change directory if batch file is in the root
echo Installing dependencies...
npm install

echo Starting development server...
npm run dev

echo Frontend server stopped.
pause 