@echo off
echo Starting S-Network Backend Server...

cd backend

:: Create data directory if it doesn't exist
if not exist "data" (
    echo Creating data directory...
    mkdir data
)

:: Create uploads directory if it doesn't exist
if not exist "uploads" (
    echo Creating uploads directory...
    mkdir uploads
)

echo Starting server...
go run server.go

echo Server stopped.
pause 