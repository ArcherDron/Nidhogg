package app

import (
	"bytes"
	"testing"
)

func TestListenerTemplateMacrosRoundTrip(t *testing.T) {
	context := templateContext{
		listenerID:   "listener-1",
		agentID:      "agent-1",
		messageID:    "message-1",
		requestData:  []byte("hello"),
		responseData: []byte("payload"),
	}

	for _, test := range []struct {
		name     string
		template string
		encoded  string
	}{
		{"standard-base64", "{{ b64encode(request.data) }}", "aGVsbG8="},
		{"url-base64", "{{ b64encode_url(request.data) }}", "aGVsbG8="},
	} {
		t.Run(test.name, func(t *testing.T) {
			encoded, err := renderListenerTemplate(test.template, context)
			if err != nil {
				t.Fatal(err)
			}
			if string(encoded) != test.encoded {
				t.Fatalf("encoded = %q, want %q", encoded, test.encoded)
			}
			decoded, err := reverseTemplateData(test.template, encoded, context)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(decoded, context.requestData) {
				t.Fatalf("decoded = %q, want %q", decoded, context.requestData)
			}
		})
	}

	xored, err := renderListenerTemplate(`{{ xor('key', request.data) }}`, context)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := reverseTemplateData(`{{ xor('key', request.data) }}`, xored, context)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(decoded, context.requestData) {
		t.Fatalf("xor inverse = %q, want %q", decoded, context.requestData)
	}
	headerTemplate := `BYO{{ xor('key', 'data') }}`
	headerValue, err := renderListenerTemplate(headerTemplate, context)
	if err != nil {
		t.Fatal(err)
	}
	headerPlaintext, err := reverseTemplateValue(headerTemplate, headerValue, context)
	if err != nil {
		t.Fatal(err)
	}
	if string(headerPlaintext) != "BYOdata" {
		t.Fatalf("header xor inverse = %q, want BYOdata", headerPlaintext)
	}
	requestTemplate := "BYO{{ b64encode(request.data) }}!"
	requestValue, err := renderListenerTemplate(requestTemplate, context)
	if err != nil {
		t.Fatal(err)
	}
	requestPlaintext, err := reverseTemplateValue(requestTemplate, requestValue, context)
	if err != nil {
		t.Fatal(err)
	}
	if string(requestPlaintext) != "BYOhello!" {
		t.Fatalf("request macro inverse = %q, want BYOhello!", requestPlaintext)
	}

	random, err := renderListenerTemplate("{{ random_char(32) }}", context)
	if err != nil {
		t.Fatal(err)
	}
	if len(random) != 32 {
		t.Fatalf("random_char length = %d, want 32", len(random))
	}
	for _, char := range random {
		if !(char >= 'A' && char <= 'Z' || char >= 'a' && char <= 'z' || char >= '0' && char <= '9') {
			t.Fatalf("random_char returned unexpected character %q", char)
		}
	}
}
