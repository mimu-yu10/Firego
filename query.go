package firego

import (
	"context"
	"errors"
	"fmt"

	"github.com/mimu-yu10/firego/query"
)

// ErrUnknownField is returned by (*Query[T]).Documents when a Where call
// named a field the model does not declare.
var ErrUnknownField = errors.New("firego: unknown field")

// ErrUnsupportedOperator is returned when WhereOp receives an operator that
// Firego does not support.
var ErrUnsupportedOperator = errors.New("firego: unsupported query operator")

// ErrUnsupportedDirection is returned when OrderBy receives a direction that
// Firego does not support.
var ErrUnsupportedDirection = errors.New("firego: unsupported query direction")

// ErrInvalidLimit is returned when Limit receives a negative value.
var ErrInvalidLimit = errors.New("firego: query limit must not be negative")

// ErrCursorRequiresOrderBy is returned when a cursor method (StartAt,
// StartAfter, EndAt, EndBefore) is used on a Query with no OrderBy calls.
// Firestore cursors are positioned relative to the sort order, so at least
// one OrderBy is required.
var ErrCursorRequiresOrderBy = errors.New("firego: query cursor requires at least one OrderBy")

// ErrCursorValueCount is returned when a cursor method's value count falls
// outside [1, len(OrderBy calls)]. Firestore cursor values identify a
// prefix of the ordered position, so supplying fewer values than orderings
// is valid, but at least one is required — a cursor with no values
// identifies no position — and supplying more is invalid, since there is no
// ordering left for the extra values to refer to.
var ErrCursorValueCount = errors.New("firego: query cursor value count must be between 1 and the number of OrderBy calls")

// ErrIDFieldNotQueryable is returned by (*Query[T]).Documents when a Where
// call named the model's ID field. A document's ID is not part of its
// Firestore data, so it cannot be filtered on — use Get with the ID
// directly instead.
var ErrIDFieldNotQueryable = errors.New("firego: ID field cannot be queried, use Get instead")

// ErrIDFieldNotOrderable is returned when OrderBy names the model's ID field.
var ErrIDFieldNotOrderable = errors.New("firego: ID field ordering is not supported")

// Query is a Firestore query against a CollectionRef[T]'s collection, built
// by chaining filters and ordering. A Query is immutable: every builder
// returns a new Query rather than modifying the receiver, so a base Query can
// be safely reused to build several different queries.
type Query[T any] struct {
	ref     *CollectionRef[T]
	filters []query.Filter
	orders  []query.Order
	limit   *int
	start   *query.Cursor
	end     *query.Cursor
}

// Where returns a Query that additionally requires field to equal value.
// field must name a Go struct field declared on the model (not its
// Firestore name); it is resolved against the model's schema when the
// query runs. Multiple Where calls combine with AND:
//
//	adults := users.Where("Age", 18).Where("Active", true)
func (r *CollectionRef[T]) Where(field string, value any) *Query[T] {
	return (&Query[T]{ref: r}).appendFilter(field, query.Equal, value)
}

// WhereOp returns a Query that compares field to value using op. field names
// a Go struct field; supported operators are declared by package query.
func (r *CollectionRef[T]) WhereOp(field string, op query.Operator, value any) *Query[T] {
	return (&Query[T]{ref: r}).appendFilter(field, op, value)
}

// Where returns a Query that additionally requires field to equal value,
// combined with q's existing filters using AND. See CollectionRef[T].Where
// for details.
func (q *Query[T]) Where(field string, value any) *Query[T] {
	return q.appendFilter(field, query.Equal, value)
}

// WhereOp returns a Query that additionally compares field to value using op,
// combined with q's existing filters using AND.
func (q *Query[T]) WhereOp(field string, op query.Operator, value any) *Query[T] {
	return q.appendFilter(field, op, value)
}

// OrderBy starts a Query ordered by field in direction. field names a Go
// struct field and is resolved to its Firestore name when the query runs.
func (r *CollectionRef[T]) OrderBy(field string, direction query.Direction) *Query[T] {
	return (&Query[T]{ref: r}).appendOrder(field, direction)
}

