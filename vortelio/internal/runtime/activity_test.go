package runtime

import (
	"strings"
	"testing"
	"time"
)

// A chat that needs the GPU while a transcription runs must queue (shown as
// waiting_gpu, naming the transcription) instead of evicting it, and go on as
// soon as the transcription ends.
func TestChatWaitsForBusyTranscription(t *testing.T) {
	t.Setenv("VORTELIO_GPU_SHARE", "")
	gpu := &Hardware{Backend: BackendCUDA}

	evicted := make(chan struct{}, 8)
	RegisterGPUEvictor("test-audio-evict", func() { evicted <- struct{}{} })

	whisper := UseGPU("audio", "transcribe", "audio/whisper:large", gpu)
	defer whisper.End()

	chat := StartTask("chat", "llm/llama3.2:3b")
	defer chat.End()
	claimed := make(chan bool, 1)
	go func() { claimed <- claimGPU("chat", chat, false, nil) }()

	var got Activity
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		for _, a := range Activities() {
			if a.ID == chat.id {
				got = a
			}
		}
		if got.State == TaskWaitingGPU {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if got.State != TaskWaitingGPU {
		t.Fatalf("chat state = %q, want %q", got.State, TaskWaitingGPU)
	}
	if !strings.Contains(got.WaitingFor, "transcribe") || !strings.Contains(got.WaitingFor, "whisper") {
		t.Fatalf("waiting_for = %q, want the transcription", got.WaitingFor)
	}
	select {
	case <-claimed:
		t.Fatal("chat took the GPU while the transcription was running")
	default:
	}

	whisper.End()
	select {
	case ok := <-claimed:
		if !ok {
			t.Fatal("claim aborted")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("chat still waiting after the transcription ended")
	}
	select {
	case <-evicted:
	case <-time.After(time.Second):
		t.Fatal("other engines were not evicted when the chat took the GPU")
	}
	if GPUOwner() != "chat" {
		t.Fatalf("GPU owner = %q, want chat", GPUOwner())
	}
}

// A queued load is abandoned when a newer request aborts it.
func TestGPUWaitAbort(t *testing.T) {
	t.Setenv("VORTELIO_GPU_SHARE", "")
	job := UseGPU("image", "image", "image/sd:1.5", &Hardware{Backend: BackendCUDA})
	defer job.End()
	abort := make(chan struct{})
	done := make(chan bool, 1)
	go func() { done <- claimGPU("chat", nil, false, abort) }()
	close(abort)
	select {
	case ok := <-done:
		if ok {
			t.Fatal("claim succeeded despite abort")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("abort not honoured")
	}
}

func TestTaskEndIdempotent(t *testing.T) {
	task := UseGPU("audio", "transcribe", "x", &Hardware{Backend: BackendCUDA})
	task.End()
	task.End()
	gpuMu.Lock()
	n := gpuBusy["audio"]
	gpuMu.Unlock()
	if n != 0 {
		t.Fatalf("busy = %d after double End, want 0", n)
	}
	var nilTask *Task
	nilTask.Set(TaskRunning, "")
	nilTask.End()
}
