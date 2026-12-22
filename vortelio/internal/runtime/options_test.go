package runtime

import (
	"encoding/json"
	"testing"

	"github.com/vortelio/vortelio/internal/hub"
)

func TestTemperatureZeroIsSent(t *testing.T) {
	temp := func(r *LLMRunner, o LLMOptions) interface{} {
		p := map[string]interface{}{}
		r.setTemperature(p, o)
		return p["temperature"]
	}
	if v := temp(&LLMRunner{}, LLMOptions{TemperatureOn: true}); v != 0.0 {
		t.Errorf("explicit 0 became %v", v)
	}
	if v := temp(&LLMRunner{}, LLMOptions{}); v != 0.7 {
		t.Errorf("default %v", v)
	}
	if v := temp(&LLMRunner{ownTemp: true}, LLMOptions{}); v != nil {
		t.Errorf("model's own temperature overridden with %v", v)
	}
}

func TestResponseFormatWrapsSchema(t *testing.T) {
	for _, in := range []string{
		`{"type":"object","properties":{"a":{"type":"string"}}}`,
		`{"name":"x","schema":{"type":"object","properties":{"a":{"type":"string"}}}}`,
	} {
		b, _ := json.Marshal(responseFormat(in))
		var out struct {
			Type   string `json:"type"`
			Schema struct {
				Schema struct {
					Type string `json:"type"`
				} `json:"schema"`
			} `json:"json_schema"`
		}
		json.Unmarshal(b, &out)
		if out.Type != "json_schema" || out.Schema.Schema.Type != "object" {
			t.Errorf("%s -> %s", in, b)
		}
	}
	if responseFormat("") != nil {
		t.Error("no format must send nothing")
	}
}

func TestModelfileParametersApply(t *testing.T) {
	m := &hub.Model{ModelParameters: map[string]string{"temperature": "0", "top_k": "20", "stop": "X"}, StopTokens: []string{"X", "Y"}}
	o := withModelDefaults(LLMOptions{TopK: 5}, m)
	if !o.TemperatureOn || o.Temperature != 0 || o.TopK != 5 || len(o.Stop) != 2 {
		t.Fatalf("%+v", o)
	}
	if o = withModelDefaults(LLMOptions{Temperature: 0.9, Stop: []string{"Z"}}, m); o.Temperature != 0.9 || o.Stop[0] != "Z" {
		t.Fatalf("request options lost: %+v", o)
	}
}
