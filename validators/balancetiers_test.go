package validators

import (
	"reflect"
	"strings"
	"testing"
)

var testBalanceTierLimits = BalanceTierLimits{
	EffectiveBalanceIncrement:  1_000_000_000,
	MinActivationBalance:       32_000_000_000,
	MaxEffectiveBalance:        32_000_000_000,
	MaxEffectiveBalanceElectra: 2_048_000_000_000,
	ElectraActive:              true,
}

func newTestTierValidators(count int, prefix byte) []*Validator {
	vals := make([]*Validator, count)

	for i := range vals {
		creds := make([]byte, 32)
		creds[0] = prefix
		balance := uint64(32_000_000_000)
		vals[i] = &Validator{WithdrawalCredentials: creds, Balance: &balance}
	}

	return vals
}

func TestParseBalanceTiers(t *testing.T) {
	tiers, err := ParseBalanceTiers("1000-2000:1, 32-100:2,16.5-31.000000001")
	if err != nil {
		t.Fatal(err)
	}

	expected := []BalanceTier{
		{Min: 1000_000_000_000, Max: 2000_000_000_000, Weight: 1},
		{Min: 32_000_000_000, Max: 100_000_000_000, Weight: 2},
		{Min: 16_500_000_000, Max: 31_000_000_001, Weight: 1},
	}

	if !reflect.DeepEqual(tiers, expected) {
		t.Fatalf("got %+v, want %+v", tiers, expected)
	}

	if tiers[2].String() != "16.5-31.000000001:1" {
		t.Fatalf("unexpected tier string %s", tiers[2])
	}

	for _, bad := range []string{"", "100", "100-32", "32-100:0", "32-100:x", "a-100", "32-1.0000000001", "32.-40"} {
		if _, err := ParseBalanceTiers(bad); err == nil {
			t.Errorf("expected %q to be refused", bad)
		}
	}
}

func TestApplyBalanceTiersAssignment(t *testing.T) {
	vals := newTestTierValidators(200, 0x02)

	builderCreds := make([]byte, 32)
	builderCreds[0] = BuilderWithdrawalPrefix
	builderBalance := uint64(64_000_000_000)
	vals = append(vals[:30], append([]*Validator{{WithdrawalCredentials: builderCreds, Balance: &builderBalance}}, vals[30:]...)...)

	explicit := uint64(77_000_000_000)
	vals[100].Balance = &explicit
	vals[100].BalanceExplicit = true

	tiers, err := ParseBalanceTiers("1000-2000:1,32-100:2")
	if err != nil {
		t.Fatal(err)
	}

	summaries, err := ApplyBalanceTiers(vals, tiers, 25, 42, testBalanceTierLimits)
	if err != nil {
		t.Fatal(err)
	}

	position := 0

	for i, val := range vals {
		if val.WithdrawalCredentials[0] == BuilderWithdrawalPrefix {
			if *val.Balance != builderBalance {
				t.Fatalf("builder balance changed to %d", *val.Balance)
			}

			continue
		}

		chunk := position / 25
		position++

		if i == 100 {
			if *val.Balance != explicit {
				t.Fatalf("explicit balance changed to %d", *val.Balance)
			}

			continue
		}

		balance := *val.Balance
		if balance%1_000_000_000 != 0 {
			t.Fatalf("validator %d balance %d is not a whole ETH", i, balance)
		}

		high := chunk%3 == 0
		if high && (balance < 1000_000_000_000 || balance > 2000_000_000_000) {
			t.Fatalf("validator %d of chunk %d has %d, want the 1000-2000 ETH tier", i, chunk, balance)
		}

		if !high && (balance < 32_000_000_000 || balance > 100_000_000_000) {
			t.Fatalf("validator %d of chunk %d has %d, want the 32-100 ETH tier", i, chunk, balance)
		}
	}

	if summaries[0].Count != 74 || summaries[1].Count != 125 {
		t.Fatalf("got %d and %d validators in the tiers, want 74 and 125", summaries[0].Count, summaries[1].Count)
	}

	again := newTestTierValidators(200, 0x02)
	again = append(again[:30], append([]*Validator{{WithdrawalCredentials: builderCreds, Balance: &builderBalance}}, again[30:]...)...)
	again[100].Balance = &explicit
	again[100].BalanceExplicit = true

	if _, err := ApplyBalanceTiers(again, tiers, 25, 42, testBalanceTierLimits); err != nil {
		t.Fatal(err)
	}

	other := newTestTierValidators(201, 0x02)
	if _, err := ApplyBalanceTiers(other, tiers, 25, 43, testBalanceTierLimits); err != nil {
		t.Fatal(err)
	}

	differs := false

	for i := range vals {
		if *again[i].Balance != *vals[i].Balance {
			t.Fatalf("balance of validator %d is not deterministic", i)
		}

		if *other[i].Balance != *vals[i].Balance {
			differs = true
		}
	}

	if !differs {
		t.Fatal("expected another seed to give other balances")
	}
}

