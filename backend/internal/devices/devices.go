// Package devices holds the wearables (and the simulator) that send readings.
package devices

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"
)

var (
	ErrNotFound        = errors.New("device not found")
	ErrPatientNotFound = errors.New("patient not found")
)

type Device struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	PatientID  *string    `json:"patient_id"`
	LastSeenAt *time.Time `json:"last_seen_at"`
	Active     bool       `json:"active"`
	CreatedAt  time.Time  `json:"created_at"`
}

// AuthInfo is what the ingest endpoint needs after it checks a device token.
type AuthInfo struct {
	DeviceID      string
	Active        bool    // is the device switched on in our system
	PatientID     *string // nil = not assigned to anyone
	PatientActive bool    // false if the patient was discharged
}

type Update struct {
	Name   *string
	Active *bool
}

type Store interface {
	Create(ctx context.Context, name, tokenHash string, patientID *string) (Device, error)
	List(ctx context.Context) ([]Device, error)
	Get(ctx context.Context, id string) (Device, error)
	Update(ctx context.Context, id string, u Update) (Device, error)
	// Assign sets or clears the patient. nil clears.
	Assign(ctx context.Context, id string, patientID *string) (Device, error)
	// Authenticate looks up a device by the SHA-256 hash of its token.
	Authenticate(ctx context.Context, tokenHash string) (AuthInfo, error)
	Touch(ctx context.Context, id string) error
}

const tokenPrefix = "vw_"

// NewToken makes a secret device token: "vw_" plus 32 random bytes in hex.
// It is shown once, when the device is registered. We only keep its hash.
func NewToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return tokenPrefix + hex.EncodeToString(b), nil
}

// HashToken is what we store in the database. Tokens are long and random, so a
// plain SHA-256 is enough (no slow hash needed, unlike passwords).
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
