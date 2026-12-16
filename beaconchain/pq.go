package beaconchain

import (
	"fmt"

	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethpandaops/go-eth2-client/http"
	"github.com/ethpandaops/go-eth2-client/spec"
	"github.com/ethpandaops/go-eth2-client/spec/altair"
	"github.com/ethpandaops/go-eth2-client/spec/bellatrix"
	"github.com/ethpandaops/go-eth2-client/spec/capella"
	"github.com/ethpandaops/go-eth2-client/spec/electra"
	"github.com/ethpandaops/go-eth2-client/spec/gloas"
	"github.com/ethpandaops/go-eth2-client/spec/phase0"
	"github.com/ethpandaops/go-eth2-client/spec/pq"
	"github.com/sirupsen/logrus"

	"github.com/ethpandaops/eth-beacon-genesis/beaconconfig"
	"github.com/ethpandaops/eth-beacon-genesis/beaconutils"
	"github.com/ethpandaops/eth-beacon-genesis/validators"
	dynssz "github.com/pk910/dynamic-ssz"
)

type pqBuilder struct {
	elGenesis       *core.Genesis
	clConfig        *beaconconfig.Config
	dynSsz          *dynssz.DynSsz
	shadowForkBlock *types.Block
	validators      []*validators.Validator
}

func NewPQBuilder(elGenesis *core.Genesis, clConfig *beaconconfig.Config) BeaconGenesisBuilder {
	return &pqBuilder{
		elGenesis: elGenesis,
		clConfig:  clConfig,
		dynSsz:    beaconutils.GetDynSSZ(clConfig),
	}
}

func (b *pqBuilder) SetShadowForkBlock(block *types.Block) {
	b.shadowForkBlock = block
}

func (b *pqBuilder) AddValidators(val []*validators.Validator) {
	b.validators = append(b.validators, val...)
}

