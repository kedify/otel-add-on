package types

import (
	"time"

	"go.opentelemetry.io/collector/pdata/pcommon"
)

type NewMetricEntry struct {
	// metric name
	Name MetricName `json:"name"`
	// labels further identify the collected data points (introducing new dimensions and storing also metadata) ~ tags
	Labels Labels `json:"labels"`
	// observed value
	MeasurementValue  float64           `json:"measurementValue"`
	MeasurementTime   pcommon.Timestamp `json:"measurementTime"`
	OperationOverTime OperationOverTime
}

type AggregationOverVectors string
type OperationOverTime string
type Stale bool
type Found bool
type MetricName string
type Labels map[string]any
type LabelsHash string
type MetricData struct {
	Labels             Labels                          `json:"labels"`
	Data               []ObservedValue                 `json:"data"`
	AggregatesOverTime Map[OperationOverTime, float64] `json:"aggregatesOverTime"`
	LastUpdate         uint32                          `json:"lastUpdate"`
	// LastWrite tracks receipt time, independently of the producer's timestamp.
	LastWrite time.Time `json:"-"`
	// FirstWrite is retained across snapshots for HA history warmup.
	FirstWrite time.Time `json:"-"`
}

type ObservedValue struct {
	// observed value
	Value float64 `json:"value"`
	// timestamp of last update (in seconds)
	Time uint32 `json:"time"`
}

// Series is one labeled time series after applying OperationOverTime.
type Series struct {
	Labels Labels
	Value  float64
	// HistoryError is checked after applying a selector's labels. An unrelated
	// warming series must not prevent a query for an already-warm series.
	HistoryError error `json:"-"`
}

const (
	// following aggregations can be applied across multiple metric series. This automatically happens if provided
	// set of labels wasn't specific enough to identify just one vector. In which case we first apply the OperationOverTime
	// and then aggregate the resulting values across series.

	// VecSum sums the numbers (if adding a new one, update also checkVectorAggregation)
	VecSum AggregationOverVectors = "sum"
	// VecAvg calculates the mean value
	VecAvg AggregationOverVectors = "avg"
	// VecMin calculates the minimum value
	VecMin AggregationOverVectors = "min"
	// VecMax calculates the max value
	VecMax AggregationOverVectors = "max"
	// VecCount calculates the number of occurrences
	VecCount AggregationOverVectors = "count"

	// following operations can be applied on one time series vector that was captured over time
	// returning just one number

	// OpLastOne returns the last measured value
	OpLastOne OperationOverTime = "last_one"

	// OpRate averages counter growth per second across the retained samples.
	OpRate OperationOverTime = "rate"
	// OpIRate measures counter growth per second between the newest distinct timestamps.
	OpIRate OperationOverTime = "irate"
	// OpIncrease sums observed counter growth, accounting for resets as both rates do.
	OpIncrease OperationOverTime = "increase"
	// OpCount counts all retained samples, including repeated values.
	OpCount OperationOverTime = "count"
	// OpCountDistinct counts distinct values among the retained samples.
	OpCountDistinct OperationOverTime = "count_distinct"
	OpAvg           OperationOverTime = "avg"
	OpMin           OperationOverTime = "min"
	OpMax           OperationOverTime = "max"

	// when adding new AggregationOverVectors or OperationOverTime, don't forget to change also ValidatingAdmissionPolicy
)

// OperationsOverTime lists the operations accepted by queries and computed in eager mode.
func OperationsOverTime() []OperationOverTime {
	return []OperationOverTime{OpLastOne, OpRate, OpIRate, OpIncrease, OpCount, OpCountDistinct, OpAvg, OpMin, OpMax}
}

type MemStore interface {
	// Get retrieves the latest value from the in-memory metric store
	Get(MetricName, LabelMatchers, OperationOverTime, AggregationOverVectors) (float64, Found, error)

	// GetSeries retrieves individual matching series without a not-found fallback.
	// In lazy modes, the first read subscribes the metric and returns no series.
	// HA history validity is attached to each Series for checking after selection.
	GetSeries(MetricName, LabelMatchers, OperationOverTime) ([]Series, error)

	// Put stores the value
	Put(NewMetricEntry)

	// CollectStale removes series with no writes for longer than staleAfter,
	// including series whose metric family is never read. It returns the count removed.
	CollectStale(now time.Time, staleAfter time.Duration) int

	// GetStore returns the internal storage
	GetStore() *Map[string, *Map[LabelsHash, *MetricData]]

	// IsSubscribed returns true if anyone has called Get for this metric before
	IsSubscribed(bool, MetricName, OperationOverTime) bool
}

type Parser interface {
	// Parse compiles and type-checks the metric expression.
	Parse(string) (Query, error)
}

// Query is an immutable compiled metric expression, safe to evaluate concurrently.
type Query interface {
	MetricNames() []MetricName
	Evaluate(MemStore, OperationOverTime) (float64, Found, error)
}
