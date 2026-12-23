package listener

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/quic-go/quic-go"
)

// Config contains the listener-facing subset of listener configuration.
// Keeping this package independent of the app package makes the protocol
// servers reusable and keeps transport lifecycle details out of API handlers.
type Config struct {
	ID                     string
	Protocol               string
	BindAddress            string
	Port                   int
	PublicHost             string
	TLSMode                string
	CertificateStatus      string
	CertificateStoragePath string
	PrivateKeyStoragePath  string
}

type runningServer interface {
	shutdown(context.Context) error
	close() error
}

// QUICHandler exchanges one complete message over a bidirectional QUIC stream.
type QUICHandler func([]byte) ([]byte, error)

type tcpServer struct {
	server   *http.Server
	listener net.Listener
}

func (server *tcpServer) shutdown(ctx context.Context) error {
	err := server.server.Shutdown(ctx)
	if err != nil {
		_ = server.listener.Close()
	}
	return err
}

func (server *tcpServer) close() error {
	return server.listener.Close()
}

type quicServer struct {
	listener *quic.Listener
}

func (server *quicServer) shutdown(ctx context.Context) error {
	_ = ctx
	return server.listener.Close()
}

func (server *quicServer) close() error {
	return server.listener.Close()
}

// Service owns active protocol servers. HTTPS and WSS use TCP; QUIC uses UDP
// with the raw mte/1 stream protocol. Each protocol is isolated behind this
// package boundary.
type Service struct {
	mu                sync.Mutex
	running           map[string]runningServer
	certificateFolder string
}

func NewService(certificateFolder string) *Service {
	return &Service{
		running:           make(map[string]runningServer),
		certificateFolder: certificateFolder,
	}
}

func (service *Service) Start(config Config, handler http.Handler, quicHandler QUICHandler) error {
	if config.Protocol != "https" && config.Protocol != "wss" && config.Protocol != "quic" {
		return fmt.Errorf("unsupported listener protocol %q", config.Protocol)
	}
	if config.TLSMode == "provided" {
		return fmt.Errorf("agent-provided TLS is not supported by server-side listeners; use automatic or external TLS")
	}
	if config.Protocol == "quic" && quicHandler == nil {
		return fmt.Errorf("QUIC listener requires a QUIC message handler")
	}

	service.mu.Lock()
	defer service.mu.Unlock()
	if _, exists := service.running[config.ID]; exists {
		return nil
	}
	certificate, err := loadCertificate(config, service.certificateFolder)
	if err != nil {
		return err
	}
	bindAddress := strings.TrimSpace(config.BindAddress)
	if bindAddress == "" {
		bindAddress = "0.0.0.0"
	}
	address := net.JoinHostPort(bindAddress, fmt.Sprint(config.Port))

	if config.Protocol == "quic" {
		return service.startQUIC(config.ID, address, certificate, quicHandler)
	}
	return service.startTCP(config.ID, address, certificate, handler)
}

func (service *Service) startTCP(id, address string, certificate tls.Certificate, handler http.Handler) error {
	socket, err := net.Listen("tcp", address)
	if err != nil {
		return fmt.Errorf("bind listener at %s: %w", address, err)
	}
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		TLSConfig: &tls.Config{
			MinVersion:   tls.VersionTLS12,
			Certificates: []tls.Certificate{certificate},
		},
	}
	tlsSocket := tls.NewListener(socket, server.TLSConfig)
	service.running[id] = &tcpServer{server: server, listener: socket}
	go func() {
		_ = server.Serve(tlsSocket)
	}()
	return nil
}

func (service *Service) startQUIC(id, address string, certificate tls.Certificate, handler QUICHandler) error {
	socket, err := net.ListenPacket("udp", address)
	if err != nil {
		return fmt.Errorf("bind QUIC listener at %s: %w", address, err)
	}
	server, err := quic.Listen(socket, &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{certificate},
		NextProtos:   []string{"mte/1"},
	}, &quic.Config{})
	if err != nil {
		_ = socket.Close()
		return fmt.Errorf("start QUIC listener at %s: %w", address, err)
	}
	service.running[id] = &quicServer{listener: server}
	go func() {
		for {
			connection, err := server.Accept(context.Background())
			if err != nil {
				return
			}
			go serveQUICConnection(connection, handler)
		}
	}()
	return nil
}

func serveQUICConnection(connection *quic.Conn, handler QUICHandler) {
	defer connection.CloseWithError(0, "connection complete")
	for {
		stream, err := connection.AcceptStream(context.Background())
		if err != nil {
			return
		}
		body, err := io.ReadAll(io.LimitReader(stream, maxQUICMessageBytes+1))
		if err != nil || len(body) > maxQUICMessageBytes {
			stream.CancelRead(1)
			stream.CancelWrite(1)
			continue
		}
		reply, err := handler(body)
		if err != nil || len(reply) > maxQUICMessageBytes {
			stream.CancelWrite(2)
			continue
		}
		if _, err := stream.Write(reply); err != nil {
			stream.CancelWrite(3)
			continue
		}
		_ = stream.Close()
	}
}

