package validators

import (
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"

	"github.com/sirupsen/logrus"
)

const (
	DefaultBalanceTierChunk uint64 = 25

	gweiPerETH = 1_000_000_000
)

// BalanceTier is a range of genesis balances in gwei, both ends included, and the
// number of consecutive chunks of validators it gets in each round.
type BalanceTier struct {
	Min    uint64
	Max    uint64
	Weight uint64
}

// BalanceTierLimits are the balance limits of the consensus config the tiers are
// checked against.
type BalanceTierLimits struct {
	EffectiveBalanceIncrement  uint64
	MinActivationBalance       uint64
	MaxEffectiveBalance        uint64
	MaxEffectiveBalanceElectra uint64
	ElectraActive              bool
	// SweepThresholds, when set, caps each validator at the sweep threshold of its
	// withdrawal credentials instead, as from Izar on (EIP-8148).
	SweepThresholds *SweepThresholdLimits
}

// BalanceTierSummary describes the balances a tier assigned.
type BalanceTierSummary struct {
	Tier  BalanceTier
	Count uint64
	Min   uint64
	Max   uint64
	Total uint64
}

// ParseBalanceTiers parses "<min>-<max>[:<weight>],...", with balances in ETH (up to
// nine decimals) and a weight of 1 when left out, e.g. "1000-2000:1,32-100:2".
func ParseBalanceTiers(s string) ([]BalanceTier, error) {
	if strings.TrimSpace(s) == "" {
		return nil, fmt.Errorf("no balance tiers")
	}

	parts := strings.Split(s, ",")
	tiers := make([]BalanceTier, 0, len(parts))

	for _, part := range parts {
		part = strings.TrimSpace(part)

		rangePart, weightPart, hasWeight := strings.Cut(part, ":")

		minPart, maxPart, ok := strings.Cut(rangePart, "-")
		if !ok {
			return nil, fmt.Errorf("bad balance tier %q: want <min>-<max>[:<weight>]", part)
		}

		minGwei, err := parseETH(minPart)
		if err != nil {
			return nil, fmt.Errorf("bad balance tier %q: %w", part, err)
		}

		maxGwei, err := parseETH(maxPart)
		if err != nil {
			return nil, fmt.Errorf("bad balance tier %q: %w", part, err)
		}

		if maxGwei < minGwei {
			return nil, fmt.Errorf("bad balance tier %q: the maximum is below the minimum", part)
		}

		weight := uint64(1)

		if hasWeight {
			weight, err = strconv.ParseUint(strings.TrimSpace(weightPart), 10, 64)
			if err != nil || weight == 0 || weight > 1_000_000 {
				return nil, fmt.Errorf("bad balance tier %q: the weight is not a number from 1 to 1000000", part)
			}
		}

		tiers = append(tiers, BalanceTier{Min: minGwei, Max: maxGwei, Weight: weight})
	}

	return tiers, nil
}

func parseETH(s string) (uint64, error) {
	s = strings.TrimSpace(s)

	whole, frac, hasFrac := strings.Cut(s, ".")

	eth, err := strconv.ParseUint(whole, 10, 64)
	if err != nil || eth > (1<<64-1)/gweiPerETH {
		return 0, fmt.Errorf("%q is not a balance in ETH", s)
	}

	gwei := eth * gweiPerETH

	if hasFrac {
		if frac == "" || len(frac) > 9 {
			return 0, fmt.Errorf("%q is not a balance in ETH with at most 9 decimals", s)
		}

		fracGwei, err := strconv.ParseUint(frac+strings.Repeat("0", 9-len(frac)), 10, 64)
		if err != nil {
			return 0, fmt.Errorf("%q is not a balance in ETH", s)
		}

		if fracGwei > 1<<64-1-gwei {
			return 0, fmt.Errorf("%q is not a balance in ETH", s)
		}

		gwei += fracGwei
	}

	return gwei, nil
}

func (t BalanceTier) String() string {
	return fmt.Sprintf("%s-%s:%d", formatETH(t.Min), formatETH(t.Max), t.Weight)
}

