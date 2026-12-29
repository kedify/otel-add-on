package util

import (
	"context"
	"crypto/fips140"
	"crypto/mldsa"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"

	"go.opentelemetry.io/collector/config/configtls"
	"google.golang.org/grpc/credentials"
)

// GRPCCredentials loads both identities before the scaler starts any listeners.
func (cfg *Config) GRPCCredentials(ctx context.Context) (otlp, keda credentials.TransportCredentials, err error) {
	load := func(certFile, keyFile, clientCA string) (credentials.TransportCredentials, error) {
		settings := &configtls.ServerConfig{
			Config:             configtls.Config{CertFile: certFile, KeyFile: keyFile, ReloadInterval: cfg.CertReloadInterval},
			ClientCAFile:       clientCA,
			ReloadClientCAFile: clientCA != "",
		}
		return serverCredentials(ctx, settings, cfg.TLSProfile)
	}
	if cfg.TLSCertFile != "" || cfg.TLSKeyFile != "" || cfg.TLSCaFile != "" {
		otlp, err = load(cfg.TLSCertFile, cfg.TLSKeyFile, cfg.TLSCaFile)
		if err != nil {
			return nil, nil, fmt.Errorf("OTLP listener: %w", err)
		}
	}
	if cfg.TLSKedaComm {
		keda, err = load(cfg.TLSKedaCertFile, cfg.TLSKedaKeyFile, "")
		if err != nil {
			return nil, nil, fmt.Errorf("KEDA listener: %w", err)
		}
	}
	return otlp, keda, nil
}

func serverCredentials(ctx context.Context, settings *configtls.ServerConfig, profile string) (credentials.TransportCredentials, error) {
	if settings.CertFile == "" || settings.KeyFile == "" {
		return nil, errors.New("TLS requires both a server certificate file and a key file")
	}
	if profile == "mldsa87" && fips140.Version() == "v1.0.0" {
		return nil, errors.New("mldsa87 is unavailable with Go Cryptographic Module v1.0.0")
	}
	cfg, err := settings.LoadTLSConfig(ctx)
	if err != nil {
		return nil, err
	}
	switch profile {
	case "compatible":
		return credentials.NewTLS(cfg), nil
	case "mlkem1024":
		cfg.CurvePreferences = []tls.CurveID{tls.MLKEM1024, tls.SecP384r1MLKEM1024}
	case "mldsa87":
		cfg.CurvePreferences = []tls.CurveID{tls.MLKEM1024, tls.SecP384r1MLKEM1024, tls.CurveP384}
		load := cfg.GetCertificate
		cfg.GetCertificate = func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
			cert, err := load(hello)
			if err != nil {
				return nil, err
			}
			for _, der := range cert.Certificate {
				c, err := x509.ParseCertificate(der)
				if err != nil {
					return nil, err
				}
				if !isMLDSA87(c) {
					return nil, errors.New("mldsa87 requires an ML-DSA-87 server key and certificate chain")
				}
			}
			return cert, nil
		}
		if _, err := cfg.GetCertificate(nil); err != nil {
			return nil, err
		}
		if settings.ClientCAFile != "" {
			cfg.VerifyConnection = verifyMLDSA87Client
		}
	default:
		return nil, fmt.Errorf("unknown TLS profile %q (expected mlkem1024, mldsa87 or compatible)", profile)
	}
	cfg.MinVersion = tls.VersionTLS13
	// configtls v1.38.0 rebuilds the config inside its CA watcher callback,
	// dropping group restrictions and verification hooks (OTel issue 16273).
	if reload := cfg.GetConfigForClient; reload != nil {
		cfg.GetConfigForClient = func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
			current, err := reload(hello)
			if err != nil {
				return nil, err
			}
			next := cfg.Clone()
			next.ClientCAs = current.ClientCAs
			next.GetConfigForClient = nil
			return next, nil
		}
	}
	return credentials.NewTLS(cfg), nil
}

func isMLDSA87(cert *x509.Certificate) bool {
	pub, ok := cert.PublicKey.(*mldsa.PublicKey)
	return ok && pub.Parameters() == mldsa.MLDSA87() && cert.SignatureAlgorithm == x509.MLDSA87
}

func verifyMLDSA87Client(state tls.ConnectionState) error {
	for _, chain := range state.VerifiedChains {
		valid := true
		for _, cert := range chain {
			if !isMLDSA87(cert) {
				valid = false
				break
			}
		}
		if valid {
			return nil
		}
	}
	return errors.New("mldsa87 requires an ML-DSA-87 client certificate chain")
}
