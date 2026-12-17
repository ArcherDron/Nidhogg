package app

import "testing"

func TestTerminalResultValidation(t *testing.T) {
	if _, err := DecodeTerminalResult([]byte(`{"sequence":1,"status":"completed","output":"done"}`)); err == nil {
		t.Fatal("expected missing exit code rejection")
	}
	result, err := DecodeTerminalResult([]byte(`{"sequence":1,"status":"completed","output":"done","exitCode":0}`))
	if err != nil {
		t.Fatal(err)
	}
	if result.ExitCode == nil || *result.ExitCode != 0 {
		t.Fatalf("unexpected exit code: %+v", result.ExitCode)
	}
}

func TestTerminalResultRejectsInvalidSequenceAndStatus(t *testing.T) {
	if _, err := DecodeTerminalResult([]byte(`{"sequence":0,"status":"running","output":""}`)); err == nil {
		t.Fatal("expected sequence rejection")
	}
	if _, err := DecodeTerminalResult([]byte(`{"sequence":1,"status":"unknown","output":""}`)); err == nil {
		t.Fatal("expected status rejection")
	}
}

func TestTerminalResultSequencer(t *testing.T) {
	sequencer := TerminalResultSequencer{}
	first := TerminalResult{Sequence: 1, Status: "running", Output: "partial"}
	accepted, err := sequencer.Accept(first)
	if err != nil || !accepted {
		t.Fatalf("first result not accepted: %v", err)
	}
	accepted, err = sequencer.Accept(first)
	if err != nil || accepted {
		t.Fatalf("duplicate result was not idempotent: accepted=%v err=%v", accepted, err)
	}
	if _, err := sequencer.Accept(TerminalResult{Sequence: 3, Status: "running"}); err == nil {
		t.Fatal("expected sequence gap rejection")
	}
	code := 0
	accepted, err = sequencer.Accept(TerminalResult{Sequence: 2, Status: "completed", Output: "done", ExitCode: &code})
	if err != nil || !accepted {
		t.Fatalf("final result not accepted: %v", err)
	}
}
