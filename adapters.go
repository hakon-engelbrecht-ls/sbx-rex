package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// paths
// ---------------------------------------------------------------------------

// cleanPath collapses duplicate slashes and single dots and drops a trailing
// slash, so two spellings of one path compare equal. It keeps ".." lexical.
func cleanPath(p string) string {
	if p == "" {
		return p
	}
	absolute := strings.HasPrefix(p, "/")
	parts := strings.Split(p, "/")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if part == "" || part == "." {
			continue
		}
		out = append(out, part)
	}
	joined := strings.Join(out, "/")
	if absolute {
		return "/" + joined
	}
	if joined == "" {
		return "."
	}
	return joined
}

func parentPath(p string) string { return filepath.Dir(p) }

func baseName(p string) string {
	trimmed := strings.TrimRight(p, "/")
	if trimmed == "" {
		return "/"
	}
	return filepath.Base(trimmed)
}

func expandUser(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return p
		}
		if p == "~" {
			return home
		}
		return filepath.Join(home, p[2:])
	}
	return p
}

// resolvePath mirrors Path.expanduser().resolve(): absolute, symlinks resolved
// as far as the path exists, the remainder normalised lexically.
func resolvePath(p string) string {
	p = expandUser(p)
	abs, err := filepath.Abs(p)
	if err != nil {
		return cleanPath(p)
	}
	rest := []string{}
	cur := abs
	for {
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(append([]string{resolved}, rest...)...)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return cleanPath(abs)
		}
		rest = append([]string{filepath.Base(cur)}, rest...)
		cur = parent
	}
}

func isExecutable(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}
	return info.Mode()&0o111 != 0
}

// findSbx returns the absolute path to sbx, for callers whose PATH lacks Homebrew.
//
// The Rex server runs with the app's environment, not a login shell's, so
// `sbx` is not on PATH there. SBX_BIN wins when set.
func findSbx() string {
	if override := os.Getenv("SBX_BIN"); override != "" {
		return override
	}
	if found, err := exec.LookPath("sbx"); err == nil {
		return found
	}
	for _, candidate := range []string{"/opt/homebrew/bin/sbx", "/usr/local/bin/sbx", "/usr/bin/sbx"} {
		if isExecutable(candidate) {
			return candidate
		}
	}
	return "sbx"
}

var resolvedSbx = findSbx()

func sbxBin() string { return resolvedSbx }

func defaultConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "~"
	}
	return filepath.Join(home, ".config", "sbx-rex", "config.toml")
}

// ---------------------------------------------------------------------------
// timestamps: datetime.fromisoformat / datetime.isoformat
// ---------------------------------------------------------------------------

var isoPattern = regexp.MustCompile(
	`^(\d{4})-(\d{2})-(\d{2})` +
		`(?:[T ](\d{2}):(\d{2})(?::(\d{2})(?:[.,](\d{1,9}))?)?)?` +
		`(Z|[+-]\d{2}:?\d{2}(?::?\d{2}(?:[.,]\d{1,6})?)?)?$`)

func parseTimestamp(raw string) (time.Time, error) {
	m := isoPattern.FindStringSubmatch(strings.TrimSpace(raw))
	if m == nil {
		return time.Time{}, fmt.Errorf("invalid isoformat string: %s", valueRepr(raw))
	}
	atoi := func(s string, def int) int {
		if s == "" {
			return def
		}
		n, err := strconv.Atoi(s)
		if err != nil {
			return def
		}
		return n
	}
	year, month, day := atoi(m[1], 0), atoi(m[2], 1), atoi(m[3], 1)
	hour, minute, second := atoi(m[4], 0), atoi(m[5], 0), atoi(m[6], 0)
	micro := 0
	if m[7] != "" {
		nanos, _ := strconv.Atoi(m[7] + strings.Repeat("0", 9-len(m[7])))
		micro = nanos / 1000
	}
	offset := 0
	if tz := m[8]; tz != "" && tz != "Z" {
		sign := 1
		if tz[0] == '-' {
			sign = -1
		}
		body := strings.ReplaceAll(tz[1:], ":", "")
		parts := []int{0, 0, 0}
		for i := 0; i < 3 && i*2+2 <= len(body); i++ {
			parts[i], _ = strconv.Atoi(body[i*2 : i*2+2])
		}
		offset = sign * (parts[0]*3600 + parts[1]*60 + parts[2])
	}
	return time.Date(year, time.Month(month), day, hour, minute, second, micro*1000,
		time.FixedZone("", offset)), nil
}

