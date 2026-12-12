package apitoken

import (
	"errors"
	"fmt"
	"slices"
)

// Scope limits what a token may do. A route under /api/v1 names the one it needs.
type Scope string

// ScopeInfo is a scope and what it allows, in words for the person choosing it.
type ScopeInfo struct {
	Scope       Scope  `json:"scope"`
	Description string `json:"description"`
}

// Scopes are the scopes a project has, in the order they are shown.
type Scopes []ScopeInfo

var (
	ErrNoScopes     = errors.New("at least one scope is required")
	ErrUnknownScope = errors.New("unknown scope")
)

// Has reports whether s is one of the scopes.
func (ss Scopes) Has(s Scope) bool {
	return slices.ContainsFunc(ss, func(info ScopeInfo) bool { return info.Scope == s })
}

// Parse checks the names against the scopes, and returns them sorted, each once.
func (ss Scopes) Parse(names []string) ([]Scope, error) {
	if len(names) == 0 {
		return nil, ErrNoScopes
	}
	out := make([]Scope, 0, len(names))
	for _, name := range names {
		s := Scope(name)
		if !ss.Has(s) {
			return nil, fmt.Errorf("%w: %q", ErrUnknownScope, name)
		}
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	slices.Sort(out)
	return out, nil
}

// HasScope reports whether granted includes required. A route that requires no scope
// takes any token.
func HasScope(granted []Scope, required Scope) bool {
	return required == "" || slices.Contains(granted, required)
}
