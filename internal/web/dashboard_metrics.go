package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/mstrhakr/go-compose-manager-plus/internal/metrics"
	"github.com/mstrhakr/go-compose-manager-plus/internal/runtime"
)

const chartBucket = 30 * time.Second
const timelineEventLimit = 200
const minLiveRefresh = 5 * time.Second
const maxLiveRefresh = time.Minute

var errInvalidObservabilitySnapshot = errors.New("invalid Docker observability snapshot")

func liveRefreshIntervalMilliseconds(bucket time.Duration) time.Duration {
	interval := bucket / 2
	if interval < minLiveRefresh {
		interval = minLiveRefresh
	}
	if interval > maxLiveRefresh {
		interval = maxLiveRefresh
	}
	return interval / time.Millisecond
}

var chartColors = []string{"blue", "amber", "purple", "green", "red"}

type dashboardMetricsCollector interface {
	Status() metrics.CollectorStatus
	SelectChartSeries(context.Context, string, time.Time, time.Time, time.Duration) ([]metrics.ContainerChartSeries, error)
	SelectTimelineEvents(context.Context, string, time.Time, time.Time, int) ([]metrics.Event, error)
	SelectObservedContainers(context.Context, time.Time, time.Time) ([]string, error)
}

type dashboardLogCollector interface {
	SelectLogs(context.Context, string, time.Time, time.Time, int) (metrics.LogPage, error)
}

type dashboardStateCollector interface {
	SelectStates(context.Context, string, time.Time, time.Time, int) ([]metrics.State, error)
}

type dashboardStateHistoryCollector interface {
	SelectStateHistory(context.Context, string, time.Time, time.Time, int) (metrics.StateHistory, error)
}

type dashboardSourceContainerSelector interface {
	SelectObservedContainersForSources(context.Context, time.Time, time.Time, bool, bool, bool) ([]string, error)
}

type dashboardChartData struct {
	Min          float64           `json:"min"`
	Max          float64           `json:"max"`
	XMin         int64             `json:"xMin"`
	XMax         int64             `json:"xMax"`
	SelectedTime int64             `json:"selectedTime"`
	XLabel       string            `json:"xLabel"`
	YLabel       string            `json:"yLabel"`
	Series       []dashboardSeries `json:"series"`
}

type dashboardSeries struct {
	Key    string               `json:"key,omitempty"`
	Label  string               `json:"label"`
	Color  string               `json:"color"`
	Points []dashboardDataPoint `json:"points"`
}

type dashboardDataPoint struct {
	X int64    `json:"x"`
	Y *float64 `json:"y"`
}

type dashboardAggregateMetric struct {
	Label string
	Color string
	Value func(metrics.ChartPoint) *float64
}

func (server *authServer) dashboardCharts(ctx context.Context) ([]chartPanel, string) {
	start, end := dashboardTimeRange()
	return server.dashboardChartsForRange(ctx, start, end, true, "")
}

func dashboardTimeRange() (time.Time, time.Time) {
	end := time.Now().UTC().Truncate(time.Second)
	start := end.Add(-time.Hour)
	return start, end
}

