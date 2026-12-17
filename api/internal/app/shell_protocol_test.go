package app

import "testing"

func TestShellCommandProtocol(t *testing.T) {
	request, err := DecodeShellCommand([]byte(`{"shell":"powershell","command":"Get-Date"}`))
	if err != nil {
		t.Fatal(err)
	}
	if request.Shell != "powershell" {
		t.Fatalf("unexpected shell: %q", request.Shell)
	}
	data, err := EncodeShellResult(ShellCommandResult{Status: "completed", Output: "ok", ExitCode: 0})
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"status":"completed","output":"ok","exitCode":0}` {
		t.Fatalf("unexpected result: %s", data)
	}
}

func TestShellCapabilityProtocol(t *testing.T) {
	capabilities, err := DecodeShellCapabilities([]byte(`[{"name":"powershell","executable":"powershell.exe"}]`))
	if err != nil {
		t.Fatal(err)
	}
	if len(capabilities) != 1 || capabilities[0].Name != "powershell" {
		t.Fatalf("unexpected capabilities: %+v", capabilities)
	}
}

func TestShellCommandProtocolRejectsInvalidInput(t *testing.T) {
	if _, err := DecodeShellCommand([]byte(`{"shell":"","command":"echo hi"}`)); err == nil {
		t.Fatal("expected empty shell rejection")
	}
	if _, err := DecodeShellCommand([]byte(`{"shell":"cmd","command":""}`)); err == nil {
		t.Fatal("expected empty command rejection")
	}
	if _, err := EncodeShellResult(ShellCommandResult{Status: "unknown"}); err == nil {
		t.Fatal("expected invalid status rejection")
	}
}
