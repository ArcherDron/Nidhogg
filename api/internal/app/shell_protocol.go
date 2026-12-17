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
