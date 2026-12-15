package domain

import "time"

// PhoneObservation is a trusted provider observation, not a client request or
// an authentication factor. An empty or unverified number retires prior proof.
type PhoneObservation struct {
	Number     string
	Verified   bool
	ObservedAt time.Time
}

// VerifiedNumber returns a canonical verified number, or no usable proof.
func (p PhoneObservation) VerifiedNumber() string {
	if !p.Verified || p.ObservedAt.IsZero() {
		return ""
	}
	number, err := NormalizeContact(ContactPhone, p.Number)
	if err != nil {
		return ""
	}
	return number
}
