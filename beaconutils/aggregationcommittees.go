package beaconutils

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"

	"github.com/ethpandaops/go-eth2-client/spec/phase0"

	"github.com/ethpandaops/eth-beacon-genesis/beaconconfig"
)

const aggregatorsPerCommittee = 4

func GetGenesisAggregationCommitteeWindow(clConfig *beaconconfig.Config, validators []*phase0.Validator, genesisBlockHash phase0.Hash32) ([][][]phase0.ValidatorIndex, error) {
	slotsPerEpoch := clConfig.GetUintDefault("SLOTS_PER_EPOCH", 32)
	minSeedLookahead := clConfig.GetUintDefault("MIN_SEED_LOOKAHEAD", 1)

	activeIndices := make([]phase0.ValidatorIndex, 0, len(validators))

	for i, validator := range validators {
		if validator.ActivationEpoch == 0 && validator.ExitEpoch > phase0.Epoch(0) {
			activeIndices = append(activeIndices, phase0.ValidatorIndex(i)) //nolint:gosec,nolintlint // index within validator slice bounds
		}
	}

	if len(activeIndices) == 0 {
		return nil, fmt.Errorf("no active validators at genesis")
	}

	shuffleRoundCount := clConfig.GetUintDefault("SHUFFLE_ROUND_COUNT", 90)
	if shuffleRoundCount > 255 {
		shuffleRoundCount = 255
	}

	domainSelectionProof := clConfig.GetBytesDefault("DOMAIN_SELECTION_PROOF", []byte{0x05, 0x00, 0x00, 0x00})
	domainBeaconAttester := clConfig.GetBytesDefault("DOMAIN_BEACON_ATTESTER", []byte{0x01, 0x00, 0x00, 0x00})
	maxEffectiveBalance := clConfig.GetUintDefault("MAX_EFFECTIVE_BALANCE_ELECTRA", 2_048_000_000_000)

	if err := validateCommitteeCountsPQ(clConfig, uint64(len(activeIndices))); err != nil {
		return nil, err
	}

	window := make([][][]phase0.ValidatorIndex, (2+minSeedLookahead)*slotsPerEpoch)

	for i := uint64(0); i < slotsPerEpoch; i++ {
		window[i] = [][]phase0.ValidatorIndex{}
	}

	for e := uint64(0); e <= minSeedLookahead; e++ {
		epoch := phase0.Epoch(e)
		committeesPerSlot := getCommitteeCountPerSlotPQ(clConfig, uint64(len(activeIndices)), e)
		attesterSeed := computeGenesisSeed(genesisBlockHash, epoch, phase0.DomainType(domainBeaconAttester))
		selectionSeed := computeGenesisSeed(genesisBlockHash, epoch, phase0.DomainType(domainSelectionProof))

		for s := uint64(0); s < slotsPerEpoch; s++ {
			slot := e*slotsPerEpoch + s
			committees := make([][]phase0.ValidatorIndex, committeesPerSlot)

			for index := uint64(0); index < committeesPerSlot; index++ {
				candidates := getCommitteeIndices(
					activeIndices, attesterSeed, s*committeesPerSlot+index, committeesPerSlot*slotsPerEpoch,
					uint8(shuffleRoundCount), //nolint:gosec,nolintlint // capped at 255 above
				)

				var seedBuf [48]byte

				copy(seedBuf[:32], selectionSeed[:])
				binary.LittleEndian.PutUint64(seedBuf[32:], slot)
				binary.LittleEndian.PutUint64(seedBuf[40:], index)

				committees[index] = computeAggregationCommittee(validators, candidates, sha256.Sum256(seedBuf[:]), maxEffectiveBalance)
			}

			window[slotsPerEpoch+slot] = committees
		}
	}

	return window, nil
}

const committeeCountStageEpochs = 8

func getStaticCommitteeCountPerSlotPQ(clConfig *beaconconfig.Config, activeCount uint64) uint64 {
	slotsPerEpoch := clConfig.GetUintDefault("SLOTS_PER_EPOCH", 32)
	targetCommitteeSize := clConfig.GetUintDefault("TARGET_COMMITTEE_SIZE", 128)
	maxCommitteesPerSlot := clConfig.GetUintDefault("MAX_COMMITTEES_PER_SLOT_PQ", 16)
	maxCommitteeCount := clConfig.GetUintDefault("X_MAX_COMMITTEE_COUNT_PER_SLOT", maxCommitteesPerSlot)

	return max(1, min(maxCommitteeCount, activeCount/slotsPerEpoch/targetCommitteeSize))
}

func getCommitteeCountPerSlotPQ(clConfig *beaconconfig.Config, activeCount, epoch uint64) uint64 {
	if counts, ok := clConfig.GetUintList("X_COMMITTEE_COUNTS"); ok && len(counts) > 0 {
		return counts[(epoch/committeeCountStageEpochs)%uint64(len(counts))]
	}

	return getStaticCommitteeCountPerSlotPQ(clConfig, activeCount)
}

