package handlers

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	passwordMinBytes = 12
	passwordMaxBytes = 128
	argonMemory      = 64 * 1024
	argonIterations  = 3
	argonThreads     = 2
	argonKeyLength   = 32
	argonSaltLength  = 16
)

func validatePassword(password string) error {
	if len(password) < passwordMinBytes || len(password) > passwordMaxBytes {
		return fmt.Errorf("password must be between %d and %d bytes", passwordMinBytes, passwordMaxBytes)
	}
	return nil
}

func hashPassword(password string) (string, error) {
	if err := validatePassword(password); err != nil {
		return "", err
	}
	salt := make([]byte, argonSaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate password salt: %w", err)
	}
	hash := argon2.IDKey([]byte(password), salt, argonIterations, argonMemory, argonThreads, argonKeyLength)
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s",
		argonMemory,
		argonIterations,
		argonThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(hash),
	), nil
}

func verifyPassword(encoded, password string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != "v=19" {
		return false, errors.New("stored password hash has an unsupported format")
	}
	var memory, iterations, threads uint32
	for _, field := range strings.Split(parts[3], ",") {
		key, value, ok := strings.Cut(field, "=")
		if !ok {
			return false, errors.New("stored password hash has invalid parameters")
		}
		parsed, err := strconv.ParseUint(value, 10, 32)
		if err != nil {
			return false, errors.New("stored password hash has invalid parameters")
		}
		switch key {
		case "m":
			memory = uint32(parsed)
		case "t":
			iterations = uint32(parsed)
		case "p":
			threads = uint32(parsed)
		default:
			return false, errors.New("stored password hash has unknown parameters")
		}
	}
	if memory != argonMemory || iterations != argonIterations || threads != argonThreads {
		return false, errors.New("stored password hash parameters do not match the supported profile")
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) != argonSaltLength {
		return false, errors.New("stored password hash has an invalid salt")
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(expected) != argonKeyLength {
		return false, errors.New("stored password hash has an invalid digest")
	}
	actual := argon2.IDKey([]byte(password), salt, iterations, memory, uint8(threads), uint32(len(expected)))
	return subtle.ConstantTimeCompare(actual, expected) == 1, nil
}
