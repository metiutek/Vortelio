package server

import (
	"net/http"
	"time"

	"github.com/vortelio/vortelio/internal/runtime"
)

// GET /api/activity: the task list for mixed workloads — every engine job in
// progress (chat, transcription, image…), its model, and whether it is queued
// waiting for GPU memory held by another job.
func handleActivity(w http.ResponseWriter, r *http.Request) {
	tasks := runtime.Activities()
	respond(w, 200, map[string]any{
		"tasks":     tasks,
		"gpu_owner": runtime.GPUOwner(),
		"now":       time.Now(),
	})
}
