package apitoken

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

const testPrefix Prefix = "acme_"

func TestGenerateMakesATokenOfTheFormat(t *testing.T) {
	tok := testPrefix.Generate()

	if !strings.HasPrefix(tok.Plaintext, "acme_") {
		t.Errorf("token %q does not start with the prefix", tok.Plaintext)
	}
	if got, want := len(tok.Plaintext), len("acme_")+43+6; got != want {
		t.Errorf("token is %d characters, want %d", got, want)
	}
	sum := sha256.Sum256([]byte(tok.Plaintext))
	if tok.Hash != hex.EncodeToString(sum[:]) {
		t.Error("Hash is not the SHA-256 of the token")
	}
	if tok.Hint != tok.Plaintext[len(tok.Plaintext)-4:] {
		t.Errorf("Hint = %q, want the token's last four characters", tok.Hint)
	}
	if err := testPrefix.Validate(tok.Plaintext); err != nil {
		t.Errorf("a generated token does not validate: %v", err)
	}
}

func TestGenerateNeverRepeats(t *testing.T) {
	seen := map[string]bool{}
	for range 200 {
		tok := testPrefix.Generate()
		if seen[tok.Plaintext] {
			t.Fatalf("token %q was generated twice", tok.Plaintext)
		}
		seen[tok.Plaintext] = true
		if err := testPrefix.Validate(tok.Plaintext); err != nil {
			t.Fatalf("generated token does not validate: %v", err)
		}
	}
}

func TestValidateRejects(t *testing.T) {
	good := testPrefix.Generate().Plaintext

	// The last character is part of the checksum: any other one breaks it.
	flipped := good[:len(good)-1] + "0"
	if good[len(good)-1] == '0' {
		flipped = good[:len(good)-1] + "1"
	}

	tests := []struct {
		name  string
		token string
		want  error
	}{
		{"empty", "", ErrMalformed},
		{"prefix alone", "acme_", ErrMalformed},
		{"another project's prefix", "othr_" + good[len("acme_"):], ErrMalformed},
		{"too short", good[:len(good)-1], ErrMalformed},
		{"too long", good + "0", ErrMalformed},
		{"a character outside base62", good[:10] + "-" + good[11:], ErrMalformed},
		{"a typo", flipped, ErrChecksum},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := testPrefix.Validate(tt.token); !errors.Is(err, tt.want) {
				t.Errorf("Validate(%q) = %v, want %v", tt.token, err, tt.want)
			}
		})
	}
}

func TestEqualHash(t *testing.T) {
	a, b := Hash("acme_one"), Hash("acme_two")
	if !EqualHash(a, a) {
		t.Error("a hash does not equal itself")
	}
	if EqualHash(a, b) {
		t.Error("two tokens' hashes are equal")
	}
}

var testScopes = Scopes{
	{Scope: "profile:read", Description: "Read your profile"},
	{Scope: "items:read", Description: "List your items"},
	{Scope: "items:write", Description: "Change your items"},
}

func TestParseScopes(t *testing.T) {
	got, err := testScopes.Parse([]string{"items:write", "profile:read", "items:write"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []Scope{"items:write", "profile:read"}; len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("Parse = %v, want %v: sorted, each once", got, want)
	}

	if _, err := testScopes.Parse(nil); !errors.Is(err, ErrNoScopes) {
		t.Errorf("Parse(nil) = %v, want ErrNoScopes", err)
	}
	if _, err := testScopes.Parse([]string{"profile:read", "admin"}); !errors.Is(err, ErrUnknownScope) {
		t.Errorf("Parse with an unknown scope = %v, want ErrUnknownScope", err)
	}
}

func TestHasScope(t *testing.T) {
	granted := []Scope{"items:read"}
	if !HasScope(granted, "items:read") {
		t.Error("a granted scope is refused")
	}
	if HasScope(granted, "items:write") {
		t.Error("a scope that was not granted is allowed")
	}
	if !HasScope(granted, "") {
		t.Error("a route that needs no scope is refused")
	}
}
