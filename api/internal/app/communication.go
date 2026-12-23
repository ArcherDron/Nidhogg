package app

// The communication package is the Go server counterpart to
// multi-transport-envelope.  Transport handlers deliberately only exchange
// bytes; packet validation, encryption and task dispatch remain centralized.

import (
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"golang.org/x/crypto/chacha20poly1305"
	listenerruntime "nidhogg/api/internal/listener"
)

const maxWireBytes = 1024 * 1024

var (
	errWireTooLarge = errors.New("envelope exceeds the 1 MiB wire limit")
	errInvalidWire  = errors.New("invalid communication envelope")
)

// TransportMessage is the legacy client envelope. Data is standard padded
// base64, matching the Rust serde representation.
type TransportMessage struct {
	ClientID   string            `json:"client_id"`
	MsgID      string            `json:"msg_id"`
	JobID      *string           `json:"job_id,omitempty"`
	Data       []byte            `json:"data"`
	Credential string            `json:"credential,omitempty"`
	Metadata   map[string]string `json:"metadata,omitempty"`
}

type ServiceRequest struct {
	MsgID   string `json:"msg_id"`
	JobType string `json:"job_type"`
	Data    []byte `json:"data"`
}

type ClientResponse struct {
	MsgID string  `json:"msg_id"`
	JobID *string `json:"job_id,omitempty"`
	Data  []byte  `json:"data"`
}

type PayloadCipher struct {
	aead cipher.AEAD
}

// NewPayloadCipher creates a cipher from the independently provisioned 32-byte
// key used by the Rust client.
func NewPayloadCipher(key []byte) (*PayloadCipher, error) {
	if len(key) != chacha20poly1305.KeySize {
		return nil, fmt.Errorf("payload key must be exactly 32 bytes")
	}
	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return nil, err
	}
	return &PayloadCipher{aead: aead}, nil
}

func (c *PayloadCipher) SealMessage(message TransportMessage) (TransportMessage, error) {
	aad, err := messageAAD(message)
	if err != nil {
		return message, err
	}
	message.Data, err = c.seal(message.Data, aad)
	return message, err
}

func (c *PayloadCipher) OpenMessage(message TransportMessage) (TransportMessage, error) {
	aad, err := messageAAD(message)
	if err != nil {
		return message, err
	}
	message.Data, err = c.open(message.Data, aad)
	return message, err
}

func (c *PayloadCipher) SealRequest(request ServiceRequest) (ServiceRequest, error) {
	aad, err := requestAAD(request)
	if err != nil {
		return request, err
	}
	request.Data, err = c.seal(request.Data, aad)
	return request, err
}

func (c *PayloadCipher) OpenRequest(request ServiceRequest) (ServiceRequest, error) {
	aad, err := requestAAD(request)
	if err != nil {
		return request, err
	}
	request.Data, err = c.open(request.Data, aad)
	return request, err
}

func (c *PayloadCipher) SealResponse(response ClientResponse) (ClientResponse, error) {
	aad, err := responseAAD(response)
	if err != nil {
		return response, err
	}
	response.Data, err = c.seal(response.Data, aad)
	return response, err
}

func (c *PayloadCipher) OpenResponse(response ClientResponse) (ClientResponse, error) {
	aad, err := responseAAD(response)
	if err != nil {
		return response, err
	}
	response.Data, err = c.open(response.Data, aad)
	return response, err
}

func (c *PayloadCipher) seal(plain, aad []byte) ([]byte, error) {
	nonce := make([]byte, chacha20poly1305.NonceSizeX)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	sealed := c.aead.Seal(nil, nonce, plain, aad)
	out := make([]byte, 1+len(nonce)+len(sealed))
	out[0] = 1
	copy(out[1:], nonce)
	copy(out[1+len(nonce):], sealed)
	if len(out) > maxWireBytes {
		return nil, errWireTooLarge
	}
	return out, nil
}

