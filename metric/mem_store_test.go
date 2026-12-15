package metric

import (
	"fmt"
	"math"
	"runtime/debug"
	"testing"
	"time"

	"go.opentelemetry.io/collector/pdata/pcommon"

	ty "github.com/kedify/otel-add-on/types"
	"github.com/kedify/otel-add-on/util"
)

const (
	Eps                = .001
	DefaultNotFoundVal = 0.
)

func TestMemStorePutOneAndGetOne(t *testing.T) {
	// setup
	ms := newMetricStore(5, false, false)
	ms.Put(ty.NewMetricEntry{
		Name:             "metric1",
		MeasurementTime:  pcommon.Timestamp(time.Now().Unix()),
		MeasurementValue: 42.,
		Labels: map[string]any{
			"a": "1",
			"b": "2",
		},
	})

	// check
	val, found, err := getWithLabels(ms, "metric1", map[string]any{"b": "2", "a": "1"}, ty.OpLastOne, ty.VecSum)
	assertMetricFound(t, val, found, err, 42.)
}

func TestMemStoreEscapeMetrics(t *testing.T) {
	// setup
	ms := newMetricStore(5, false, false)
	ms.Put(ty.NewMetricEntry{
		Name:             "metric/one",
		MeasurementTime:  pcommon.Timestamp(time.Now().Unix()),
		MeasurementValue: 42.,
		Labels: map[string]any{
			"a": "1",
			"b": "2",
		},
	})
	ms.Put(ty.NewMetricEntry{
		Name:             "metric.two",
		MeasurementTime:  pcommon.Timestamp(time.Now().Unix()),
		MeasurementValue: 43.,
		Labels: map[string]any{
			"a": "2",
		},
	})

	// checks
	val1, found1, err1 := getWithLabels(ms, "metric_one", map[string]any{"b": "2", "a": "1"}, ty.OpLastOne, ty.VecSum)
	assertMetricFound(t, val1, found1, err1, 42.)
	val2, found2, err2 := getWithLabels(ms, "metric.one", map[string]any{"b": "2", "a": "1"}, ty.OpLastOne, ty.VecSum)
	assertMetricFound(t, val2, found2, err2, 42.)
	val3, found3, err3 := getWithLabels(ms, "metric_two", map[string]any{"a": "2"}, ty.OpLastOne, ty.VecSum)
	assertMetricFound(t, val3, found3, err3, 43.)
}

func TestMemStoreErr(t *testing.T) {
	// setup
	ms := newMetricStore(5, false, false)
	ms.Put(ty.NewMetricEntry{
		Name:             "metric1",
		MeasurementTime:  pcommon.Timestamp(time.Now().Unix()),
		MeasurementValue: 42.,
		Labels: map[string]any{
			"a": "1",
			"b": "2",
		},
	})

	// check
	_, _, err1 := getWithLabels(ms, "metric1", map[string]any{"b": "2", "a": "1"}, ty.OpLastOne+"_typo", ty.VecSum)
	assertMetricErr(t, err1)
	_, _, err2 := getWithLabels(ms, "metric1", map[string]any{"b": "2", "a": "1"}, ty.OpLastOne, "typo_"+ty.VecSum)
	assertMetricErr(t, err2)
}

func TestMemStoreGetNotFound(t *testing.T) {
	// setup
	ms := newMetricStore(5, false, false)
	ms.Put(ty.NewMetricEntry{
		Name:             "metric1",
		MeasurementTime:  pcommon.Timestamp(time.Now().Unix()),
		MeasurementValue: 42.,
		Labels: map[string]any{
			"a": "1",
			"b": "2",
		},
	})

	// check
	val1, found1, err1 := getWithLabels(ms, "metric-404", map[string]any{"b": "2", "a": "1"}, ty.OpLastOne, ty.VecSum)
	assertMetricNotFound(t, val1, found1, err1)
	if found1 {
		t.Errorf("expected: [false], got: [%v]", bool(found1))
	}

	val2, found2, err2 := getWithLabels(ms, "metric-1", map[string]any{"bb": "2", "a": "1"}, ty.OpLastOne, ty.VecSum)
	assertMetricNotFound(t, val2, found2, err2)

	val3, found3, err3 := getWithLabels(ms, "metric-1", map[string]any{"bb": "2", "a": "1", "c": "3"}, ty.OpLastOne, ty.VecSum)
	assertMetricNotFound(t, val3, found3, err3)

	val4, found4, err4 := getWithLabels(ms, "metric-1", map[string]any{}, ty.OpLastOne, ty.VecSum)
	assertMetricNotFound(t, val4, found4, err4)
}

