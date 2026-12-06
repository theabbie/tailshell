package mcpx

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func rpc(t *testing.T, method, params string) map[string]any {
	q := rpcReq{ID: json.RawMessage("1"), Method: method, Params: json.RawMessage(params)}
	resp, _ := handle(context.Background(), q, "", nil)
	if resp.Error != nil {
		t.Fatalf("%s: %v", method, resp.Error.Message)
	}
	b, _ := json.Marshal(resp.Result)
	var m map[string]any
	json.Unmarshal(b, &m)
	return m
}

func TestScreenUI(t *testing.T) {
	if _, ok := rpc(t, "initialize", `{}`)["capabilities"].(map[string]any)["resources"]; !ok {
		t.Error("resources capability not declared")
	}
	var found map[string]any
	for _, x := range rpc(t, "tools/list", `{}`)["tools"].([]any) {
		if x.(map[string]any)["name"] == "phone_screen" {
			found = x.(map[string]any)
		}
	}
	meta, _ := found["_meta"].(map[string]any)
	if meta["openai/outputTemplate"] != "ui://tailshell/screen.html" || meta["ui"].(map[string]any)["resourceUri"] != "ui://tailshell/screen.html" {
		t.Errorf("tool _meta: %v", found["_meta"])
	}
	if found["annotations"].(map[string]any)["readOnlyHint"] != true {
		t.Error("phone_screen should be read-only")
	}
	res := rpc(t, "resources/list", `{}`)["resources"].([]any)[0].(map[string]any)
	if res["uri"] != "ui://tailshell/screen.html" || res["mimeType"] != "text/html;profile=mcp-app" {
		t.Errorf("resource: %v", res)
	}
	c := rpc(t, "resources/read", `{"uri":"ui://tailshell/screen.html"}`)["contents"].([]any)[0].(map[string]any)
	if c["mimeType"] != "text/html;profile=mcp-app" || !strings.Contains(c["text"].(string), "phone_tap") || strings.Contains(c["text"].(string), "max-height: 68vh") || !strings.Contains(c["text"].(string), `id="ph"`) {
		t.Error("resource contents")
	}
	q := rpcReq{ID: json.RawMessage("1"), Method: "resources/read", Params: json.RawMessage(`{"uri":"ui://other"}`)}
	if resp, _ := handle(context.Background(), q, "", nil); resp.Error == nil {
		t.Error("unknown resource accepted")
	}
}
