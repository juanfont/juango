package types

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// The nullable column types below read and write like their database/sql
// counterparts. In JSON each is its value or null, never an object with Valid in it,
// which the frontend would try to render.

var jsonNull = []byte("null")

// NullString is a string column that may be NULL.
type NullString struct {
	sql.NullString
}

// NewNullString returns s, or NULL when s is empty.
func NewNullString(s string) NullString {
	return NullString{sql.NullString{String: s, Valid: s != ""}}
}

func (n NullString) MarshalJSON() ([]byte, error) {
	if !n.Valid {
		return jsonNull, nil
	}
	return json.Marshal(n.String)
}

func (n *NullString) UnmarshalJSON(b []byte) error {
	if bytes.Equal(b, jsonNull) {
		*n = NullString{}
		return nil
	}
	n.Valid = true
	return json.Unmarshal(b, &n.String)
}

// NullTime is a time column that may be NULL. In JSON it is an RFC 3339 string.
type NullTime struct {
	sql.NullTime
}

// NewNullTime returns t as a set value.
func NewNullTime(t time.Time) NullTime {
	return NullTime{sql.NullTime{Time: t, Valid: true}}
}

func (n NullTime) MarshalJSON() ([]byte, error) {
	if !n.Valid {
		return jsonNull, nil
	}
	return json.Marshal(n.Time)
}

func (n *NullTime) UnmarshalJSON(b []byte) error {
	if bytes.Equal(b, jsonNull) {
		*n = NullTime{}
		return nil
	}
	n.Valid = true
	return json.Unmarshal(b, &n.Time)
}

func (n NullUUID) MarshalJSON() ([]byte, error) {
	if !n.Valid {
		return jsonNull, nil
	}
	return json.Marshal(n.UUID.String())
}

func (n *NullUUID) UnmarshalJSON(b []byte) error {
	if bytes.Equal(b, jsonNull) {
		*n = NullUUID{}
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	id, err := uuid.Parse(s)
	if err != nil {
		return err
	}
	*n = NullUUID{UUID: id, Valid: true}
	return nil
}
