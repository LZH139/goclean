package cleaner

import (
	"sort"
	"sync"
	"time"

	"github.com/pterm/pterm"
)

// funcStat tracks statistics for a specific function
type funcStat struct {
	CallCount       int64
	TotalDuration   time.Duration
	MaxDuration     time.Duration
	MaxDurationPath string
}

// TimeTracker manages time tracking for scanning operations
type TimeTracker struct {
	enabled       bool
	mu            sync.Mutex
	totalStart    time.Time
	totalDuration time.Duration
	fileCount     int64
	fileTotalTime time.Duration
	maxFileTime   time.Duration
	maxFilePath   string
	steps         map[string]time.Duration
	stepStarts    map[string]time.Time // Tracks start time for each step
	// Function-specific tracking
	funcStats map[string]funcStat
}

// NewTimeTracker creates a new TimeTracker instance
func NewTimeTracker(enabled bool) *TimeTracker {
	return &TimeTracker{
		enabled:    enabled,
		steps:      make(map[string]time.Duration),
		stepStarts: make(map[string]time.Time),
		funcStats:  make(map[string]funcStat),
	}
}

// StartStep starts timing for a specific step
func (t *TimeTracker) StartStep(stepName string) {
	if !t.enabled {
		return
	}
	t.mu.Lock()
	t.stepStarts[stepName] = time.Now()
	t.mu.Unlock()
}

// EndStep ends timing for the specified step
func (t *TimeTracker) EndStep(stepName string) {
	if !t.enabled {
		return
	}
	t.mu.Lock()
	if startTime, exists := t.stepStarts[stepName]; exists {
		duration := time.Since(startTime)
		t.steps[stepName] = t.steps[stepName] + duration
		delete(t.stepStarts, stepName) // Clear the start time
	}
	t.mu.Unlock()
}

// StartTotal starts timing for the entire operation
func (t *TimeTracker) StartTotal() {
	if !t.enabled {
		return
	}
	t.mu.Lock()
	t.totalStart = time.Now()
	t.mu.Unlock()
}

// EndTotal ends timing for the entire operation
func (t *TimeTracker) EndTotal() {
	if !t.enabled {
		return
	}
	t.mu.Lock()
	t.totalDuration = time.Since(t.totalStart)
	t.mu.Unlock()
}

// TrackFile tracks the processing time for a single file
func (t *TimeTracker) TrackFile(path string, process func()) {
	if !t.enabled {
		process()
		return
	}
	t.mu.Lock()
	start := time.Now()
	t.mu.Unlock()

	process()

	t.mu.Lock()
	duration := time.Since(start)
	t.fileCount++
	t.fileTotalTime += duration
	if duration > t.maxFileTime {
		t.maxFileTime = duration
		t.maxFilePath = path
	}
	t.mu.Unlock()
}

// TrackFunction tracks the execution time of a specific function
func (t *TimeTracker) TrackFunction(funcName, path string, process func()) {
	if !t.enabled {
		process()
		return
	}
	t.mu.Lock()
	start := time.Now()
	t.mu.Unlock()

	process()

	t.mu.Lock()
	defer t.mu.Unlock()

	duration := time.Since(start)

	// 检查 funcStats 中是否已有该 funcName，若无则初始化
	stat, exists := t.funcStats[funcName]
	if !exists {
		stat = funcStat{}
	}

	// 更新统计信息
	stat.CallCount++
	stat.TotalDuration += duration
	if duration > stat.MaxDuration {
		stat.MaxDuration = duration
		stat.MaxDurationPath = path
	}
	t.funcStats[funcName] = stat
}

// PrintSummary prints a formatted table of timing information using pterm
func (t *TimeTracker) PrintSummary() {
	if !t.enabled {
		return
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	var avgFileTime time.Duration
	if t.fileCount > 0 {
		avgFileTime = t.fileTotalTime / time.Duration(t.fileCount)
	}

	// Create header for metrics table
	pterm.DefaultSection.Println("Performance Metrics")

	// Create metrics table data
	metricsData := pterm.TableData{
		{"Metric", "Value"},
		{"Total Duration", t.totalDuration.String()},
		{"Average File Processing Time", avgFileTime.String()},
		{"Max File Processing Time", t.maxFileTime.String()},
		{"Max File Path", t.maxFilePath},
	}

	// Print metrics table
	pterm.DefaultTable.WithHasHeader().WithBoxed().WithData(metricsData).Render()

	// Create steps table
	pterm.DefaultSection.Println("Step Durations")

	// Sort steps for consistent output
	sortedSteps := make([]string, 0, len(t.steps))
	for step := range t.steps {
		sortedSteps = append(sortedSteps, step)
	}
	sort.Strings(sortedSteps)

	// Create step table data
	stepsData := pterm.TableData{
		{"Step", "Duration"},
	}

	for _, step := range sortedSteps {
		stepsData = append(stepsData, []string{step, t.steps[step].String()})
	}

	// Print steps table
	pterm.DefaultTable.WithHasHeader().WithBoxed().WithData(stepsData).Render()

	// Create function stats table
	pterm.DefaultSection.Println("Function Performance")

	// Create function stats table data
	funcData := pterm.TableData{
		{"Function", "Total Time", "Average Time", "Max Time", "Max Time Path"},
	}

	for funcName, stat := range t.funcStats {
		var avgTime string
		if stat.CallCount > 0 {
			avgTime = (stat.TotalDuration / time.Duration(stat.CallCount)).String()
		} else {
			avgTime = "N/A"
		}
		funcData = append(funcData, []string{
			funcName,
			stat.TotalDuration.String(),
			avgTime,
			stat.MaxDuration.String(),
			stat.MaxDurationPath,
		})
	}

	// Print function stats table
	pterm.DefaultTable.WithHasHeader().WithBoxed().WithData(funcData).Render()
}
