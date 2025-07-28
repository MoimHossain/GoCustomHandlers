package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.17.0"
	"go.opentelemetry.io/otel/trace"
)

// AzureMonitorExporter sends telemetry to Azure Monitor DCE
type AzureMonitorExporter struct {
	dceEndpoint string
	dcrRuleId   string
	streamName  string
	credential  azcore.TokenCredential
	httpClient  *http.Client
}

// Global telemetry components
var (
	tracer            trace.Tracer
	meter             metric.Meter
	counter           metric.Int64Counter
	requestDuration   metric.Float64Histogram
	azureExporter     *AzureMonitorExporter
	otelInitialized   bool
	otelShutdown      func(context.Context) error
)

// TelemetryData represents the data structure for Azure Monitor traces
type TelemetryData struct {
	TimeGenerated  time.Time              `json:"TimeGenerated"`
	TraceId        string                 `json:"TraceId"`
	SpanId         string                 `json:"SpanId"`
	OperationName  string                 `json:"OperationName"`
	ServiceName    string                 `json:"ServiceName"`
	ServiceVersion string                 `json:"ServiceVersion"`
	Level          string                 `json:"Level"`
	Message        string                 `json:"Message"`
	StatusCode     int                    `json:"StatusCode"`
	Duration       float64                `json:"Duration"`
	Properties     map[string]interface{} `json:"Properties"`
}

// MetricData represents the data structure for Azure Monitor metrics
type MetricData struct {
	TimeGenerated  time.Time              `json:"TimeGenerated"`
	MetricName     string                 `json:"MetricName"`
	MetricValue    float64                `json:"MetricValue"`
	MetricUnit     string                 `json:"MetricUnit"`
	ServiceName    string                 `json:"ServiceName"`
	ServiceVersion string                 `json:"ServiceVersion"`
	Operation      string                 `json:"Operation"`
	StatusCode     int                    `json:"StatusCode"`
	Properties     map[string]interface{} `json:"Properties"`
}

// InvokeResponse represents the Azure Functions response structure
type InvokeResponse struct {
	Outputs     map[string]interface{} `json:"Outputs"`
	Logs        []string               `json:"Logs"`
	ReturnValue interface{}            `json:"ReturnValue"`
}

// HttpResponse represents the HTTP response structure
type HttpResponse struct {
	StatusCode int                    `json:"statusCode"`
	Body       string                 `json:"body"`
	Headers    map[string]interface{} `json:"headers"`
}

// NewAzureMonitorExporter creates a new Azure Monitor exporter
func NewAzureMonitorExporter(dceEndpoint, dcrRuleId, streamName string, cred azcore.TokenCredential) *AzureMonitorExporter {
	return &AzureMonitorExporter{
		dceEndpoint: dceEndpoint,
		dcrRuleId:   dcrRuleId,
		streamName:  streamName,
		credential:  cred,
		httpClient:  &http.Client{Timeout: 30 * time.Second},
	}
}

// SendTelemetry sends telemetry data to Azure Monitor DCE
func (e *AzureMonitorExporter) SendTelemetry(ctx context.Context, data []TelemetryData) error {
	fmt.Printf("=== [AZURE MONITOR] SendTelemetry called ===\n")
	
	if e.credential == nil {
		log.Printf("No credential available, skipping Azure Monitor export")
		return nil
	}

	fmt.Printf("Getting access token for Azure Monitor...\n")
	// Get access token
	token, err := e.credential.GetToken(ctx, policy.TokenRequestOptions{
		Scopes: []string{"https://monitor.azure.com/.default"},
	})
	if err != nil {
		return fmt.Errorf("failed to get access token: %w", err)
	}
	fmt.Printf("Access token obtained successfully\n")

	// Prepare the request
	jsonData, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("failed to marshal telemetry data: %w", err)
	}

	url := fmt.Sprintf("%s/dataCollectionRules/%s/streams/%s?api-version=2023-01-01", e.dceEndpoint, e.dcrRuleId, e.streamName)
	fmt.Printf("Sending telemetry to URL: %s\n", url)
	fmt.Printf("Payload size: %d bytes\n", len(jsonData))

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+token.Token)
	req.Header.Set("Content-Type", "application/json")

	fmt.Printf("Making HTTP request to Azure Monitor...\n")
	resp, err := e.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	fmt.Printf("Azure Monitor response status: %d\n", resp.StatusCode)
	fmt.Printf("Expected status: %d (No Content) or %d (OK)\n", http.StatusNoContent, http.StatusOK)
	
	// Always read the response body for debugging purposes
	bodyBytes, readErr := io.ReadAll(resp.Body)
	if readErr != nil {
		fmt.Printf("Failed to read response body: %v\n", readErr)
	} else {
		if len(bodyBytes) > 0 {
			fmt.Printf("Response body: %s\n", string(bodyBytes))
		} else {
			fmt.Printf("Response body is empty\n")
		}
	}
	
	// Accept both 204 (No Content) and 200 (OK) as success
	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	fmt.Printf("Successfully sent %d telemetry records to Azure Monitor\n", len(data))
	return nil
}

