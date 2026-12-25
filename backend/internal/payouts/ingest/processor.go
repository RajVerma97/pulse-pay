package ingest

import (
	"context"
	"encoding/csv"
	"errors"
	"io"
	"log"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/RajVerma97/pulse-pay/internal/metrics"
	"github.com/RajVerma97/pulse-pay/internal/payouts"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var csvHeader = []string{"external_ref", "recipient_account_id", "amount_cents", "updated_at"}

type Processor struct {
	db   *pgxpool.Pool
	repo Repo
}

// chunk is a set of rows committed together.
type chunk struct {
	queries       pgx.Batch
	from, to, bad int
}

func NewProcessor(db *pgxpool.Pool) *Processor { return &Processor{db: db} }

// Run assumes a single worker process.
func (p *Processor) Run(ctx context.Context) {
	for ctx.Err() == nil {
		err := p.ingestNext(ctx)
		if err == nil {
			continue
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			log.Printf("ingest: %v", err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(pollInterval):
		}
	}
}

func (p *Processor) ingestNext(ctx context.Context) error {
	job, err := p.repo.NextBatch(ctx, p.db)
	if err != nil {
		return err
	}

	f, r, err := openCSV(job.Path)
	if err != nil {
		log.Printf("batch %d: %v", job.ID, err)
		if err := p.repo.SetStatus(ctx, p.db, job.ID, payouts.BatchFailed); err != nil {
			return err
		}
		metrics.PayoutBatchesFailedTotal.Inc()
		return nil
	}
	defer f.Close()

	if err := p.repo.SetStatus(ctx, p.db, job.ID, payouts.BatchIngesting); err != nil {
		return err
	}
	if err := p.readRows(ctx, job, r); err != nil {
		return err
	}
	if err := p.repo.SetStatus(ctx, p.db, job.ID, payouts.BatchCompleted); err != nil {
		return err
	}
	metrics.PayoutBatchesCompletedTotal.Inc()
	return nil
}

func openCSV(path string) (*os.File, *csv.Reader, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	r := csv.NewReader(f)
	r.FieldsPerRecord = -1

	header, err := r.Read()
	if err != nil || !slices.Equal(header, csvHeader) {
		f.Close()
		return nil, nil, ErrInvalidHeader
	}
	return f, r, nil
}

func (p *Processor) readRows(ctx context.Context, job Job, r *csv.Reader) error {
	c := &chunk{from: job.Done, to: job.Done}
	for n := 1; ; n++ {
		rec, err := r.Read()
		if err == io.EOF {
			return p.commit(ctx, job.ID, c)
		}
		var parseErr *csv.ParseError
		if err != nil && !errors.As(err, &parseErr) {
			return err
		}
		if n <= job.Done {
			continue // committed before a restart
		}

		p.addRow(c, job, n, rec, err)

		if c.queries.Len() == chunkSize {
			if err := p.commit(ctx, job.ID, c); err != nil {
				return err
			}
			c = &chunk{from: n, to: n}
		}
	}
}

func (p *Processor) addRow(c *chunk, job Job, n int, rec []string, readErr error) {
	c.to = n
	row, err := parseRow(rec, readErr)
	if err != nil {
		c.bad++
		p.repo.QueueError(&c.queries, job.ID, n, strings.Join(rec, ","), err.Error())
		return
	}
	p.repo.QueuePayout(&c.queries, job, row)
}

// commit saves the rows and the progress together.
func (p *Processor) commit(ctx context.Context, batchID int64, c *chunk) error {
	if c.queries.Len() == 0 {
		return nil
	}
	tx, err := p.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if err := tx.SendBatch(ctx, &c.queries).Close(); err != nil {
		return err
	}
	if err := p.repo.SaveProgress(ctx, tx, batchID, c.from, c.to, c.bad); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	metrics.PayoutRowsProcessedTotal.Add(float64(c.to - c.from))
	metrics.PayoutRowErrorsTotal.Add(float64(c.bad))
	return nil
}
