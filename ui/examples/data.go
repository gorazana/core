package examples

type Member struct {
	MemberKey string `json:"member_key"`
	Name      string `json:"name"`
	Phone     string `json:"phone"`
}
type Query struct {
	Search string `json:"search"`
}
type Summary struct {
	Total uint32 `json:"total"`
}
type MemberInput struct {
	Name  string `json:"name"`
	Phone string `json:"phone"`
}
type MemberValues struct {
	Name  string `json:"name"`
	Phone string `json:"phone"`
}
type MemberListData struct {
	Rows    []Member `json:"rows"`
	Query   Query    `json:"query"`
	Summary Summary  `json:"summary"`
}
type MemberFormData struct {
	Record Member       `json:"record"`
	Input  MemberValues `json:"input"`
}
type MemberDetailData struct {
	Record Member `json:"record"`
}
type LoginInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}
type LoginValues struct {
	Email string `json:"email"`
}
type LoginData struct {
	Input LoginValues `json:"input"`
}
type Document struct {
	DocumentKey string `json:"document_key"`
	Title       string `json:"title"`
	Body        string `json:"body"`
}
type EditorData struct {
	Document Document `json:"document"`
}
