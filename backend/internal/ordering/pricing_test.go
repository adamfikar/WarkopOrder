package ordering

import (
	"testing"

	"warkoporder/internal/store"
)

func TestCalculateOrderTotals_DefaultZeroTax(t *testing.T) {
	settings := store.Settings{
		TaxRatePercent:       0,
		ServiceChargePercent: 0,
		PackagingFeeAmount:   0,
		RoundingUnit:         1,
	}

	got := CalculateOrderTotals(34000, 0, "DINE_IN", settings)
	if got.TotalAmount != 34000 {
		t.Fatalf("expected total 34000, got %.2f", got.TotalAmount)
	}
	if got.TaxAmount != 0 || got.ServiceChargeAmount != 0 || got.PackagingFeeAmount != 0 {
		t.Fatalf("expected zero tax/service/packaging, got %+v", got)
	}
}

func TestCalculateOrderTotals_DynamicTaxServiceAndTakeaway(t *testing.T) {
	settings := store.Settings{
		TaxRatePercent:       10,
		ServiceChargePercent: 5,
		PackagingFeeAmount:   2000,
		RoundingUnit:         100,
	}

	// subtotal 50000 -> service 2500 -> taxable 52500 -> tax 5250 -> packaging 2000 -> raw 59750 -> round(100) = 59800
	got := CalculateOrderTotals(50000, 0, "TAKEAWAY", settings)
	if got.ServiceChargeAmount != 2500 {
		t.Fatalf("expected service 2500, got %.2f", got.ServiceChargeAmount)
	}
	if got.TaxAmount != 5250 {
		t.Fatalf("expected tax 5250, got %.2f", got.TaxAmount)
	}
	if got.PackagingFeeAmount != 2000 {
		t.Fatalf("expected packaging 2000, got %.2f", got.PackagingFeeAmount)
	}
	if got.TotalAmount != 59800 {
		t.Fatalf("expected total 59800, got %.2f", got.TotalAmount)
	}
}