// SendMetrics sends metric data to Azure Monitor DCE
func (e *AzureMonitorExporter) SendMetrics(ctx context.Context, data []MetricData) error {
	fmt.Printf("=== [AZURE MONITOR] SendMetrics called ===\n")
	
	if e.credential == nil {
		log.Printf("No credential available, skipping Azure Monitor metric export")
		return nil
	}

	fmt.Printf("Getting access token for Azure Monitor metrics...\n")
	// Get access token
	token, err := e.credential.GetToken(ctx, policy.TokenRequestOptions{
		Scopes: []string{"https://monitor.azure.com/.default"},
	})
	if err != nil {
		return fmt.Errorf("failed to get access token: %w", err)
	}
	fmt.Printf("Access token obtained successfully for metrics\n")

	// Prepare the request
	jsonData, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("failed to marshal metric data: %w", err)
	}

	// Using a different stream name for metrics
	metricStreamName := "Custom-MetricsStream"
	url := fmt.Sprintf("%s/dataCollectionRules/%s/streams/%s?api-version=2023-01-01", e.dceEndpoint, e.dcrRuleId, metricStreamName)
	fmt.Printf("Sending metrics to URL: %s\n", url)
	fmt.Printf("Metric payload size: %d bytes\n", len(jsonData))

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return fmt.Errorf("failed to create metric request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+token.Token)
	req.Header.Set("Content-Type", "application/json")

	fmt.Printf("Making HTTP request to Azure Monitor for metrics...\n")
	resp, err := e.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send metric request: %w", err)
	}
	defer resp.Body.Close()

	fmt.Printf("Azure Monitor metric response status: %d\n", resp.StatusCode)
	fmt.Printf("Expected status: %d (No Content) or %d (OK)\n", http.StatusNoContent, http.StatusOK)
	
	// Always read the response body for debugging purposes
	bodyBytes, readErr := io.ReadAll(resp.Body)
	if readErr != nil {
		fmt.Printf("Failed to read metric response body: %v\n", readErr)
	} else {
		if len(bodyBytes) > 0 {
			fmt.Printf("Metric response body: %s\n", string(bodyBytes))
		} else {
			fmt.Printf("Metric response body is empty\n")
		}
	}
	
	// Accept both 204 (No Content) and 200 (OK) as success
	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected metric status code: %d", resp.StatusCode)
	}

	fmt.Printf("Successfully sent %d metric records to Azure Monitor\n", len(data))
	return nil
}

