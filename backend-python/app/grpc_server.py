from __future__ import annotations

from .analyzer import Analyzer


def create_server(analyzer: Analyzer) -> object:
    del analyzer
    raise NotImplementedError(
        "generate Python gRPC stubs from contracts/proto/ml.proto before wiring transport"
    )
