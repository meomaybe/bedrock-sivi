package player

import (
	"crypto/ecdsa"
	"os"
	"sync"

	"github.com/helix-bedrock/nethernet"
)

// identityHold is the NetherNet identity key of this run, for /serveridentity.
type identityHold struct {
	mu   sync.Mutex
	path string
	key  *ecdsa.PrivateKey
}

// SetIdentityKey keeps the running identity key and the file it is saved to.
func (h *Host) SetIdentityKey(path string, key *ecdsa.PrivateKey) {
	h.identity.mu.Lock()
	h.identity.path, h.identity.key = path, key
	h.identity.mu.Unlock()
}

// SaveIdentityKey writes the running identity key, as /serveridentity save does.
func (h *Host) SaveIdentityKey() error {
	h.identity.mu.Lock()
	defer h.identity.mu.Unlock()
	if h.identity.key == nil || h.identity.path == "" {
		return os.ErrInvalid
	}
	return nethernet.SaveIdentityKey(h.identity.path, h.identity.key)
}

// DeleteIdentityKey removes the saved identity key. The running key stays until restart, as BDS
// does.
func (h *Host) DeleteIdentityKey() error {
	h.identity.mu.Lock()
	path := h.identity.path
	h.identity.mu.Unlock()
	if path == "" {
		return os.ErrInvalid
	}
	return nethernet.DeleteIdentityKey(path)
}

// IdentityKeyStatus is whether the identity key is saved, as /serveridentity status reports.
func (h *Host) IdentityKeyStatus() string {
	h.identity.mu.Lock()
	path := h.identity.path
	h.identity.mu.Unlock()
	if path == "" {
		return "Server identity key is not saved"
	}
	if _, err := os.Stat(path); err != nil {
		return "Server identity key is not saved"
	}
	return "Server identity key is saved"
}
