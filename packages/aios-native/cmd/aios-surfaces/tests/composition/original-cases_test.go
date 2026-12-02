package composition_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api"
)

const defaultOriginalCasesPath = "../reconstruction/testdata/frozen-cases.json"
const defaultOriginalCasesSHA256 = "6e02c81e00caad30599e04445b97f89990308274860313958c73a507a54a5240"

func originalCasesFile() (string, string) {
	file, expectedHash := os.Getenv("AIOS_ORIGINAL_CASES"), os.Getenv("AIOS_ORIGINAL_CASES_SHA256")
	if file == "" {
		return defaultOriginalCasesPath, defaultOriginalCasesSHA256
	}
	return file, expectedHash
}

// The current parent dataset is independent of this candidate's embedded test
// corpora. Every expected field must be consumed; unknown fields fail closed.
func TestParentOriginalTrustCases(t *testing.T) {
	file, expectedHash := originalCasesFile()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(raw)
	if hex.EncodeToString(digest[:]) != expectedHash {
		t.Fatal("parent case bytes changed")
	}
	var corpus struct{ Cases []json.RawMessage }
	if err = json.Unmarshal(raw, &corpus); err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, source := range corpus.Cases {
		var identity struct{ ID string }
		if err = json.Unmarshal(source, &identity); err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(identity.ID, "TRUST-") {
			continue
		}
		var c struct {
			ID      string
			Arrange struct {
				Token   string
				Port    int
				Request api.TrustRequest
			}
			Expect map[string]json.RawMessage
		}
		if err = json.Unmarshal(source, &c); err != nil {
			t.Fatal(err)
		}
		count++
		t.Run(c.ID, func(t *testing.T) {
			var action, reason string
			if err := json.Unmarshal(c.Expect["action"], &action); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(c.Expect["reason"], &reason); err != nil {
				t.Fatal(err)
			}
			options := api.TrustOptions{Token: c.Arrange.Token, Port: c.Arrange.Port}
			decision := api.DecideTrust(c.Arrange.Request, options)
			if decision.Action != action || decision.Reason != reason {
				t.Fatal(decision)
			}
			root, home := t.TempDir(), t.TempDir()
			owner, err := api.ComposeTrusted(api.Config{Root: root, Home: home, Env: func(string) string { return "" }}, options)
			if err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest("GET", "http://127.0.0.1:3126"+c.Arrange.Request.Pathname+"?discarded=1", nil)
			if c.Arrange.Request.Cookie != "" {
				request.AddCookie(&http.Cookie{Name: "aios_ui_token", Value: c.Arrange.Request.Cookie})
			}
			request.Header.Set("Origin", c.Arrange.Request.Origin)
			request.Header.Set("Sec-Fetch-Site", c.Arrange.Request.SecFetchSite)
			response := httptest.NewRecorder()
			owner.ServeHTTP(response, request)
			checked := []string{}
			for key, expected := range c.Expect {
				switch key {
				case "action", "reason":
				case "status":
					var status int
					if err := json.Unmarshal(expected, &status); err != nil {
						t.Fatal(err)
					}
					if response.Code != status {
						t.Fatal(response.Code, status)
					}
				case "bodyUTF8":
					var body string
					if err := json.Unmarshal(expected, &body); err != nil {
						t.Fatal(err)
					}
					if response.Body.String() != body {
						t.Fatal(response.Body.String(), body)
					}
				case "header":
					var headers map[string]string
					if err := json.Unmarshal(expected, &headers); err != nil {
						t.Fatal(err)
					}
					for name, value := range headers {
						if response.Header().Get(name) != value {
							t.Fatal(name, response.Header().Get(name), value)
						}
					}
				case "location":
					var location string
					if err := json.Unmarshal(expected, &location); err != nil {
						t.Fatal(err)
					}
					if response.Header().Get("Location") != location {
						t.Fatal(response.Header())
					}
				case "queryDropped":
					if string(expected) != "true" || strings.Contains(response.Header().Get("Location"), "?") {
						t.Fatal(response.Header())
					}
				case "cookie":
					var wanted struct {
						Name, Value, SameSite, Path string
						HTTPOnly, Secure            bool
					}
					if err := json.Unmarshal(expected, &wanted); err != nil {
						t.Fatal(err)
					}
					cookies := response.Result().Cookies()
					if len(cookies) != 1 {
						t.Fatal(cookies)
					}
					got := cookies[0]
					if got.Name != wanted.Name || got.Value != wanted.Value || got.Path != wanted.Path || got.HttpOnly != wanted.HTTPOnly || got.Secure != wanted.Secure || wanted.SameSite != "strict" || got.SameSite != http.SameSiteStrictMode {
						t.Fatal("cookie contract changed")
					}
				default:
					t.Fatalf("unhandled original expectation %s", key)
				}
				checked = append(checked, key)
			}
			for _, dir := range []string{root, home} {
				entries, err := os.ReadDir(dir)
				if err != nil || len(entries) != 0 {
					t.Fatalf("request wrote fixture %s %v %v", dir, entries, err)
				}
			}
			if action == "allow" && response.Header().Get("X-Aios-Deny") != "" {
				t.Fatal("allowed request denied")
			}
			digest := sha256.Sum256(source)
			observation := map[string]any{"id": c.ID, "definitionSHA256": hex.EncodeToString(digest[:]), "checked": checked, "decision": decision, "status": response.Code, "headers": response.Header(), "bodyUTF8": response.Body.String(), "fixtureUnchanged": true, "resource": "in-process HTTP recorder; no process launched"}
			data, err := json.Marshal(observation)
			if err != nil {
				t.Fatal(err)
			}
			t.Log("original-case-observation=" + string(data))
		})
	}
	if !reflect.DeepEqual(count, 7) {
		t.Fatal("original trust count", count)
	}
}
