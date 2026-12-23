package app

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/quic-go/quic-go"
)

func callAPI(t *testing.T, s *Server, cookie *http.Cookie, method, path string, body any, bearer string) *httptest.ResponseRecorder {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, "/api/v1"+path, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	res := httptest.NewRecorder()
	s.Router().ServeHTTP(res, req)
	return res
}
func expectCode(t *testing.T, res *httptest.ResponseRecorder, code int) {
	t.Helper()
	if res.Code != code {
		t.Fatalf("status = %d, want %d: %s", res.Code, code, res.Body.String())
	}
}
func decode[T any](t *testing.T, res *httptest.ResponseRecorder, code int) T {
	t.Helper()
	expectCode(t, res, code)
	var value T
	if err := json.Unmarshal(res.Body.Bytes(), &value); err != nil {
		t.Fatal(err)
	}
	return value
}
func newActiveListener(t *testing.T, s *Server, cookie *http.Cookie) Listener {
	t.Helper()
	listener := decode[Listener](t, callAPI(t, s, cookie, "POST", "/listeners", map[string]any{"name": "Lifecycle test", "protocol": "https", "port": 8443, "tlsMode": "automatic"}, ""), 201)
	return decode[Listener](t, callAPI(t, s, cookie, "POST", "/listeners/"+listener.ID+"/activate", nil, ""), 200)
}

type tokenResponse struct {
	Token      string
	Enrollment EnrollmentToken
}
type enrollmentResponse struct {
	Credential string
	Client     Client
}
type claimedResponse struct {
	Execution CommandExecution
	Command   string
}
type detailResponse struct {
	Job        CommandJob
	Executions []CommandExecution
}

func issueToken(t *testing.T, s *Server, cookie *http.Cookie, listener Listener) tokenResponse {
	t.Helper()
	return decode[tokenResponse](t, callAPI(t, s, cookie, "POST", "/enrollment-tokens", map[string]any{"listenerId": listener.ID, "expiresInMinutes": 60}, ""), 201)
}
func enroll(t *testing.T, s *Server, token, hostname string) enrollmentResponse {
	t.Helper()
	return decode[enrollmentResponse](t, callAPI(t, s, nil, "POST", "/device/enroll", map[string]any{"token": token, "hostname": hostname, "os": "Windows 11", "agentBuild": "test"}, ""), 201)
}

func TestListenerLifecycleOwnershipAndRestart(t *testing.T) {
	s := testServer(t)
	nora := loginCookie(t, s, "nora@nidhogg.local")
	mika := loginCookie(t, s, "mika@nidhogg.local")
	admin := loginCookie(t, s, "alex@nidhogg.local")
	listener := newActiveListener(t, s, nora)
	path := "/listeners/" + listener.ID
	for _, action := range []struct{ method, suffix string }{{"GET", ""}, {"DELETE", ""}, {"POST", "/activate"}, {"POST", "/disable"}} {
		expectCode(t, callAPI(t, s, mika, action.method, path+action.suffix, nil, ""), 404)
	}
	update := map[string]any{"name": "Edited listener", "protocol": "wss", "port": 9443, "tlsMode": "external", "parameters": map[string]any{"path": "/test"}}
	expectCode(t, callAPI(t, s, mika, "PATCH", path, update, ""), 404)
	expectCode(t, callAPI(t, s, nora, "PATCH", path, update, ""), 409)
	expectCode(t, callAPI(t, s, nora, "DELETE", path, nil, ""), 409)
	expectCode(t, callAPI(t, s, admin, "POST", path+"/disable", nil, ""), 200)
	listener = decode[Listener](t, callAPI(t, s, nora, "PATCH", path, update, ""), 200)
	if listener.Name != "Edited listener" || listener.CertificateStatus != "missing" {
		t.Fatalf("unexpected edited listener: %+v", listener)
	}
	expectCode(t, callAPI(t, s, nora, "POST", path+"/activate", nil, ""), 409)
	expectCode(t, callAPI(t, s, nora, "DELETE", path, nil, ""), 204)
	expectCode(t, callAPI(t, s, nora, "GET", path, nil, ""), 404)
	expectCode(t, callAPI(t, s, nora, "DELETE", "/listeners/lst-aurora-https", nil, ""), 204)
	if err := seedDatabase(s.db); err != nil {
		t.Fatal(err)
	}
	expectCode(t, callAPI(t, s, admin, "GET", "/listeners/lst-aurora-https", nil, ""), 404)
}

