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
	"github.com/ethpandaops/go-eth2-client/spec/gloas"
	"github.com/ethpandaops/go-eth2-client/spec/heze"
	"github.com/ethpandaops/go-eth2-client/spec/phase0"
	"github.com/sirupsen/logrus"

	"github.com/ethpandaops/eth-beacon-genesis/beaconconfig"
	"github.com/ethpandaops/eth-beacon-genesis/beaconutils"
	"github.com/ethpandaops/eth-beacon-genesis/validators"
	dynssz "github.com/pk910/dynamic-ssz"
)

type hezeBuilder struct {
	elGenesis       *core.Genesis
	clConfig        *beaconconfig.Config
	dynSsz          *dynssz.DynSsz
	shadowForkBlock *types.Block
	validators      []*validators.Validator

	seedPQRegistrations bool
}

func NewHezeBuilder(elGenesis *core.Genesis, clConfig *beaconconfig.Config) BeaconGenesisBuilder {
	return &hezeBuilder{
		elGenesis: elGenesis,
		clConfig:  clConfig,
		dynSsz:    beaconutils.GetDynSSZ(clConfig),
	}
}

func (b *hezeBuilder) SetShadowForkBlock(block *types.Block) {
	b.shadowForkBlock = block
}

func (b *hezeBuilder) AddValidators(val []*validators.Validator) {
	b.validators = append(b.validators, val...)
}

// SeedPQRegistrations makes the genesis hold a PQ registration for every validator and
// builder that carries PQ keys, written at slot 0 and so finalized from the start: what
// registering through the EIP-8483 contracts before genesis would leave in the state. The
// upgrade to pq (Izar's compute_validators and compute_builders) exits whoever is not
// registered, so without this a devnet that schedules pq after a heze genesis loses every
// validator at the upgrade. A validator registers itself (target_index is its own index) with
// sweep_threshold 0, which the upgrade (get_upgrade_sweep_threshold) reads as out of range: the
// validator keeps heze's maximum effective balance for its credentials, 2,048 ETH for 0x02 and
// 32 ETH for 0x01. Validators with BLS (0x00) withdrawal credentials are left out: a
// registration request comes from the withdrawal address, which they have none of, and the
// upgrade exits them.
func (b *hezeBuilder) SeedPQRegistrations() {
	b.seedPQRegistrations = true
}

// CheckPQRegistrationSeeding refuses to seed pq registrations into a config they would mean
// nothing in: the genesis must be heze (an earlier one has no registration lists, a pq one no
// upgrade left) and PQ_FORK_EPOCH must schedule the upgrade after it.
func CheckPQRegistrationSeeding(cfg *beaconconfig.Config) error {
	if fork := GetGenesisForkVersion(cfg); fork != spec.DataVersionHeze {
		return fmt.Errorf("pq registrations can only be seeded into a heze genesis, the genesis fork is %s", fork)
	}

	farFutureEpoch := cfg.GetUintDefault("FAR_FUTURE_EPOCH", 18446744073709551615)
	if epoch, found := cfg.GetUint("PQ_FORK_EPOCH"); !found || epoch == 0 || epoch == farFutureEpoch {
		return fmt.Errorf("pq registrations are seeded for an upgrade to pq after genesis, but PQ_FORK_EPOCH does not schedule one")
	}

	return nil
}

// pqRegistrations returns the registrations SeedPQRegistrations asks for.
func pqRegistrations(vals, builders []*validators.Validator) ([]*heze.ValidatorPQRegistration, []*heze.BuilderPQRegistration) {
	validatorRegistrations := []*heze.ValidatorPQRegistration{}

	for index, val := range vals {
		if val.PQKeys == nil || val.WithdrawalCredentials[0] == 0x00 {
			continue
		}

		registration := &heze.ValidatorPQRegistration{
			ValidatorIndex: phase0.ValidatorIndex(index),
			TargetIndex:    phase0.ValidatorIndex(index),
		}
		copy(registration.PQData[:validators.XMSSPubkeySize], val.PQKeys.XMSSPublicKey[:])
		copy(registration.PQData[validators.XMSSPubkeySize:], val.PQKeys.VRFRoot[:])

		validatorRegistrations = append(validatorRegistrations, registration)
	}

	builderRegistrations := []*heze.BuilderPQRegistration{}

	for _, builder := range builders {
		if builder.PQKeys == nil {
			continue
		}

		registration := &heze.BuilderPQRegistration{BuilderPubkey: builder.PublicKey}
		copy(registration.PQData[:], builder.PQKeys.XMSSPublicKey[:])

		builderRegistrations = append(builderRegistrations, registration)
	}

	return validatorRegistrations, builderRegistrations
}

