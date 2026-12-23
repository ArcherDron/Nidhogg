package app

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"strconv"
	"strings"
)

type templateContext struct {
	listenerID   string
	agentID      string
	messageID    string
	jobID        *string
	requestData  []byte
	responseData []byte
}

func renderListenerTemplate(template string, context templateContext) ([]byte, error) {
	var output []byte
	for len(template) > 0 {
		start := strings.Index(template, "{{")
		if start < 0 {
			if strings.Contains(template, "}}") {
				return nil, fmt.Errorf("unmatched template terminator")
			}
			output = append(output, template...)
			break
		}
		output = append(output, template[:start]...)
		afterOpen := template[start+2:]
		end := strings.Index(afterOpen, "}}")
		if end < 0 {
			return nil, fmt.Errorf("unterminated template expression")
		}
		expression := strings.TrimSpace(afterOpen[:end])
		if strings.ContainsAny(expression, "{}") {
			return nil, fmt.Errorf("malformed template expression")
		}
		if value, ok, err := templateVariable(expression, context); ok {
			if err != nil {
				return nil, err
			}
			output = append(output, value...)
		} else {
			name, args, err := parseTemplateCall(expression)
			if err != nil {
				return nil, err
			}
			value, err := evaluateTemplateMacro(name, args, context)
			if err != nil {
				return nil, err
			}
			output = append(output, value...)
		}
		template = afterOpen[end+2:]
	}
	return output, nil
}

func templateVariable(name string, context templateContext) ([]byte, bool, error) {
	switch name {
	case "listener.id":
		return []byte(context.listenerID), true, nil
	case "agent.id":
		return []byte(context.agentID), true, nil
	case "message.id":
		return []byte(context.messageID), true, nil
	case "job.id":
		if context.jobID == nil {
			return nil, true, fmt.Errorf("job.id is unavailable")
		}
		return []byte(*context.jobID), true, nil
	case "request.data":
		return context.requestData, true, nil
	case "response.data":
		return context.responseData, true, nil
	default:
		return nil, false, nil
	}
}

func parseTemplateCall(expression string) (string, []string, error) {
	open := strings.IndexByte(expression, '(')
	if open <= 0 || !strings.HasSuffix(expression, ")") {
		return "", nil, fmt.Errorf("unsupported template expression")
	}
	name := strings.TrimSpace(expression[:open])
	inside := expression[open+1 : len(expression)-1]
	args := make([]string, 0, 2)
	start := 0
	var quote byte
	for index := 0; index < len(inside); index++ {
		char := inside[index]
		if quote != 0 {
			if char == quote {
				quote = 0
			}
			continue
		}
		if char == '\'' || char == '"' {
			quote = char
		} else if char == ',' {
			args = append(args, strings.TrimSpace(inside[start:index]))
			start = index + 1
		}
	}
	if quote != 0 {
		return "", nil, fmt.Errorf("unterminated macro string argument")
	}
	if strings.TrimSpace(inside) != "" {
		args = append(args, strings.TrimSpace(inside[start:]))
	}
	return name, args, nil
}

func templateArgument(argument string, context templateContext) ([]byte, error) {
	argument = strings.TrimSpace(argument)
	if len(argument) >= 2 && ((argument[0] == '"' && argument[len(argument)-1] == '"') ||
		(argument[0] == '\'' && argument[len(argument)-1] == '\'')) {
		return []byte(argument[1 : len(argument)-1]), nil
	}
	if value, ok, err := templateVariable(argument, context); ok {
		return bytes.Clone(value), err
	}
	return nil, fmt.Errorf("unsupported macro argument")
}