func formatTimestamp(t time.Time) string {
	_, offset := t.Zone()
	out := t.Format("2006-01-02T15:04:05")
	if micro := t.Nanosecond() / 1000; micro != 0 {
		out += fmt.Sprintf(".%06d", micro)
	}
	if offset == 0 {
		return out + "+00:00"
	}
	sign := "+"
	if offset < 0 {
		sign = "-"
		offset = -offset
	}
	out += fmt.Sprintf("%s%02d:%02d", sign, offset/3600, (offset/60)%60)
	if offset%60 != 0 {
		out += fmt.Sprintf(":%02d", offset%60)
	}
	return out
}

// valueRepr quotes a value for an error message: strings in double quotes,
// anything else bare. sbx only emits scalars and lists of scalars.
func valueRepr(v any) string {
	switch t := v.(type) {
	case string:
		return pyStrRepr(t)
	case nil:
		return "None"
	case bool:
		if t {
			return "True"
		}
		return "False"
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'g', -1, 64)
	}
	return fmt.Sprintf("%v", v)
}

func pyStrRepr(s string) string {
	var b strings.Builder
	b.WriteByte('\'')
	for _, r := range s {
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '\'':
			b.WriteString(`\'`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('\'')
	return b.String()
}

// ---------------------------------------------------------------------------
// sbx output -> Sandbox
// ---------------------------------------------------------------------------

var REQUIRED_KEYS = []string{"name", "id", "agent", "status", "last_used_at"}

// parseSandboxes turns `sbx ls --format json` into Sandbox values. Validate,
// then forget the wire.
//
// Contract: top level is a list of objects; each has name, id, agent, status
// and last_used_at; workspaces, when present, are absolute host paths.
// Unknown keys are ignored on purpose. Any violation raises SbxOutputError
// naming the offending sandbox.
func parseSandboxes(raw string) ([]*Sandbox, error) {
	var data any
	decoder := json.NewDecoder(strings.NewReader(raw))
	if err := decoder.Decode(&data); err != nil {
		return nil, &SbxOutputError{Msg: "sbx ls --format json: not JSON: " + jsonDecodeDetail(raw, err)}
	}
	if pos, ok := trailingStart(raw, decoder.InputOffset()); ok {
		return nil, &SbxOutputError{Msg: "sbx ls --format json: not JSON: " +
			jsonSyntaxMessage("Extra data", raw, pos)}
	}
	items, ok := data.([]any)
	if !ok {
		return nil, &SbxOutputError{Msg: "sbx ls --format json: top level is not a list"}
	}

	sandboxes := make([]*Sandbox, 0, len(items))
	for index, item := range items {
		obj, ok := item.(map[string]any)
		if !ok {
			return nil, &SbxOutputError{Msg: fmt.Sprintf("sbx ls item #%d: not an object", index)}
		}
		name, hasName := obj["name"].(string)
		label := fmt.Sprintf("item #%d", index)
		if hasName && name != "" {
			label = name
		}
		missing := []string{}
		for _, key := range REQUIRED_KEYS {
			if _, ok := obj[key]; !ok {
				missing = append(missing, key)
			}
		}
		if len(missing) > 0 {
			return nil, &SbxOutputError{Msg: fmt.Sprintf(
				"sandbox %s: missing key(s) %s", label, strings.Join(missing, ", "))}
		}
		if !hasName || name == "" {
			return nil, &SbxOutputError{Msg: fmt.Sprintf(
				"sandbox %s: name is not a non-empty string", label)}
		}
		for _, key := range []string{"id", "agent"} {
			if _, ok := obj[key].(string); !ok {
				return nil, &SbxOutputError{Msg: fmt.Sprintf("sandbox %s: %s is not a string", label, key)}
			}
		}
		status, ok := obj["status"].(string)
		if !ok || (status != string(StatusRunning) && status != string(StatusStopped)) {
			return nil, &SbxOutputError{Msg: fmt.Sprintf(
				"sandbox %s: unknown status %s", label, valueRepr(obj["status"]))}
		}
		lastUsedRaw, ok := obj["last_used_at"].(string)
		if !ok {
			return nil, &SbxOutputError{Msg: fmt.Sprintf(
				"sandbox %s: last_used_at is not ISO 8601: %s", label, valueRepr(obj["last_used_at"]))}
		}
		lastUsed, err := parseTimestamp(lastUsedRaw)
		if err != nil {
			return nil, &SbxOutputError{Msg: fmt.Sprintf(
				"sandbox %s: last_used_at is not ISO 8601: %s", label, valueRepr(lastUsedRaw))}
		}
		workspaces, err := pathList(obj["workspaces"], label, "workspaces")
		if err != nil {
			return nil, err
		}
		mounts := []string{}
		if rawMounts, present := obj["mounts"]; present && rawMounts != nil {
			list, ok := rawMounts.([]any)
			if !ok {
				return nil, &SbxOutputError{Msg: fmt.Sprintf(
					"sandbox %s: mounts is not a list of strings", label)}
			}
			for _, entry := range list {
				text, ok := entry.(string)
				if !ok {
					return nil, &SbxOutputError{Msg: fmt.Sprintf(
						"sandbox %s: mounts is not a list of strings", label)}
				}
				mounts = append(mounts, text)
			}
		}
		sandboxes = append(sandboxes, &Sandbox{
			Name:                name,
			SandboxID:           obj["id"].(string),
			Agent:               obj["agent"].(string),
			Status:              Status(status),
			Workspaces:          workspaces,
			LastUsedAt:          lastUsed,
			EffectiveWorkingDir: optionalPath(obj["effective_working_dir"]),
			Mounts:              mounts,
		})
	}
	return sandboxes, nil
}

// jsonDecodeDetail turns a Go decode failure into a message with a line,
// column, and character offset, which is what a person needs to find the
// offending byte in `sbx ls --format json` output.
func jsonDecodeDetail(raw string, err error) string {
	if errors.Is(err, io.EOF) {
		return jsonSyntaxMessage("Expecting value", raw, len(raw))
	}
	text := err.Error()
	if errors.Is(err, io.ErrUnexpectedEOF) || strings.Contains(text, "unexpected EOF") {
		if start, open := unterminatedStringStart(raw); open {
			return jsonSyntaxMessage("Unterminated string starting at", raw, start)
		}
		if start, ok := partialLiteralStart(raw); ok {
			return jsonSyntaxMessage("Expecting value", raw, start)
		}
		return jsonSyntaxMessage("Expecting ',' delimiter", raw, len(raw))
	}
	var syntax *json.SyntaxError
	if errors.As(err, &syntax) {
		pos := int(syntax.Offset) - 1
		switch {
		case strings.Contains(text, "in literal"):
			return jsonSyntaxMessage("Expecting value", raw, tokenStart(raw, pos))
		case strings.Contains(text, "looking for beginning of value"):
			return jsonSyntaxMessage("Expecting value", raw, pos)
		case strings.Contains(text, "after object key:value pair"),
			strings.Contains(text, "after array element"):
			return jsonSyntaxMessage("Expecting ',' delimiter", raw, pos)
		case strings.Contains(text, "after object key"):
			return jsonSyntaxMessage("Expecting ':' delimiter", raw, pos)
		case strings.Contains(text, "in string literal"):
			return jsonSyntaxMessage("Invalid control character at", raw, pos)
		case strings.Contains(text, "in string escape code"):
			return jsonSyntaxMessage("Invalid \\escape", raw, pos)
		case strings.Contains(text, "in \\u hexadecimal"):
			return jsonSyntaxMessage("Invalid \\uXXXX escape", raw, pos)
		}
		return jsonSyntaxMessage("Expecting value", raw, pos)
	}
	if start, open := unterminatedStringStart(raw); open {
		return jsonSyntaxMessage("Unterminated string starting at", raw, start)
	}
	if start, ok := partialLiteralStart(raw); ok {
		return jsonSyntaxMessage("Expecting value", raw, start)
	}
	return jsonSyntaxMessage("Expecting ',' delimiter", raw, len(raw))
}

func tokenStart(raw string, pos int) int {
	if pos > len(raw) {
		pos = len(raw)
	}
	for pos > 0 && isTokenByte(raw[pos-1]) {
		pos--
	}
	return pos
}

func isTokenByte(c byte) bool {
	switch {
	case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		return true
	case c == '+', c == '-', c == '.':
		return true
	}
	return false
}

func unterminatedStringStart(raw string) (int, bool) {
	inString, escaped, start := false, false, 0
	for i := 0; i < len(raw); i++ {
		switch {
		case inString && escaped:
			escaped = false
		case inString && raw[i] == '\\':
			escaped = true
		case inString && raw[i] == '"':
			inString = false
		case inString:
		case raw[i] == '"':
			inString, start = true, i
		}
	}
	return start, inString
}

var completeNumber = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?$`)

func partialLiteralStart(raw string) (int, bool) {
	start := len(raw)
	for start > 0 && !strings.ContainsRune(" \t\r\n,:[{", rune(raw[start-1])) {
		start--
	}
	token := raw[start:]
	if token == "" || completeNumber.MatchString(token) {
		return 0, false
	}
	return start, true
}

func jsonSyntaxMessage(kind, raw string, pos int) string {
	if pos < 0 {
		pos = 0
	}
	if pos > len(raw) {
		pos = len(raw)
	}
	line, column := 1, 1
	for i := 0; i < pos && i < len(raw); i++ {
		if raw[i] == '\n' {
			line++
			column = 1
		} else {
			column++
		}
	}
	return fmt.Sprintf("%s: line %d column %d (char %d)", kind, line, column, pos)
}

func trailingStart(raw string, offset int64) (int, bool) {
	pos := int(offset)
	if pos < 0 {
		pos = 0
	}
	for pos < len(raw) && strings.ContainsRune(" \t\r\n", rune(raw[pos])) {
		pos++
	}
	if pos >= len(raw) {
		return 0, false
	}
	return pos, true
}

func pathList(value any, label, key string) ([]string, error) {
	paths := []string{}
	if value == nil {
		return paths, nil
	}
	list, ok := value.([]any)
	if !ok {
		return nil, &SbxOutputError{Msg: fmt.Sprintf("sandbox %s: %s is not a list", label, key)}
	}
	for _, entry := range list {
		text, ok := entry.(string)
		if !ok {
			return nil, &SbxOutputError{Msg: fmt.Sprintf(
				"sandbox %s: %s entry is not a string", label, key)}
		}
		if !strings.HasPrefix(text, "/") {
			return nil, &SbxOutputError{Msg: fmt.Sprintf(
				"sandbox %s: %s entry is not absolute: %s", label, key, text)}
		}
		paths = append(paths, cleanPath(text))
	}
	return paths, nil
}

func optionalPath(value any) *string {
	text, ok := value.(string)
	if !ok || text == "" {
		return nil
	}
	cleaned := cleanPath(text)
	return &cleaned
}

// ---------------------------------------------------------------------------
// config
// ---------------------------------------------------------------------------

var CONFIG_KEYS = []string{"attach", "default_kit", "name_prefix", "rex_host"}

var PREFIX_RE = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*-?$`)

// loadConfig reads ~/.config/sbx-rex/config.toml if present, else the defaults.
//
// Contract: a missing file is defaults, not an error; an unknown key, a wrong
// type or a bad enum value is ConfigError (exit 2), because a typo that
// silently does nothing is the worse failure.
func loadConfig(path string) (*Config, error) {
	target := defaultConfigPath()
	if path != "" {
		target = expandUser(path)
	}
	if _, err := os.Stat(target); err != nil {
		return defaultConfig(), nil
	}
	body, err := os.ReadFile(target)
	if err != nil {
		return nil, &ConfigError{Msg: fmt.Sprintf("%s: %v", target, err)}
	}
	data, err := parseToml(string(body))
	if err != nil {
		return nil, &ConfigError{Msg: fmt.Sprintf("%s: %v", target, err)}
	}

	unknown := []string{}
	for key := range data {
		if key != "default_kit" && key != "attach" && key != "name_prefix" && key != "rex_host" {
			unknown = append(unknown, key)
		}
	}
	if len(unknown) > 0 {
		sortStrings(unknown)
		return nil, &ConfigError{Msg: fmt.Sprintf(
			"%s: unknown key(s): %s; allowed: %s",
			target, strings.Join(unknown, ", "), strings.Join(CONFIG_KEYS, ", "))}
	}

	kit := DEFAULT_KIT
	if value, ok := data["default_kit"]; ok {
		if !value.isString || value.text == "" {
			return nil, &ConfigError{Msg: fmt.Sprintf("%s: default_kit must be a non-empty string", target)}
		}
		kit = value.text
	}

	attach := AttachAuto
	if value, ok := data["attach"]; ok {
		if !value.isString || !isAttach(value.text) {
			candidate := value.repr
			if value.isString {
				candidate = pyStrRepr(value.text)
			}
			return nil, &ConfigError{Msg: fmt.Sprintf(
				"%s: attach must be one of auto, block, here, none; got %s", target, candidate)}
		}
		attach = Attach(value.text)
	}

	prefix := ""
	if value, ok := data["name_prefix"]; ok {
		if !value.isString {
			return nil, &ConfigError{Msg: fmt.Sprintf("%s: name_prefix must be a string", target)}
		}
		prefix = value.text
	}
	if prefix != "" && !PREFIX_RE.MatchString(prefix) {
		return nil, &ConfigError{Msg: fmt.Sprintf(
			"%s: name_prefix must be lowercase alnum with '-' separators; got %s",
			target, pyStrRepr(prefix))}
	}

	rexHost := false
	if value, ok := data["rex_host"]; ok {
		if !value.isBool {
			return nil, &ConfigError{Msg: fmt.Sprintf(
				"%s: rex_host must be true or false; got %s", target, value.repr)}
		}
		rexHost = value.boolVal
	}

	return &Config{DefaultKit: kit, Attach: attach, NamePrefix: prefix, RexHost: rexHost}, nil
}

func isAttach(value string) bool {
	switch Attach(value) {
	case AttachAuto, AttachBlock, AttachHere, AttachNone:
		return true
	}
	return false
}

type tomlValue struct {
	text     string
	isString bool
	isBool   bool
	boolVal  bool
	repr     string
}

// parseToml reads exactly the shape sbx-rex uses: `key = "value"` lines,
// comments, blank lines, whitespace around `=` and quotes.
func parseToml(body string) (map[string]tomlValue, error) {
	data := map[string]tomlValue{}
	inTable := false
	for index, line := range strings.Split(body, "\n") {
		lead := len(line) - len(strings.TrimLeft(line, " \t"))
		stripped := strings.TrimSpace(stripTomlComment(line))
		if stripped == "" {
			continue
		}
		if strings.HasPrefix(stripped, "[") {
			name := strings.TrimSpace(strings.Trim(stripped, "[]"))
			name = strings.TrimSpace(strings.SplitN(name, ".", 2)[0])
			data[strings.Trim(name, `"'`)] = tomlValue{repr: "{}"}
			inTable = true
			continue
		}
		if inTable {
			continue
		}
		key, raw, ok := strings.Cut(stripped, "=")
		if !ok {
			column := 0
			for column < len(stripped) && !strings.ContainsRune(" \t", rune(stripped[column])) {
				column++
			}
			for column < len(stripped) && strings.ContainsRune(" \t", rune(stripped[column])) {
				column++
			}
			return nil, fmt.Errorf(
				"Expected '=' after a key in a key/value pair (at line %d, column %d)",
				index+1, lead+column+1)
		}
		valueOffset := len(key) + 1
		for valueOffset < len(stripped) && strings.ContainsRune(" \t", rune(stripped[valueOffset])) {
			valueOffset++
		}
		valueColumn := lead + valueOffset + 1
		key = strings.TrimSpace(key)
		key = strings.Trim(key, `"'`)
		if key == "" {
			return nil, fmt.Errorf("Empty key (at line %d, column %d)", index+1, lead+1)
		}
		raw = strings.TrimSpace(raw)
		quoted := raw != "" && (raw[0] == '"' || raw[0] == '\'')
		collection := raw != "" && (raw[0] == '[' || raw[0] == '{')
		if raw == "" || (!quoted && !collection && !isBareValue(raw)) {
			return nil, fmt.Errorf("Invalid value (at line %d, column %d)", index+1, valueColumn)
		}
		value, err := parseTomlValue(raw)
		if err != nil {
			return nil, fmt.Errorf("%v (at line %d, column %d)", err, index+1, valueColumn)
		}
		data[key] = value
	}
	return data, nil
}

var bareValue = regexp.MustCompile(`^(true|false|[+-]?(inf|nan|[0-9](_?[0-9])*(\.[0-9](_?[0-9])*)?([eE][+-]?[0-9](_?[0-9])*)?)|[0-9][0-9TZ:.+\- ]*)$`)

func isBareValue(raw string) bool {
	return bareValue.MatchString(raw)
}

func stripTomlComment(line string) string {
	var quote rune
	for index, r := range line {
		switch {
		case quote != 0:
			if r == quote && (quote != '"' || !escapedAt(line, index)) {
				quote = 0
			}
		case r == '"' || r == '\'':
			quote = r
		case r == '#':
			return line[:index]
		}
	}
	return line
}

func escapedAt(line string, index int) bool {
	backslashes := 0
	for i := index - 1; i >= 0 && line[i] == '\\'; i-- {
		backslashes++
	}
	return backslashes%2 == 1
}

func parseTomlValue(raw string) (tomlValue, error) {
	if raw == "" {
		return tomlValue{}, fmt.Errorf("expected a value")
	}
	switch raw[0] {
	case '"', '\'':
		if len(raw) < 2 || raw[len(raw)-1] != raw[0] {
			return tomlValue{}, fmt.Errorf("unterminated string")
		}
		inner := raw[1 : len(raw)-1]
		if raw[0] == '\'' {
			return tomlValue{text: inner, isString: true, repr: pyStrRepr(inner)}, nil
		}
		text, err := unescapeToml(inner)
		if err != nil {
			return tomlValue{}, err
		}
		return tomlValue{text: text, isString: true, repr: pyStrRepr(text)}, nil
	}
	if raw == "true" || raw == "false" {
		value := raw == "true"
		repr := "False"
		if value {
			repr = "True"
		}
		return tomlValue{isBool: true, boolVal: value, repr: repr}, nil
	}
	return tomlValue{repr: raw}, nil
}

func unescapeToml(s string) (string, error) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' {
			b.WriteByte(s[i])
			continue
		}
		i++
		if i >= len(s) {
			return "", fmt.Errorf("unterminated escape")
		}
		switch s[i] {
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case 'r':
			b.WriteByte('\r')
		case '"':
			b.WriteByte('"')
		case '\\':
			b.WriteByte('\\')
		case 'u', 'U':
			width := 4
			if s[i] == 'U' {
				width = 8
			}
			if i+width >= len(s) {
				return "", fmt.Errorf("invalid escape")
			}
			code, err := strconv.ParseUint(s[i+1:i+1+width], 16, 32)
			if err != nil {
				return "", fmt.Errorf("invalid escape")
			}
			b.WriteRune(rune(code))
			i += width
		default:
			return "", fmt.Errorf("invalid escape")
		}
	}
	return b.String(), nil
}

func sortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}

// ---------------------------------------------------------------------------
// checkout
// ---------------------------------------------------------------------------

// loadCheckout resolves `start` and walks up for `.git` (a directory OR a file).
//
// Contract: the walk stops at $HOME and at the filesystem root without
// complaint; no `.git` below them means the checkout is the start directory.
func loadCheckout(start string) *Checkout {
	cwd := resolvePath(start)
	root := cwd
	home, _ := os.UserHomeDir()
	for candidate := cwd; ; {
		if isWorktree(candidate) {
			root = candidate
			break
		}
		parent := filepath.Dir(candidate)
		if (home != "" && candidate == home) || candidate == parent {
			break
		}
		candidate = parent
	}
	return &Checkout{Root: root, Cwd: cwd}
}

// isWorktree: true if `path` itself is a git work tree root (`.git` dir or file).
func isWorktree(path string) bool {
	_, err := os.Stat(filepath.Join(path, ".git"))
	return err == nil
}

// childWorktrees lists the immediate child directories of `root` that are git
// work tree roots.
func childWorktrees(root string) []string {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	children := []string{}
	for _, entry := range entries {
		path := filepath.Join(root, entry.Name())
		info, err := os.Stat(path)
		if err != nil || !info.IsDir() {
			continue
		}
		if isWorktree(path) {
			children = append(children, path)
		}
	}
	return children
}

