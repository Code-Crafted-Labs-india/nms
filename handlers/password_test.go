package handlers

import (
	"strings"
	"testing"
)

func TestPasswordHashingAndVerification(t *testing.T) {
	password := "correct horse battery staple"
	encoded, err := hashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(encoded, password) {
		t.Fatal("encoded password contains the plaintext password")
	}
	if ok, err := verifyPassword(encoded, password); err != nil || !ok {
		t.Fatalf("valid password was rejected: ok=%v err=%v", ok, err)
	}
	if ok, err := verifyPassword(encoded, "incorrect password"); err != nil || ok {
		t.Fatalf("incorrect password result: ok=%v err=%v", ok, err)
	}
}

func TestPasswordLengthValidation(t *testing.T) {
	if err := validatePassword(strings.Repeat("x", passwordMinBytes-1)); err == nil {
		t.Fatal("expected too-short password to be rejected")
	}
	if err := validatePassword(strings.Repeat("x", passwordMaxBytes+1)); err == nil {
		t.Fatal("expected too-long password to be rejected")
	}
}
