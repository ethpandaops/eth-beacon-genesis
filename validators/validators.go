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

// BuilderWithdrawalPrefix is the withdrawal credential prefix identifying a builder.
const BuilderWithdrawalPrefix = 0xB0

type Validator struct {
	PublicKey             phase0.BLSPubKey
	WithdrawalCredentials []byte
	Balance               *uint64
	BalanceExplicit       bool
	Status                ValidatorStatus

	// Source identifies where the key originated
	Source         string
	SourceKeyIndex uint64
}
