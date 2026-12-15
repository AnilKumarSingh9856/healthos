package identifier

import "fmt"

type Prefix string

const (
	UserPrefix         Prefix = "usr"
	TenantPrefix       Prefix = "tnt"
	OrganizationPrefix Prefix = "org"
	PatientPrefix      Prefix = "pat"
	DoctorPrefix       Prefix = "doc"
	AppointmentPrefix  Prefix = "apt"
	PaymentPrefix      Prefix = "pay"
	InvoicePrefix      Prefix = "inv"
)

const alphabet = "0123456789abcdefghjkmnpqrstvwxyz"
const suffixLength = 16

var approvedPrefixes = map[Prefix]struct{}{
	UserPrefix: {}, TenantPrefix: {}, OrganizationPrefix: {}, PatientPrefix: {},
	DoctorPrefix: {}, AppointmentPrefix: {}, PaymentPrefix: {}, InvoicePrefix: {},
}

func (p Prefix) Valid() bool { _, ok := approvedPrefixes[p]; return ok }

func requirePrefix(prefix Prefix) error {
	if !prefix.Valid() {
		return fmt.Errorf("%w: unregistered resource prefix", ErrInvalidPublicID)
	}
	return nil
}
