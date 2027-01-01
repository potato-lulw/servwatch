package collect

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"time"

	_ "github.com/lib/pq"

	"servwatch/internal/report"
)

// Rails saves times in UTC without a time zone, so we compare with UTC.
const countJobsQuery = `
	SELECT
		count(*) FILTER (WHERE failed_at IS NOT NULL),
		count(*) FILTER (WHERE failed_at > (now() AT TIME ZONE 'utc') - interval '1 hour'),
		count(*) FILTER (WHERE failed_at IS NULL AND locked_at IS NULL AND run_at <= (now() AT TIME ZONE 'utc'))
	FROM delayed_jobs`

func readJobs(databaseURL string) *report.Jobs {
	jobs := &report.Jobs{}
	err := countJobs(databaseURL, jobs)

	// A URL error repeats the whole address, which would put the password in the report.
	var urlError *url.Error
	if errors.As(err, &urlError) {
		jobs.Error = "the database address is not valid"
	} else if err != nil {
		jobs.Error = err.Error()
	}
	return jobs
}

func countJobs(databaseURL string, jobs *report.Jobs) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	database, err := sql.Open("postgres", databaseURL)
	if err != nil {
		return err
	}
	defer database.Close()

	// PostgreSQL itself refuses any write inside a read-only transaction.
	transaction, err := database.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer transaction.Rollback()

	_, err = transaction.ExecContext(ctx, "SET LOCAL statement_timeout = '5s'")
	if err != nil {
		return err
	}

	row := transaction.QueryRowContext(ctx, countJobsQuery)
	return row.Scan(&jobs.Failed, &jobs.FailedLastHour, &jobs.Waiting)
}
