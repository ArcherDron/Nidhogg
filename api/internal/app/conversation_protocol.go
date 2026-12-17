package app

import (
	"encoding/json"
	"errors"
	"strings"
)

type JobRequest struct {
	AgentID string `json:"agent_id"`
}

type JobAssignment struct {
	AgentID string `json:"agent_id"`
	JobID   string `json:"job_id"`
	JobType string `json:"job_type"`
	Data    string `json:"data"`
}

type JobResult struct {
	AgentID string `json:"agent_id"`
	JobID   string `json:"job_id"`
	Status  string `json:"status"`
	Data    string `json:"data"`
}

func (request JobRequest) Validate() error {
	if strings.TrimSpace(request.AgentID) == "" {
		return errors.New("agent_id cannot be empty")
	}
	return nil
}

func (assignment JobAssignment) Validate() error {
	if strings.TrimSpace(assignment.AgentID) == "" {
		return errors.New("agent_id cannot be empty")
	}
	if strings.TrimSpace(assignment.JobID) == "" {
		return errors.New("job_id cannot be empty")
	}
	if strings.TrimSpace(assignment.JobType) == "" {
		return errors.New("job_type cannot be empty")
	}
	if strings.TrimSpace(assignment.Data) == "" {
		return errors.New("data cannot be empty")
	}
	return nil
}

func (result JobResult) Validate() error {
	if strings.TrimSpace(result.AgentID) == "" || strings.TrimSpace(result.JobID) == "" {
		return errors.New("agent_id and job_id cannot be empty")
	}
	if result.Status != "success" && result.Status != "failed" && result.Status != "cancelled" {
		return errors.New("invalid job status")
	}
	return nil
}

func DecodeJobAssignment(data []byte) (JobAssignment, error) {
	var assignment JobAssignment
	if err := json.Unmarshal(data, &assignment); err != nil {
		return assignment, err
	}
	if err := assignment.Validate(); err != nil {
		return assignment, err
	}
	return assignment, nil
}

func DecodeJobResult(data []byte) (JobResult, error) {
	var result JobResult
	if err := json.Unmarshal(data, &result); err != nil {
		return result, err
	}
	if err := result.Validate(); err != nil {
		return result, err
	}
	return result, nil
}
