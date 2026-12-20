package cli

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/chill-institute/chill-cli/v2/pkg/chill"
	"github.com/chill-institute/chill-cli/v2/pkg/rpc"
	"github.com/spf13/cobra"
)

const searchWaitFlagDescription = "how long to wait for trackers: all|fastest; fastest returns partial results at quorum"

func newSearchCommand(app *appContext) *cobra.Command {
	var query string
	var indexerID string
	var wait string
	var fields string

	command := &cobra.Command{
		Use:   "search",
		Short: "Search using your saved profile settings",
		Example: strings.TrimSpace(`
chilly search --query "dune"
chilly search --query "dune" --indexer-id yts --output json
chilly search --query "dune" --wait fastest --output json
chilly search --query "dune" --fields results.title --output json
`),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSearch(app, query, indexerID, fields, wait, cmd.Flags().Changed("wait"))
		},
	}

	command.Flags().StringVar(&query, "query", "", "search query")
	command.Flags().StringVar(&indexerID, "indexer-id", "", "optional indexer id; prefer one indexer at a time for agent workflows")
	command.Flags().StringVar(&wait, "wait", "all", searchWaitFlagDescription)
	command.Flags().StringVar(&fields, "fields", "", "comma-separated field paths to include in the output")
	return command
}

func runSearch(app *appContext, query string, indexerID string, fields string, wait string, waitSet bool) error {
	trimmedQuery := strings.TrimSpace(query)
	if trimmedQuery == "" {
		return usageError("missing_query", "--query is required")
	}
	selection, err := parseFieldSelection(fields)
	if err != nil {
		return err
	}
	normalizedIndexerID := ""
	if trimmedIndexer := strings.TrimSpace(indexerID); trimmedIndexer != "" {
		normalizedIndexerID, err = normalizeIndexerID(trimmedIndexer)
		if err != nil {
			return err
		}
	}
	normalizedWait, err := normalizeSearchWait(wait)
	if err != nil {
		return err
	}

	cfg, err := app.loadConfig()
	if err != nil {
		return err
	}
	token, err := app.userToken(cfg)
	if err != nil {
		return err
	}

	payload := map[string]any{"query": trimmedQuery}
	if normalizedIndexerID != "" {
		payload["indexer_id"] = normalizedIndexerID
	}
	if waitSet {
		payload["wait"] = normalizedWait
	}

	response, err := app.callRPC(
		context.Background(),
		cfg,
		procedureUserSearch,
		payload,
		rpc.AuthUser,
		token,
	)
	if err != nil {
		err = fmt.Errorf("search: %w", err)
		if wantsJSONOutput(app.opts.output) {
			return err
		}
		failure := classifyError(err)
		switch {
		case failure.Kind == errorKindAuth:
			failure.Message = "Search requires authentication. Run chilly auth login."
		case failure.StatusCode == http.StatusBadRequest:
			failure.Message = "Search rejected. Check the query and indexer ID."
		default:
			failure.Message = "Search failed. Try again later."
		}
		return failure
	}
	return app.writeSelectedResponseBodyWithRenderer(response.Body, selection, app.renderSearchPretty)
}

func normalizeIndexerID(raw string) (string, error) {
	value, err := chill.NormalizeIndexerID(raw)
	return value, wrapValidationError(err)
}

func normalizeSearchWait(raw string) (string, error) {
	value, err := chill.ParseSearchWait(raw)
	return value, wrapValidationError(err)
}
