package payment

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestProvider(t *testing.T, h http.HandlerFunc) *AsaasProvider {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	p := NewAsaasProvider("chave-teste", "token-do-webhook-com-pelo-menos-32-caracteres", true)
	p.baseURL = srv.URL
	return p
}

func TestNewAsaasProvider_BaseURL(t *testing.T) {
	assert.Equal(t, "https://api-sandbox.asaas.com/v3", NewAsaasProvider("k", "", true).baseURL)
	assert.Equal(t, "https://api.asaas.com/v3", NewAsaasProvider("k", "", false).baseURL)
}

func TestVerifyWebhookSignature_PlainToken(t *testing.T) {
	p := NewAsaasProvider("k", "token-do-webhook-com-pelo-menos-32-caracteres", true)
	body := []byte(`{"event":"PAYMENT_RECEIVED"}`)

	assert.True(t, p.VerifyWebhookSignature(body, "token-do-webhook-com-pelo-menos-32-caracteres"))
	assert.False(t, p.VerifyWebhookSignature(body, "outro-token"))
	assert.False(t, p.VerifyWebhookSignature(body, ""))

	semToken := NewAsaasProvider("k", "", true)
	assert.False(t, semToken.VerifyWebhookSignature(body, ""), "sem ASAAS_WEBHOOK_KEY todo webhook é recusado")
}

func TestDoRequest_SendsHeaders(t *testing.T) {
	p := newTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "chave-teste", r.Header.Get("access_token"))
		assert.NotEmpty(t, r.Header.Get("User-Agent"))
		assert.Equal(t, "/customers/cus_1", r.URL.Path)
		w.Write([]byte(`{"object":"customer","id":"cus_1","name":"Coop","dateCreated":"2024-06-12"}`))
	})
	c, err := p.GetCustomer(context.Background(), "cus_1")
	require.NoError(t, err)
	assert.Equal(t, "cus_1", c.ID)
	assert.Equal(t, 2024, c.CreatedAt.Year())
}

func TestListSubscriptions_ParsesListEnvelope(t *testing.T) {
	p := newTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "cus_1", r.URL.Query().Get("customer"))
		w.Write([]byte(`{"object":"list","hasMore":false,"totalCount":2,"limit":10,"offset":0,"data":[
			{"object":"subscription","id":"sub_1","status":"ACTIVE","nextDueDate":"2026-01-10","dateCreated":"2025-12-10"},
			{"object":"subscription","id":"sub_2","status":"INACTIVE","deleted":true,"dateCreated":"2025-11-01"}]}`))
	})
	subs, err := p.ListSubscriptions(context.Background(), SubscriptionFilter{CustomerID: "cus_1"})
	require.NoError(t, err)
	require.Len(t, subs, 2)
	assert.Equal(t, "sub_1", subs[0].ID)
	assert.Equal(t, time.January, subs[0].NextDueDate.Month())
}

func TestListPayments_ParsesListEnvelopeAndDates(t *testing.T) {
	p := newTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"object":"list","hasMore":false,"totalCount":1,"data":[
			{"object":"payment","id":"pay_1","subscription":"sub_1","customer":"cus_1","value":99.0,
			 "status":"RECEIVED","billingType":"PIX","dueDate":"2026-01-10","paymentDate":"2026-01-09",
			 "clientPaymentDate":"2026-01-09","dateCreated":"2025-12-10","invoiceUrl":"https://x/i"}]}`))
	})
	pays, err := p.ListPayments(context.Background(), PaymentFilter{CustomerID: "cus_1"})
	require.NoError(t, err)
	require.Len(t, pays, 1)
	pm := pays[0]
	assert.Equal(t, "sub_1", *pm.SubscriptionID)
	assert.Equal(t, PaymentStatusReceived, pm.Status)
	require.NotNil(t, pm.PaidAt)
	assert.Equal(t, 9, pm.PaidAt.Day())
	assert.Equal(t, 10, pm.DueDate.Day())
	assert.False(t, pm.CreatedAt.IsZero())
}

func TestParsePayment_ConfirmedCardHasPaidAt(t *testing.T) {
	p := NewAsaasProvider("k", "", true)
	pm := p.parsePayment([]byte(`{"id":"pay_2","status":"CONFIRMED","confirmedDate":"2026-02-01","dueDate":"2026-02-05"}`))
	require.NotNil(t, pm.PaidAt)
	assert.Equal(t, time.February, pm.PaidAt.Month())

	pending := p.parsePayment([]byte(`{"id":"pay_3","status":"PENDING","dueDate":"2026-02-05","paymentDate":null}`))
	assert.Nil(t, pending.PaidAt)
}

func TestDoRequest_ErrorStatus(t *testing.T) {
	p := newTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"errors":[{"code":"invalid_access_token"}]}`))
	})
	_, err := p.GetPayment(context.Background(), "pay_1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "status=401")
}

func TestParseWebhookEvent_RealPayload(t *testing.T) {
	p := NewAsaasProvider("k", "", true)
	ev, err := p.ParseWebhookEvent([]byte(`{"id":"evt_05b708f961d739ea7eba7e4db318f621&368604920","event":"PAYMENT_RECEIVED",
		"dateCreated":"2024-06-12 16:45:03","payment":{"object":"payment","id":"pay_080225913252","subscription":"sub_1"}}`))
	require.NoError(t, err)
	assert.Equal(t, WebhookEventPaymentReceived, ev.Type)
	assert.Equal(t, "evt_05b708f961d739ea7eba7e4db318f621&368604920", ev.ID)
	assert.Equal(t, "sub_1", ev.Payload["subscription"])
	want := time.Date(2024, 6, 12, 19, 45, 3, 0, time.UTC)
	assert.True(t, ev.Timestamp.Equal(want), "got %v", ev.Timestamp)
}

func TestParseAsaasTime(t *testing.T) {
	assert.True(t, parseAsaasTime("").IsZero())
	assert.True(t, parseAsaasTime("lixo").IsZero())
	assert.Equal(t, 15, parseAsaasTime("2024-01-15").Day())
	assert.Equal(t, 16, parseAsaasTime("2024-06-12 16:45:03").Hour())
	assert.True(t, parseAsaasTime("2024-06-12T16:45:03Z").Equal(time.Date(2024, 6, 12, 16, 45, 3, 0, time.UTC)))
}
