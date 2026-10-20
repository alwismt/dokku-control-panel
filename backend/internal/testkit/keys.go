package testkit

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"testing"

	"golang.org/x/crypto/ssh"
)

// PrivateKey generates disposable credentials; tests never depend on a user's SSH files.
func PrivateKey(t testing.TB, format, passphrase string) (string, ssh.PublicKey) {
	t.Helper()
	var key any
	var err error
	switch format {
	case "ed25519":
		_, key, err = ed25519.GenerateKey(rand.Reader)
	case "rsa", "pem-rsa":
		key, err = rsa.GenerateKey(rand.Reader, 2048)
	case "ecdsa":
		key, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	default:
		t.Fatalf("unknown private key format %q", format)
	}
	if err != nil {
		t.Fatal(err)
	}
	var block *pem.Block
	if format == "pem-rsa" {
		der := x509.MarshalPKCS1PrivateKey(key.(*rsa.PrivateKey))
		block = &pem.Block{Type: "RSA PRIVATE KEY", Bytes: der}
		if passphrase != "" {
			// Exercise the legacy encrypted PEM RSA format supported by SSH clients.
			block, err = x509.EncryptPEMBlock(rand.Reader, block.Type, der, []byte(passphrase), x509.PEMCipherAES256)
		}
	} else if passphrase != "" {
		block, err = ssh.MarshalPrivateKeyWithPassphrase(key, "test", []byte(passphrase))
	} else {
		block, err = ssh.MarshalPrivateKey(key, "test")
	}
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(block)), signer.PublicKey()
}