func TestEnrollmentTokensAreScopedExpiringSingleUse(t *testing.T) {
	s := testServer(t)
	nora := loginCookie(t, s, "nora@nidhogg.local")
	mika := loginCookie(t, s, "mika@nidhogg.local")
	listener := newActiveListener(t, s, nora)
	payload := map[string]any{"listenerId": listener.ID, "expiresInMinutes": 60}
	expectCode(t, callAPI(t, s, mika, "POST", "/enrollment-tokens", payload, ""), 404)
	token := issueToken(t, s, nora, listener)
	if err := s.db.Model(&EnrollmentToken{}).Where("id = ?", token.Enrollment.ID).Update("expires_at", time.Now().UTC().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	enrollBody := map[string]any{"token": token.Token, "hostname": "Expired", "os": "Windows", "agentBuild": "test"}
	expectCode(t, callAPI(t, s, nil, "POST", "/device/enroll", enrollBody, ""), 401)
	token = issueToken(t, s, nora, listener)
	expectCode(t, callAPI(t, s, mika, "DELETE", "/enrollment-tokens/"+token.Enrollment.ID, nil, ""), 404)
	expectCode(t, callAPI(t, s, nora, "DELETE", "/enrollment-tokens/"+token.Enrollment.ID, nil, ""), 204)
	enrollBody["token"] = token.Token
	expectCode(t, callAPI(t, s, nil, "POST", "/device/enroll", enrollBody, ""), 401)
	token = issueToken(t, s, nora, listener)
	device := enroll(t, s, token.Token, "Enrolled-01")
	enrollBody["token"] = token.Token
	expectCode(t, callAPI(t, s, nil, "POST", "/device/enroll", enrollBody, ""), 401)
	var stored Client
	if err := s.db.First(&stored, "id = ?", device.Client.ID).Error; err != nil {
		t.Fatal(err)
	}
	if stored.OwnerEmail != "nora@nidhogg.local" || stored.TokenHash == device.Credential || stored.TokenHash == "" {
		t.Fatal("wrong ownership or plaintext credential")
	}
	expectCode(t, callAPI(t, s, mika, "GET", "/clients/"+stored.ID, nil, ""), 404)
	expectCode(t, callAPI(t, s, nil, "POST", "/device/heartbeat", map[string]any{"cpu": 12, "memory": 22}, ""), 401)
	expectCode(t, callAPI(t, s, nil, "POST", "/device/heartbeat", map[string]any{"cpu": 101, "memory": 22}, device.Credential), 400)
	expectCode(t, callAPI(t, s, nil, "POST", "/device/heartbeat", map[string]any{"cpu": 0, "memory": 90}, device.Credential), 200)
	detail := decode[struct {
		Client    Client
		Telemetry []ClientTelemetry
	}](t, callAPI(t, s, nora, "GET", "/clients/"+stored.ID+"?hours=1", nil, ""), 200)
	if len(detail.Telemetry) != 1 || detail.Telemetry[0].Memory != 90 || detail.Client.Status != "attention" {
		t.Fatalf("missing telemetry: %+v", detail)
	}
	list := callAPI(t, s, nora, "GET", "/enrollment-tokens", nil, "")
	if strings.Contains(list.Body.String(), token.Token) || strings.Contains(list.Body.String(), "tokenHash") {
		t.Fatal("token secret exposed in listing")
	}
	expectCode(t, callAPI(t, s, nora, "POST", "/listeners/"+listener.ID+"/disable", nil, ""), 200)
	expectCode(t, callAPI(t, s, nil, "POST", "/device/tasks/claim", nil, device.Credential), 409)
	expectCode(t, callAPI(t, s, nora, "DELETE", "/listeners/"+listener.ID, nil, ""), 409)
}

func TestTransportRequiresActiveEnrolledListener(t *testing.T) {
	s := testServer(t)
	nora := loginCookie(t, s, "nora@nidhogg.local")
	listener := newActiveListener(t, s, nora)
	device := enroll(t, s, issueToken(t, s, nora, listener).Token, "Transport-01")
	message := TransportMessage{
		ClientID: device.Client.ID,
		MsgID:    "transport-check-1",
		Data:     []byte("local smoke"),
	}
	path := "/transport/listeners/" + listener.ID + "/https"

	reply := decode[TransportMessage](t, callAPI(t, s, nil, "POST", path, message, device.Credential), http.StatusOK)
	if reply.ClientID != device.Client.ID || reply.MsgID != message.MsgID {
		t.Fatalf("transport reply = %+v, want correlated client and message IDs", reply)
	}
	expectCode(t, callAPI(t, s, nil, "POST", path, message, ""), http.StatusUnauthorized)
	expectCode(t, callAPI(t, s, nil, "POST", "/transport/listeners/wrong-listener/https", message, device.Credential), http.StatusForbidden)

	expectCode(t, callAPI(t, s, nora, "POST", "/listeners/"+listener.ID+"/disable", nil, ""), http.StatusOK)
	expectCode(t, callAPI(t, s, nil, "POST", path, message, device.Credential), http.StatusConflict)
}

func TestActivationBindsAuthenticatedHTTPSListenerAndDisableStopsIt(t *testing.T) {
	databasePath := t.TempDir() + "/nidhogg.db"
	s, err := NewServer(Config{DatabasePath: databasePath, CertificateStoragePath: t.TempDir(), EnableListenerServers: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = s.Shutdown(context.Background())
		if db, err := s.db.DB(); err == nil {
			_ = db.Close()
		}
	})
	nora := loginCookie(t, s, "nora@nidhogg.local")
	socket, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := socket.Addr().(*net.TCPAddr).Port
	_ = socket.Close()

	listener := decode[Listener](t, callAPI(t, s, nora, "POST", "/listeners", map[string]any{
		"name": "Runtime HTTPS", "protocol": "https", "bindAddress": "127.0.0.1",
		"port": port, "publicHost": "localhost", "tlsMode": "automatic",
		"parameters": map[string]any{
			"httpMethod":                 "PUT",
			"response.header.X-Agent-ID": "{{ agent.id }}",
			"response.header.X-Decoded":  "{{ b64encode(request.data) }}",
			"request.body":               "{{ b64encode(request.data) }}",
			"response.body":              "{{ b64encode(response.data) }}",
		},
	}, ""), http.StatusCreated)
	listener = decode[Listener](t, callAPI(t, s, nora, "POST", "/listeners/"+listener.ID+"/activate", nil, ""), http.StatusOK)
	if listener.Status != "active" {
		t.Fatalf("listener status = %q, want active", listener.Status)
	}
	device := enroll(t, s, issueToken(t, s, nora, listener).Token, "Runtime-01")
	message := TransportMessage{ClientID: device.Client.ID, MsgID: "runtime-check", Data: []byte("aGVsbG8=")}
	body, err := json.Marshal(message)
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPut,
		fmt.Sprintf("https://127.0.0.1:%d/api/v1/transport/listeners/%s/https", port, listener.ID),
		bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+device.Credential)
	request.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, // generated automatic cert is self-signed
	}}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("request active listener: %v", err)
	}
	replyBytes, err := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("listener response status = %d: %s", response.StatusCode, replyBytes)
	}
	if response.Header.Get("X-Agent-ID") != device.Client.ID {
		t.Fatalf("response custom header = %q", response.Header.Get("X-Agent-ID"))
	}
	if response.Header.Get("X-Decoded") != "aGVsbG8=" {
		t.Fatalf("macro response header = %q", response.Header.Get("X-Decoded"))
	}
	var reply TransportMessage
	if err := json.Unmarshal(replyBytes, &reply); err != nil {
		t.Fatal(err)
	}
	if reply.MsgID != message.MsgID || string(reply.Data) != "eyJzdGF0dXMiOiJhY2NlcHRlZCJ9" {
		t.Fatalf("unexpected listener reply: %+v", reply)
	}

	expectCode(t, callAPI(t, s, nora, "POST", "/listeners/"+listener.ID+"/disable", nil, ""), http.StatusOK)
	request, err = http.NewRequest(http.MethodPost,
		fmt.Sprintf("https://127.0.0.1:%d/api/v1/transport/listeners/%s/https", port, listener.ID),
		bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+device.Credential)
	if response, err := client.Do(request); err == nil {
		_ = response.Body.Close()
		t.Fatal("disabled listener still accepts TCP connections")
	}
}