// initTelemetry initializes OpenTelemetry with Azure Monitor
func initTelemetry(ctx context.Context) (func(context.Context) error, error) {
	fmt.Printf("=== [OTEL INIT] Starting telemetry initialization ===\n")
	
	// Get configuration from environment
	serviceName := os.Getenv("OTEL_SERVICE_NAME")
	if serviceName == "" {
		serviceName = "go-custom-handler"
	}

	serviceVersion := os.Getenv("OTEL_SERVICE_VERSION")
	if serviceVersion == "" {
		serviceVersion = "1.0.0"
	}

	dceEndpoint := os.Getenv("AZURE_DCE_ENDPOINT_URL")
	dcrImmutableId := os.Getenv("AZURE_DCR_IMMUTABLE_ID")

	fmt.Printf("Initializing telemetry - Service: %s, Version: %s\n", serviceName, serviceVersion)
	fmt.Printf("DCE Endpoint: %s\n", dceEndpoint)
	fmt.Printf("DCR ID: %s\n", dcrImmutableId)

	// Create resource with service information
	res, err := resource.New(
		context.Background(),
		resource.WithAttributes(
			semconv.ServiceNameKey.String(serviceName),
			semconv.ServiceVersionKey.String(serviceVersion),
			attribute.String("cloud.provider", "azure"),
			attribute.String("azure.function.name", serviceName),
		),
		resource.WithSchemaURL(semconv.SchemaURL),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create resource: %w", err)
	}

	// Initialize Azure credential and exporter
	if dceEndpoint != "" && dcrImmutableId != "" {
		fmt.Printf("Azure Monitor configuration found, creating credentials...\n")
		cred, err := azidentity.NewDefaultAzureCredential(nil)
		if err != nil {
			log.Printf("Failed to create Azure credential: %v", err)
			fmt.Printf("Azure credential creation failed, will continue without Azure Monitor\n")
		} else {
			fmt.Printf("Azure credential created successfully\n")
			azureExporter = NewAzureMonitorExporter(dceEndpoint, dcrImmutableId, "Custom-OpenTelemetryStream", cred)
			fmt.Println("Azure Monitor exporter initialized")
		}
	} else {
		fmt.Println("Azure Monitor configuration not found, using local telemetry only")
		if dceEndpoint == "" {
			fmt.Println("  - AZURE_DCE_ENDPOINT_URL is missing")
		}
		if dcrImmutableId == "" {
			fmt.Println("  - AZURE_DCR_IMMUTABLE_ID is missing")
		}
	}

	// Set up a simple trace provider for basic instrumentation
	tracerProvider := sdktrace.NewTracerProvider(
		sdktrace.WithResource(res),
		sdktrace.WithSampler(sdktrace.AlwaysSample()),
	)

	// Set up a simple metric provider
	meterProvider := sdkmetric.NewMeterProvider(
		sdkmetric.WithResource(res),
	)

	// Set global providers
	otel.SetTracerProvider(tracerProvider)
	otel.SetMeterProvider(meterProvider)
	otel.SetTextMapPropagator(propagation.TraceContext{})

	// Initialize global telemetry components
	tracer = otel.Tracer(serviceName, trace.WithInstrumentationVersion(serviceVersion))
	meter = otel.Meter(serviceName, metric.WithInstrumentationVersion(serviceVersion))

	// Create metrics
	counter, err = meter.Int64Counter(
		"http_requests_total",
		metric.WithDescription("Total number of HTTP requests"),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create counter: %w", err)
	}

	// Create histogram for request duration metrics
	requestDuration, err = meter.Float64Histogram(
		"http_request_duration_seconds",
		metric.WithDescription("Duration of HTTP requests in seconds"),
		metric.WithUnit("s"),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create request duration histogram: %w", err)
	}

	fmt.Println("OpenTelemetry initialized successfully")

	// Return shutdown function
	return func(ctx context.Context) error {
		if err := tracerProvider.Shutdown(ctx); err != nil {
			return fmt.Errorf("failed to shutdown tracer provider: %w", err)
		}
		if err := meterProvider.Shutdown(ctx); err != nil {
			return fmt.Errorf("failed to shutdown meter provider: %w", err)
		}
		return nil
	}, nil
}

