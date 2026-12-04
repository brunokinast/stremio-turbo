package diag

import (
	"slices"
	"testing"
)

func TestRingKeepsNewest(t *testing.T) {
	r := NewRing[int](3)
	for i := 1; i <= 5; i++ {
		r.Add(i)
	}
	if got := r.Items(); !slices.Equal(got, []int{3, 4, 5}) || r.Len() != 3 {
		t.Fatalf("items = %v", got)
	}
}
