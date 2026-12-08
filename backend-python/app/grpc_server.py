"""gRPC transport boundary for the MLService proto.

Generated ``ml_pb2``/``ml_pb2_grpc`` modules are intentionally not committed
until protoc generation is available in the build environment.
"""

from __future__ import annotations

from .analyzer import Analyzer


def create_server(analyzer: Analyzer) -> object:
    """Create the grpc.aio server once generated stubs are available."""

    del analyzer
    raise NotImplementedError(
        "generate Python gRPC stubs from contracts/proto/ml.proto before wiring transport"
    )