// sendOtelToAzure initializes OTEL if not already done and sends telemetry to Azure Monitor
func sendOtelToAzure(ctx context.Context, spanCtx trace.SpanContext, operationName, message string, statusCode int, duration time.Duration, properties map[string]interface{}) {
	fmt.Printf("=== [OTEL DEBUG] sendOtelToAzure called ===\n")
	
	// Initialize OTEL if not already done
	if !otelInitialized {
		fmt.Println("OTEL not initialized, initializing now...")
		shutdown, err := initTelemetry(ctx)
		if err != nil {
			log.Printf("Failed to initialize OTEL during sendOtelToAzure: %v", err)
			return
		}
		otelShutdown = shutdown
		otelInitialized = true
		fmt.Println("OTEL initialization completed in sendOtelToAzure")
	}

	// Check if we have a valid span context
	if !spanCtx.IsValid() {
		log.Printf("Invalid span context, cannot send telemetry")
		return
	}

	// If Azure exporter is not available, skip sending telemetry
	if azureExporter == nil {
		log.Printf("Azure exporter not available, skipping telemetry send")
		
		// Debug: Check environment variables
		dceEndpoint := os.Getenv("AZURE_DCE_ENDPOINT_URL")
		dcrImmutableId := os.Getenv("AZURE_DCR_IMMUTABLE_ID")
		fmt.Printf("DEBUG - DCE Endpoint: '%s'\n", dceEndpoint)
		fmt.Printf("DEBUG - DCR ID: '%s'\n", dcrImmutableId)
		
		if dceEndpoint == "" {
			log.Printf("AZURE_DCE_ENDPOINT_URL environment variable is not set")
		}
		if dcrImmutableId == "" {
			log.Printf("AZURE_DCR_IMMUTABLE_ID environment variable is not set")
		}
		return
	}

	fmt.Printf("Azure exporter available, preparing telemetry data...\n")

	serviceName := os.Getenv("OTEL_SERVICE_NAME")
	if serviceName == "" {
		serviceName = "go-custom-handler"
	}

	serviceVersion := os.Getenv("OTEL_SERVICE_VERSION")
	if serviceVersion == "" {
		serviceVersion = "1.0.0"
	}

	telemetryData := []TelemetryData{
		{
			TimeGenerated:  time.Now(),
			TraceId:        spanCtx.TraceID().String(),
			SpanId:         spanCtx.SpanID().String(),
			OperationName:  operationName,
			ServiceName:    serviceName,
			ServiceVersion: serviceVersion,
			Level:          "Info",
			Message:        message,
			StatusCode:     statusCode,
			Duration:       duration.Seconds(),
			Properties:     properties,
		},
	}

	fmt.Printf("Telemetry data prepared - TraceId: %s, SpanId: %s\n", spanCtx.TraceID().String(), spanCtx.SpanID().String())

	// Send telemetry asynchronously to avoid blocking the request
	go func() {
		fmt.Printf("Attempting to send telemetry to Azure Monitor...\n")
		if err := azureExporter.SendTelemetry(context.Background(), telemetryData); err != nil {
			log.Printf("Failed to send telemetry to Azure Monitor: %v", err)
		} else {
			fmt.Printf("Telemetry sent successfully to Azure Monitor\n")
		}
	}()
}

