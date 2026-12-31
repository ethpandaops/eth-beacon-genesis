package beaconchain

import (
	"encoding/json"
	"fmt"
	"reflect"

	bitfield "github.com/OffchainLabs/go-bitfield"
	"github.com/ethpandaops/go-eth2-client/spec/altair"
	"github.com/ethpandaops/go-eth2-client/spec/bellatrix"
	"github.com/ethpandaops/go-eth2-client/spec/capella"
	"github.com/ethpandaops/go-eth2-client/spec/electra"
	"github.com/ethpandaops/go-eth2-client/spec/gloas"
	"github.com/ethpandaops/go-eth2-client/spec/heze"
	"github.com/ethpandaops/go-eth2-client/spec/izar"
	"github.com/ethpandaops/go-eth2-client/spec/phase0"
)

// The containers that consensus-specs v1.7.5 changes (EIP-8394), which go-eth2-client still
// has as of v1.7.3. The genesis is built as its izar.BeaconState and converted when it is
// serialized; the block body and the execution requests are only hashed.

type izarValidatorDepositRequest struct {
	Pubkey              izar.XMSSPubKey
	VRFRoot             izar.VRFRoot
	ExecutionAddress    bellatrix.ExecutionAddress
	MaxEffectiveBalance phase0.Gwei
	Amount              phase0.Gwei
}

type izarBuilderDepositRequest struct {
	Pubkey           izar.XMSSPubKey
	ExecutionAddress bellatrix.ExecutionAddress
	Amount           phase0.Gwei
}

type izarPendingValidatorDeposit struct {
	Pubkey              izar.XMSSPubKey
	VRFRoot             izar.VRFRoot
	ExecutionAddress    bellatrix.ExecutionAddress
	MaxEffectiveBalance phase0.Gwei
	Amount              phase0.Gwei
	Slot                phase0.Slot
}

type izarExecutionRequests struct {
	Deposits                 []*electra.DepositRequest              `ssz-index:"0" ssz-type:"progressive-list"`
	Withdrawals              []*electra.WithdrawalRequest           `ssz-index:"1" ssz-type:"progressive-list"`
	Consolidations           []*electra.ConsolidationRequest        `ssz-index:"2" ssz-type:"progressive-list"`
	LegacyBuilderDeposits    []*gloas.BuilderDepositRequest         `ssz-index:"3" ssz-type:"progressive-list"`
	BuilderExits             []*gloas.BuilderExitRequest            `ssz-index:"4" ssz-type:"progressive-list"`
	ValidatorPQRegistrations []*heze.ValidatorPQRegistrationRequest `ssz-index:"5" ssz-type:"progressive-list"`
	BuilderPQRegistrations   []*heze.BuilderPQRegistrationRequest   `ssz-index:"6" ssz-type:"progressive-list"`
	ValidatorDeposits        []*izarValidatorDepositRequest         `ssz-index:"7" ssz-type:"progressive-list"`
	BuilderDeposits          []*izarBuilderDepositRequest           `ssz-index:"8" ssz-type:"progressive-list"`
}

type izarBeaconBlockBody struct {
	VRFReveal                 izar.VRFProof                   `ssz-index:"0"`
	Graffiti                  [32]byte                        `ssz-index:"2"`
	ProposerSlashings         []*izar.ProposerSlashing        `ssz-index:"3"  ssz-type:"progressive-list"`
	AttesterSlashings         []*izar.AttesterSlashing        `ssz-index:"4"  ssz-type:"progressive-list"`
	Attestations              []*izar.Attestation             `ssz-index:"5"  ssz-type:"progressive-list"`
	SignedExecutionPayloadBid *izar.SignedExecutionPayloadBid `ssz-index:"10"`
	ParentExecutionRequests   *izarExecutionRequests          `ssz-index:"12"`
}

