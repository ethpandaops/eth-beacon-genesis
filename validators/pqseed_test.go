package validators

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/tyler-smith/go-bip39"
)

const pqTestMnemonic = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"

func TestPQSeedVectors(t *testing.T) {
	mnemonicSeed := bip39.NewSeed(pqTestMnemonic, "TREZOR")

	cases := []struct {
		seed        []byte
		chainID     uint64
		role        PQRole
		account     uint64
		path        string
		accountSeed string
		xmssSeed    string
		vrfSeed     string
	}{
		{
			seed: mnemonicSeed, chainID: 1, role: PQRoleValidator, account: 0,
			path:        "m/5326/3600/1/0/0/0",
			accountSeed: "ee1d40066f53bd0d20a88ab57c1280de92664310e9d761cbbdaeca74a4f423ee",
			xmssSeed:    "ba3b36677abd2e43ea745ce0e5edb213f30ed7d9e57d12af13108bfca66f4143",
			vrfSeed:     "e1519a65ee50baa9d450c011348cc35676a172de941b5f38b627e104001ede12",
		},
		{
			seed: mnemonicSeed, chainID: 1, role: PQRoleValidator, account: 1,
			path:        "m/5326/3600/1/0/1/0",
			accountSeed: "608358cb660b25413ae950b20d1b48a247e48b4639cb367d9d7e0864949217ac",
			xmssSeed:    "c8d90e161986b65ba4006bde8028cdb6d6e4a48fa7d5deaea918a41024d93da4",
			vrfSeed:     "0456e2076e24bd7881540204d23594b8531e75fdbcd63e03013b56b90efc3149",
		},
		{
			seed: mnemonicSeed, chainID: 1, role: PQRoleBuilder, account: 0,
			path:        "m/5326/3600/1/1/0/0",
			accountSeed: "470b58a1f4c83393bb23a1624580572e97498ee71db90638020242ba5e32dfb8",
			xmssSeed:    "52789e0af71ff8a311bb238c676102c07041405c3459462593751183b1914791",
		},
		{
			seed: mnemonicSeed, chainID: 560048, role: PQRoleValidator, account: 0,
			path:        "m/5326/3600/560048/0/0/0",
			accountSeed: "18a45e80de0890e3fd960d7c292d99d1f1e47c2f718ca3519a3882765a58374e",
			xmssSeed:    "77b9c9d51131b2838a1925b1a96b13a8d4365ab2d7422d2ce09cad8b0164101a",
			vrfSeed:     "895afc24e4eb57281c848149244f667446b10ad73f327e0eb5e60471563b4fed",
		},
	}

	for _, c := range cases {
		t.Run(c.path, func(t *testing.T) {
			if got := PQAccountPath(c.chainID, c.role, c.account); got != c.path {
				t.Fatalf("path: got %s, want %s", got, c.path)
			}

			accountSeed, err := PQAccountSeed(c.seed, c.chainID, c.role, c.account)
			if err != nil {
				t.Fatal(err)
			}

			if got := hex.EncodeToString(accountSeed[:]); got != c.accountSeed {
				t.Fatalf("account seed: got %s, want %s", got, c.accountSeed)
			}

			xmssSeed, err := PQXMSSSeed(accountSeed)
			if err != nil {
				t.Fatal(err)
			}

			if got := hex.EncodeToString(xmssSeed[:]); got != c.xmssSeed {
				t.Fatalf("xmss seed: got %s, want %s", got, c.xmssSeed)
			}

			if c.vrfSeed == "" {
				return
			}

			vrfSeed, err := PQVRFSeed(accountSeed)
			if err != nil {
				t.Fatal(err)
			}

			if got := hex.EncodeToString(vrfSeed[:]); got != c.vrfSeed {
				t.Fatalf("vrf seed: got %s, want %s", got, c.vrfSeed)
			}
		})
	}
}

func TestPQAccountSeedRefusals(t *testing.T) {
	seed := bip39.NewSeed(pqTestMnemonic, "")

	if _, err := PQAccountSeed(seed[:15], 1, PQRoleValidator, 0); err == nil {
		t.Error("expected a short seed to be refused")
	}

	if _, err := PQAccountSeed(seed, 0, PQRoleValidator, 0); err == nil {
		t.Error("expected chain id 0 to be refused")
	}

	if _, err := PQAccountSeed(seed, 1<<31, PQRoleValidator, 0); err == nil {
		t.Error("expected chain id 2^31 to be refused")
	}

	if _, err := PQAccountSeed(seed, 1, PQRole(2), 0); err == nil {
		t.Error("expected an unknown role to be refused")
	}

	if _, err := PQAccountSeed(seed, 1, PQRoleValidator, 1<<31); err == nil {
		t.Error("expected account 2^31 to be refused")
	}
}

func TestGenerateValidatorsByMnemonic_PQBuilderKeys(t *testing.T) {
	mnemonicsFile := createTestMnemonicsFile(t, `
- mnemonic: "`+pqTestMnemonic+`"
  start: 0
  count: 1
- mnemonic: "`+pqTestMnemonic+`"
  start: 0
  count: 1
  wd_prefix: "0xB0"
  wd_address: "0x1234567890abcdef1234567890abcdef12345678"
`)

	cacheDir := t.TempDir()

	vals, err := GenerateValidatorsByMnemonic(mnemonicsFile, &XMSSPubkeySource{CacheDir: cacheDir, ChainID: 1, XMSSLeaves: &PQRange{First: 0, Last: 1023}, VRFSlots: &PQRange{First: 0, Last: 1023}})
	if err != nil {
		t.Fatalf("failed to load validators from mnemonics: %v", err)
	}

	if vals[0].PQKeys.VRFRoot == [VRFRootSize]byte{} {
		t.Fatal("expected the validator to have a vrf root")
	}

	if vals[1].PQKeys.XMSSPublicKey == vals[0].PQKeys.XMSSPublicKey || vals[1].PQKeys.XMSSPublicKey == [XMSSPubkeySize]byte{} {
		t.Fatal("expected the builder to have its own leanXMSS public key")
	}

	if vals[1].PQKeys.VRFRoot != [VRFRootSize]byte{} {
		t.Fatal("expected the builder to have no vrf root")
	}

	for _, role := range []string{"validator", "builder"} {
		files, err := filepath.Glob(filepath.Join(cacheDir, "*-1-"+role+"-g0.bin"))
		if err != nil || len(files) != 1 {
			t.Fatalf("expected one %s cache file, got %v (%v)", role, files, err)
		}
	}

	params, err := filepath.Glob(filepath.Join(cacheDir, "*-1-builder-g0.json"))
	if err != nil || len(params) != 1 {
		t.Fatalf("expected one builder parameters file, got %v (%v)", params, err)
	}

	if data, err := os.ReadFile(params[0]); err != nil || string(data) != `{"leanvm":"0.25","xmss_leaves":"0:1023"}`+"\n" {
		t.Fatalf("unexpected builder key parameters %q (%v)", data, err)
	}
}