// OrderBy returns a Query with an additional ordering, leaving q unmodified.
// Multiple calls apply ordering from first to last.
func (q *Query[T]) OrderBy(field string, direction query.Direction) *Query[T] {
	return q.appendOrder(field, direction)
}

// Limit starts a Query that returns at most n documents. A zero limit is
// valid and returns no documents.
func (r *CollectionRef[T]) Limit(n int) *Query[T] {
	return (&Query[T]{ref: r}).withLimit(n)
}

// Limit returns a Query with its maximum result count set to n, leaving q
// unmodified. A later Limit call replaces the previous value.
func (q *Query[T]) Limit(n int) *Query[T] {
	return q.withLimit(n)
}

// appendFilter returns a new Query whose filters are q's filters plus one
// comparison, leaving q itself unmodified.
func (q *Query[T]) appendFilter(field string, op query.Operator, value any) *Query[T] {
	filters := make([]query.Filter, len(q.filters), len(q.filters)+1)
	copy(filters, q.filters)
	filters = append(filters, query.Filter{Field: field, Op: op, Value: value})
	return &Query[T]{ref: q.ref, filters: filters, orders: q.orders, limit: q.limit, start: q.start, end: q.end}
}

func (q *Query[T]) appendOrder(field string, direction query.Direction) *Query[T] {
	orders := make([]query.Order, len(q.orders), len(q.orders)+1)
	copy(orders, q.orders)
	orders = append(orders, query.Order{Field: field, Direction: direction})
	return &Query[T]{ref: q.ref, filters: q.filters, orders: orders, limit: q.limit, start: q.start, end: q.end}
}

func (q *Query[T]) withLimit(n int) *Query[T] {
	return &Query[T]{ref: q.ref, filters: q.filters, orders: q.orders, limit: &n, start: q.start, end: q.end}
}

// StartAt starts a Query that begins at the document whose OrderBy fields
// equal values, inclusive. values identifies a prefix of the ordered
// position: it must supply at least one value, and at most one value per
// OrderBy call, in the same order OrderBy was called. Documents reports
// ErrCursorRequiresOrderBy if the query has no OrderBy calls, or
// ErrCursorValueCount if values's length falls outside that range.
func (r *CollectionRef[T]) StartAt(values ...any) *Query[T] {
	return (&Query[T]{ref: r}).withStart(query.StartAt, values)
}

// StartAt returns a Query that begins at the document whose OrderBy fields
// equal values, inclusive, combined with q's existing filters and ordering.
// A later StartAt or StartAfter call replaces this bound; it does not
// combine with it.
func (q *Query[T]) StartAt(values ...any) *Query[T] {
	return q.withStart(query.StartAt, values)
}

// StartAfter is like StartAt but excludes the matching document, starting
// immediately after it. This is the typical way to fetch the next page
// following a previous page's last result.
func (r *CollectionRef[T]) StartAfter(values ...any) *Query[T] {
	return (&Query[T]{ref: r}).withStart(query.StartAfter, values)
}

// StartAfter is like StartAt but excludes the matching document, starting
// immediately after it.
func (q *Query[T]) StartAfter(values ...any) *Query[T] {
	return q.withStart(query.StartAfter, values)
}

// EndAt starts a Query that ends at the document whose OrderBy fields equal
// values, inclusive. See StartAt for how values may cover a prefix of the
// OrderBy fields.
func (r *CollectionRef[T]) EndAt(values ...any) *Query[T] {
	return (&Query[T]{ref: r}).withEnd(query.EndAt, values)
}

// EndAt returns a Query that ends at the document whose OrderBy fields equal
// values, inclusive. A later EndAt or EndBefore call replaces this bound.
func (q *Query[T]) EndAt(values ...any) *Query[T] {
	return q.withEnd(query.EndAt, values)
}

// EndBefore is like EndAt but excludes the matching document, ending
// immediately before it.
func (r *CollectionRef[T]) EndBefore(values ...any) *Query[T] {
	return (&Query[T]{ref: r}).withEnd(query.EndBefore, values)
}

// EndBefore is like EndAt but excludes the matching document, ending
// immediately before it.
func (q *Query[T]) EndBefore(values ...any) *Query[T] {
	return q.withEnd(query.EndBefore, values)
}