func (c *PayloadCipher) open(sealed, aad []byte) ([]byte, error) {
	if len(sealed) < 1+chacha20poly1305.NonceSizeX+chacha20poly1305.Overhead || sealed[0] != 1 {
		return nil, errors.New("invalid sealed payload format")
	}
	nonceEnd := 1 + chacha20poly1305.NonceSizeX
	return c.aead.Open(nil, sealed[1:nonceEnd], sealed[nonceEnd:], aad)
}

func encodeWire(value any) ([]byte, error) {
	bytes, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	if len(bytes) > maxWireBytes {
		return nil, errWireTooLarge
	}
	return bytes, nil
}

func decodeWire(bytes []byte, value any) error {
	if len(bytes) > maxWireBytes {
		return errWireTooLarge
	}
	return json.Unmarshal(bytes, value)
}

func field(out *[]byte, value string) error {
	if len(value) > int(^uint32(0)) {
		return errors.New("metadata field is too long")
	}
	var length [4]byte
	binary.BigEndian.PutUint32(length[:], uint32(len(value)))
	*out = append(*out, length[:]...)
	*out = append(*out, value...)
	return nil
}

func messageAAD(message TransportMessage) ([]byte, error) {
	out := []byte("mte-payload-v1\x00")
	if err := field(&out, message.ClientID); err != nil {
		return nil, err
	}
	if err := field(&out, message.MsgID); err != nil {
		return nil, err
	}
	if message.JobID == nil {
		out = append(out, 0)
	} else {
		out = append(out, 1)
		if err := field(&out, *message.JobID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func requestAAD(request ServiceRequest) ([]byte, error) {
	out := []byte("mte-service-request-v1\x00")
	if err := field(&out, request.MsgID); err != nil {
		return nil, err
	}
	if err := field(&out, request.JobType); err != nil {
		return nil, err
	}
	return out, nil
}

func responseAAD(response ClientResponse) ([]byte, error) {
	out := []byte("mte-client-response-v1\x00")
	if err := field(&out, response.MsgID); err != nil {
		return nil, err
	}
	if response.JobID == nil {
		out = append(out, 0)
	} else {
		out = append(out, 1)
		if err := field(&out, *response.JobID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// communicationHTTPS is the HTTPS byte endpoint. Authentication uses the
// same device bearer credential as the existing task API, while the body
// remains the transport-envelope wire format.
func (s *Server) communicationHTTPS(c *gin.Context) {
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxWireBytes+1))
	if err != nil {
		respondError(c, problem(http.StatusBadRequest, "could not read communication envelope"))
		return
	}
	if err := s.handleCommunication(c, body); err != nil {
		respondError(c, err)
	}
}

// communicationWSS exchanges exactly one binary envelope in each direction.
func (s *Server) communicationWSS(c *gin.Context) {
	upgrader := websocket.Upgrader{
		ReadBufferSize:  4096,
		WriteBufferSize: 4096,
		CheckOrigin:     func(*http.Request) bool { return true },
	}
	responseHeaders := http.Header{}
	if headers, err := s.resolveListenerHeaders(c.Param("listenerId"), "response.header.", nil, nil); err == nil {
		for name, value := range headers {
			responseHeaders.Set(name, value)
		}
	}
	socket, err := upgrader.Upgrade(c.Writer, c.Request, responseHeaders)
	if err != nil {
		return
	}
	defer socket.Close()
	socket.SetReadLimit(maxWireBytes)
	kind, body, err := socket.ReadMessage()
	if err != nil || (kind != websocket.BinaryMessage && kind != websocket.TextMessage) {
		_ = socket.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseUnsupportedData, "binary envelope required"), time.Now().Add(time.Second))
		return
	}
	if err := s.handleCommunicationBytes(c, body, func(reply []byte) error {
		return socket.WriteMessage(websocket.BinaryMessage, reply)
	}); err != nil {
		_ = socket.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseInternalServerErr, "communication failed"), time.Now().Add(time.Second))
	}
}

func (s *Server) handleCommunication(c *gin.Context, body []byte) error {
	return s.handleCommunicationBytes(c, body, func(reply []byte) error {
		c.Data(http.StatusOK, "application/json", reply)
		return nil
	})
}