func TestMemStoreGetNotFoundCustomVal(t *testing.T) {
	// setup
	ms := NewMetricStore(&util.Config{MetricStoreRetentionSeconds: 5, MetricStoreValueIfNotFound: 42.})
	ms.Put(ty.NewMetricEntry{
		Name:             "metric1",
		MeasurementTime:  pcommon.Timestamp(time.Now().Unix()),
		MeasurementValue: 42.,
		Labels: map[string]any{
			"a": "1",
			"b": "2",
		},
	})

	// check
	val, found, err := getWithLabels(ms, "nometric-404", map[string]any{"b": "2", "a": "1"}, ty.OpLastOne, ty.VecSum)
	assertMetric(t, val, found, err, 42., false, nil)
	if found {
		t.Errorf("expected: [false], got: [%v]", bool(found))
	}
}

func TestMemStoreOperationLastOne(t *testing.T) {
	// setup
	ms := newMetricStore(5, false, false)
	ms.Put(ty.NewMetricEntry{
		Name:             "metric1",
		MeasurementTime:  pcommon.Timestamp(time.Now().Unix() - 1),
		MeasurementValue: 42.,
		Labels: map[string]any{
			"a": "1",
			"b": "2",
		},
	})
	ms.Put(ty.NewMetricEntry{
		Name:             "metric1",
		MeasurementTime:  pcommon.Timestamp(time.Now().Unix()),
		MeasurementValue: 45.,
		Labels: map[string]any{
			"a": "1",
			"b": "2",
		},
	})

	// check
	val, found, err := getWithLabels(ms, "metric1", map[string]any{"b": "2", "a": "1"}, ty.OpLastOne, ty.VecSum)
	assertMetricFound(t, val, found, err, 45.)
}

func TestMemStorePutTwoAndGetTwo(t *testing.T) {
	// setup
	ms := newMetricStore(5, false, false)
	ms.Put(ty.NewMetricEntry{
		Name:             "metric1",
		MeasurementTime:  pcommon.Timestamp(time.Now().Unix() - 1),
		MeasurementValue: 42.,
		Labels: map[string]any{
			"a": "1",
			"b": "2",
		},
	})
	ms.Put(ty.NewMetricEntry{
		Name:             "metric2",
		MeasurementTime:  pcommon.Timestamp(time.Now().Unix()),
		MeasurementValue: 45.,
		Labels: map[string]any{
			"aa": "10",
			"bb": "20",
		},
	})

	// check
	val1, found1, err1 := getWithLabels(ms, "metric1", map[string]any{"b": "2", "a": "1"}, ty.OpLastOne, ty.VecSum)
	assertMetricFound(t, val1, found1, err1, 42.)

	val2, found2, err2 := getWithLabels(ms, "metric2", map[string]any{"bb": "20", "aa": "10"}, ty.OpLastOne, ty.VecSum)
	assertMetricFound(t, val2, found2, err2, 45.)
}

