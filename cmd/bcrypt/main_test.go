package main

import (
	"bytes"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestGenerateAndVerify(t *testing.T) {
	password := "s3cr3t-passw0rd!"
	hash, err := generateHash(password, bcrypt.MinCost)
	if err != nil {
		t.Fatalf("generateHash failed: %v", err)
	}
	if !verifyHash(password, hash) {
		t.Fatalf("expected password to match hash %q", hash)
	}
	if verifyHash("wrong-password", hash) {
		t.Fatalf("expected wrong password not to match hash %q", hash)
	}
}

func TestGenerateTooLong(t *testing.T) {
	tooLong := make([]byte, 73)
	for i := range tooLong {
		tooLong[i] = 'a'
	}
	if _, err := generateHash(string(tooLong), bcrypt.MinCost); err == nil {
		t.Fatal("expected error for password longer than 72 bytes")
	}
}

func TestRunCompletion(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"completion", "bash"}, nil, &stdout, &stderr); code != 0 {
		t.Fatalf("expected exit 0, got %d (stderr: %s)", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "complete -F _bcrypt_completions bcrypt") {
		t.Fatalf("expected bash completion output, got %q", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"completion", "zsh"}, nil, &stdout, &stderr); code == 0 {
		t.Fatal("expected non-zero exit code for unsupported shell")
	}
}
