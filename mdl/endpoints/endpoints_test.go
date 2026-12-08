// SPDX-License-Identifier: Apache-2.0

package endpoints

import "testing"

func TestHostClass(t *testing.T) {
	for loc, want := range map[string]string{
		"http://localhost:8080/":          "localhost",
		"https://127.0.0.1/x":             "localhost",
		"http://192.168.1.4":              "private",
		"https://api-test.example.org":    "test",
		"https://staging.partner.com/api": "test",
		"https://acc.shop.nl":             "test",
		"https://api.partner.com/v1":      "external",
		"https://contest.partner.com":     "external", // "test" inside a word is not a test host
		"{1}":                             "",
		"":                                "",
	} {
		if got := HostClass(loc); got != want {
			t.Errorf("HostClass(%q) = %q, want %q", loc, got, want)
		}
	}
}

func TestClassify(t *testing.T) {
	for _, tc := range []struct {
		name     string
		template string
		params   []string
		want     Endpoint
	}{
		{"literal URL", "https://api.partner.com/v1/orders", nil,
			Endpoint{Value: "https://api.partner.com/v1/orders", Fixed: true, Host: External}},
		{"literal URL with a path parameter", "http://localhost:8080/orders/{1}", []string{"$Order/Id"},
			Endpoint{Value: "http://localhost:8080/orders/{1}", Fixed: true, Host: Localhost}},
		{"constant", "{1}", []string{"@Sales.ApiBaseUrl + '/orders'"},
			Endpoint{Value: "@Sales.ApiBaseUrl + '/orders'", Constant: "Sales.ApiBaseUrl"}},
		{"literal in the placeholder", "{1}", []string{"'https://staging.partner.com/api'"},
			Endpoint{Value: "'https://staging.partner.com/api'", Fixed: true, Host: Test}},
		{"variable in the placeholder", "{1}", []string{"$Url"},
			Endpoint{Value: "$Url"}},
		{"relative path", "/orders", nil, Endpoint{Value: "/orders"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Classify(tc.template, tc.params); got != tc.want {
				t.Errorf("Classify(%q, %q) = %+v, want %+v", tc.template, tc.params, got, tc.want)
			}
		})
	}
}

func TestClassifyBaseURL(t *testing.T) {
	if got := ClassifyBaseURL("https://api.partner.com", ""); !got.Fixed || got.Host != External {
		t.Errorf("literal base URL: %+v", got)
	}
	if got := ClassifyBaseURL("https://api.partner.com", "Sales.ApiBaseUrl"); got.Fixed || got.Constant != "Sales.ApiBaseUrl" {
		t.Errorf("constant base URL: %+v", got)
	}
}