func TestMemStoreSumAcrossDifferentMetrics(t *testing.T) {
	// setup
	ms := newMetricStore(5, false, false)
	ms.Put(ty.NewMetricEntry{
		Name:             "metric1",
		MeasurementTime:  pcommon.Timestamp(time.Now().Unix() - 1),
		MeasurementValue: 1.,
		Labels: map[string]any{
			"a": "1",
			"b": "1",
			"c": "1",
		},
	})
	ms.Put(ty.NewMetricEntry{
		Name:             "metric1",
		MeasurementTime:  pcommon.Timestamp(time.Now().Unix()),
		MeasurementValue: 2.,
		Labels: map[string]any{
			"a": "1",
			"b": "2",
			"c": "1",
		},
	})
	ms.Put(ty.NewMetricEntry{
		Name:             "metric1",
		MeasurementTime:  pcommon.Timestamp(time.Now().Unix()),
		MeasurementValue: 3.,
		Labels: map[string]any{
			"a": "1",
			"b": "3",
			"c": "2",
		},
	})
	ms.Put(ty.NewMetricEntry{
		Name:             "metric1",
		MeasurementTime:  pcommon.Timestamp(time.Now().Unix()),
		MeasurementValue: 4.,
		Labels: map[string]any{
			"a": "1",
			"b": "4",
			"c": "2",
		},
	})
	ms.Put(ty.NewMetricEntry{
		Name:             "metric2",
		MeasurementTime:  pcommon.Timestamp(time.Now().Unix()),
		MeasurementValue: 5.,
		Labels: map[string]any{
			"a": "1",
			"b": "4",
			"c": "2",
		},
	})

	// check
	val1, found1, err1 := getWithLabels(ms, "metric1", map[string]any{"a": "1", "c": "1"}, ty.OpLastOne, ty.VecSum)
	assertMetricFound(t, val1, found1, err1, 3.)

	val2, found2, err2 := getWithLabels(ms, "metric1", map[string]any{"a": "1", "c": "2"}, ty.OpLastOne, ty.VecSum)
	assertMetricFound(t, val2, found2, err2, 7.)

	val3, found3, err3 := getWithLabels(ms, "metric1", map[string]any{"a": "1"}, ty.OpLastOne, ty.VecSum)
	assertMetricFound(t, val3, found3, err3, 10.)
}

func TestMemStoreAvg(t *testing.T) {
	// setup
	ms := newMetricStore(5, false, false)
	ms.Put(ty.NewMetricEntry{
		Name:             "metric1",
		MeasurementTime:  pcommon.Timestamp(time.Now().Unix() - 1),
		MeasurementValue: 1.,
		Labels: map[string]any{
			"a": "1",
			"b": "1",
			"c": "1",
		},
	})
	ms.Put(ty.NewMetricEntry{
		Name:             "metric1",
		MeasurementTime:  pcommon.Timestamp(time.Now().Unix()),
		MeasurementValue: 2.,
		Labels: map[string]any{
			"a": "1",
			"b": "2",
			"c": "1",
		},
	})
	ms.Put(ty.NewMetricEntry{
		Name:             "metric1",
		MeasurementTime:  pcommon.Timestamp(time.Now().Unix()),
		MeasurementValue: 3.,
		Labels: map[string]any{
			"a": "1",
			"b": "3",
			"c": "2",
		},
	})
	ms.Put(ty.NewMetricEntry{
		Name:             "metric1",
		MeasurementTime:  pcommon.Timestamp(time.Now().Unix()),
		MeasurementValue: 4.,
		Labels: map[string]any{
			"a": "1",
			"b": "4",
			"c": "2",
		},
	})
	ms.Put(ty.NewMetricEntry{
		Name:             "metric2",
		MeasurementTime:  pcommon.Timestamp(time.Now().Unix()),
		MeasurementValue: 5.,
		Labels: map[string]any{
			"a": "1",
			"b": "4",
			"c": "2",
		},
	})

	// check
	val1, found1, err1 := getWithLabels(ms, "metric1", map[string]any{"a": "1", "c": "1"}, ty.OpLastOne, ty.VecAvg)
	assertMetricFound(t, val1, found1, err1, 1.5)

	val2, found2, err2 := getWithLabels(ms, "metric1", map[string]any{"a": "1", "c": "2"}, ty.OpLastOne, ty.VecAvg)
	assertMetricFound(t, val2, found2, err2, 3.5)

	val3, found3, err3 := getWithLabels(ms, "metric1", map[string]any{"a": "1"}, ty.OpLastOne, ty.VecAvg)
	assertMetricFound(t, val3, found3, err3, 2.5)
}

