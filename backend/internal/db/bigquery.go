package db

import (
	"context"
	"fmt"

	"cloud.google.com/go/bigquery"
	"google.golang.org/api/iterator"
	"google.golang.org/api/option"
)

func NewBigQueryClient(ctx context.Context, projectID, credsPath string) (*bigquery.Client, error) {
	client, err := bigquery.NewClient(ctx, projectID, option.WithCredentialsFile(credsPath))
	if err != nil {
		return nil, fmt.Errorf("creating bigquery client: %w", err)
	}
	return client, nil
}

// TestBigQueryConnection lists dataset IDs in the project as a basic connectivity check.
func TestBigQueryConnection(ctx context.Context, client *bigquery.Client) ([]string, error) {
	var datasets []string
	it := client.Datasets(ctx)
	for {
		ds, err := it.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("listing datasets: %w", err)
		}
		datasets = append(datasets, ds.DatasetID)
	}
	return datasets, nil
}