func (server *authServer) dashboardChartsForRange(ctx context.Context, start, end time.Time, aggregate bool, containerID string) ([]chartPanel, string) {
	panels := emptyDashboardCharts("Collection disabled", "No metrics are being collected. Enable opt-in collection in Settings to populate these charts.", aggregate)
	settings, _, err := server.metricsSettings.LoadConfiguration(ctx)
	if err != nil {
		server.logger.ErrorContext(ctx, "load dashboard metrics settings", "error", err)
		if errors.Is(err, context.DeadlineExceeded) {
			return emptyDashboardCharts("Unavailable", "Metrics could not be loaded before the history request timed out. Try refreshing.", aggregate), "Unavailable"
		}
		return emptyDashboardCharts("Unavailable", "Metrics settings could not be loaded.", aggregate), "Unavailable"
	}
	if !settings.Enabled {
		return panels, "Disabled"
	}
	if !aggregate && containerID == "" {
		return emptyDashboardCharts("No container selected", "Select a container to view its last-hour history.", false), "No selection"
	}
	status := server.collector.Status()
	queryID := containerID
	if aggregate {
		queryID = ""
	}
	series, err := server.collector.SelectChartSeries(ctx, queryID, start, end, chartBucket)
	if err != nil {
		server.logger.ErrorContext(ctx, "read dashboard metrics", "error", err)
		return emptyDashboardCharts("Unavailable", "Stored metrics could not be loaded.", aggregate), "Unavailable"
	}
	if len(series) == 0 {
		if status.Problem != "" {
			return emptyDashboardCharts("Collection degraded", "Metrics collection is reporting a problem. Check Settings for collection status; no retained history is available to display yet.", aggregate), "Collection degraded"
		}
		if !status.Collecting {
			return emptyDashboardCharts("Collector starting", "The metrics collector is starting; no dashboard history is available yet.", aggregate), "Starting"
		}
		return emptyDashboardCharts("Waiting for observations", "No observations were recorded during the last hour.", aggregate), "Collecting"
	}
	containerCount := fmt.Sprintf("%d containers", len(series))
	if len(series) == 1 {
		containerCount = "1 container"
	} else if !aggregate {
		containerCount = fmt.Sprintf("%d replacement instances · separate physical series", len(series))
	}
	countStatus := "Last hour · " + containerCount
	if aggregate {
		countStatus = "Last hour aggregate · " + containerCount
	}
	metricsStatus := "Last hour"
	if status.Problem != "" {
		countStatus = "Collection degraded · " + containerCount + " with retained history"
		if aggregate {
			countStatus = "Collection degraded · aggregate of " + containerCount + " with retained history"
		}
		metricsStatus = "Collection degraded"
	} else if !status.Collecting {
		countStatus = "Collector starting · " + containerCount + " with retained history"
		if aggregate {
			countStatus = "Collector starting · aggregate of " + containerCount + " with retained history"
		}
		metricsStatus = "Starting"
	}
	memoryMiB := func(point metrics.ChartPoint) *float64 {
		if point.MemoryUsageBytes == nil {
			return nil
		}
		value := float64(*point.MemoryUsageBytes) / (1024 * 1024)
		return &value
	}
	rateMiB := func(value *float64) *float64 {
		if value == nil {
			return nil
		}
		converted := *value / (1024 * 1024)
		return &converted
	}
	type chartDefinition struct {
		id             string
		containerTitle string
		aggregateTitle string
		yLabel         string
		aggregate      []dashboardAggregateMetric
	}
	definitions := []chartDefinition{
		{
			id: "dashboard-cpu", containerTitle: "CPU usage", aggregateTitle: "CPU across collected containers", yLabel: "CPU (%)",
			aggregate: []dashboardAggregateMetric{{Label: "Collected container total", Color: "blue", Value: func(point metrics.ChartPoint) *float64 { return point.CPUPercent }}},
		},
		{
			id: "dashboard-memory", containerTitle: "Memory usage (Docker raw)", aggregateTitle: "Raw memory across collected containers", yLabel: "MiB",
			aggregate: []dashboardAggregateMetric{{Label: "Collected container total", Color: "amber", Value: memoryMiB}},
		},
		{
			id: "dashboard-network-rx", containerTitle: "Network throughput", aggregateTitle: "Network throughput across collected containers", yLabel: "MiB/s",
			aggregate: []dashboardAggregateMetric{
				{Label: "Receive", Color: "blue", Value: func(point metrics.ChartPoint) *float64 { return rateMiB(point.NetworkRxBytesPerSec) }},
				{Label: "Transmit", Color: "amber", Value: func(point metrics.ChartPoint) *float64 { return rateMiB(point.NetworkTxBytesPerSec) }},
			},
		},
	}
	panels = make([]chartPanel, 0, len(definitions))
	for _, definition := range definitions {
		title := definition.containerTitle
		var panel chartPanel
		var err error
		if aggregate {
			title = definition.aggregateTitle
			panel, err = buildAggregateDashboardChart(definition.id, title, definition.yLabel, series, start, end, chartBucket, definition.aggregate)
		} else {
			panel, err = buildDashboardChart(definition.id, title, definition.yLabel, series, start, end, definition.aggregate)
		}
		if err != nil {
			server.logger.ErrorContext(ctx, "encode dashboard chart", "error", err)
			panel = chartPanel{ID: definition.id, Title: title, Status: "Unavailable", EmptyTitle: "Chart unavailable", EmptyDetail: "Stored chart data could not be displayed."}
		}
		panels = append(panels, panel)
	}
	for i := range panels {
		if panels[i].Status != "Unavailable" {
			panels[i].Status = countStatus
		}
	}
	return panels, metricsStatus
}

