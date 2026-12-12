package auth

import (
	"errors"
	"net/http"

	"github.com/gorilla/sessions"
	"github.com/juanfont/sqlitestore"
	"github.com/rs/zerolog/log"
)

// SessionStore is what the handlers keep sessions in: a gorilla store that can also
// give a session a new ID and end one. github.com/juanfont/sqlitestore is one.
type SessionStore interface {
	sessions.Store

	// Renew saves the session under a new ID. The old one opens nothing from then on.
	Renew(r *http.Request, w http.ResponseWriter, s *sessions.Session) error

	// Delete ends the session in the store and tells the browser to drop its cookie.
	Delete(r *http.Request, w http.ResponseWriter, s *sessions.Session) error
}

// getSession is the request's session. One whose values can't be read any more, as
// after a release that stops registering a stored type, is ended and comes back
// empty: its user logs in again instead of meeting an error until it expires. Without
// a writer it can't be ended, and the error stands.
func getSession(store SessionStore, w http.ResponseWriter, r *http.Request, name string) (*sessions.Session, error) {
	session, err := store.Get(r, name)
	if w == nil || !errors.Is(err, sqlitestore.ErrUndecodable) {
		return session, err
	}

	log.Warn().Err(err).Msg("Ending a session whose values can't be read")
	if err := store.Delete(r, w, session); err != nil {
		return session, err
	}
	return session, nil
}
