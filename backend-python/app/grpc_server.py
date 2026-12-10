from __future__ import annotations

import logging
from concurrent import futures

import grpc
import ml_pb2
import ml_pb2_grpc

from .analyzer import Analyzer
from .config import Settings
from .schemas import AnalyzeRequest


LOGGER = logging.getLogger(__name__)


class MLService(ml_pb2_grpc.MLServiceServicer):
    def __init__(self, analyzer: Analyzer) -> None:
        self.analyzer = analyzer

    def Analyze(self, request, _context):
        del _context
        try:
            result = self.analyzer.analyze(
                AnalyzeRequest(
                    request_id=request.request_id,
                    text=request.text,
                    language=request.language or "ru",
                    model_version=request.model_version,
                )
            )
        except Exception:
            LOGGER.exception("unexpected failure while analyzing request")
            return ml_pb2.AnalyzeResponse(
                status=ml_pb2.AnalyzeResponse.INTERNAL,
                model_version=self.analyzer.runner.version,
                message="internal analysis error",
            )

        status = getattr(ml_pb2.AnalyzeResponse, result.status.value)
        response = ml_pb2.AnalyzeResponse(
            status=status,
            model_version=result.model_version,
            analyzed_chars=result.analyzed_chars,
            analyzed_fragments=result.analyzed_fragments,
            inference_ms=result.inference_ms,
            message=result.message,
        )
        if result.ai_probability is not None:
            response.ai_probability = result.ai_probability
        if result.band is not None:
            response.band = getattr(
                ml_pb2.AnalyzeResponse, f"BAND_{result.band.value.upper()}"
            )
        if result.confidence is not None:
            response.confidence = getattr(
                ml_pb2.AnalyzeResponse,
                f"CONFIDENCE_{result.confidence.value.upper()}",
            )
        response.evidence.extend(
            ml_pb2.AnalyzeResponse.EvidenceSpan(
                start_char=span.start_char,
                end_char=span.end_char,
                quote=span.quote,
                ai_probability=span.ai_probability,
            )
            for span in result.evidence
        )
        return response

    def Health(self, request, _context):
        del request, _context
        return ml_pb2.HealthResponse(
            ready=self.analyzer.runner.ready,
            model_version=self.analyzer.runner.version,
        )


def create_server(analyzer: Analyzer, settings: Settings) -> grpc.Server:
    server = grpc.server(futures.ThreadPoolExecutor(max_workers=8))
    ml_pb2_grpc.add_MLServiceServicer_to_server(MLService(analyzer), server)
    if server.add_insecure_port(f"{settings.grpc_host}:{settings.grpc_port}") == 0:
        raise RuntimeError(
            f"could not bind gRPC server to {settings.grpc_host}:{settings.grpc_port}"
        )
    return server
