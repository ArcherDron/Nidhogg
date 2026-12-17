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
)

const maxWireBytes = 1024 * 1024

var (
	errWireTooLarge = errors.New("envelope exceeds the 1 MiB wire limit")
	errInvalidWire  = errors.New("invalid communication envelope")
)

// TransportMessage is the legacy client envelope. Data is standard padded
// base64, matching the Rust serde representation.
type TransportMessage struct {
	ClientID string  `json:"client_id"`
	MsgID    string  `json:"msg_id"`
	JobID    *string `json:"job_id,omitempty"`
	Data     []byte  `json:"data"`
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
	socket, err := upgrader.Upgrade(c.Writer, c.Request, nil)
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
	device, err := s.authenticateCommunicationDevice(c, incoming.ClientID)
	if err != nil {
		return err
	}
	if device.ListenerID != c.Param("listenerId") {
		return problem(http.StatusForbidden, "agent is not enrolled on this listener")
	}
	// The transport envelope is intentionally opaque here. Command execution
	// and result sequencing continue through /device/tasks; this endpoint is
	// the safe transport ingress/egress for future service packets.
	response := TransportMessage{
		ClientID: device.ID,
		MsgID:    incoming.MsgID,
		JobID:    incoming.JobID,
		Data:     []byte(`{"status":"accepted"}`),
	}
	wire, err := encodeWire(response)
	if err != nil {
		return err
	}
	return reply(wire)
}

func (s *Server) authenticateCommunicationDevice(c *gin.Context, clientID string) (Client, error) {
	header := c.GetHeader("Authorization")
	if !strings.HasPrefix(header, "Bearer ") {
		return Client{}, problem(http.StatusUnauthorized, "agent credential required")
	}
	var device Client
	if err := s.db.Where("id = ? AND token_hash = ?", clientID, hashToken(strings.TrimSpace(strings.TrimPrefix(header, "Bearer ")))).First(&device).Error; err != nil {
		return Client{}, problem(http.StatusUnauthorized, "invalid agent credential")
	}
	var owner Administrator
	if err := s.db.Where("email = ? AND status = ?", device.OwnerEmail, "active").First(&owner).Error; err != nil {
		return Client{}, problem(http.StatusUnauthorized, "agent owner is unavailable")
	}
	return device, nil
}