func TestMemStoreMinMax(t *testing.T) {
	// setup
	ms := newMetricStore(5, false, false)
	ms.Put(ty.NewMetricEntry{
		Name:             "metric1",
		MeasurementTime:  pcommon.Timestamp(time.Now().Unix() - 1),
		MeasurementValue: 1.,
		Labels: map[string]any{
			"a": "1",
			"b": "1",
			"c": "1",
		},
	})
	ms.Put(ty.NewMetricEntry{
		Name:             "metric1",
		MeasurementTime:  pcommon.Timestamp(time.Now().Unix()),
		MeasurementValue: 2.,
		Labels: map[string]any{
			"a": "1",
			"b": "2",
			"c": "1",
		},
	})
	ms.Put(ty.NewMetricEntry{
		Name:             "metric1",
		MeasurementTime:  pcommon.Timestamp(time.Now().Unix()),
		MeasurementValue: 3.,
		Labels: map[string]any{
			"a": "1",
			"b": "3",
			"c": "2",
		},
	})
	ms.Put(ty.NewMetricEntry{
		Name:             "metric1",
		MeasurementTime:  pcommon.Timestamp(time.Now().Unix()),
		MeasurementValue: 4.,
		Labels: map[string]any{
			"a": "1",
			"b": "4",
			"c": "2",
		},
	})
	ms.Put(ty.NewMetricEntry{
		Name:             "metric2",
		MeasurementTime:  pcommon.Timestamp(time.Now().Unix()),
		MeasurementValue: 5.,
		Labels: map[string]any{
			"a": "1",
			"b": "4",
			"c": "2",
		},
	})

	// check
	val1, found1, err1 := getWithLabels(ms, "metric1", map[string]any{"a": "1", "c": "1"}, ty.OpLastOne, ty.VecMin)
	assertMetricFound(t, val1, found1, err1, 1.)

	val2, found2, err2 := getWithLabels(ms, "metric1", map[string]any{"a": "1", "c": "2"}, ty.OpLastOne, ty.VecMin)
	assertMetricFound(t, val2, found2, err2, 3.)

	val3, found3, err3 := getWithLabels(ms, "metric1", map[string]any{"a": "1"}, ty.OpLastOne, ty.VecMin)
	assertMetricFound(t, val3, found3, err3, 1.)

	val4, found4, err4 := getWithLabels(ms, "metric1", map[string]any{"a": "1"}, ty.OpLastOne, ty.VecMax)
	assertMetricFound(t, val4, found4, err4, 4.)
}

func TestMemStoreAvgOverTime(t *testing.T) {
	// setup
	ms := newMetricStore(60, false, false)
	labels := map[string]any{
		"a": "1",
	}
	name := "m3t/r1c"
	setupMetrics(ms, name, 10, labels, 1., 2., 3., 4., 5.)
	val, found, err := getWithLabels(ms, ty.MetricName(name), labels, ty.OpAvg, ty.VecSum)
	assertMetricFound(t, val, found, err, 3.)
}

func TestMemStoreAvgOverTimeStale(t *testing.T) {
	// setup
	ms := newMetricStore(25, false, false)
	labels := map[string]any{
		"a": "1",
	}
	name := "m3t/r1c"
	setupMetrics(ms, name, 10, labels, 1., 2., 3., 4., 5.)
	val, found, err := getWithLabels(ms, ty.MetricName(name), labels, ty.OpAvg, ty.VecSum)
	assertMetricFound(t, val, found, err, 4.5)
}

func TestMemStoreMinOverTime(t *testing.T) {
	// setup
	ms := newMetricStore(60, false, false)
	labels := map[string]any{
		"a": "1",
	}
	name := "m3t/r1c"
	setupMetrics(ms, name, 10, labels, 99., 2., 1., 4., 5.)
	val, found, err := getWithLabels(ms, ty.MetricName(name), labels, ty.OpMin, ty.VecSum)
	assertMetricFound(t, val, found, err, 1.)
}

func TestMemStoreLastOneOverTime(t *testing.T) {
	// setup
	ms := newMetricStore(60, false, false)
	labels := map[string]any{
		"a": "1",
	}
	name := "m3t/r1c"
	setupMetrics(ms, name, 10, labels, 99., 2., 1., 4., 5.)
	val, found, err := getWithLabels(ms, ty.MetricName(name), labels, ty.OpLastOne, ty.VecSum)
	assertMetricFound(t, val, found, err, 5.)
}

func TestMemStoreMinOverTimeStale(t *testing.T) {
	// setup
	ms := newMetricStore(35, false, false)
	labels := map[string]any{
		"a": "1",
	}
	name := "m3t/r1c"
	setupMetrics(ms, name, 10, labels, 1., 2., 3., 4., 5.)
	val, found, err := getWithLabels(ms, ty.MetricName(name), labels, ty.OpMin, ty.VecSum)
	assertMetricFound(t, val, found, err, 3.)
}

