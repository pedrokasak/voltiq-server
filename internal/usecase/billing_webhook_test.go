package usecase

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/voltiq/server/internal/payment"
)

func TestSubscriptionIDFromEvent(t *testing.T) {
	// SUBSCRIPTION_*: payload é o objeto da assinatura
	id, ok := subscriptionIDFromEvent(&payment.WebhookEvent{Payload: map[string]any{"object": "subscription", "id": "sub_1", "status": "INACTIVE"}})
	assert.True(t, ok)
	assert.Equal(t, "sub_1", id)

	// PAYMENT_*: payload é a cobrança, com o id da assinatura em "subscription"
	id, ok = subscriptionIDFromEvent(&payment.WebhookEvent{Payload: map[string]any{"object": "payment", "id": "pay_1", "subscription": "sub_2"}})
	assert.True(t, ok)
	assert.Equal(t, "sub_2", id)

	// cobrança avulsa (sem assinatura) não vira id de assinatura
	_, ok = subscriptionIDFromEvent(&payment.WebhookEvent{Payload: map[string]any{"object": "payment", "id": "pay_3"}})
	assert.False(t, ok)

	_, ok = subscriptionIDFromEvent(&payment.WebhookEvent{})
	assert.False(t, ok)
	_, ok = subscriptionIDFromEvent(nil)
	assert.False(t, ok)
}
