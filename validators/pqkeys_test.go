package validators

import (
	"encoding/binary"
	"testing"

	"golang.org/x/crypto/sha3"
	leanpq "leanvm.org/go"
)

// shake36 is the first 36 bytes of SHAKE256, the hash of the VRF tree.
func shake36(data ...[]byte) (out [36]byte) {
	h := sha3.NewShake256()
	for _, d := range data {
		_, _ = h.Write(d)
	}

	_, _ = h.Read(out[:])

	return out
}

// TestVRFRootMatchesSpec checks that the specification's is_valid_vrf_proof accepts a
// proof of the key a VRF root is derived from.
func TestVRFRootMatchesSpec(t *testing.T) {
	const (
		vrfTreeDepth = 32
		slot         = uint64(777)
	)

	seed := [32]byte{1, 2, 3}
	slots := PQRange{First: 0, Last: 1023}

	root, err := VRFRoot(seed, slots)
	if err != nil {
		t.Fatal(err)
	}

	key, err := leanpq.VrfKeyFromSeedPruned(seed, slots.First, slots.Last)
	if err != nil {
		t.Fatal(err)
	}
	defer key.Close()

	proof, err := key.Proof(uint32(slot))
	if err != nil {
		t.Fatal(err)
	}

	var index [8]byte

	binary.LittleEndian.PutUint64(index[:], slot)

	value := shake36([]byte("VRF_LEAF"), proof[:36], index[:])

	for height := range vrfTreeDepth {
		sibling := proof[36*(height+1) : 36*(height+2)]
		if slot>>height&1 == 1 {
			value = shake36(sibling, value[:])
		} else {
			value = shake36(value[:], sibling)
		}
	}

	if value != root {
		t.Fatalf("proof leads to %x, vrf root is %x", value, root)
	}

	other, err := VRFRoot(seed, PQRange{First: 0, Last: 2047})
	if err != nil {
		t.Fatal(err)
	}

	if other == root {
		t.Fatal("expected a key over other slots to have another root")
	}
}

func TestParsePQRange(t *testing.T) {
	tests := []struct {
		input    string
		expected PQRange
		text     string
		wantErr  bool
	}{
		{input: "0:1023", expected: PQRange{First: 0, Last: 1023}, text: "0:1023"},
		{input: " 5 : 5 ", expected: PQRange{First: 5, Last: 5}, text: "5:5"},
		{input: "full", expected: PQFullRange, text: "full"},
		{input: "0:4294967295", expected: PQFullRange, text: "full"},
		{input: "10:9", wantErr: true},
		{input: "0:4294967296", wantErr: true},
		{input: "1024", wantErr: true},
		{input: "", wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			got, err := ParsePQRange(test.input)
			if test.wantErr {
				if err == nil {
					t.Fatalf("expected an error, got %v", got)
				}

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			if got != test.expected || got.String() != test.text {
				t.Fatalf("got %v (%s), want %v (%s)", got, got, test.expected, test.text)
			}
		})
	}
}