func evaluateTemplateMacro(name string, args []string, context templateContext) ([]byte, error) {
	if name == "xor" {
		if len(args) != 2 {
			return nil, fmt.Errorf("xor expects key and data")
		}
		key, err := templateArgument(args[0], context)
		if err != nil {
			return nil, err
		}
		value, err := templateArgument(args[1], context)
		if err != nil {
			return nil, err
		}
		if len(key) == 0 {
			return nil, fmt.Errorf("xor key cannot be empty")
		}
		for index := range value {
			value[index] ^= key[index%len(key)]
		}
		encoded := make([]byte, base64.StdEncoding.EncodedLen(len(value)))
		base64.StdEncoding.Encode(encoded, value)
		return encoded, nil
	}
	if name == "random_char" {
		if len(args) != 1 {
			return nil, fmt.Errorf("random_char expects a length")
		}
		length, err := strconv.Atoi(strings.TrimSpace(args[0]))
		if err != nil || length < 0 || length > 4096 {
			return nil, fmt.Errorf("random_char length must be 0..=4096")
		}
		const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
		random := make([]byte, length)
		if _, err := io.ReadFull(rand.Reader, random); err != nil {
			return nil, err
		}
		for index, value := range random {
			random[index] = alphabet[int(value)%len(alphabet)]
		}
		return random, nil
	}
	if len(args) != 1 {
		return nil, fmt.Errorf("%s expects one data argument", name)
	}
	value, err := templateArgument(args[0], context)
	if err != nil {
		return nil, err
	}
	switch name {
	case "b64encode":
		encoded := make([]byte, base64.StdEncoding.EncodedLen(len(value)))
		base64.StdEncoding.Encode(encoded, value)
		return encoded, nil
	case "b64decode":
		decoded := make([]byte, base64.StdEncoding.DecodedLen(len(value)))
		count, err := base64.StdEncoding.Decode(decoded, value)
		return decoded[:count], err
	case "b64encode_url":
		encoded := make([]byte, base64.URLEncoding.EncodedLen(len(value)))
		base64.URLEncoding.Encode(encoded, value)
		return encoded, nil
	case "b64decode_url":
		decoded := make([]byte, base64.URLEncoding.DecodedLen(len(value)))
		count, err := base64.URLEncoding.Decode(decoded, value)
		return decoded[:count], err
	default:
		return nil, fmt.Errorf("unsupported template macro")
	}
}

func reverseTemplateData(template string, data []byte, context templateContext) ([]byte, error) {
	trimmed := strings.TrimSpace(template)
	if !strings.HasPrefix(trimmed, "{{") || !strings.HasSuffix(trimmed, "}}") {
		return data, nil
	}
	name, args, err := parseTemplateCall(strings.TrimSpace(trimmed[2 : len(trimmed)-2]))
	if err != nil {
		return data, nil
	}
	inverse := name
	switch name {
	case "b64encode":
		inverse = "b64decode"
	case "b64decode":
		inverse = "b64encode"
	case "b64encode_url":
		inverse = "b64decode_url"
	case "b64decode_url":
		inverse = "b64encode_url"
	case "xor":
		if len(args) != 2 {
			return nil, fmt.Errorf("xor expects key and data")
		}
		decoded := make([]byte, base64.StdEncoding.DecodedLen(len(data)))
		count, err := base64.StdEncoding.Decode(decoded, data)
		if err != nil {
			return nil, fmt.Errorf("invalid XOR macro encoding")
		}
		decoded = decoded[:count]
		key, err := templateArgument(args[0], context)
		if err != nil {
			return nil, err
		}
		if len(key) == 0 {
			return nil, fmt.Errorf("xor key cannot be empty")
		}
		for index := range decoded {
			decoded[index] ^= key[index%len(key)]
		}
		return decoded, nil
	default:
		// random_char has no inverse; leave generated values as-is.
		return data, nil
	}
	if inverse != "xor" {
		if len(args) != 1 {
			return nil, fmt.Errorf("%s expects one data argument", name)
		}
		args[0] = "response.data"
	}
	context.responseData = data
	return evaluateTemplateMacro(inverse, args, context)
}

func reverseTemplateValue(template string, value []byte, context templateContext) ([]byte, error) {
	start := strings.Index(template, "{{")
	if start < 0 {
		return value, nil
	}
	afterOpen := template[start+2:]
	end := strings.Index(afterOpen, "}}")
	if end < 0 || strings.Contains(afterOpen[end+2:], "{{") {
		return nil, fmt.Errorf("unsupported nested template transform")
	}
	expression := strings.TrimSpace(afterOpen[:end])
	name, _, err := parseTemplateCall(expression)
	if err != nil {
		return value, nil
	}
	if name == "random_char" {
		return value, nil
	}
	prefix, err := renderListenerTemplate(template[:start], context)
	if err != nil {
		return nil, err
	}
	suffix, err := renderListenerTemplate(afterOpen[end+2:], context)
	if err != nil {
		return nil, err
	}
	if !bytes.HasPrefix(value, prefix) || !bytes.HasSuffix(value, suffix) ||
		len(value) < len(prefix)+len(suffix) {
		return nil, fmt.Errorf("request field does not match configured macro")
	}
	transformedEnd := len(value) - len(suffix)
	transformed := value[len(prefix):transformedEnd]
	decoded, err := reverseTemplateData("{{"+expression+"}}", transformed, context)
	if err != nil {
		return nil, err
	}
	output := make([]byte, 0, len(prefix)+len(decoded)+len(suffix))
	output = append(output, prefix...)
	output = append(output, decoded...)
	output = append(output, suffix...)
	return output, nil
}