// ---------------------------------------------------------------------------
// adapters: the only impure code, each a thin argv builder
// ---------------------------------------------------------------------------

// Runner: (argv, capture) -> (exit status, stdout, failure); stderr always
// reaches the user (I6).
type Runner func(argv []string, capture bool) (int, string, error)

type Sbx struct {
	run Runner
}

// List returns parsed sandboxes from `sbx ls --format json`. One call per invocation.
func (s Sbx) List() ([]*Sandbox, error) {
	status, out, err := s.run([]string{sbxBin(), "ls", "--format", "json"}, true)
	if err != nil {
		return nil, err
	}
	if status != 0 {
		return nil, &SbxFailed{Msg: "sbx ls failed; retry: sbx ls --format json"}
	}
	return parseSandboxes(out)
}

// Create runs `sbx create --name NAME KIT WORKSPACE`, stderr streaming.
//
// Creation is not atomic: callers must re-resolve afterwards and treat a
// failure as a possible lost race rather than a bad name.
func (s Sbx) Create(name, kit, workspace string) error {
	status, _, err := s.run([]string{sbxBin(), "create", "--name", name, kit, workspace}, false)
	if err != nil {
		return err
	}
	if status != 0 {
		return &SbxFailed{Msg: fmt.Sprintf("sbx create exited %d for %s", status, name)}
	}
	return nil
}

