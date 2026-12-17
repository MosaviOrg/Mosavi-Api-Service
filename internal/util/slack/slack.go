package slack

import (
	"encoding/json"
	"fmt"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/req"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/web"
)

func Report[T any](data T, config config.Env) error {
	// feedback channel
	reportUrl := config.Slack.WebhooksBaseUrl

	return ReportByUrl(
		data,
		config,
		reportUrl,
	)
}

// Report reports to Slack
//
// Parameters:
//   - data: the data to report
//   - config: environment configuration
//
// Returns:
//   - error: an error is returned if sending the report fails
func ReportByUrl[T any](data T, config config.Env, reportUrl string) error {

	if reportUrl == "" {
		return xerror.SlackNotFoundChannel
	}
	headers := map[string]string{
		"User-Agent":   "wallet/1.0.0",
		"Content-Type": "application/json;charset=UTF-8",
		"Accept":       "*/*",
	}
	// Serialize data into a JSON string
	dataJson, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal data to JSON: %v", err)
	}

	// Convert the JSON data into a string
	dataString := string(dataJson)

	// Define the splitting point at 3000 characters
	var blocks []req.Block
	maxLength := 3000

	for len(dataString) > 0 {
		var part string

		// If dataString is longer than 3000, split off the first 3000 characters
		if len(dataString) > maxLength {
			part = dataString[:maxLength]
			dataString = dataString[maxLength:] // update dataString, removing the processed part
		} else {
			part = dataString
			dataString = "" // processing is done, set it to empty
		}

		// Add the current part to blocks
		blocks = append(blocks, req.Block{
			Type: "section",
			Text: req.Text{
				Type: "mrkdwn",
				Text: part,
			},
		})
	}

	response, err :=
		web.PostAPI[res.PostToSlackResponse](
			reportUrl,
			headers,
			req.PostToSlackRequest{
				// Text: string(dataJson),
				Blocks: blocks,
			},
		)
	if err != nil && response.Code == 0 {
		// The error is not returned here (existing behaviour, kept as is); log it so that the failure is not silent.
		log.Errorf("send to slack failed: %s", log.SafeErr(err))
	}
	if response.Code != 0 {
		log.Errorf("send to slack failed: code=%d err=%s", response.Code, log.SafeErr(err))
		return err
	}
	return nil
}
