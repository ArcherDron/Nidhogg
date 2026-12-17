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
	t.Cleanup(func() {
		if db, err := server.db.DB(); err == nil {
			_ = db.Close()
		}
	})
	return server
}

func loginCookie(t *testing.T, server *Server, email string) *http.Cookie {
	return loginCookieWithPassword(t, server, email, "ChangeMe123!")
}

func loginCookieWithPassword(t *testing.T, server *Server, email, password string) *http.Cookie {
	t.Helper()
	payload, _ := json.Marshal(map[string]string{"email": email, "password": password})
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	server.Router().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("POST /auth/login status = %d, want %d: %s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	cookies := recorder.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("login did not return a session cookie")
	}
	return cookies[0]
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
	cookie := loginCookie(t, server, "alex@nidhogg.local")
	payload, _ := json.Marshal(map[string]string{"command": "Get-Service", "scope": "all"})
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/commands", bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(cookie)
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

func TestAuditEventsRequireSuperuser(t *testing.T) {
	server := testServer(t)
	if err := server.db.Create(&AuditEvent{Actor: "nora@nidhogg.local", Action: "listener.created", Resource: "listener-1"}).Error; err != nil {
		t.Fatal(err)
	}

	normalUser := loginCookie(t, server, "nora@nidhogg.local")
	denied := httptest.NewRecorder()
	deniedRequest := httptest.NewRequest(http.MethodGet, "/api/v1/audit-events", nil)
	deniedRequest.AddCookie(normalUser)
	server.Router().ServeHTTP(denied, deniedRequest)
	if denied.Code != http.StatusForbidden {
		t.Fatalf("GET /audit-events for normal user status = %d, want %d", denied.Code, http.StatusForbidden)
	}

	superuser := loginCookie(t, server, "alex@nidhogg.local")
	allowed := httptest.NewRecorder()
	allowedRequest := httptest.NewRequest(http.MethodGet, "/api/v1/audit-events?actor=nora%40nidhogg.local", nil)
	allowedRequest.AddCookie(superuser)
	server.Router().ServeHTTP(allowed, allowedRequest)
	if allowed.Code != http.StatusOK {
		t.Fatalf("GET /audit-events for superuser status = %d, want %d: %s", allowed.Code, http.StatusOK, allowed.Body.String())
	}
	var events []AuditEvent
	if err := json.Unmarshal(allowed.Body.Bytes(), &events); err != nil {
		t.Fatalf("decode audit events: %v", err)
	}
	if len(events) != 1 || events[0].Actor != "nora@nidhogg.local" {
		t.Fatalf("audit events = %+v, want the filtered event", events)
	}
}

func TestCreateListener(t *testing.T) {
	server := testServer(t)
	cookie := loginCookie(t, server, "alex@nidhogg.local")
	payload, _ := json.Marshal(map[string]any{
		"name": "QA HTTPS ingress", "protocol": "https", "port": 8443,
		"publicHost": "qa.nidhogg.local", "parameters": map[string]any{"path": "/connect"},
	})
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/listeners", bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(cookie)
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
	cookie := loginCookie(t, server, "alex@nidhogg.local")
	createPayload, _ := json.Marshal(map[string]any{"name": "Certificate QA", "protocol": "https", "port": 8443, "tlsMode": "external"})
	createRecorder := httptest.NewRecorder()
	createRequest := httptest.NewRequest(http.MethodPost, "/api/v1/listeners", bytes.NewReader(createPayload))
	createRequest.Header.Set("Content-Type", "application/json")
	createRequest.AddCookie(cookie)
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
	uploadRequest.AddCookie(cookie)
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
	cookie := loginCookie(t, server, "alex@nidhogg.local")
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/macros", nil)
	request.AddCookie(cookie)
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
	cookie := loginCookie(t, server, "alex@nidhogg.local")
	payload, _ := json.Marshal(map[string]string{"message": "Which endpoint has the highest risk?"})
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/agent/chat", bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(cookie)
	server.Router().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("POST /agent/chat status = %d, want %d: %s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
}

func TestAuthenticationAndRoleBoundaries(t *testing.T) {
	server := testServer(t)

	unauthenticated := httptest.NewRecorder()
	server.Router().ServeHTTP(unauthenticated, httptest.NewRequest(http.MethodGet, "/api/v1/clients", nil))
	if unauthenticated.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated GET /clients status = %d, want %d", unauthenticated.Code, http.StatusUnauthorized)
	}

	normalCookie := loginCookie(t, server, "nora@nidhogg.local")
	normalRequest := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	normalRequest.AddCookie(normalCookie)
	normalRecorder := httptest.NewRecorder()
	server.Router().ServeHTTP(normalRecorder, normalRequest)
	if normalRecorder.Code != http.StatusOK || !bytes.Contains(normalRecorder.Body.Bytes(), []byte(`"role":"Normal user"`)) {
		t.Fatalf("normal user profile = %d %s", normalRecorder.Code, normalRecorder.Body.String())
	}

	listenerPayload, _ := json.Marshal(map[string]any{"name": "Normal user listener", "protocol": "https", "port": 8443})
	listenerRequest := httptest.NewRequest(http.MethodPost, "/api/v1/listeners", bytes.NewReader(listenerPayload))
	listenerRequest.Header.Set("Content-Type", "application/json")
	listenerRequest.AddCookie(normalCookie)
	listenerRecorder := httptest.NewRecorder()
	server.Router().ServeHTTP(listenerRecorder, listenerRequest)
	if listenerRecorder.Code != http.StatusCreated {
		t.Fatalf("normal user POST /listeners status = %d, want %d: %s", listenerRecorder.Code, http.StatusCreated, listenerRecorder.Body.String())
	}
	var normalListener Listener
	if err := json.Unmarshal(listenerRecorder.Body.Bytes(), &normalListener); err != nil {
		t.Fatalf("decode normal user's listener: %v", err)
	}
	if normalListener.CreatedBy != "nora@nidhogg.local" {
		t.Fatalf("normal user's listener owner = %q, want nora@nidhogg.local", normalListener.CreatedBy)
	}

	normalClientsRequest := httptest.NewRequest(http.MethodGet, "/api/v1/clients", nil)
	normalClientsRequest.AddCookie(normalCookie)
	normalClientsRecorder := httptest.NewRecorder()
	server.Router().ServeHTTP(normalClientsRecorder, normalClientsRequest)
	var normalClients []Client
	if err := json.Unmarshal(normalClientsRecorder.Body.Bytes(), &normalClients); err != nil {
		t.Fatalf("decode normal user's clients: %v", err)
	}
	if normalClientsRecorder.Code != http.StatusOK || len(normalClients) != 3 {
		t.Fatalf("normal user's clients = status %d, count %d; want status %d, count 3", normalClientsRecorder.Code, len(normalClients), http.StatusOK)
	}

	normalListenersRequest := httptest.NewRequest(http.MethodGet, "/api/v1/listeners", nil)
	normalListenersRequest.AddCookie(normalCookie)
	normalListenersRecorder := httptest.NewRecorder()
	server.Router().ServeHTTP(normalListenersRecorder, normalListenersRequest)
	var normalListeners []Listener
	if err := json.Unmarshal(normalListenersRecorder.Body.Bytes(), &normalListeners); err != nil {
		t.Fatalf("decode normal user's listeners: %v", err)
	}
	if normalListenersRecorder.Code != http.StatusOK || len(normalListeners) != 2 {
		t.Fatalf("normal user's listeners = status %d, count %d; want status %d, count 2", normalListenersRecorder.Code, len(normalListeners), http.StatusOK)
	}

	commandPayload, _ := json.Marshal(map[string]string{"command": "Get-Service", "scope": "all"})
	commandRequest := httptest.NewRequest(http.MethodPost, "/api/v1/commands", bytes.NewReader(commandPayload))
	commandRequest.Header.Set("Content-Type", "application/json")
	commandRequest.AddCookie(normalCookie)
	commandRecorder := httptest.NewRecorder()
	server.Router().ServeHTTP(commandRecorder, commandRequest)
	if commandRecorder.Code != http.StatusForbidden {
		t.Fatalf("normal user fleet command status = %d, want %d", commandRecorder.Code, http.StatusForbidden)
	}

	superuserCookie := loginCookie(t, server, "alex@nidhogg.local")
	superClientsRequest := httptest.NewRequest(http.MethodGet, "/api/v1/clients", nil)
	superClientsRequest.AddCookie(superuserCookie)
	superClientsRecorder := httptest.NewRecorder()
	server.Router().ServeHTTP(superClientsRecorder, superClientsRequest)
	var superClients []Client
	if err := json.Unmarshal(superClientsRecorder.Body.Bytes(), &superClients); err != nil {
		t.Fatalf("decode superuser's clients: %v", err)
	}
	if superClientsRecorder.Code != http.StatusOK || len(superClients) != 5 {
		t.Fatalf("superuser's clients = status %d, count %d; want status %d, count 5", superClientsRecorder.Code, len(superClients), http.StatusOK)
	}

	crossOwnerCommandPayload, _ := json.Marshal(map[string]string{"command": "Get-Service", "scope": "client", "targetId": "clt-aurora-04"})
	crossOwnerCommandRequest := httptest.NewRequest(http.MethodPost, "/api/v1/commands", bytes.NewReader(crossOwnerCommandPayload))
	crossOwnerCommandRequest.Header.Set("Content-Type", "application/json")
	crossOwnerCommandRequest.AddCookie(normalCookie)
	crossOwnerCommandRecorder := httptest.NewRecorder()
	server.Router().ServeHTTP(crossOwnerCommandRecorder, crossOwnerCommandRequest)
	if crossOwnerCommandRecorder.Code != http.StatusNotFound {
		t.Fatalf("normal user cross-owner command status = %d, want %d", crossOwnerCommandRecorder.Code, http.StatusNotFound)
	}

	adminRequest := httptest.NewRequest(http.MethodGet, "/api/v1/administrators", nil)
	adminRequest.AddCookie(superuserCookie)
	adminRecorder := httptest.NewRecorder()
	server.Router().ServeHTTP(adminRecorder, adminRequest)
	if adminRecorder.Code != http.StatusOK {
		t.Fatalf("superuser GET /administrators status = %d, want %d", adminRecorder.Code, http.StatusOK)
	}

	newAdminPayload, _ := json.Marshal(map[string]string{
		"name": "Role Boundary User", "email": "role-boundary@nidhogg.local",
		"password": "NormalUser123!", "role": RoleNormalUser,
	})
	newAdminRequest := httptest.NewRequest(http.MethodPost, "/api/v1/administrators", bytes.NewReader(newAdminPayload))
	newAdminRequest.Header.Set("Content-Type", "application/json")
	newAdminRequest.AddCookie(superuserCookie)
	newAdminRecorder := httptest.NewRecorder()
	server.Router().ServeHTTP(newAdminRecorder, newAdminRequest)
	if newAdminRecorder.Code != http.StatusCreated {
		t.Fatalf("superuser POST /administrators status = %d, want %d: %s", newAdminRecorder.Code, http.StatusCreated, newAdminRecorder.Body.String())
	}
	newUserCookie := loginCookieWithPassword(t, server, "role-boundary@nidhogg.local", "NormalUser123!")
	newUserMeRequest := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	newUserMeRequest.AddCookie(newUserCookie)
	newUserMeRecorder := httptest.NewRecorder()
	server.Router().ServeHTTP(newUserMeRecorder, newUserMeRequest)
	if newUserMeRecorder.Code != http.StatusOK || !bytes.Contains(newUserMeRecorder.Body.Bytes(), []byte(`"role":"Normal user"`)) {
		t.Fatalf("new normal user profile = %d %s", newUserMeRecorder.Code, newUserMeRecorder.Body.String())
	}

	superListenersRequest := httptest.NewRequest(http.MethodGet, "/api/v1/listeners", nil)
	superListenersRequest.AddCookie(superuserCookie)
	superListenersRecorder := httptest.NewRecorder()
	server.Router().ServeHTTP(superListenersRecorder, superListenersRequest)
	var superListeners []Listener
	if err := json.Unmarshal(superListenersRecorder.Body.Bytes(), &superListeners); err != nil {
		t.Fatalf("decode superuser's listeners: %v", err)
	}
	if superListenersRecorder.Code != http.StatusOK || len(superListeners) != 3 {
		t.Fatalf("superuser's listeners = status %d, count %d; want status %d, count 3", superListenersRecorder.Code, len(superListeners), http.StatusOK)
	}
}
