package otel

import (
	"context"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

var (
	// AI Worker metrics
	aiJobProcessed      metric.Int64Counter
	aiJobProcessingTime metric.Float64Histogram

	// Trigger metrics
	triggerEvaluated      metric.Int64Counter
	triggerExecuted       metric.Int64Counter
	triggerExecutionTime  metric.Float64Histogram
	triggerQueueDepth     int64
	triggerQueueDepthLock sync.RWMutex

	// Queue depth storage (shared between callback and ObserveQueueDepth)
	queueDepthMutex sync.RWMutex
	queueDepths     = map[string]int64{}
)

// InitMetrics initializes metric instruments.
// Call after Init().
func InitMetrics(ctx context.Context) error {
	if !enabled {
		return nil
	}

	var err error

	// Jobs processed counter
	aiJobProcessed, err = meter.Int64Counter(
		"customer360.ai.job.processed",
		metric.WithDescription("Total number of jobs processed"),
		metric.WithUnit("{job}"),
	)
	if err != nil {
		return err
	}

	// Processing time histogram
	aiJobProcessingTime, err = meter.Float64Histogram(
		"customer360.ai.job.processing.duration",
		metric.WithDescription("Job processing duration in seconds"),
		metric.WithUnit("s"),
		metric.WithExplicitBucketBoundaries(0.01, 0.1, 0.5, 1.0, 5.0, 10.0, 30.0, 60.0),
	)
	if err != nil {
		return err
	}

	// Queue depth gauge (async)
	_, err = meter.Int64ObservableGauge(
		"customer360.ai.job.queue_depth",
		metric.WithDescription("Current number of pending jobs"),
		metric.WithUnit("{job}"),
		metric.WithInt64Callback(func(ctx context.Context, o metric.Int64Observer) error {
			queueDepthMutex.RLock()
			defer queueDepthMutex.RUnlock()

			for jobType, depth := range queueDepths {
				o.Observe(depth, metric.WithAttributes(
					attribute.String("job_type", jobType),
				))
			}
			return nil
		}),
	)
	if err != nil {
		return err
	}

	// Trigger evaluated counter
	triggerEvaluated, err = meter.Int64Counter(
		"customer360.trigger.evaluated",
		metric.WithDescription("Total number of triggers evaluated"),
		metric.WithUnit("{trigger}"),
	)
	if err != nil {
		return err
	}

	// Trigger executed counter
	triggerExecuted, err = meter.Int64Counter(
		"customer360.trigger.executed",
		metric.WithDescription("Total number of trigger executions"),
		metric.WithUnit("{execution}"),
	)
	if err != nil {
		return err
	}

	// Trigger execution duration histogram
	triggerExecutionTime, err = meter.Float64Histogram(
		"customer360.trigger.execution.duration",
		metric.WithDescription("Trigger execution duration in seconds"),
		metric.WithUnit("s"),
		metric.WithExplicitBucketBoundaries(0.01, 0.05, 0.1, 0.5, 1.0, 2.0, 5.0, 10.0),
	)
	if err != nil {
		return err
	}

	// Trigger queue depth gauge
	_, err = meter.Int64ObservableGauge(
		"customer360.trigger.queue_depth",
		metric.WithDescription("Current number of triggers pending evaluation"),
		metric.WithUnit("{trigger}"),
		metric.WithInt64Callback(func(ctx context.Context, o metric.Int64Observer) error {
			triggerQueueDepthLock.RLock()
			defer triggerQueueDepthLock.RUnlock()
			o.Observe(triggerQueueDepth)
			return nil
		}),
	)

	return err
}

// RecordAIJob records a completed AI job.
func RecordAIJob(jobType, status string, duration time.Duration) {
	if !enabled || aiJobProcessed == nil {
		return
	}

	attrs := attribute.NewSet(
		attribute.String("job_type", jobType),
		attribute.String("status", status),
	)

	aiJobProcessed.Add(context.Background(), 1, metric.WithAttributeSet(attrs))
	aiJobProcessingTime.Record(context.Background(), duration.Seconds(), metric.WithAttributeSet(attrs))
}

// ObserveQueueDepth sets the current queue depth for a job type.
func ObserveQueueDepth(jobType string, depth int64) {
	if !enabled {
		return
	}

	queueDepthMutex.Lock()
	defer queueDepthMutex.Unlock()

	if depth == 0 {
		delete(queueDepths, jobType)
	} else {
		queueDepths[jobType] = depth
	}
}

// RecordTriggerEvaluated records a trigger evaluation.
func RecordTriggerEvaluated(triggerID, entityType string, matched bool) {
	if !enabled || triggerEvaluated == nil {
		return
	}

	matchedStr := "false"
	if matched {
		matchedStr = "true"
	}

	attrs := attribute.NewSet(
		attribute.String("trigger_id", triggerID),
		attribute.String("entity_type", entityType),
		attribute.String("matched", matchedStr),
	)

	triggerEvaluated.Add(context.Background(), 1, metric.WithAttributeSet(attrs))
}

// RecordTriggerExecution records a trigger execution.
func RecordTriggerExecution(triggerID, entityType, status string, duration time.Duration) {
	if !enabled || triggerExecuted == nil {
		return
	}

	attrs := attribute.NewSet(
		attribute.String("trigger_id", triggerID),
		attribute.String("entity_type", entityType),
		attribute.String("status", status),
	)

	triggerExecuted.Add(context.Background(), 1, metric.WithAttributeSet(attrs))
	if triggerExecutionTime != nil {
		triggerExecutionTime.Record(context.Background(), duration.Seconds(), metric.WithAttributeSet(attrs))
	}
}

// SetTriggerQueueDepth sets the current number of triggers pending evaluation.
func SetTriggerQueueDepth(depth int64) {
	if !enabled {
		return
	}

	triggerQueueDepthLock.Lock()
	defer triggerQueueDepthLock.Unlock()
	triggerQueueDepth = depth
}
