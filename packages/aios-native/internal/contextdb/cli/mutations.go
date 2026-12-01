package cli

import (
	"context"
	"os"
	"path/filepath"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func checkpoint(ctx context.Context, data *store.Store, values options) (contextdb.Record, error) {
	sessionID, err := values.required("session")
	if err != nil {
		return nil, err
	}
	summary, err := values.required("summary")
	if err != nil {
		return nil, err
	}
	input := contextdb.Record{
		"sessionId": sessionID, "summary": summary,
		"nextActions": values.csv("next", "|"), "artifacts": values.csv("artifacts", "|"),
	}
	if status, ok := values["status"].(string); ok {
		input["status"] = status
	}
	telemetry := contextdb.Record{}
	result := values.text("verify-result")
	valid := result == "unknown" || result == "passed" || result == "failed" || result == "partial"
	if valid || values.text("verify-evidence") != "" {
		if !valid {
			result = "unknown"
		}
		verification := contextdb.Record{"result": result}
		if evidence := values.text("verify-evidence"); evidence != "" {
			verification["evidence"] = evidence
		}
		telemetry["verification"] = verification
	}
	for flag, key := range map[string]string{"retry-count": "retryCount", "elapsed-ms": "elapsedMs"} {
		if value, ok := values.number(flag); ok {
			telemetry[key] = value
		}
	}
	if failure, ok := values["failure-category"].(string); ok {
		telemetry["failureCategory"] = failure
	}
	cost := contextdb.Record{}
	for flag, key := range map[string]string{
		"cost-input-tokens": "inputTokens", "cost-output-tokens": "outputTokens",
		"cost-total-tokens": "totalTokens", "cost-usd": "usd",
	} {
		if value, ok := values.number(flag); ok {
			cost[key] = value
		}
	}
	telemetry["cost"] = cost
	input["telemetry"] = telemetry
	return data.WriteCheckpoint(ctx, input)
}

func syncIndex(ctx context.Context, data *store.Store, values options) (contextdb.Record, error) {
	result, err := data.SyncIndex(ctx, values.enabled("force"))
	if err != nil {
		return nil, err
	}
	if file, ok := values["jsonl-out"].(string); ok {
		if !filepath.IsAbs(file) {
			file = filepath.Join(data.WorkspaceRoot, file)
		}
		record := contextdb.Record{"command": "index:sync", "recordedAt": data.Now().UTC().Format("2006-01-02T15:04:05.000Z")}
		for key, value := range result {
			record[key] = value
		}
		encoded, err := text16.Marshal(record)
		if err != nil {
			return nil, err
		}
		if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			return nil, err
		}
		handle, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0644)
		if err != nil {
			return nil, err
		}
		_, writeErr := handle.Write(append(encoded, '\n'))
		closeErr := handle.Close()
		if writeErr != nil {
			return nil, writeErr
		}
		if closeErr != nil {
			return nil, closeErr
		}
	}
	if values.enabled("stats") {
		return result, nil
	}
	compact := contextdb.Record{}
	for _, key := range []string{"ok", "mode", "workspaceRoot", "dbPath", "forced", "skippedByThrottle", "tookMs", "syncedAt"} {
		if value, ok := result[key]; ok {
			compact[key] = value
		}
	}
	return compact, nil
}
