// Package apitoken is API tokens: making and checking them, the scopes that limit
// them, the bearer check in front of /api/v1, and the endpoints people manage their
// tokens with.
//
// A token is a prefix, 43 base62 characters made from 32 random bytes, and 6 more
// that are the CRC32 of those. The prefix tells a secret scanner whose a leaked token
// is. The checksum turns away typos and garbage without a database lookup.
//
// Only a token's SHA-256 is stored. A fast hash is enough, unlike for a password: a
// token holds 256 random bits, so it can't be guessed back from its hash.
package apitoken

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"hash/crc32"
	"math/big"
	"strings"
)

const (
	randomBytes    = 32
	randomChars    = 43 // ceil(256 / log2(62))
	checksumChars  = 6  // ceil(32 / log2(62))
	hintChars      = 4
	base62Alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
)

var (
	ErrMalformed = errors.New("malformed API token")
	ErrChecksum  = errors.New("API token checksum mismatch")
)

// Prefix is what every token of one project starts with, as in "acme_".
type Prefix string

// Token is a token that was just made. Plaintext is shown to its owner once and then
// forgotten: only Hash and Hint are kept.
type Token struct {
	Plaintext string
	Hash      string
	Hint      string
}

// Generate makes a new random token.
func (p Prefix) Generate() Token {
	buf := make([]byte, randomBytes)
	// crypto/rand.Read never fails: it panics if the system has no randomness.
	rand.Read(buf)

	body := encodeBase62(new(big.Int).SetBytes(buf), randomChars)
	plaintext := string(p) + body + checksum(body)

	return Token{
		Plaintext: plaintext,
		Hash:      Hash(plaintext),
		Hint:      plaintext[len(plaintext)-hintChars:],
	}
}

// Validate checks a token's format and checksum, without the database.
func (p Prefix) Validate(plaintext string) error {
	rest, ok := strings.CutPrefix(plaintext, string(p))
	if !ok || len(rest) != randomChars+checksumChars {
		return ErrMalformed
	}
	for i := range len(rest) {
		if !isBase62(rest[i]) {
			return ErrMalformed
		}
	}
	body, sum := rest[:randomChars], rest[randomChars:]
	if subtle.ConstantTimeCompare([]byte(checksum(body)), []byte(sum)) != 1 {
		return ErrChecksum
	}
	return nil
}

// Hash is the hex SHA-256 of a token: what is stored, and what a token is looked up by.
func Hash(plaintext string) string {
	sum := sha256.Sum256([]byte(plaintext))
	return hex.EncodeToString(sum[:])
}

// EqualHash compares two token hashes in constant time.
func EqualHash(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func checksum(body string) string {
	return encodeBase62(new(big.Int).SetUint64(uint64(crc32.ChecksumIEEE([]byte(body)))), checksumChars)
}

// encodeBase62 encodes n in base62, padded on the left with '0' to width.
func encodeBase62(n *big.Int, width int) string {
	out := make([]byte, width)
	base := big.NewInt(62)
	mod := new(big.Int)
	n = new(big.Int).Set(n)
	for i := width - 1; i >= 0; i-- {
		n.DivMod(n, base, mod)
		out[i] = base62Alphabet[mod.Int64()]
	}
	return string(out)
}

func isBase62(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
}
