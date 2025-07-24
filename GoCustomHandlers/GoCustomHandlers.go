package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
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

// Global telemetry components
var (
	tracer        trace.Tracer
	meter         metric.Meter
	counter       metric.Int64Counter
	azureExporter *AzureMonitorExporter
)

// AzureMonitorExporter sends telemetry to Azure Monitor DCE
type AzureMonitorExporter struct {
	dceEndpoint string
	dcrRuleId   string
	streamName  string
	credential  azcore.TokenCredential
	httpClient  *http.Client
}

// TelemetryData represents the data structure for Azure Monitor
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
	if e.credential == nil {
		log.Printf("No credential available, skipping Azure Monitor export")
		return nil
	}

	// Get access token
	token, err := e.credential.GetToken(ctx, policy.TokenRequestOptions{
		Scopes: []string{"https://monitor.azure.com/.default"},
	})
	if err != nil {
		return fmt.Errorf("failed to get access token: %w", err)
	}

	// Prepare the request
	jsonData, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("failed to marshal telemetry data: %w", err)
	}

	url := fmt.Sprintf("%s/dataCollectionRules/%s/streams/%s?api-version=2023-01-01", e.dceEndpoint, e.dcrRuleId, e.streamName)

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+token.Token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := e.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	fmt.Printf("Successfully sent %d telemetry records to Azure Monitor\n", len(data))
	return nil
}

// initTelemetry initializes OpenTelemetry with Azure Monitor
func initTelemetry(ctx context.Context) (func(context.Context) error, error) {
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
	res, err := resource.Merge(
		resource.Default(),
		resource.NewWithAttributes(
			semconv.SchemaURL,
			semconv.ServiceNameKey.String(serviceName),
			semconv.ServiceVersionKey.String(serviceVersion),
			attribute.String("cloud.provider", "azure"),
			attribute.String("azure.function.name", serviceName),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create resource: %w", err)
	}
	/*
		// Initialize Azure credential and exporter
		if dceEndpoint != "" && dcrImmutableId != "" {
			cred, err := azidentity.NewDefaultAzureCredential(nil)
			if err != nil {
				log.Printf("Failed to create Azure credential: %v", err)
			} else {
				azureExporter = NewAzureMonitorExporter(dceEndpoint, dcrImmutableId, "Custom-OpenTelemetryStream", cred)
				fmt.Println("Azure Monitor exporter initialized")
			}
		} else {
			fmt.Println("Azure Monitor configuration not found, using local telemetry only")
		}
	*/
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

// sendTelemetryToAzure sends telemetry data to Azure Monitor
func sendTelemetryToAzure(ctx context.Context, spanCtx trace.SpanContext, operationName, message string, statusCode int, duration time.Duration, properties map[string]interface{}) {
	if azureExporter == nil {
		return // No Azure Monitor configured
	}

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

	go func() {
		if err := azureExporter.SendTelemetry(context.Background(), telemetryData); err != nil {
			log.Printf("Failed to send telemetry to Azure Monitor: %v", err)
		}
	}()
}

// simpleHttpTriggerHandler handles HTTP requests with OpenTelemetry instrumentation
func simpleHttpTriggerHandler(w http.ResponseWriter, r *http.Request) {
	// Start a new span for this request
	ctx, span := tracer.Start(r.Context(), "http_request",
		trace.WithAttributes(
			semconv.HTTPMethodKey.String(r.Method),
			semconv.HTTPURLKey.String(r.URL.String()),
			semconv.HTTPUserAgentKey.String(r.Header.Get("User-Agent")),
		),
	)
	defer span.End()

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

	// Add custom attributes to span
	span.SetAttributes(
		attribute.String("azure.function.invocation_id", invocationId),
		attribute.String("http.remote_addr", r.RemoteAddr),
	)

	queryParams := r.URL.Query()
	if len(queryParams) > 0 {
		fmt.Println("Query parameters:")
		for k, v := range queryParams {
			fmt.Printf("  %s: %v\n", k, v)
			span.SetAttributes(attribute.StringSlice("http.query."+k, v))
		}
	}

	// Increment request counter
	counter.Add(ctx, 1, metric.WithAttributes(
		attribute.String("method", r.Method),
		attribute.String("endpoint", "/hello"),
	))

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

	// Record response status
	span.SetAttributes(attribute.Int("http.status_code", 200))

	if err := json.NewEncoder(w).Encode(response); err != nil {
		log.Printf("Failed to write output: %v", err)
		span.SetAttributes(attribute.String("error", err.Error()))
		span.SetStatus(codes.Error, "Failed to encode response")
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	duration := time.Since(startTime)
	span.SetAttributes(attribute.Int64("duration_ms", duration.Milliseconds()))

	/*
		properties := map[string]interface{}{
			"invocation_id": invocationId,
			"user_agent":    ua,
			"remote_addr":   r.RemoteAddr,
			"method":        r.Method,
			"url":           r.URL.String(),
		}

		sendTelemetryToAzure(ctx, span.SpanContext(), "http_request", "HTTP request processed successfully", 200, duration, properties)
	*/
	fmt.Printf("Response sent successfully at: %s (duration: %v)\n", t.Format("2006-01-02 15:04:05"), duration)
}

func main() {
	ctx := context.Background()

	// Initialize OpenTelemetry
	shutdown, err := initTelemetry(ctx)
	if err != nil {
		log.Fatalf("Failed to initialize telemetry: %v", err)
	}
	defer func() {
		if err := shutdown(ctx); err != nil {
			log.Printf("Failed to shutdown telemetry: %v", err)
		}
	}()

	customHandlerPort, exists := os.LookupEnv("FUNCTIONS_CUSTOMHANDLER_PORT")
	if !exists {
		customHandlerPort = "8080" // Default port for local development
		fmt.Println("FUNCTIONS_CUSTOMHANDLER_PORT not set, using default: 8080")
	} else {
		fmt.Println("FUNCTIONS_CUSTOMHANDLER_PORT: " + customHandlerPort)
	}

	mux := http.NewServeMux()

	// Wrap the handler with OpenTelemetry HTTP instrumentation
	mux.Handle("/api/hello", otelhttp.NewHandler(
		http.HandlerFunc(simpleHttpTriggerHandler),
		"hello-handler",
	))

	fmt.Printf("Go server starting on port %s with OpenTelemetry and Azure Monitor DCE/DCR...\n", customHandlerPort)
	log.Fatal(http.ListenAndServe(":"+customHandlerPort, mux))
}