// izarBeaconState is izar.BeaconState without pending_deposits (index 34) and with
// pending_validator_deposits (index 50).
type izarBeaconState struct {
	GenesisTime                   uint64                              `ssz-index:"0"`
	GenesisValidatorsRoot         phase0.Root                         `ssz-index:"1"`
	Slot                          phase0.Slot                         `ssz-index:"2"`
	Fork                          *phase0.Fork                        `ssz-index:"3"`
	LatestBlockHeader             *phase0.BeaconBlockHeader           `ssz-index:"4"`
	BlockRoots                    []phase0.Root                       `dynssz-size:"SLOTS_PER_HISTORICAL_ROOT,32"                         ssz-index:"5"               ssz-size:"8192,32"`
	StateRoots                    []phase0.Root                       `dynssz-size:"SLOTS_PER_HISTORICAL_ROOT,32"                         ssz-index:"6"               ssz-size:"8192,32"`
	HistoricalRoots               []phase0.Root                       `dynssz-max:"HISTORICAL_ROOTS_LIMIT"                                ssz-index:"7"               ssz-max:"16777216"  ssz-size:"?,32"`
	Validators                    []*izar.Validator                   `ssz-index:"11"                                                     ssz-type:"progressive-list"`
	Balances                      []phase0.Gwei                       `ssz-index:"12"                                                     ssz-type:"progressive-list"`
	RANDAOMixes                   []phase0.Root                       `dynssz-size:"EPOCHS_PER_HISTORICAL_VECTOR,32"                      ssz-index:"13"              ssz-size:"65536,32"`
	Slashings                     []phase0.Gwei                       `dynssz-size:"EPOCHS_PER_SLASHINGS_VECTOR"                          ssz-index:"14"              ssz-size:"8192"`
	PreviousEpochParticipation    []altair.ParticipationFlags         `ssz-index:"15"                                                     ssz-type:"progressive-list"`
	CurrentEpochParticipation     []altair.ParticipationFlags         `ssz-index:"16"                                                     ssz-type:"progressive-list"`
	JustificationBits             bitfield.Bitvector4                 `ssz-index:"17"                                                     ssz-size:"1"`
	PreviousJustifiedCheckpoint   *phase0.Checkpoint                  `ssz-index:"18"`
	CurrentJustifiedCheckpoint    *phase0.Checkpoint                  `ssz-index:"19"`
	FinalizedCheckpoint           *phase0.Checkpoint                  `ssz-index:"20"`
	InactivityScores              []uint64                            `ssz-index:"21"                                                     ssz-type:"progressive-list"`
	LatestBlockHash               phase0.Hash32                       `ssz-index:"24"`
	NextWithdrawalIndex           capella.WithdrawalIndex             `ssz-index:"25"`
	NextWithdrawalValidatorIndex  phase0.ValidatorIndex               `ssz-index:"26"`
	HistoricalSummaries           []*capella.HistoricalSummary        `dynssz-max:"HISTORICAL_ROOTS_LIMIT"                                ssz-index:"27"              ssz-max:"16777216"`
	DepositBalanceToConsume       phase0.Gwei                         `ssz-index:"29"`
	ExitBalanceToConsume          phase0.Gwei                         `ssz-index:"30"`
	EarliestExitEpoch             phase0.Epoch                        `ssz-index:"31"`
	ConsolidationBalanceToConsume phase0.Gwei                         `ssz-index:"32"`
	EarliestConsolidationEpoch    phase0.Epoch                        `ssz-index:"33"`
	PendingPartialWithdrawals     []*electra.PendingPartialWithdrawal `ssz-index:"35"                                                     ssz-type:"progressive-list"`
	PendingConsolidations         []*electra.PendingConsolidation     `ssz-index:"36"                                                     ssz-type:"progressive-list"`
	ProposerLookahead             []phase0.ValidatorIndex             `dynssz-size:"(MIN_SEED_LOOKAHEAD+1)*SLOTS_PER_EPOCH"               ssz-index:"37"              ssz-size:"64"`
	Builders                      []*izar.Builder                     `ssz-index:"38"                                                     ssz-type:"progressive-list"`
	NextWithdrawalBuilderIndex    gloas.BuilderIndex                  `ssz-index:"39"`
	ExecutionPayloadAvailability  []uint8                             `dynssz-size:"SLOTS_PER_HISTORICAL_ROOT/8"                          ssz-index:"40"              ssz-size:"1024"`
	BuilderPendingPayments        []*gloas.BuilderPendingPayment      `dynssz-size:"SLOTS_PER_EPOCH*2"                                    ssz-index:"41"              ssz-size:"64"`
	BuilderPendingWithdrawals     []*gloas.BuilderPendingWithdrawal   `ssz-index:"42"                                                     ssz-type:"progressive-list"`
	LatestExecutionPayloadBid     *gloas.ExecutionPayloadBid          `ssz-index:"43"`
	PayloadExpectedWithdrawals    []*capella.Withdrawal               `dynssz-max:"MAX_WITHDRAWALS_PER_PAYLOAD"                           ssz-index:"44"              ssz-max:"16"        ssz-type:"progressive-list"`
	PTCWindow                     [][]phase0.ValidatorIndex           `dynssz-size:"(2+MIN_SEED_LOOKAHEAD)*SLOTS_PER_EPOCH,PTC_SIZE_IZAR" ssz-index:"45"              ssz-size:"96,64"`
	AttestingSets                 []*izar.AttestingSet                `dynssz-size:"ATTESTING_SET_EPOCHS"                                 ssz-index:"48"              ssz-size:"3"`
	CoreEntryBalance              phase0.Gwei                         `ssz-index:"49"`
	PendingValidatorDeposits      []*izarPendingValidatorDeposit      `ssz-index:"50"                                                     ssz-type:"progressive-list"`
}

// newIzarBeaconState copies every field the two states share. A genesis has no pending
// deposits of either kind.
func newIzarBeaconState(state *izar.BeaconState) (*izarBeaconState, error) {
	if len(state.PendingDeposits) != 0 {
		return nil, fmt.Errorf("izar has no pending_deposits, the state has %d", len(state.PendingDeposits))
	}

	converted := &izarBeaconState{}
	from, to := reflect.ValueOf(state).Elem(), reflect.ValueOf(converted).Elem()

	for i := range to.NumField() {
		name := to.Type().Field(i).Name
		if name == "PendingValidatorDeposits" {
			continue
		}

		to.Field(i).Set(from.FieldByName(name))
	}

	return converted, nil
}

func izarStateJSON(state *izar.BeaconState) ([]byte, error) {
	data, err := state.MarshalJSON()
	if err != nil {
		return nil, err
	}

	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return nil, err
	}

	delete(fields, "pending_deposits")
	fields["pending_validator_deposits"] = json.RawMessage("[]")

	return json.Marshal(fields)
}
