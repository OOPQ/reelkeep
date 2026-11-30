package task

import "testing"

func TestPercent(t *testing.T) {
	cases := []struct {
		done, total int
		want        float64
	}{
		{0, 0, 0}, {-1, 10, 0}, {5, 10, 50}, {20, 10, 100},
	}
	for _, c := range cases {
		if got := Percent(c.done, c.total); got != c.want {
			t.Fatalf("Percent(%d,%d)=%v, want %v", c.done, c.total, got, c.want)
		}
	}
}

func TestByPriority(t *testing.T) {
	tasks := []Task{
		{ID: "a", State: StateSucceeded, StartedAt: "2026-01-01 00:00:05"},
		{ID: "b", State: StateRunning, StartedAt: "2026-01-01 00:00:01"},
		{ID: "c", State: StateQueued, StartedAt: "2026-01-01 00:00:03"},
		{ID: "d", State: StateRunning, StartedAt: "2026-01-01 00:00:04"},
	}
	ByPriority(tasks)
	want := []string{"d", "b", "c", "a"}
	for i := range want {
		if tasks[i].ID != want[i] {
			t.Fatalf("排序结果 = %v, want %v", ids(tasks), want)
		}
	}
}

func ids(tasks []Task) []string {
	out := make([]string, len(tasks))
	for i := range tasks {
		out[i] = tasks[i].ID
	}
	return out
}
