package providersmaster

import (
	"math"
	"math/big"
	"testing"
)

func TestCappedInt64(t *testing.T) {
	t.Parallel()

	twoTo63 := new(big.Int).Lsh(big.NewInt(1), 63)
	twoTo64 := new(big.Int).Lsh(big.NewInt(1), 64)

	tests := []struct {
		name  string
		raw   []byte
		limit int64
		want  int64
	}{
		{name: "empty", raw: nil, limit: maxRatePerMBDay, want: 0},
		{name: "regular", raw: big.NewInt(2279).Bytes(), limit: maxRatePerMBDay, want: 2279},
		{name: "at limit", raw: big.NewInt(maxRatePerMBDay).Bytes(), limit: maxRatePerMBDay, want: maxRatePerMBDay},
		{name: "above limit", raw: big.NewInt(maxRatePerMBDay + 1).Bytes(), limit: maxRatePerMBDay, want: maxRatePerMBDay},
		{name: "2^63", raw: twoTo63.Bytes(), limit: maxRatePerMBDay, want: maxRatePerMBDay},
		{name: "2^64-500", raw: new(big.Int).Sub(twoTo64, big.NewInt(500)).Bytes(), limit: maxRatePerMBDay, want: maxRatePerMBDay},
		{name: "2^64+1627", raw: new(big.Int).Add(twoTo64, big.NewInt(1627)).Bytes(), limit: maxRatePerMBDay, want: maxRatePerMBDay},
		{name: "int64 max", raw: big.NewInt(math.MaxInt64).Bytes(), limit: math.MaxInt64, want: math.MaxInt64},
		{name: "above int64 max", raw: twoTo63.Bytes(), limit: math.MaxInt64, want: math.MaxInt64},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := cappedInt64(tt.raw, tt.limit)
			if got != tt.want {
				t.Fatalf("cappedInt64() = %v, want %v", got, tt.want)
			}
		})
	}
}
