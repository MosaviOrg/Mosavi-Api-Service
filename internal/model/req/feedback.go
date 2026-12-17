package req

type PostFeedbackParams struct {
	Content   string   `json:"content" example:"this is a feedback content"`
	MediaUrls []string `json:"media_urls" example:"url1, url2"`
	LogUrl    string   `json:"log_url" example:"url1"`
}
