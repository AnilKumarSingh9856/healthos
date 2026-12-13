# Development realm templates

**Status:** Synthetic realm import configuration; unverified at runtime.

Store reviewed JSON templates only. healthos-dev is the initial empty development realm, with public self-registration disabled and no application clients or seeded users. Keycloak may create built-in system clients/users as part of initialization. Do not export live realm data, private signing keys, user credentials or secrets. Use exact redirect URIs and reviewed flows only after CORE-01 design approval. Startup import skips existing realms; use explicit reviewed updates for existing state. Verify discovery, issuer and public keys.
