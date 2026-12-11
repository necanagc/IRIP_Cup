package handlers

import (
	"backend-go/internal/gen/openapi"
	"context"
	"time"
)

func (h *Handler) GetCurrentTopic(ctx context.Context, _ openapi.GetCurrentTopicRequestObject) (openapi.GetCurrentTopicResponseObject, error) {
	topic, err := h.management.GetCurrentTopic(ctx)
	if err != nil {
		return h.fail(err), nil
	}
	return openapi.GetCurrentTopic200JSONResponse(toTopic(topic, time.Now())), nil
}

func (h *Handler) GetAdminDashboardStats(ctx context.Context, _ openapi.GetAdminDashboardStatsRequestObject) (openapi.GetAdminDashboardStatsResponseObject, error) {
	stats, err := h.management.GetAdminDashboardStats(ctx)
	if err != nil {
		return h.fail(err), nil
	}
	return openapi.GetAdminDashboardStats200JSONResponse(toAdminDashboardStats(stats)), nil
}
