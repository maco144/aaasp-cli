package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// The fields as GET /v1/skills and GET /v1/skills/:id send them.
const skillJSON = `{"id":"5f0c","slug":"triage","display_name":"Triage","description":"Sorts tickets","verified":true}`

func decode(t *testing.T, text string) map[string]any {
	t.Helper()
	var result map[string]any
	if err := json.Unmarshal([]byte(text), &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestSkillListShowsWhatTheAPISends(t *testing.T) {
	var out bytes.Buffer
	renderSkillList(&out, decode(t, `{"data":[`+skillJSON+`]}`))
	for _, want := range []string{"5f0c", "Triage", "Sorts tickets"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("%q is missing from:\n%s", want, out.String())
		}
	}
}

func TestSkillListWithoutSkills(t *testing.T) {
	var out bytes.Buffer
	renderSkillList(&out, decode(t, `{"data":[]}`))
	if out.String() != "No skills found.\n" {
		t.Errorf("got %q", out.String())
	}
}

func TestSkillShowReadsTheSkillUnderData(t *testing.T) {
	want := [][2]string{{"id", "5f0c"}, {"name", "Triage"}, {"description", "Sorts tickets"}}
	got := skillRows(decode(t, `{"data":`+skillJSON+`}`))
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("row %d: got %v, want %v", i, got[i], want[i])
		}
	}
}
