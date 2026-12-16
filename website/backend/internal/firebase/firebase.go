package firebase

import (
	"context"
	"fmt"
	"sync"

	"cloud.google.com/go/firestore"
	firebase "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/auth"
	"github.com/vortelio/website/internal/config"
	"google.golang.org/api/option"
)

var (
	once    sync.Once
	fbAuth  *auth.Client
	fbStore *firestore.Client
	initErr error
)

func Init() error {
	once.Do(func() {
		ctx := context.Background()
		opt := option.WithCredentialsFile(config.Get().FirebaseCredentials)
		app, err := firebase.NewApp(ctx, nil, opt)
		if err != nil {
			initErr = fmt.Errorf("firebase app: %w", err)
			return
		}
		fbAuth, err = app.Auth(ctx)
		if err != nil {
			initErr = fmt.Errorf("firebase auth: %w", err)
			return
		}
		fbStore, err = app.Firestore(ctx)
		if err != nil {
			initErr = fmt.Errorf("firestore: %w", err)
		}
	})
	return initErr
}

// VerifyToken validates a Firebase ID token and returns the decoded token.
// Returns an error if Firebase auth is not initialized or the token is invalid.
func VerifyToken(ctx context.Context, idToken string) (*auth.Token, error) {
	if fbAuth == nil {
		return nil, fmt.Errorf("firebase auth not initialized")
	}
	return fbAuth.VerifyIDToken(ctx, idToken)
}

// UpdateUserPlan sets the plan field on the user's Firestore profile.
func UpdateUserPlan(ctx context.Context, uid, plan string) error {
	if fbStore == nil {
		return fmt.Errorf("firestore not initialized")
	}
	_, err := fbStore.Collection("users").Doc(uid).Set(ctx,
		map[string]interface{}{"plan": plan},
		firestore.MergeAll,
	)
	return err
}

// UpdateUserSubscription sets the plan and stores the Stripe customer ID so a
// later checkout for the same user can reuse the existing customer instead of
// creating a duplicate.
func UpdateUserSubscription(ctx context.Context, uid, plan, customerID string) error {
	if fbStore == nil {
		return fmt.Errorf("firestore not initialized")
	}
	data := map[string]interface{}{"plan": plan}
	if customerID != "" {
		data["stripe_customer_id"] = customerID
	}
	_, err := fbStore.Collection("users").Doc(uid).Set(ctx, data, firestore.MergeAll)
	return err
}

// CustomerID returns the stored Stripe customer ID for a user, or "" if none.
func CustomerID(ctx context.Context, uid string) string {
	if fbStore == nil || uid == "" {
		return ""
	}
	doc, err := fbStore.Collection("users").Doc(uid).Get(ctx)
	if err != nil {
		return ""
	}
	if v, ok := doc.Data()["stripe_customer_id"].(string); ok {
		return v
	}
	return ""
}

// UIDByEmail returns the Firebase UID for a given email address.
func UIDByEmail(ctx context.Context, email string) (string, error) {
	if fbAuth == nil {
		return "", fmt.Errorf("firebase auth not initialized")
	}
	u, err := fbAuth.GetUserByEmail(ctx, email)
	if err != nil {
		return "", err
	}
	return u.UID, nil
}
