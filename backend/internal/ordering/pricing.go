package ordering

import (
	"math"

	"warkoporder/internal/store"
)

type PricingBreakdown struct {
	SubtotalAmount       float64
	DiscountAmount       float64
	ServiceChargePercent float64
	ServiceChargeAmount  float64
	TaxRatePercent       float64
	TaxAmount            float64
	PackagingFeeAmount   float64
	TotalAmount          float64
}

// CalculateOrderTotals computes authoritative order totals using dynamic store_settings.
// Tax and service charge default to 0% today and seamlessly scale when enabled in store_settings.
func CalculateOrderTotals(subtotal float64, discount float64, orderType string, s store.Settings) PricingBreakdown {
	netSubtotal := subtotal - discount
	if netSubtotal < 0 {
		netSubtotal = 0
	}

	serviceCharge := roundRupiah(netSubtotal * (s.ServiceChargePercent / 100.0))
	taxableBase := netSubtotal + serviceCharge
	taxAmount := roundRupiah(taxableBase * (s.TaxRatePercent / 100.0))

	packagingFee := 0.0
	if orderType == "TAKEAWAY" && s.PackagingFeeAmount > 0 {
		packagingFee = roundRupiah(s.PackagingFeeAmount)
	}

	rawTotal := netSubtotal + serviceCharge + taxAmount + packagingFee
	total := applyRoundingUnit(rawTotal, s.RoundingUnit)

	return PricingBreakdown{
		SubtotalAmount:       roundRupiah(subtotal),
		DiscountAmount:       roundRupiah(discount),
		ServiceChargePercent: s.ServiceChargePercent,
		ServiceChargeAmount:  serviceCharge,
		TaxRatePercent:       s.TaxRatePercent,
		TaxAmount:            taxAmount,
		PackagingFeeAmount:   packagingFee,
		TotalAmount:          total,
	}
}

func roundRupiah(v float64) float64 {
	return math.Round(v*100) / 100
}

func applyRoundingUnit(v float64, unit int) float64 {
	if unit <= 1 {
		return math.Round(v)
	}
	u := float64(unit)
	return math.Round(v/u) * u
}
