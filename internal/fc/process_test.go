package fc

import (
	"errors"
	"testing"
)

func TestStateTransition(t *testing.T) {
	vm := &VM{
		state: StateRunning,
	}
	if !vm.transition(StateRunning, StateStopping) {
		t.Fatalf("error make transition from %s to %s", StateRunning, StateStopping)
	}
	if vm.transition(StateRunning, StateStopping) {
		t.Fatalf("error making transitions")
	}
}
func TestVmStop(t *testing.T) {
	vm := &VM{
		state: "",
	}
	if err := vm.Stop(); err != nil {
		t.Fatalf("first stop: want nil, got %v", err)
	}
	if got := vm.State(); got != StateStopping {
		t.Fatalf("state: want %s, got %s", StateStopping, got)
	}
	if err := vm.Stop(); !errors.Is(err, ErrAlreadyStopping) {
		t.Fatalf("second stop: want %v, got %v", ErrAlreadyStopping, err)
	}

}
