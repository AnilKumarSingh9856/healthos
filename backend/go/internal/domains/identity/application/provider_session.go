package application

import "context"

// RevokeProviderSession accepts only a digest derived by the trusted OIDC
// adapter after verifying a back-channel logout token.
func (s *Service) RevokeProviderSession(ctx context.Context, digest [32]byte) error {
	return operationError("revoke_provider_session", s.sessions.RevokeProviderSession(ctx, digest, s.now().UTC()))
}
