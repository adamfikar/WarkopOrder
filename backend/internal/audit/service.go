package audit

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"

	"warkoporder/internal/platform/database"
)

type Entry struct {
	ActorType     string
	ActorID       *uuid.UUID
	Action        string
	EntityType    string
	EntityID      string
	Reason        string
	Source        string
	OldValue      any
	NewValue      any
	CorrelationID string
}

type OrderStatusLog struct {
	OrderID       uuid.UUID
	OrderItemID   *uuid.UUID
	OldStatus     string
	NewStatus     string
	ActorType     string
	ActorID       *uuid.UUID
	Reason        string
	Source        string
	CorrelationID string
}

type Recorder struct{}

func NewRecorder() *Recorder {
	return &Recorder{}
}

func (r *Recorder) RecordAudit(ctx context.Context, db database.DBTX, e Entry) error {
	var oldJSON, newJSON []byte
	var err error
	if e.OldValue != nil {
		oldJSON, err = json.Marshal(e.OldValue)
		if err != nil {
			return err
		}
	}
	if e.NewValue != nil {
		newJSON, err = json.Marshal(e.NewValue)
		if err != nil {
			return err
		}
	}

	_, err = db.Exec(ctx, `
		INSERT INTO audit_logs (
			actor_type, actor_id, action, entity_type, entity_id,
			reason, source, old_value, new_value, correlation_id
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`, e.ActorType, e.ActorID, e.Action, e.EntityType, e.EntityID,
		e.Reason, e.Source, nullableBytes(oldJSON), nullableBytes(newJSON), e.CorrelationID)
	return err
}

func (r *Recorder) RecordOrderStatus(ctx context.Context, db database.DBTX, l OrderStatusLog) error {
	_, err := db.Exec(ctx, `
		INSERT INTO order_status_logs (
			order_id, order_item_id, old_status, new_status,
			actor_type, actor_id, reason, source, correlation_id
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`, l.OrderID, l.OrderItemID, l.OldStatus, l.NewStatus,
		l.ActorType, l.ActorID, l.Reason, l.Source, l.CorrelationID)
	return err
}

func nullableBytes(b []byte) any {
	if len(b) == 0 {
		return nil
	}
	return b
}
