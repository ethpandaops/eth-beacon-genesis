package beaconutils

import (
	"encoding/binary"
	"fmt"

	"github.com/ethpandaops/go-eth2-client/spec/phase0"

	"github.com/ethpandaops/eth-beacon-genesis/beaconconfig"
	"github.com/ethpandaops/eth-beacon-genesis/validators"
)

// MaxEffectiveBalanceIzar returns MAX_EFFECTIVE_BALANCE_IZAR, the cap of a validator's
// max_effective_balance from Izar on and the weight Izar's balance-weighted selections
// (proposers, PTC) and pq's get_core_rank compare effective balances against.
func MaxEffectiveBalanceIzar(cfg *beaconconfig.Config) uint64 {
	return cfg.GetUintDefault("MAX_EFFECTIVE_BALANCE_IZAR", 8_192_000_000_000)
}

// IzarSweepThreshold returns the max_effective_balance Izar's get_validator_from_deposit gives a
// validator with these withdrawal credentials: bytes 1 and 2, little-endian, count
// EFFECTIVE_BALANCE_INCREMENT. A count below MIN_ACTIVATION_BALANCE or above
// MAX_EFFECTIVE_BALANCE_IZAR becomes MAX_EFFECTIVE_BALANCE_IZAR, so a credential that leaves
// those bytes zero (any 0x01 or 0x02 credential an ordinary deposit makes) gets the cap.
func IzarSweepThreshold(cfg *beaconconfig.Config, withdrawalCredentials []byte) phase0.Gwei {
	increment := cfg.GetUintDefault("EFFECTIVE_BALANCE_INCREMENT", 1_000_000_000)
	minActivationBalance := cfg.GetUintDefault("MIN_ACTIVATION_BALANCE", 32_000_000_000)
	maxEffectiveBalance := MaxEffectiveBalanceIzar(cfg)

	requested := uint64(binary.LittleEndian.Uint16(withdrawalCredentials[1:3])) * increment
	if requested < minActivationBalance || requested > maxEffectiveBalance {
		return phase0.Gwei(maxEffectiveBalance)
	}

	return phase0.Gwei(requested)
}

// IzarGenesisValidator is a genesis validator under Izar's rules, which pq keeps: the
// phase0-shaped fields the selection helpers read, with the effective balance capped by the
// validator's own MaxEffectiveBalance rather than by its credential prefix.
type IzarGenesisValidator struct {
	*phase0.Validator

	MaxEffectiveBalance phase0.Gwei
}

// GetGenesisValidatorsIzar builds the genesis validators of a fork that keeps Izar's
// validator record. Each record is get_validator_from_deposit's: max_effective_balance is
// IzarSweepThreshold of the credentials and the effective balance is the balance rounded down
// to EFFECTIVE_BALANCE_INCREMENT, capped at it. An active validator is active from epoch 0
// once its effective balance reaches MIN_ACTIVATION_BALANCE. A validator without a balance gets
// MAX_EFFECTIVE_BALANCE, as GetGenesisBalances gives it.
func GetGenesisValidatorsIzar(cfg *beaconconfig.Config, vals []*validators.Validator) ([]*IzarGenesisValidator, error) {
	defaultBalance := cfg.GetUintDefault("MAX_EFFECTIVE_BALANCE", 32_000_000_000)
	increment := cfg.GetUintDefault("EFFECTIVE_BALANCE_INCREMENT", 1_000_000_000)
	minActivationBalance := phase0.Gwei(cfg.GetUintDefault("MIN_ACTIVATION_BALANCE", 32_000_000_000))
	farFutureEpoch := phase0.Epoch(cfg.GetUintDefault("FAR_FUTURE_EPOCH", 18446744073709551615))

	records := make([]*IzarGenesisValidator, 0, len(vals))

	for i, val := range vals {
		if val == nil {
			return nil, fmt.Errorf("validator at index %d is nil", i)
		}

		if len(val.WithdrawalCredentials) != 32 {
			return nil, fmt.Errorf("validator at index %d has %d bytes of withdrawal credentials", i, len(val.WithdrawalCredentials))
		}

		balance := defaultBalance
		if val.Balance != nil {
			balance = *val.Balance
		}

		maxEffectiveBalance := IzarSweepThreshold(cfg, val.WithdrawalCredentials)
		effectiveBalance := min(phase0.Gwei(balance-balance%increment), maxEffectiveBalance)

		validator := &phase0.Validator{
			PublicKey:                  val.PublicKey,
			WithdrawalCredentials:      val.WithdrawalCredentials,
			EffectiveBalance:           effectiveBalance,
			ActivationEligibilityEpoch: farFutureEpoch,
			ActivationEpoch:            farFutureEpoch,
			ExitEpoch:                  farFutureEpoch,
			WithdrawableEpoch:          farFutureEpoch,
		}

		switch val.Status {
		case validators.ValidatorStatusActive:
			if effectiveBalance >= minActivationBalance {
				validator.ActivationEligibilityEpoch = 0
				validator.ActivationEpoch = 0
			}
		case validators.ValidatorStatusSlashed, validators.ValidatorStatusExited:
			validator.Slashed = val.Status == validators.ValidatorStatusSlashed
			validator.ActivationEligibilityEpoch = 0
			validator.ActivationEpoch = 0
			validator.ExitEpoch = 0
			validator.WithdrawableEpoch = 0
		}

		records = append(records, &IzarGenesisValidator{Validator: validator, MaxEffectiveBalance: maxEffectiveBalance})
	}

	return records, nil
}

// PhaseZeroValidators returns the phase0-shaped records the selection helpers take.
func PhaseZeroValidators(records []*IzarGenesisValidator) []*phase0.Validator {
	out := make([]*phase0.Validator, len(records))
	for i, record := range records {
		out[i] = record.Validator
	}

	return out
}
