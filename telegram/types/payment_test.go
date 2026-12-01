package types

import (
	"testing"
	"time"

	"github.com/mtgo-labs/mtgo/tg"
)

func TestParseSuccessfulPayment_Nil(t *testing.T) {
	if got := ParseSuccessfulPayment(nil); got != nil {
		t.Errorf("ParseSuccessfulPayment(nil) = %v, want nil", got)
	}
}

func TestParseSuccessfulPayment_Full(t *testing.T) {
	raw := &tg.MessageActionPaymentSentMe{
		RecurringInit:         true,
		Currency:              "USD",
		TotalAmount:           4999,
		Payload:               []byte("order-42"),
		Info:                  &tg.PaymentRequestedInfo{Name: "Ada", Phone: "+15550100", Email: "ada@example.com", ShippingAddress: &tg.PostAddress{City: "London"}},
		ShippingOptionID:      "fast",
		Charge:                &tg.PaymentCharge{ID: "charge_1", ProviderChargeID: "prov_1"},
		SubscriptionUntilDate: 1700003600,
	}

	got := ParseSuccessfulPayment(raw)
	if got == nil {
		t.Fatal("ParseSuccessfulPayment returned nil")
	}
	if got.Currency != "USD" || got.TotalAmount != 4999 || string(got.Payload) != "order-42" {
		t.Errorf("basic fields = %+v, want 4999 USD with payload order-42", got)
	}
	if got.ShippingOptionID != "fast" {
		t.Errorf("ShippingOptionID = %q, want fast", got.ShippingOptionID)
	}
	if got.ChargeID != "charge_1" || got.ProviderPaymentChargeID != "prov_1" {
		t.Errorf("charge = %q/%q, want charge_1/prov_1", got.ChargeID, got.ProviderPaymentChargeID)
	}
	if got.OrderInfo == nil || got.OrderInfo.Name != "Ada" || got.OrderInfo.Phone != "+15550100" ||
		got.OrderInfo.Email != "ada@example.com" || got.OrderInfo.ShippingAddress == nil || got.OrderInfo.ShippingAddress.City != "London" {
		t.Errorf("OrderInfo = %+v, want Ada's details with a London shipping address", got.OrderInfo)
	}
	if got.IsFirstRecurring != true || got.IsRecurring != false {
		t.Errorf("recurring flags = first:%v recurring:%v, want first:true recurring:false", got.IsFirstRecurring, got.IsRecurring)
	}
	if want := time.Unix(1700003600, 0); !got.SubscriptionExpirationDate.Equal(want) {
		t.Errorf("SubscriptionExpirationDate = %v, want %v", got.SubscriptionExpirationDate, want)
	}
}

func TestParseSuccessfulPayment_RecurringRenewal(t *testing.T) {
	got := ParseSuccessfulPayment(&tg.MessageActionPaymentSentMe{
		RecurringUsed: true,
		Currency:      "XTR",
		TotalAmount:   250,
	})
	if got == nil {
		t.Fatal("ParseSuccessfulPayment returned nil")
	}
	if got.IsRecurring != true || got.IsFirstRecurring != false {
		t.Errorf("recurring flags = first:%v recurring:%v, want first:false recurring:true", got.IsFirstRecurring, got.IsRecurring)
	}
	if got.OrderInfo != nil || got.ChargeID != "" || got.ShippingOptionID != "" || !got.SubscriptionExpirationDate.IsZero() {
		t.Errorf("unset optional fields leaked values: %+v", got)
	}
}
