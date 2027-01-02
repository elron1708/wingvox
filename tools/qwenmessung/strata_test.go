package main

import "testing"

func TestStrataLaesstDemSpielPlatz(t *testing.T) {
	for _, frei := range []int{0, 5000, 9460, 15400} {
		for _, sparsam := range []bool{true, false} {
			r := strataReserve(frei, sparsam)
			if r < 3072 {
				t.Errorf("%d MB frei: nur %d MB Reserve", frei, r)
			}
			if sparsam && frei-r > 4608 {
				t.Errorf("%d MB frei: sparsam belegt %d MB", frei, frei-r)
			}
		}
	}
}
