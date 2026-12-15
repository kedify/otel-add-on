package metric

import (
	"cmp"
	"crypto/sha256"
	"fmt"
	"maps"
	"math"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/collector/pdata/pcommon"

	t "github.com/kedify/otel-add-on/types"
	"github.com/kedify/otel-add-on/util"
)

type ms struct {
	mu                 *sync.RWMutex
	store              *t.Map[string, *t.Map[t.LabelsHash, *t.MetricData]]
	stalePeriodSeconds int
	metricsExporter    *InternalMetrics
	lazySeries         bool
	lazyAggregates     bool
	valIfNotFound      float64
	subscriptions      map[t.MetricName][]t.OperationOverTime
	ha                 *haReadiness
}

func NewMetricStore(cfg *util.Config) t.MemStore {
	m := Metrics()
	m.Init()
	var ha *haReadiness
	if cfg.HAEnabled {
		ha = &haReadiness{warmup: cfg.HAWarmupDuration(), now: time.Now}
		if cfg.HAMakeReadyAfterSeconds > 0 {
			ha.startupDeadline = ha.now().Add(time.Duration(cfg.HAMakeReadyAfterSeconds) * time.Second)
		}
	}
	return ms{
		ha:                 ha,
		mu:                 &sync.RWMutex{},
		store:              &t.Map[string, *t.Map[t.LabelsHash, *t.MetricData]]{},
		stalePeriodSeconds: cfg.MetricStoreRetentionSeconds,
		metricsExporter:    m,
		lazySeries:         cfg.MetricStoreLazySeries,
		lazyAggregates:     cfg.MetricStoreLazyAggregates,
		valIfNotFound:      cfg.MetricStoreValueIfNotFound,
		subscriptions:      map[t.MetricName][]t.OperationOverTime{},
	}
}

// Get returns the float value from the metric store after applying all the search criteria
func (m ms) Get(unescapedName t.MetricName, searchLabels t.LabelMatchers, timeOp t.OperationOverTime, defaultAggregation t.AggregationOverVectors) (float64, t.Found, error) {
	name := escapeName(unescapedName)
	value, found, err := m.get(name, searchLabels, timeOp, defaultAggregation)
	if err == nil {
		m.metricsExporter.SetMetricValue(string(name), fmt.Sprint(searchLabels), string(timeOp), string(defaultAggregation), value)
	}
	return value, found, err
}

func (m ms) get(name t.MetricName, searchLabels t.LabelMatchers, timeOp t.OperationOverTime, vecOp t.AggregationOverVectors) (float64, t.Found, error) {
	if err := checkVectorAggregation(vecOp); err != nil {
		return m.valIfNotFound, false, err
	}
	series, err := m.GetSeries(name, searchLabels, timeOp)
	if err != nil || len(series) == 0 {
		return m.valIfNotFound, false, err
	}
	var value float64
	for i, sample := range series {
		if sample.HistoryError != nil {
			return m.valIfNotFound, false, sample.HistoryError
		}
		value = calculateAggregate(sample.Value, i+1, value, vecOp)
	}
	return value, true, nil
}

// GetSeries snapshots individual matched series after time aggregation.
func (m ms) GetSeries(unescapedName t.MetricName, searchLabels t.LabelMatchers, timeOp t.OperationOverTime) ([]t.Series, error) {
	if err := util.CheckTimeOp(timeOp); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	name := escapeName(unescapedName)
	m.metricsExporter.IncMetricRead(string(name))
	if m.lazySeries || m.lazyAggregates {
		if firstTime := subscribe(m.subscriptions, m.lazyAggregates, name, timeOp); firstTime {
			return nil, nil
		}
	}
	storedMetrics, found := m.store.Load(string(name))
	if !found {
		return nil, nil
	}
	nowTime := time.Now()
	if m.ha != nil {
		nowTime = m.ha.now()
	}
	now := nowTime.Unix()
	var result []t.Series
	storedMetrics.Range(func(key t.LabelsHash, md *t.MetricData) bool {
		if m.isStale(md.LastUpdate, now) {
			storedMetrics.Delete(key)
			return true
		}
		if !searchLabels.Matches(md.Labels) {
			return true
		}
		var historyErr error
		if m.ha != nil {
			historyErr = m.checkHistory(md, timeOp, nowTime)
		}
		if value, found := md.AggregatesOverTime.Load(timeOp); found {
			result = append(result, t.Series{Labels: maps.Clone(md.Labels), Value: value, HistoryError: historyErr})
		}
		return true
	})
	return result, nil
}