type dashboardTimeline struct {
	Start                int64
	End                  int64
	SelectedTime         int64
	StartLabel           string
	EndLabel             string
	Status               string
	Message              string
	Events               []dashboardTimelineEvent
	RecentEvents         []dashboardTimelineEvent
	StateSpans           []dashboardTimelineSpan
	StateBoundsTruncated bool
	Truncated            bool
}

type dashboardTimelineSpan struct {
	StartPosition float64
	SpanHeight    float64
	Kind          string
	Label         string
}

func (timeline dashboardTimeline) EndClock() string {
	return time.UnixMilli(timeline.End).Format("15:04:05")
}

type dashboardTimelineEvent struct {
	Time        int64
	TimeLabel   string
	Position    float64
	Container   string
	Description string
	Kind        string
}

type dashboardLogHistory struct {
	Enabled   bool
	Status    string
	Message   string
	Truncated bool
	Entries   []dashboardLogEntry
}

type dashboardLogEntry struct {
	TimeLabel string
	Stream    string
	Message   string
	Truncated bool
}

func (server *authServer) dashboardTimeline(ctx context.Context, start, end time.Time, containerID string) dashboardTimeline {
	timeline := dashboardTimeline{
		Start: start.UnixMilli(), End: end.UnixMilli(), SelectedTime: end.UnixMilli(),
		StartLabel: start.Format("Jan 2 · 15:04 MST"), EndLabel: end.Format("Jan 2 · 15:04 MST"),
		Status: "Unavailable", Message: "Timeline data could not be loaded.",
		Events: []dashboardTimelineEvent{}, RecentEvents: []dashboardTimelineEvent{},
		StateSpans: []dashboardTimelineSpan{},
	}
	_, sources, err := server.metricsSettings.LoadConfiguration(ctx)
	if err != nil {
		server.logger.ErrorContext(ctx, "load observability timeline settings", "error", err)
		return timeline
	}
	if !sources.StateEnabled {
		timeline.Status = "Disabled"
		timeline.Message = "State and event history is Off. Enable it in Settings to populate this timeline."
		return timeline
	}
	if containerID == "" {
		timeline.Status = "No selection"
		timeline.Message = "Select a container to view its last-hour history."
		return timeline
	}
	events, err := server.collector.SelectTimelineEvents(ctx, containerID, start, end, timelineEventLimit+1)
	if err != nil {
		server.logger.ErrorContext(ctx, "read observability timeline events", "error", err)
		return timeline
	}
	for _, event := range events {
		description := timelineEventDescription(event)
		timeline.Events = append(timeline.Events, dashboardTimelineEvent{
			Time:        event.Time.UnixMilli(),
			TimeLabel:   event.Time.UTC().Format("Jan 2 · 15:04:05 UTC"),
			Position:    float64(event.Time.Sub(start)) / float64(end.Sub(start)) * 100,
			Container:   "Container " + shortContainerID(event.ContainerID),
			Description: description,
			Kind:        string(event.Kind),
		})
	}
	var states []metrics.State
	var baseline *metrics.State
	var gaps []metrics.StateGap
	if stateHistoryCollector, ok := server.collector.(dashboardStateHistoryCollector); ok {
		history, err := stateHistoryCollector.SelectStateHistory(ctx, containerID, start, end, timelineEventLimit+1)
		if err != nil {
			server.logger.ErrorContext(ctx, "read observability state history", "error", err)
			return timeline
		}
		states, baseline, gaps = history.States, history.Baseline, history.Gaps
		timeline.Truncated = history.Truncated
		timeline.StateBoundsTruncated = history.Truncated
	} else if stateCollector, ok := server.collector.(dashboardStateCollector); ok {
		states, err = stateCollector.SelectStates(ctx, containerID, start, end, timelineEventLimit+1)
		if err != nil {
			server.logger.ErrorContext(ctx, "read observability state history", "error", err)
			return timeline
		}
	}
	if states != nil || baseline != nil {
		for _, state := range states {
			description, kind := timelineStateDescription(state)
			timeline.Events = append(timeline.Events, dashboardTimelineEvent{
				Time:        state.Time.UnixMilli(),
				TimeLabel:   state.Time.UTC().Format("Jan 2 · 15:04:05 UTC"),
				Position:    float64(state.Time.Sub(start)) / float64(end.Sub(start)) * 100,
				Container:   "Container " + shortContainerID(state.ContainerID),
				Description: description,
				Kind:        kind,
			})
		}
		if !timeline.StateBoundsTruncated {
			timeline.StateSpans = stateTimelineSpans(start, end, baseline, states, gaps)
		}
	}
	sort.SliceStable(timeline.Events, func(i, j int) bool { return timeline.Events[i].Time < timeline.Events[j].Time })
	if len(timeline.Events) > timelineEventLimit {
		timeline.Truncated = true
		timeline.Events = timeline.Events[len(timeline.Events)-timelineEventLimit:]
	}
	for i := len(timeline.Events) - 1; i >= 0; i-- {
		timeline.RecentEvents = append(timeline.RecentEvents, timeline.Events[i])
	}
	status := server.collector.Status()
	stateProblem := status.StateProblem
	collecting := status.StateCollecting || status.Collecting
	switch {
	case stateProblem != "" || status.Problem != "":
		timeline.Status = "Collection degraded"
	case !collecting:
		timeline.Status = "Collector starting"
	case !status.EventConnected:
		timeline.Status = "Event stream disconnected"
	default:
		timeline.Status = fmt.Sprintf("%d observed event and state records", len(timeline.Events))
		if len(timeline.Events) == 1 {
			timeline.Status = "1 observed record"
		}
	}
	if timeline.StateBoundsTruncated {
		timeline.Message = fmt.Sprintf("Showing the newest %d observed event and state records. State interval overlays are suppressed because omitted transitions or gap bounds could change their extent; Docker event history may also be incomplete.", timelineEventLimit)
	} else if timeline.Truncated {
		timeline.Message = fmt.Sprintf("Showing the newest %d observed event and state records. Docker event history may be incomplete.", timelineEventLimit)
	} else if stateProblem != "" || status.Problem != "" {
		timeline.Message = "Collection is reporting a problem; stored events are shown, but recent history may be incomplete."
	} else if !collecting {
		timeline.Message = "The metrics collector is starting. Previously recorded events may still appear below."
	} else if !status.EventConnected {
		timeline.Message = "The Docker event stream is disconnected. Recorded events may be incomplete."
	} else if len(timeline.Events) == 0 {
		timeline.Message = "No observed lifecycle events or state changes were recorded in the last hour."
	} else {
		timeline.Message = "Observed lifecycle events only; Docker may not provide a complete event history."
	}
	return timeline
}