// sendMetricsToAzure initializes OTEL if not already done and sends metrics to Azure Monitor
func sendMetricsToAzure(ctx context.Context, metricName string, metricValue float64, unit string, operation string, statusCode int, properties map[string]interface{}) {
	fmt.Printf("=== [METRIC DEBUG] sendMetricsToAzure called ===\n")
	
	// Initialize OTEL if not already done
	if !otelInitialized {
		fmt.Println("OTEL not initialized for metrics, initializing now...")
		shutdown, err := initTelemetry(ctx)
		if err != nil {
			log.Printf("Failed to initialize OTEL during sendMetricsToAzure: %v", err)
			return
		}
		otelShutdown = shutdown
		otelInitialized = true
		fmt.Println("OTEL initialization completed in sendMetricsToAzure")
	}

	// If Azure exporter is not available, skip sending metrics
	if azureExporter == nil {
		log.Printf("Azure exporter not available, skipping metric send")
		
		// Debug: Check environment variables
		dceEndpoint := os.Getenv("AZURE_DCE_ENDPOINT_URL")
		dcrImmutableId := os.Getenv("AZURE_DCR_IMMUTABLE_ID")
		fmt.Printf("DEBUG - DCE Endpoint: '%s'\n", dceEndpoint)
		fmt.Printf("DEBUG - DCR ID: '%s'\n", dcrImmutableId)
		
		if dceEndpoint == "" {
			log.Printf("AZURE_DCE_ENDPOINT_URL environment variable is not set")
		}
		if dcrImmutableId == "" {
			log.Printf("AZURE_DCR_IMMUTABLE_ID environment variable is not set")
		}
		return
	}

	fmt.Printf("Azure exporter available, preparing metric data...\n")

	serviceName := os.Getenv("OTEL_SERVICE_NAME")
	if serviceName == "" {
		serviceName = "go-custom-handler"
	}

	serviceVersion := os.Getenv("OTEL_SERVICE_VERSION")
	if serviceVersion == "" {
		serviceVersion = "1.0.0"
	}

	metricData := []MetricData{
		{
			TimeGenerated:  time.Now(),
			MetricName:     metricName,
			MetricValue:    metricValue,
			MetricUnit:     unit,
			ServiceName:    serviceName,
			ServiceVersion: serviceVersion,
			Operation:      operation,
			StatusCode:     statusCode,
			Properties:     properties,
		},
	}

	fmt.Printf("Metric data prepared - Name: %s, Value: %f, Unit: %s\n", metricName, metricValue, unit)

	// Send metrics asynchronously to avoid blocking the request
	go func() {
		fmt.Printf("Attempting to send metrics to Azure Monitor...\n")
		if err := azureExporter.SendMetrics(context.Background(), metricData); err != nil {
			log.Printf("Failed to send metrics to Azure Monitor: %v", err)
		} else {
			fmt.Printf("Metrics sent successfully to Azure Monitor\n")
		}
	}()
}

