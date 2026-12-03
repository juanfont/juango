package types

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
)

func marshal(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The frontend renders these values as text. An object in their place blanks the page.
func TestNullablesAreValuesOrNull(t *testing.T) {
	id := uuid.MustParse("123e4567-e89b-12d3-a456-426614174000")
	at := time.Date(2026, 11, 14, 9, 30, 0, 0, time.UTC)
	for _, c := range []struct {
		v    any
		want string
	}{
		{NullUUID{}, `null`},
		{NullUUID{UUID: id, Valid: true}, `"123e4567-e89b-12d3-a456-426614174000"`},
		{NewNullString(""), `null`},
		{NewNullString("10.0.0.1"), `"10.0.0.1"`},
		{NullString{}, `null`},
		{NullTime{}, `null`},
		{NewNullTime(at), `"2026-11-14T09:30:00Z"`},
	} {
		if got := marshal(t, c.v); got != c.want {
			t.Errorf("%#v: %s, want %s", c.v, got, c.want)
		}
	}

	u := User{ID: id}
	if got := marshal(t, u); !contains(got, `"deleted_at":null`) {
		t.Errorf("active user: %s", got)
	}
	u.DeletedAt = NewNullTime(at)
	if got := marshal(t, u); !contains(got, `"deleted_at":"2026-11-14T09:30:00Z"`) {
		t.Errorf("deactivated user: %s", got)
	}
	a := NewAuditLog(&NullUUID{UUID: id, Valid: true}, "x", "user", "1").WithIPAddress("10.0.0.1")
	got := marshal(t, a)
	for _, want := range []string{`"actor_user_id":"123e4567-e89b-12d3-a456-426614174000"`, `"ip_address":"10.0.0.1"`, `"user_agent":null`} {
		if !contains(got, want) {
			t.Errorf("audit log %s lacks %s", got, want)
		}
	}
}

func TestNullablesReadBack(t *testing.T) {
	var n struct {
		A NullUUID
		B NullString
		C NullTime
	}
	if err := json.Unmarshal([]byte(`{"A":"123e4567-e89b-12d3-a456-426614174000","B":"x","C":"2026-11-14T09:30:00Z"}`), &n); err != nil {
		t.Fatal(err)
	}
	if !n.A.Valid || !n.B.Valid || n.B.String != "x" || !n.C.Valid || n.C.Time.Hour() != 9 {
		t.Fatalf("%+v", n)
	}
	if err := json.Unmarshal([]byte(`{"A":null,"B":null,"C":null}`), &n); err != nil {
		t.Fatal(err)
	}
	if n.A.Valid || n.B.Valid || n.C.Valid {
		t.Fatalf("%+v", n)
	}
}

func contains(s, sub string) bool { return len(s) >= len(sub) && (s == sub || indexOf(s, sub) >= 0) }

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