func (s *Server) handleCommunicationBytes(c *gin.Context, body []byte, reply func([]byte) error) error {
	authorization := c.GetHeader("Authorization")
	if !strings.HasPrefix(authorization, "Bearer ") {
		return problem(http.StatusUnauthorized, "agent credential required")
	}
	credential := strings.TrimSpace(strings.TrimPrefix(authorization, "Bearer "))
	return s.handleCommunicationEnvelope(c, c.Param("listenerId"), credential, body, reply)
}

func (s *Server) communicationQUIC(listenerID string) listenerruntime.QUICHandler {
	return func(body []byte) ([]byte, error) {
		var incoming TransportMessage
		if err := decodeWire(body, &incoming); err != nil {
			return nil, err
		}
		if strings.TrimSpace(incoming.Credential) == "" {
			return nil, problem(http.StatusUnauthorized, "agent credential required")
		}
		var reply []byte
		err := s.handleCommunicationEnvelope(nil, listenerID, incoming.Credential, body, func(response []byte) error {
			reply = response
			return nil
		})
		return reply, err
	}
}

func (s *Server) handleCommunicationEnvelope(c *gin.Context, listenerID, credential string, body []byte, reply func([]byte) error) error {
	// Decode the generic envelope first. This keeps the endpoint compatible
	// with the Rust Message type and gives us the client identity needed for
	// authorization and task dispatch.
	var incoming TransportMessage
	if err := decodeWire(body, &incoming); err != nil {
		return problem(http.StatusBadRequest, err.Error())
	}
	if strings.TrimSpace(incoming.ClientID) == "" || strings.TrimSpace(incoming.MsgID) == "" {
		return problem(http.StatusBadRequest, "client_id and msg_id are required")
	}
	device, err := s.authenticateCommunicationDevice(incoming.ClientID, credential)
	if err != nil {
		return err
	}
	if device.ListenerID != listenerID {
		return problem(http.StatusForbidden, "agent is not enrolled on this listener")
	}
	var listener Listener
	if err := s.db.Where("id = ? AND status = ?", listenerID, "active").First(&listener).Error; err != nil {
		return problem(http.StatusConflict, "listener is disabled")
	}
	if listener.Protocol == "https" {
		method := parameterString(listener.Parameters, "httpMethod", "POST")
		if !strings.EqualFold(c.Request.Method, method) {
			return problem(http.StatusMethodNotAllowed, "HTTP method does not match listener configuration")
		}
	}
	if template, ok := listener.Parameters["request.body"].(string); ok {
		context := templateContext{
			listenerID:  listener.ID,
			agentID:     device.ID,
			messageID:   incoming.MsgID,
			jobID:       incoming.JobID,
			requestData: incoming.Data,
		}
		plaintext, err := reverseTemplateValue(template, incoming.Data, context)
		if err != nil {
			return problem(http.StatusBadRequest, "invalid request payload macro")
		}
		incoming.Data = plaintext
	}
	if incoming.Metadata == nil {
		incoming.Metadata = make(map[string]string)
	}
	for key, raw := range listener.Parameters {
		prefix := "request.header."
		name, ok := strings.CutPrefix(key, prefix)
		if !ok {
			name, ok = strings.CutPrefix(key, "header.")
		}
		if !ok {
			continue
		}
		template, ok := raw.(string)
		if !ok || !validCustomHeaderName(name) {
			return problem(http.StatusBadRequest, "invalid request header macro")
		}
		value := incoming.Metadata[name]
		if c != nil {
			value = c.GetHeader(name)
		}
		if value == "" {
			continue
		}
		decoded, err := reverseTemplateValue(template, []byte(value), templateContext{
			listenerID:  listener.ID,
			agentID:     device.ID,
			messageID:   incoming.MsgID,
			jobID:       incoming.JobID,
			requestData: incoming.Data,
		})
		if err != nil {
			return problem(http.StatusBadRequest, "invalid request header macro value")
		}
		incoming.Metadata[name] = string(decoded)
	}
	// The transport envelope is intentionally opaque here. Command execution
	// and result sequencing continue through /device/tasks; this endpoint is
	// the safe transport ingress/egress for future service packets.
	responseData := []byte(`{"status":"accepted"}`)
	if template, ok := listener.Parameters["response.body"].(string); ok {
		expanded, err := renderListenerTemplate(template, templateContext{
			listenerID:   listener.ID,
			agentID:      device.ID,
			messageID:    incoming.MsgID,
			jobID:        incoming.JobID,
			requestData:  incoming.Data,
			responseData: responseData,
		})
		if err != nil {
			return problem(http.StatusBadRequest, "invalid response body template")
		}
		responseData = expanded
	}
	responseFields, err := s.resolveListenerHeaders(listenerID, "response.header.", &incoming, responseData)
	if err != nil {
		return problem(http.StatusBadRequest, "invalid response header template")
	}
	if c != nil && listener.Protocol == "https" {
		for name, value := range responseFields {
			c.Writer.Header().Set(name, value)
		}
	}
	metadata := make(map[string]string, len(incoming.Metadata)+len(responseFields))
	for name, value := range incoming.Metadata {
		metadata[name] = value
	}
	for name, value := range responseFields {
		metadata[name] = value
	}
	response := TransportMessage{
		ClientID: device.ID,
		MsgID:    incoming.MsgID,
		JobID:    incoming.JobID,
		Data:     responseData,
		Metadata: metadata,
	}
	wire, err := encodeWire(response)
	if err != nil {
		return err
	}
	return reply(wire)
}

