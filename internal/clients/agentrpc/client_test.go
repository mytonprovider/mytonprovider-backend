package agentrpc

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"

	providerchecksv1 "github.com/mytonprovider/mytonprovider-agent/contracts/gen/go/providerchecks/v1"
)

type fakeAgent struct {
	providerchecksv1.UnimplementedProviderChecksServiceServer

	accepted chan struct{}
}

func (a *fakeAgent) RunStorageRates(ctx context.Context, _ *providerchecksv1.RunStorageRatesRequest) (*providerchecksv1.RunStorageRatesResponse, error) {
	if a.accepted == nil {
		return &providerchecksv1.RunStorageRatesResponse{}, nil
	}
	close(a.accepted)
	<-ctx.Done()
	return nil, ctx.Err()
}

// silentProxy forwards bytes until frozen, then drops them and keeps both sides open: no reply and no reset reach the client.
type silentProxy struct {
	lis     net.Listener
	backend string
	frozen  atomic.Bool

	mu    sync.Mutex
	conns []net.Conn
}

func TestRunStorageRatesAllSilentAgent(t *testing.T) {
	t.Parallel()

	cert, caFile := newTestCert(t)
	healthy := startFakeAgent(t, cert, &fakeAgent{})
	silent := &fakeAgent{accepted: make(chan struct{})}
	proxy := startSilentProxy(t, startFakeAgent(t, cert, silent))
	silentEndpoint := proxy.lis.Addr().String()
	go func() {
		select {
		case <-silent.accepted:
			proxy.frozen.Store(true)
		case <-t.Context().Done():
		}
	}()

	client, err := New(Config{
		Endpoints:      []string{healthy, silentEndpoint},
		AuthToken:      "test-token",
		CACertFile:     caFile,
		RequestTimeout: 3 * time.Minute,
	}, nil)
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })

	results, errs := client.RunStorageRatesAll(context.Background(), &providerchecksv1.RunStorageRatesRequest{})

	if len(results) != 1 || results[0].Endpoint != healthy {
		t.Fatalf("expected one result from %s, got %#v", healthy, results)
	}
	if len(errs) != 1 || errs[0].Endpoint != silentEndpoint {
		t.Fatalf("expected one error from %s, got %#v", silentEndpoint, errs)
	}
	// Without keepalive the call waits for RequestTimeout and ends with DeadlineExceeded.
	if code := status.Code(errs[0].Err); code != codes.Unavailable {
		t.Fatalf("expected %v from silent agent, got %v: %v", codes.Unavailable, code, errs[0].Err)
	}
}

func newTestCert(t *testing.T) (tls.Certificate, string) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("failed to generate key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "agent"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IPAddresses:           []net.IP{net.IPv4(127, 0, 0, 1)},
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IsCA:                  true,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("failed to create certificate: %v", err)
	}

	caFile := filepath.Join(t.TempDir(), "ca.crt")
	if err := os.WriteFile(caFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatalf("failed to write CA cert: %v", err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, caFile
}

func startFakeAgent(t *testing.T, cert tls.Certificate, agent *fakeAgent) string {
	t.Helper()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}
	server := grpc.NewServer(grpc.Creds(credentials.NewServerTLSFromCert(&cert)))
	providerchecksv1.RegisterProviderChecksServiceServer(server, agent)
	go func() { _ = server.Serve(lis) }()
	t.Cleanup(server.Stop)
	return lis.Addr().String()
}

func startSilentProxy(t *testing.T, backend string) *silentProxy {
	t.Helper()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}
	p := &silentProxy{lis: lis, backend: backend}
	go p.serve()
	t.Cleanup(p.close)
	return p
}

func (p *silentProxy) serve() {
	for {
		client, err := p.lis.Accept()
		if err != nil {
			return
		}
		server, err := net.Dial("tcp", p.backend)
		if err != nil {
			_ = client.Close()
			continue
		}
		p.mu.Lock()
		p.conns = append(p.conns, client, server)
		p.mu.Unlock()
		go p.pipe(server, client)
		go p.pipe(client, server)
	}
}

func (p *silentProxy) pipe(dst, src net.Conn) {
	buf := make([]byte, 32*1024)
	for {
		n, err := src.Read(buf)
		if n > 0 && !p.frozen.Load() {
			if _, werr := dst.Write(buf[:n]); werr != nil {
				return
			}
		}
		if err != nil {
			return
		}
	}
}

func (p *silentProxy) close() {
	_ = p.lis.Close()
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, c := range p.conns {
		_ = c.Close()
	}
}
