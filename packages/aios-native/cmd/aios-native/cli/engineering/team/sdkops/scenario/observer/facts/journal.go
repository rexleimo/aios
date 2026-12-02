package facts

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team/sdkops/fixtures"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

var journalRecordName = regexp.MustCompile(`^iteration-(\d+)\.json$`)

// Journal re-reads the committed ledger directory itself: it does not trust the
// candidate's Latest projection or cross-read flag.
func Journal(op string, raw json.RawMessage, workspace string) (map[string]any, error) {
	var value fixtures.JournalResult
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, err
	}
	fields := map[string]any{}
	dir := value.Paths["dir"]
	rel, err := filepath.Rel(workspace, dir)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return nil, errors.New("journal ledger directory escapes owned workspace")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	latest, file := 0, ""
	for _, entry := range entries {
		match := journalRecordName.FindStringSubmatch(entry.Name())
		if match == nil {
			continue
		}
		number, convErr := strconv.Atoi(match[1])
		if convErr == nil && number > latest {
			latest, file = number, entry.Name()
		}
	}
	if latest == 0 {
		fields["ledgerLastIteration"] = 0
		fields["recordUnreadable"] = true
		return fields, nil
	}
	fields["ledgerLastIteration"] = latest
	recordRaw, readErr := os.ReadFile(filepath.Join(dir, file))
	var record map[string]any
	unreadable := readErr != nil || !json.Valid(recordRaw) || json.Unmarshal(recordRaw, &record) != nil
	fields["recordUnreadable"] = unreadable
	if unreadable {
		return fields, nil
	}
	if value.Record != nil {
		fields["crossReadEqual"] = equalJSON(value.Record, record)
	}
	if value.LegacyRecord != nil {
		_, selfReport := record["selfReport"]
		_, safeBypass := record["safeBypass"]
		outcome, _ := record["outcome"].(string)
		fields["sourceFieldLossRetained"] = selfReport && safeBypass && outcome != ""
	}
	return fields, nil
}

func equalJSON(left, right map[string]any) bool {
	a, err := p.MarshalJSONValue(left)
	if err != nil {
		return false
	}
	b, err := p.MarshalJSONValue(right)
	if err != nil {
		return false
	}
	var av, bv any
	if json.Unmarshal(a, &av) != nil || json.Unmarshal(b, &bv) != nil {
		return false
	}
	return reflect.DeepEqual(av, bv)
}