func TestApplyBalanceTiersValidation(t *testing.T) {
	tiers, err := ParseBalanceTiers("32-40")
	if err != nil {
		t.Fatal(err)
	}

	_, err = ApplyBalanceTiers(newTestTierValidators(10, 0x01), tiers, 25, 1, testBalanceTierLimits)
	if err == nil || !strings.Contains(err.Error(), "max effective balance") {
		t.Fatalf("expected a tier above 32 ETH to be refused for 0x01 validators, got %v", err)
	}

	preElectra := testBalanceTierLimits
	preElectra.ElectraActive = false

	if _, err = ApplyBalanceTiers(newTestTierValidators(10, 0x02), tiers, 25, 1, preElectra); err == nil {
		t.Fatal("expected a tier above 32 ETH to be refused for 0x02 validators before electra")
	}

	customMax := testBalanceTierLimits
	customMax.MaxEffectiveBalance = 64_000_000_000

	if _, err = ApplyBalanceTiers(newTestTierValidators(10, 0x01), tiers, 25, 1, customMax); err != nil {
		t.Fatalf("expected a tier up to MAX_EFFECTIVE_BALANCE to be accepted for 0x01 validators, got %v", err)
	}

	if _, err = ParseBalanceTiers("32-18446744073.8"); err == nil {
		t.Fatal("expected a balance that overflows uint64 gwei to be refused")
	}

	highTiers, err := ParseBalanceTiers("2000-2049")
	if err != nil {
		t.Fatal(err)
	}

	if _, err = ApplyBalanceTiers(newTestTierValidators(10, 0x02), highTiers, 25, 1, testBalanceTierLimits); err == nil {
		t.Fatal("expected a tier above MAX_EFFECTIVE_BALANCE_ELECTRA to be refused")
	}

	fractional, err := ParseBalanceTiers("32.5-40")
	if err != nil {
		t.Fatal(err)
	}

	if _, err = ApplyBalanceTiers(newTestTierValidators(10, 0x02), fractional, 25, 1, testBalanceTierLimits); err == nil {
		t.Fatal("expected a tier that is not a multiple of EFFECTIVE_BALANCE_INCREMENT to be refused")
	}

	if _, err = ApplyBalanceTiers(newTestTierValidators(10, 0x02), tiers, 0, 1, testBalanceTierLimits); err == nil {
		t.Fatal("expected a chunk size of 0 to be refused")
	}

	izar := testBalanceTierLimits
	izar.SweepThresholds = &SweepThresholdLimits{
		EffectiveBalanceIncrement: 1_000_000_000,
		MinActivationBalance:      32_000_000_000,
		MaxEffectiveBalanceIzar:   8_192_000_000_000,
	}

	if _, err = ApplyBalanceTiers(newTestTierValidators(10, 0x01), highTiers, 25, 1, izar); err != nil {
		t.Fatalf("expected a tier up to MAX_EFFECTIVE_BALANCE_IZAR to be accepted for 0x01 validators from izar on, got %v", err)
	}

	if _, err = ApplyBalanceTiers(newTestTierValidators(10, 0x00), tiers, 25, 1, izar); err == nil {
		t.Fatal("expected a tier above MIN_ACTIVATION_BALANCE to be refused for 0x00 validators from izar on")
	}

	capped := newTestTierValidators(10, 0x02)
	for _, val := range capped {
		val.WithdrawalCredentials[1] = 64 // sweep threshold of 64 ETH
	}

	if _, err = ApplyBalanceTiers(capped, highTiers, 25, 1, izar); err == nil {
		t.Fatal("expected a tier above the sweep threshold of the credentials to be refused")
	}

	lowTiers, err := ParseBalanceTiers("16-31")
	if err != nil {
		t.Fatal(err)
	}

	vals := newTestTierValidators(10, 0x00)
	if _, err = ApplyBalanceTiers(vals, lowTiers, 25, 1, testBalanceTierLimits); err != nil {
		t.Fatalf("expected a tier below MIN_ACTIVATION_BALANCE to be allowed: %v", err)
	}

	for i, val := range vals {
		if *val.Balance < 16_000_000_000 || *val.Balance > 31_000_000_000 {
			t.Fatalf("validator %d has %d, want 16-31 ETH", i, *val.Balance)
		}
	}
}
