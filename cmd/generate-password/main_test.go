package main

import (
	"strings"
	"testing"
)

func TestGenerateRandom(t *testing.T) {
	pw, err := generateRandom(randomOptions{
		length:     20,
		useUpper:   true,
		useNumbers: true,
		useSymbols: true,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(pw) != 20 {
		t.Fatalf("expected length 20, got %d", len(pw))
	}
	if !strings.ContainsAny(pw, lowerChars) {
		t.Errorf("expected lowercase char in %q", pw)
	}
	if !strings.ContainsAny(pw, upperChars) {
		t.Errorf("expected uppercase char in %q", pw)
	}
	if !strings.ContainsAny(pw, digitChars) {
		t.Errorf("expected digit in %q", pw)
	}
	if !strings.ContainsAny(pw, symbolChars) {
		t.Errorf("expected symbol in %q", pw)
	}
}

func TestGenerateRandomNoAmbiguous(t *testing.T) {
	for i := 0; i < 20; i++ {
		pw, err := generateRandom(randomOptions{
			length:      32,
			useUpper:    true,
			useNumbers:  true,
			useSymbols:  false,
			noAmbiguous: true,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if strings.ContainsAny(pw, ambiguousChars) {
			t.Fatalf("found ambiguous character in %q", pw)
		}
	}
}

func TestGenerateMemorable(t *testing.T) {
	pw, err := generateMemorable(memorableOptions{
		words:         4,
		separator:     "-",
		capitalize:    true,
		includeNumber: true,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	parts := strings.Split(pw, "-")
	if len(parts) != 4 {
		t.Fatalf("expected 4 words, got %d in %q", len(parts), pw)
	}
	if !strings.ContainsAny(pw, digitChars) {
		t.Errorf("expected at least one digit in %q", pw)
	}
}

func TestGeneratePIN(t *testing.T) {
	pin, err := generatePIN(6)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(pin) != 6 {
		t.Fatalf("expected length 6, got %d", len(pin))
	}
	for _, r := range pin {
		if r < '0' || r > '9' {
			t.Fatalf("expected digit only, got %q in %q", r, pin)
		}
	}
}

func TestRunCompletion(t *testing.T) {
	if err := run([]string{"completion", "bash"}); err != nil {
		t.Fatalf("unexpected error for completion bash: %v", err)
	}
	if err := run([]string{"completion", "zsh"}); err == nil {
		t.Fatal("expected error for unsupported shell")
	}
}
