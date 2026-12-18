package beaconutils

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"sort"

	"github.com/ethpandaops/go-eth2-client/spec/phase0"

	"github.com/ethpandaops/eth-beacon-genesis/beaconconfig"
)

// AttestingSet is the core and orbit of an epoch (consensus-specs pq AttestingSet).
type AttestingSet struct {
	Epoch               phase0.Epoch
	Core                []phase0.ValidatorIndex
	Orbit               []phase0.ValidatorIndex
	OrbitCandidateCount uint64
}

// ActiveIndices is get_active_validator_indices of the pq fork: core and orbit, sorted.
func (s *AttestingSet) ActiveIndices() []phase0.ValidatorIndex {
	indices := make([]phase0.ValidatorIndex, 0, len(s.Core)+len(s.Orbit))
	indices = append(indices, s.Core...)
	indices = append(indices, s.Orbit...)

	sort.Slice(indices, func(i, j int) bool { return indices[i] < indices[j] })

	return indices
}

// GetAttestingCandidates is get_attesting_candidates: the active, unslashed validators of epoch.
func GetAttestingCandidates(validators []*phase0.Validator, epoch phase0.Epoch) []phase0.ValidatorIndex {
	candidates := make([]phase0.ValidatorIndex, 0, len(validators))

	for i, validator := range validators {
		if validator.ActivationEpoch <= epoch && epoch < validator.ExitEpoch && !validator.Slashed {
			candidates = append(candidates, phase0.ValidatorIndex(i)) //nolint:gosec,nolintlint // index within validator slice bounds
		}
	}

	return candidates
}

type coreRank struct {
	balanceGap uint64
	tieBreak   uint64
	index      phase0.ValidatorIndex
}

func (r coreRank) less(o coreRank) bool {
	if r.balanceGap != o.balanceGap {
		return r.balanceGap < o.balanceGap
	}

	if r.tieBreak != o.tieBreak {
		return r.tieBreak < o.tieBreak
	}

	return r.index < o.index
}

// getCoreRank is get_core_rank, lowest first.
func getCoreRank(validators []*phase0.Validator, seed phase0.Root, maxEffectiveBalance uint64, index phase0.ValidatorIndex) coreRank {
	var buf [40]byte

	copy(buf[:32], seed[:])
	binary.LittleEndian.PutUint64(buf[32:], uint64(index))
	hash := sha256.Sum256(buf[:])

	return coreRank{
		balanceGap: maxEffectiveBalance - uint64(validators[index].EffectiveBalance),
		tieBreak:   binary.LittleEndian.Uint64(hash[:8]),
		index:      index,
	}
}

// computeOrbitIndices is compute_orbit_indices.
func computeOrbitIndices(orbitCandidates []phase0.ValidatorIndex, seed phase0.Root, orbitSize uint64, shuffleRounds uint8) []phase0.ValidatorIndex {
	total := uint64(len(orbitCandidates))
	orbit := make([]phase0.ValidatorIndex, 0, min(orbitSize, total))

	for i := uint64(0); i < min(orbitSize, total); i++ {
		orbit = append(orbit, orbitCandidates[PermuteIndex(shuffleRounds, phase0.ValidatorIndex(i), total, seed)])
	}

	sort.Slice(orbit, func(i, j int) bool { return orbit[i] < orbit[j] })

	return orbit
}