func formatETH(gwei uint64) string {
	if gwei%gweiPerETH == 0 {
		return strconv.FormatUint(gwei/gweiPerETH, 10)
	}

	return strings.TrimRight(fmt.Sprintf("%d.%09d", gwei/gweiPerETH, gwei%gweiPerETH), "0")
}

// ApplyBalanceTiers sets the balance of the validators (not builders) in list order:
// the list is walked in chunks of chunkSize validators, the chunks go to the tiers in
// turn, each tier taking as many consecutive chunks as its weight, and every validator
// of a chunk gets a balance drawn uniformly from the multiples of
// EFFECTIVE_BALANCE_INCREMENT in the range of its tier. Validators whose balance was
// given explicitly keep it.
func ApplyBalanceTiers(vals []*Validator, tiers []BalanceTier, chunkSize, seed uint64, limits BalanceTierLimits) ([]BalanceTierSummary, error) {
	if len(tiers) == 0 {
		return nil, fmt.Errorf("no balance tiers")
	}

	if chunkSize == 0 {
		return nil, fmt.Errorf("the balance tier chunk size must be at least 1")
	}

	increment := limits.EffectiveBalanceIncrement
	if increment == 0 {
		return nil, fmt.Errorf("EFFECTIVE_BALANCE_INCREMENT is 0")
	}

	pattern := make([]int, 0)

	for i, tier := range tiers {
		if tier.Min%increment != 0 || tier.Max%increment != 0 {
			return nil, fmt.Errorf("balance tier %s: both ends must be multiples of EFFECTIVE_BALANCE_INCREMENT (%s ETH)", tier, formatETH(increment))
		}

		if tier.Min < limits.MinActivationBalance {
			logrus.Warnf("balance tier %s starts below MIN_ACTIVATION_BALANCE (%s ETH): its validators below it are not active at genesis", tier, formatETH(limits.MinActivationBalance))
		}

		for range tier.Weight {
			pattern = append(pattern, i)
		}
	}

	summaries := make([]BalanceTierSummary, len(tiers))
	for i, tier := range tiers {
		summaries[i] = BalanceTierSummary{Tier: tier}
	}

	rng := rand.New(rand.NewPCG(seed, seed)) //nolint:gosec // deterministic balances, not security-sensitive
	position := uint64(0)

	for idx, val := range vals {
		if val.WithdrawalCredentials[0] == BuilderWithdrawalPrefix {
			continue
		}

		tierIndex := pattern[(position/chunkSize)%uint64(len(pattern))]
		tier := tiers[tierIndex]
		position++

		balance := tier.Min + rng.Uint64N((tier.Max-tier.Min)/increment+1)*increment

		if val.BalanceExplicit {
			continue
		}

		maxBalance := limits.MaxEffectiveBalance

		switch {
		case limits.SweepThresholds != nil && val.WithdrawalCredentials[0] == 0x00:
			// BLS credentials carry no sweep threshold: an Izar genesis caps them at
			// MIN_ACTIVATION_BALANCE.
			maxBalance = limits.SweepThresholds.MinActivationBalance
		case limits.SweepThresholds != nil:
			maxBalance = SweepThreshold(val.WithdrawalCredentials, *limits.SweepThresholds)
		case limits.ElectraActive && val.WithdrawalCredentials[0] == 0x02:
			maxBalance = limits.MaxEffectiveBalanceElectra
		}

		if tier.Max > maxBalance {
			return nil, fmt.Errorf("balance tier %s reaches above the max effective balance of validator %d (%s ETH for withdrawal credentials 0x%02x)", tier, idx, formatETH(maxBalance), val.WithdrawalCredentials[0])
		}

		val.Balance = &balance

		summary := &summaries[tierIndex]
		if summary.Count == 0 || balance < summary.Min {
			summary.Min = balance
		}

		if balance > summary.Max {
			summary.Max = balance
		}

		summary.Count++
		summary.Total += balance
	}

	return summaries, nil
}
