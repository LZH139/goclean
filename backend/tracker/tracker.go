package tracker

import (
	"goclean/config"
	"sort"
	"sync"
	"time"

	"github.com/pterm/pterm"
)

// stepStat tracks statistics for a specific step
type stepStat struct {
	CallCount     int64
	TotalDuration time.Duration
	MaxDuration   time.Duration
}

// funcStat tracks statistics for a specific function
type funcStat struct {
	CallCount       int64
	TotalDuration   time.Duration
	MaxDuration     time.Duration
	MaxDurationPath string
}

// TimeTracker manages time tracking for scanning operations
type TimeTracker struct {
	enabled     bool
	mu          sync.Mutex
	steps       map[string]stepStat
	stepStarts  map[string]time.Time
	funcStats46 map[string]funcStat
}

// globalTracker is the singleton TimeTracker instance
var globalTracker *TimeTracker
var once sync.Once

// InitializeTimeTracker initializes the global TimeTracker and starts tracking
func InitializeTimeTracker(enabled bool) {
	once.Do(func() {
		globalTracker = &TimeTracker{
			enabled:     enabled,
			steps:       make(map[string]stepStat),
			stepStarts:  make(map[string]time.Time),
			funcStats46: make(map[string]funcStat),
		}
	})
}

// GetTimeTracker returns the global TimeTracker instance
func GetTimeTracker() *TimeTracker {
	if globalTracker == nil {
		InitializeTimeTracker(true) // Enable tracking by default if not initialized
	}
	return globalTracker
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

// EndStep ends timing for the specified step and records statistics
func (t *TimeTracker) EndStep(stepName string) {
	if !t.enabled {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()

	if startTime, exists := t.stepStarts[stepName]; exists {
		duration := time.Since(startTime)
		stat := t.steps[stepName]
		stat.CallCount++
		stat.TotalDuration += duration
		if duration > stat.MaxDuration {
			stat.MaxDuration = duration
		}
		t.steps[stepName] = stat
		delete(t.stepStarts, stepName)
	}
}

// Track tracks the execution time of a specific function
func (t *TimeTracker) Track(trackName, tag string, process func()) {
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
	stat := t.funcStats46[trackName]
	stat.CallCount++
	stat.TotalDuration += duration
	if duration > stat.MaxDuration {
		stat.MaxDuration = duration
		stat.MaxDurationPath = tag
	}
	t.funcStats46[trackName] = stat
}

// PrintSummary prints a formatted table of timing information using pterm
func (t *TimeTracker) PrintSummary() {
	if !t.enabled {
		return
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	pterm.DefaultSection.Println("Step Durations")
	sortedSteps := make([]string, 0, len(t.steps))
	for step := range t.steps {
		sortedSteps = append(sortedSteps, step)
	}
	sort.Strings(sortedSteps)

	stepsData := pterm.TableData{{"Step", "Call Count", "Total Duration", "Average Duration", "Max Duration"}}
	for _, step := range sortedSteps {
		stat := t.steps[step]
		avgDuration := "N/A"
		if stat.CallCount > 0 {
			avgDuration = (stat.TotalDuration / time.Duration(stat.CallCount)).String()
		}
		stepsData = append(stepsData, []string{
			step,
			pterm.Sprintf("%d", stat.CallCount),
			stat.TotalDuration.String(),
			avgDuration,
			stat.MaxDuration.String(),
		})
	}
	pterm.DefaultTable.WithHasHeader().WithBoxed().WithData(stepsData).Render()

	pterm.DefaultSection.Println("Function Performance")
	sortedFuncs := make([]string, 0, len(t.funcStats46))
	for funcName := range t.funcStats46 {
		sortedFuncs = append(sortedFuncs, funcName)
	}
	sort.Strings(sortedFuncs)

	funcData := pterm.TableData{{"Function", "Call Count", "Total Time", "Average Time", "Max Time", "Tag"}}
	for _, funcName := range sortedFuncs {
		stat := t.funcStats46[funcName]
		avgTime := "N/A"
		if stat.CallCount > 0 {
			avgTime = (stat.TotalDuration / time.Duration(stat.CallCount)).String()
		}
		funcData = append(funcData, []string{
			funcName,
			pterm.Sprintf("%d", stat.CallCount),
			stat.TotalDuration.String(),
			avgTime,
			stat.MaxDuration.String(),
			stat.MaxDurationPath,
		})
	}
	pterm.DefaultTable.WithHasHeader().WithBoxed().WithData(funcData).Render()
}

// EnableTracking enables or disables tracking
func (t *TimeTracker) EnableTracking(enabled bool) {
	t.mu.Lock()
	t.enabled = enabled
	t.mu.Unlock()
}

func init() {
	InitializeTimeTracker(config.EnableTimeTracking) // Automatically initialize with tracking enabled
}
