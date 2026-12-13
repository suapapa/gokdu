package direct

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/suapapa/guppet/internal/srt"
)

func TestDirectCuesReadsJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{
				"message": map[string]any{
					"content": "```json\n{\"cues\":[{\"at_ms\":120,\"do\":\"motion\",\"name\":\"nod\",\"duration_ms\":1400}]}\n```",
				},
			}},
		})
	}))
	defer srv.Close()

	client := &Client{Endpoint: srv.URL + "/v1", APIKey: "test-key", Model: "demo-model", HTTP: srv.Client()}
	cues, err := client.DirectCues(context.Background(), []srt.Cue{{Index: 1, StartMS: 0, EndMS: 1000, Text: "안녕하세요."}}, 2000)
	if err != nil {
		t.Fatal(err)
	}
	if len(cues) != 1 || cues[0].Name != "nod" || cues[0].AtMS != 120 || cues[0].DurationMS == nil || *cues[0].DurationMS != 1400 {
		t.Fatalf("cues = %+v", cues)
	}
}
