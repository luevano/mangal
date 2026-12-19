package serve

import (
	"bytes"
	"context"
	"net/http"

	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/web/apiconv"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// EstimateProcessingMemory implements apiv1.StrictServerInterface.
func (a *API) EstimateProcessingMemory(ctx context.Context, request apiv1.EstimateProcessingMemoryRequestObject) (apiv1.EstimateProcessingMemoryResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	b := deref(request.Body)
	var p core.Processing
	if q := apiconv.ProcessingOf(b.Processing); q != nil {
		p = *q
	}
	m, err := c.EstimateMemory(ctx, request.Id, deref(b.Chapters), p)
	if err != nil {
		return nil, err
	}
	return apiv1.EstimateProcessingMemory200JSONResponse(m), nil
}

// GetPreview implements apiv1.StrictServerInterface.
func (a *API) GetPreview(ctx context.Context, request apiv1.GetPreviewRequestObject) (apiv1.GetPreviewResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	p, err := c.Preview(ctx, request.Preview)
	if err != nil {
		return nil, err
	}
	return apiv1.GetPreview200JSONResponse(p), nil
}

// DiscardPreview implements apiv1.StrictServerInterface.
func (a *API) DiscardPreview(ctx context.Context, request apiv1.DiscardPreviewRequestObject) (apiv1.DiscardPreviewResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	if err := c.DiscardPreview(ctx, request.Preview); err != nil {
		return nil, err
	}
	return apiv1.DiscardPreview204Response{}, nil
}

// GetPreviewPage implements apiv1.StrictServerInterface.
func (a *API) GetPreviewPage(ctx context.Context, request apiv1.GetPreviewPageRequestObject) (apiv1.GetPreviewPageResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	page, err := c.PreviewPage(ctx, request.Preview, request.Page)
	if err != nil {
		return nil, err
	}
	return apiv1.GetPreviewPage200ImageResponse{Body: bytes.NewReader(page.Image), ContentType: http.DetectContentType(page.Image), ContentLength: int64(len(page.Image))}, nil
}

// KeepPreview implements apiv1.StrictServerInterface.
func (a *API) KeepPreview(ctx context.Context, request apiv1.KeepPreviewRequestObject) (apiv1.KeepPreviewResponseObject, error) {
	b := deref(request.Body)
	resp, err := changeResponse(a.change(ctx, core.KeepPreviewReq{ID: request.Preview}, deref(request.Params.Apply), applyFields{b.Expect, b.Force, b.Confirm}))
	if err != nil {
		return nil, err
	}
	return apiv1.KeepPreview200JSONResponse{ChangeJSONResponse: resp}, nil
}
