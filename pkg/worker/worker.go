// Package worker provides generic bounded-concurrency primitives for
// processing items in parallel with context cancellation.
//
// Run, Map, RunIter, and MapIter stop starting new calls after the first
// failure or after ctx is canceled, wait for every started call, and return
// the first error.
//
// Collect and CollectIter record each item's outcome independently so a
// single failure does not cancel sibling items, stopping only when ctx is
// canceled.
//
// In every function, fn must observe its context to stop early.
package worker

import (
	"context"
	"errors"
	"iter"
	"slices"
	"sync"

	"golang.org/x/sync/errgroup"
)

// ErrInvalidConcurrency is returned when concurrency is less than one.
var ErrInvalidConcurrency = errors.New("concurrency must be at least 1")

// Result holds the outcome of processing one item in Collect or CollectIter.
type Result[R any] struct {
	Value R
	Err   error
}

// Run calls fn for each item.
func Run[T any](
	ctx context.Context,
	items []T,
	concurrency int,
	fn func(context.Context, T) error,
) error {
	return RunIter(ctx, slices.Values(items), concurrency, fn)
}

// Map calls fn for each item and returns the results in input order. On
// error it returns a nil slice.
func Map[T, R any](
	ctx context.Context,
	items []T,
	concurrency int,
	fn func(context.Context, T) (R, error),
) ([]R, error) {
	results := make([]R, len(items))

	err := RunIter(ctx, enumerate(slices.Values(items)), concurrency, func(ctx context.Context, item indexedItem[T]) error {
		result, err := fn(ctx, item.value)
		if err != nil {
			return err
		}

		results[item.index] = result

		return nil
	})
	if err != nil {
		return nil, err
	}

	return results, nil
}

// RunIter calls fn for each item from seq. It stops pulling from seq after
// the first failure or cancellation.
func RunIter[T any](
	ctx context.Context,
	seq iter.Seq[T],
	concurrency int,
	fn func(context.Context, T) error,
) error {
	if concurrency < 1 {
		return ErrInvalidConcurrency
	}

	group, groupCtx := errgroup.WithContext(ctx)
	group.SetLimit(concurrency)

	for item := range seq {
		if groupCtx.Err() != nil {
			break
		}

		group.Go(func() error {
			if err := groupCtx.Err(); err != nil {
				return err
			}

			return fn(groupCtx, item)
		})
	}

	if err := group.Wait(); err != nil {
		return err
	}

	return ctx.Err()
}

// MapIter calls fn for each item from seq and returns the results in the
// order seq produced the items. On error it returns a nil slice.
func MapIter[T, R any](
	ctx context.Context,
	seq iter.Seq[T],
	concurrency int,
	fn func(context.Context, T) (R, error),
) ([]R, error) {
	var (
		mu      sync.Mutex
		results []R
	)

	err := RunIter(ctx, enumerate(seq), concurrency, func(ctx context.Context, item indexedItem[T]) error {
		result, err := fn(ctx, item.value)
		if err != nil {
			return err
		}

		mu.Lock()
		defer mu.Unlock()

		if item.index >= len(results) {
			results = append(results, make([]R, item.index+1-len(results))...)
		}

		results[item.index] = result

		return nil
	})
	if err != nil {
		return nil, err
	}

	return results, nil
}

// Collect calls fn for each item without stopping on individual item errors,
// returning one Result per item in input order. If ctx is canceled before
// all items finish, Collect waits for started calls and returns (nil, ctx.Err()).
func Collect[T, R any](
	ctx context.Context,
	items []T,
	concurrency int,
	fn func(context.Context, T) (R, error),
) ([]Result[R], error) {
	if concurrency < 1 {
		return nil, ErrInvalidConcurrency
	}

	results := make([]Result[R], len(items))

	var group errgroup.Group
	group.SetLimit(concurrency)

	for i, item := range items {
		if ctx.Err() != nil {
			break
		}

		group.Go(func() error {
			if err := ctx.Err(); err != nil {
				return err
			}

			value, err := fn(ctx, item)
			results[i] = Result[R]{
				Value: value,
				Err:   err,
			}

			return nil
		})
	}

	if err := group.Wait(); err != nil {
		return nil, err
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return results, nil
}

// CollectIter calls fn for each item from seq without stopping on individual
// item errors, returning one Result per item in the order seq produced them.
// If ctx is canceled before seq finishes, CollectIter waits for started calls
// and returns (nil, ctx.Err()).
func CollectIter[T, R any](
	ctx context.Context,
	seq iter.Seq[T],
	concurrency int,
	fn func(context.Context, T) (R, error),
) ([]Result[R], error) {
	if concurrency < 1 {
		return nil, ErrInvalidConcurrency
	}

	var (
		mu      sync.Mutex
		results []Result[R]
		group   errgroup.Group
	)
	group.SetLimit(concurrency)

	for item := range enumerate(seq) {
		if ctx.Err() != nil {
			break
		}

		group.Go(func() error {
			if err := ctx.Err(); err != nil {
				return err
			}

			value, err := fn(ctx, item.value)

			mu.Lock()
			defer mu.Unlock()

			if item.index >= len(results) {
				results = append(results, make([]Result[R], item.index+1-len(results))...)
			}

			results[item.index] = Result[R]{
				Value: value,
				Err:   err,
			}

			return nil
		})
	}

	if err := group.Wait(); err != nil {
		return nil, err
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return results, nil
}

// indexedItem pairs an item with its position in the input.
type indexedItem[T any] struct {
	index int
	value T
}

// enumerate yields the items of seq with their positions.
func enumerate[T any](seq iter.Seq[T]) iter.Seq[indexedItem[T]] {
	return func(yield func(indexedItem[T]) bool) {
		index := 0

		for item := range seq {
			next := indexedItem[T]{
				index: index,
				value: item,
			}

			if !yield(next) {
				return
			}

			index++
		}
	}
}
