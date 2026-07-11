package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestIOHTTPStatusContract(t *testing.T) {
	controller := newIOController(newFakeIOAdapter(), testControllerConfig(true))
	handler := newIOHTTPHandler(controller)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/io/status", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var body ioStatusResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if !body.Enabled || body.Transport.Kind != "sysv-shm" || body.Transport.State != "ready" || body.Feedback != "command_only" {
		t.Fatalf("unexpected status body: %+v", body)
	}
	if len(body.Outputs) != 16 || body.Outputs[15].ID != "do-16" || body.Outputs[15].Address != 1015 {
		t.Fatalf("unexpected outputs: %+v", body.Outputs)
	}
	if body.Outputs[0].CommandValue == nil || *body.Outputs[0].CommandValue {
		t.Fatalf("ready false command value=%v", body.Outputs[0].CommandValue)
	}
	if body.Chaser.CurrentOutputID != nil {
		t.Fatalf("idle currentOutputId=%v want null", *body.Chaser.CurrentOutputID)
	}
}

func TestIOHTTPSetOutputReturnsFullStatus(t *testing.T) {
	controller := newIOController(newFakeIOAdapter(), testControllerConfig(true))
	handler := newIOHTTPHandler(controller)
	recorder := httptest.NewRecorder()
	request := localWriteRequest(http.MethodPut, "/api/io/outputs/do-04", `{"value":true}`)
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var body ioStatusResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Outputs[3].CommandValue == nil || !*body.Outputs[3].CommandValue {
		t.Fatalf("output was not updated: %+v", body.Outputs[3])
	}
}

func TestIOHTTPErrorEnvelope(t *testing.T) {
	controller := newIOController(newFakeIOAdapter(), testControllerConfig(false))
	handler := newIOHTTPHandler(controller)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, localWriteRequest(http.MethodPut, "/api/io/outputs/do-01", `{"value":true}`))

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var body apiErrorResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Error.Code != "io_disabled" || body.Error.Message == "" {
		t.Fatalf("unexpected error: %+v", body)
	}
}

func TestIOHTTPABIMismatchIsUnavailable(t *testing.T) {
	adapter := newFakeIOAdapter()
	adapter.transportState = transportABIMismatch
	adapter.snapshotMessage = errABIMismatch.Error()
	adapter.setErr = fmt.Errorf("%w: %w", errIOUnavailable, errABIMismatch)
	controller := newIOController(adapter, testControllerConfig(true))
	handler := newIOHTTPHandler(controller)

	statusRecorder := httptest.NewRecorder()
	handler.ServeHTTP(statusRecorder, httptest.NewRequest(http.MethodGet, "/api/io/status", nil))
	var status ioStatusResponse
	_ = json.Unmarshal(statusRecorder.Body.Bytes(), &status)
	if statusRecorder.Code != http.StatusOK || status.Transport.State != transportABIMismatch {
		t.Fatalf("status=%d body=%s", statusRecorder.Code, statusRecorder.Body.String())
	}
	for _, output := range status.Outputs {
		if output.CommandValue != nil {
			t.Fatalf("ABI mismatch exposed command value for %s", output.ID)
		}
	}

	writeRecorder := httptest.NewRecorder()
	handler.ServeHTTP(writeRecorder, localWriteRequest(http.MethodPut, "/api/io/outputs/do-01", `{"value":true}`))
	var failure apiErrorResponse
	_ = json.Unmarshal(writeRecorder.Body.Bytes(), &failure)
	if writeRecorder.Code != http.StatusServiceUnavailable || failure.Error.Code != "abi_mismatch" {
		t.Fatalf("status=%d body=%s", writeRecorder.Code, writeRecorder.Body.String())
	}
}

