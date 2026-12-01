package sqlite

import (
	"database/sql"
	"math"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func trim(s string) string { return text16.TrimSpace(s) }

func stringArray(raw string) []string {
	var values []any
	out := []string{}
	if text16.Unmarshal([]byte(raw), &values) == nil {
		for _, v := range values {
			if s, ok := v.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}

func object(raw any) contextdb.Record {
	s, _ := raw.(string)
	var obj contextdb.Record
	if text16.Unmarshal([]byte(s), &obj) != nil {
		return nil
	}
	return obj
}

func jsonValue(v any) (string, error) {
	// The shared codec preserves isolated UTF-16 units as JSON escapes, including
	// nested object keys, and emits HTML/line separators as JSON.stringify does.
	b, err := text16.Marshal(v)
	return string(b), err
}

func bindArgs(args []any) []any {
	out := make([]any, len(args))
	for i, value := range args {
		switch s := value.(type) {
		case string:
			value = text16.UTF8(s)
		case text16.String:
			value = text16.UTF8(string(s))
		}
		out[i] = value
	}
	return out
}

func optionalJSON(v any) (any, error) {
	if v == nil || v == false || v == "" {
		return nil, nil
	}
	return jsonValue(v)
}

func array(v any) []string {
	s, err := jsonValue(v)
	if err != nil {
		return []string{}
	}
	return stringArray(s)
}

func number(v any) (float64, bool) {
	var n float64
	switch v := v.(type) {
	case float64:
		n = v
	case int64:
		n = float64(v)
	case int:
		n = float64(v)
	default:
		return 0, false
	}
	return n, !math.IsNaN(n) && !math.IsInf(n, 0)
}

func normalizedSeq(v any) float64 {
	if n, ok := number(v); ok {
		return math.Max(0, math.Floor(n))
	}
	return 0
}

// readRows retains SQLite values until projection, so malformed legacy JSON and
// legacy telemetry columns follow the same fallback rules as the TS adapter.
func readRows(rows *sql.Rows) ([]contextdb.Record, error) {
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	result := []contextdb.Record{}
	for rows.Next() {
		values := make([]any, len(columns))
		pointers := make([]any, len(columns))
		for i := range values {
			pointers[i] = &values[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			return nil, err
		}
		row := contextdb.Record{}
		for i, name := range columns {
			value := values[i]
			if n, ok := value.(int64); ok {
				value = float64(n)
			}
			// SQL TEXT crosses Node's byte-decoding boundary before JSON.parse.
			// This is deliberately different from WTF-8 parameter binding above.
			if s, ok := value.(string); ok {
				value = text16.DecodeUTF8([]byte(s))
			}
			row[name] = value
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

func project(row contextdb.Record, columns, keys []string) contextdb.Record {
	out := contextdb.Record{}
	for i, column := range columns {
		out[keys[i]] = row[column]
	}
	return out
}

func eventRecord(row contextdb.Record) contextdb.Record {
	out := project(row, strings.Fields(eventColumns), strings.Fields("eventId sessionId seq ts tsEpoch project agent role kind text refs turn textHash signatureHash"))
	out["refs"] = stringArray(stringField(row, "refs_json"))
	delete(out, "turn")
	if turn := object(row["turn_json"]); turn != nil {
		out["turn"] = turn
	}
	return out
}

func checkpointRecord(row contextdb.Record) contextdb.Record {
	out := project(row, strings.Fields(checkpointColumns)[:11], strings.Fields("checkpointId sessionId seq ts tsEpoch project agent status summary nextActions artifacts"))
	out["nextActions"] = stringArray(stringField(row, "next_actions_json"))
	out["artifacts"] = stringArray(stringField(row, "artifacts_json"))
	telemetry := object(row["telemetry_json"])
	if telemetry == nil {
		telemetry = contextdb.Record{}
		if s := stringField(row, "verification_result"); s != "" {
			telemetry["verification"] = contextdb.Record{"result": s}
		}
		for column, key := range map[string]string{"retry_count": "retryCount", "elapsed_ms": "elapsedMs"} {
			if n, ok := number(row[column]); ok && n >= 0 {
				telemetry[key] = n
			}
		}
		if s := stringField(row, "failure_category"); s != "" {
			telemetry["failureCategory"] = s
		}
		if cost := object(row["cost_json"]); cost != nil {
			telemetry["cost"] = cost
		}
		if len(telemetry) == 0 {
			return out
		}
	}
	out["telemetry"] = telemetry
	return out
}

func stringField(row contextdb.Record, key string) string {
	s, _ := row[key].(string)
	return s
}
