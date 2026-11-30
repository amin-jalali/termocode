package dbclient

import (
	"context"
	"runtime"
	"testing"
)

// sqlite3 3.53 formats query results with its new QRF code, which hands
// back a step error without the "stepping, " tag. The shell then prints
// "Error near line N: ..." (no colon after "Error"), as the macOS CI runner
// with sqlite3 3.53.4 does for a write in a -readonly session. That line is
// sqlite's error, not a JSON result.
func TestSQLiteErrorNearLineIsAnError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake sqlite3 is a shell script")
	}
	script := `#!/bin/sh
if [ "$1" = "-version" ]; then echo '3.53.4 2026-07-24 bf7c7f30'; exit 0; fi
while IFS= read -r line; do
	case "$line" in
	.print\ __TC_END_*) printf '%s\n' "${line#*.print }" ;;
	INSERT*) echo 'Error near line 3: attempt to write a readonly database' >&2 ;;
	*) : ;;
	esac
done
`
	bin := writeFakeSQLite(t, script)
	old := lookupSQLite
	lookupSQLite = func() (string, error) { return bin, nil }
	t.Cleanup(func() { lookupSQLite = old })
	s, err := NewSQLiteSession(context.Background(), Conn{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r := s.Run(context.Background(), `INSERT INTO parent VALUES (3, 'three')`, RunOptions{})
	if r.Err == nil {
		t.Fatalf("sqlite's error line gave no error: %+v", r)
	}
	if got := r.Err.Error(); got != "Error: attempt to write a readonly database" {
		t.Fatalf("error = %q, want sqlite's own words without the line number", got)
	}
	if !isSQLiteError("Error near line 12: no such table: x") {
		t.Error(`"Error near line N:" is not seen as an error`)
	}
	if isSQLiteError(`Errors {"a":1}`) || isSQLiteError("Error") {
		t.Error("a line that only starts with Error is seen as an error")
	}
}
