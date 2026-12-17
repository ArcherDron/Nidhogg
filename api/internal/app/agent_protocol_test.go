package app

import (
	"encoding/json"
	"testing"
)

func TestAgentPacketValidationAndCorrelation(t *testing.T) {
	request := ServiceRequest{MsgID: "message-1", JobType: "echo", Data: []byte("hello")}
	if err := request.Validate(); err != nil {
		t.Fatal(err)
	}
	jobID := "job-1"
	response := request.Respond(&jobID, request.Data)
	if err := response.Validate(); err != nil {
		t.Fatal(err)
	}
	if response.MsgID != request.MsgID || response.JobID == nil || *response.JobID != jobID {
		t.Fatalf("response did not preserve correlation: %+v", response)
	}
	wire, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	if string(wire) != `{"msg_id":"message-1","job_type":"echo","data":"aGVsbG8="}` {
		t.Fatalf("unexpected wire packet: %s", wire)
	}
}

func TestTransportEnvelopeCarriesServicePacket(t *testing.T) {
	request := ServiceRequest{MsgID: "service-1", JobType: "echo", Data: []byte("hello")}
	data, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	message := TransportMessage{ClientID: "agent-1", MsgID: "transport-1", Data: data}
	decoded, err := message.DecodeServiceRequest()
	if err != nil {
		t.Fatal(err)
	}
	if decoded.MsgID != request.MsgID || decoded.JobType != request.JobType {
		t.Fatalf("unexpected decoded request: %+v", decoded)
	}
}

func TestServiceRequestEnvelopeRoundTrip(t *testing.T) {
	request := ServiceRequest{MsgID: "service-2", JobType: "echo", Data: []byte("payload")}
	message, err := NewServiceRequestEnvelope("agent-1", "transport-2", request)
	if err != nil {
		t.Fatal(err)
	}
	responseData, err := json.Marshal(ClientResponse{MsgID: request.MsgID, Data: request.Data})
	if err != nil {
		t.Fatal(err)
	}
	responseMessage := message
	responseMessage.Data = responseData
	response, err := responseMessage.DecodeClientResponse()
	if err != nil {
		t.Fatal(err)
	}
	if response.MsgID != request.MsgID || string(response.Data) != string(request.Data) {
		t.Fatalf("unexpected response: %+v", response)
	}
}

func TestAgentPacketValidationRejectsMissingFields(t *testing.T) {
	for _, request := range []ServiceRequest{
		{JobType: "echo"},
		{MsgID: "message-1"},
		{MsgID: "message-1", JobType: string(make([]byte, 257))},
	} {
		if err := request.Validate(); err == nil {
			t.Fatalf("expected invalid request: %+v", request)
		}
	}
}