const maxQUICMessageBytes = 1024 * 1024

func (service *Service) Stop(id string) error {
	service.mu.Lock()
	running, exists := service.running[id]
	if exists {
		delete(service.running, id)
	}
	service.mu.Unlock()
	if !exists {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return running.shutdown(ctx)
}

func (service *Service) StopAll() {
	service.mu.Lock()
	running := service.running
	service.running = make(map[string]runningServer)
	service.mu.Unlock()
	for _, server := range running {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if err := server.shutdown(ctx); err != nil {
			_ = server.close()
		}
		cancel()
	}
}

func (service *Service) Shutdown(ctx context.Context) error {
	service.mu.Lock()
	running := service.running
	service.running = make(map[string]runningServer)
	service.mu.Unlock()
	var firstErr error
	for _, server := range running {
		if err := server.shutdown(ctx); err != nil {
			_ = server.close()
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

func loadCertificate(config Config, certificateFolder string) (tls.Certificate, error) {
	switch config.TLSMode {
	case "external":
		if config.CertificateStatus != "uploaded" || config.CertificateStoragePath == "" || config.PrivateKeyStoragePath == "" {
			return tls.Certificate{}, fmt.Errorf("upload an external certificate and private key before activation")
		}
		certificate, err := tls.LoadX509KeyPair(config.CertificateStoragePath, config.PrivateKeyStoragePath)
		if err != nil {
			return tls.Certificate{}, fmt.Errorf("load external TLS certificate: %w", err)
		}
		return certificate, nil
	case "", "automatic":
		return loadOrCreateAutomaticCertificate(config, certificateFolder)
	default:
		return tls.Certificate{}, fmt.Errorf("unsupported TLS mode %q", config.TLSMode)
	}
}

func loadOrCreateAutomaticCertificate(config Config, certificateFolder string) (tls.Certificate, error) {
	directory := filepath.Join(certificateFolder, config.ID)
	certificatePath := filepath.Join(directory, "automatic-cert.pem")
	privateKeyPath := filepath.Join(directory, "automatic-key.pem")
	certificate, certErr := os.ReadFile(certificatePath)
	privateKey, keyErr := os.ReadFile(privateKeyPath)
	switch {
	case certErr == nil && keyErr == nil:
		loaded, err := tls.X509KeyPair(certificate, privateKey)
		if err != nil {
			return tls.Certificate{}, fmt.Errorf("load generated TLS certificate: %w", err)
		}
		return loaded, nil
	case !os.IsNotExist(certErr) && certErr != nil:
		return tls.Certificate{}, fmt.Errorf("read generated TLS certificate: %w", certErr)
	case !os.IsNotExist(keyErr) && keyErr != nil:
		return tls.Certificate{}, fmt.Errorf("read generated TLS private key: %w", keyErr)
	case certErr == nil || keyErr == nil:
		return tls.Certificate{}, fmt.Errorf("generated TLS certificate files are incomplete")
	}

	generated, err := generateCertificate(config.PublicHost)
	if err != nil {
		return tls.Certificate{}, err
	}
	key, err := x509.MarshalPKCS8PrivateKey(generated.PrivateKey)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("encode generated listener TLS key: %w", err)
	}
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return tls.Certificate{}, fmt.Errorf("create listener certificate directory: %w", err)
	}
	if err := os.WriteFile(certificatePath, pem.EncodeToMemory(&pem.Block{
		Type: "CERTIFICATE", Bytes: generated.Certificate[0],
	}), 0o600); err != nil {
		return tls.Certificate{}, fmt.Errorf("store generated listener TLS certificate: %w", err)
	}
	if err := os.WriteFile(privateKeyPath, pem.EncodeToMemory(&pem.Block{
		Type: "PRIVATE KEY", Bytes: key,
	}), 0o600); err != nil {
		_ = os.Remove(certificatePath)
		return tls.Certificate{}, fmt.Errorf("store generated listener TLS private key: %w", err)
	}
	return generated, nil
}

func generateCertificate(publicHost string) (tls.Certificate, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("generate listener TLS key: %w", err)
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("generate listener TLS serial: %w", err)
	}
	now := time.Now()
	template := x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: publicHost},
		NotBefore:    now.Add(-5 * time.Minute),
		NotAfter:     now.AddDate(1, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	if ip := net.ParseIP(publicHost); ip != nil {
		template.IPAddresses = []net.IP{ip}
	} else if publicHost != "" {
		template.DNSNames = []string{publicHost}
	}
	der, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("create listener TLS certificate: %w", err)
	}
	privateKey, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("encode listener TLS key: %w", err)
	}
	return tls.X509KeyPair(
		pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privateKey}),
	)
}
