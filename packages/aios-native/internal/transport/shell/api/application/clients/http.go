package clients

import (
	"context"
	"net/http"
	"regexp"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/capability"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/wire"
)

var clientID = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)
var revision = regexp.MustCompile(`^[a-f0-9]{64}$`)
var statuses = map[string]int{"INVALID_REQUEST": 400, "INVALID_CLIENT": 400, "CONFIRM_REQUIRED": 400, "REVISION_REQUIRED": 400, "STALE_REVISION": 409, "CLIENTS_LOCKED": 423, "UPDATE_UNSUPPORTED": 422}

type Handler struct{ Capability capability.Port }

func failure(code, message string) map[string]any {
	return map[string]any{"ok": false, "error": map[string]any{"code": code, "message": message}}
}

func requestArgs(body map[string]any) []string {
	for key := range body {
		if key != "action" && key != "client" && key != "confirm" && key != "expectedRevision" {
			return nil
		}
	}
	action, _ := body["action"].(string)
	if action == "inventory" && len(body) == 1 {
		return []string{"inventory"}
	}
	client, ok := body["client"].(string)
	if !ok || !clientID.MatchString(client) {
		return nil
	}
	if action == "preview-update" && len(body) == 2 {
		return []string{action, client}
	}
	confirm, _ := body["confirm"].(bool)
	rev, revOK := body["expectedRevision"].(string)
	if action == "update" && confirm && revOK && revision.MatchString(rev) {
		return []string{action, client, "--confirm", "--expected-revision", rev}
	}
	return nil
}

func (h Handler) execute(ctx context.Context, body map[string]any) map[string]any {
	args := requestArgs(body)
	if args == nil {
		return failure("INVALID_REQUEST", "Invalid client action. Updates require confirm:true and the exact preview expectedRevision.")
	}
	if h.Capability.ClientManagement == nil {
		return failure("CLI_UNAVAILABLE", "The installed runtime does not include client management.")
	}
	timeout := 20 * time.Second
	if args[0] == "update" {
		timeout = 145 * time.Second
	}
	result := h.Capability.ClientManagement(ctx, capability.Request{Args: args, Timeout: timeout, MaxBytes: 1 << 20, Env: map[string]string{"LANG": "C", "LC_ALL": "C", "CI": "1", "NO_COLOR": "1"}})
	if result.Err != nil || result.ExitCode != 0 && result.ExitCode != 1 {
		return failure("CAPABILITY_FAILED", "Client capability failed or exceeded its time/output limit.")
	}
	if len([]byte(result.Stdout)) > 1<<20 {
		return failure("CAPABILITY_FAILED", "Invalid client capability response.")
	}
	value, isObj := capability.Parse(result.Stdout).(map[string]any)
	okVal, okIsBool := value["ok"].(bool)
	valid := isObj && okIsBool && !(result.ExitCode == 1 && okVal)
	if !okVal {
		errObj, _ := value["error"].(map[string]any)
		_, codeOK := errObj["code"].(string)
		_, msgOK := errObj["message"].(string)
		valid = valid && codeOK && msgOK
	} else {
		switch args[0] {
		case "inventory":
			_, arrOK := value["clients"].([]any)
			valid = valid && arrOK
		case "preview-update":
			_, objOK := value["preview"].(map[string]any)
			valid = valid && objOK
		default:
			_, objOK := value["result"].(map[string]any)
			valid = valid && objOK
		}
	}
	if !valid {
		return failure("CAPABILITY_FAILED", "Client capability returned invalid JSON or an invalid response shape.")
	}
	return value
}

func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body := map[string]any{"action": "inventory"}
	if r.Method == "POST" {
		var err error
		body, err = wire.ReadObject(r, 4096)
		if err != nil {
			wire.JSON(w, 400, failure("INVALID_REQUEST", "Expected a JSON client action no larger than 4096 bytes."), true)
			return
		}
		if action, _ := body["action"].(string); action != "preview-update" && action != "update" {
			wire.JSON(w, 400, failure("INVALID_REQUEST", "Expected preview-update or update."), true)
			return
		}
	}
	result := h.execute(r.Context(), body)
	status := 200
	if ok, _ := result["ok"].(bool); !ok {
		errObj, _ := result["error"].(map[string]any)
		code, _ := errObj["code"].(string)
		status = statuses[code]
		if status == 0 {
			status = 502
		}
	}
	wire.JSON(w, status, result, true)
}