func TestActivationBindsAuthenticatedWSSListenerAndExchangesEnvelope(t *testing.T) {
	databasePath := t.TempDir() + "/nidhogg.db"
	certificateFolder := t.TempDir()
	s, err := NewServer(Config{
		DatabasePath:           databasePath,
		CertificateStoragePath: certificateFolder,
		EnableListenerServers:  true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = s.Shutdown(context.Background())
		if db, err := s.db.DB(); err == nil {
			_ = db.Close()
		}
	})

	nora := loginCookie(t, s, "nora@nidhogg.local")
	socket, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := socket.Addr().(*net.TCPAddr).Port
	_ = socket.Close()

	listener := decode[Listener](t, callAPI(t, s, nora, "POST", "/listeners", map[string]any{
		"name": "Runtime WSS", "protocol": "wss", "bindAddress": "127.0.0.1",
		"port": port, "publicHost": "localhost", "tlsMode": "automatic",
	}, ""), http.StatusCreated)
	listener = decode[Listener](t, callAPI(t, s, nora, "POST", "/listeners/"+listener.ID+"/activate", nil, ""), http.StatusOK)
	if listener.Status != "active" {
		t.Fatalf("listener status = %q, want active", listener.Status)
	}

	device := enroll(t, s, issueToken(t, s, nora, listener).Token, "Runtime-WSS-01")
	message := TransportMessage{ClientID: device.Client.ID, MsgID: "runtime-wss-check", Data: []byte("hello")}
	body, err := json.Marshal(message)
	if err != nil {
		t.Fatal(err)
	}
	headers := http.Header{"Authorization": []string{"Bearer " + device.Credential}}
	dialer := websocket.Dialer{
		HandshakeTimeout: 2 * time.Second,
		TLSClientConfig:  &tls.Config{InsecureSkipVerify: true}, // generated automatic cert is self-signed
	}
	url := fmt.Sprintf("wss://127.0.0.1:%d/api/v1/transport/listeners/%s/wss", port, listener.ID)
	connection, response, err := dialer.Dial(url, headers)
	if err != nil {
		if response != nil {
			t.Fatalf("WSS handshake failed with status %d: %v", response.StatusCode, err)
		}
		t.Fatalf("WSS handshake failed: %v", err)
	}
	defer connection.Close()

	if err := connection.WriteMessage(websocket.BinaryMessage, body); err != nil {
		t.Fatalf("send WSS envelope: %v", err)
	}
	kind, replyBytes, err := connection.ReadMessage()
	if err != nil {
		t.Fatalf("read WSS envelope reply: %v", err)
	}
	if kind != websocket.BinaryMessage {
		t.Fatalf("WSS reply type = %d, want binary", kind)
	}
	var reply TransportMessage
	if err := json.Unmarshal(replyBytes, &reply); err != nil {
		t.Fatal(err)
	}
	if reply.ClientID != device.Client.ID || reply.MsgID != message.MsgID || string(reply.Data) != `{"status":"accepted"}` {
		t.Fatalf("unexpected WSS listener reply: %+v", reply)
	}
}

