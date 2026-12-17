package app

import "testing"

func TestTerminalCancellationStatusIsSupported(t *testing.T) {
	if (TerminalCommand{}).Status != "" {
		t.Fatal("unexpected zero terminal command status")
	}
	// The API accepts cancelling as an intermediate state and cancelled as the
	// agent's final acknowledged result; payload validation is covered by the
	// shared terminal protocol tests.
	if err := (TerminalResult{Sequence: 1, Status: "cancelled"}).Validate(); err != nil {
		t.Fatalf("cancelled result should be valid: %v", err)
	}
}