func (b *hezeBuilder) BuildState() (*spec.VersionedBeaconState, error) {
	genesisBlock := b.shadowForkBlock
	if genesisBlock == nil {
		genesisBlock = b.elGenesis.ToBlock()
	}

	genesisBlockHash := genesisBlock.Hash()

	extra := genesisBlock.Extra()
	if len(extra) > 32 {
		return nil, fmt.Errorf("extra data is %d bytes, max is %d", len(extra), 32)
	}

	syncCommitteeSize := b.clConfig.GetUintDefault("SYNC_COMMITTEE_SIZE", 512)
	syncCommitteeMaskBytes := syncCommitteeSize / 8

	if syncCommitteeSize%8 != 0 {
		syncCommitteeMaskBytes++
	}

	emptyExecutionRequests := &heze.ExecutionRequests{}

	executionRequestsRoot, err := b.dynSsz.HashTreeRoot(emptyExecutionRequests)
	if err != nil {
		return nil, fmt.Errorf("failed to compute empty execution requests root: %w", err)
	}

	genesisBlockBody := &heze.BeaconBlockBody{
		SyncAggregate: &altair.SyncAggregate{
			SyncCommitteeBits: make([]byte, syncCommitteeMaskBytes),
		},
		SignedExecutionPayloadBid: &gloas.SignedExecutionPayloadBid{
			Message: &gloas.ExecutionPayloadBid{
				ParentBlockHash:       phase0.Hash32(genesisBlockHash),
				GasLimit:              genesisBlock.GasLimit(),
				ExecutionRequestsRoot: executionRequestsRoot,
			},
			Signature: phase0.BLSSignature(make([]byte, 96)),
		},
		ParentExecutionRequests: emptyExecutionRequests,
	}

	genesisBlockBodyRoot, err := b.dynSsz.HashTreeRoot(genesisBlockBody)
	if err != nil {
		return nil, fmt.Errorf("failed to compute genesis block body root: %w", err)
	}

	genesisBuilders, genesisVals := beaconutils.SeparateBuildersFromValidators(b.validators)

	clValidators, validatorsRoot, err := beaconutils.GetGenesisValidatorsProgressive(b.clConfig, genesisVals)
	if err != nil {
		return nil, fmt.Errorf("failed to get genesis validators: %w", err)
	}

	clBuilders := beaconutils.GetGenesisBuilders(b.clConfig, genesisBuilders)

	syncCommittee, err := beaconutils.GetGenesisSyncCommittee(b.clConfig, clValidators, phase0.Hash32(genesisBlockHash))
	if err != nil {
		return nil, fmt.Errorf("failed to get genesis sync committee: %w", err)
	}

	proposers, err := beaconutils.GetGenesisProposers(b.clConfig, clValidators, phase0.Hash32(genesisBlockHash))
	if err != nil {
		return nil, fmt.Errorf("failed to calculate proposer lookahead: %w", err)
	}

	ptcWindow, err := beaconutils.GetGenesisPTCWindow(b.clConfig, clValidators, phase0.Hash32(genesisBlockHash))
	if err != nil {
		return nil, fmt.Errorf("failed to calculate PTC window: %w", err)
	}

	slotsPerEpoch := b.clConfig.GetUintDefault("SLOTS_PER_EPOCH", 32)

	emptyBuilderPendingPayments := make([]*gloas.BuilderPendingPayment, slotsPerEpoch*2)
	for i := range slotsPerEpoch * 2 {
		emptyBuilderPendingPayments[i] = &gloas.BuilderPendingPayment{
			Weight: 0,
			Withdrawal: &gloas.BuilderPendingWithdrawal{
				FeeRecipient: bellatrix.ExecutionAddress{},
				Amount:       0,
				BuilderIndex: 0,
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

	genesisState := &heze.BeaconState{
		GenesisTime:           minGenesisTime + genesisDelay,
		GenesisValidatorsRoot: validatorsRoot,
		Fork:                  GetStateForkConfig(spec.DataVersionHeze, b.clConfig),
		LatestBlockHeader: &phase0.BeaconBlockHeader{
			BodyRoot: genesisBlockBodyRoot,
		},
		BlockRoots:                  make([]phase0.Root, blocksPerHistoricalRoot),
		StateRoots:                  make([]phase0.Root, blocksPerHistoricalRoot),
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
		CurrentSyncCommittee:        syncCommittee,
		NextSyncCommittee:           syncCommittee,
		ProposerLookahead:           proposers,
		Builders:                    clBuilders,
		LatestExecutionPayloadBid: &gloas.ExecutionPayloadBid{
			ParentBlockHash:       phase0.Hash32(genesisBlockHash),
			GasLimit:              genesisBlock.GasLimit(),
			ExecutionRequestsRoot: executionRequestsRoot,
		},
		ExecutionPayloadAvailability: beaconutils.MakeAllOnesBitvector(blocksPerHistoricalRoot),
		BuilderPendingPayments:       emptyBuilderPendingPayments,
		PayloadExpectedWithdrawals:   []*capella.Withdrawal{},
		LatestBlockHash:              phase0.Hash32(genesisBlockHash),
		PTCWindow:                    ptcWindow,
	}

	if b.seedPQRegistrations {
		genesisState.ValidatorPQRegistrations, genesisState.BuilderPQRegistrations = pqRegistrations(genesisVals, genesisBuilders)

		logrus.Infof("seeded pq registrations: %d of %d validators, %d of %d builders",
			len(genesisState.ValidatorPQRegistrations), len(genesisVals), len(genesisState.BuilderPQRegistrations), len(genesisBuilders))
	}

	versionedState := &spec.VersionedBeaconState{
		Version: spec.DataVersionHeze,
		Heze:    genesisState,
	}

	logrus.Infof("genesis version: heze")
	logrus.Infof("genesis time: %v", genesisState.GenesisTime)
	logrus.Infof("genesis validators root: 0x%x", genesisState.GenesisValidatorsRoot)

	return versionedState, nil
}

func (b *hezeBuilder) Serialize(state *spec.VersionedBeaconState, contentType http.ContentType) ([]byte, error) {
	if state.Version != spec.DataVersionHeze {
		return nil, fmt.Errorf("unsupported version: %s", state.Version)
	}

	switch contentType {
	case http.ContentTypeSSZ:
		return b.dynSsz.MarshalSSZ(state.Heze)
	case http.ContentTypeJSON:
		return state.Heze.MarshalJSON()
	default:
		return nil, fmt.Errorf("unsupported content type: %s", contentType)
	}
}