func (q *Query[T]) withStart(bound query.CursorBound, values []any) *Query[T] {
	return &Query[T]{
		ref: q.ref, filters: q.filters, orders: q.orders, limit: q.limit,
		start: &query.Cursor{Bound: bound, Values: append([]any(nil), values...)}, end: q.end,
	}
}

func (q *Query[T]) withEnd(bound query.CursorBound, values []any) *Query[T] {
	return &Query[T]{
		ref: q.ref, filters: q.filters, orders: q.orders, limit: q.limit,
		start: q.start, end: &query.Cursor{Bound: bound, Values: append([]any(nil), values...)},
	}
}

// Documents runs the query and decodes every matching document into a T,
// with each result's ID field populated the same way Get populates it.
//
// It returns an error satisfying errors.Is(err, ErrUnknownField) if a Where
// call named a field the model does not declare, or
// errors.Is(err, ErrIDFieldNotQueryable) if a Where call named the model's
// ID field.
func (q *Query[T]) Documents(ctx context.Context) ([]T, error) {
	r := q.ref
	if q.limit != nil && *q.limit < 0 {
		return nil, fmt.Errorf("firego: query %s: limit %d: %w", r.schema.Collection, *q.limit, ErrInvalidLimit)
	}

	resolved := make([]query.Filter, len(q.filters))
	for i, f := range q.filters {
		if !f.Op.IsSupported() {
			return nil, fmt.Errorf("firego: query %s: operator %q: %w", r.schema.Collection, f.Op, ErrUnsupportedOperator)
		}
		sf, ok := r.schema.FieldByName(f.Field)
		if !ok {
			return nil, fmt.Errorf("firego: query %s: field %q: %w", r.schema.Collection, f.Field, ErrUnknownField)
		}
		if sf.IsID {
			return nil, fmt.Errorf("firego: query %s: field %q: %w", r.schema.Collection, f.Field, ErrIDFieldNotQueryable)
		}
		resolved[i] = query.Filter{Field: sf.FirestoreName, Op: f.Op, Value: f.Value}
	}
	resolvedOrders := make([]query.Order, len(q.orders))
	for i, order := range q.orders {
		if !order.Direction.IsSupported() {
			return nil, fmt.Errorf("firego: query %s: direction %q: %w", r.schema.Collection, order.Direction, ErrUnsupportedDirection)
		}
		sf, ok := r.schema.FieldByName(order.Field)
		if !ok {
			return nil, fmt.Errorf("firego: query %s: order field %q: %w", r.schema.Collection, order.Field, ErrUnknownField)
		}
		if sf.IsID {
			return nil, fmt.Errorf("firego: query %s: order field %q: %w", r.schema.Collection, order.Field, ErrIDFieldNotOrderable)
		}
		resolvedOrders[i] = query.Order{Field: sf.FirestoreName, Direction: order.Direction}
	}

	if q.start != nil || q.end != nil {
		if len(resolvedOrders) == 0 {
			return nil, fmt.Errorf("firego: query %s: %w", r.schema.Collection, ErrCursorRequiresOrderBy)
		}
	}
	for _, cursor := range []*query.Cursor{q.start, q.end} {
		if cursor != nil && (len(cursor.Values) == 0 || len(cursor.Values) > len(resolvedOrders)) {
			return nil, fmt.Errorf("firego: query %s: cursor has %d value(s), want 1 to %d: %w",
				r.schema.Collection, len(cursor.Values), len(resolvedOrders), ErrCursorValueCount)
		}
	}

	docs, err := r.store.queryDocuments(ctx, r.schema.Collection, resolved, resolvedOrders, q.limit, q.start, q.end)
	if err != nil {
		return nil, fmt.Errorf("firego: query %s: %w", r.schema.Collection, err)
	}

	results := make([]T, len(docs))
	for i, d := range docs {
		if err := r.codec.Decode(d.Data, &results[i]); err != nil {
			return nil, fmt.Errorf("firego: query %s/%s: decode: %w", r.schema.Collection, d.ID, err)
		}
		if err := r.codec.SetID(&results[i], d.ID); err != nil {
			return nil, fmt.Errorf("firego: query %s/%s: set id: %w", r.schema.Collection, d.ID, err)
		}
	}
	return results, nil
}
