package util

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/fips140"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/config/configtls"
	"google.golang.org/grpc/credentials"
)

func TestServerTLSProfiles(t *testing.T) {
	classical, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	require.NoError(t, err)
	dir := t.TempDir()
	settings := &configtls.ServerConfig{
		Config:       configtls.Config{CertFile: filepath.Join(dir, "server.crt"), KeyFile: filepath.Join(dir, "server.key"), ReloadInterval: time.Nanosecond},
		ClientCAFile: filepath.Join(dir, "ca.crt"), ReloadClientCAFile: true,
	}
	ecCert, ecKey := testIdentity(t, classical, 2)
	writePair := func(cert, key []byte) {
		require.NoError(t, os.WriteFile(settings.CertFile, cert, 0600))
		require.NoError(t, os.WriteFile(settings.KeyFile, key, 0600))
	}
	roots := x509.NewCertPool()
	require.True(t, roots.AppendCertsFromPEM(ecCert))
	require.NoError(t, os.WriteFile(settings.ClientCAFile, ecCert, 0600))
	ecIdentity, err := tls.X509KeyPair(ecCert, ecKey)
	require.NoError(t, err)
	client := &tls.Config{RootCAs: roots, ServerName: "scaler.test", Certificates: []tls.Certificate{ecIdentity}, NextProtos: []string{"h2"}}

	writePair(ecCert, ecKey)
	server, err := serverCredentials(t.Context(), settings, "mlkem1024")
	require.NoError(t, err)
	for _, group := range []tls.CurveID{tls.MLKEM1024, tls.SecP384r1MLKEM1024} {
		client.CurvePreferences = []tls.CurveID{group}
		state, err := testHandshake(server, client)
		require.NoError(t, err)
		require.Equal(t, group, state.CurveID)
		require.Equal(t, uint16(tls.VersionTLS13), state.Version)
	}
	client.CurvePreferences = []tls.CurveID{tls.CurveP384}
	_, err = testHandshake(server, client)
	require.Error(t, err)
	client.MaxVersion = tls.VersionTLS12
	_, err = testHandshake(server, client)
	require.Error(t, err)
	server, err = serverCredentials(t.Context(), settings, "compatible")
	require.NoError(t, err)
	_, err = testHandshake(server, client)
	require.NoError(t, err)
	client.MaxVersion = 0

	_, err = serverCredentials(t.Context(), settings, "mldsa87")
	if fips140.Version() == "v1.0.0" {
		require.ErrorContains(t, err, "mldsa87 is unavailable")
		return
	}
	require.Error(t, err)

	// Both identities are trusted. Rejection in the ML-DSA profile exercises
	// the algorithm policy independently of ordinary X.509 verification.
	pq, err := mldsa.GenerateKey(mldsa.MLDSA87())
	require.NoError(t, err)
	pqCert, pqKey := testIdentity(t, pq, 1)
	require.True(t, roots.AppendCertsFromPEM(pqCert))
	require.NoError(t, os.WriteFile(settings.ClientCAFile, append(pqCert, ecCert...), 0600))
	clientCert, err := tls.X509KeyPair(pqCert, pqKey)
	require.NoError(t, err)
	client.Certificates = []tls.Certificate{clientCert}
	writePair(pqCert, pqKey)
	server, err = serverCredentials(t.Context(), settings, "mldsa87")
	require.NoError(t, err)
	state, err := testHandshake(server, client)
	require.NoError(t, err)
	require.Equal(t, tls.CurveP384, state.CurveID)
	require.True(t, isMLDSA87(state.PeerCertificates[0]))
	require.NoError(t, os.WriteFile(settings.ClientCAFile, ecCert, 0600))
	require.Eventually(t, func() bool {
		_, err := testHandshake(server, client)
		return err != nil
	}, 5*time.Second, 20*time.Millisecond, "retired client CA must stop being trusted")
	require.NoError(t, os.WriteFile(settings.ClientCAFile, append(pqCert, ecCert...), 0600))
	require.Eventually(t, func() bool {
		_, err := testHandshake(server, client)
		return err == nil
	}, 5*time.Second, 20*time.Millisecond)
	client.CurvePreferences = []tls.CurveID{tls.X25519, tls.CurveP256, tls.X25519MLKEM768, tls.SecP256r1MLKEM768}
	_, err = testHandshake(server, client)
	require.Error(t, err)
	client.CurvePreferences = []tls.CurveID{tls.CurveP384}
	client.Certificates = []tls.Certificate{ecIdentity}
	_, err = testHandshake(server, client)
	require.Error(t, err)
	client.Certificates = []tls.Certificate{clientCert}
	writePair(ecCert, ecKey)
	_, err = testHandshake(server, client)
	require.Error(t, err, "rotation to a classical server certificate must fail closed")
}

func TestGRPCCredentialsRequireCompleteIdentity(t *testing.T) {
	for _, cfg := range []Config{
		{TLSKedaComm: true},
		{TLSCaFile: "ca.crt"},
		{TLSCertFile: "server.crt"},
		{TLSKeyFile: "server.key"},
	} {
		_, _, err := cfg.GRPCCredentials(t.Context())
		require.ErrorContains(t, err, "both a server certificate file and a key file")
	}
}

func testIdentity(t *testing.T, key crypto.Signer, serial int64) ([]byte, []byte) {
	t.Helper()
	cert := &x509.Certificate{
		Subject: pkix.Name{CommonName: "scaler.test"}, SerialNumber: big.NewInt(serial), DNSNames: []string{"scaler.test"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), BasicConstraintsValid: true, IsCA: true,
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, key.Public(), key)
	require.NoError(t, err)
	priv, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: priv})
}

func testHandshake(server credentials.TransportCredentials, client *tls.Config) (tls.ConnectionState, error) {
	closeSocket := func(socket io.Closer) { _ = socket.Close() }
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return tls.ConnectionState{}, err
	}
	defer closeSocket(listener)
	right, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		return tls.ConnectionState{}, err
	}
	defer closeSocket(right)
	deadline := time.Now().Add(5 * time.Second)
	if err := right.SetDeadline(deadline); err != nil {
		return tls.ConnectionState{}, err
	}
	left, err := listener.Accept()
	if err != nil {
		return tls.ConnectionState{}, err
	}
	if err := left.SetDeadline(deadline); err != nil {
		closeSocket(left)
		return tls.ConnectionState{}, err
	}
	done := make(chan error, 1)
	go func() {
		defer closeSocket(left)
		_, _, err := server.ServerHandshake(left)
		done <- err
	}()
	conn := tls.Client(right, client)
	err = conn.HandshakeContext(context.Background())
	return conn.ConnectionState(), errors.Join(err, <-done)
}
