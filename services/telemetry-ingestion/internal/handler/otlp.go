package handler

import (
	"encoding/hex"
	"io"
	"mime"
	"net/http"
	"time"

	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"

	"observability/telemetry-ingestion/internal/validator"
)

func (h *Handler) IngestOTLPTraces(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if contentType != "application/x-protobuf" || r.Header.Get("Content-Encoding") != "" {
		w.WriteHeader(http.StatusUnsupportedMediaType)
		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		return
	}
	var batch tracepb.TracesData
	if err := proto.Unmarshal(body, &batch); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	var events []validator.IngestTraceRequest
	for _, resource := range batch.GetResourceSpans() {
		serviceName := "unknown_service"
		for _, attr := range resource.GetResource().GetAttributes() {
			if attr.GetKey() == "service.name" && attr.GetValue().GetStringValue() != "" {
				serviceName = attr.GetValue().GetStringValue()
				break
			}
		}
		for _, scope := range resource.GetScopeSpans() {
			for _, span := range scope.GetSpans() {
				event := traceEvent(serviceName, span)
				if err := validator.ValidateTrace(&event); err != nil {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				events = append(events, event)
			}
		}
	}

	for _, event := range events {
		if err := h.pub.PublishTrace(r.Context(), event); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
	}
	w.Header().Set("Content-Type", "application/x-protobuf")
	w.WriteHeader(http.StatusOK)
}

func traceEvent(serviceName string, span *tracepb.Span) validator.IngestTraceRequest {
	status := "ok"
	if span.GetStatus().GetCode() == tracepb.Status_STATUS_CODE_ERROR {
		status = "error"
	}
	start := time.Unix(0, int64(span.GetStartTimeUnixNano())).UTC()
	end := time.Unix(0, int64(span.GetEndTimeUnixNano())).UTC()
	return validator.IngestTraceRequest{
		TraceID:       hex.EncodeToString(span.GetTraceId()),
		ServiceName:   serviceName,
		OperationName: span.GetName(),
		StartTime:     start,
		EndTime:       end,
		Status:        status,
		Spans: []validator.SpanData{{
			SpanID:        hex.EncodeToString(span.GetSpanId()),
			ParentSpanID:  hex.EncodeToString(span.GetParentSpanId()),
			OperationName: span.GetName(),
			StartTime:     start,
			EndTime:       end,
			Status:        status,
		}},
	}
}
