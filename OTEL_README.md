# Go Custom Handler with OpenTelemetry and Azure Monitor DCE/DCR

This project demonstrates how to implement OpenTelemetry in a Go Azure Functions Custom Handler with Azure Monitor Data Collection Endpoint (DCE) and Data Collection Rule (DCR).

## Architecture Overview

```
┌─────────────────┐    ┌──────────────────┐    ┌─────────────────┐
│   Go Function   │───▶│  Azure Monitor   │───▶│ Log Analytics   │
│  (Custom Handler)│    │    DCE/DCR       │    │   Workspace     │
└─────────────────┘    └──────────────────┘    └─────────────────┘
         │                       │                        │
         ▼                       ▼                        ▼
  OpenTelemetry SDK      Data Collection      Custom Table:
  - Traces              Endpoint/Rule        OpenTelemetryData_CL
  - Metrics             - Authentication
  - Logs                - Data Transformation
```

## Features

- **OpenTelemetry Integration**: Full telemetry collection (traces, metrics, logs)
- **Azure Monitor DCE/DCR**: Secure data ingestion with custom data transformation
- **Managed Identity**: Secure authentication without credentials
- **Custom Telemetry**: Function-specific instrumentation and metrics
- **Infrastructure as Code**: Complete Bicep deployment templates

## Prerequisites

- Go 1.21 or later
- Azure CLI
- Azure Developer CLI (azd)
- Azure subscription with appropriate permissions

## Project Structure

```
├── GoCustomHandlers/
│   ├── GoCustomHandlers.go      # Original handler
│   ├── otel_handler.go          # OpenTelemetry-enabled handler
│   ├── go.mod                   # Go module dependencies
│   ├── host.json                # Azure Functions configuration
│   ├── local.settings.json      # Local development settings
│   └── hello/
│       └── function.json        # Function trigger configuration
├── Bicep/
│   ├── main.bicep              # Main infrastructure template
│   ├── main.bicepparam         # Parameters file
│   ├── abbreviations.json      # Azure resource naming
│   └── core/
│       ├── host/
│       │   └── function.bicep  # Function App resources
│       └── monitor/
│           ├── monitoring.bicep      # Application Insights & Log Analytics
│           └── datacollection.bicep  # DCE and DCR resources
└── ZipUtility/
    └── ZipUtility.ps1         # Deployment helper script
```

## Setup Instructions

### 1. Initialize Dependencies

Navigate to the GoCustomHandlers directory and download dependencies:

```bash
cd GoCustomHandlers
go mod tidy
```

### 2. Local Development

For local testing without Azure resources:

```bash
# Build the application
go build -o GoCustomHandlers .

# Start the function host
func start
```

The function will be available at `http://localhost:7071/api/hello`

### 3. Azure Deployment

#### Option A: Using Azure Developer CLI (Recommended)

```bash
# Initialize azd in the project root
azd init

# Set environment variables
azd env set AZURE_LOCATION "eastus"
azd env set AZURE_FUNCTION_RUNTIME "custom" 
azd env set AZURE_FUNCTION_RUNTIME_VERSION "1.0"

# Deploy infrastructure and application
azd up
```

#### Option B: Manual Bicep Deployment

```bash
# Create resource group
az group create --name rg-go-otel-demo --location eastus

# Deploy infrastructure
az deployment group create \
  --resource-group rg-go-otel-demo \
  --template-file Bicep/main.bicep \
  --parameters @Bicep/main.bicepparam

# Build and deploy function
go build -o GoCustomHandlers .
func azure functionapp publish <function-app-name>
```

### 4. Configure Role Assignments (Manual Step)

After deployment, assign the "Monitoring Metrics Publisher" role to your Function App's managed identity for the DCE:

```bash
# Get the Function App's principal ID
PRINCIPAL_ID=$(az functionapp identity show --name <function-app-name> --resource-group <resource-group> --query principalId -o tsv)

# Get the DCE resource ID
DCE_ID=$(az monitor data-collection endpoint show --name <dce-name> --resource-group <resource-group> --query id -o tsv)

# Assign role
az role assignment create \
  --assignee $PRINCIPAL_ID \
  --role "3913510d-42f4-4e42-8a64-420c390055eb" \
  --scope $DCE_ID
```

## OpenTelemetry Configuration

### Environment Variables

The application uses these environment variables for OpenTelemetry configuration:

```bash
OTEL_SERVICE_NAME=go-custom-handler
OTEL_SERVICE_VERSION=1.0.0
AZURE_DCE_ENDPOINT_URL=https://<dce-name>.<region>.ingest.monitor.azure.com
AZURE_DCR_IMMUTABLE_ID=dcr-<immutable-id>
```

### Key Features

1. **Automatic Instrumentation**: HTTP requests are automatically traced
2. **Custom Metrics**: Request counters and performance metrics
3. **Azure Integration**: Managed Identity authentication for secure data transmission
4. **Distributed Tracing**: Full request tracing across the function execution
5. **Custom Attributes**: Azure Function-specific metadata in telemetry

## Monitoring and Observability

### Log Analytics Queries

Query your telemetry data in Log Analytics:

```kusto
// View all OpenTelemetry data
OpenTelemetryData_CL
| order by TimeGenerated desc

// Filter by service
OpenTelemetryData_CL
| where ServiceName_s == "go-custom-handler"
| order by TimeGenerated desc

// View HTTP request traces
OpenTelemetryData_CL
| where OperationName_s == "http_request"
| project TimeGenerated, TraceId_s, Duration_d, StatusCode_d
| order by TimeGenerated desc
```

### Application Insights

The deployment also creates Application Insights for additional monitoring capabilities:

- Performance monitoring
- Dependency tracking
- Live metrics
- Alert rules

## Development Notes

### Switching Between Handlers

- **Original Handler**: Use `GoCustomHandlers.go` for basic functionality
- **OpenTelemetry Handler**: Use `otel_handler.go` for full telemetry integration

Update the executable name in `host.json` accordingly.

### Authentication Flow

1. Function App uses System-Assigned Managed Identity
2. Acquires token for Azure Monitor scope
3. Sends telemetry data to DCE with Bearer token
4. DCR processes and transforms data to Log Analytics

### Data Flow

```
Function Request → OpenTelemetry SDK → OTLP Exporter → DCE → DCR → Log Analytics → Custom Table
```

## Troubleshooting

### Common Issues

1. **401 Unauthorized**: Check role assignments for DCE access
2. **404 Not Found**: Verify DCE endpoint URL and DCR ID
3. **No Data in Log Analytics**: Check DCR data flow configuration
4. **Local Development**: OpenTelemetry falls back to stdout without Azure configuration

### Debug Commands

```bash
# Check Function App logs
az functionapp log tail --name <function-app-name> --resource-group <resource-group>

# Test DCE connectivity
curl -H "Authorization: Bearer $(az account get-access-token --scope https://monitor.azure.com/.default --query accessToken -o tsv)" \
     "https://<dce-endpoint>/dataCollectionRules/<dcr-id>/streams/Custom-MyTableRawData?api-version=2023-01-01"
```

## Security Considerations

- **No Hardcoded Secrets**: All authentication uses Managed Identity
- **Least Privilege**: Function only has necessary permissions for DCE
- **Encrypted Transit**: All telemetry data transmitted over HTTPS
- **Data Residency**: Data stored in specified Azure region

## Contributing

1. Fork the repository
2. Create a feature branch
3. Add tests for new functionality
4. Submit a pull request

## License

This project is licensed under the MIT License - see the LICENSE file for details.
