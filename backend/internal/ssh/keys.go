package ssh

import (
	"errors"

	"golang.org/x/crypto/ssh"
)

const MaxPrivateKeyBytes = 64 * 1024

// ParsePrivateKey validates credentials without exposing key or passphrase data in errors.
// Parse unencrypted keys first so an optional passphrase does not break their use.
func ParsePrivateKey(privateKey, passphrase string) (ssh.Signer, error) {
	if len(privateKey) > MaxPrivateKeyBytes {
		return nil, errors.New("SSH private key is too large (max 64 KiB)")
	}
	signer, err := ssh.ParsePrivateKey([]byte(privateKey))
	if err == nil {
		return signer, nil
	}
	var missing *ssh.PassphraseMissingError
	if !errors.As(err, &missing) {
		return nil, errors.New("SSH private key could not be parsed. Use an OpenSSH or PEM private key")
	}
	if passphrase == "" {
		return nil, errors.New("This SSH private key requires a passphrase")
	}
	signer, err = ssh.ParsePrivateKeyWithPassphrase([]byte(privateKey), []byte(passphrase))
	if err != nil {
		return nil, errors.New("SSH private key could not be unlocked. Check the passphrase and key format")
	}
	return signer, nil
}
