package admin

import (
	"strings"
	"testing"
)

func TestStatisticsMetricsCombineNormalizedLabelsWithoutDuplicateSeries(t *testing.T) {
	metrics := RuntimeMetrics{JobsByProvider: map[string]int{"model name": 1, "model_name": 2, "": 3}}
	body := metrics.PrometheusText()
	if strings.Count(body, `starpage_jobs_by_provider{provider="model_name"}`) != 1 || !strings.Contains(body, `starpage_jobs_by_provider{provider="model_name"} 3`) || !strings.Contains(body, `starpage_jobs_by_provider{provider="unknown"} 3`) {
		t.Fatal("标签规范化产生重复 Prometheus 序列或丢失计数")
	}
}