func TestActivationBindsAuthenticatedQUICListenerAndExchangesEnvelope(t *testing.T) {
	databasePath := t.TempDir() + "/nidhogg.db"
	certificateFolder := t.TempDir()
	s, err := NewServer(Config{
		DatabasePath:           databasePath,
		CertificateStoragePath: certificateFolder,
		EnableListenerServers:  true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = s.Shutdown(context.Background())
		if db, err := s.db.DB(); err == nil {
			_ = db.Close()
		}
	})

	nora := loginCookie(t, s, "nora@nidhogg.local")
	socket, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := socket.LocalAddr().(*net.UDPAddr).Port
	_ = socket.Close()

	listener := decode[Listener](t, callAPI(t, s, nora, "POST", "/listeners", map[string]any{
		"name": "Runtime QUIC", "protocol": "quic", "bindAddress": "127.0.0.1",
		"port": port, "publicHost": "localhost", "tlsMode": "automatic",
	}, ""), http.StatusCreated)
	listener = decode[Listener](t, callAPI(t, s, nora, "POST", "/listeners/"+listener.ID+"/activate", nil, ""), http.StatusOK)
	if listener.Status != "active" {
		t.Fatalf("listener status = %q, want active", listener.Status)
	}

	device := enroll(t, s, issueToken(t, s, nora, listener).Token, "Runtime-QUIC-01")
	message := TransportMessage{
		ClientID:   device.Client.ID,
		MsgID:      "runtime-quic-check",
		Data:       []byte("hello"),
		Credential: device.Credential,
		Metadata:   map[string]string{"X-Agent-ID": device.Client.ID},
	}
	body, err := json.Marshal(message)
	if err != nil {
		t.Fatal(err)
	}
	tlsConfig := &tls.Config{InsecureSkipVerify: true, NextProtos: []string{"mte/1"}} // generated automatic cert is self-signed
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	connection, err := quic.DialAddr(ctx, fmt.Sprintf("127.0.0.1:%d", port), tlsConfig, nil)
	if err != nil {
		t.Fatalf("QUIC handshake: %v", err)
	}
	defer connection.CloseWithError(0, "test complete")
	stream, err := connection.OpenStreamSync(ctx)
	if err != nil {
		t.Fatalf("open QUIC stream: %v", err)
	}
	if _, err := stream.Write(body); err != nil {
		t.Fatalf("send QUIC envelope: %v", err)
	}
	if err := stream.Close(); err != nil {
		t.Fatalf("finish QUIC request: %v", err)
	}
	replyBytes, err := io.ReadAll(stream)
	if err != nil {
		t.Fatal(err)
	}
	var reply TransportMessage
	if err := json.Unmarshal(replyBytes, &reply); err != nil {
		t.Fatal(err)
	}
	if reply.ClientID != device.Client.ID || reply.MsgID != message.MsgID || string(reply.Data) != `{"status":"accepted"}` ||
		reply.Metadata["X-Agent-ID"] != device.Client.ID {
		t.Fatalf("unexpected QUIC listener reply: %+v", reply)
	}

	unauthenticated := message
	unauthenticated.Credential = "invalid-device-credential"
	unauthenticatedBody, err := json.Marshal(unauthenticated)
	if err != nil {
		t.Fatal(err)
	}
	unauthenticatedStream, err := connection.OpenStreamSync(ctx)
	if err != nil {
		t.Fatalf("open unauthenticated QUIC stream: %v", err)
	}
	if _, err := unauthenticatedStream.Write(unauthenticatedBody); err != nil {
		t.Fatalf("send unauthenticated QUIC envelope: %v", err)
	}
	if err := unauthenticatedStream.Close(); err != nil {
		t.Fatalf("finish unauthenticated QUIC envelope: %v", err)
	}
	if _, err := io.ReadAll(unauthenticatedStream); err == nil {
		t.Fatal("unauthenticated QUIC request unexpectedly received a reply")
	}

	expectCode(t, callAPI(t, s, nora, "POST", "/listeners/"+listener.ID+"/disable", nil, ""), http.StatusOK)
	if _, err := quic.DialAddr(ctx, fmt.Sprintf("127.0.0.1:%d", port), tlsConfig, nil); err == nil {
		t.Fatal("disabled QUIC listener still accepts UDP requests")
	}
}

