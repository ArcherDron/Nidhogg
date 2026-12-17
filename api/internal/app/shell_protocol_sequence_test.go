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