// GetGenesisAttestingSets is initialize_attesting_sets of the pq fork at the genesis epoch: the
// attesting sets of the genesis epoch and the next, at their position modulo
// ATTESTING_SET_EPOCHS, and empty sets of epoch 0 elsewhere.
func GetGenesisAttestingSets(clConfig *beaconconfig.Config, validators []*phase0.Validator, genesisBlockHash phase0.Hash32) ([]*AttestingSet, error) {
	setEpochs := clConfig.GetUintDefault("ATTESTING_SET_EPOCHS", 3)
	setLimit := clConfig.GetUintDefault("ATTESTING_SET_LIMIT", 16384)
	coreSize := clConfig.GetUintDefault("CORE_SIZE", 7168)
	orbitSize := clConfig.GetUintDefault("ORBIT_SIZE", 1024)
	slotsPerEpoch := clConfig.GetUintDefault("SLOTS_PER_EPOCH", 32)
	farFutureEpoch := phase0.Epoch(clConfig.GetUintDefault("FAR_FUTURE_EPOCH", 18446744073709551615))
	// get_core_rank ranks by the gap to MAX_EFFECTIVE_BALANCE_IZAR.
	maxEffectiveBalance := MaxEffectiveBalanceIzar(clConfig)
	domainOrbit := clConfig.GetBytesDefault("DOMAIN_ORBIT", []byte{0x12, 0x00, 0x00, 0x00})

	shuffleRoundCount := clConfig.GetUintDefault("SHUFFLE_ROUND_COUNT", 90)
	if shuffleRoundCount > 255 {
		shuffleRoundCount = 255
	}

	if setEpochs < 2 {
		return nil, fmt.Errorf("ATTESTING_SET_EPOCHS is %d, the genesis needs at least 2", setEpochs)
	}

	if coreSize+orbitSize > setLimit {
		return nil, fmt.Errorf("CORE_SIZE (%d) + ORBIT_SIZE (%d) exceeds ATTESTING_SET_LIMIT (%d)", coreSize, orbitSize, setLimit)
	}

	sets := make([]*AttestingSet, setEpochs)
	for i := range sets {
		sets[i] = &AttestingSet{
			Core:  []phase0.ValidatorIndex{},
			Orbit: []phase0.ValidatorIndex{},
		}
	}

	const epoch = phase0.Epoch(0)

	eligible := make([]phase0.ValidatorIndex, 0, len(validators))

	for _, index := range GetAttestingCandidates(validators, epoch) {
		if validators[index].ExitEpoch == farFutureEpoch {
			eligible = append(eligible, index)
		}
	}

	rankSeed := computeGenesisSeed(genesisBlockHash, epoch, phase0.DomainType(domainOrbit))
	ranks := make(map[phase0.ValidatorIndex]coreRank, len(eligible))

	for _, index := range eligible {
		ranks[index] = getCoreRank(validators, rankSeed, maxEffectiveBalance, index)
	}

	sort.Slice(eligible, func(i, j int) bool { return ranks[eligible[i]].less(ranks[eligible[j]]) })

	core := eligible[:min(coreSize, uint64(len(eligible)))]
	coreIndices := make(map[phase0.ValidatorIndex]bool, len(core))

	for _, index := range core {
		coreIndices[index] = true
	}

	for _, nextEpoch := range []phase0.Epoch{epoch, epoch + 1} {
		candidates := GetAttestingCandidates(validators, nextEpoch)
		orbitCandidates := make([]phase0.ValidatorIndex, 0, len(candidates))

		for _, index := range candidates {
			if !coreIndices[index] {
				orbitCandidates = append(orbitCandidates, index)
			}
		}

		if uint64(len(candidates)) < slotsPerEpoch {
			return nil, fmt.Errorf("epoch %d has %d attesting candidates, at least SLOTS_PER_EPOCH (%d) are needed", nextEpoch, len(candidates), slotsPerEpoch)
		}

		orbitSeed := computeGenesisSeed(genesisBlockHash, nextEpoch, phase0.DomainType(domainOrbit))

		sets[uint64(nextEpoch)%setEpochs] = &AttestingSet{
			Epoch:               nextEpoch,
			Core:                append([]phase0.ValidatorIndex{}, core...),
			Orbit:               computeOrbitIndices(orbitCandidates, orbitSeed, orbitSize, uint8(shuffleRoundCount)), //nolint:gosec,nolintlint // capped at 255 above
			OrbitCandidateCount: uint64(len(orbitCandidates)),
		}
	}

	return sets, nil
}
