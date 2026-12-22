package main

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"
)

const (
	sessionsPath        = "/ocpi/emsp/2.2.1/sessions/"
	maxSessionBodyBytes = 1 << 20
)

// SessionReceiver handles the session updates that CPOs push to us.
type SessionReceiver struct {
	store *Store
}

// NewSessionReceiver returns a SessionReceiver that writes to store.
func NewSessionReceiver(store *Store) *SessionReceiver {
	return &SessionReceiver{store: store}
}

// ServeHTTP handles PUT {sessionsPath}{country_code}/{party_id}/{session_id}.
func (s *SessionReceiver) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	cpo := CPOFromContext(r.Context())
	log.Printf("session push: cpo=%q method=%s path=%q headers=%v", cpo.Name, r.Method, r.URL.Path, r.Header)

	if r.Method != http.MethodPut {
		w.Header().Set("Allow", http.MethodPut)
		WriteOCPI(w, http.StatusMethodNotAllowed, OCPIClientError, "method not allowed")
		return
	}

	key, isValid := parseSessionPath(r.URL.Path)
	if !isValid {
		WriteOCPI(w, http.StatusNotFound, OCPIInvalidParameter, "expected {country_code}/{party_id}/{session_id}")
		return
	}

	var session Session
	body := http.MaxBytesReader(w, r.Body, maxSessionBodyBytes)
	if err := json.NewDecoder(body).Decode(&session); err != nil {
		log.Printf("decode session %q: %v", key, err)
		WriteOCPI(w, http.StatusBadRequest, OCPIInvalidParameter, "invalid session JSON")
		return
	}
	if err := session.Validate(); err != nil {
		log.Printf("validate session %q: %v", key, err)
		WriteOCPI(w, http.StatusOK, OCPIInvalidParameter, err.Error())
		return
	}

	// The URL and the body must describe the same session.
	if session.Key() != key {
		log.Printf("session %q does not match its URL %q", session.Key(), key)
		WriteOCPI(w, http.StatusOK, OCPIInvalidParameter, "session does not match URL")
		return
	}

	// PUT replaces the whole session, so sending the same update twice is safe.
	isNew, err := s.store.SaveSession(session)
	if err != nil {
		log.Printf("save session %q: %v", key, err)
	}

	// The cost is final once the session is completed.
	if session.Status == StatusCompleted {
		if err := s.store.AddCost(session.Month(), session.Cost()); err != nil {
			log.Printf("add cost of session %q to %s: %v", key, session.Month(), err)
		}
	}

	httpStatus := http.StatusOK
	if isNew {
		httpStatus = http.StatusCreated
	}
	WriteOCPI(w, httpStatus, OCPISuccess, "")
}

// parseSessionPath reads the session key from the URL path.
func parseSessionPath(path string) (key SessionKey, isValid bool) {
	parts := strings.Split(strings.TrimPrefix(path, sessionsPath), "/")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return SessionKey{}, false
	}
	return NewSessionKey(parts[0], parts[1], parts[2]), true
}
