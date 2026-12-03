package validators

import (
	"encoding/hex"
	"path/filepath"
	"testing"

	leanxmss "github.com/nalepae/go-leanxmss"
	"github.com/tyler-smith/go-bip39"
)

const pqTestMnemonic = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"

func TestPQSeedVectors(t *testing.T) {
	mnemonicSeed := bip39.NewSeed(pqTestMnemonic, "TREZOR")
	rawSeed, _ := hex.DecodeString("3141592653589793238462643383279502884197169399375105820974944592")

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
			path:        "m/5326/3600/1/0/0",
			accountSeed: "78897286a417216b2c8fed7023496767bff03e25ce194c3c8123ab1a93feaed1",
			xmssSeed:    "aa81fb7ad2abaadad451a643181480e0c96b3edbfd71a09aea5fe5032072227e",
			vrfSeed:     "e5048c4e07939596458c5b78ce63143c8ba44d228254ab5d8e8325349d740b42",
		},
		{
			seed: mnemonicSeed, chainID: 1, role: PQRoleValidator, account: 1,
			path:        "m/5326/3600/1/0/1",
			accountSeed: "6f2f82f43e691d722ec3b2c3c6acd4e27e171089c32147e5b9287d18be9c34c1",
			xmssSeed:    "635f163bd9e56ed4bfd6728a222848d9b165dc239f14addaa92f0831549555bb",
			vrfSeed:     "8d3511f06d95a8e1a6ec04693bb5ad23c6315981472872529f70ef95795f528b",
		},
		{
			seed: mnemonicSeed, chainID: 1, role: PQRoleBuilder, account: 0,
			path:        "m/5326/3600/1/1/0",
			accountSeed: "c7e588290de2bacb01c12a2fdab2e5cb7d92d3eaa0ca7dd4964cc5dadc0004c6",
			xmssSeed:    "00d635c0a0c0ff0790158dde24c629ccfdf0e91ee5d3d871fc902a470b68c203",
		},
		{
			seed: mnemonicSeed, chainID: 560048, role: PQRoleValidator, account: 0,
			path:        "m/5326/3600/560048/0/0",
			accountSeed: "0c605f1757ec93579bd21b36fc405485831805b12c83f7192a6d8e2e2288f029",
			xmssSeed:    "0e3230b57757ab5f11b934431ddf1e487ef36d66bbd334b00aec0e70f95345ea",
			vrfSeed:     "170aed89e7a5927d5d51f4879f26c35f20fc09fdc4d921bae4e9decd336b8e53",
		},
		{
			seed: rawSeed, chainID: 2147483647, role: PQRoleValidator, account: 2147483647,
			path:        "m/5326/3600/2147483647/0/2147483647",
			accountSeed: "467efb6bfc0ee03abf8895395464b3b44600de04dd19d1454ca105ddccc3d0c6",
			xmssSeed:    "3379ba16de185155bdb07f291453a6bd7892c2ec2bd18ee4133d849a38b29ca6",
			vrfSeed:     "44c79c2244df1d8e6b4b30393e223681ed1e6f60c8d74640a63dcd7841b49ca6",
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

func TestPQKeystorePubkeyVector(t *testing.T) {
	accountSeed, err := PQAccountSeed(bip39.NewSeed(pqTestMnemonic, "TREZOR"), 1, PQRoleValidator, 0)
	if err != nil {
		t.Fatal(err)
	}

	xmssSeed, err := PQXMSSSeed(accountSeed)
	if err != nil {
		t.Fatal(err)
	}

	if got := hex.EncodeToString(leanxmss.NewKeyFromSeed(xmssSeed).PublicKey().Bytes()); got != "9023e9124c4c6a0af5f47af8c4d042dcb93c2341654d727c3d8ec48199d05b04" {
		t.Fatalf("unexpected leanXMSS public key %s", got)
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

	vals, err := GenerateValidatorsByMnemonic(mnemonicsFile, &XMSSPubkeySource{CacheDir: cacheDir, ChainID: 1})
	if err != nil {
		t.Fatalf("failed to load validators from mnemonics: %v", err)
	}

	if vals[0].PQKeys.VRFRoot == [32]byte{} {
		t.Fatal("expected the validator to have a vrf root")
	}

	if vals[1].PQKeys.XMSSPublicKey == vals[0].PQKeys.XMSSPublicKey || vals[1].PQKeys.XMSSPublicKey == [32]byte{} {
		t.Fatal("expected the builder to have its own leanXMSS public key")
	}

	if vals[1].PQKeys.VRFRoot != [32]byte{} {
		t.Fatal("expected the builder to have no vrf root")
	}

	for _, role := range []string{"validator", "builder"} {
		files, err := filepath.Glob(filepath.Join(cacheDir, "*-1-"+role+".bin"))
		if err != nil || len(files) != 1 {
			t.Fatalf("expected one %s cache file, got %v (%v)", role, files, err)
		}
	}
}
