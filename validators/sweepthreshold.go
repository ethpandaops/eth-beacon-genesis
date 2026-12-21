package validators

import "encoding/binary"

// SweepThresholdLimits are the consensus config values the sweep threshold of an
// Izar validator is derived from.
type SweepThresholdLimits struct {
	EffectiveBalanceIncrement uint64
	MinActivationBalance      uint64
	MaxEffectiveBalanceIzar   uint64
}

// SweepThreshold returns the max_effective_balance that Izar's
// get_validator_from_deposit gives a validator with these withdrawal credentials
// (EIP-8148). Bytes 1 and 2 of the credentials hold the requested threshold as a
// little-endian count of EFFECTIVE_BALANCE_INCREMENT. A request outside
// [MIN_ACTIVATION_BALANCE, MAX_EFFECTIVE_BALANCE_IZAR], including the zero bytes of
// ordinary credentials, resolves to MAX_EFFECTIVE_BALANCE_IZAR.
func SweepThreshold(withdrawalCredentials []byte, limits SweepThresholdLimits) uint64 {
	increments := uint64(binary.LittleEndian.Uint16(withdrawalCredentials[1:3]))
	requested := increments * limits.EffectiveBalanceIncrement

	if requested < limits.MinActivationBalance || requested > limits.MaxEffectiveBalanceIzar {
		return limits.MaxEffectiveBalanceIzar
	}

	return requested
}
