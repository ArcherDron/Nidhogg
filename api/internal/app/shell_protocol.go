package app

import (
	"encoding/json"
	"errors"
	"strings"
)

const terminalCommandLimit = 8192

type ShellCommandRequest struct {
	Shell   string `json:"shell"`
	Command string `json:"command"`
}

type ShellCommandResult struct {
	Status   string `json:"status"`
	Output   string `json:"output"`
	ExitCode int    `json:"exitCode"`
}

type TerminalResult struct {
	Sequence int    `json:"sequence"`
	Status   string `json:"status"`
	Output   string `json:"output"`
	ExitCode *int   `json:"exitCode,omitempty"`
}

type TerminalResultSequencer struct {
	latest *TerminalResult
}

func (sequencer *TerminalResultSequencer) Accept(result TerminalResult) (bool, error) {
	if err := result.Validate(); err != nil {
		return false, err
	}
	if sequencer.latest != nil {
		previous := sequencer.latest
		sameExitCode := (previous.ExitCode == nil && result.ExitCode == nil) ||
			(previous.ExitCode != nil && result.ExitCode != nil && *previous.ExitCode == *result.ExitCode)
		if result.Sequence == previous.Sequence &&
			result.Status == previous.Status &&
			result.Output == previous.Output &&
			sameExitCode {
			return false, nil
		}
		if result.Sequence != previous.Sequence+1 {
			return false, errors.New("terminal result sequence is out of order")
		}
	}
	copy := result
	sequencer.latest = &copy
	return true, nil
}

func (result TerminalResult) Validate() error {
	if result.Sequence < 1 {
		return errors.New("terminal result sequence must start at 1")
	}
	if result.Status != "running" && result.Status != "completed" && result.Status != "failed" && result.Status != "cancelled" {
		return errors.New("invalid terminal result status")
	}
	if len(result.Output) > terminalOutputLimit {
		return errors.New("terminal output exceeds 1 MiB")
	}
	if (result.Status == "completed" || result.Status == "failed") && result.ExitCode == nil {
		return errors.New("completed and failed results require exitCode")
	}
	return nil
}

func DecodeTerminalResult(data []byte) (TerminalResult, error) {
	var result TerminalResult
	if err := json.Unmarshal(data, &result); err != nil {
		return result, err
	}
	if err := result.Validate(); err != nil {
		return result, err
	}
	return result, nil
}

type ShellCapability struct {
	Name       string `json:"name"`
	Executable string `json:"executable"`
}

func DecodeShellCapabilities(data []byte) ([]ShellCapability, error) {
	var capabilities []ShellCapability
	if err := json.Unmarshal(data, &capabilities); err != nil {
		return nil, err
	}
	for _, capability := range capabilities {
		if strings.TrimSpace(capability.Name) == "" || strings.TrimSpace(capability.Executable) == "" {
			return nil, errors.New("shell capabilities require name and executable")
		}
	}
	return capabilities, nil
}

func (request ShellCommandRequest) Validate() error {
	if strings.TrimSpace(request.Shell) == "" {
		return errors.New("shell cannot be empty")
	}
	if strings.TrimSpace(request.Command) == "" || len(request.Command) > terminalCommandLimit {
		return errors.New("command must be between 1 and 8192 bytes")
	}
	return nil
}

func DecodeShellCommand(data []byte) (ShellCommandRequest, error) {
	var request ShellCommandRequest
	if err := json.Unmarshal(data, &request); err != nil {
		return request, err
	}
	if err := request.Validate(); err != nil {
		return request, err
	}
	return request, nil
}

func EncodeShellResult(result ShellCommandResult) ([]byte, error) {
	if result.Status != "completed" && result.Status != "failed" && result.Status != "cancelled" {
		return nil, errors.New("invalid shell result status")
	}
	if len(result.Output) > terminalOutputLimit {
		return nil, errors.New("shell output exceeds 1 MiB")
	}
	return json.Marshal(result)
}
