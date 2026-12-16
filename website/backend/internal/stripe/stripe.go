package stripe

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync"

	"github.com/stripe/stripe-go/v76"
	"github.com/stripe/stripe-go/v76/checkout/session"
	"github.com/stripe/stripe-go/v76/webhook"
	"github.com/vortelio/website/internal/config"
	fb "github.com/vortelio/website/internal/firebase"
)

// Cache completed deliveries only. Concurrent and post-restart duplicates
// may repeat the same idempotent Firestore write.
var (
	processedMu     sync.Mutex
	processedEvents = map[string]struct{}{}
)

func alreadyProcessed(id string) bool {
	processedMu.Lock()
	defer processedMu.Unlock()
	_, ok := processedEvents[id]
	return ok
}

func markProcessed(id string) {
	processedMu.Lock()
	defer processedMu.Unlock()
	if len(processedEvents) > 10000 {
		processedEvents = map[string]struct{}{} // simple bound
	}
	processedEvents[id] = struct{}{}
}

var planPrices = map[string]func() string{
	"pro":        func() string { return config.Get().StripePricePro },
	"business":   func() string { return config.Get().StripePriceBusiness },
	"enterprise": func() string { return config.Get().StripePriceEnterprise },
}

// CreateCheckoutURL creates a Stripe Checkout session and returns the URL.
func CreateCheckoutURL(ctx context.Context, plan, email, uid, successURL, cancelURL string) (string, error) {
	priceFn, ok := planPrices[plan]
	if !ok {
		return "", fmt.Errorf("unknown plan: %s", plan)
	}
	priceID := priceFn()
	if priceID == "" {
		return "", fmt.Errorf("price ID not configured for plan %s", plan)
	}

	params := &stripe.CheckoutSessionParams{
		Mode: stripe.String(string(stripe.CheckoutSessionModeSubscription)),
		LineItems: []*stripe.CheckoutSessionLineItemParams{
			{Price: stripe.String(priceID), Quantity: stripe.Int64(1)},
		},
		SuccessURL: stripe.String(successURL),
		CancelURL:  stripe.String(cancelURL),
	}
	// Reuse the existing Stripe customer for this user if we have one, so a
	// re-subscribe doesn't create a duplicate customer. Otherwise fall back to
	// the email (Stripe creates a new customer).
	if custID := fb.CustomerID(ctx, uid); custID != "" {
		params.Customer = stripe.String(custID)
	} else if email != "" {
		params.CustomerEmail = stripe.String(email)
	}
	// Store uid in metadata so the webhook can find the user
	params.SubscriptionData = &stripe.CheckoutSessionSubscriptionDataParams{
		Metadata: map[string]string{"uid": uid},
	}

	params.Context = ctx
	client := session.Client{B: stripe.GetBackend(stripe.APIBackend), Key: config.Get().StripeSecretKey}
	s, err := client.New(params)
	if err != nil {
		return "", err
	}
	return s.URL, nil
}

// HandleWebhook verifies the Stripe signature and processes subscription events.
func HandleWebhook(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}
	if config.Get().StripeWebhookSecret == "" {
		http.Error(w, "webhook not configured", 503)
		return
	}
	payload, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		http.Error(w, "read error", 400)
		return
	}

	event, err := webhook.ConstructEvent(payload, r.Header.Get("Stripe-Signature"), config.Get().StripeWebhookSecret)
	if err != nil {
		slog.Warn("stripe webhook sig invalid", "err", err)
		http.Error(w, "invalid signature", 400)
		return
	}

	// Dedupe retried deliveries before doing any work.
	if alreadyProcessed(event.ID) {
		w.WriteHeader(200)
		return
	}

	if event.Data == nil || event.ID == "" {
		http.Error(w, "invalid event", 400)
		return
	}
	switch event.Type {
	case "customer.subscription.created", "customer.subscription.updated", "customer.subscription.deleted":
		if err := processSubscription(r.Context(), event, event.Type == "customer.subscription.deleted"); err != nil {
			slog.Error("subscription update failed", "err", err)
			http.Error(w, "subscription update failed", 500)
			return
		}
	}

	markProcessed(event.ID)
	w.WriteHeader(200)
}

func processSubscription(ctx context.Context, event stripe.Event, cancelled bool) error {
	var sub stripe.Subscription
	if err := json.Unmarshal(event.Data.Raw, &sub); err != nil {
		return err
	}
	uid := sub.Metadata["uid"]
	if uid == "" {
		return nil
	}
	if cancelled || sub.Status == stripe.SubscriptionStatusCanceled || sub.Status == stripe.SubscriptionStatusUnpaid || sub.Status == stripe.SubscriptionStatusPaused {
		return fb.UpdateUserPlan(ctx, uid, "free")
	}
	if sub.Status != stripe.SubscriptionStatusActive && sub.Status != stripe.SubscriptionStatusTrialing {
		return nil
	}
	plan := planFromSub(sub)
	if plan == "" {
		slog.Warn("unknown subscription price", "sub", sub.ID)
		return nil
	}
	customerID := ""
	if sub.Customer != nil {
		customerID = sub.Customer.ID
	}
	return fb.UpdateUserSubscription(ctx, uid, plan, customerID)
}

func planFromSub(sub stripe.Subscription) string {
	cfg := config.Get()
	if sub.Items == nil {
		return ""
	}
	for _, item := range sub.Items.Data {
		if item == nil || item.Price == nil || item.Price.ID == "" {
			continue
		}
		switch item.Price.ID {
		case cfg.StripePricePro:
			return "pro"
		case cfg.StripePriceBusiness:
			return "business"
		case cfg.StripePriceEnterprise:
			return "enterprise"
		}
	}
	return ""
}
