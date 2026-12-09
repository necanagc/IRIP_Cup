package security

import "backend-go/internal/domain"

type ArgonHasher struct {
	memory      uint32
	iterations  uint32
	parallelism uint8
	saltLength  uint32
	keyLength   uint32
}

var _ domain.PasswordHasher = (*ArgonHasher)(nil)

func NewArgonHasher(memory, iterations uint32, parallelism uint8, saltLength, keyLength uint32) *ArgonHasher {
	return &ArgonHasher{
		memory:      memory,
		iterations:  iterations,
		parallelism: parallelism,
		saltLength:  saltLength,
		keyLength:   keyLength,
	}
}

func (h *ArgonHasher) Hash(password string) (string, error) {
	return "", nil
}

func (h *ArgonHasher) Verify(password, encodedHash string) (bool, error) {
	return false, nil
}
