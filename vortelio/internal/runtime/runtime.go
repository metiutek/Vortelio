package runtime

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/vortelio/vortelio/internal/hub"
)

type HardwareBackend int

const (
	BackendCPU HardwareBackend = iota
	BackendCUDA
	BackendMetal
	BackendROCm
)

type Hardware struct {
	Backend    HardwareBackend
	DeviceName string
	VRAM       int64
	GPUIndex   int
}

func (h *Hardware) String() string {
	switch h.Backend {
	case BackendCUDA:
		return fmt.Sprintf("CUDA (GPU %d: %s, %.0f GB VRAM)", h.GPUIndex, h.DeviceName, float64(h.VRAM)/1e9)
	case BackendMetal:
		return fmt.Sprintf("Metal (Apple Silicon: %s)", h.DeviceName)
	case BackendROCm:
		return fmt.Sprintf("ROCm (AMD GPU: %s)", h.DeviceName)
	default:
		return "CPU"
	}
}

func DetectHardware() *Hardware {
	hw := &Hardware{Backend: BackendCPU, DeviceName: "CPU"}
	if runtime.GOOS == "darwin" {
		out, err := exec.Command("sysctl", "-n", "machdep.cpu.brand_string").Output()
		if err == nil && strings.Contains(string(out), "Apple") {
			hw.Backend = BackendMetal
			hw.DeviceName = strings.TrimSpace(string(out))
			return hw
		}
	}
	if nvidiaSMI := findNvidiaSMI(); nvidiaSMI != "" {
		out, err := exec.Command(nvidiaSMI, "--query-gpu=name,memory.total", "--format=csv,noheader,nounits").Output()
		if err == nil {
			line := strings.TrimSpace(strings.Split(string(out), "\n")[0])
			parts := strings.Split(line, ", ")
			if len(parts) >= 2 {
				hw.Backend = BackendCUDA
				hw.DeviceName = parts[0]
				var mb int64
				fmt.Sscanf(parts[1], "%d", &mb)
				hw.VRAM = mb * 1024 * 1024
				return hw
			}
		}
	}
	if _, err := exec.LookPath("rocm-smi"); err == nil {
		hw.Backend = BackendROCm
		hw.DeviceName = "AMD GPU"
		return hw
	}
	return hw
}

// findNvidiaSMI locates nvidia-smi even when it is not on PATH (some Windows
// installs launched from a shortcut or a service get a reduced PATH): without
// it the GPU goes undetected, the CPU build of llama.cpp is installed and every
// model runs on the CPU.
func findNvidiaSMI() string {
	if p, err := exec.LookPath("nvidia-smi"); err == nil {
		return p
	}
	var cands []string
	if runtime.GOOS == "windows" {
		if root := os.Getenv("SystemRoot"); root != "" {
			cands = append(cands, filepath.Join(root, "System32", "nvidia-smi.exe"))
		}
		cands = append(cands, `C:\Windows\System32\nvidia-smi.exe`)
		if pf := os.Getenv("ProgramFiles"); pf != "" {
			cands = append(cands, filepath.Join(pf, "NVIDIA Corporation", "NVSMI", "nvidia-smi.exe"))
		}
	} else {
		cands = append(cands, "/usr/bin/nvidia-smi", "/usr/local/bin/nvidia-smi", "/usr/lib/wsl/lib/nvidia-smi")
	}
	for _, c := range cands {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	return ""
}

type RunOptions struct {
	Prompt      string
	InputFile   string
	OutputFile  string
	Steps       int
	GPU         int
	ForceCPU    bool
	Stream      bool
	ContextSize int // max context tokens for LLM (0 = use default)
}

type Runner interface {
	Run(opts *RunOptions) error
}

func NewRunner(model *hub.Model, hw *Hardware) (Runner, error) {
	switch model.Type {
	case "llm":
		return NewLLMRunner(model, hw), nil
	case "image":
		return NewImageRunner(model, hw), nil
	case "audio":
		return NewAudioRunner(model, hw), nil
	case "video":
		return NewVideoRunner(model, hw), nil
	case "3d":
		return NewThreeDRunner(model, hw), nil
	default:
		return nil, fmt.Errorf("unsupported model type: %s", model.Type)
	}
}
