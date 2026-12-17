package res

type GetDiscoverResponse struct {
	DiscoverID   string `json:"discoverId"`
	Icon         string `json:"icon"`
	DarkModeIcon string `json:"darkModeIcon"`
	Title        string `json:"title"`
	Method       string `json:"method"`
	Type         string `json:"type"`
	Url          string `json:"url"`
}
