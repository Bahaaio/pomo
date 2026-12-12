package config

type TaskType int

const (
	WorkTask TaskType = iota
	BreakTask
)

// Task returns the task for the given task type.
func (c *Config) Task(t TaskType) *Task {
	if t == BreakTask {
		return &c.Break
	}
	return &c.Work
}

func (t TaskType) Opposite() TaskType {
	if t == WorkTask {
		return BreakTask
	}
	return WorkTask
}
