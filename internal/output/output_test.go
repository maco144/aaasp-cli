package output

import (
	"bytes"
	"io"
	"os"
	"testing"
)

func TestKVToAlignsValues(t *testing.T) {
	var buf bytes.Buffer
	KVTo(&buf, [][2]string{{"id", "run-1"}, {"status", "done"}, {"x", ""}})
	want := "  id      run-1\n  status  done\n  x       \n"
	if buf.String() != want {
		t.Errorf("got %q, want %q", buf.String(), want)
	}
}

func TestJSONMode(t *testing.T) {
	t.Cleanup(func() { SetJSON(false) })
	if IsJSON() {
		t.Fatal("JSON mode on by default")
	}
	SetJSON(true)
	if !IsJSON() {
		t.Fatal("SetJSON(true) did not stick")
	}
}

func TestJSONAndLineWriteToStdout(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = w
	t.Cleanup(func() { os.Stdout = stdout })
	JSON(map[string]any{"a": 1})
	Line("n=%d", 2)
	w.Close()
	got, _ := io.ReadAll(r)
	if want := "{\n  \"a\": 1\n}\nn=2\n"; string(got) != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
