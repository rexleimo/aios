package composition_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api"
)

func TestOriginalTrustCasesThroughHTTP(t *testing.T) {
	var corpus struct{ Cases []json.RawMessage }
	raw, err := os.ReadFile("../reconstruction/testdata/frozen-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &corpus); err != nil {
		t.Fatal(err)
	}
	observed := 0
	for _, source := range corpus.Cases {
		var id struct{ ID string }
		if err = json.Unmarshal(source, &id); err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(id.ID, "TRUST-") {
			continue
		}
		var row struct {
			ID      string
			Arrange struct {
				Token   string
				Port    int
				Request json.RawMessage
			}
			Expect struct {
				Action, Reason string
				Status         int
				BodyUTF8       string
				Header         map[string]string
				Location       string
			}
		}
		if err = json.Unmarshal(source, &row); err != nil {
			t.Fatal(err)
		}
		observed++
		t.Run(row.ID, func(t *testing.T) {
			options := api.TrustOptions{Token: row.Arrange.Token, Port: row.Arrange.Port}
			var sourceRequest api.TrustRequest
			if err := json.Unmarshal(row.Arrange.Request, &sourceRequest); err != nil {
				t.Fatal(err)
			}
			decision := api.DecideTrust(sourceRequest, options)
			if !reflect.DeepEqual(decision, api.TrustDecision{Action: row.Expect.Action, Reason: row.Expect.Reason}) {
				t.Fatal("source gate order changed", decision)
			}
			owner, err := api.ComposeTrusted(api.Config{Root: t.TempDir(), Home: t.TempDir(), Env: func(string) string { return "" }}, options)
			if err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest("GET", "http://127.0.0.1:3126"+sourceRequest.Pathname, nil)
			if sourceRequest.Cookie != "" {
				request.AddCookie(&http.Cookie{Name: "aios_ui_token", Value: sourceRequest.Cookie})
			}
			request.Header.Set("Origin", sourceRequest.Origin)
			request.Header.Set("Sec-Fetch-Site", sourceRequest.SecFetchSite)
			response := httptest.NewRecorder()
			owner.ServeHTTP(response, request)
			if row.Expect.Action == "deny" {
				if response.Code != row.Expect.Status || response.Body.String() != row.Expect.BodyUTF8 {
					t.Fatal(response.Code, response.Body.String())
				}
				for k, v := range row.Expect.Header {
					if response.Header().Get(k) != v {
						t.Fatal(k, response.Header())
					}
				}
			}
			if row.Expect.Action == "bootstrap" {
				if response.Code != 307 || response.Header().Get("Location") != row.Expect.Location {
					t.Fatal(response.Code, response.Header())
				}
				cookies := response.Result().Cookies()
				if len(cookies) != 1 || cookies[0].Name != "aios_ui_token" || cookies[0].Value != options.Token || !cookies[0].HttpOnly || cookies[0].Secure || cookies[0].SameSite != http.SameSiteStrictMode || cookies[0].Path != "/" {
					t.Fatal(cookies)
				}
			}
			if row.Expect.Action == "allow" && response.Header().Get("X-Aios-Deny") != "" {
				t.Fatal("allowed asset denied")
			}
		})
	}
	if observed != 7 {
		t.Fatal("original trust case drift", observed)
	}
}
