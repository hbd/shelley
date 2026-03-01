#!/usr/bin/env zsh
# test/test_wrapper.zsh — Integration tests for the jk shell wrapper.
#
# Creates a mock jk binary that writes a predetermined command to the temp
# file, then exercises the real wrapper function and checks behavior.
#
# Usage: make test-wrapper   (or: zsh test/test_wrapper.zsh)

emulate -L zsh
set -uo pipefail

typeset -i PASS=0 FAIL=0

# Find project root
PROJECT_ROOT="${0:a:h:h}"
[[ -f "$PROJECT_ROOT/go.mod" ]] || PROJECT_ROOT="$PWD"
[[ -f "$PROJECT_ROOT/go.mod" ]] || { print "FAIL: can't find go.mod"; exit 1 }

TEST_DIR="$PROJECT_ROOT/.testrun"
RESULTS="$PROJECT_ROOT/.testrun/results.txt"
mkdir -p "$TEST_DIR"
: > "$RESULTS"  # truncate results file

# Use test dir as TMPDIR so shelley temp files land somewhere predictable
export TMPDIR="$TEST_DIR"

ERRFILE="$HOME/.config/shelley/last_error.json"
OUTPUT="$TEST_DIR/output"

log() { print "$1"; print "$1" >> "$RESULTS" }
pass() { ((PASS++)); log "  ✓ $1" }
fail() { ((FAIL++)); log "  ✗ $1 — $2" }

cleanup() {
  # Preserve results file, clean up the rest
  rm -f "$TEST_DIR/real-jk" "$TEST_DIR/jk" "$TEST_DIR/output" \
        "$TEST_DIR"/shelley-* "$TEST_DIR"/shelley-run-* "$TEST_DIR"/shelley-env-* "$ERRFILE"
}
trap cleanup EXIT

# ── Build ────────────────────────────────────────────────────────────────────
log "Building jk..."
(cd "$PROJECT_ROOT" && go build -o "$TEST_DIR/real-jk" ./cmd/jk) || { print "FAIL: build"; exit 1 }

# ── Mock binary ─────────────────────────────────────────────────────────────
# The mock replaces the TUI: it writes $SHELLEY_TEST_CMD to the temp file
# that the wrapper expects, then exits.  --init is forwarded to the real binary.
# Also records whether JK_WRAPPER was set (for env var test).
print '#!/usr/bin/env zsh
[[ "${1:-}" == "--init" ]] && exec "$SHELLEY_REAL_BIN" --init
[[ "${JK_WRAPPER:-}" == "1" ]] && print "JK_WRAPPER=1" > "${TMPDIR:-/tmp}/shelley-env-$$"
[[ -n "${SHELLEY_TEST_CMD:-}" ]] && print -r -- "$SHELLEY_TEST_CMD" > "${TMPDIR:-/tmp}/shelley-$PPID"
exit 0' > "$TEST_DIR/jk"
chmod +x "$TEST_DIR/jk"

export SHELLEY_REAL_BIN="$TEST_DIR/real-jk"
export PATH="$TEST_DIR:$PATH"

# Load the wrapper function from --init output
eval "$("$TEST_DIR/jk" --init)"

# ── Helpers ──────────────────────────────────────────────────────────────────
run_jk() {
  rm -f "$OUTPUT" "$ERRFILE"
  SHELLEY_TEST_CMD="$1" jk > "$OUTPUT" 2>&1
  return $?
}

# ── Tests ────────────────────────────────────────────────────────────────────
log "\nWrapper tests:\n"

# 1. Successful command — output appears
run_jk 'echo __shelley_ok__'
if grep -q '__shelley_ok__' "$OUTPUT"; then
  pass "successful command output appears"
else
  fail "successful command output appears" "$(cat "$OUTPUT" 2>/dev/null)"
fi

# 2. Command is displayed with $ prefix
run_jk 'echo display_check'
if grep -q '^\$ echo display_check' "$OUTPUT"; then
  pass "command echoed with \$ prefix"
else
  fail "command echoed with \$ prefix" "$(cat "$OUTPUT" 2>/dev/null)"
fi

# 3. No error file after successful command
run_jk 'true'
if [[ ! -f "$ERRFILE" ]]; then
  pass "no error file after success"
else
  fail "no error file after success" "file exists: $(cat "$ERRFILE")"
fi

# 4. Failed command — error file written
run_jk 'false'
if [[ -f "$ERRFILE" ]]; then
  pass "error file written on failure"
else
  fail "error file written on failure" "file not found"
fi

# 5. Error file contains correct JSON
run_jk 'false'
if [[ -f "$ERRFILE" ]] && grep -q '"exit_code":1' "$ERRFILE" && grep -q '"command":"false"' "$ERRFILE"; then
  pass "error file has correct JSON"
else
  fail "error file has correct JSON" "$(cat "$ERRFILE" 2>/dev/null || echo 'missing')"
fi

# 6. Failed command — fix hint shown
run_jk 'false'
if grep -q 'jk --fix' "$OUTPUT"; then
  pass "fix hint shown on failure"
else
  fail "fix hint shown on failure" "$(cat "$OUTPUT" 2>/dev/null)"
fi

# 7. Backslash-semicolon preserved (find -exec)
run_jk 'find /tmp -maxdepth 0 -exec echo __find_ok__ \;'
if grep -q '__find_ok__' "$OUTPUT"; then
  pass "backslash-semicolon preserved in find -exec"
else
  fail "backslash-semicolon preserved in find -exec" "$(cat "$OUTPUT" 2>/dev/null)"
fi

# 8. No-op when no command generated
rm -f "$OUTPUT"
SHELLEY_TEST_CMD="" jk > "$OUTPUT" 2>&1
if [[ ! -s "$OUTPUT" ]]; then
  pass "no-op when no command generated"
else
  fail "no-op when no command generated" "got output: $(cat "$OUTPUT")"
fi

# 9. Multi-line command
run_jk $'echo line1\necho line2'
if grep -q 'line1' "$OUTPUT" && grep -q 'line2' "$OUTPUT"; then
  pass "multi-line command executes"
else
  fail "multi-line command executes" "$(cat "$OUTPUT" 2>/dev/null)"
fi

# 10. Command with special chars
run_jk 'echo "hello world" | grep world'
if grep -q 'world' "$OUTPUT"; then
  pass "pipes and quotes work"
else
  fail "pipes and quotes work" "$(cat "$OUTPUT" 2>/dev/null)"
fi

# 11. Wrapper sets JK_WRAPPER=1 for the binary
run_jk 'true'
# The mock writes a marker file when JK_WRAPPER=1 is received
local envfile
for f in "$TEST_DIR"/shelley-env-*; do
  [[ -f "$f" ]] && envfile="$f" && break
done
if [[ -n "${envfile:-}" ]] && grep -q 'JK_WRAPPER=1' "$envfile"; then
  pass "wrapper sets JK_WRAPPER=1"
else
  fail "wrapper sets JK_WRAPPER=1" "env marker not found"
fi
rm -f "$TEST_DIR"/shelley-env-*

# ── Summary ──────────────────────────────────────────────────────────────────
log "\n$PASS passed, $FAIL failed"
(( FAIL > 0 )) && exit 1
exit 0
