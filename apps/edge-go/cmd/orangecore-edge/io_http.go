package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const maxIORequestBody = 4 << 10
const safetyCommandTimeout = 3 * time.Second

type apiErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type apiErrorResponse struct {
	Error apiErrorBody `json:"error"`
}

func newIOHTTPHandler(controller *ioController) http.Handler {
	mux := http.NewServeMux()
	registerIOHTTPHandlers(mux, controller)
	return mux
}

func registerIOHTTPHandlers(mux *http.ServeMux, controller *ioController) {
	mux.HandleFunc("/api/io/status", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeAPIError(w, fmt.Errorf("%w: method %s is not allowed", errMethodNotAllowed, r.Method))
			return
		}
		writeJSONResponse(w, http.StatusOK, controller.Status(r.Context()))
	})

	mux.HandleFunc("/api/io/outputs/{id}", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			writeAPIError(w, fmt.Errorf("%w: method %s is not allowed", errMethodNotAllowed, r.Method))
			return
		}
		if err := validateLocalWriteRequest(r, true); err != nil {
			writeAPIError(w, err)
			return
		}
		var request struct {
			Value *bool `json:"value"`
		}
		if err := decodeJSONObject(w, r, &request, false); err != nil {
			writeAPIError(w, err)
			return
		}
		if request.Value == nil {
			writeAPIError(w, fmt.Errorf("%w: value is required", errInvalidRequest))
			return
		}
		if err := controller.SetOutput(r.Context(), r.PathValue("id"), *request.Value); err != nil {
			writeAPIError(w, err)
			return
		}
		writeJSONResponse(w, http.StatusOK, controller.Status(r.Context()))
	})

	mux.HandleFunc("/api/io/chaser", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			if err := validateLocalWriteRequest(r, true); err != nil {
				writeAPIError(w, err)
				return
			}
			var request chaserStartRequest
			if err := decodeJSONObject(w, r, &request, false); err != nil {
				writeAPIError(w, err)
				return
			}
			if _, err := controller.StartChaser(request); err != nil {
				writeAPIError(w, err)
				return
			}
			writeJSONResponse(w, http.StatusOK, controller.Status(r.Context()))
		case http.MethodDelete:
			if err := validateLocalWriteRequest(r, false); err != nil {
				writeAPIError(w, err)
				return
			}
			safetyContext, cancel := context.WithTimeout(context.Background(), safetyCommandTimeout)
			defer cancel()
			if err := controller.StopChaser(safetyContext); err != nil {
				writeAPIError(w, err)
				return
			}
			writeJSONResponse(w, http.StatusOK, controller.Status(safetyContext))
		default:
			writeAPIError(w, fmt.Errorf("%w: method %s is not allowed", errMethodNotAllowed, r.Method))
		}
	})

	mux.HandleFunc("/api/io/all-off", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeAPIError(w, fmt.Errorf("%w: method %s is not allowed", errMethodNotAllowed, r.Method))
			return
		}
		if err := validateLocalWriteRequest(r, false); err != nil {
			writeAPIError(w, err)
			return
		}
		safetyContext, cancel := context.WithTimeout(context.Background(), safetyCommandTimeout)
		defer cancel()
		if err := controller.AllOff(safetyContext); err != nil {
			writeAPIError(w, err)
			return
		}
		writeJSONResponse(w, http.StatusOK, controller.Status(safetyContext))
	})
}

func validateLocalWriteRequest(r *http.Request, requireJSON bool) error {
	requestAuthority, hostname, err := normalizedAuthority(r.Host, requestScheme(r))
	if err != nil || !isLoopbackHostname(hostname) {
		return fmt.Errorf("%w: Host must be localhost or a loopback address", errUnsafeRequest)
	}
	if origins := r.Header.Values("Origin"); len(origins) > 0 {
		if len(origins) != 1 {
			return fmt.Errorf("%w: multiple Origin headers are not allowed", errUnsafeRequest)
		}
		origin, err := url.Parse(origins[0])
		if err != nil || origin.Scheme == "" || origin.Host == "" || origin.User != nil || origin.Path != "" || origin.RawQuery != "" || origin.Fragment != "" {
			return fmt.Errorf("%w: Origin is invalid", errUnsafeRequest)
		}
		originAuthority, _, err := normalizedAuthority(origin.Host, origin.Scheme)
		if err != nil || !strings.EqualFold(origin.Scheme, requestScheme(r)) || originAuthority != requestAuthority {
			return fmt.Errorf("%w: Origin must match the request origin", errUnsafeRequest)
		}
	}
	if requireJSON {
		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || !strings.EqualFold(mediaType, "application/json") {
			return fmt.Errorf("%w: Content-Type must be application/json", errInvalidRequest)
		}
	}
	return nil
}

func requestScheme(r *http.Request) string {
	if r.TLS != nil {
		return "https"
	}
	return "http"
}

func normalizedAuthority(authority, scheme string) (string, string, error) {
	if authority == "" || strings.ContainsAny(authority, "/?#@") {
		return "", "", fmt.Errorf("invalid authority")
	}
	parsed, err := url.Parse("//" + authority)
	if err != nil || parsed.Hostname() == "" {
		return "", "", fmt.Errorf("invalid authority")
	}
	hostname := strings.ToLower(strings.TrimSuffix(parsed.Hostname(), "."))
	port := parsed.Port()
	if port == "" {
		switch strings.ToLower(scheme) {
		case "http":
			port = "80"
		case "https":
			port = "443"
		default:
			return "", "", fmt.Errorf("invalid scheme")
		}
	}
	portNumber, err := strconv.Atoi(port)
	if err != nil || portNumber < 1 || portNumber > 65535 {
		return "", "", fmt.Errorf("invalid port")
	}
	return net.JoinHostPort(hostname, port), hostname, nil
}

func isLoopbackHostname(hostname string) bool {
	if hostname == "localhost" {
		return true
	}
	ip := net.ParseIP(hostname)
	return ip != nil && ip.IsLoopback()
}

func decodeJSONObject(w http.ResponseWriter, r *http.Request, destination any, optional bool) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxIORequestBody)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		if optional && errors.Is(err, io.EOF) {
			return nil
		}
		return fmt.Errorf("%w: invalid JSON body: %v", errInvalidRequest, err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return fmt.Errorf("%w: request body must contain one JSON object", errInvalidRequest)
		}
		return fmt.Errorf("%w: invalid trailing JSON: %v", errInvalidRequest, err)
	}
	return nil
}

func writeAPIError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	code := "io_write_failed"
	switch {
	case errors.Is(err, errMethodNotAllowed):
		status = http.StatusMethodNotAllowed
		code = "invalid_request"
	case errors.Is(err, errUnsafeRequest):
		status = http.StatusForbidden
		code = "invalid_request"
	case errors.Is(err, errInvalidRequest):
		status = http.StatusBadRequest
		code = "invalid_request"
	case errors.Is(err, errIODisabled):
		status = http.StatusForbidden
		code = "io_disabled"
	case errors.Is(err, errChaserRunning):
		status = http.StatusConflict
		code = "chaser_running"
	case errors.Is(err, errABIMismatch):
		status = http.StatusServiceUnavailable
		code = "abi_mismatch"
	case errors.Is(err, errIOUnavailable):
		status = http.StatusServiceUnavailable
		code = "io_unavailable"
	case errors.Is(err, errIOWriteFailed):
		status = http.StatusBadGateway
		code = "io_write_failed"
	}
	writeJSONResponse(w, status, apiErrorResponse{Error: apiErrorBody{Code: code, Message: err.Error()}})
}

func writeJSONResponse(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