func TestActivationDoesNotMarkListenerActiveWhenBindFails(t *testing.T) {
	s := testServer(t)
	nora := loginCookie(t, s, "nora@nidhogg.local")
	socket, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer socket.Close()
	port := socket.Addr().(*net.TCPAddr).Port

	listener := decode[Listener](t, callAPI(t, s, nora, "POST", "/listeners", map[string]any{
		"name": "Bind failure", "protocol": "https", "bindAddress": "127.0.0.1", "port": port,
		"tlsMode": "automatic",
	}, ""), http.StatusCreated)
	// Enable the runtime only for the activation request.
	s.config.EnableListenerServers = true
	expectCode(t, callAPI(t, s, nora, "POST", "/listeners/"+listener.ID+"/activate", nil, ""), http.StatusConflict)
	var stored Listener
	if err := s.db.First(&stored, "id = ?", listener.ID).Error; err != nil {
		t.Fatal(err)
	}
	if stored.Status != "draft" {
		t.Fatalf("listener status = %q after bind failure, want draft", stored.Status)
	}
}

func TestCommandExecutionResultsAndCancellation(t *testing.T) {
	s := testServer(t)
	nora := loginCookie(t, s, "nora@nidhogg.local")
	mika := loginCookie(t, s, "mika@nidhogg.local")
	listener := newActiveListener(t, s, nora)
	first := enroll(t, s, issueToken(t, s, nora, listener).Token, "Task-01")
	second := enroll(t, s, issueToken(t, s, nora, listener).Token, "Task-02")
	newJob := func() CommandJob {
		return decode[CommandJob](t, callAPI(t, s, nora, "POST", "/commands", map[string]any{"command": "Get-Date", "scope": "client", "targetId": first.Client.ID}, ""), 202)
	}
	job := newJob()
	expectCode(t, callAPI(t, s, mika, "GET", "/commands/"+job.ID, nil, ""), 404)
	expectCode(t, callAPI(t, s, mika, "POST", "/commands/"+job.ID+"/cancel", nil, ""), 404)
	expectCode(t, callAPI(t, s, nil, "POST", "/device/tasks/claim", nil, second.Credential), 204)
	claim := decode[claimedResponse](t, callAPI(t, s, nil, "POST", "/device/tasks/claim", nil, first.Credential), 200)
	expectCode(t, callAPI(t, s, nil, "POST", "/device/tasks/claim", nil, first.Credential), 204)
	path := "/device/tasks/" + claim.Execution.ID
	result := map[string]any{"sequence": 1, "status": "running", "output": "partial"}
	expectCode(t, callAPI(t, s, nil, "POST", path+"/results", result, second.Credential), 404)
	expectCode(t, callAPI(t, s, nil, "POST", path+"/results", result, first.Credential), 200)
	expectCode(t, callAPI(t, s, nil, "POST", path+"/results", result, first.Credential), 200)
	detail := decode[detailResponse](t, callAPI(t, s, nora, "GET", "/commands/"+job.ID, nil, ""), 200)
	if detail.Job.Status != "running" || detail.Executions[0].Output != "partial" {
		t.Fatal("partial output not persisted")
	}
	result = map[string]any{"sequence": 3, "status": "completed", "output": "done", "exitCode": 0}
	expectCode(t, callAPI(t, s, nil, "POST", path+"/results", result, first.Credential), 409)
	result["sequence"] = 2
	expectCode(t, callAPI(t, s, nil, "POST", path+"/results", result, first.Credential), 200)
	detail = decode[detailResponse](t, callAPI(t, s, nora, "GET", "/commands/"+job.ID, nil, ""), 200)
	if detail.Job.Status != "completed" || detail.Job.FinishedAt == nil {
		t.Fatal("job did not complete")
	}
	result["sequence"] = 3
	expectCode(t, callAPI(t, s, nil, "POST", path+"/results", result, first.Credential), 409)
	expectCode(t, callAPI(t, s, nora, "POST", "/commands/"+job.ID+"/cancel", nil, ""), 409)
	job = newJob()
	claim = decode[claimedResponse](t, callAPI(t, s, nil, "POST", "/device/tasks/claim", nil, first.Credential), 200)
	cancelled := decode[CommandJob](t, callAPI(t, s, nora, "POST", "/commands/"+job.ID+"/cancel", nil, ""), 200)
	if cancelled.Status != "cancelling" {
		t.Fatal("running task cancellation must await agent acknowledgment")
	}
	taskState := decode[map[string]any](t, callAPI(t, s, nil, "GET", "/device/tasks/"+claim.Execution.ID, nil, first.Credential), 200)
	if taskState["status"] != "cancelling" {
		t.Fatal("agent cannot observe cancellation")
	}
	expectCode(t, callAPI(t, s, nil, "POST", "/device/tasks/"+claim.Execution.ID+"/results", map[string]any{"sequence": 1, "status": "cancelled", "output": "stopped"}, first.Credential), 200)
	detail = decode[detailResponse](t, callAPI(t, s, nora, "GET", "/commands/"+job.ID, nil, ""), 200)
	if detail.Job.Status != "cancelled" {
		t.Fatal("cancel acknowledgment not reflected")
	}
	job = newJob()
	cancelled = decode[CommandJob](t, callAPI(t, s, nora, "POST", "/commands/"+job.ID+"/cancel", nil, ""), 200)
	if cancelled.Status != "cancelled" {
		t.Fatal("unclaimed task should cancel immediately")
	}
	expectCode(t, callAPI(t, s, nil, "POST", "/device/tasks/claim", nil, first.Credential), 204)
}

