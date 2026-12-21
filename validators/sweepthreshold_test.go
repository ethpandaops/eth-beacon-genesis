package validators

import "testing"

func TestSweepThreshold(t *testing.T) {
	limits := SweepThresholdLimits{
		EffectiveBalanceIncrement: 1_000_000_000,
		MinActivationBalance:      32_000_000_000,
		MaxEffectiveBalanceIzar:   8_192_000_000_000,
	}

	tests := []struct {
		name string
		lo   byte
		hi   byte
		want uint64
	}{
		{name: "unset bytes resolve to the cap", want: 8_192_000_000_000},
		{name: "below the activation balance resolves to the cap", lo: 31, want: 8_192_000_000_000},
		{name: "activation balance is kept", lo: 32, want: 32_000_000_000},
		{name: "little-endian count", lo: 0x00, hi: 0x08, want: 2_048_000_000_000},
		{name: "cap is kept", lo: 0x00, hi: 0x20, want: 8_192_000_000_000},
		{name: "above the cap resolves to the cap", lo: 0x01, hi: 0x20, want: 8_192_000_000_000},
		{name: "largest count resolves to the cap", lo: 0xff, hi: 0xff, want: 8_192_000_000_000},
	}

	for _, prefix := range []byte{0x00, 0x01, 0x02} {
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				creds := make([]byte, 32)
				creds[0], creds[1], creds[2] = prefix, tc.lo, tc.hi

				if got := SweepThreshold(creds, limits); got != tc.want {
					t.Errorf("prefix 0x%02x: SweepThreshold() = %d, want %d", prefix, got, tc.want)
				}
			})
		}
	}
}