func TestMemStoreCountsOverTime(t *testing.T) {
	// setup
	ms := newMetricStore(80, false, false)
	labels := map[string]any{
		"a": "1",
	}
	name := "m3t/r1c"
	setupMetrics(ms, name, 10, labels, 1., 2., 3., 4., 5., 6.)
	val, found, err := getWithLabels(ms, ty.MetricName(name), labels, ty.OpCount, ty.VecSum)
	assertMetricFound(t, val, found, err, 6.)
}

func TestMemStoreCountDistinctOverTime(t *testing.T) {
	for _, tt := range []struct {
		name        string
		stepSeconds int64
		values      []float64
		want        float64
	}{
		{"one sample", 1, []float64{42}, 1},
		{"repeated values", 1, []float64{3, 2, 1, 6, 3, 2, 3}, 4},
		{"same timestamp", 0, []float64{-1.5, 2, -1.5, 2.001}, 3},
		{"expired first value", 10, []float64{99, 1, 2, 1, 2}, 2},
		{"signed zeros and NaNs", 1, []float64{0, math.Copysign(0, -1), math.NaN(), math.NaN()}, 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			store := newMetricStore(45, false, false)
			setupMetrics(store, "reading", tt.stepSeconds, nil, tt.values...)
			assertMetricFoundAndEqualTo(t, store, "reading", nil, ty.OpCountDistinct, ty.VecSum, tt.want)
		})
	}
}

func TestMemStoreRateOverTime1(t *testing.T) {
	// setup
	ms := newMetricStore(200, false, false)
	labels := map[string]any{
		"a": "1",
	}
	name := "m3t/r1c"
	setupMetrics(ms, name, 10, labels, 0., 10., 20., 30., 40., 50., 60.)
	val, found, err := getWithLabels(ms, ty.MetricName(name), labels, ty.OpRate, ty.VecSum)
	assertMetricFound(t, val, found, err, 1.)
}

func TestMemStoreRateOverTime2(t *testing.T) {
	// setup
	ms := newMetricStore(200, false, false)
	labels := map[string]any{
		"a": "1",
	}
	name := "m3t/r1c"
	setupMetrics(ms, name, 20, labels, 0., 10., 20., 30., 40., 50., 60., 70.)
	val, found, err := getWithLabels(ms, ty.MetricName(name), labels, ty.OpRate, ty.VecSum)
	assertMetricFound(t, val, found, err, .5)
}

func TestMemStoreRateOverTime3(t *testing.T) {
	// setup
	ms := newMetricStore(200, false, false)
	labels := map[string]any{
		"a": "1",
	}
	name := "m3t/r1c"
	setupMetrics(ms, name, 10, labels, 10., 30., 50., 70., 90., 110.)
	val, found, err := getWithLabels(ms, ty.MetricName(name), labels, ty.OpRate, ty.VecSum)
	assertMetricFound(t, val, found, err, 2.)
}

func TestMemStoreRateOverTime4(t *testing.T) {
	// setup
	ms := newMetricStore(500, false, false)
	labels := map[string]any{
		"a": "1",
	}
	name := "m3t/r1c"
	setupMetrics(ms, name, 30, labels, 0., 100., 200., 300., 400., 500.)
	val, found, err := getWithLabels(ms, ty.MetricName(name), labels, ty.OpRate, ty.VecSum)
	assertMetricFound(t, val, found, err, 3.333)
}

func TestMemStoreRateOverTimeForgetOld(t *testing.T) {
	// setup
	ms := newMetricStore(60, false, false)
	labels := map[string]any{
		"a": "1",
	}
	name := "m3t/r1c"
	setupMetrics(ms, name, 10, labels, 0., 100., 300., 310., 320., 330., 340., 350.)
	val, found, err := getWithLabels(ms, ty.MetricName(name), labels, ty.OpRate, ty.VecSum)
	assertMetricFound(t, val, found, err, 1.)
}

func TestMemStoreRateOverTimeCounterReset(t *testing.T) {
	// setup
	ms := newMetricStore(200, false, false)
	labels := map[string]any{
		"a": "1",
	}
	name := "m3t/r1c"
	setupMetrics(ms, name, 10, labels, 1., 3., 4., 6., 7., 9., 10., 0., 1.)

	// check
	val, found, err := getWithLabels(ms, ty.MetricName(name), labels, ty.OpRate, ty.VecSum)
	assertMetricFound(t, val, found, err, .125)
}

