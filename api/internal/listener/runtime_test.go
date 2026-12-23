package listener

import (
	"bytes"
	"testing"
)

func TestAutomaticCertificateIsStableAcrossRuntimeRestarts(t *testing.T) {
	config := Config{
		ID:         "listener-certificate-test",
		PublicHost: "localhost",
		TLSMode:    "automatic",
	}
	directory := t.TempDir()
	first, err := loadCertificate(config, directory)
	if err != nil {
		t.Fatal(err)
	}
	restarted, err := loadCertificate(config, directory)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Certificate) == 0 || len(restarted.Certificate) == 0 ||
		!bytes.Equal(first.Certificate[0], restarted.Certificate[0]) {
		t.Fatal("automatic listener certificate changed across restart")
	}
}
