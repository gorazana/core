package http

// Help views are core-owned transport shapes: the shell never imports a module.
type HelpProgressView struct {
	Kind      string `json:"kind"`
	Key       string `json:"key"`
	State     string `json:"state"`
	Step      string `json:"step"`
	Feedback  *bool  `json:"feedback,omitempty"`
	UpdatedAt string `json:"updatedAt"`
}
type HelpTaskView struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Body  string `json:"body"`
	Href  string `json:"href"`
	Guide string `json:"guide"`
	Order int    `json:"order"`
	Done  bool   `json:"done"`
	Error string `json:"error"`
}
type HelpStepView struct {
	Key       string `json:"key"`
	Path      string `json:"path"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	Placement string `json:"placement"`
	Advance   string `json:"advance"`
}
type HelpGuideView struct {
	Key   string         `json:"key"`
	Title string         `json:"title"`
	Steps []HelpStepView `json:"steps"`
}
type HelpChecklistView struct {
	Articles []string           `json:"articles,omitempty"`
	Audience string             `json:"audience"`
	Tasks    []HelpTaskView     `json:"tasks"`
	Guides   []HelpGuideView    `json:"guides"`
	Progress []HelpProgressView `json:"progress"`
}
type HelpSearchResult struct {
	Key     string `json:"key"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
	Href    string `json:"href"`
}
type HelpSearchView struct {
	Results []HelpSearchResult `json:"results"`
}
type HelpHeadingView struct {
	ID    string `json:"id"`
	Text  string `json:"text"`
	Level int    `json:"level"`
}
type HelpArticleView struct {
	Feedback *bool             `json:"feedback" tstype:"boolean | null,required"`
	Key      string            `json:"key"`
	Title    string            `json:"title"`
	Summary  string            `json:"summary"`
	HTML     string            `json:"html"`
	TOC      []HelpHeadingView `json:"toc"`
	Guides   []HelpGuideView   `json:"guides"`
}
