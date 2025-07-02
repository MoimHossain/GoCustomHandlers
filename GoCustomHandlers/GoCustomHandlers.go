package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"
)

// Invocation request structure for Azure Functions invocation protocol
type InvocationRequest struct {
	Data map[string]interface{} `json:"Data"`
}

// Invocation response structure for Azure Functions invocation protocol
type InvocationResponse struct {
	Outputs     map[string]interface{} `json:"Outputs"`
	Logs        []string               `json:"Logs"`
	ReturnValue interface{}            `json:"ReturnValue"`
}

func timerTriggerHandler(w http.ResponseWriter, r *http.Request) {
	fmt.Printf("Timer trigger handler called: %s %s\n", r.Method, r.URL.Path)

	// Parse the invocation request when enableForwardingHttpRequest is false
	var invocationReq InvocationRequest
	err := json.NewDecoder(r.Body).Decode(&invocationReq)
	if err != nil {
		fmt.Printf("Error parsing invocation request: %v\n", err)
		http.Error(w, "Invalid invocation request", http.StatusBadRequest)
		return
	}

	t := time.Now()
	fmt.Printf("Timer trigger executed at: %s\n", t.Format("2006-01-02 15:04:05"))
	fmt.Printf("Current timestamp: %d\n", t.Unix())

	// Log invocation data
	fmt.Printf("Invocation data: %+v\n", invocationReq.Data)

	// Log some basic information
	invocationid := r.Header.Get("X-Azure-Functions-InvocationId")
	if invocationid != "" {
		fmt.Printf("Timer trigger invocation ID: %s\n", invocationid)
	}

	// Create the proper response format for Azure Functions invocation protocol
	response := InvocationResponse{
		Outputs: map[string]interface{}{},
		Logs: []string{
			fmt.Sprintf("Timer executed at %s", t.Format("2006-01-02 15:04:05")),
			fmt.Sprintf("Timer trigger processed successfully at %d", t.Unix()),
		},
		ReturnValue: nil,
	}

	// Set proper content type and return JSON
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	jsonResponse, err := json.Marshal(response)
	if err != nil {
		fmt.Printf("Error marshaling response: %v\n", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	w.Write(jsonResponse)
}

func main() {
	customHandlerPort, exists := os.LookupEnv("FUNCTIONS_CUSTOMHANDLER_PORT")
	if exists {
		fmt.Println("FUNCTIONS_CUSTOMHANDLER_PORT: " + customHandlerPort)
	}
	mux := http.NewServeMux()
	//mux.HandleFunc("/api/SimpleHttpTrigger", simpleHttpTriggerHandler)

	// Register timer trigger with multiple possible paths
	mux.HandleFunc("/api/timerTrigger", timerTriggerHandler)
	mux.HandleFunc("/timerTrigger", timerTriggerHandler)
	mux.HandleFunc("/api/TimerTrigger", timerTriggerHandler)
	mux.HandleFunc("/TimerTrigger", timerTriggerHandler)

	// Try function name based paths (Azure might use Functions.functionName format)
	mux.HandleFunc("/Functions.timerTrigger", timerTriggerHandler)
	mux.HandleFunc("/api/Functions.timerTrigger", timerTriggerHandler)

	// Add a catch-all handler to debug what path is being requested
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Printf("Unhandled request: %s %s\n", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(fmt.Sprintf("Path not found: %s", r.URL.Path)))
	})

	fmt.Println("Go server Listening...on FUNCTIONS_CUSTOMHANDLER_PORT:", customHandlerPort)
	log.Fatal(http.ListenAndServe(":"+customHandlerPort, mux))
}