func (b *pqBuilder) BuildState() (*spec.VersionedBeaconState, error) {
	genesisBlock := b.shadowForkBlock
	if genesisBlock == nil {
		genesisBlock = b.elGenesis.ToBlock()
	}

	genesisBlockHash := genesisBlock.Hash()

	extra := genesisBlock.Extra()
	if len(extra) > 32 {
		return nil, fmt.Errorf("extra data is %d bytes, max is %d", len(extra), 32)
	}

	for i, val := range b.validators {
		if val.PQKeys == nil {
			return nil, fmt.Errorf("validator %d has no leanXMSS key", i)
		}
	}

	emptyExecutionRequests := &pq.ExecutionRequests{}

	executionRequestsRoot, err := b.dynSsz.HashTreeRoot(emptyExecutionRequests)
	if err != nil {
		return nil, fmt.Errorf("failed to compute empty execution requests root: %w", err)
	}

	genesisBlockBody := &pq.BeaconBlockBody{
		SignedExecutionPayloadBid: &pq.SignedExecutionPayloadBid{
			Message: &gloas.ExecutionPayloadBid{
				ParentBlockHash:       phase0.Hash32(genesisBlockHash),
				GasLimit:              genesisBlock.GasLimit(),
				ExecutionRequestsRoot: executionRequestsRoot,
			},
		},
		ParentExecutionRequests: emptyExecutionRequests,
	}

	genesisBlockBodyRoot, err := b.dynSsz.HashTreeRoot(genesisBlockBody)
	if err != nil {
		return nil, fmt.Errorf("failed to compute genesis block body root: %w", err)
	}

	genesisBuilders, genesisVals := beaconutils.SeparateBuildersFromValidators(b.validators)

	registry, _, err := beaconutils.GetGenesisValidatorsProgressive(b.clConfig, genesisVals)
	if err != nil {
		return nil, fmt.Errorf("failed to get genesis validators: %w", err)
	}

	effectiveBalanceIncrement := phase0.Gwei(b.clConfig.GetUintDefault("EFFECTIVE_BALANCE_INCREMENT", 1_000_000_000))
	for _, validator := range registry {
		validator.EffectiveBalance -= validator.EffectiveBalance % effectiveBalanceIncrement
	}

	clValidators := make([]*pq.Validator, len(registry))
	for i, validator := range registry {
		clValidators[i] = &pq.Validator{
			PublicKey:                  genesisVals[i].PQKeys.XMSSPublicKey,
			VRFRoot:                    genesisVals[i].PQKeys.VRFRoot,
			WithdrawalCredentials:      validator.WithdrawalCredentials,
			EffectiveBalance:           validator.EffectiveBalance,
			Slashed:                    validator.Slashed,
			ActivationEligibilityEpoch: validator.ActivationEligibilityEpoch,
			ActivationEpoch:            validator.ActivationEpoch,
			ExitEpoch:                  validator.ExitEpoch,
			WithdrawableEpoch:          validator.WithdrawableEpoch,
		}
	}

	validatorsRoot, err := b.dynSsz.HashTreeRoot(&struct {
		Validators []*pq.Validator `ssz-type:"progressive-list"`
	}{clValidators})
	if err != nil {
		return nil, fmt.Errorf("failed to compute validators root: %w", err)
	}

	builders := beaconutils.GetGenesisBuilders(b.clConfig, genesisBuilders)

	clBuilders := make([]*pq.Builder, len(builders))
	for i, builder := range builders {
		clBuilders[i] = &pq.Builder{
			PublicKey:         genesisBuilders[i].PQKeys.XMSSPublicKey,
			BuilderVersion:    builder.BuilderVersion,
			ExecutionAddress:  builder.ExecutionAddress,
			Balance:           builder.Balance,
			DepositEpoch:      builder.DepositEpoch,
			WithdrawableEpoch: builder.WithdrawableEpoch,
		}
	}

	proposers, err := beaconutils.GetGenesisProposers(b.clConfig, registry, phase0.Hash32(genesisBlockHash))
	if err != nil {
		return nil, fmt.Errorf("failed to calculate proposer lookahead: %w", err)
	}

	attestingSets, err := beaconutils.GetGenesisAttestingSets(b.clConfig, registry, phase0.Hash32(genesisBlockHash))
	if err != nil {
		return nil, fmt.Errorf("failed to calculate attesting sets: %w", err)
	}

	ptcWindow, err := beaconutils.GetGenesisPTCWindowPQ(b.clConfig, registry, phase0.Hash32(genesisBlockHash), attestingSets)
	if err != nil {
		return nil, fmt.Errorf("failed to calculate PTC window: %w", err)
	}

	clAttestingSets := make([]*pq.AttestingSet, len(attestingSets))
	for i, set := range attestingSets {
		clAttestingSets[i] = &pq.AttestingSet{
			Epoch:               set.Epoch,
			Core:                set.Core,
			Orbit:               set.Orbit,
			OrbitCandidateCount: set.OrbitCandidateCount,
		}
	}

	slotsPerEpoch := b.clConfig.GetUintDefault("SLOTS_PER_EPOCH", 32)

	emptyBuilderPendingPayments := make([]*gloas.BuilderPendingPayment, slotsPerEpoch*2)
	for i := range slotsPerEpoch * 2 {
		emptyBuilderPendingPayments[i] = &gloas.BuilderPendingPayment{
			Withdrawal: &gloas.BuilderPendingWithdrawal{
				FeeRecipient: bellatrix.ExecutionAddress{},
			},
		}
	}

	genesisDelay := b.clConfig.GetUintDefault("GENESIS_DELAY", 604800)
	blocksPerHistoricalRoot := b.clConfig.GetUintDefault("SLOTS_PER_HISTORICAL_ROOT", 8192)
	epochsPerSlashingVector := b.clConfig.GetUintDefault("EPOCHS_PER_SLASHINGS_VECTOR", 8192)

	minGenesisTime := b.clConfig.GetUintDefault("MIN_GENESIS_TIME", 0)
	if minGenesisTime == 0 {
		minGenesisTime = genesisBlock.Time()
	}

	state := &pq.BeaconState{
		GenesisTime:           minGenesisTime + genesisDelay,
		GenesisValidatorsRoot: validatorsRoot,
		Fork:                  GetStateForkConfig(spec.DataVersionPQ, b.clConfig),
		LatestBlockHeader: &phase0.BeaconBlockHeader{
			BodyRoot: genesisBlockBodyRoot,
		},
		BlockRoots:                  make([]phase0.Root, blocksPerHistoricalRoot),
		StateRoots:                  make([]phase0.Root, blocksPerHistoricalRoot),
		HistoricalRoots:             []phase0.Root{},
		JustificationBits:           make([]byte, 1),
		PreviousJustifiedCheckpoint: &phase0.Checkpoint{},
		CurrentJustifiedCheckpoint:  &phase0.Checkpoint{},
		FinalizedCheckpoint:         &phase0.Checkpoint{},
		RANDAOMixes:                 beaconutils.SeedRandomMixes(phase0.Hash32(genesisBlockHash), b.clConfig),
		Validators:                  clValidators,
		Balances:                    beaconutils.GetGenesisBalances(b.clConfig, genesisVals),
		Slashings:                   make([]phase0.Gwei, epochsPerSlashingVector),
		PreviousEpochParticipation:  make([]altair.ParticipationFlags, len(clValidators)),
		CurrentEpochParticipation:   make([]altair.ParticipationFlags, len(clValidators)),
		InactivityScores:            make([]uint64, len(clValidators)),
		HistoricalSummaries:         []*capella.HistoricalSummary{},
		PendingDeposits:             []*electra.PendingDeposit{},
		PendingPartialWithdrawals:   []*electra.PendingPartialWithdrawal{},
		PendingConsolidations:       []*electra.PendingConsolidation{},
		ProposerLookahead:           proposers,
		Builders:                    clBuilders,
		LatestExecutionPayloadBid: &gloas.ExecutionPayloadBid{
			ParentBlockHash:       phase0.Hash32(genesisBlockHash),
			GasLimit:              genesisBlock.GasLimit(),
			ExecutionRequestsRoot: executionRequestsRoot,
		},
		ExecutionPayloadAvailability: beaconutils.MakeAllOnesBitvector(blocksPerHistoricalRoot),
		BuilderPendingPayments:       emptyBuilderPendingPayments,
		BuilderPendingWithdrawals:    []*gloas.BuilderPendingWithdrawal{},
		PayloadExpectedWithdrawals:   []*capella.Withdrawal{},
		LatestBlockHash:              phase0.Hash32(genesisBlockHash),
		PTCWindow:                    ptcWindow,
		ValidatorPreregistrations:    []*pq.ValidatorPreregistration{},
		BuilderPreregistrations:      []*pq.BuilderPreregistration{},
		AttestingSets:                clAttestingSets,
		CoreEntryBalance:             0,
	}

	stateRoot, err := b.dynSsz.HashTreeRoot(state)
	if err != nil {
		return nil, fmt.Errorf("failed to compute genesis state root: %w", err)
	}

	logrus.Infof("genesis version: pq")
	logrus.Infof("genesis time: %v", state.GenesisTime)
	logrus.Infof("genesis validators root: 0x%x", state.GenesisValidatorsRoot)
	logrus.Infof("genesis state root: 0x%x", stateRoot)

	for _, set := range attestingSets {
		logrus.Infof("attesting set of epoch %d: %d core, %d orbit of %d orbit candidates", set.Epoch, len(set.Core), len(set.Orbit), set.OrbitCandidateCount)
	}

	return &spec.VersionedBeaconState{Version: spec.DataVersionPQ, PQ: state}, nil
}

func (b *pqBuilder) Serialize(state *spec.VersionedBeaconState, contentType http.ContentType) ([]byte, error) {
	if state.Version != spec.DataVersionPQ || state.PQ == nil {
		return nil, fmt.Errorf("unsupported version: %s", state.Version)
	}

	switch contentType {
	case http.ContentTypeSSZ:
		return b.dynSsz.MarshalSSZ(state.PQ)
	case http.ContentTypeJSON:
		return state.PQ.MarshalJSON()
	default:
		return nil, fmt.Errorf("unsupported content type: %s", contentType)
	}
}
