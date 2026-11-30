package runtime

import (
	"os"
	"sync"
	"time"
)

// GPU arbitration. Chat (llama-server), image, video and audio engines share
// one GPU; on a small card two of them resident at once means an out-of-memory
// failure or a silent fall back to the CPU. Before using the GPU each consumer
// calls AcquireGPU(kind), which stops every resident of another kind. Each
// kind registers how to free its memory with RegisterGPUEvictor.
//
// A media job working on the GPU (a transcription, an image…) is never cut
// off: a chat — or another media kind — that needs the GPU waits for it to
// finish (claimGPU), and shows up as "waiting for GPU memory" in the task list.
// Media jobs do not wait for chat answers, because a chat answer can itself be
// waiting for a media tool (generate_image) — the chat model is evicted and
// revived between tool rounds instead.
//
// VORTELIO_GPU_SHARE=1 keeps everything resident (large GPUs).

var (
	gpuMu       sync.Mutex
	gpuEvictors = map[string][]func(){}
	gpuOwner    string
	gpuBusy     = map[string]int{} // media jobs working on the GPU, per kind
)

// maxGPUWait bounds how long a request queues behind another engine, in case
// a job never reports that it finished.
const maxGPUWait = 2 * time.Hour

func hasGPU(hw *Hardware) bool { return hw != nil && hw.Backend != BackendCPU }

func gpuShared() bool { return os.Getenv("VORTELIO_GPU_SHARE") == "1" }

// claimGPU waits until no other media kind is busy on the GPU, then takes it
// for kind (evicting the residents of other kinds). busy marks t as a job that
// others must wait for. While queued t shows waiting_gpu. Returns false when
// abort is closed while waiting.
func claimGPU(kind string, t *Task, busy bool, abort <-chan struct{}) bool {
	deadline := time.Now().Add(maxGPUWait)
	waited := false
	for {
		gpuMu.Lock()
		blocker := ""
		if !gpuShared() && time.Now().Before(deadline) {
			for k, n := range gpuBusy {
				if k != kind && n > 0 {
					blocker = k
					break
				}
			}
		}
		if blocker == "" {
			if busy {
				gpuBusy[kind]++
			}
			var evict []func()
			if !gpuShared() && gpuOwner != kind {
				for k, fns := range gpuEvictors {
					if k != kind {
						evict = append(evict, fns...)
					}
				}
				gpuOwner = kind
			}
			gpuMu.Unlock()
			if busy {
				t.markGPU(kind)
			}
			if waited {
				t.Set(TaskLoading, "")
			}
			for _, fn := range evict {
				fn()
			}
			return true
		}
		gpuMu.Unlock()
		waited = true
		t.Set(TaskWaitingGPU, gpuHolderLabel(blocker))
		select {
		case <-abort:
			return false
		case <-time.After(300 * time.Millisecond):
		}
	}
}

// UseGPU registers a media job (task kind such as "transcribe", for model) and,
// on a GPU machine, queues it until the GPU is free and holds it busy until
// End. Call End on the returned task when the job is done.
func UseGPU(gpuKind, task, model string, hw *Hardware) *Task {
	t := StartTask(task, model)
	if hasGPU(hw) {
		claimGPU(gpuKind, t, true, nil)
	} else {
		AcquireGPU(gpuKind)
	}
	t.Set(TaskRunning, "")
	return t
}

// RegisterGPUEvictor registers fn as the way to free the GPU memory held by
// consumers of kind ("chat", "image", "video", "audio", "stt").
func RegisterGPUEvictor(kind string, fn func()) {
	gpuMu.Lock()
	gpuEvictors[kind] = append(gpuEvictors[kind], fn)
	gpuMu.Unlock()
}

// AcquireGPU frees the GPU from every other kind of consumer before kind
// loads a model. Cheap when kind already owns it.
func AcquireGPU(kind string) {
	if gpuShared() {
		return
	}
	gpuMu.Lock()
	if gpuOwner == kind {
		gpuMu.Unlock()
		return
	}
	var evict []func()
	for k, fns := range gpuEvictors {
		if k != kind {
			evict = append(evict, fns...)
		}
	}
	gpuOwner = kind
	gpuMu.Unlock()
	for _, fn := range evict {
		fn()
	}
}

// GPUOwner reports which kind of consumer last took the GPU.
func GPUOwner() string {
	gpuMu.Lock()
	defer gpuMu.Unlock()
	return gpuOwner
}