func timelineStateDescription(state metrics.State) (string, string) {
	kind := "state"
	switch state.Health {
	case metrics.HealthUnhealthy:
		kind = "state-unhealthy"
	}
	if state.ReconnectObserved {
		switch state.Health {
		case metrics.HealthStarting, metrics.HealthHealthy, metrics.HealthUnhealthy:
			return "Observed " + string(state.Health) + " on reconnect · " + capitalizeState(state.State), kind
		default:
			return "Observed state on reconnect · " + capitalizeState(state.State), kind
		}
	}
	description := "Observed " + capitalizeState(state.State)
	if state.Health == metrics.HealthNone {
		description += " · no health check"
	} else if state.Health != metrics.HealthUnknown {
		description += " · " + capitalizeState(string(state.Health))
	}
	return description, kind
}

func stateTimelineSpans(start, end time.Time, baseline *metrics.State, states []metrics.State, gaps []metrics.StateGap) []dashboardTimelineSpan {
	observations := make([]metrics.State, 0, len(states)+1)
	if baseline != nil {
		observations = append(observations, *baseline)
	}
	observations = append(observations, states...)
	sort.SliceStable(observations, func(i, j int) bool { return observations[i].Time.Before(observations[j].Time) })
	spans := make([]dashboardTimelineSpan, 0, len(gaps)+len(states))
	for i, state := range observations {
		if state.Health != metrics.HealthUnhealthy {
			continue
		}
		spanStart := state.Time
		if spanStart.Before(start) {
			spanStart = start
		}
		spanEnd := end
		if i+1 < len(observations) && observations[i+1].Time.Before(spanEnd) {
			spanEnd = observations[i+1].Time
		}
		if spanEnd.After(spanStart) {
			spans = append(spans, makeTimelineSpan(start, end, spanStart, spanEnd, "unhealthy", "Observed unhealthy"))
		}
	}
	for _, gap := range gaps {
		gapStart := gap.Start
		if gapStart.Before(start) {
			gapStart = start
		}
		gapEnd := gap.End
		if gapEnd.IsZero() || gapEnd.After(end) {
			gapEnd = end
		}
		if gapEnd.After(gapStart) {
			spans = append(spans, makeTimelineSpan(start, end, gapStart, gapEnd, "unavailable", "Observation unavailable"))
		}
	}
	return spans
}

