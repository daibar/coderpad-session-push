package main

import "sync"

// MonthReport is what we owe all networks for one month.
type MonthReport struct {
	TotalCost    Decimal
	SessionCount int
	IsFiled      bool
}

// LateCost is a session cost that arrived after its month was filed.
type LateCost struct {
	Key  SessionKey
	Cost Decimal
}

// Store keeps sessions and month reports. Each method is safe for concurrent use.
type Store struct {
	mu        sync.Mutex
	sessions  map[SessionKey]Session
	reports   map[string]MonthReport
	lateCosts map[string][]LateCost
	failures  map[string]error
}

// NewStore returns an empty Store.
func NewStore() *Store {
	return &Store{
		sessions:  map[SessionKey]Session{},
		reports:   map[string]MonthReport{},
		lateCosts: map[string][]LateCost{},
		failures:  map[string]error{},
	}
}

// InTx runs work as one transaction: all its writes are kept, or none if it returns an error.
// Transactions run one at a time. Inside work use only tx: calling the outer Store blocks forever.
func (s *Store) InTx(work func(tx *Store) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx := &Store{
		sessions:  cloneMap(s.sessions),
		reports:   cloneMap(s.reports),
		lateCosts: cloneMap(s.lateCosts),
		failures:  s.failures,
	}
	if err := work(tx); err != nil {
		return err
	}
	s.sessions, s.reports, s.lateCosts = tx.sessions, tx.reports, tx.lateCosts
	return nil
}

// GetSession returns the stored session, if there is one.
func (s *Store) GetSession(key SessionKey) (session Session, isFound bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	session, isFound = s.sessions[key]
	return session, isFound
}

// SaveSession inserts or replaces a session and returns whether it was new.
func (s *Store) SaveSession(session Session) (isNew bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.takeFailure("SaveSession"); err != nil {
		return false, err
	}
	_, isFound := s.sessions[session.Key()]
	s.sessions[session.Key()] = session
	return !isFound, nil
}

// AddCost adds one session's cost to a month's report.
func (s *Store) AddCost(month string, cost Decimal) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.takeFailure("AddCost"); err != nil {
		return err
	}
	report := s.reports[month]
	report.TotalCost += cost
	report.SessionCount++
	s.reports[month] = report
	return nil
}

// AddLateCost records a late cost beside a month's report.
func (s *Store) AddLateCost(month string, late LateCost) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.takeFailure("AddLateCost"); err != nil {
		return err
	}
	s.lateCosts[month] = append(s.lateCosts[month], late)
	return nil
}

// Report returns a month's report.
func (s *Store) Report(month string) MonthReport {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reports[month]
}

// LateCosts returns the late costs recorded for a month.
func (s *Store) LateCosts(month string) []LateCost {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]LateCost(nil), s.lateCosts[month]...)
}

// FileMonth marks a month as filed by finance.
func (s *Store) FileMonth(month string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	report := s.reports[month]
	report.IsFiled = true
	s.reports[month] = report
}

// FailNext makes the next call to the named write method return err. For tests.
func (s *Store) FailNext(method string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failures[method] = err
}

func (s *Store) takeFailure(method string) error {
	err := s.failures[method]
	delete(s.failures, method)
	return err
}

func cloneMap[K comparable, V any](source map[K]V) map[K]V {
	clone := make(map[K]V, len(source))
	for key, value := range source {
		clone[key] = value
	}
	return clone
}
