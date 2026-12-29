package connectors

import (
	"context"

	"statustape/internal/config"
	"statustape/internal/httpfetch"
	"statustape/internal/model"
)

type Connector interface {
	Fetch(ctx context.Context, svc config.ServiceConfig) (*model.PollResult, error)
}

func NewRegistry(client *httpfetch.Client) map[string]Connector {
	return map[string]Connector{
		"statuspage_v2": NewStatuspageV2(client),
		"gcp_incidents": NewGCPIncidents(client),
		"xai_status":    NewXAIStatus(client),
		"aws_rss":       NewAWSRSS(client),
	}
}
