package app

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
)

func testServer(t *testing.T) *Server {
	t.Helper()
	server, err := NewServer(Config{DatabasePath: "file:" + t.Name() + "?mode=memory&cache=shared", CertificateStoragePath: t.TempDir()})
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}
	return server
}

func TestHealth(t *testing.T) {
	server := testServer(t)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/health", nil)
	server.Router().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET /health status = %d, want %d", recorder.Code, http.StatusOK)
	}
}

func TestCreateFleetCommandRequiresApproval(t *testing.T) {
	server := testServer(t)
	payload, _ := json.Marshal(map[string]string{"command": "Get-Service", "scope": "all"})
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/commands", bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	server.Router().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusAccepted {
		t.Fatalf("POST /commands status = %d, want %d: %s", recorder.Code, http.StatusAccepted, recorder.Body.String())
	}
	var command CommandJob
	if err := json.Unmarshal(recorder.Body.Bytes(), &command); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if command.Status != "awaiting approval" {
		t.Fatalf("command status = %q, want awaiting approval", command.Status)
	}
}

func TestCreateListener(t *testing.T) {
	server := testServer(t)
	payload, _ := json.Marshal(map[string]any{
		"name": "QA HTTPS ingress", "protocol": "https", "port": 8443,
		"publicHost": "qa.nidhogg.local", "parameters": map[string]any{"path": "/connect"},
	})
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/listeners", bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	server.Router().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("POST /listeners status = %d, want %d: %s", recorder.Code, http.StatusCreated, recorder.Body.String())
	}
	var listener Listener
	if err := json.Unmarshal(recorder.Body.Bytes(), &listener); err != nil {
		t.Fatalf("decode listener: %v", err)
	}
	if listener.Protocol != "https" || listener.Port != 8443 || listener.Parameters["path"] != "/connect" {
		t.Fatalf("listener = %+v, want normalized listener configuration", listener)
	}
}

func TestUploadListenerCertificates(t *testing.T) {
	server := testServer(t)
	createPayload, _ := json.Marshal(map[string]any{"name": "Certificate QA", "protocol": "https", "port": 8443, "tlsMode": "external"})
	createRecorder := httptest.NewRecorder()
	createRequest := httptest.NewRequest(http.MethodPost, "/api/v1/listeners", bytes.NewReader(createPayload))
	createRequest.Header.Set("Content-Type", "application/json")
	server.Router().ServeHTTP(createRecorder, createRequest)
	if createRecorder.Code != http.StatusCreated {
		t.Fatalf("create listener status = %d, want %d", createRecorder.Code, http.StatusCreated)
	}
	var listener Listener
	if err := json.Unmarshal(createRecorder.Body.Bytes(), &listener); err != nil {
		t.Fatalf("decode listener: %v", err)
	}

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	certificate, _ := writer.CreateFormFile("certificate", "server.crt")
	_, _ = certificate.Write([]byte("certificate"))
	privateKey, _ := writer.CreateFormFile("privateKey", "server.key")
	_, _ = privateKey.Write([]byte("private-key"))
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}
	uploadRecorder := httptest.NewRecorder()
	uploadRequest := httptest.NewRequest(http.MethodPost, "/api/v1/listeners/"+listener.ID+"/certificates", body)
	uploadRequest.Header.Set("Content-Type", writer.FormDataContentType())
	server.Router().ServeHTTP(uploadRecorder, uploadRequest)
	if uploadRecorder.Code != http.StatusOK {
		t.Fatalf("upload certificates status = %d, want %d: %s", uploadRecorder.Code, http.StatusOK, uploadRecorder.Body.String())
	}
	var uploaded Listener
	if err := json.Unmarshal(uploadRecorder.Body.Bytes(), &uploaded); err != nil {
		t.Fatalf("decode uploaded listener: %v", err)
	}
	if uploaded.CertificateStatus != "uploaded" || uploaded.CertificateFileName != "server.crt" || uploaded.PrivateKeyFileName != "server.key" {
		t.Fatalf("uploaded listener = %+v, want uploaded certificate metadata", uploaded)
	}
}

func TestMacroVocabularyIsFixed(t *testing.T) {
	server := testServer(t)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/macros", nil)
	server.Router().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET /macros status = %d, want %d", recorder.Code, http.StatusOK)
	}
	var macros []Macro
	if err := json.Unmarshal(recorder.Body.Bytes(), &macros); err != nil {
		t.Fatalf("decode macros: %v", err)
	}
	if len(macros) != 12 {
		t.Fatalf("macro vocabulary length = %d, want 12", len(macros))
	}
}

func TestChatUsesLocalFallback(t *testing.T) {
	server := testServer(t)
	payload, _ := json.Marshal(map[string]string{"message": "Which endpoint has the highest risk?"})
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/agent/chat", bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	server.Router().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("POST /agent/chat status = %d, want %d: %s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
}