func (s Sbx) Exec(name string, workdir *string, cmd []string, tty bool) (int, error) {
	argv := []string{sbxBin(), "exec"}
	if tty {
		argv = append(argv, "-it")
	}
	if workdir != nil {
		argv = append(argv, "-w", *workdir)
	}
	argv = append(argv, name)
	argv = append(argv, cmd...)
	status, _, err := s.run(argv, false)
	if err != nil {
		return 0, err
	}
	return status, nil
}

type Rex struct {
	run Runner
}

// Available: true if `rex` is on PATH or at $REX_BIN_DIR/rex and executable.
func (r Rex) Available() bool {
	if binDir := os.Getenv("REX_BIN_DIR"); binDir != "" {
		if isExecutable(filepath.Join(binDir, "rex")) {
			return true
		}
	}
	_, err := exec.LookPath("rex")
	return err == nil
}

// Block runs `rex run --split right --cwd CWD --label LABEL --keep-open -- ARGV`.
//
// --keep-open keeps the terminal readable when the session dies on startup;
// without it the block closes before the error can be read.
func (r Rex) Block(argv []string, cwd, label string) error {
	rexArgv := []string{"rex", "run", "--split", "right", "--cwd", cwd, "--label", label, "--keep-open", "--"}
	rexArgv = append(rexArgv, argv...)
	status, _, err := r.run(rexArgv, false)
	if err != nil {
		return err
	}
	if status != 0 {
		return &SbxFailed{Msg: fmt.Sprintf("rex run exited %d", status)}
	}
	return nil
}

