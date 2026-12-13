/*
Copyright 2026 OSS Container Tools

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package tracing

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestExchangeSpeaksRFC8693(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Errorf("identity sent in Authorization as well as the form")
		}
		for field, want := range map[string]string{
			"grant_type":         tokenExchangeGrant,
			"subject_token":      "forge-jwt",
			"subject_token_type": jwtTokenType,
			"audience":           telemetryAudience,
		} {
			if got := r.PostFormValue(field); got != want {
				t.Errorf("%s = %q, want %q", field, got, want)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"ingest-jwt","issued_token_type":"` + jwtTokenType +
			`","token_type":"Bearer","expires_in":3600,"tenant":"t_1"}`))
	}))
	defer srv.Close()

	token, err := exchange(t.Context(), srv.Client(), srv.URL, "forge-jwt")
	if err != nil {
		t.Fatal(err)
	}
	if token.AccessToken != "ingest-jwt" || token.ExpiresIn != 3600 || token.Tenant != "t_1" {
		t.Errorf("token = %+v", token)
	}
}

func TestExchangeRefusals(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		body   string
	}{
		"oauth error":     {http.StatusBadRequest, `{"error":"invalid_grant"}`},
		"no access token": {http.StatusOK, `{"token_type":"Bearer"}`},
		"not bearer":      {http.StatusOK, `{"access_token":"x","token_type":"N_A"}`},
		"legacy response": {http.StatusOK, `{"token":"x","expires_at":"2026-12-13T00:00:00Z"}`},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(tc.status)
			_, _ = w.Write([]byte(tc.body))
		}))
		_, err := exchange(t.Context(), srv.Client(), srv.URL, "forge-jwt")
		srv.Close()
		if err == nil {
			t.Errorf("%s: exchange accepted %s", name, tc.body)
		}
	}
}