// Put stores the t.NewMetricEntry in the metric store and updates the stored aggregates
func (m ms) Put(entry t.NewMetricEntry) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	if m.ha != nil {
		now = m.ha.now()
		if !m.freshHASample(entry, now) {
			return
		}
	}
	name := escapeName(entry.Name)
	if (m.lazySeries || m.lazyAggregates) && len(m.subscriptions[name]) == 0 {
		// nobody has been listening yet
		return
	}
	metrics, _ := m.store.LoadOrStore(string(name), &t.Map[t.LabelsHash, *t.MetricData]{})
	labelsH := hashOfMap(entry.Labels)
	previous, found := metrics.Load(labelsH)
	m.metricsExporter.IncMetricWrite(string(name))
	// Publish a new snapshot so readers of GetStore never see mutations.
	sample := t.ObservedValue{Time: timestampToSeconds(entry.MeasurementTime), Value: entry.MeasurementValue}
	md := &t.MetricData{LastUpdate: sample.Time, LastWrite: now, FirstWrite: now}
	if found {
		md.Labels = previous.Labels
		// A delayed write must not move series expiry backwards or replace
		// fresh data with an already expired sample.
		fresh := !m.isStale(previous.LastUpdate, now.Unix())
		if fresh {
			if m.isStale(sample.Time, now.Unix()) {
				return
			}
			md.LastUpdate = max(previous.LastUpdate, sample.Time)
		}
		if m.ha == nil || fresh {
			md.FirstWrite = previous.FirstWrite
		}
		md.Data = util.Filter(previous.Data, func(val t.ObservedValue) bool {
			return !m.isStale(val.Time, now.Unix())
		})
	} else {
		md.Labels = maps.Clone(entry.Labels)
	}
	md.Data = append(md.Data, sample)

	ops := t.OperationsOverTime()
	if m.lazyAggregates {
		// Lazy aggregates stay zero until a write after both subscription and the first sample.
		for _, op := range ops {
			md.AggregatesOverTime.Store(op, 0)
		}
		ops = m.subscriptions[name]
		if !found {
			ops = nil
		}
	}
	updateAggregatesOverTime(md, ops)
	if m.ha != nil {
		m.observeHA(entry, now)
	}
	metrics.Store(labelsH, md)
	m.store.Store(string(name), metrics)
}

// CollectStale uses receipt time rather than sample time, so old or future-dated
// producer timestamps cannot prematurely expire or indefinitely retain a series.
// Reads do not extend this deadline. Sample retention still uses isStale.
func (m ms) CollectStale(now time.Time, staleAfter time.Duration) int {
	if staleAfter <= 0 {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	removed := 0
	m.store.Range(func(name string, series *t.Map[t.LabelsHash, *t.MetricData]) bool {
		empty := true
		series.Range(func(key t.LabelsHash, md *t.MetricData) bool {
			if now.Sub(md.LastWrite) > staleAfter {
				series.Delete(key)
				removed++
			} else {
				empty = false
			}
			return true
		})
		if empty {
			m.store.Delete(name)
		}
		return true
	})
	if m.ha != nil && removed > 0 {
		m.resetHAIfEmpty()
	}
	return removed
}

func (m ms) IsSubscribed(lazyAggregates bool, name t.MetricName, overTime t.OperationOverTime) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	ops, found := m.subscriptions[escapeName(name)]
	if !lazyAggregates {
		return found
	} else {
		return slices.Contains(ops, overTime)
	}
}

func escapeName(name t.MetricName) t.MetricName {
	return t.MetricName(strings.NewReplacer("/", "_", ".", "_", "-", "_").Replace(string(name)))
}

func subscribe(subscriptions map[t.MetricName][]t.OperationOverTime, lazyAggregates bool, metricName t.MetricName, op t.OperationOverTime) bool {
	if !slices.Contains(subscriptions[metricName], op) {
		if len(subscriptions[metricName]) == 0 {
			subscriptions[metricName] = []t.OperationOverTime{op}
			return true
		} else {
			subscriptions[metricName] = append(subscriptions[metricName], op)
			return lazyAggregates
		}
	}
	return false
}

func checkVectorAggregation(aggregation t.AggregationOverVectors) error {
	switch aggregation {
	case t.VecSum, t.VecAvg, t.VecMin, t.VecMax, t.VecCount:
		return nil
	default:
		return fmt.Errorf("unknown AggregationOverVectors:%s", aggregation)
	}
}

func timestampToSeconds(timestamp pcommon.Timestamp) uint32 {
	if timestamp > 1729508567000000000 { // nanos -> seconds
		return uint32(timestamp / 1e9)
	}
	if timestamp > 1729508567000000 { // micros -> seconds
		return uint32(timestamp / 1e6)
	}
	if timestamp > 1729508567000 { // millis -> seconds
		return uint32(timestamp / 1e3)
	}
	return uint32(timestamp)
}

