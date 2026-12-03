package rental

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"p11.local/compute/internal/outbox"
)

// At most 32 metadata records await persistence. SendBatch pipelines the
// original ordered INSERTs, preserving each trigger's prior-item dependency.
// Every result is consumed; any error rolls back the enclosing calculation.
type meterItemWriter struct {
	ctx                  context.Context
	tx                   pgx.Tx
	calculation, session string
	pending              []CalculationItem
}

func (w *meterItemWriter) add(item CalculationItem) error {
	w.pending = append(w.pending, item)
	if len(w.pending) == 32 {
		return w.flush()
	}
	return nil
}
func (w *meterItemWriter) flush() error {
	if len(w.pending) == 0 {
		return nil
	}
	batch := &pgx.Batch{}
	for _, item := range w.pending {
		raw, e := json.Marshal(item)
		if e != nil {
			return e
		}
		batch.Queue(`INSERT INTO p11.rental_meter_calculation_items(calculation_id,session_id,sequence,interval_id,verification_id,item_raw,item_digest,previous_item_digest,eligible,available_ns,fault_ns,unknown_ns,window_ns,source_configured) VALUES($1,$2,$3::bigint,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`, w.calculation, w.session, item.Sequence, item.Interval, optionalID(item.Verification), raw, outbox.Digest(raw), item.Previous, item.Eligible, item.AvailableNS, item.FaultNS, item.UnknownNS, item.WindowNS, item.Configured)
	}
	results := w.tx.SendBatch(w.ctx, batch)
	var first error
	for range w.pending {
		_, e := results.Exec()
		if first == nil && e != nil {
			first = e
		}
	}
	if e := results.Close(); first == nil && e != nil {
		first = e
	}
	if first != nil {
		return first
	}
	clear(w.pending)
	w.pending = w.pending[:0]
	return nil
}
