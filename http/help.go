package http

// HelpItemView carries an authorized item and its semantic route key.
type HelpItemView struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Route string `json:"route"`
}

// WorkspaceHelpProps contains the content items visible to the current actor.
type WorkspaceHelpProps struct {
	Items []HelpItemView `json:"items"`
}

// HelpSearchResult is an authorized item and its resolved destination.
type HelpSearchResult struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Href  string `json:"href"`
}

type HelpSearchView struct {
	Results []HelpSearchResult `json:"results"`
}

// HelpHeadingView describes content headings without guide or progress state.
type HelpHeadingView struct {
	ID    string `json:"id"`
	Text  string `json:"text"`
	Level int    `json:"level"`
}

// HelpArticleView contains article content only.
type HelpArticleView struct {
	Key   string            `json:"key"`
	Title string            `json:"title"`
	HTML  string            `json:"html"`
	TOC   []HelpHeadingView `json:"toc"`
}