func hashOfMap(m t.Labels) t.LabelsHash {
	h := sha256.New()
	keys := make([]string, len(m))
	i := 0
	for k := range m {
		keys[i] = k
		i++
	}
	sort.Strings(keys)
	for _, k := range keys {
		v := m[k]
		b := sha256.Sum256([]byte(fmt.Sprintf("%v", k)))
		h.Write(b[:])
		b = sha256.Sum256([]byte(fmt.Sprintf("%v", v)))
		h.Write(b[:])
	}
	return t.LabelsHash(fmt.Sprintf("%x", h.Sum(nil)))
}

func (m ms) isStale(datapoint uint32, now int64) bool {
	return now-int64(m.stalePeriodSeconds) > int64(datapoint)
}

func calculateAggregate(value float64, counter int, accumulator float64, aggregation t.AggregationOverVectors) float64 {
	if counter == 1 {
		if aggregation == t.VecCount {
			return 1
		} else {
			return value
		}
	}
	switch aggregation {
	case t.VecSum:
		return accumulator + value
	case t.VecAvg:
		// calculate the avg on the fly to avoid potential overflows,
		// idea: each number adds 1/count of itself to the final result
		c := float64(counter)
		cMinusOne := float64(counter - 1)
		return ((accumulator / c) * cMinusOne) + (value / c)
	case t.VecMin:
		return math.Min(accumulator, value)
	case t.VecMax:
		return math.Max(accumulator, value)
	case t.VecCount:
		return accumulator + 1
	default:
		panic("unknown aggregation function: " + aggregation)
	}
}

func updateAggregatesOverTime(md *t.MetricData, ops []t.OperationOverTime) {
	needsFullWindow := slices.Contains(ops, t.OpRate) || slices.Contains(ops, t.OpIncrease)
	var counters []t.ObservedValue
	if needsFullWindow || slices.Contains(ops, t.OpIRate) {
		counters = counterSamples(md.Data)
	}
	var rate, increase float64
	if needsFullWindow {
		rate, increase = calculateRateAndIncrease(counters)
	}
	for _, op := range ops {
		var value float64
		switch op {
		case t.OpRate:
			value = rate
		case t.OpIncrease:
			value = increase
		case t.OpIRate:
			value, _ = calculateRateAndIncrease(counters[max(0, len(counters)-2):])
		case t.OpMin, t.OpMax, t.OpAvg:
			for i, sample := range md.Data {
				value = calculateAggregate(sample.Value, i+1, value, t.AggregationOverVectors(op))
			}
		case t.OpCount:
			value = float64(len(md.Data))
		case t.OpCountDistinct:
			value = float64(countDistinct(md.Data))
		case t.OpLastOne:
			value = md.Data[len(md.Data)-1].Value
		default:
			panic("unknown aggregation over time function: " + op)
		}
		md.AggregatesOverTime.Store(op, value)
	}
}

func countDistinct(data []t.ObservedValue) int {
	seen := make(map[float64]struct{}, len(data))
	nanCount := 0
	for _, sample := range data {
		// NaN never equals itself, so a map would count every NaN separately.
		if math.IsNaN(sample.Value) {
			nanCount = 1
			continue
		}
		seen[sample.Value] = struct{}{}
	}
	return len(seen) + nanCount
}

// counterSamples orders counter readings by measurement time, keeping the
// last write per second. The common strictly increasing case needs no copy.
func counterSamples(data []t.ObservedValue) []t.ObservedValue {
	for i := 1; i < len(data); i++ {
		if data[i].Time > data[i-1].Time {
			continue
		}
		// Preserve arrival order and duplicates for the other time operations.
		ordered := slices.Clone(data)
		slices.SortStableFunc(ordered, func(a, b t.ObservedValue) int {
			return cmp.Compare(a.Time, b.Time)
		})
		unique := ordered[:0]
		for j, sample := range ordered {
			if j+1 == len(ordered) || sample.Time != ordered[j+1].Time {
				unique = append(unique, sample)
			}
		}
		return unique
	}
	return data
}

// calculateRateAndIncrease takes distinct, time-ordered samples from counterSamples.
func calculateRateAndIncrease(data []t.ObservedValue) (rate, increase float64) {
	if len(data) < 2 {
		return 0, 0
	}

	timeDelta := float64(data[len(data)-1].Time - data[0].Time)
	prev := data[0].Value
	for i := 1; i < len(data); i++ {
		current := data[i].Value
		if current >= prev {
			increase += current - prev
		} else {
			// Counter reset detected. Treat the current sample as the increase
			// accumulated since the reset back to zero.
			increase += current
		}
		prev = current
	}

	return increase / timeDelta, increase
}

func (m ms) GetStore() *t.Map[string, *t.Map[t.LabelsHash, *t.MetricData]] {
	return m.store
}

// enforce iface impl
var _ t.MemStore = new(ms)