func TestMemStoreCounterOperations(t *testing.T) {
	type sample struct {
		ageSeconds int64
		value      float64
	}
	for _, tt := range []struct {
		name                  string
		samples               []sample
		rate, irate, increase float64
	}{
		{"one sample", []sample{{0, 10}}, 0, 0, 0},
		{"recent spike", []sample{{10, 10}, {2, 14}, {0, 30}}, 2, 8, 20},
		{"idle after spike", []sample{{10, 10}, {2, 30}, {0, 30}}, 2, 0, 20},
		{"multiple resets", []sample{{10, 8}, {8, 12}, {6, 3}, {2, 10}, {0, 1}}, 1.5, 0.5, 15},
		{"duplicate timestamps", []sample{{0, 10}, {0, 20}}, 0, 0, 0},
		{"reversed timestamps with reset", []sample{{0, 10}, {1, 20}}, 10, 10, 10},
		{"redelivered last sample", []sample{{10, 10}, {0, 20}, {0, 20}}, 1, 1, 10},
		{"last write per second", []sample{{5, 5}, {5, 10}, {0, 15}, {0, 25}}, 3, 3, 15},
		{"late middle sample", []sample{{10, 10}, {0, 30}, {2, 14}}, 2, 8, 20},
		{"late reset", []sample{{10, 10}, {0, 8}, {2, 2}, {5, 14}}, 1.2, 3, 12},
		{"expired prefix", []sample{{120, 1}, {5, 15}, {0, 25}}, 2, 2, 10},
		{"expired predecessor", []sample{{120, 1}, {0, 25}}, 0, 0, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			store := newMetricStore(60, false, false)
			now := time.Now().Unix()
			for _, s := range tt.samples {
				store.Put(ty.NewMetricEntry{
					Name: "requests", MeasurementTime: pcommon.Timestamp(now - s.ageSeconds), MeasurementValue: s.value,
				})
			}
			assertMetricFoundAndEqualTo(t, store, "requests", nil, ty.OpRate, ty.VecSum, tt.rate)
			assertMetricFoundAndEqualTo(t, store, "requests", nil, ty.OpIRate, ty.VecSum, tt.irate)
			assertMetricFoundAndEqualTo(t, store, "requests", nil, ty.OpIncrease, ty.VecSum, tt.increase)
		})
	}
}

func TestCounterOperationsOutOfOrder(t *testing.T) {
	for _, lazy := range []bool{false, true} {
		t.Run(fmt.Sprintf("lazy=%t", lazy), func(t *testing.T) {
			store := newMetricStore(60, lazy, lazy)
			if lazy {
				for _, op := range []ty.OperationOverTime{ty.OpIRate, ty.OpRate, ty.OpIncrease, ty.OpCount, ty.OpLastOne} {
					assertNotThere(t, store, "requests", nil, op, ty.VecSum)
				}
			}
			now := time.Now().Unix()
			put := func(age int64, value float64) {
				store.Put(ty.NewMetricEntry{
					Name: "requests", MeasurementTime: pcommon.Timestamp(now - age), MeasurementValue: value,
				})
			}
			put(10, 10)
			put(0, 30)
			put(2, 14) // A late sample can be the new predecessor.
			assertMetricFoundAndEqualTo(t, store, "requests", nil, ty.OpIRate, ty.VecSum, 8)
			put(2, 18)
			put(6, 12) // Older than both selected samples.
			assertMetricFoundAndEqualTo(t, store, "requests", nil, ty.OpIRate, ty.VecSum, 6)
			put(120, 1) // An expired delivery must not evict the fresh pair.
			assertMetricFoundAndEqualTo(t, store, "requests", nil, ty.OpIRate, ty.VecSum, 6)
			assertMetricFoundAndEqualTo(t, store, "requests", nil, ty.OpRate, ty.VecSum, 2)
			assertMetricFoundAndEqualTo(t, store, "requests", nil, ty.OpIncrease, ty.VecSum, 20)
			// Only counters use time ordering and collapse duplicate seconds.
			assertMetricFoundAndEqualTo(t, store, "requests", nil, ty.OpCount, ty.VecSum, 5)
			assertMetricFoundAndEqualTo(t, store, "requests", nil, ty.OpLastOne, ty.VecSum, 12)
		})
	}
}

