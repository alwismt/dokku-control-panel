package security

import "testing"

func TestEncryptDecryptSecret(t *testing.T) {
	secret := "0123456789abcdef0123456789abcdef"
	payload, err := EncryptSecret("hello", secret)
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecryptSecret(payload, secret)
	if err != nil {
		t.Fatal(err)
	}
	if got != "hello" {
		t.Fatalf("got %q", got)
	}
	if _, err := DecryptSecret(payload, "differentdifferentdifferentdifferent"); err == nil {
		t.Fatal("expected wrong key error")
	}
}
