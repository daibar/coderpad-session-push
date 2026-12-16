package main

import (
	"context"
	"encoding/base64"
	"log"
	"net/http"
	"strings"
)

// Network is a company whose chargers our drivers use.
type Network struct{ Name, CountryCode, PartyID string }

// Made-up credentials tokens.
const (
	tokenA = "fake-token-network-a"
	tokenB = "fake-token-network-b"
)

var networksByToken = map[string]Network{
	tokenA: {Name: "Network A", CountryCode: "US", PartyID: "NWA"},
	tokenB: {Name: "Network B", CountryCode: "US", PartyID: "NWB"},
}

type networkContextKey struct{}

// Authenticate finds the network that owns the request's token, or responds 401.
// The header is "Authorization: Token <base64 of the token>".
func Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		encodedToken := strings.TrimPrefix(r.Header.Get("Authorization"), "Token ")
		token, err := base64.StdEncoding.DecodeString(encodedToken)
		network, isKnown := networksByToken[string(token)]
		if err != nil || !isKnown {
			WriteOCPI(w, http.StatusUnauthorized, OCPIClientError, "unauthorized")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), networkContextKey{}, network)))
	})
}

// NetworkFromContext returns the network that Authenticate found.
func NetworkFromContext(ctx context.Context) Network {
	network, _ := ctx.Value(networkContextKey{}).(Network)
	return network
}

// NewServer returns the service's routes.
func NewServer(store *Store) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	return mux
}

func main() {
	log.Print("listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", NewServer(NewStore())))
}
