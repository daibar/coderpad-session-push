package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDecimal_IsExact(t *testing.T) {
	for text, want := range map[string]Decimal{"12.5": 125000, "0.0001": 1, "7": 70000, "-0.5": -5000} {
		var got Decimal
		if err := json.Unmarshal([]byte(text), &got); err != nil || got != want {
			t.Errorf("%s: got %d, %v, want %d", text, got, err, want)
		}
	}
	for _, text := range []string{"1.23456", "1e3", `"5"`} {
		var got Decimal
		if err := json.Unmarshal([]byte(text), &got); err == nil {
			t.Errorf("%s: got %d, want an error", text, got)
		}
	}
}

func TestDateTime_AcceptsBothOCPIForms(t *testing.T) {
	for _, text := range []string{`"2026-11-30T21:00:00Z"`, `"2026-11-30T21:00:00"`} {
		var got DateTime
		if err := json.Unmarshal([]byte(text), &got); err != nil || got.Hour() != 21 {
			t.Errorf("%s: got %v, %v", text, got, err)
		}
	}
}

func TestInTx_KeepsNothingOnError(t *testing.T) {
	store := NewStore()
	wantErr := errors.New("stop")

	err := store.InTx(func(tx *Store) error {
		if err := tx.AddCost("2026-11", 100); err != nil {
			return err
		}
		return wantErr
	})

	if !errors.Is(err, wantErr) || store.Report("2026-11") != (MonthReport{}) {
		t.Fatalf("got error %v, report %+v", err, store.Report("2026-11"))
	}
}

func TestAuthenticate(t *testing.T) {
	var gotNetwork Network
	handler := Authenticate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotNetwork = NetworkFromContext(r.Context())
	}))
	for token, wantStatus := range map[string]int{tokenB: http.StatusOK, "unknown": http.StatusUnauthorized} {
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request.Header.Set("Authorization", "Token "+base64.StdEncoding.EncodeToString([]byte(token)))
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != wantStatus {
			t.Errorf("%s: got HTTP %d, want %d", token, response.Code, wantStatus)
		}
	}
	if gotNetwork.PartyID != "NWB" {
		t.Errorf("got network %+v, want NWB", gotNetwork)
	}
}