func (s *Server) authenticateCommunicationDevice(clientID, credential string) (Client, error) {
	if strings.TrimSpace(credential) == "" {
		return Client{}, problem(http.StatusUnauthorized, "agent credential required")
	}
	var device Client
	if err := s.db.Where("id = ? AND token_hash = ?", clientID, hashToken(credential)).First(&device).Error; err != nil {
		return Client{}, problem(http.StatusUnauthorized, "invalid agent credential")
	}
	var owner Administrator
	if err := s.db.Where("email = ? AND status = ?", device.OwnerEmail, "active").First(&owner).Error; err != nil {
		return Client{}, problem(http.StatusUnauthorized, "agent owner is unavailable")
	}
	return device, nil
}

func parameterString(parameters map[string]any, key, fallback string) string {
	if value, ok := parameters[key].(string); ok && value != "" {
		return value
	}
	return fallback
}

func (s *Server) resolveListenerHeaders(
	listenerID string,
	prefix string,
	message *TransportMessage,
	responseData []byte,
) (map[string]string, error) {
	var listener Listener
	if err := s.db.First(&listener, "id = ?", listenerID).Error; err != nil {
		return nil, err
	}
	headers := make(map[string]string)
	for key, raw := range listener.Parameters {
		name, ok := strings.CutPrefix(key, prefix)
		if !ok {
			continue
		}
		value, ok := raw.(string)
		if !ok || !validCustomHeaderName(name) {
			return nil, fmt.Errorf("invalid custom response header %q", name)
		}
		agentID, messageID := "", ""
		var jobID *string
		var requestData []byte
		if message != nil {
			agentID, messageID, jobID = message.ClientID, message.MsgID, message.JobID
			requestData = message.Data
		}
		expanded, err := renderListenerTemplate(value, templateContext{
			listenerID: listener.ID, agentID: agentID, messageID: messageID, jobID: jobID,
			requestData: requestData, responseData: responseData,
		})
		if err != nil || invalidHeaderValue(string(expanded)) {
			return nil, fmt.Errorf("invalid custom response header value for %q", name)
		}
		headers[name] = string(expanded)
	}
	return headers, nil
}

func validCustomHeaderName(name string) bool {
	if name == "" || http.CanonicalHeaderKey(name) == "" {
		return false
	}
	lower := strings.ToLower(name)
	if strings.HasPrefix(lower, "proxy-") {
		return false
	}
	switch lower {
	case "authorization", "host", "content-length", "content-type", "connection",
		"transfer-encoding", "upgrade", "keep-alive", "te", "trailer":
		return false
	}
	return true
}

func invalidHeaderValue(value string) bool {
	for _, char := range value {
		if char < 0x20 || char == 0x7f {
			return true
		}
	}
	return false
}
