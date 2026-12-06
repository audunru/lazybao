// Package seed holds the fixed data of the integration tests: the address, the tokens, the seed
// secrets and the search terms of the leak scan. It has no build tag, so that the leak scan can
// import it. None of these values is a real secret.
package seed

import (
	"fmt"
	"sort"
)

// The test server and its tokens. The values are fixed, so the leak scan knows them before the
// run.
const (
	AddrEnv      = "LAZYBAO_IT_ADDR"
	DefaultAddr  = "http://127.0.0.1:18200"
	RootToken    = "lazybao-it-root-795987686fbc"   //nolint:gosec // G101: a fixed token for a throw-away dev server.
	NarrowToken  = "lazybao-it-narrow-b75a3d34e710" //nolint:gosec // G101: a fixed token for a throw-away dev server.
	NarrowPolicy = "lazybao-it-narrow"
	Marker       = "lazybao-integration-output-captured"
	Mount        = "secret"
	Prefix       = "lazybao-test"
)

// PolicyHCL is the policy of the narrow token: create, read, update and list on one path only.
// No sys/mounts, no patch, no delete.
const PolicyHCL = `path "secret/data/lazybao-test/app/*" {
  capabilities = ["create", "read", "update"]
}
path "secret/metadata/lazybao-test/app/*" {
  capabilities = ["list", "read"]
}
`

// Secret is one KV v2 secret. Path is relative to Mount, e.g. "lazybao-test/app/db".
// Versions[0] is version 1.
type Secret struct {
	Path     string
	Versions []map[string]any
}

// Secrets returns the seed secrets.
func Secrets() []Secret {
	return []Secret{
		{Path: Prefix + "/app/db", Versions: []map[string]any{{ //nolint:gosec // G101: test data, not a credential.
			"username": "lazybao-it-dbuser-a8bc7b41556c",
			"password": "lazybao-it-dbpass-d18605649d36",
		}}},
		{Path: Prefix + "/app/api/keys", Versions: []map[string]any{{
			"primary": "lazybao-it-apikey-fb9ef6380229",
		}}},
		{Path: Prefix + "/app/api/v2/token", Versions: []map[string]any{{ //nolint:gosec // G101: test data, not a credential.
			"token": "lazybao-it-apitoken-96f640813e44",
		}}},
		{Path: Prefix + "/app/versioned", Versions: []map[string]any{
			{"value": "lazybao-it-version1-5fa326aea67e"},
			{"value": "lazybao-it-version2-aed1f06bcff4"},
			{"value": "lazybao-it-version3-d766c51e08da"},
		}},
		{Path: Prefix + "/app/types", Versions: []map[string]any{{
			"string":  "lazybao-it-string-82841ea4943f",
			"number":  314159.265358,
			"boolean": true,
			"null":    nil,
			"array":   []any{"lazybao-it-array0-5a6e4ede5800", "lazybao-it-array1-896d3cbc07c4"},
			"object":  map[string]any{"nested": "lazybao-it-object-f3f53a9d8bb9"},
			"multiline": "lazybao-it-line1-7fd170ebe354\n" +
				"lazybao-it-line2-bb3e89dbd6c1\n" +
				"lazybao-it-line3-c92ded848426",
		}}},
		{Path: Prefix + "/other/config", Versions: []map[string]any{{
			"setting": "lazybao-it-other-b881116addeb",
		}}},
	}
}

// EditValues returns the fixed strings that the write tests type. All are in Needles().
func EditValues() []string {
	return []string{
		"lazybao-it-edit1-3c9e61b7a2d4",
		"lazybao-it-edit2-8f04d5e1b6a7",
		"lazybao-it-edit3-a17b92c3e058",
		"lazybao-it-edit4-5d6e8f20c19b",
	}
}

// Needle is a search term of the leak scan. Name is safe to print; Value is not.
type Needle struct {
	Name  string
	Value string
}

// Needles returns the search terms of the leak scan: both tokens, the edit values, and each string of 8 characters
// or more and each number in the seed secrets. true, false, null and short strings are not search
// terms: they occur in all output.
func Needles() []Needle {
	needles := []Needle{
		{Name: "root token", Value: RootToken},
		{Name: "narrow token", Value: NarrowToken},
	}
	for i, v := range EditValues() {
		needles = append(needles, Needle{Name: fmt.Sprintf("edit value %d", i+1), Value: v})
	}
	for _, s := range Secrets() {
		for i, version := range s.Versions {
			keys := make([]string, 0, len(version))
			for k := range version {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				name := fmt.Sprintf("%s v%d %s", s.Path, i+1, k)
				needles = appendNeedles(needles, name, version[k])
			}
		}
	}
	return needles
}

func appendNeedles(needles []Needle, name string, v any) []Needle {
	switch x := v.(type) {
	case string:
		if len(x) >= 8 {
			needles = append(needles, Needle{Name: name, Value: x})
		}
	case float64:
		needles = append(needles, Needle{Name: name, Value: fmt.Sprint(x)})
	case []any:
		for i, e := range x {
			needles = appendNeedles(needles, fmt.Sprintf("%s[%d]", name, i), e)
		}
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			needles = appendNeedles(needles, name+"."+k, x[k])
		}
	}
	return needles
}