func TestFleetApprovalAndFrozenTargets(t *testing.T) {
	s := testServer(t)
	admin := loginCookie(t, s, "alex@nidhogg.local")
	nora := loginCookie(t, s, "nora@nidhogg.local")
	decode[Administrator](t, callAPI(t, s, admin, "POST", "/administrators", map[string]any{"name": "Approver", "email": "approver@example.com", "role": RoleSuperuser, "password": "Approver123!"}, ""), 201)
	approver := loginCookieWithPassword(t, s, "approver@example.com", "Approver123!")
	listener := newActiveListener(t, s, nora)
	device := enroll(t, s, issueToken(t, s, nora, listener).Token, "Fleet-01")
	job := decode[CommandJob](t, callAPI(t, s, admin, "POST", "/commands", map[string]any{"command": "Get-Date", "scope": "all"}, ""), 202)
	expectCode(t, callAPI(t, s, nil, "POST", "/device/tasks/claim", nil, device.Credential), 204)
	expectCode(t, callAPI(t, s, admin, "POST", "/commands/"+job.ID+"/approve", nil, ""), 403)
	expectCode(t, callAPI(t, s, nora, "POST", "/commands/"+job.ID+"/approve", nil, ""), 403)
	later := enroll(t, s, issueToken(t, s, nora, listener).Token, "Fleet-02")
	approved := decode[CommandJob](t, callAPI(t, s, approver, "POST", "/commands/"+job.ID+"/approve", nil, ""), 200)
	if approved.ApprovedBy != "approver@example.com" || approved.TargetCount != job.TargetCount {
		t.Fatal("approval changed targets or lost approver")
	}
	expectCode(t, callAPI(t, s, approver, "POST", "/commands/"+job.ID+"/approve", nil, ""), 409)
	expectCode(t, callAPI(t, s, nil, "POST", "/device/tasks/claim", nil, later.Credential), 204)
	expectCode(t, callAPI(t, s, nil, "POST", "/device/tasks/claim", nil, device.Credential), 200)
}

