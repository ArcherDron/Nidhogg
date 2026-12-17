package app

import (
	"encoding/json"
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

// Validate checks the identity and correlation fields of a transport packet.
func (message TransportMessage) Validate() error {
	if strings.TrimSpace(message.ClientID) == "" {
		return errors.New("client_id cannot be empty")
	}
	if strings.TrimSpace(message.MsgID) == "" {
		return errors.New("msg_id cannot be empty")
	}
	return nil
}

func (request ServiceRequest) Respond(jobID *string, data []byte) ClientResponse {
	return ClientResponse{MsgID: request.MsgID, JobID: jobID, Data: data}
}

// DecodeServiceRequest extracts a service packet carried in the transport
// envelope's data field.
func (message TransportMessage) DecodeServiceRequest() (ServiceRequest, error) {
	if err := message.Validate(); err != nil {
		return ServiceRequest{}, err
	}
	var request ServiceRequest
	if err := json.Unmarshal(message.Data, &request); err != nil {
		return ServiceRequest{}, err
	}
	if err := request.Validate(); err != nil {
		return ServiceRequest{}, err
	}
	return request, nil
}

func NewServiceRequestEnvelope(clientID, transportMsgID string, request ServiceRequest) (TransportMessage, error) {
	if strings.TrimSpace(clientID) == "" || strings.TrimSpace(transportMsgID) == "" {
		return TransportMessage{}, errors.New("client_id and msg_id cannot be empty")
	}
	if err := request.Validate(); err != nil {
		return TransportMessage{}, err
	}
	data, err := json.Marshal(request)
	if err != nil {
		return TransportMessage{}, err
	}
	return TransportMessage{ClientID: clientID, MsgID: transportMsgID, Data: data}, nil
}

func (message TransportMessage) DecodeClientResponse() (ClientResponse, error) {
	if err := message.Validate(); err != nil {
		return ClientResponse{}, err
	}
	var response ClientResponse
	if err := json.Unmarshal(message.Data, &response); err != nil {
		return ClientResponse{}, err
	}
	if err := response.Validate(); err != nil {
		return ClientResponse{}, err
	}
	return response, nil
}

func (response ClientResponse) Encode() ([]byte, error) {
	return json.Marshal(response)
}

func (response ClientResponse) Validate() error {
	if strings.TrimSpace(response.MsgID) == "" {
		return errors.New("msg_id cannot be empty")
	}
	return nil
}
