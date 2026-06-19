// cmd/logscan/main.go
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/vin-404/logscan/internal/logparse"
)

const (
    appName    = "logscan"
    appVersion = "0.1.0"
    exitUsage  = 64
)

type jsonResult struct {
    Host     string  `json:"host"`
    Port     uint16  `json:"port"`
    State    string  `json:"state"`
    Class    string  `json:"class"`
    Severity string  `json:"severity"`
    Banner   *string `json:"banner,omitempty"`
    DurationMs int64 `json:"duration_ms"`
}

func main() {
    path := flag.String("file", "sample.log", "path to log file")
    flag.Parse()

    entries, malformed, err := logparse.ParseFile(*path)
    if err != nil {
        fmt.Fprintln(os.Stderr, "Error:", err)
        os.Exit(exitUsage)
    }

    s := logparse.Summarise(entries)

    fmt.Printf("%s v%s — analysing %s\n\n", appName, appVersion, *path)
    fmt.Printf("Parsed:   %d entries  (%d malformed lines skipped)\n", s.Total, malformed)
    fmt.Printf("Span:     %s  →  %s  (%s)\n\n",
        s.FirstTimestamp.Format("15:04:05"),
        s.LastTimestamp.Format("15:04:05"),
        s.WallClockSpan.Round(1e9))

    fmt.Println("Entries by level:")
    for _, lvl := range []logparse.LogLevel{
        logparse.LevelDebug, logparse.LevelInfo, logparse.LevelWarn,
        logparse.LevelError, logparse.LevelFatal,
    } {
        fmt.Printf("  %-6s  %5d  (%5.2f%%)\n",
            lvl, s.Counts[lvl], 100*float64(s.Counts[lvl])/float64(s.Total))
    }
    fmt.Println()

    if s.LongestBadGap > 0 {
        fmt.Printf("Longest degraded window: %s  (%s → %s)\n\n",
            s.LongestBadGap.Round(1e9),
            s.BadGapStart.Format("15:04:05"),
            s.BadGapEnd.Format("15:04:05"))
    }

    if len(s.TopErrors) > 0 {
        fmt.Println("Top error messages:")
        for i, e := range s.TopErrors {
            fmt.Printf("  %d. %4d × %s\n", i+1, e.Count, e.Message)
        }
    }
}