func makeTimelineSpan(start, end, spanStart, spanEnd time.Time, kind, label string) dashboardTimelineSpan {
	duration := end.Sub(start)
	return dashboardTimelineSpan{
		StartPosition: float64(spanStart.Sub(start)) / float64(duration) * 100,
		SpanHeight:    float64(spanEnd.Sub(spanStart)) / float64(duration) * 100,
		Kind:          kind, Label: label,
	}
}

func capitalizeState(value string) string {
	if value == "" {
		return value
	}
	return strings.ToUpper(value[:1]) + value[1:]
}

func (server *authServer) dashboardLogs(ctx context.Context, start, end time.Time, containerID string) dashboardLogHistory {
	history := dashboardLogHistory{Status: "Disabled", Message: "Container-log collection is Off. Retained logs are hidden until it is enabled.", Entries: []dashboardLogEntry{}}
	_, sources, err := server.metricsSettings.LoadConfiguration(ctx)
	if err != nil {
		server.logger.ErrorContext(ctx, "load container log settings", "error", err)
		history.Status, history.Message = "Unavailable", "Container-log settings could not be loaded."
		return history
	}
	if !sources.Logs.Enabled {
		return history
	}
	history.Enabled = true
	status := server.collector.Status()
	switch {
	case status.LogsProblem != "":
		history.Status = "Collection degraded"
		history.Message = status.LogsProblem
	case !status.LogsCollecting:
		history.Status = "Collector starting"
		history.Message = "The log collector is starting. Previously retained output may still be available."
	default:
		history.Status = "Last hour"
		history.Message = "Original Docker timestamps and message bytes; newest first."
	}
	if containerID == "" {
		history.Status = "No selection"
		history.Message = "Select a container to view its log history."
		return history
	}
	collector, ok := server.collector.(dashboardLogCollector)
	if !ok {
		history.Status = "Unavailable"
		history.Message = "Historical log storage is not available."
		return history
	}
	page, err := collector.SelectLogs(ctx, containerID, start, end, timelineEventLimit+1)
	if err != nil {
		server.logger.ErrorContext(ctx, "read container logs", "error", err)
		history.Status, history.Message = "Unavailable", "Stored container logs could not be loaded."
		return history
	}
	history.Truncated = page.More || len(page.Logs) > timelineEventLimit
	logs := page.Logs
	if len(logs) > timelineEventLimit {
		logs = logs[:timelineEventLimit]
	}
	for _, entry := range logs {
		history.Entries = append(history.Entries, dashboardLogEntry{
			TimeLabel: entry.Time.UTC().Format("Jan 2 · 15:04:05 UTC"),
			Stream:    string(entry.Stream),
			Message:   entry.Message,
			Truncated: entry.Truncated,
		})
	}
	if history.Truncated {
		history.Message = "Showing the newest 200 records; more output is available in this hour."
	} else if len(history.Entries) == 0 && status.LogsProblem == "" {
		history.Message = "No container logs were retained for this container during the last hour."
	}
	return history
}

type observedContainer struct {
	ID      string
	Label   string
	State   string
	Href    string
	Current bool
}

