package web

type viewTab struct {
	Label   string
	Href    string
	Current bool
}

type viewNavigation struct {
	Label string
	Tabs  []viewTab
}

type metricPanel struct {
	ID     string
	Title  string
	Status string
	Value  string
	Detail string
}

type chartPanel struct {
	ID          string
	Title       string
	Status      string
	EmptyTitle  string
	EmptyDetail string
	Series      string
}

type listRow struct {
	Value       string
	Label       string
	Cells       []string
	Indicator   string
	Disabled    bool
	DetailsHref string
	Actions     []listAction
}

type listAction struct {
	Label  string
	Reason string
}

type listPanel struct {
	ID           string
	Title        string
	Status       string
	Empty        string
	Selectable   bool
	Customize    bool
	ActionColumn bool
	Columns      []string
	Rows         []listRow
}
