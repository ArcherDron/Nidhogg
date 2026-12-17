package app

import (
	"errors"
	"strings"
)

// Validate checks the service packet rules shared with the Rust agent runtime.
func (request ServiceRequest) Validate() error {
	if strings.TrimSpace(request.MsgID) == "" {
		return errors.New("msg_id cannot be empty")
	}
	if strings.TrimSpace(request.JobType) == "" {
		return errors.New("job_type cannot be empty")
	}
	if len(request.JobType) > 256 {
		return errors.New("job_type is too long")
	}
	return nil
}

func (request ServiceRequest) Respond(jobID *string, data []byte) ClientResponse {
	return ClientResponse{MsgID: request.MsgID, JobID: jobID, Data: data}
}

func (response ClientResponse) Validate() error {
	if strings.TrimSpace(response.MsgID) == "" {
		return errors.New("msg_id cannot be empty")
	}
	return nil
}
