// internal/logparse/aggregate.go 
package logparse

import (
	"sort"
	"time"
)

// Summary is the output of analysing a parsed log.
type Summary struct {
    Total          int
    Counts         map[LogLevel]int       // entries per level
    TopErrors      []ErrorCount           // top error messages, descending by count
    LongestBadGap  time.Duration          // longest sustained ERROR/FATAL stretch
    BadGapStart    time.Time              // when that stretch started
    BadGapEnd      time.Time              // when that stretch ended
    WallClockSpan  time.Duration          // last-timestamp minus first-timestamp
    FirstTimestamp time.Time
    LastTimestamp  time.Time
}

// ErrorCount holds one error message and how many times it appeared.
type ErrorCount struct {
    Message string
    Count   int
}

// Summarise walks the entries (assumed in time order) and computes Summary.
func Summarise(entries []LogEntry) Summary {
    s := Summary{Counts: make(map[LogLevel]int)}
    if len(entries) == 0 {
        return s
    }
    s.Total = len(entries)
    s.FirstTimestamp = entries[0].Timestamp
    s.LastTimestamp  = entries[len(entries)-1].Timestamp
    s.WallClockSpan  = s.LastTimestamp.Sub(s.FirstTimestamp)

    errorMsgs := make(map[string]int)

    // Longest-bad-gap tracking state.
    var (
        inBad           bool
        currentStart    time.Time
        currentEnd      time.Time
    )

    for _, e := range entries {
        s.Counts[e.Level]++
        if e.Level.IsBad() {
            errorMsgs[e.Message]++

            if !inBad {
                inBad = true
                currentStart = e.Timestamp
            }
            currentEnd = e.Timestamp
        } else if inBad {
            // End of a bad stretch — check if it was the longest.
            d := currentEnd.Sub(currentStart)
            if d > s.LongestBadGap {
                s.LongestBadGap = d
                s.BadGapStart   = currentStart
                s.BadGapEnd     = currentEnd
            }
            inBad = false
        }
    }
    // Handle a bad stretch that continued to the end of the log.
    if inBad {
        d := currentEnd.Sub(currentStart)
        if d > s.LongestBadGap {
            s.LongestBadGap = d
            s.BadGapStart   = currentStart
            s.BadGapEnd     = currentEnd
        }
    }

    // Top error messages.
    for msg, c := range errorMsgs {
        s.TopErrors = append(s.TopErrors, ErrorCount{Message: msg, Count: c})
    }
    sort.Slice(s.TopErrors, func(i, j int) bool {
        return s.TopErrors[i].Count > s.TopErrors[j].Count
    })
    if len(s.TopErrors) > 5 {
        s.TopErrors = s.TopErrors[:5]
    }

    return s
}