func TestIOHTTPWriteFailureIs502(t *testing.T) {
	adapter := newFakeIOAdapter()
	adapter.setErr = errIOWriteFailed
	handler := newIOHTTPHandler(newIOController(adapter, testControllerConfig(true)))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, localWriteRequest(http.MethodPut, "/api/io/outputs/do-01", `{"value":true}`))
	var failure apiErrorResponse
	_ = json.Unmarshal(recorder.Body.Bytes(), &failure)
	if recorder.Code != http.StatusBadGateway || failure.Error.Code != "io_write_failed" {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestIOHTTPRejectsBodiesOver4KiB(t *testing.T) {
	handler := newIOHTTPHandler(newIOController(newFakeIOAdapter(), testControllerConfig(true)))
	body := `{"value":true,"padding":"` + strings.Repeat("x", maxIORequestBody) + `"}`
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, localWriteRequest(http.MethodPut, "/api/io/outputs/do-01", body))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestIOHTTPRejectsInvalidBodiesAndMethods(t *testing.T) {
	controller := newIOController(newFakeIOAdapter(), testControllerConfig(true))
	handler := newIOHTTPHandler(controller)
	tests := []struct {
		method string
		path   string
		body   string
		status int
	}{
		{http.MethodPut, "/api/io/outputs/do-01", `{}`, http.StatusBadRequest},
		{http.MethodPut, "/api/io/outputs/do-01", `{"value":true,"address":1000}`, http.StatusBadRequest},
		{http.MethodPost, "/api/io/chaser", `{"outputs":["do-01","do-01"],"intervalMs":5,"cycles":1}`, http.StatusBadRequest},
		{http.MethodPatch, "/api/io/chaser", `{}`, http.StatusMethodNotAllowed},
	}
	for _, tt := range tests {
		t.Run(tt.method+tt.path+tt.body, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, localWriteRequest(tt.method, tt.path, tt.body))
			if recorder.Code != tt.status {
				t.Fatalf("status=%d want=%d body=%s", recorder.Code, tt.status, recorder.Body.String())
			}
			var body apiErrorResponse
			if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil || body.Error.Code != "invalid_request" {
				t.Fatalf("invalid error envelope: %s err=%v", recorder.Body.String(), err)
			}
		})
	}
}

func TestIOHTTPChaserStopAndAllOffReturnStatus(t *testing.T) {
	adapter := newFakeIOAdapter()
	config := testControllerConfig(true)
	config.MinInterval = 20_000_000
	controller := newIOController(adapter, config)
	handler := newIOHTTPHandler(controller)

	start := httptest.NewRecorder()
	handler.ServeHTTP(start, localWriteRequest(http.MethodPost, "/api/io/chaser", `{"outputs":["do-01","do-02"],"intervalMs":20,"cycles":5}`))
	if start.Code != http.StatusOK {
		t.Fatalf("start status=%d body=%s", start.Code, start.Body.String())
	}

	stop := httptest.NewRecorder()
	handler.ServeHTTP(stop, localWriteRequest(http.MethodDelete, "/api/io/chaser", ""))
	if stop.Code != http.StatusOK {
		t.Fatalf("stop status=%d body=%s", stop.Code, stop.Body.String())
	}
	var stopped ioStatusResponse
	_ = json.Unmarshal(stop.Body.Bytes(), &stopped)
	if stopped.Chaser.State != chaserIdle {
		t.Fatalf("stop state=%q", stopped.Chaser.State)
	}

	allOff := httptest.NewRecorder()
	handler.ServeHTTP(allOff, localWriteRequest(http.MethodPost, "/api/io/all-off", ""))
	if allOff.Code != http.StatusOK {
		t.Fatalf("all-off status=%d body=%s", allOff.Code, allOff.Body.String())
	}
}

func TestIOHTTPFaultedChaserAllowsOnlyAllOff(t *testing.T) {
	controller := newIOController(newFakeIOAdapter(), testControllerConfig(true))
	controller.mu.Lock()
	controller.chaser.State = chaserFaulted
	controller.chaser.Error = "test fault"
	controller.mu.Unlock()
	handler := newIOHTTPHandler(controller)

	requests := []*http.Request{
		localWriteRequest(http.MethodPut, "/api/io/outputs/do-01", `{"value":true}`),
		localWriteRequest(http.MethodPost, "/api/io/chaser", `{}`),
		localWriteRequest(http.MethodDelete, "/api/io/chaser", ""),
	}
	for _, request := range requests {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		var failure apiErrorResponse
		_ = json.Unmarshal(recorder.Body.Bytes(), &failure)
		if recorder.Code != http.StatusConflict || failure.Error.Code != "chaser_running" {
			t.Fatalf("%s %s status=%d body=%s", request.Method, request.URL.Path, recorder.Code, recorder.Body.String())
		}
	}

	statusRecorder := httptest.NewRecorder()
	handler.ServeHTTP(statusRecorder, httptest.NewRequest(http.MethodGet, "/api/io/status", nil))
	var faulted ioStatusResponse
	_ = json.Unmarshal(statusRecorder.Body.Bytes(), &faulted)
	if faulted.Outputs[0].Writable {
		t.Fatal("faulted status exposed a writable output")
	}

	allOffRecorder := httptest.NewRecorder()
	handler.ServeHTTP(allOffRecorder, localWriteRequest(http.MethodPost, "/api/io/all-off", ""))
	if allOffRecorder.Code != http.StatusOK {
		t.Fatalf("all-off status=%d body=%s", allOffRecorder.Code, allOffRecorder.Body.String())
	}
	var recovered ioStatusResponse
	_ = json.Unmarshal(allOffRecorder.Body.Bytes(), &recovered)
	if recovered.Chaser.State != chaserIdle || !recovered.Outputs[0].Writable {
		t.Fatalf("all-off did not recover API state: %+v", recovered)
	}
}

