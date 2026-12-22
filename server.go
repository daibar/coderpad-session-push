package main

import (
	"context"
	"encoding/base64"
	"log"
	"net/http"
	"strings"
)

// CPO is a company whose chargers our drivers use.
type CPO struct{ Name, CountryCode, PartyID string }

// Made-up credentials tokens.
const (
	tokenA = "fake-token-cpo-a"
	tokenB = "fake-token-cpo-b"
)

var cposByToken = map[string]CPO{
	tokenA: {Name: "CPO A", CountryCode: "US", PartyID: "CPA"},
	tokenB: {Name: "CPO B", CountryCode: "US", PartyID: "CPB"},
}

type cpoContextKey struct{}

// Authenticate finds the CPO that owns the request's token, or responds 401.
// The header is "Authorization: Token <base64 of the token>".
func Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		encodedToken := strings.TrimPrefix(r.Header.Get("Authorization"), "Token ")
		token, err := base64.StdEncoding.DecodeString(encodedToken)
		cpo, isKnown := cposByToken[string(token)]
		if err != nil || !isKnown {
			WriteOCPI(w, http.StatusUnauthorized, OCPIClientError, "unauthorized")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), cpoContextKey{}, cpo)))
	})
}

// CPOFromContext returns the CPO that Authenticate found.
func CPOFromContext(ctx context.Context) CPO {
	cpo, _ := ctx.Value(cpoContextKey{}).(CPO)
	return cpo
}

// NewServer returns the service's routes.
func NewServer(store *Store) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.Handle(sessionsPath, Authenticate(NewSessionReceiver(store)))
	return mux
}

func main() {
	log.Print("listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", NewServer(NewStore())))
}
