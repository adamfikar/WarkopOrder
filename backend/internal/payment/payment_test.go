package payment

import (
	"testing"

	"warkoporder/internal/config"
)

func TestDuitkuCallbackSignatureVerification(t *testing.T) {
	client := NewDuitkuClient(config.Config{
		DuitkuEnv:          "sandbox",
		DuitkuMockMode:     false,
		DuitkuMerchantCode: "DS12345",
		DuitkuAPIKey:       "secret-key-xyz",
	})

	sig := CallbackSignature("DS12345", "25000", "WK-261125-ABCD-01", "secret-key-xyz")
	if !client.VerifyCallbackSignature("DS12345", "25000", "WK-261125-ABCD-01", sig) {
		t.Fatal("expected valid Duitku callback signature to pass")
	}
	if client.VerifyCallbackSignature("DS12345", "24000", "WK-261125-ABCD-01", sig) {
		t.Fatal("expected tampered amount to fail signature check")
	}
	if client.VerifyCallbackSignature("WRONG", "25000", "WK-261125-ABCD-01", sig) {
		t.Fatal("expected wrong merchantCode to fail signature check")
	}
}

func TestDerivePaymentStatus(t *testing.T) {
	if got := DerivePaymentStatus(50000, 0); got != "UNPAID" {
		t.Fatalf("expected UNPAID, got %s", got)
	}
	if got := DerivePaymentStatus(50000, 20000); got != "PARTIALLY_PAID" {
		t.Fatalf("expected PARTIALLY_PAID, got %s", got)
	}
	if got := DerivePaymentStatus(50000, 50000); got != "PAID" {
		t.Fatalf("expected PAID, got %s", got)
	}
}