func TestMemStoreSumOverAverages(t *testing.T) {
	// setup
	ms := newMetricStore(60, false, false)
	labels1 := map[string]any{
		"a": "1",
		"b": "2",
	}
	labels2 := map[string]any{
		"a": "1",
		"b": "3",
	}
	name1 := "m3t/r1c"
	setupMetrics(ms, name1, 1, labels1, 1., 2., 3., 4., 5., 6.) // avg is 3.5
	setupMetrics(ms, name1, 1, labels2, 2., 2., 2., 4., 2., 2.) // avg is 2.333
	setupMetrics(ms, "noise", 1, labels2, 1., 2., 3., 4., 5.)   // this shouldn't be included
	val, found, err := getWithLabels(ms, ty.MetricName(name1), map[string]any{
		"a": "1",
	}, ty.OpAvg, ty.VecSum)
	assertMetricFound(t, val, found, err, 3.5+2.333)
}

func TestMemStoreCount(t *testing.T) {
	// setup
	ms := newMetricStore(60, false, false)
	labels1 := map[string]any{
		"a": "1",
		"b": "2",
	}
	labels2 := map[string]any{
		"a": "1",
		"b": "3",
	}
	labels3 := map[string]any{
		"a": "1",
		"b": "4",
	}
	labels4 := map[string]any{
		"a": "2",
		"b": "2",
	}
	name1 := "metric_name"
	setupMetrics(ms, name1, 1, labels1, 1., 2.)
	setupMetrics(ms, name1, 1, labels2, 1., 2., 3.)
	setupMetrics(ms, name1, 1, labels3, 1., 2., 3., 4.)
	setupMetrics(ms, name1, 1, labels4, 1., 2., 3., 4., 5.)
	setupMetrics(ms, "noise", 1, labels2, 1., 2., 3., 4., 5.) // this shouldn't be included
	val1, found1, err1 := getWithLabels(ms, ty.MetricName(name1), map[string]any{
		"a": "1",
	}, ty.OpAvg, ty.VecCount)
	assertMetricFound(t, val1, found1, err1, 3.)

	val2, found2, err2 := getWithLabels(ms, ty.MetricName(name1), map[string]any{
		"b": "2",
	}, ty.OpAvg, ty.VecCount)
	assertMetricFound(t, val2, found2, err2, 2.)
	val3, found3, err3 := getWithLabels(ms, ty.MetricName(name1), map[string]any{}, ty.OpAvg, ty.VecCount)
	assertMetricFound(t, val3, found3, err3, 4.)
	val4, found4, err4 := getWithLabels(ms, ty.MetricName(name1), map[string]any{
		"a": "1",
		"b": "2",
	}, ty.OpAvg, ty.VecCount)
	assertMetricFound(t, val4, found4, err4, 1.)
}

func setupMetrics(store ty.MemStore, name string, secondsStep int64, labels map[string]any, vals ...float64) {
	now := time.Now().Unix()
	for i, v := range vals {
		store.Put(ty.NewMetricEntry{
			Name:             ty.MetricName(name),
			MeasurementTime:  pcommon.Timestamp(now - int64(len(vals))*secondsStep + int64(i)*secondsStep),
			MeasurementValue: v,
			Labels:           labels,
		})
	}
}

func setupMetricsWithNow(store ty.MemStore, now int64, name string, secondsStep int64, labels map[string]any, vals ...float64) {
	for i, v := range vals {
		store.Put(ty.NewMetricEntry{
			Name:             ty.MetricName(name),
			MeasurementTime:  pcommon.Timestamp(now - int64(len(vals))*secondsStep + int64(i)*secondsStep),
			MeasurementValue: v,
			Labels:           labels,
		})
	}
}

func assertMetric(t *testing.T, val float64, found ty.Found, err error, expectedVal float64, expectedFound bool, expectedErr error) {
	if err != expectedErr || bool(found) != expectedFound || !equalsFloat(val, expectedVal) {
		t.Errorf("expected: [%f, %v, %v], got: [%f, %v, %v]", expectedVal, expectedFound, expectedErr, val, found, err)
		t.Log(string(debug.Stack()))
	}
}

func assertMetricNotFound(t *testing.T, val float64, found ty.Found, err error) {
	assertMetric(t, val, found, err, DefaultNotFoundVal, false, nil)
}