// Hosts returns the Rex hosts visible from this machine, from home and local server.
func (r Rex) Hosts() ([]RexHostEntry, error) {
	argv := []string{"rex", "hosts", "list", "--json"}
	status, out, err := r.run(argv, true)
	if err != nil {
		return nil, err
	}
	if status != 0 {
		return nil, &SbxFailed{Msg: fmt.Sprintf(
			"rex hosts list failed; retry: %s", shlexJoin(argv))}
	}
	var payload struct {
		Hosts []struct {
			Host struct {
				Label     string   `json:"label"`
				Endpoints []string `json:"endpoints"`
			} `json:"host"`
		} `json:"hosts"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		return nil, &SbxFailed{Msg: fmt.Sprintf("rex hosts list --json: %v", err)}
	}
	hosts := make([]RexHostEntry, 0, len(payload.Hosts))
	for _, item := range payload.Hosts {
		hosts = append(hosts, RexHostEntry{
			Label:     item.Host.Label,
			Endpoints: item.Host.Endpoints,
		})
	}
	return hosts, nil
}

func (r Rex) AddHost(label, endpoint string) error {
	argv := []string{"rex", "hosts", "add", label, endpoint}
	status, _, err := r.run(argv, false)
	if err != nil {
		return err
	}
	if status != 0 {
		return &SbxFailed{Msg: fmt.Sprintf(
			"rex hosts add exited %d; retry: %s", status, shlexJoin(argv))}
	}
	return nil
}

func (r Rex) NewSession(host, label string, cwd *string) error {
	argv := []string{"rex", "-S", host, "new", label}
	if cwd != nil {
		argv = append(argv, "--cwd", *cwd)
	}
	status, _, err := r.run(argv, false)
	if err != nil {
		return err
	}
	if status != 0 {
		return &SbxFailed{Msg: fmt.Sprintf(
			"rex new exited %d; retry: %s", status, shlexJoin(argv))}
	}
	return nil
}

// rexEnvPresent: true when the process runs inside a Rex context (REX_BLOCK/REX_SERVER).
func rexEnvPresent() bool {
	return os.Getenv("REX_BLOCK") != "" || os.Getenv("REX_SERVER") != ""
}

// subprocessRunner runs argv with stderr inherited (or captured) and returns its status.
func subprocessRunner(argv []string, capture bool) (int, string, error) {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Stdin = os.Stdin
	cmd.Stderr = os.Stderr
	var out strings.Builder
	if capture {
		cmd.Stdout = &out
	} else {
		cmd.Stdout = os.Stdout
	}
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.ExitCode(), out.String(), nil
		}
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, exec.ErrNotFound) {
			return 0, "", &SbxFailed{Msg: fmt.Sprintf("%s: not found; retry: %s", argv[0], shlexJoin(argv))}
		}
		return 0, "", &SbxFailed{Msg: fmt.Sprintf("%s: %v", argv[0], err)}
	}
	return 0, out.String(), nil
}

var shellSafe = regexp.MustCompile(`^[a-zA-Z0-9_@%+=:,./-]+$`)

// shlexQuote quotes one word for a POSIX shell.
func shlexQuote(s string) string {
	if s != "" && shellSafe.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
}

// shlexJoin joins argv into a POSIX shell command line.
func shlexJoin(argv []string) string {
	quoted := make([]string, len(argv))
	for i, arg := range argv {
		quoted[i] = shlexQuote(arg)
	}
	return strings.Join(quoted, " ")
}
