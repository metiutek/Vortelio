package runtime

import (
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/vortelio/vortelio/internal/hub"
)

// Activity registry: what every engine is doing right now (a chat answering,
// Whisper transcribing, an image being drawn…). With mixed workloads on one
// GPU the UI shows this as a task list, so it is clear which model is running
// and whether a request is queued behind another one for GPU memory.

// Task states.
const (
	TaskLoading    = "loading"     // the model is being loaded
	TaskWaitingGPU = "waiting_gpu" // queued: another engine is using the GPU
	TaskRunning    = "running"     // working (generating, transcribing, …)
)

// Activity is one entry of the task list.
type Activity struct {
	ID    int64  `json:"id"`
	Kind  string `json:"kind"`  // chat, embed, transcribe, speech, audio, image, video
	Model string `json:"model"` // e.g. "llm/llama3.2:3b"
	State string `json:"state"` // loading, waiting_gpu, running
	// WaitingFor names the task holding the GPU while State is waiting_gpu.
	WaitingFor string    `json:"waiting_for,omitempty"`
	Started    time.Time `json:"started"`
	Since      time.Time `json:"since"` // when State last changed
	gpu        string    // GPU consumer kind while busy on the GPU
}

// Task is the handle of a registered activity. A nil *Task is valid and does
// nothing, so callers never need to check.
type Task struct {
	id      int64
	gpuKind string // set while the task counts as busy on the GPU
	once    sync.Once
}

var (
	actMu  sync.Mutex
	actSeq int64
	acts   = map[int64]*Activity{}
)

// ModelLabel is how a model appears in the task list ("audio/whisper:large").
func ModelLabel(m *hub.Model) string {
	if m == nil {
		return ""
	}
	return fmt.Sprintf("%s/%s:%s", m.Type, m.Name, m.Tag)
}

// StartTask registers an activity (state running) and returns its handle.
func StartTask(kind, model string) *Task {
	now := time.Now()
	actMu.Lock()
	actSeq++
	t := &Task{id: actSeq}
	acts[t.id] = &Activity{ID: t.id, Kind: kind, Model: model, State: TaskRunning, Started: now, Since: now}
	actMu.Unlock()
	return t
}

// Set changes the task's state.
func (t *Task) Set(state, waitingFor string) {
	if t == nil {
		return
	}
	actMu.Lock()
	if a, ok := acts[t.id]; ok && (a.State != state || a.WaitingFor != waitingFor) {
		if a.State != state {
			a.Since = time.Now()
		}
		a.State, a.WaitingFor = state, waitingFor
	}
	actMu.Unlock()
}

// End removes the task from the list and releases its hold on the GPU.
// Safe to call more than once.
func (t *Task) End() {
	if t == nil {
		return
	}
	t.once.Do(func() {
		actMu.Lock()
		delete(acts, t.id)
		actMu.Unlock()
		if t.gpuKind != "" {
			gpuMu.Lock()
			if gpuBusy[t.gpuKind] > 0 {
				gpuBusy[t.gpuKind]--
			}
			gpuMu.Unlock()
		}
	})
}

// Activities lists the running tasks, oldest first.
func Activities() []Activity {
	actMu.Lock()
	out := make([]Activity, 0, len(acts))
	for _, a := range acts {
		out = append(out, *a)
	}
	actMu.Unlock()
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// gpuHolderLabel names the task keeping kind busy on the GPU (for "waiting for").
func gpuHolderLabel(kind string) string {
	actMu.Lock()
	defer actMu.Unlock()
	var best *Activity
	for _, a := range acts {
		if a.gpu == kind && (best == nil || a.ID < best.ID) {
			best = a
		}
	}
	if best == nil {
		return kind
	}
	return best.Kind + " · " + best.Model
}

func (t *Task) markGPU(kind string) {
	if t == nil {
		return
	}
	t.gpuKind = kind
	actMu.Lock()
	if a, ok := acts[t.id]; ok {
		a.gpu = kind
	}
	actMu.Unlock()
}