func (server *authServer) observabilityContainers(ctx context.Context, start, end time.Time, snapshot []runtime.Container, query url.Values, inventoryReady bool) ([]observedContainer, string, inventoryFilters, error) {
	settings, sources, err := server.metricsSettings.LoadConfiguration(ctx)
	var ids []string
	var historyErr error
	if err != nil {
		historyErr = fmt.Errorf("load observability settings: %w", err)
	} else if settings.Enabled || sources.StateEnabled || sources.Logs.Enabled {
		if selector, ok := server.collector.(dashboardSourceContainerSelector); ok {
			ids, err = selector.SelectObservedContainersForSources(ctx, start, end, settings.Enabled, sources.StateEnabled, sources.Logs.Enabled)
		} else if settings.Enabled || sources.StateEnabled {
			ids, err = server.collector.SelectObservedContainers(ctx, start, end)
		}
		if err != nil {
			historyErr = fmt.Errorf("load observed containers: %w", err)
		}
	}
	inventory := append([]runtime.Container{}, snapshot...)
	seen := make(map[string]bool, len(inventory))
	for _, container := range inventory {
		if container.ID == "" {
			return nil, "", inventoryFilters{}, fmt.Errorf("%w: container %q has no identity", errInvalidObservabilitySnapshot, container.Name)
		}
		seen[container.ID] = true
	}
	for _, id := range ids {
		if !seen[id] {
			inventory = append(inventory, runtime.Container{ID: id, Name: "Container " + shortContainerID(id), State: "History only"})
		}
	}
	filterPending := !inventoryReady && (strings.TrimSpace(query.Get("q")) != "" ||
		len(query["state"]) > 0 || len(query["group"]) > 0 || len(query["project"]) > 0)
	filters, _, _ := filterInventory("containers", query, nil, nil)
	if filterPending {
		filters.Total = len(inventory)
		inventory = nil
	} else {
		filters, _, inventory = filterInventory("containers", query, nil, inventory)
	}
	filters.Path = "/containers/observability"
	selected := query.Get("container")
	if selected == "" && !filterPending {
		if len(inventory) > 0 {
			selected = inventory[0].ID
		}
	}
	containers := make([]observedContainer, 0, len(inventory))
	found := selected == "" || !inventoryReady || historyErr != nil
	linkQuery := url.Values{}
	for _, key := range []string{"q", "sort", "state", "group", "project"} {
		linkQuery[key] = query[key]
	}
	for _, container := range inventory {
		current := container.ID == selected
		found = found || current
		label := container.Name
		if label == "" {
			label = "Container " + shortContainerID(container.ID)
		}
		linkQuery.Set("container", container.ID)
		containers = append(containers, observedContainer{
			ID: container.ID, Label: label, State: container.State,
			Href: "/containers/observability?" + linkQuery.Encode(), Current: current,
		})
	}
	if !found {
		return containers, "", filters, historyErr
	}
	return containers, selected, filters, historyErr
}

func timelineEventDescription(event metrics.Event) string {
	switch event.Kind {
	case metrics.EventCreate:
		return "Created"
	case metrics.EventStart:
		return "Started"
	case metrics.EventStop:
		return "Stopped"
	case metrics.EventExit:
		return "Exited"
	case metrics.EventDestroy:
		return "Destroyed"
	case metrics.EventRestart:
		return "Restarted"
	case metrics.EventPause:
		return "Paused"
	case metrics.EventUnpause:
		return "Resumed"
	case metrics.EventOOM:
		return "Out of memory"
	case metrics.EventHealth:
		return "Health: " + string(event.Health)
	default:
		return "Container event"
	}
}

func emptyDashboardCharts(status, detail string, aggregate bool) []chartPanel {
	if aggregate {
		return []chartPanel{
			{ID: "dashboard-cpu", Title: "CPU across collected containers", Status: status, EmptyTitle: "Container CPU unavailable", EmptyDetail: detail},
			{ID: "dashboard-memory", Title: "Raw memory across collected containers", Status: status, EmptyTitle: "Container memory unavailable", EmptyDetail: detail},
			{ID: "dashboard-network-rx", Title: "Network throughput across collected containers", Status: status, EmptyTitle: "Container network unavailable", EmptyDetail: detail},
		}
	}
	return []chartPanel{
		{ID: "dashboard-cpu", Title: "CPU usage", Status: status, EmptyTitle: "CPU unavailable", EmptyDetail: detail},
		{ID: "dashboard-memory", Title: "Memory usage (Docker raw)", Status: status, EmptyTitle: "Memory unavailable", EmptyDetail: detail},
		{ID: "dashboard-network-rx", Title: "Network throughput", Status: status, EmptyTitle: "Network unavailable", EmptyDetail: detail},
	}
}

