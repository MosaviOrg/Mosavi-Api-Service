package req

type Characters []map[string]string

type TranslateProcessParams struct {
	Language   string
	Characters Characters `json:"contacts"`
}
