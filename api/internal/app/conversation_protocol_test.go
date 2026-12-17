package app

import "testing"

func TestConversationJobShapes(t *testing.T) {
	assignment := JobAssignment{
		AgentID: "alex_33",
		JobID:   "j_1",
		JobType: "render_cmd",
		Data:    "ipconfig /all",
	}
	if err := assignment.Validate(); err != nil {
		t.Fatal(err)
	}
	result := JobResult{
		AgentID: assignment.AgentID,
		JobID:   assignment.JobID,
		Status:  "success",
		Data:    "command output",
	}
	if err := result.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestConversationRejectsInvalidPackets(t *testing.T) {
	if _, err := DecodeJobAssignment([]byte(`{"agent_id":"alex_33","job_id":"j_1","job_type":"render_cmd","data":""}`)); err == nil {
		t.Fatal("expected empty data rejection")
	}
	if _, err := DecodeJobResult([]byte(`{"agent_id":"alex_33","job_id":"j_1","status":"unknown","data":"x"}`)); err == nil {
		t.Fatal("expected status rejection")
	}
}
