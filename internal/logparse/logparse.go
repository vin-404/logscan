// internal/logparse/logparse.go
package logparse

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

// LogLevel is the severity of a log line, in increasing order.
type LogLevel int

const (
    LevelDebug LogLevel = iota
    LevelInfo
    LevelWarn
    LevelError
    LevelFatal
)

func (l LogLevel) String() string {
    switch l {
    case LevelDebug: return "DEBUG"
    case LevelInfo:  return "INFO"
    case LevelWarn:  return "WARN"
    case LevelError: return "ERROR"
    case LevelFatal: return "FATAL"
    default:         return fmt.Sprintf("LogLevel(%d)", int(l))
    }
}

// IsBad reports whether this level indicates something went wrong
// (anything ERROR or worse).
func (l LogLevel) IsBad() bool {
    return l >= LevelError
}

// parseLogLevel converts a level string from the log file to a LogLevel.
// Returns an error for unknown levels (e.g. our sample.log contains a
// stray TRACE line — we treat that as malformed).
func parseLogLevel(s string) (LogLevel, error) {
    switch strings.TrimSpace(s) {
    case "DEBUG": return LevelDebug, nil
    case "INFO":  return LevelInfo, nil
    case "WARN":  return LevelWarn, nil
    case "ERROR": return LevelError, nil
    case "FATAL": return LevelFatal, nil
    default:       return 0, fmt.Errorf("unknown level: %q", s)
    }
}

// LogEntry is one parsed log line.
type LogEntry struct {
    Timestamp time.Time
    Level     LogLevel
    Service   string
    Message   string
    TraceID   *string
    User      *string
    DurationMs *int
}

// ParseLine parses a single log line into a LogEntry.
// The expected format is:
//   2025-11-15T03:00:00.000Z LEVEL  service.name         k=v k=v msg="..."
func ParseLine(line string) (LogEntry, error) {
    line = strings.TrimSpace(line)
    if line == "" {
        return LogEntry{}, fmt.Errorf("empty line")
    }

    // 1. Timestamp — the first 24 chars are ISO-8601 to millisecond precision.
    if len(line) < 24 {
        return LogEntry{}, fmt.Errorf("line too short for timestamp")
    }
    ts, err := time.Parse("2006-01-02T15:04:05.000Z", line[:24])
    if err != nil {
        return LogEntry{}, fmt.Errorf("bad timestamp: %w", err)
    }
    rest := strings.TrimSpace(line[24:])

    // 2. Level — next whitespace-delimited word.
    levelStr, rest, ok := splitFirstWord(rest)
    if !ok {
        return LogEntry{}, fmt.Errorf("missing level")
    }
    level, err := parseLogLevel(levelStr)
    if err != nil {
        return LogEntry{}, err
    }

    // 3. Service — next whitespace-delimited word.
    service, rest, ok := splitFirstWord(rest)
    if !ok {
        return LogEntry{}, fmt.Errorf("missing service")
    }

    // 4. Key=value pairs, with msg="..." possibly quoted.
    entry := LogEntry{
        Timestamp: ts,
        Level:     level,
        Service:   service,
    }
    fields := parseKVPairs(rest)
    entry.Message = fields["msg"]
    if v, ok := fields["trace_id"]; ok {
        entry.TraceID = &v
    }
    if v, ok := fields["user"]; ok {
        entry.User = &v
    }
    if v, ok := fields["duration_ms"]; ok {
        if n, err := parseInt(v); err == nil {
            entry.DurationMs = &n
        }
    }

    return entry, nil
}

// ParseFile reads a log file and returns the parsed entries plus the count
// of lines that failed to parse.
func ParseFile(path string) (entries []LogEntry, malformed int, err error) {
    f, err := os.Open(path)
    if err != nil {
        return nil, 0, err
    }
    defer f.Close()
    return parseReader(f)
}

func parseReader(r io.Reader) (entries []LogEntry, malformed int, err error) {
    scanner := bufio.NewScanner(r)
    scanner.Buffer(make([]byte, 1024*1024), 1024*1024)  // 1MB lines max
    for scanner.Scan() {
        e, perr := ParseLine(scanner.Text())
        if perr != nil {
            malformed++
            continue
        }
        entries = append(entries, e)
    }
    return entries, malformed, scanner.Err()
}

// splitFirstWord returns the first whitespace-delimited token from s,
// the remaining string after that token, and whether a token was found.
func splitFirstWord(s string) (word, rest string, ok bool) {
    s = strings.TrimLeft(s, " \t")
    if s == "" {
        return "", "", false
    }
    i := strings.IndexAny(s, " \t")
    if i < 0 {
        return s, "", true
    }
    return s[:i], s[i:], true
}

// parseKVPairs parses a space-separated key=value sequence, with values
// optionally quoted with double quotes (containing spaces). Returns a map.
// This is a tiny parser, not a full lexer — it handles what real Go logging
// libraries (zap, logrus) emit.
func parseKVPairs(s string) map[string]string {
    out := make(map[string]string)
    i := 0
    for i < len(s) {
        // Skip whitespace.
        for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
            i++
        }
        if i >= len(s) { break }

        // Read key up to '='.
        keyStart := i
        for i < len(s) && s[i] != '=' {
            i++
        }
        if i >= len(s) { break }
        key := s[keyStart:i]
        i++  // skip '='

        // Read value.
        var value string
        if i < len(s) && s[i] == '"' {
            // Quoted value — read until next unescaped quote.
            i++  // skip opening quote
            valStart := i
            for i < len(s) && s[i] != '"' {
                i++
            }
            value = s[valStart:i]
            if i < len(s) { i++ }  // skip closing quote
        } else {
            // Unquoted value — read until whitespace.
            valStart := i
            for i < len(s) && s[i] != ' ' && s[i] != '\t' {
                i++
            }
            value = s[valStart:i]
        }
        out[key] = value
    }
    return out
}

func parseInt(s string) (int, error) {
    n := 0
    for _, c := range s {
        if c < '0' || c > '9' {
            return 0, fmt.Errorf("not an integer: %q", s)
        }
        n = n*10 + int(c-'0')
    }
    return n, nil
}
