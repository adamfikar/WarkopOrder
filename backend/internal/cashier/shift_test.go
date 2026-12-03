package cashier

import "testing"

func TestShiftReconciliation(t *testing.T) {
	// Opening 200k + CashIn 50k - CashOut 30k + CashSales 450k - CashRefunds 20k = 650k
	expected := CalculateExpectedCash(200000, 50000, 30000, 450000, 20000)
	if expected != 650000 {
		t.Fatalf("expected 650000, got %.2f", expected)
	}
	variance := CalculateVariance(645000, expected)
	if variance != -5000 {
		t.Fatalf("expected variance -5000, got %.2f", variance)
	}
}