// simpleHttpTriggerHandler handles HTTP requests with OpenTelemetry instrumentation
func simpleHttpTriggerHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	
	// Initialize OTEL if not already done (lazy initialization)
	if !otelInitialized {
		fmt.Println("OTEL not initialized in handler, initializing now...")
		shutdown, err := initTelemetry(ctx)
		if err != nil {
			log.Printf("Failed to initialize OTEL in handler: %v", err)
			// Continue without OTEL functionality
		} else {
			otelShutdown = shutdown
			otelInitialized = true
			fmt.Println("OTEL initialization completed in handler")
		}
	}

	var span trace.Span
	// Only start span if OTEL is properly initialized
	if otelInitialized && tracer != nil {
		ctx, span = tracer.Start(ctx, "http_request",
			trace.WithAttributes(
				semconv.HTTPMethodKey.String(r.Method),
				semconv.HTTPURLKey.String(r.URL.String()),
				semconv.HTTPUserAgentKey.String(r.Header.Get("User-Agent")),
			),
		)
		defer span.End()
	}

	startTime := time.Now()
	t := time.Now()

	// Log request details
	fmt.Printf("=== [OTEL] Request started at: %s ===\n", t.Format("2006-01-02 15:04:05"))
	fmt.Println("Method:", r.Method)
	fmt.Println("URL:", r.URL)
	fmt.Println("Host:", r.Host)
	fmt.Println("RemoteAddr:", r.RemoteAddr)

	ua := r.Header.Get("User-Agent")
	fmt.Printf("User-Agent: %s\n", ua)
	invocationId := r.Header.Get("X-Azure-Functions-InvocationId")
	fmt.Printf("InvocationId: %s\n", invocationId)

	// Add custom attributes to span if span exists
	if span != nil {
		span.SetAttributes(
			attribute.String("azure.function.invocation_id", invocationId),
			attribute.String("http.remote_addr", r.RemoteAddr),
		)
	}

	queryParams := r.URL.Query()
	if len(queryParams) > 0 {
		fmt.Println("Query parameters:")
		for k, v := range queryParams {
			fmt.Printf("  %s: %v\n", k, v)
			if span != nil {
				span.SetAttributes(attribute.StringSlice("http.query."+k, v))
			}
		}
	}

	// Increment request counter if counter exists
	if counter != nil {
		counter.Add(ctx, 1, metric.WithAttributes(
			attribute.String("method", r.Method),
			attribute.String("endpoint", "/hello"),
		))
	}

	outputs := make(map[string]interface{})

	// Create proper HTTP response structure
	httpResponse := HttpResponse{
		StatusCode: 200,
		Body:       `{"hello":"world","message":"API executed successfully with OpenTelemetry and Azure Monitor DCE/DCR","timestamp":"` + t.Format("2006-01-02 15:04:05") + `"}`,
		Headers: map[string]interface{}{
			"Content-Type": "application/json",
		},
	}

	outputs["res"] = httpResponse

	response := InvokeResponse{
		Outputs:     outputs,
		Logs:        nil,
		ReturnValue: nil,
	}

	// Set response headers
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	// Record response status if span exists
	if span != nil {
		span.SetAttributes(attribute.Int("http.status_code", 200))
	}

	if err := json.NewEncoder(w).Encode(response); err != nil {
		log.Printf("Failed to write output: %v", err)
		if span != nil {
			span.SetAttributes(attribute.String("error", err.Error()))
			span.SetStatus(codes.Error, "Failed to encode response")
		}
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	duration := time.Since(startTime)
	if span != nil {
		span.SetAttributes(attribute.Int64("duration_ms", duration.Milliseconds()))
	}

	// Record request duration histogram if histogram exists
	if requestDuration != nil {
		requestDuration.Record(ctx, duration.Seconds(), metric.WithAttributes(
			attribute.String("method", r.Method),
			attribute.String("endpoint", "/hello"),
			attribute.Int("status_code", 200),
		))
		fmt.Printf("Request duration recorded: %v seconds\n", duration.Seconds())
	}

	// Send telemetry to Azure Monitor (will initialize OTEL if needed)
	properties := map[string]interface{}{
		"invocation_id": invocationId,
		"user_agent":    ua,
		"remote_addr":   r.RemoteAddr,
		"method":        r.Method,
		"url":           r.URL.String(),
	}

	// Only send telemetry if span was created successfully
	if span != nil {
		sendOtelToAzure(ctx, span.SpanContext(), "http_request", "[MOIMHA] 1.0.1 HTTP request processed successfully", 200, duration, properties)
	} else {
		log.Printf("Span not available, skipping telemetry send")
	}

	// Send metrics to Azure Monitor - demonstrating metric telemetry scenario
	metricProperties := map[string]interface{}{
		"invocation_id": invocationId,
		"method":        r.Method,
		"endpoint":      "/hello",
		"user_agent":    ua,
	}
	
	// Send request duration metric
	sendMetricsToAzure(ctx, "http_request_duration_seconds", duration.Seconds(), "seconds", "http_request", 200, metricProperties)
	
	// Send request count metric (alternative to OTEL counter for Azure Monitor)
	sendMetricsToAzure(ctx, "http_requests_total", 1.0, "count", "http_request", 200, metricProperties)

	fmt.Printf("Response sent successfully at: %s (duration: %v)\n", t.Format("2006-01-02 15:04:05"), duration)
}

func main() {
	ctx := context.Background()

	// Get the custom handler port
	customHandlerPort, exists := os.LookupEnv("FUNCTIONS_CUSTOMHANDLER_PORT")
	if !exists {
		customHandlerPort = "8080" // Default port for local development
		fmt.Println("FUNCTIONS_CUSTOMHANDLER_PORT not set, using default: 8080")
	} else {
		fmt.Println("FUNCTIONS_CUSTOMHANDLER_PORT: " + customHandlerPort)
	}

	// Set up HTTP routes - no OTEL initialization here
	mux := http.NewServeMux()

	// Note: We're not wrapping with otelhttp.NewHandler here to avoid early OTEL initialization
	// OTEL will be initialized lazily when the first request comes in
	mux.Handle("/api/hello", http.HandlerFunc(simpleHttpTriggerHandler))

	// Ensure proper shutdown when the application exits
	defer func() {
		if otelInitialized && otelShutdown != nil {
			if err := otelShutdown(ctx); err != nil {
				log.Printf("Failed to shutdown telemetry: %v", err)
			}
		}
	}()

	fmt.Printf("Go server starting on port %s (OTEL will be initialized on first request)...\n", customHandlerPort)
	log.Fatal(http.ListenAndServe(":"+customHandlerPort, mux))
}