func TestOperatorLifecycleAndInvitations(t *testing.T) {
	s := testServer(t)
	admin := loginCookie(t, s, "alex@nidhogg.local")
	nora := loginCookie(t, s, "nora@nidhogg.local")
	users := decode[[]Administrator](t, callAPI(t, s, admin, "GET", "/administrators", nil, ""), 200)
	var alex, noraID uint
	for _, user := range users {
		if user.Email == "alex@nidhogg.local" {
			alex = user.ID
		}
		if user.Email == "nora@nidhogg.local" {
			noraID = user.ID
		}
	}
	path := fmt.Sprintf("/administrators/%d", noraID)
	expectCode(t, callAPI(t, s, nora, "PATCH", path, map[string]string{"role": RoleSuperuser}, ""), 403)
	expectCode(t, callAPI(t, s, admin, "PATCH", fmt.Sprintf("/administrators/%d", alex), map[string]string{"role": RoleNormalUser}, ""), 409)
	expectCode(t, callAPI(t, s, admin, "PATCH", path, map[string]string{"role": RoleSuperuser}, ""), 200)
	expectCode(t, callAPI(t, s, nora, "GET", "/auth/me", nil, ""), 401)
	nora = loginCookie(t, s, "nora@nidhogg.local")
	expectCode(t, callAPI(t, s, admin, "PATCH", path, map[string]string{"status": "disabled"}, ""), 200)
	expectCode(t, callAPI(t, s, nora, "GET", "/auth/me", nil, ""), 401)
	if err := seedDatabase(s.db); err != nil {
		t.Fatal(err)
	}
	var persisted Administrator
	if err := s.db.First(&persisted, noraID).Error; err != nil {
		t.Fatal(err)
	}
	if persisted.Role != RoleSuperuser || persisted.Status != "disabled" {
		t.Fatal("seeding overwrote operator changes")
	}
	invited := decode[Administrator](t, callAPI(t, s, admin, "POST", "/administrators", map[string]any{"name": "Invited", "email": "invite@example.com", "role": RoleNormalUser, "status": "invited"}, ""), 201)
	path = fmt.Sprintf("/administrators/%d/invitation", invited.ID)
	type inviteResponse struct {
		URL      string
		Delivery string
	}
	first := decode[inviteResponse](t, callAPI(t, s, admin, "POST", path, nil, ""), 200)
	second := decode[inviteResponse](t, callAPI(t, s, admin, "POST", path, nil, ""), 200)
	if second.Delivery != "manual" {
		t.Fatal("unconfigured SMTP must not claim email was sent")
	}
	token := func(url string) string { return strings.Split(url, "#token=")[1] }
	expectCode(t, callAPI(t, s, nil, "POST", "/auth/accept-invitation", map[string]string{"token": token(first.URL), "password": "Invited123!"}, ""), 400)
	expectCode(t, callAPI(t, s, nil, "POST", "/auth/accept-invitation", map[string]string{"token": token(second.URL), "password": "Invited123!"}, ""), 204)
	expectCode(t, callAPI(t, s, nil, "POST", "/auth/accept-invitation", map[string]string{"token": token(second.URL), "password": "Changed123!"}, ""), 400)
	loginCookieWithPassword(t, s, "invite@example.com", "Invited123!")
	expectCode(t, callAPI(t, s, admin, "POST", path, nil, ""), 409)
}

func TestEnrollmentConcurrentConsumption(t *testing.T) {
	s := testServer(t)
	cookie := loginCookie(t, s, "nora@nidhogg.local")
	token := issueToken(t, s, cookie, newActiveListener(t, s, cookie))
	var group sync.WaitGroup
	codes := make(chan int, 2)
	for i := 0; i < 2; i++ {
		group.Add(1)
		go func(i int) {
			defer group.Done()
			result := callAPI(t, s, nil, "POST", "/device/enroll", map[string]string{"token": token.Token, "hostname": fmt.Sprintf("Concurrent-%d", i), "os": "Windows", "agentBuild": "test"}, "")
			codes <- result.Code
		}(i)
	}
	group.Wait()
	close(codes)
	success, denied := 0, 0
	for code := range codes {
		if code == 201 {
			success++
		}
		if code == 401 {
			denied++
		}
	}
	if success != 1 || denied != 1 {
		t.Fatalf("single-use race: success=%d denied=%d", success, denied)
	}
}