func TestIOHTTPRejectsForeignHostOriginAndNonJSONWrites(t *testing.T) {
	handler := newIOHTTPHandler(newIOController(newFakeIOAdapter(), testControllerConfig(true)))
	tests := []struct {
		name   string
		mutate func(*http.Request)
		status int
	}{
		{"foreign host", func(request *http.Request) { request.Host = "device.example.com" }, http.StatusForbidden},
		{"foreign origin", func(request *http.Request) { request.Header.Set("Origin", "http://evil.example") }, http.StatusForbidden},
		{"wrong scheme", func(request *http.Request) { request.Header.Set("Origin", "https://127.0.0.1:8080") }, http.StatusForbidden},
		{"text plain", func(request *http.Request) { request.Header.Set("Content-Type", "text/plain") }, http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := localWriteRequest(http.MethodPut, "/api/io/outputs/do-01", `{"value":true}`)
			tt.mutate(request)
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)
			if recorder.Code != tt.status {
				t.Fatalf("status=%d want=%d body=%s", recorder.Code, tt.status, recorder.Body.String())
			}
			var failure apiErrorResponse
			_ = json.Unmarshal(recorder.Body.Bytes(), &failure)
			if failure.Error.Code != "invalid_request" {
				t.Fatalf("error=%+v", failure)
			}
		})
	}

	foreignAllOff := localWriteRequest(http.MethodPost, "/api/io/all-off", "")
	foreignAllOff.Header.Set("Origin", "http://evil.example")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, foreignAllOff)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("all-off foreign origin status=%d", recorder.Code)
	}
}

func TestIOHTTPSafetyCommandsIgnoreCanceledRequestContext(t *testing.T) {
	adapter := newFakeIOAdapter()
	controller := newIOController(adapter, testControllerConfig(true))
	handler := newIOHTTPHandler(controller)
	request := localWriteRequest(http.MethodPost, "/api/io/all-off", "")
	canceledContext, cancel := context.WithCancel(request.Context())
	cancel()
	request = request.WithContext(canceledContext)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	operations := adapter.operationsCopy()
	if len(operations) == 0 || operations[len(operations)-1] != "all-off" {
		t.Fatalf("operations=%v", operations)
	}

	deleteRequest := localWriteRequest(http.MethodDelete, "/api/io/chaser", "")
	deleteContext, cancelDelete := context.WithCancel(deleteRequest.Context())
	cancelDelete()
	deleteRequest = deleteRequest.WithContext(deleteContext)
	deleteRecorder := httptest.NewRecorder()
	handler.ServeHTTP(deleteRecorder, deleteRequest)
	if deleteRecorder.Code != http.StatusOK {
		t.Fatalf("delete status=%d body=%s", deleteRecorder.Code, deleteRecorder.Body.String())
	}
}

func TestIOHTTPAcceptsSameOriginLoopbackWrite(t *testing.T) {
	handler := newIOHTTPHandler(newIOController(newFakeIOAdapter(), testControllerConfig(true)))
	request := localWriteRequest(http.MethodPut, "/api/io/outputs/do-01", `{"value":true}`)
	request.Header.Set("Origin", "http://127.0.0.1:8080")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func localWriteRequest(method, path, body string) *http.Request {
	var request *http.Request
	if body == "" {
		request = httptest.NewRequest(method, path, nil)
	} else {
		request = httptest.NewRequest(method, path, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
	}
	request.Host = "127.0.0.1:8080"
	return request
}
