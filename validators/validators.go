package validators

import (
	"github.com/ethpandaops/go-eth2-client/spec/phase0"
)

type ValidatorStatus uint8

const (
	ValidatorStatusActive ValidatorStatus = iota
	ValidatorStatusSlashed
	ValidatorStatusExited
)

const (
	// XMSSPubkeySize is the length of a leanXMSS public key: the root of its tree and
	// its public parameter, 18 bytes each.
	XMSSPubkeySize = 36
	// VRFRootSize is the length of the root of a VRF tree.
	VRFRootSize = 36
)

// PQKeyMaterial holds the post-quantum keys of a validator or builder. Builders have
// no VRF root.
type PQKeyMaterial struct {
	XMSSPublicKey [XMSSPubkeySize]byte
	VRFRoot       [VRFRootSize]byte
}

type Validator struct {
	PublicKey             phase0.BLSPubKey
	WithdrawalCredentials []byte
	Balance               *uint64
	BalanceExplicit       bool
	Status                ValidatorStatus
	PQKeys                *PQKeyMaterial

	// Source identifies where the key originated
	Source         string
	SourceKeyIndex uint64
}
