package menu

type Menu struct {
	ID       int64    `json:"id"`
	Module   string   `json:"module"`
	Code     string   `json:"code"`
	ParentID *int64   `json:"parent_id,omitempty"`
	Label    string   `json:"label"`
	Icon     *string  `json:"icon,omitempty"`
	Route    *string  `json:"route,omitempty"`
	Sequence int      `json:"sequence"`
	IsApp    bool     `json:"is_app"`
	Active   bool     `json:"active"`
	Children []*Menu  `json:"children,omitempty"`
}
