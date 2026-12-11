from __future__ import annotations

import logging
import signal
import threading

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
    stop_event = threading.Event()

    def handle_stop(_signum: int, _frame: object) -> None:
        stop_event.set()

    signal.signal(signal.SIGTERM, handle_stop)
    signal.signal(signal.SIGINT, handle_stop)

    server.start()
    LOGGER.info(
        "ML gRPC server started on %s:%s (model_ready=%s)",
        settings.grpc_host,
        settings.grpc_port,
        runner.ready,
    )
    stop_event.wait()
    server.stop(grace=5).wait()


if __name__ == "__main__":
    main()
