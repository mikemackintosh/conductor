package proxy

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// CA manages certificate generation for MITM interception
type CA struct {
	cert    *x509.Certificate
	key     *rsa.PrivateKey
	certPEM []byte
	keyPEM  []byte

	certPath string
	keyPath  string

	// Cache for generated certificates
	mu    sync.RWMutex
	certs map[string]*tls.Certificate
}

// NewCA creates a new CA, loading from disk or generating new
func NewCA() (*CA, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}

	caDir := filepath.Join(home, ".conductor", "ca")
	if err := os.MkdirAll(caDir, 0700); err != nil {
		return nil, err
	}

	certPath := filepath.Join(caDir, "conductor-ca.crt")
	keyPath := filepath.Join(caDir, "conductor-ca.key")

	ca := &CA{
		certPath: certPath,
		keyPath:  keyPath,
		certs:    make(map[string]*tls.Certificate),
	}

	// Try to load existing CA
	if err := ca.load(); err != nil {
		// Generate new CA
		if err := ca.generate(); err != nil {
			return nil, err
		}
		if err := ca.save(); err != nil {
			return nil, err
		}
	}

	return ca, nil
}

// load loads CA from disk
func (ca *CA) load() error {
	certPEM, err := os.ReadFile(ca.certPath)
	if err != nil {
		return err
	}

	keyPEM, err := os.ReadFile(ca.keyPath)
	if err != nil {
		return err
	}

	block, _ := pem.Decode(certPEM)
	if block == nil {
		return fmt.Errorf("failed to decode certificate PEM")
	}

	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return err
	}

	block, _ = pem.Decode(keyPEM)
	if block == nil {
		return fmt.Errorf("failed to decode key PEM")
	}

	key, err := x509.ParsePKCS1PrivateKey(block.Bytes)
	if err != nil {
		return err
	}

	ca.cert = cert
	ca.key = key
	ca.certPEM = certPEM
	ca.keyPEM = keyPEM

	return nil
}

// generate creates a new CA certificate and key
func (ca *CA) generate() error {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return err
	}

	serialNumber, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return err
	}

	template := &x509.Certificate{
		SerialNumber: serialNumber,
		Subject: pkix.Name{
			Organization: []string{"Conductor"},
			CommonName:   "Conductor CA",
		},
		NotBefore:             time.Now(),
		NotAfter:              time.Now().AddDate(10, 0, 0), // 10 years
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLen:            0,
	}

	certDER, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return err
	}

	cert, err := x509.ParseCertificate(certDER)
	if err != nil {
		return err
	}

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certDER})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})

	ca.cert = cert
	ca.key = key
	ca.certPEM = certPEM
	ca.keyPEM = keyPEM

	return nil
}

// save saves CA to disk
func (ca *CA) save() error {
	if err := os.WriteFile(ca.certPath, ca.certPEM, 0644); err != nil {
		return err
	}
	return os.WriteFile(ca.keyPath, ca.keyPEM, 0600)
}

// GetCertificate returns a certificate for the given hostname
func (ca *CA) GetCertificate(hostname string) (*tls.Certificate, error) {
	ca.mu.RLock()
	if cert, ok := ca.certs[hostname]; ok {
		ca.mu.RUnlock()
		return cert, nil
	}
	ca.mu.RUnlock()

	ca.mu.Lock()
	defer ca.mu.Unlock()

	// Double-check after acquiring write lock
	if cert, ok := ca.certs[hostname]; ok {
		return cert, nil
	}

	// Generate new certificate
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}

	serialNumber, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, err
	}

	template := &x509.Certificate{
		SerialNumber: serialNumber,
		Subject: pkix.Name{
			Organization: []string{"Conductor"},
			CommonName:   hostname,
		},
		NotBefore:   time.Now(),
		NotAfter:    time.Now().AddDate(1, 0, 0), // 1 year
		KeyUsage:    x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:    []string{hostname},
	}

	certDER, err := x509.CreateCertificate(rand.Reader, template, ca.cert, &key.PublicKey, ca.key)
	if err != nil {
		return nil, err
	}

	cert := &tls.Certificate{
		Certificate: [][]byte{certDER},
		PrivateKey:  key,
	}

	ca.certs[hostname] = cert
	return cert, nil
}

// CertPath returns the path to the CA certificate
func (ca *CA) CertPath() string {
	return ca.certPath
}

// CertPEM returns the CA certificate in PEM format
func (ca *CA) CertPEM() []byte {
	return ca.certPEM
}