func buildDashboardChart(id, title, yLabel string, containers []metrics.ContainerChartSeries, start, end time.Time, values []dashboardAggregateMetric) (chartPanel, error) {
	input := dashboardChartData{
		Min: 0, Max: 1, XMin: start.UnixMilli(), XMax: end.UnixMilli(),
		SelectedTime: end.UnixMilli(), XLabel: "Time", YLabel: yLabel,
		Series: make([]dashboardSeries, 0, len(containers)*len(values)),
	}
	maxValue := 0.0
	hasValue := false
	for index, container := range containers {
		for _, metric := range values {
			series := dashboardSeries{
				Key:    container.ContainerID + "/" + metric.Label,
				Label:  "Container " + shortContainerID(container.ContainerID),
				Color:  chartColors[index%len(chartColors)],
				Points: make([]dashboardDataPoint, 0, len(container.Points)),
			}
			if len(containers) == 1 {
				series.Color = metric.Color
			}
			if len(values) > 1 {
				if len(containers) == 1 {
					series.Label = metric.Label
				} else {
					series.Label += " · " + metric.Label
				}
			}
			for _, point := range container.Points {
				y := metric.Value(point)
				if y != nil {
					if math.IsNaN(*y) || math.IsInf(*y, 0) || *y < 0 {
						return chartPanel{}, fmt.Errorf("invalid %s observation for container %s", yLabel, container.ContainerID)
					}
					hasValue = true
					maxValue = math.Max(maxValue, *y)
				}
				series.Points = append(series.Points, dashboardDataPoint{X: point.Time.UnixMilli(), Y: y})
			}
			input.Series = append(input.Series, series)
		}
	}
	if hasValue {
		input.Max = math.Max(1, maxValue*1.1)
		if math.IsInf(input.Max, 0) {
			input.Max = maxValue
		}
	}
	encoded, err := json.Marshal(input)
	if err != nil {
		return chartPanel{}, fmt.Errorf("encode %s dashboard chart: %w", title, err)
	}
	return chartPanel{
		ID: id, Title: title, Status: "Last hour", EmptyTitle: title + " unavailable",
		EmptyDetail: "No recorded values for this metric.", Series: string(encoded),
	}, nil
}

func buildAggregateDashboardChart(id, title, yLabel string, containers []metrics.ContainerChartSeries, start, end time.Time, bucket time.Duration, aggregateMetrics []dashboardAggregateMetric) (chartPanel, error) {
	if len(containers) == 0 || len(aggregateMetrics) == 0 || bucket <= 0 {
		return chartPanel{}, fmt.Errorf("invalid %s aggregate chart input", title)
	}
	bucketCount := len(containers[0].Points)
	for _, container := range containers[1:] {
		if len(container.Points) != bucketCount {
			return chartPanel{}, fmt.Errorf("inconsistent %s aggregate chart buckets", title)
		}
	}
	input := dashboardChartData{
		Min: 0, Max: 1, XMin: start.UnixMilli(), XMax: end.UnixMilli(),
		SelectedTime: end.UnixMilli(), XLabel: "Time", YLabel: yLabel,
		Series: make([]dashboardSeries, 0, len(aggregateMetrics)),
	}
	maxValue := 0.0
	hasValue := false
	for _, metric := range aggregateMetrics {
		if metric.Value == nil {
			return chartPanel{}, fmt.Errorf("invalid %s aggregate metric", title)
		}
		series := dashboardSeries{
			Label: metric.Label, Color: metric.Color,
			Points: make([]dashboardDataPoint, bucketCount),
		}
		for index := 0; index < bucketCount; index++ {
			sum, complete := 0.0, true
			for _, container := range containers {
				value := metric.Value(container.Points[index])
				if value == nil {
					complete = false
					continue
				}
				if math.IsNaN(*value) || math.IsInf(*value, 0) || *value < 0 {
					return chartPanel{}, fmt.Errorf("invalid %s observation for container %s", yLabel, container.ContainerID)
				}
				sum += *value
			}
			var total *float64
			if complete {
				if math.IsNaN(sum) || math.IsInf(sum, 0) {
					return chartPanel{}, fmt.Errorf("invalid %s aggregate", yLabel)
				}
				total = &sum
				hasValue = true
				maxValue = math.Max(maxValue, sum)
			}
			series.Points[index] = dashboardDataPoint{
				X: metrics.ChartBucketStart(start, bucket, index).UnixMilli(),
				Y: total,
			}
		}
		input.Series = append(input.Series, series)
	}
	if hasValue {
		input.Max = math.Max(1, maxValue*1.1)
		if math.IsInf(input.Max, 0) {
			input.Max = maxValue
		}
	}
	encoded, err := json.Marshal(input)
	if err != nil {
		return chartPanel{}, fmt.Errorf("encode %s dashboard chart: %w", title, err)
	}
	return chartPanel{
		ID: id, Title: title, Status: "Last hour", EmptyTitle: title + " unavailable",
		EmptyDetail: "No complete aggregate observations for this metric.", Series: string(encoded),
	}, nil
}

func shortContainerID(id string) string {
	if len(id) > 12 {
		return id[:12]
	}
	return id
}
