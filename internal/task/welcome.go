// Package task holds the background tasks: a type name, a payload and a
// handler each. A request handler queues one with worker.Client; the
// worker runs it with the handler bootstrap registers for its type.
package task

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
)

// Welcome is the type of the task that sends a user a welcome message
// (here: logs it).
const Welcome = "user:welcome"

// WelcomePayload is the payload of Welcome.
type WelcomePayload struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// SendWelcome handles Welcome.
func SendWelcome(ctx context.Context, payload []byte) error {
	var p WelcomePayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return fmt.Errorf("welcome payload: %w", err)
	}
	slog.InfoContext(ctx, "welcome message sent", "user", p.ID, "name", p.Name)
	return nil
}
