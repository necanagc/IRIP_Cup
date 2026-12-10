from __future__ import annotations

import logging

from .analyzer import Analyzer
from .config import Settings
from .grpc_server import create_server
from .model import ModelUnavailable, OnnxModelRunner


LOGGER = logging.getLogger(__name__)


def main() -> None:
    logging.basicConfig(
        level=logging.INFO,
        format="%(asctime)s %(levelname)s %(name)s %(message)s",
    )
    settings = Settings.from_env()
    runner = OnnxModelRunner(
        settings.model_path, settings.manifest_path, settings.model_version
    )
    try:
        runner.load()
    except ModelUnavailable:
        LOGGER.exception("model artifacts unavailable; starting with readiness=false")

    server = create_server(Analyzer(settings, runner), settings)
    server.start()
    LOGGER.info(
        "ML gRPC server started on %s:%s (model_ready=%s)",
        settings.grpc_host,
        settings.grpc_port,
        runner.ready,
    )
    try:
        server.wait_for_termination()
    except KeyboardInterrupt:
        server.stop(grace=5).wait()


if __name__ == "__main__":
    main()
