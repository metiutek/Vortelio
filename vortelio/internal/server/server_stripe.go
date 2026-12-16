package server

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/stripe/stripe-go/v76"
	"github.com/stripe/stripe-go/v76/webhook"
	"github.com/vortelio/vortelio/internal/config"
	fb "github.com/vortelio/vortelio/internal/firebase"
	stripeutil "github.com/vortelio/vortelio/internal/stripe"
)

func checkoutReturnURL(raw, host string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.User == nil && u.Host != "" && strings.EqualFold(u.Host, host) && (u.Scheme == "http" || u.Scheme == "https")
}

// POST /api/stripe/checkout
// Body: {"plan": "pro"|"business"|"enterprise", "success_url": "...", "cancel_url": "..."}
// Returns: {"url": "https://checkout.stripe.com/..."}
func handleStripeCheckout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respond(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	if !stripeutil.Enabled() {
		respond(w, 503, map[string]string{"error": "payments not configured"})
		return
	}
	if !fb.Enabled() {
		respond(w, 503, map[string]string{"error": "auth not configured"})
		return
	}

	uid := uidFromRequest(r)
	if uid == "" {
		respond(w, 401, map[string]string{"error": "authentication required"})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	var req struct {
		Plan       string `json:"plan"`
		SuccessURL string `json:"success_url"`
		CancelURL  string `json:"cancel_url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respond(w, 400, map[string]string{"error": "invalid request"})
		return
	}

	priceID := stripeutil.PlanPriceID(req.Plan)
	if priceID == "" {
		respond(w, 400, map[string]string{"error": fmt.Sprintf("unknown plan %q", req.Plan)})
		return
	}
	if !checkoutReturnURL(req.SuccessURL, r.Host) || !checkoutReturnURL(req.CancelURL, r.Host) {
		respond(w, 400, map[string]string{"error": "success_url and cancel_url required"})
		return
	}

	profile, _ := fb.GetUserProfile(r.Context(), uid)
	email := ""
	if profile != nil {
		email = profile.Email
	}

	url, err := stripeutil.CreateCheckoutSession(r.Context(), uid, priceID, email, req.SuccessURL, req.CancelURL)
	if err != nil {
		slog.Error("stripe checkout error", "uid", uid, "plan", req.Plan, "err", err)
		respond(w, 502, map[string]string{"error": "payment error"})
		return
	}
	respond(w, 200, map[string]string{"url": url})
}

// POST /api/stripe/webhook
// Stripe sends subscription lifecycle events here.
// Verifies signature, then updates Firestore plan field.
func handleStripeWebhook(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respond(w, 405, map[string]string{"error": "method not allowed"})
		return
	}

	webhookSecret := config.Get().StripeWebhookSec
	if !fb.Enabled() || webhookSecret == "" {
		respond(w, 503, map[string]string{"error": "webhook not configured"})
		return
	}

	payload, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		respond(w, 400, map[string]string{"error": "read error"})
		return
	}

	event, err := webhook.ConstructEvent(payload, r.Header.Get("Stripe-Signature"), webhookSecret)
	if err != nil {
		slog.Warn("stripe webhook signature invalid", "err", err)
		respond(w, 400, map[string]string{"error": "invalid signature"})
		return
	}

	if event.Data == nil || event.ID == "" {
		http.Error(w, "invalid event", 400)
		return
	}
	switch event.Type {
	case "customer.subscription.created", "customer.subscription.updated", "customer.subscription.deleted":
		if err := handleSubscriptionChange(r, event, event.Type == "customer.subscription.deleted"); err != nil {
			slog.Error("subscription update failed", "err", err)
			http.Error(w, "subscription update failed", 500)
			return
		}
	}

	respond(w, 200, map[string]string{"status": "ok"})
}

func handleSubscriptionChange(r *http.Request, event stripe.Event, cancelled bool) error {
	var sub stripe.Subscription
	if err := json.Unmarshal(event.Data.Raw, &sub); err != nil {
		return err
	}
	uid := sub.Metadata["uid"]
	if uid == "" {
		return nil
	}
	if cancelled || sub.Status == stripe.SubscriptionStatusCanceled || sub.Status == stripe.SubscriptionStatusUnpaid || sub.Status == stripe.SubscriptionStatusPaused {
		return fb.UpdateUserPlan(r.Context(), uid, "free")
	}
	if sub.Status != stripe.SubscriptionStatusActive && sub.Status != stripe.SubscriptionStatusTrialing {
		return nil
	}
	plan := planFromPriceID(sub)
	if plan == "" {
		slog.Warn("unknown subscription price", "sub", sub.ID)
		return nil
	}
	return fb.UpdateUserPlan(r.Context(), uid, plan)
}

func planFromPriceID(sub stripe.Subscription) string {
	cfg := config.Get()
	if sub.Items == nil {
		return ""
	}
	for _, item := range sub.Items.Data {
		if item == nil || item.Price == nil || item.Price.ID == "" {
			continue
		}
		pid := item.Price.ID
		switch pid {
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
