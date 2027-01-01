package collect

import (
	"bufio"
	"errors"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"servwatch/internal/config"
	"servwatch/internal/report"
)

const (
	errorWindow      = time.Hour
	topErrorCount    = 5
	longestMessage   = 160
	mostBytesPerRead = 20 * 1024 * 1024
)

type loggedError struct {
	message string
	seenAt  time.Time
}

// logFollower reads only the lines added to a log since it last looked.
type logFollower struct {
	settings      config.Log
	watchingSince time.Time
	opened        os.FileInfo
	position      int64
	errors        []loggedError
}

func newLogFollower(settings config.Log) *logFollower {
	return &logFollower{settings: settings}
}

func (follower *logFollower) read(now time.Time) report.Log {
	err := follower.readNewLines(now)
	follower.forgetOldErrors(now)

	result := report.Log{
		Name:           follower.settings.Name,
		Path:           follower.settings.Path,
		WatchingSince:  follower.watchingSince,
		ErrorsLastHour: len(follower.errors),
		TopErrors:      groupErrors(follower.errors),
	}
	if errors.Is(err, os.ErrPermission) {
		result.Error = "no permission to read this log"
	} else if err != nil {
		result.Error = err.Error()
	}
	return result
}

func (follower *logFollower) readNewLines(now time.Time) error {
	path := follower.settings.Path
	if follower.settings.ReadFrom != "" {
		path = follower.settings.ReadFrom
	}

	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	details, err := file.Stat()
	if err != nil {
		return err
	}

	isFirstLook := follower.opened == nil
	if isFirstLook {
		// Start at the end, because old lines would look like new errors.
		follower.position = details.Size()
		follower.watchingSince = now
	} else if !os.SameFile(follower.opened, details) || details.Size() < follower.position {
		// The log was rotated or emptied, so this is a new file.
		follower.position = 0
	}
	follower.opened = details

	// Stay light on very busy logs by skipping to the most recent part.
	if details.Size()-follower.position > mostBytesPerRead {
		follower.position = details.Size() - mostBytesPerRead
	}

	if _, err := file.Seek(follower.position, io.SeekStart); err != nil {
		return err
	}

	reader := bufio.NewReader(file)
	for {
		line, err := reader.ReadString('\n')
		if err == io.EOF {
			return nil // an unfinished line is read again next time
		}
		if err != nil {
			return err
		}
		follower.position += int64(len(line))

		message, isError := parseErrorLine(line)
		if isError {
			follower.errors = append(follower.errors, loggedError{message, now})
		}
	}
}

func (follower *logFollower) forgetOldErrors(now time.Time) {
	var recentErrors []loggedError
	for _, logged := range follower.errors {
		if now.Sub(logged.seenAt) < errorWindow {
			recentErrors = append(recentErrors, logged)
		}
	}
	follower.errors = recentErrors
}

var (
	// Rails: E, [2026-12-30T10:22:16.123456 #123] ERROR -- : [request-id] message
	railsError = regexp.MustCompile(`^[EF], \[[^\]]*\]\s+(?:ERROR|FATAL) -- [^:]*:\s*(.*)$`)
	// nginx: 2026/12/30 10:22:16 [error] 123#123: *45 message
	nginxError = regexp.MustCompile(`\[(?:error|crit|alert|emerg)\] (?:\d+#\d+: )?(?:\*\d+ )?(.*)$`)
	otherError = regexp.MustCompile(`\b(?:ERROR|FATAL|CRITICAL)\b[\s:\-]*(.*)$`)

	requestID     = regexp.MustCompile(`^\[[0-9a-f-]{36}\]\s*`)
	backtraceLine = regexp.MustCompile(`:\d+:in ['\x60]`)
	// Rails prints the lines of code around an error, such as "    12:   render :show".
	sourceCodeLine = regexp.MustCompile(`^\d+:( |$)`)

	// These parts differ between two cases of the same error. They can also be
	// private, such as an email address or the values inside quotes.
	quotedText = regexp.MustCompile(`"[^"]*"|'[^']*'`)
	email      = regexp.MustCompile(`[\w.+-]+@[\w-]+\.[\w.]+`)
	longID     = regexp.MustCompile(`\b[0-9a-fA-F]{8,}(?:-[0-9a-fA-F]{4,})*\b`)
	number     = regexp.MustCompile(`\d+`)
)

// parseErrorLine returns the error in a log line, without the parts that vary.
func parseErrorLine(line string) (string, bool) {
	line = strings.TrimRight(line, "\r\n")

	for _, pattern := range []*regexp.Regexp{railsError, nginxError, otherError} {
		match := pattern.FindStringSubmatch(line)
		if match == nil {
			continue
		}

		message := requestID.ReplaceAllString(match[1], "")
		message = strings.TrimSpace(message)
		isDetail := backtraceLine.MatchString(message) || sourceCodeLine.MatchString(message)
		if message == "" || isDetail {
			return "", false
		}
		return simplify(message), true
	}
	return "", false
}

func simplify(message string) string {
	message = quotedText.ReplaceAllString(message, "'…'")
	message = email.ReplaceAllString(message, "<email>")
	message = longID.ReplaceAllString(message, "<id>")
	message = number.ReplaceAllString(message, "N")

	characters := []rune(message)
	if len(characters) > longestMessage {
		return string(characters[:longestMessage]) + "…"
	}
	return message
}

func groupErrors(loggedErrors []loggedError) []report.ErrorGroup {
	counts := map[string]int{}
	for _, logged := range loggedErrors {
		counts[logged.message]++
	}

	groups := []report.ErrorGroup{}
	for message, count := range counts {
		groups = append(groups, report.ErrorGroup{Message: message, Count: count})
	}

	sort.Slice(groups, func(first, second int) bool {
		if groups[first].Count != groups[second].Count {
			return groups[first].Count > groups[second].Count
		}
		return groups[first].Message < groups[second].Message
	})

	if len(groups) > topErrorCount {
		groups = groups[:topErrorCount]
	}
	return groups
}
