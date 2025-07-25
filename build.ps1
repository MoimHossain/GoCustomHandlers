# PowerShell Build Script for Go OpenTelemetry Function

Write-Host "🚀 Building Go OpenTelemetry Azure Function..." -ForegroundColor Green

# Ensure we're in the right directory
$functionDir = "c:\GitHub\soninaren\GoCustomHandlers\GoCustomHandlers"
if (Test-Path $functionDir) {
    Set-Location $functionDir
    Write-Host "📂 Working directory: $functionDir" -ForegroundColor Cyan
} else {
    Write-Host "❌ Directory not found: $functionDir" -ForegroundColor Red
    exit 1
}

# Check if Go is available
if (-not (Get-Command "go" -ErrorAction SilentlyContinue)) {
    Write-Host "❌ Go is not installed or not in PATH" -ForegroundColor Red
    exit 1
}

Write-Host "📋 Go version:" -ForegroundColor Yellow
go version

# Clean any previous builds
if (Test-Path "GoCustomHandlers.exe") {
    Write-Host "🧹 Removing previous build..." -ForegroundColor Yellow
    Remove-Item "GoCustomHandlers.exe" -Force
}

# Tidy up dependencies
Write-Host "📦 Tidying Go modules..." -ForegroundColor Yellow
go mod tidy

if ($LASTEXITCODE -ne 0) {
    Write-Host "❌ go mod tidy failed" -ForegroundColor Red
    exit 1
}

# Download dependencies
Write-Host "⬇️  Downloading dependencies..." -ForegroundColor Yellow
go mod download

if ($LASTEXITCODE -ne 0) {
    Write-Host "❌ go mod download failed" -ForegroundColor Red
    exit 1
}

# Build the application
Write-Host "🔨 Building application..." -ForegroundColor Yellow
go build -o GoCustomHandlers.exe otel_handler.go

if ($LASTEXITCODE -ne 0) {
    Write-Host "❌ Build failed" -ForegroundColor Red
    exit 1
}

if (Test-Path "GoCustomHandlers.exe") {
    Write-Host "✅ Build successful! Created: GoCustomHandlers.exe" -ForegroundColor Green
    
    # Show file info
    $fileInfo = Get-ChildItem "GoCustomHandlers.exe"
    Write-Host "📁 File size: $([math]::Round($fileInfo.Length / 1MB, 2)) MB" -ForegroundColor Cyan
    Write-Host "📅 Created: $($fileInfo.CreationTime)" -ForegroundColor Cyan
    
    Write-Host "`n🏃 To test locally, run:" -ForegroundColor Yellow
    Write-Host "   func start" -ForegroundColor Cyan
    Write-Host "`n📍 Function will be available at:" -ForegroundColor Yellow
    Write-Host "   http://localhost:7071/api/hello" -ForegroundColor Cyan
} else {
    Write-Host "❌ Build completed but executable not found" -ForegroundColor Red
    exit 1
}
