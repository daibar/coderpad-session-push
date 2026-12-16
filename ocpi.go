package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// SessionStatus is the OCPI SessionStatus enum.
type SessionStatus string

// All values of SessionStatus.
const (
	StatusActive      SessionStatus = "ACTIVE"
	StatusCompleted   SessionStatus = "COMPLETED"
	StatusInvalid     SessionStatus = "INVALID"
	StatusPending     SessionStatus = "PENDING"
	StatusReservation SessionStatus = "RESERVATION"
)

// Session is one charging session as the network describes it: a subset of the OCPI Session object.
type Session struct {
	CountryCode   string        `json:"country_code"`
	PartyID       string        `json:"party_id"`
	ID            string        `json:"id"`
	StartDateTime DateTime      `json:"start_date_time"`
	KWh           *Decimal      `json:"kwh"`
	Currency      string        `json:"currency"`
	TotalCost     *Price        `json:"total_cost"`
	Status        SessionStatus `json:"status"`
	LastUpdated   DateTime      `json:"last_updated"`
}

// Price is the OCPI Price class. We are billed without VAT.
type Price struct {
	ExclVAT *Decimal `json:"excl_vat"`
}

// Validate checks the fields we use. Our contracts also require USD, and a total_cost once COMPLETED.
func (s Session) Validate() error {
	switch s.Status {
	case StatusActive, StatusCompleted, StatusInvalid, StatusPending, StatusReservation:
	default:
		return fmt.Errorf("unknown status %q", s.Status)
	}
	switch {
	case len(s.CountryCode) != 2 || len(s.PartyID) != 3:
		return errors.New("invalid country_code or party_id")
	case s.ID == "" || len(s.ID) > 36:
		return errors.New("invalid id")
	case s.StartDateTime.IsZero() || s.LastUpdated.IsZero():
		return errors.New("missing start_date_time or last_updated")
	case s.KWh == nil || *s.KWh < 0:
		return errors.New("missing or negative kwh")
	case s.Currency != "USD":
		return errors.New("currency must be USD")
	case s.TotalCost != nil && (s.TotalCost.ExclVAT == nil || *s.TotalCost.ExclVAT < 0):
		return errors.New("missing or negative total_cost.excl_vat")
	case s.TotalCost == nil && s.Status == StatusCompleted:
		return errors.New("total_cost is required when COMPLETED")
	}
	return nil
}

// Key returns the session's unique key.
func (s Session) Key() SessionKey { return NewSessionKey(s.CountryCode, s.PartyID, s.ID) }

// Month returns the month the session started in, such as "2026-11".
func (s Session) Month() string { return s.StartDateTime.Format("2006-01") }

// Cost returns the session's total cost, or 0 if the network has not sent one.
func (s Session) Cost() Decimal {
	if s.TotalCost == nil {
		return 0
	}
	return *s.TotalCost.ExclVAT
}

// SessionKey identifies a session across all networks.
type SessionKey struct{ CountryCode, PartyID, ID string }

// NewSessionKey builds a key. OCPI IDs are case-insensitive, so it upper-cases them.
func NewSessionKey(countryCode, partyID, sessionID string) SessionKey {
	return SessionKey{strings.ToUpper(countryCode), strings.ToUpper(partyID), strings.ToUpper(sessionID)}
}

// Decimal is an exact number with four decimal places: 12.5 is stored as 125000.
type Decimal int64

// UnmarshalJSON reads a plain JSON number without going through a float.
func (d *Decimal) UnmarshalJSON(raw []byte) error {
	whole, fraction, _ := strings.Cut(string(raw), ".")
	if len(fraction) > 4 {
		return fmt.Errorf("number %s has more than 4 decimals", raw)
	}
	value, err := strconv.ParseInt(whole+(fraction + "0000")[:4], 10, 64)
	if err != nil {
		return fmt.Errorf("invalid number %s", raw)
	}
	*d = Decimal(value)
	return nil
}

func (d Decimal) String() string {
	sign := ""
	if d < 0 {
		sign, d = "-", -d
	}
	return fmt.Sprintf("%s%d.%04d", sign, d/10000, d%10000)
}

// DateTime is an OCPI timestamp: always UTC, and the trailing "Z" is optional.
type DateTime struct{ time.Time }

// UnmarshalJSON accepts both OCPI timestamp forms.
func (d *DateTime) UnmarshalJSON(raw []byte) error {
	text := strings.TrimSuffix(strings.Trim(string(raw), `"`), "Z")
	parsed, err := time.Parse("2006-01-02T15:04:05", text)
	if err != nil {
		return fmt.Errorf("invalid timestamp %s", raw)
	}
	d.Time = parsed
	return nil
}

// OCPI status codes: 1xxx is success, 2xxx a client error, 3xxx a server error.
const (
	OCPISuccess          = 1000
	OCPIClientError      = 2000
	OCPIInvalidParameter = 2001
	OCPIServerError      = 3000
)

// OCPIResponse is the envelope around every OCPI response.
type OCPIResponse struct {
	StatusCode    int    `json:"status_code"`
	StatusMessage string `json:"status_message,omitempty"`
	Timestamp     string `json:"timestamp"`
}

// WriteOCPI sends a response. Once a request is authenticated and its JSON is readable, OCPI
// reports problems in status_code, not in the HTTP status.
func WriteOCPI(w http.ResponseWriter, httpStatus, statusCode int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(httpStatus)
	response := OCPIResponse{statusCode, message, time.Now().UTC().Format(time.RFC3339)}
	if err := json.NewEncoder(w).Encode(response); err != nil {
		log.Printf("write response: %v", err)
	}
}
