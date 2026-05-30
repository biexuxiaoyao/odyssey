package metrics

import (
	"testing"
)

func collectPoints(c interface{ Collect() []MetricPoint }) []MetricPoint {
	return c.Collect()
}

func describe(c interface{ Describe() []MetricDesc }) []MetricDesc {
	return c.Describe()
}

func TestCounter(t *testing.T) {
	c := NewCounter("test_counter", "test counter").(*memoryCounter)
	c.Inc()
	c.Inc()
	c.Add(3)
	points := collectPoints(c)
	if len(points) != 1 {
		t.Fatalf("expected 1 point, got %d", len(points))
	}
	if points[0].Value != 5 {
		t.Fatalf("expected 5, got %f", points[0].Value)
	}
}

func TestGauge(t *testing.T) {
	g := NewGauge("test_gauge", "test gauge").(*memoryGauge)
	g.Set(10)
	g.Inc()
	points := collectPoints(g)
	if len(points) != 1 {
		t.Fatalf("expected 1 point, got %d", len(points))
	}
	if points[0].Value != 11 {
		t.Fatalf("expected 11, got %f", points[0].Value)
	}
	g.Dec()
	points = collectPoints(g)
	if points[0].Value != 10 {
		t.Fatalf("expected 10, got %f", points[0].Value)
	}
}

func TestHistogram(t *testing.T) {
	h := NewHistogram("test_hist", "test histogram").(*memoryHistogram)
	h.Observe(5)
	h.Observe(10)
	h.Observe(15)
	points := collectPoints(h)
	if len(points) != 4 {
		t.Fatalf("expected 4 points, got %d", len(points))
	}
}

func TestRegistry(t *testing.T) {
	r := NewMemoryRegistry()
	c := NewCounter("reg_counter", "registry test")
	r.Register(c.(Collector))
	g := NewGauge("reg_gauge", "registry gauge")
	r.Register(g.(Collector))
	points := r.Collect()
	if len(points) < 2 {
		t.Fatalf("expected at least 2 points, got %d", len(points))
	}
}

func TestLabeledCounter(t *testing.T) {
	lc := NewLabeledCounter("labeled_counter", "labeled test", "status")
	lc.Inc(map[string]string{"status": "ok"})
	lc.Inc(map[string]string{"status": "ok"})
	lc.Inc(map[string]string{"status": "error"})
	points := lc.Collect()
	if len(points) != 2 {
		t.Fatalf("expected 2 points, got %d", len(points))
	}
}