func assertMetricFound(t *testing.T, val float64, found ty.Found, err error, expectedVal float64) {
	assertMetric(t, val, found, err, expectedVal, true, nil)
}

func assertMetricFoundAndEqualTo(t *testing.T, ms ty.MemStore, name string, labels map[string]any, opTime ty.OperationOverTime, opVec ty.AggregationOverVectors, expectedVal float64) {
	val, found, err := getWithLabels(ms, ty.MetricName(name), labels, opTime, opVec)
	assertMetricFound(t, val, found, err, expectedVal)
}

func assertNotThere(t *testing.T, ms ty.MemStore, name string, labels map[string]any, opTime ty.OperationOverTime, opVec ty.AggregationOverVectors) {
	val, found, err := getWithLabels(ms, ty.MetricName(name), labels, opTime, opVec)
	assertMetricNotFound(t, val, found, err)
}

func assertMetricErr(t *testing.T, err error) {
	if err == nil {
		t.Errorf("expected: [err], got: [%v]", err)
		t.Log(string(debug.Stack()))
	}
}

func equalsFloat(a, b float64) bool {
	return math.Abs(a-b) < Eps
}

func newMetricStore(metricStoreRetentionSeconds int, lazySeries, lazyAggregates bool) ty.MemStore {
	return NewMetricStore(&util.Config{
		MetricStoreRetentionSeconds: metricStoreRetentionSeconds,
		MetricStoreLazySeries:       lazySeries,
		MetricStoreLazyAggregates:   lazyAggregates,
	})
}

// getWithLabels keeps the existing store fixtures expressed as equality labels.
func getWithLabels(store ty.MemStore, name ty.MetricName, labels ty.Labels, timeOp ty.OperationOverTime, vecOp ty.AggregationOverVectors) (float64, ty.Found, error) {
	matchers := make(ty.LabelMatchers, 0, len(labels))
	for name, value := range labels {
		matchers = append(matchers, ty.LabelMatcher{Name: name, Operator: ty.MatchEqual, Value: fmt.Sprint(value)})
	}
	return store.Get(name, matchers, timeOp, vecOp)
}

func TestMemStoreAllMatchingSeriesStale(t *testing.T) {
	// setup
	ms := newMetricStore(60, false, false)
	now := time.Now().Unix()
	for _, s := range []struct {
		labels map[string]any
		age    int64
	}{
		{map[string]any{"queue": "orders", "pod": "p1"}, 120},
		{map[string]any{"queue": "orders", "pod": "p2"}, 120},
		{map[string]any{"queue": "payments", "pod": "p3"}, 0},
	} {
		ms.Put(ty.NewMetricEntry{
			Name:             "queue_depth",
			MeasurementTime:  pcommon.Timestamp(now - s.age),
			MeasurementValue: 42.,
			Labels:           s.labels,
		})
	}

	// check: the metric name is still fresh via "payments", but every "orders" series is stale
	assertNotThere(t, ms, "queue_depth", map[string]any{"queue": "orders"}, ty.OpLastOne, ty.VecSum)
	assertNotThere(t, ms, "queue_depth", map[string]any{"queue": "orders", "pod": "p1"}, ty.OpLastOne, ty.VecSum)
	assertMetricFoundAndEqualTo(t, ms, "queue_depth", map[string]any{"queue": "payments"}, ty.OpLastOne, ty.VecSum, 42.)
}

func TestMemStoreSomeMatchingSeriesStale(t *testing.T) {
	// setup
	ms := newMetricStore(60, false, false)
	now := time.Now().Unix()
	ms.Put(ty.NewMetricEntry{
		Name:             "queue_depth",
		MeasurementTime:  pcommon.Timestamp(now - 120),
		MeasurementValue: 100.,
		Labels:           map[string]any{"queue": "orders", "pod": "p1"},
	})
	ms.Put(ty.NewMetricEntry{
		Name:             "queue_depth",
		MeasurementTime:  pcommon.Timestamp(now),
		MeasurementValue: 7.,
		Labels:           map[string]any{"queue": "orders", "pod": "p2"},
	})

	// check: only the fresh series contributes
	assertMetricFoundAndEqualTo(t, ms, "queue_depth", map[string]any{"queue": "orders"}, ty.OpLastOne, ty.VecSum, 7.)
}
