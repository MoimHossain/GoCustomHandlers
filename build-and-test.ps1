# Build and Test Script for OpenTelemetry Go Function

Write-Host "🚀 Setting up OpenTelemetry Go Azure Function..." -ForegroundColor Green

# Navigate to function directory
Set-Location "GoCustomHandlers"

# Check if Go is installed
if (-not (Get-Command "go" -ErrorAction SilentlyContinue)) {
    Write-Host "❌ Go is not installed or not in PATH" -ForegroundColor Red
    exit 1
}

Write-Host "📦 Installing Go dependencies..." -ForegroundColor Yellow
go mod tidy

if ($LASTEXITCODE -ne 0) {
    Write-Host "❌ Failed to install Go dependencies" -ForegroundColor Red
    exit 1
}

Write-Host "🔨 Building the application..." -ForegroundColor Yellow

# Build for local testing
go build -o GoCustomHandlers otel_handler.go

if ($LASTEXITCODE -ne 0) {
    Write-Host "❌ Build failed" -ForegroundColor Red
    exit 1
}

Write-Host "✅ Build completed successfully!" -ForegroundColor Green

# Check if Azure Functions Core Tools is installed
if (Get-Command "func" -ErrorAction SilentlyContinue) {
    Write-Host "🏃 Starting local function host..." -ForegroundColor Yellow
    Write-Host "📍 Function will be available at: http://localhost:7071/api/hello" -ForegroundColor Cyan
    Write-Host "🛑 Press Ctrl+C to stop the server" -ForegroundColor Cyan
    Write-Host ""
    
    # Start function host
    func start
} else {
    Write-Host "⚠️  Azure Functions Core Tools not found" -ForegroundColor Yellow
    Write-Host "📥 Install with: npm install -g azure-functions-core-tools@4 --unsafe-perm true" -ForegroundColor Cyan
    Write-Host "🏃 Manual start: func start" -ForegroundColor Cyan
    Write-Host "📍 Function will be available at: http://localhost:7071/api/hello" -ForegroundColor Cyan
}
