package apitoken

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
	"golang.org/x/time/rate"

	"github.com/juanfont/juango/auth"
	"github.com/juanfont/juango/clientip"
	"github.com/juanfont/juango/types"
)

const (
	// Each token may make 60 requests a minute, in bursts of 20.
	rateLimit = rate.Limit(1)
	rateBurst = 20

	// A token's last use is written at most this often.
	touchInterval = time.Minute

	// What is kept in memory of a token unused this long is dropped.
	forgetAfter = 10 * time.Minute
)

var (
	// ErrNotFound is the store's answer for a token that isn't there.
	ErrNotFound = errors.New("api token not found")

	// ErrAlreadyRevoked is the store's answer to revoking a token twice.
	ErrAlreadyRevoked = errors.New("api token already revoked")
)

// Store is what the bearer check needs from the database.
type Store interface {
	GetAPITokenByHash(ctx context.Context, hash string) (*types.APIToken, error)
	GetUserByID(ctx context.Context, id uuid.UUID) (*types.User, error)
	TouchAPIToken(ctx context.Context, id uuid.UUID, at time.Time, ip string) error
}

// Auth lets requests with a valid API token into the routes under /api/v1.
type Auth struct {
	prefix Prefix
	realm  string
	store  Store
	state  *state
}

// NewAuth returns the bearer check for tokens that start with prefix. realm names the
// application in the WWW-Authenticate challenges.
func NewAuth(prefix Prefix, realm string, store Store) *Auth {
	return &Auth{prefix: prefix, realm: realm, store: store, state: newState()}
}

type tokenContextKey struct{}

// TokenFromContext is the token a request came with, nil outside /api/v1.
func TokenFromContext(ctx context.Context) *types.APIToken {
	tok, _ := ctx.Value(tokenContextKey{}).(*types.APIToken)
	return tok
}

// WriteError writes the JSON body every failure under /api/v1 has: a message for
// people and a code for programs.
func WriteError(w http.ResponseWriter, status int, code, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(struct {
		Error string `json:"error"`
		Code  string `json:"code"`
	}{msg, code})
}

// Require lets a request through to next when it comes with a usable token that has
// the scope; an empty scope takes any usable token. next finds the token's owner
// where a session's user would be, with auth.GetUserFromContext.
//
// The session cookie is never read. A request under /api/v1 so never acts in admin
// mode, and another site can't forge one from a signed-in browser.
func (a *Auth) Require(scope Scope, next http.HandlerFunc) http.HandlerFunc {
	challenge := func(params string) string {
		c := fmt.Sprintf("Bearer realm=%q", a.realm)
		if params != "" {
			c += ", " + params
		}
		return c
	}

	return func(w http.ResponseWriter, r *http.Request) {
		unauthorized := func(msg string) {
			w.Header().Set("WWW-Authenticate", challenge(`error="invalid_token"`))
			WriteError(w, http.StatusUnauthorized, "invalid_token", msg)
		}

		plaintext, present := bearerToken(r)
		if !present {
			w.Header().Set("WWW-Authenticate", challenge(""))
			WriteError(w, http.StatusUnauthorized, "missing_token", "Authorization: Bearer <token> header required")
			return
		}
		if err := a.prefix.Validate(plaintext); err != nil {
			unauthorized("Invalid API token")
			return
		}

		ctx := r.Context()
		hash := Hash(plaintext)
		tok, err := a.store.GetAPITokenByHash(ctx, hash)
		if err != nil || !EqualHash(tok.TokenHash, hash) {
			unauthorized("Invalid API token")
			return
		}
		if tok.RevokedAt.Valid {
			unauthorized("API token has been revoked")
			return
		}
		if !tok.IsUsable(time.Now()) {
			unauthorized("API token has expired")
			return
		}

		user, err := a.store.GetUserByID(ctx, tok.UserID)
		if err != nil || !user.IsActive() {
			unauthorized("API token owner is no longer active")
			return
		}

		granted := make([]Scope, len(tok.Scopes))
		for i, s := range tok.Scopes {
			granted[i] = Scope(s)
		}
		if !HasScope(granted, scope) {
			w.Header().Set("WWW-Authenticate", challenge(fmt.Sprintf(`error="insufficient_scope", scope=%q`, string(scope))))
			WriteError(w, http.StatusForbidden, "insufficient_scope", fmt.Sprintf("This endpoint requires the %q scope", scope))
			return
		}

		if ok, wait := a.state.allow(tok.ID); !ok {
			w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
			WriteError(w, http.StatusTooManyRequests, "rate_limited", "Rate limit exceeded")
			return
		}

		if touch, at := a.state.shouldTouch(tok.ID); touch {
			if err := a.store.TouchAPIToken(ctx, tok.ID, at, clientip.FromRequest(r)); err != nil {
				log.Warn().Err(err).Str("token_id", tok.ID.String()).Msg("Failed to record API token use")
			}
		}

		ctx = context.WithValue(ctx, auth.ContextKeyUser, user)
		ctx = context.WithValue(ctx, tokenContextKey{}, tok)
		ctx = types.WithAPITokenID(ctx, tok.ID)
		next.ServeHTTP(w, r.WithContext(ctx))
	}
}

// bearerToken is the token in an "Authorization: Bearer <token>" header, and whether
// there is an Authorization header at all. Another scheme's header gives an empty token.
func bearerToken(r *http.Request) (string, bool) {
	h := r.Header.Get("Authorization")
	if h == "" {
		return "", false
	}
	scheme, token, ok := strings.Cut(h, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", true
	}
	return token, true
}

// state is what the check remembers between requests: each token's rate limiter, and
// when its last use was last written.
type state struct {
	mu       sync.Mutex
	limiters map[uuid.UUID]*rate.Limiter
	touched  map[uuid.UUID]time.Time
	swept    time.Time
	now      func() time.Time
}

func newState() *state {
	return &state{
		limiters: make(map[uuid.UUID]*rate.Limiter),
		touched:  make(map[uuid.UUID]time.Time),
		now:      time.Now,
	}
}

// allow reports whether the token may make another request, and if not, how long to
// wait.
func (s *state) allow(id uuid.UUID) (bool, time.Duration) {
	s.mu.Lock()
	l, ok := s.limiters[id]
	if !ok {
		l = rate.NewLimiter(rateLimit, rateBurst)
		s.limiters[id] = l
	}
	s.mu.Unlock()

	res := l.Reserve()
	if !res.OK() {
		return false, time.Minute
	}
	if d := res.Delay(); d > 0 {
		res.Cancel()
		return false, d
	}
	return true, 0
}

// shouldTouch reports whether the token's last use should be written now, and if so
// records that it was.
func (s *state) shouldTouch(id uuid.UUID) (bool, time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	if last, ok := s.touched[id]; ok && now.Sub(last) < touchInterval {
		return false, now
	}

	// Tokens that stopped coming are forgotten, so the maps don't grow with every
	// token there ever was. A limiter idle this long is full again, so a new one is
	// the same.
	if now.Sub(s.swept) > forgetAfter {
		for id, last := range s.touched {
			if now.Sub(last) > forgetAfter {
				delete(s.touched, id)
				delete(s.limiters, id)
			}
		}
		s.swept = now
	}

	s.touched[id] = now
	return true, now
}