func validateCommitteeCountsPQ(clConfig *beaconconfig.Config, activeCount uint64) error {
	slotsPerEpoch := clConfig.GetUintDefault("SLOTS_PER_EPOCH", 32)
	maxCommitteesPerSlot := clConfig.GetUintDefault("MAX_COMMITTEES_PER_SLOT_PQ", 16)
	maxCommitteeCount := clConfig.GetUintDefault("X_MAX_COMMITTEE_COUNT_PER_SLOT", maxCommitteesPerSlot)
	maxValidatorsPerCommittee := clConfig.GetUintDefault("MAX_VALIDATORS_PER_COMMITTEE", 2048)

	if maxCommitteeCount < 1 || maxCommitteeCount > maxCommitteesPerSlot {
		return fmt.Errorf("X_MAX_COMMITTEE_COUNT_PER_SLOT %d is outside [1, %d]", maxCommitteeCount, maxCommitteesPerSlot)
	}

	if value, ok := clConfig.Get("X_COMMITTEE_COUNTS"); ok {
		if _, isList := value.([]uint64); !isList {
			return fmt.Errorf("X_COMMITTEE_COUNTS is not a list of integers")
		}
	}

	counts, _ := clConfig.GetUintList("X_COMMITTEE_COUNTS")
	if len(counts) == 0 {
		return nil
	}

	if forkEpoch, ok := clConfig.GetUint("PQ_FORK_EPOCH"); ok && forkEpoch != 0 {
		return fmt.Errorf("X_COMMITTEE_COUNTS needs PQ_FORK_EPOCH 0, got %d", forkEpoch)
	}

	staticCount := getStaticCommitteeCountPerSlotPQ(clConfig, activeCount)
	seen := make(map[uint64]bool, len(counts))

	for _, count := range counts {
		if count == 0 || count&(count-1) != 0 {
			return fmt.Errorf("X_COMMITTEE_COUNTS entry %d is not a power of two", count)
		}

		if seen[count] {
			return fmt.Errorf("X_COMMITTEE_COUNTS entry %d is repeated", count)
		}

		seen[count] = true

		if count > staticCount {
			return fmt.Errorf("X_COMMITTEE_COUNTS entry %d is above the %d committees per slot that %d active validators allow", count, staticCount, activeCount)
		}

		if activeCount < slotsPerEpoch*count {
			return fmt.Errorf("X_COMMITTEE_COUNTS entry %d needs at least %d active validators, got %d", count, slotsPerEpoch*count, activeCount)
		}

		committeeSize := (activeCount + slotsPerEpoch*count - 1) / (slotsPerEpoch * count)
		if committeeSize > maxValidatorsPerCommittee {
			return fmt.Errorf("X_COMMITTEE_COUNTS entry %d gives committees of %d validators, above MAX_VALIDATORS_PER_COMMITTEE %d", count, committeeSize, maxValidatorsPerCommittee)
		}
	}

	return nil
}

func getCommitteeIndices(
	activeIndices []phase0.ValidatorIndex,
	attesterSeed phase0.Root,
	committeeIndex uint64,
	committeeCount uint64,
	shuffleRounds uint8,
) []phase0.ValidatorIndex {
	activeCount := uint64(len(activeIndices))
	startIdx := (activeCount * committeeIndex) / committeeCount
	endIdx := (activeCount * (committeeIndex + 1)) / committeeCount

	indices := make([]phase0.ValidatorIndex, 0, endIdx-startIdx)

	for k := startIdx; k < endIdx; k++ {
		shuffled := PermuteIndex(shuffleRounds, phase0.ValidatorIndex(k), activeCount, attesterSeed)
		indices = append(indices, activeIndices[shuffled])
	}

	return indices
}

func computeAggregationCommittee(
	validators []*phase0.Validator,
	candidates []phase0.ValidatorIndex,
	seed [32]byte,
	maxEffectiveBalance uint64,
) []phase0.ValidatorIndex {
	aggregators := make([]phase0.ValidatorIndex, 0, aggregatorsPerCommittee)

	for len(aggregators) < aggregatorsPerCommittee && len(candidates) > 0 {
		var seedBuf [40]byte

		copy(seedBuf[:32], seed[:])
		binary.LittleEndian.PutUint64(seedBuf[32:], uint64(len(aggregators)))

		aggregator := computeBalanceWeightedSelection(validators, candidates, sha256.Sum256(seedBuf[:]), 1, maxEffectiveBalance)[0]
		aggregators = append(aggregators, aggregator)

		remaining := make([]phase0.ValidatorIndex, 0, len(candidates)-1)

		for _, candidate := range candidates {
			if candidate != aggregator {
				remaining = append(remaining, candidate)
			}
		}

		candidates = remaining
	}

	return aggregators
}
