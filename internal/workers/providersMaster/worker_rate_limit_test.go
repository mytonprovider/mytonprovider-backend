package providersmaster

import (
	"math/big"
	"testing"
)

func TestRatePerMBDayFromBytes(t *testing.T) {
	t.Parallel()

	twoTo63 := new(big.Int).Lsh(big.NewInt(1), 63)
	twoTo64 := new(big.Int).Lsh(big.NewInt(1), 64)

	tests := []struct {
		name string
		raw  []byte
		want int64
	}{
		{name: "empty", raw: nil, want: 0},
		{name: "regular", raw: big.NewInt(2279).Bytes(), want: 2279},
		{name: "at limit", raw: big.NewInt(maxRatePerMBDay).Bytes(), want: maxRatePerMBDay},
		{name: "above limit", raw: big.NewInt(maxRatePerMBDay + 1).Bytes(), want: maxRatePerMBDay},
		{name: "2^63", raw: twoTo63.Bytes(), want: maxRatePerMBDay},
		{name: "2^64-500", raw: new(big.Int).Sub(twoTo64, big.NewInt(500)).Bytes(), want: maxRatePerMBDay},
		{name: "2^64+1627", raw: new(big.Int).Add(twoTo64, big.NewInt(1627)).Bytes(), want: maxRatePerMBDay},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := ratePerMBDayFromBytes(tt.raw)
			if got != tt.want {
				t.Fatalf("ratePerMBDayFromBytes() = %v, want %v", got, tt.want)
			}
		})
	}
}
