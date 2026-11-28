package runtime

import (
	"reflect"
	"runtime"
	"testing"
)

func TestParseFitArgsMoE(t *testing.T) {
	out := "some log line\n" +
		`-c 8192 -ngl 25 -ot "blk\.7\.ffn_(gate|up|gate_up|down).*=CPU,blk\.8\.ffn_(up|down|gate_up|gate)_(ch|)exps=CPU"` + "\n"
	args, ngl, ok := parseFitArgs(out)
	if !ok || ngl != 25 {
		t.Fatalf("ok=%v ngl=%d", ok, ngl)
	}
	want := []string{"-ngl", "25", "-ot", `blk\.7\.ffn_(gate|up|gate_up|down).*=CPU,blk\.8\.ffn_(up|down|gate_up|gate)_(ch|)exps=CPU`}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("args = %q", args)
	}
}

func TestParseFitArgsDense(t *testing.T) {
	args, ngl, ok := parseFitArgs("-c 4096 -ngl -1\n")
	if !ok || ngl != 999 || !reflect.DeepEqual(args, []string{"-ngl", "-1"}) {
		t.Fatalf("ok=%v ngl=%d args=%q", ok, ngl, args)
	}
	if _, _, ok := parseFitArgs("nothing useful\n"); ok {
		t.Fatal("expected no fit")
	}
}

func TestLlamaHasBackend(t *testing.T) {
	dir := t.TempDir()
	if runtime.GOOS == "darwin" {
		t.Skip("macOS builds carry Metal; no separate GPU library to check")
	}
	if llamaHasBackend(dir, BackendCUDA) {
		t.Fatal("empty dir has no CUDA backend")
	}
	if !llamaHasBackend(dir, BackendCPU) {
		t.Fatal("CPU needs nothing")
	}
}
