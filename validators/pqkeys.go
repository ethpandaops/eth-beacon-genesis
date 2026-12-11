package validators

import (
	"fmt"

	leanpq "leanvm.org/go"
)

// XMSSPublicKey returns the leanXMSS public key of an ERC-8517 leanXMSS seed over a
// range of leaves. The build runs on one thread and cannot be stopped: the full range
// takes more than a day.
func XMSSPublicKey(seed [32]byte, leaves PQRange) (pubkey [XMSSPubkeySize]byte, err error) {
	var key *leanpq.XmssSecretKey

	if leaves.Full() {
		key, err = leanpq.XmssSecretKeyFromSeed(seed)
	} else {
		key, err = leanpq.XmssSecretKeyFromSeedPruned(seed, leaves.First, leaves.Last)
	}

	if err != nil {
		return pubkey, fmt.Errorf("failed to build leanXMSS key over leaves %s: %w", leaves, err)
	}

	defer key.Close()

	if pubkey, err = key.PublicKey(); err != nil {
		return pubkey, fmt.Errorf("failed to get leanXMSS public key: %w", err)
	}

	return pubkey, nil
}

// VRFRoot returns the root of the VRF tree of an ERC-8517 VRF seed over a range of
// slots.
func VRFRoot(seed [32]byte, slots PQRange) (root [VRFRootSize]byte, err error) {
	var key *leanpq.VrfKey

	if slots.Full() {
		key, err = leanpq.VrfKeyFromSeed(seed)
	} else {
		key, err = leanpq.VrfKeyFromSeedPruned(seed, slots.First, slots.Last)
	}

	if err != nil {
		return root, fmt.Errorf("failed to build VRF key over slots %s: %w", slots, err)
	}

	defer key.Close()

	if root, err = key.Root(); err != nil {
		return root, fmt.Errorf("failed to get VRF root: %w", err)
	}

	return root, nil
}
